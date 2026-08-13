import type {
	Citation,
	EvidenceGateResult,
	RetrievalDiagnosis,
	RetrievalDiagnosisStatus,
	RetrievalFinding,
	RetrievalFindingCode,
	RetrievalFindingSeverity,
	RetrievalFindingStage,
	RetrievedChunk,
	RetrieveResult,
} from "./types.ts";

/** 冻结契约版本，任一侧不得单独修改。 */
export const DIAGNOSTIC_VERSION = "retrieval-diagnosis-v1";

/** POST /v1/retrieve 的成功业务码。 */
export const RETRIEVE_SUCCESS_CODE = 200;
/** diagnosis 接口的成功业务码。 */
export const DIAGNOSIS_SUCCESS_CODE = 0;

/** compact 响应中查询字段的最大 Unicode 字符数。 */
export const MAX_QUERY_CHARS = 500;
/** 单条证据的最大 Unicode 字符数。 */
export const MAX_EVIDENCE_CHARS = 300;
/** 单个 finding 的最大证据条数。 */
export const MAX_EVIDENCE_ITEMS = 5;
/** 单个 finding 的最大建议条数。 */
export const MAX_SUGGESTION_ITEMS = 3;

const FINDING_CODES: RetrievalFindingCode[] = [
	"TRACE_INCOMPLETE",
	"PIPELINE_DEGRADED",
	"RERANK_DEMOTION",
	"TOPK_TRUNCATION_RISK",
	"EVIDENCE_INSUFFICIENT",
];
const FINDING_STAGES: RetrievalFindingStage[] = ["trace", "pipeline", "rerank", "topk", "evidence_gate"];
const FINDING_SEVERITIES: RetrievalFindingSeverity[] = ["info", "warning", "critical"];
const DIAGNOSIS_STATUSES: RetrievalDiagnosisStatus[] = ["healthy", "warning", "critical", "insufficient_trace"];
const EVIDENCE_GATE_RESULTS: EvidenceGateResult[] = ["pass", "refused", "disabled", "degraded_pass", ""];

/** 校验失败时抛出的错误；消息只包含字段路径，绝不包含 API Key。 */
export class RagDeckContractError extends Error {
	constructor(message: string) {
		super(message);
		this.name = "RagDeckContractError";
	}
}

function fail(path: string, reason: string): never {
	throw new RagDeckContractError(`RAGDeck 响应不符合契约：${path} ${reason}`);
}

/** 按 Unicode 码点安全截断，避免破坏多字节字符。 */
export function truncateChars(value: string, maxChars: number): string {
	const chars = Array.from(value);
	if (chars.length <= maxChars) return value;
	return chars.slice(0, maxChars).join("");
}

function asRecord(value: unknown, path: string): Record<string, unknown> {
	if (typeof value !== "object" || value === null || Array.isArray(value)) fail(path, "必须是对象");
	return value as Record<string, unknown>;
}

function asArray(value: unknown, path: string): unknown[] {
	if (!Array.isArray(value)) fail(path, "必须是数组");
	return value;
}

function requireString(record: Record<string, unknown>, key: string, path: string): string {
	const value = record[key];
	if (typeof value !== "string") fail(`${path}.${key}`, "必须是字符串");
	return value;
}

function optionalString(record: Record<string, unknown>, key: string, path: string): string {
	if (record[key] === undefined || record[key] === null) return "";
	return requireString(record, key, path);
}

function requireNonEmptyString(record: Record<string, unknown>, key: string, path: string): string {
	const value = requireString(record, key, path);
	if (value.trim().length === 0) fail(`${path}.${key}`, "不能为空");
	return value;
}

function requireNumber(record: Record<string, unknown>, key: string, path: string): number {
	const value = record[key];
	if (typeof value !== "number" || !Number.isFinite(value)) fail(`${path}.${key}`, "必须是有限数字");
	return value;
}

function requireConfidence(record: Record<string, unknown>, key: string, path: string): number {
	const value = requireNumber(record, key, path);
	if (value < 0 || value > 1) fail(`${path}.${key}`, "必须在 0 到 1 之间");
	return value;
}

function requireNonNegativeInteger(record: Record<string, unknown>, key: string, path: string): number {
	const value = requireNumber(record, key, path);
	if (!Number.isInteger(value) || value < 0) fail(`${path}.${key}`, "必须是非负整数");
	return value;
}

function requireBoolean(record: Record<string, unknown>, key: string, path: string): boolean {
	const value = record[key];
	if (typeof value !== "boolean") fail(`${path}.${key}`, "必须是布尔值");
	return value;
}

function requireEnum<T extends string>(
	record: Record<string, unknown>,
	key: string,
	path: string,
	allowed: T[],
	missingFallback: T | undefined,
): T {
	const raw = record[key];
	if ((raw === undefined || raw === null) && missingFallback !== undefined) return missingFallback;
	if (typeof raw !== "string" || !allowed.includes(raw as T)) {
		fail(`${path}.${key}`, `必须是 ${allowed.map((entry) => (entry === "" ? '""' : entry)).join(" / ")} 之一`);
	}
	return raw as T;
}

function requireStringList(value: unknown, path: string, maxItems: number, maxChars: number): string[] {
	const entries = asArray(value, path);
	return entries.slice(0, maxItems).map((entry, index) => {
		if (typeof entry !== "string") fail(`${path}[${index}]`, "必须是字符串");
		return truncateChars(entry, maxChars);
	});
}

/**
 * 解析 RAGDeck 统一响应封装。
 * 两个接口的成功业务码不同：/v1/retrieve 为 200，diagnosis 为 0，因此必须显式传入期望值。
 */
function unwrapEnvelope(value: unknown, path: string, expectedSuccessCode: number): unknown {
	const record = asRecord(value, path);
	const code = requireNumber(record, "code", path);
	if (code !== expectedSuccessCode) {
		const message = typeof record.message === "string" ? record.message : "unknown";
		throw new RagDeckContractError(
			`RAGDeck ${path} 返回非成功业务码：期望 code=${expectedSuccessCode}，实际 code=${code} message=${message}`,
		);
	}
	if (!("data" in record)) fail(`${path}.data`, "必须存在");
	return record.data;
}

// RAGDeck 的 item 结构是嵌套形式：content/score 在顶层，引用信息只在 citation 子对象内。
function parseChunk(value: unknown, path: string): RetrievedChunk {
	const record = asRecord(value, path);
	const citationPath = `${path}.citation`;
	const citation = asRecord(record.citation, citationPath);
	const score = record.score === undefined || record.score === null ? undefined : requireNumber(record, "score", path);
	return {
		chunkId: requireNonEmptyString(citation, "chunk_id", citationPath),
		documentId: requireNonNegativeInteger(citation, "document_id", citationPath),
		fileName: requireString(citation, "file_name", citationPath),
		content: requireString(record, "content", path),
		score,
	};
}

/** 严格解析 POST /v1/retrieve 响应。 */
export function parseRetrieveResponse(value: unknown): RetrieveResult {
	const data = unwrapEnvelope(value, "retrieve", RETRIEVE_SUCCESS_CODE);
	const record = asRecord(data, "retrieve.data");
	const items = asArray(record.items, "retrieve.data.items");
	return {
		requestId: requireNonEmptyString(record, "request_id", "retrieve.data"),
		items: items.map((item, index) => parseChunk(item, `retrieve.data.items[${index}]`)),
	};
}

function parseFinding(value: unknown, path: string): RetrievalFinding {
	const record = asRecord(value, path);
	return {
		code: requireEnum(record, "code", path, FINDING_CODES, undefined),
		stage: requireEnum(record, "stage", path, FINDING_STAGES, undefined),
		severity: requireEnum(record, "severity", path, FINDING_SEVERITIES, undefined),
		summary: truncateChars(requireString(record, "summary", path), MAX_EVIDENCE_CHARS),
		evidence: requireStringList(record.evidence, `${path}.evidence`, MAX_EVIDENCE_ITEMS, MAX_EVIDENCE_CHARS),
		suggestions: requireStringList(
			record.suggestions,
			`${path}.suggestions`,
			MAX_SUGGESTION_ITEMS,
			MAX_EVIDENCE_CHARS,
		),
		confidence: requireConfidence(record, "confidence", path),
	};
}

function parseStageDurations(value: unknown, path: string): Record<string, number> {
	const record = asRecord(value, path);
	const durations: Record<string, number> = {};
	for (const key of Object.keys(record)) {
		durations[key] = requireNonNegativeInteger(record, key, path);
	}
	return durations;
}

/** 严格解析 GET /v1/retrieve/{request_id}/diagnosis?detail=compact 响应。 */
export function parseDiagnosisResponse(value: unknown): RetrievalDiagnosis {
	const data = unwrapEnvelope(value, "diagnosis", DIAGNOSIS_SUCCESS_CODE);
	const record = asRecord(data, "diagnosis.data");
	const diagnosticVersion = requireNonEmptyString(record, "diagnostic_version", "diagnosis.data");
	if (diagnosticVersion !== DIAGNOSTIC_VERSION) {
		fail("diagnosis.data.diagnostic_version", `必须等于 ${DIAGNOSTIC_VERSION}`);
	}
	const summary = asRecord(record.summary, "diagnosis.data.summary");
	const findings = asArray(record.findings, "diagnosis.data.findings");
	return {
		requestId: requireNonEmptyString(record, "request_id", "diagnosis.data"),
		traceVersion: optionalString(record, "trace_version", "diagnosis.data"),
		diagnosticVersion,
		status: requireEnum(record, "status", "diagnosis.data", DIAGNOSIS_STATUSES, undefined),
		confidence: requireConfidence(record, "confidence", "diagnosis.data"),
		findings: findings.map((finding, index) => parseFinding(finding, `diagnosis.data.findings[${index}]`)),
		summary: {
			originalQuery: truncateChars(
				requireString(summary, "original_query", "diagnosis.data.summary"),
				MAX_QUERY_CHARS,
			),
			rewrittenQuery: truncateChars(
				optionalString(summary, "rewritten_query", "diagnosis.data.summary"),
				MAX_QUERY_CHARS,
			),
			candidateTopK: requireNonNegativeInteger(summary, "candidate_top_k", "diagnosis.data.summary"),
			finalTopK: requireNonNegativeInteger(summary, "final_top_k", "diagnosis.data.summary"),
			evidenceGateResult: requireEnum(
				summary,
				"evidence_gate_result",
				"diagnosis.data.summary",
				EVIDENCE_GATE_RESULTS,
				"",
			),
			degraded: requireBoolean(summary, "degraded", "diagnosis.data.summary"),
			stageDurationsMs: parseStageDurations(summary.stage_durations_ms, "diagnosis.data.summary.stage_durations_ms"),
		},
	};
}

/** 把模型提交的 snake_case 引用收敛为契约定义的 Citation。 */
export function toCitation(value: { chunk_id: string; document_id: number; file_name: string }): Citation {
	return { chunkId: value.chunk_id, documentId: value.document_id, fileName: value.file_name };
}
