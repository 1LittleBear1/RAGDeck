import type { RagDiagnosticReport, RetrievalDiagnosis, RetrievedChunk } from "./types.ts";

export interface AgentDiagnosisDemoInput {
	question: string;
	kbId: number;
	topK: number;
}

export interface AgentDiagnosisDemoStage {
	name: "agent" | "retrieve_knowledge" | "submit_rag_diagnosis";
	label: string;
	status: "completed" | "failed";
	durationMs: number;
}

export interface AgentDiagnosisCitationView {
	chunkId: string;
	documentId: number;
	fileName: string;
	matched: boolean;
	content: string;
	score: number | undefined;
}

export interface AgentDiagnosisDemoResult {
	mode: "real";
	question: string;
	kbId: number;
	topK: number;
	model: { provider: string; id: string };
	modelCallCount: number;
	requestId: string;
	retrievedItems: RetrievedChunk[];
	diagnosis: RetrievalDiagnosis;
	diagnosisAvailable: boolean;
	diagnosisError: string | undefined;
	report: RagDiagnosticReport;
	citationValidation: {
		originalCount: number;
		retainedCount: number;
		removedCount: number;
		hasInvalidCitation: boolean;
		items: AgentDiagnosisCitationView[];
	};
	durationMs: number;
	stages: AgentDiagnosisDemoStage[];
}

export interface DemoAgentSession {
	model: { provider: string; id: string } | undefined;
	prompt(text: string): Promise<void>;
	abort(): void;
	dispose(): void;
	subscribe(listener: (event: unknown) => void): () => void;
}

interface RetrieveDetails {
	requestId: string;
	items: RetrievedChunk[];
	diagnosis: RetrievalDiagnosis;
	diagnosisAvailable: boolean;
	diagnosisError: string | undefined;
}

function isRecord(value: unknown): value is Record<string, unknown> {
	return typeof value === "object" && value !== null && !Array.isArray(value);
}

function readToolResultDetails(event: Record<string, unknown>): unknown {
	const result = event.result;
	return isRecord(result) ? result.details : undefined;
}

function isRetrievedChunk(value: unknown): value is RetrievedChunk {
	if (!isRecord(value)) return false;
	return (
		typeof value.chunkId === "string" &&
		typeof value.documentId === "number" &&
		typeof value.fileName === "string" &&
		typeof value.content === "string" &&
		(value.score === undefined || typeof value.score === "number")
	);
}

function isDiagnosis(value: unknown): value is RetrievalDiagnosis {
	if (!isRecord(value) || !isRecord(value.summary)) return false;
	return (
		typeof value.requestId === "string" &&
		typeof value.diagnosticVersion === "string" &&
		typeof value.status === "string" &&
		typeof value.confidence === "number" &&
		Array.isArray(value.findings)
	);
}

function isRetrieveDetails(value: unknown): value is RetrieveDetails {
	if (!isRecord(value)) return false;
	return (
		typeof value.requestId === "string" &&
		Array.isArray(value.items) &&
		value.items.every(isRetrievedChunk) &&
		isDiagnosis(value.diagnosis) &&
		typeof value.diagnosisAvailable === "boolean" &&
		(value.diagnosisError === undefined || typeof value.diagnosisError === "string")
	);
}

function isReport(value: unknown): value is RagDiagnosticReport {
	if (!isRecord(value)) return false;
	return (
		typeof value.requestId === "string" &&
		typeof value.answer === "string" &&
		Array.isArray(value.citations) &&
		Array.isArray(value.retrievalFindings) &&
		Array.isArray(value.generationFindings) &&
		Array.isArray(value.suggestions) &&
		typeof value.reliability === "string" &&
		typeof value.confidence === "number"
	);
}

function countSubmittedCitations(args: unknown): number | undefined {
	if (!isRecord(args) || !Array.isArray(args.citations)) return undefined;
	return args.citations.length;
}

function buildPrompt(input: AgentDiagnosisDemoInput): string {
	return [
		"你正在执行一次 RAGDeck 检索诊断演示。必须严格完成两步工具链，不得调用其他工具。",
		`第一步：调用 retrieve_knowledge，query 必须保持为 ${JSON.stringify(input.question)}，kb_ids 必须为 [${input.kbId}]，top_k 必须为 ${input.topK}。`,
		"第二步：只根据第一步返回的真实 items 生成中文答案。引用必须逐字复制本轮 item 的 chunk_id、document_id、file_name。",
		"随后调用 submit_rag_diagnosis 提交 answer、citations、generation_findings 和 suggestions，完成后不要再调用模型。",
		"如果证据不足，明确说明无法从当前知识库确定回答，并提交相应的生成侧判断；不得补充检索切片之外的事实。",
	].join("\n");
}

function stageLabel(name: AgentDiagnosisDemoStage["name"]): string {
	if (name === "retrieve_knowledge") return "检索知识并读取 RAGDeck 诊断";
	if (name === "submit_rag_diagnosis") return "校验引用并生成最终报告";
	return "Pi Agent 编排";
}

/** 执行一次真实 Pi Agent 工具链；此层只组合事实，不重算可靠性或置信度。 */
export async function runAgentDiagnosisDemo(
	session: DemoAgentSession,
	input: AgentDiagnosisDemoInput,
	options: { signal?: AbortSignal; now?: () => number } = {},
): Promise<AgentDiagnosisDemoResult> {
	const now = options.now ?? Date.now;
	const startedAt = now();
	const toolStartedAt = new Map<string, number>();
	const stages: AgentDiagnosisDemoStage[] = [];
	let retrieveDetails: RetrieveDetails | undefined;
	let report: RagDiagnosticReport | undefined;
	let originalCitationCount: number | undefined;
	let modelCallCount = 0;

	if (!session.model) throw new Error("Pi Agent 没有可用模型配置");

	const unsubscribe = session.subscribe((rawEvent) => {
		if (!isRecord(rawEvent) || typeof rawEvent.type !== "string") return;
		if (rawEvent.type === "message_end" && isRecord(rawEvent.message) && rawEvent.message.role === "assistant") {
			modelCallCount += 1;
		}
		if (rawEvent.type === "tool_execution_start" && typeof rawEvent.toolName === "string") {
			toolStartedAt.set(rawEvent.toolName, now());
			if (rawEvent.toolName === "submit_rag_diagnosis") {
				originalCitationCount = countSubmittedCitations(rawEvent.args);
			}
		}
		if (rawEvent.type !== "tool_execution_end" || typeof rawEvent.toolName !== "string") return;

		const name = rawEvent.toolName;
		if (name !== "retrieve_knowledge" && name !== "submit_rag_diagnosis") return;
		const stageName: AgentDiagnosisDemoStage["name"] = name;
		stages.push({
			name: stageName,
			label: stageLabel(stageName),
			status: rawEvent.isError === true ? "failed" : "completed",
			durationMs: Math.max(0, now() - (toolStartedAt.get(name) ?? now())),
		});

		const details = readToolResultDetails(rawEvent);
		if (name === "retrieve_knowledge" && isRetrieveDetails(details)) retrieveDetails = details;
		if (name === "submit_rag_diagnosis" && isReport(details)) report = details;
	});

	const abort = () => session.abort();
	options.signal?.addEventListener("abort", abort, { once: true });
	if (options.signal?.aborted) abort();
	try {
		await session.prompt(buildPrompt(input));
	} finally {
		options.signal?.removeEventListener("abort", abort);
		unsubscribe();
	}

	if (!retrieveDetails) throw new Error("Pi Agent 未完成 retrieve_knowledge，无法生成演示报告");
	if (!report) throw new Error("Pi Agent 未完成 submit_rag_diagnosis，无法生成演示报告");
	if (retrieveDetails.requestId !== report.requestId) {
		throw new Error("Pi Agent 报告 request_id 与本轮检索不一致");
	}

	const retrievedByChunk = new Map(retrieveDetails.items.map((item) => [item.chunkId, item]));
	const citationItems = report.citations.map((citation) => {
		const item = retrievedByChunk.get(citation.chunkId);
		const matched =
			item !== undefined && item.documentId === citation.documentId && item.fileName === citation.fileName;
		return {
			...citation,
			matched,
			content: matched && item ? item.content : "",
			score: matched && item ? item.score : undefined,
		};
	});
	const submittedCount = originalCitationCount ?? report.citations.length;
	const removedCount = Math.max(0, submittedCount - report.citations.length);
	const durationMs = Math.max(0, now() - startedAt);

	return {
		mode: "real",
		question: input.question,
		kbId: input.kbId,
		topK: input.topK,
		model: session.model,
		modelCallCount,
		requestId: report.requestId,
		retrievedItems: retrieveDetails.items,
		diagnosis: retrieveDetails.diagnosis,
		diagnosisAvailable: retrieveDetails.diagnosisAvailable,
		diagnosisError: retrieveDetails.diagnosisError,
		report,
		citationValidation: {
			originalCount: submittedCount,
			retainedCount: report.citations.length,
			removedCount,
			hasInvalidCitation: report.generationFindings.some((finding) => finding.code === "CITATION_INVALID"),
			items: citationItems,
		},
		durationMs,
		stages: [...stages, { name: "agent", label: stageLabel("agent"), status: "completed", durationMs }],
	};
}
