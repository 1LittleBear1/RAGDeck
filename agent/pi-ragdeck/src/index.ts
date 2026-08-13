import { Type } from "@earendil-works/pi-ai";
// 仅使用类型导入，避免示例扩展在测试环境中依赖已构建的 dist 产物。
import type { ExtensionAPI, ExtensionContext, ExtensionFactory, ToolDefinition } from "@earendil-works/pi-coding-agent";
import { RagDeckCancelledError, RagDeckClient, type RagDeckClientOptions, RagDeckRequestError } from "./client.ts";
import { buildReport, buildTraceIncompleteDiagnosis } from "./report.ts";
import { RagDeckRunStateStore } from "./run-state.ts";
import { toCitation } from "./schemas.ts";
import type { GenerationFinding, RagDiagnosticReport, RetrievalDiagnosis, RetrievedChunk } from "./types.ts";

/** 允许测试注入的传输层参数，业务逻辑不感知具体实现。 */
export type RagDeckTransportOptions = Pick<RagDeckClientOptions, "fetchImpl" | "sleep" | "retryDelaysMs">;

export interface RagDeckToolDeps {
	store: RagDeckRunStateStore;
	/** 当前逻辑诊断轮次；同一次 Agent 运行内的多个模型 Turn 必须共享此序号。 */
	currentTurnIndex: () => number;
	env?: Record<string, string | undefined>;
	transport?: RagDeckTransportOptions;
}

export interface RetrieveToolDetails {
	requestId: string;
	items: RetrievedChunk[];
	diagnosis: RetrievalDiagnosis;
	diagnosisAvailable: boolean;
	diagnosisError: string | undefined;
}

function positiveInteger(value: string | undefined, fallback: number, name: string): number {
	if (value === undefined) return fallback;
	const parsed = Number(value);
	if (!Number.isInteger(parsed) || parsed <= 0) throw new Error(`${name} must be a positive integer`);
	return parsed;
}

function defaultKbIds(value: string | undefined): number[] {
	if (!value) throw new Error("RAGDECK_KB_IDS is required when kb_ids is omitted");
	const ids = value.split(",").map((entry) => Number(entry.trim()));
	if (ids.length === 0 || ids.some((id) => !Number.isInteger(id) || id <= 0)) {
		throw new Error("RAGDECK_KB_IDS must be a comma-separated list of positive integers");
	}
	return ids;
}

function createClient(deps: RagDeckToolDeps): RagDeckClient {
	const env = deps.env ?? process.env;
	const apiKey = env.RAGDECK_API_KEY;
	if (!apiKey) throw new Error("RAGDECK_API_KEY is required");
	return new RagDeckClient({
		baseUrl: env.RAGDECK_BASE_URL ?? "http://localhost:8899",
		apiKey,
		timeoutMs: positiveInteger(env.RAGDECK_TIMEOUT_MS, 5000, "RAGDECK_TIMEOUT_MS"),
		...deps.transport,
	});
}

function describeError(error: unknown): string {
	if (error instanceof RagDeckRequestError) return error.message;
	if (error instanceof Error) return error.message;
	return "未知错误";
}

const RETRIEVE_PARAMS = Type.Object({
	query: Type.String({ minLength: 1, description: "Natural-language retrieval query" }),
	kb_ids: Type.Optional(Type.Array(Type.Integer({ minimum: 1 }), { minItems: 1 })),
	top_k: Type.Optional(Type.Integer({ minimum: 1, maximum: 100 })),
});

const SUBMIT_PARAMS = Type.Object({
	answer: Type.String({ minLength: 1, description: "Answer grounded in this turn's retrieved items" }),
	citations: Type.Array(
		Type.Object({
			chunk_id: Type.String({ minLength: 1 }),
			document_id: Type.Integer({ minimum: 0 }),
			file_name: Type.String(),
		}),
		{ description: "Citations copied from this turn's retrieved items" },
	),
	generation_findings: Type.Optional(
		Type.Array(
			Type.Object({
				code: Type.Union([
					Type.Literal("ANSWER_INCOMPLETE"),
					Type.Literal("ANSWER_UNSUPPORTED"),
					Type.Literal("ANSWER_SPECULATIVE"),
				]),
				summary: Type.String({ minLength: 1 }),
			}),
			{ description: "Model-side semantic judgements about the answer" },
		),
	),
	suggestions: Type.Optional(
		Type.Array(Type.String({ minLength: 1 }), { description: "Experiment suggestions, never auto-applied" }),
	),
});

/** 检索工具：取切片、读诊断，并把本轮状态写入 Session/Turn 隔离的存储。 */
export function createRetrieveKnowledgeTool(
	deps: RagDeckToolDeps,
): ToolDefinition<typeof RETRIEVE_PARAMS, RetrieveToolDetails> {
	return {
		name: "retrieve_knowledge",
		label: "Retrieve knowledge",
		description:
			"Search RAGDeck knowledge bases and read the deterministic retrieval diagnosis for the same request. " +
			"Answer only from the returned items, then call submit_rag_diagnosis with citations taken from those items.",
		parameters: RETRIEVE_PARAMS,

		async execute(_toolCallId, params, signal, _onUpdate, ctx: ExtensionContext) {
			const client = createClient(deps);
			const env = deps.env ?? process.env;
			const retrieval = await client.retrieve(
				{
					query: params.query,
					kbIds: params.kb_ids ?? defaultKbIds(env.RAGDECK_KB_IDS),
					topK: params.top_k,
				},
				signal,
			);

			let diagnosis: RetrievalDiagnosis;
			let diagnosisAvailable = true;
			let diagnosisError: string | undefined;
			try {
				diagnosis = await client.diagnose(retrieval.requestId, signal);
			} catch (error: unknown) {
				// 用户取消必须继续向上抛出，不能被降级成 TRACE_INCOMPLETE。
				if (error instanceof RagDeckCancelledError || signal?.aborted) throw error;
				diagnosisAvailable = false;
				diagnosisError = describeError(error);
				diagnosis = buildTraceIncompleteDiagnosis(retrieval.requestId, params.query, diagnosisError);
			}

			deps.store.set({
				sessionId: ctx.sessionManager.getSessionId(),
				turnIndex: deps.currentTurnIndex(),
				originalQuery: diagnosis.summary.originalQuery || params.query,
				retrievalQuery: params.query,
				requestId: retrieval.requestId,
				items: retrieval.items,
				diagnosis,
				diagnosisAvailable,
				diagnosisError,
				citations: undefined,
			});

			const details: RetrieveToolDetails = {
				requestId: retrieval.requestId,
				items: retrieval.items,
				diagnosis,
				diagnosisAvailable,
				diagnosisError,
			};
			return {
				content: [
					{
						type: "text" as const,
						text: JSON.stringify({
							request_id: retrieval.requestId,
							diagnosis_available: diagnosisAvailable,
							...(diagnosisError === undefined ? {} : { diagnosis_error: diagnosisError }),
							diagnosis: {
								status: diagnosis.status,
								confidence: diagnosis.confidence,
								findings: diagnosis.findings,
								summary: diagnosis.summary,
							},
							items: retrieval.items.map((item) => ({
								chunk_id: item.chunkId,
								document_id: item.documentId,
								file_name: item.fileName,
								content: item.content,
							})),
						}),
					},
				],
				details,
			};
		},
	};
}

/** 报告工具：校验引用来自本轮 items，合并 RAGDeck 事实与模型判断后输出最终报告。 */
export function createSubmitRagDiagnosisTool(
	deps: RagDeckToolDeps,
): ToolDefinition<typeof SUBMIT_PARAMS, RagDiagnosticReport> {
	return {
		name: "submit_rag_diagnosis",
		label: "Submit RAG diagnosis",
		description:
			"Submit the final answer, citations and model-side judgements for the current turn. " +
			"Every citation must exactly match an item returned by retrieve_knowledge in this turn.",
		parameters: SUBMIT_PARAMS,

		async execute(_toolCallId, params, _signal, _onUpdate, ctx: ExtensionContext) {
			const sessionId = ctx.sessionManager.getSessionId();
			const turnIndex = deps.currentTurnIndex();
			const state = deps.store.get(sessionId, turnIndex);
			if (!state) {
				throw new Error("本轮尚未调用 retrieve_knowledge，无法提交检索诊断报告");
			}

			const generationFindings: GenerationFinding[] = (params.generation_findings ?? []).map((finding) => ({
				code: finding.code,
				summary: finding.summary,
				source: "agent_model_judgment" as const,
			}));
			const report: RagDiagnosticReport = buildReport({
				requestId: state.requestId,
				diagnosis: state.diagnosis,
				diagnosisAvailable: state.diagnosisAvailable,
				items: state.items,
				answer: params.answer,
				citations: params.citations.map(toCitation),
				generationFindings,
				suggestions: params.suggestions ?? [],
			});
			deps.store.set({ ...state, citations: report.citations });

			return {
				content: [{ type: "text" as const, text: JSON.stringify(report) }],
				details: report,
			};
		},
	};
}

export interface RagDeckExtensionOptions {
	/** 允许本地演示服务注入服务端环境；不会把配置返回给 Agent 或浏览器。 */
	env?: Record<string, string | undefined>;
	/** 演示链路按当前状态强制模型依次调用检索与报告工具，避免直接输出文本跳过契约。 */
	forceToolSequence?: boolean;
}

function forceNamedTool(payload: unknown, toolName: "retrieve_knowledge" | "submit_rag_diagnosis"): unknown {
	if (typeof payload !== "object" || payload === null || Array.isArray(payload)) return payload;
	return {
		...payload,
		tool_choice: { type: "function", function: { name: toolName } },
	};
}

export function nextForcedToolName(
	state: { citations?: unknown[] } | undefined,
): "retrieve_knowledge" | "submit_rag_diagnosis" | undefined {
	if (!state) return "retrieve_knowledge";
	if (state.citations === undefined) return "submit_rag_diagnosis";
	return undefined;
}

/** 创建独立扩展实例，便于 SDK 场景按请求隔离 Session、Turn 与服务端配置。 */
export function createRagDeckExtension(options: RagDeckExtensionOptions = {}): ExtensionFactory {
	return (pi: ExtensionAPI): void => {
		// 状态存储在扩展实例内部创建，保证不同会话之间不共享可变状态。
		const store = new RagDeckRunStateStore();
		let runIndex = -1;
		pi.on("agent_start", () => {
			// 一个 Agent 运行对应一次用户诊断；其中可包含“检索、提交”两个模型 Turn。
			runIndex += 1;
		});
		pi.on("session_shutdown", (_event, ctx) => {
			store.clearSession(ctx.sessionManager.getSessionId());
		});
		if (options.forceToolSequence) {
			pi.on("before_provider_request", (event, ctx) => {
				const state = store.get(ctx.sessionManager.getSessionId(), runIndex);
				const toolName = nextForcedToolName(state);
				return toolName ? forceNamedTool(event.payload, toolName) : event.payload;
			});
		}

		const deps: RagDeckToolDeps = { store, currentTurnIndex: () => runIndex, env: options.env };
		pi.registerTool(createRetrieveKnowledgeTool(deps));
		pi.registerTool(createSubmitRagDiagnosisTool(deps));
	};
}

export default function (pi: ExtensionAPI): void {
	createRagDeckExtension()(pi);
}
