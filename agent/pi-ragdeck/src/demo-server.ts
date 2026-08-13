import { createServer, type IncomingMessage, type ServerResponse } from "node:http";
import { resolve } from "node:path";
import {
	createAgentSession,
	DefaultResourceLoader,
	getAgentDir,
	ModelRuntime,
	SessionManager,
	SettingsManager,
} from "@earendil-works/pi-coding-agent";
import { type AgentDiagnosisDemoInput, type DemoAgentSession, runAgentDiagnosisDemo } from "./demo-orchestrator.ts";
import { createRagDeckExtension } from "./index.ts";
import { fetchAgentRuntimeConfig } from "./runtime-model-config.ts";

const DEFAULT_HOST = "127.0.0.1";
const DEFAULT_PORT = 8765;
const MAX_BODY_BYTES = 32 * 1024;

function isRecord(value: unknown): value is Record<string, unknown> {
	return typeof value === "object" && value !== null && !Array.isArray(value);
}

function positiveInteger(value: string | undefined, fallback: number, name: string): number {
	if (value === undefined) return fallback;
	const parsed = Number(value);
	if (!Number.isInteger(parsed) || parsed <= 0) throw new Error(`${name} 必须是正整数`);
	return parsed;
}

function parseInput(value: unknown): AgentDiagnosisDemoInput {
	if (!isRecord(value)) throw new Error("请求体必须是 JSON 对象");
	const question = typeof value.question === "string" ? value.question.trim() : "";
	const kbId = value.kbId;
	const topK = value.topK ?? 5;
	if (!question || question.length > 2000) throw new Error("问题长度必须在 1 到 2000 个字符之间");
	if (!Number.isInteger(kbId) || Number(kbId) <= 0) throw new Error("kbId 必须是正整数");
	if (!Number.isInteger(topK) || Number(topK) <= 0 || Number(topK) > 100) {
		throw new Error("topK 必须是 1 到 100 之间的整数");
	}
	return { question, kbId: Number(kbId), topK: Number(topK) };
}

async function readJson(request: IncomingMessage): Promise<unknown> {
	const chunks: Buffer[] = [];
	let size = 0;
	for await (const chunk of request) {
		const buffer = Buffer.isBuffer(chunk) ? chunk : Buffer.from(chunk);
		size += buffer.length;
		if (size > MAX_BODY_BYTES) throw new Error("请求体过大");
		chunks.push(buffer);
	}
	try {
		return JSON.parse(Buffer.concat(chunks).toString("utf8")) as unknown;
	} catch {
		throw new Error("请求体不是合法 JSON");
	}
}

function writeJson(response: ServerResponse, status: number, body: unknown): void {
	response.writeHead(status, {
		"Content-Type": "application/json; charset=utf-8",
		"Cache-Control": "no-store",
		"X-Content-Type-Options": "nosniff",
	});
	response.end(JSON.stringify(body));
}

function safeErrorMessage(error: unknown): string {
	if (!(error instanceof Error)) return "Pi Agent 演示执行失败";
	const message = error.message;
	const apiKey = process.env.RAGDECK_API_KEY;
	return apiKey ? message.replaceAll(apiKey, "[REDACTED]") : message;
}

async function createDemoSession(
	input: AgentDiagnosisDemoInput,
	internalToken: string,
): Promise<DemoAgentSession> {
	const runtimeConfig = await fetchAgentRuntimeConfig(internalToken);
	const modelRuntime = await ModelRuntime.create({ modelsPath: null });
	const providerId = `ragdeck-user-${runtimeConfig.primary.provider_id}`;
	const configuredMaxTokens = Number(runtimeConfig.primary.parameters.max_tokens ?? 4096);
	modelRuntime.registerProvider(providerId, {
		name: runtimeConfig.primary.name,
		baseUrl: runtimeConfig.primary.base_url,
		apiKey: runtimeConfig.primary.api_key,
		authHeader: true,
		api: "openai-completions",
		models: [{
			id: runtimeConfig.primary.model_id,
			name: runtimeConfig.primary.name,
			reasoning: false,
			input: ["text"],
			cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 },
			contextWindow: 128000,
			maxTokens: Number.isFinite(configuredMaxTokens) ? configuredMaxTokens : 4096,
		}],
	});
	const cwd = resolve(process.env.PI_RAGDECK_DEMO_CWD ?? process.cwd());
	const agentDir = getAgentDir();
	const settingsManager = SettingsManager.inMemory({
		compaction: { enabled: false },
		retry: { enabled: false, provider: { maxRetries: 0 } },
	});
	const extension = createRagDeckExtension({
		forceToolSequence: true,
		env: {
			RAGDECK_API_KEY: internalToken,
			RAGDECK_BASE_URL: process.env.RAGDECK_BASE_URL ?? "http://localhost:8899",
			RAGDECK_TIMEOUT_MS: process.env.RAGDECK_TIMEOUT_MS ?? "15000",
			RAGDECK_KB_IDS: String(input.kbId),
		},
	});
	const resourceLoader = new DefaultResourceLoader({
		cwd,
		agentDir,
		settingsManager,
		noExtensions: true,
		noSkills: true,
		noPromptTemplates: true,
		noThemes: true,
		noContextFiles: true,
		extensionFactories: [extension],
		systemPrompt: "你是 RAGDeck 检索诊断 Agent。严格按用户指令调用工具，只根据本轮检索切片回答，不得补充外部知识。",
	});
	await resourceLoader.reload();
	const extensionErrors = resourceLoader.getExtensions().errors;
	if (extensionErrors.length > 0) throw new Error("RAGDeck 扩展加载失败");

	const model = modelRuntime.getModel(providerId, runtimeConfig.primary.model_id);
	if (!model) throw new Error(`未找到用户绑定模型 ${runtimeConfig.primary.name}`);

	const { session, modelFallbackMessage } = await createAgentSession({
		cwd,
		modelRuntime,
		model,
		thinkingLevel: "off",
		tools: ["retrieve_knowledge", "submit_rag_diagnosis"],
		resourceLoader,
		sessionManager: SessionManager.inMemory(),
		settingsManager,
	});
	if (!session.model) {
		session.dispose();
		throw new Error(modelFallbackMessage ?? "Pi Agent 没有可用模型配置");
	}
	return {
		model: { provider: session.model.provider, id: session.model.id },
		prompt: (text) => session.prompt(text),
		abort: () => session.abort(),
		dispose: () => session.dispose(),
		subscribe: (listener) => session.subscribe((event) => listener(event)),
	};
}

async function inspectRuntime(modelRuntime: ModelRuntime): Promise<Record<string, unknown>> {
	const configuredModels = await modelRuntime.getAvailable();
	const provider = process.env.PI_RAGDECK_PROVIDER?.trim();
	const modelId = process.env.PI_RAGDECK_MODEL?.trim();
	const selected =
		provider && modelId
			? configuredModels.find((model) => model.provider === provider && model.id === modelId)
			: configuredModels[0];
	return {
		status: selected ? "ready" : "configuration_required",
		model: selected ? { provider: selected.provider, id: selected.id } : null,
		modelConfigured: Boolean(selected),
		ragDeckConfigured: true,
		mode: "real",
		maxModelCallsPerRun: null,
	};
}

async function main(): Promise<void> {
	const modelRuntime = await ModelRuntime.create();
	if (process.argv.includes("--check")) {
		process.stdout.write(`${JSON.stringify(await inspectRuntime(modelRuntime), null, 2)}\n`);
		return;
	}

	const host = process.env.PI_RAGDECK_DEMO_HOST?.trim() || DEFAULT_HOST;
	if (host !== "127.0.0.1" && host !== "localhost" && host !== "::1" && host !== "0.0.0.0") {
		throw new Error("Pi 演示服务只允许绑定本机回环地址");
	}
	const port = positiveInteger(process.env.PI_RAGDECK_DEMO_PORT, DEFAULT_PORT, "PI_RAGDECK_DEMO_PORT");
	const runtimeStatus = await inspectRuntime(modelRuntime);

	const server = createServer(async (request, response) => {
		if (request.method === "GET" && request.url === "/health") {
			writeJson(response, 200, runtimeStatus);
			return;
		}
		if (request.method !== "POST" || request.url !== "/v1/demo/agent-diagnosis") {
			writeJson(response, 404, { error: "NOT_FOUND", message: "接口不存在" });
			return;
		}

		const controller = new AbortController();
		request.on("aborted", () => controller.abort());
		let session: DemoAgentSession | undefined;
		try {
			const authorization = request.headers.authorization?.trim() ?? "";
			if (!authorization.startsWith("Bearer ")) {
				writeJson(response, 401, { error: "UNAUTHORIZED", message: "缺少内置 Agent 凭证" });
				return;
			}
			const internalToken = authorization.slice("Bearer ".length).trim();
			if (!internalToken) {
				writeJson(response, 401, { error: "UNAUTHORIZED", message: "内置 Agent 凭证为空" });
				return;
			}
			const input = parseInput(await readJson(request));
			session = await createDemoSession(input, internalToken);
			const result = await runAgentDiagnosisDemo(session, input, { signal: controller.signal });
			writeJson(response, 200, { data: result });
		} catch (error: unknown) {
			const aborted = controller.signal.aborted;
			writeJson(response, aborted ? 499 : 502, {
				error: aborted ? "CANCELLED" : "AGENT_DIAGNOSIS_FAILED",
				message: aborted ? "Agent 诊断已取消" : safeErrorMessage(error),
			});
		} finally {
			session?.dispose();
		}
	});

	server.listen(port, host, () => {
		process.stdout.write(`Pi RAGDeck demo server listening on http://${host}:${port}\n`);
		process.stdout.write(`Runtime status: ${String(runtimeStatus.status)}\n`);
	});
}

void main().catch((error: unknown) => {
	process.stderr.write(`${safeErrorMessage(error)}\n`);
	process.exitCode = 1;
});
