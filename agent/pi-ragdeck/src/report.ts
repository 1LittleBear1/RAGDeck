import type {
	Citation,
	GenerationFinding,
	RagDiagnosticReport,
	Reliability,
	RetrievalDiagnosis,
	RetrievedChunk,
} from "./types.ts";

/** 最终报告最多保留的建议条数。 */
export const MAX_REPORT_SUGGESTIONS = 5;

/** 各可靠性等级允许的置信度上限，保证 Agent 不能把等级或置信度向上抬高。 */
const CONFIDENCE_CAP: Record<Reliability, number> = {
	reliable: 1,
	warning: 0.6,
	unreliable: 0.3,
	insufficient_evidence: 0.3,
};

/** 诊断接口不可用时，Pi 侧生成的降级诊断（明确标注为 Pi 侧判断）。 */
export function buildTraceIncompleteDiagnosis(requestId: string, query: string, reason: string): RetrievalDiagnosis {
	return {
		requestId,
		traceVersion: "",
		diagnosticVersion: "retrieval-diagnosis-v1",
		status: "insufficient_trace",
		confidence: 1,
		findings: [
			{
				code: "TRACE_INCOMPLETE",
				stage: "trace",
				severity: "warning",
				summary: "未能读取 RAGDeck 诊断，本次检索缺少可核对的 Trace 事实",
				evidence: [`Pi 侧记录：${reason}`],
				suggestions: ["确认 API Key 具备 diagnosis:read 权限后重新执行该问题的诊断"],
				confidence: 1,
			},
		],
		summary: {
			originalQuery: query,
			rewrittenQuery: "",
			candidateTopK: 0,
			finalTopK: 0,
			evidenceGateResult: "",
			degraded: false,
			stageDurationsMs: {},
		},
	};
}

export interface CitationCheckResult {
	valid: Citation[];
	invalid: Citation[];
}

/** 引用必须来自本轮 items；同时校验 chunk_id、document_id 和 file_name 一致。 */
export function checkCitations(citations: Citation[], items: RetrievedChunk[]): CitationCheckResult {
	const byChunkId = new Map(items.map((item) => [item.chunkId, item]));
	const valid: Citation[] = [];
	const invalid: Citation[] = [];
	for (const citation of citations) {
		const item = byChunkId.get(citation.chunkId);
		if (!item || item.documentId !== citation.documentId || item.fileName !== citation.fileName) {
			invalid.push(citation);
			continue;
		}
		if (!valid.some((entry) => entry.chunkId === citation.chunkId)) valid.push(citation);
	}
	return { valid, invalid };
}

export interface ReportInput {
	requestId: string;
	diagnosis: RetrievalDiagnosis;
	diagnosisAvailable: boolean;
	items: RetrievedChunk[];
	answer: string;
	citations: Citation[];
	generationFindings: GenerationFinding[];
	suggestions: string[];
}

function computeReliability(input: {
	diagnosis: RetrievalDiagnosis;
	diagnosisAvailable: boolean;
	hasInvalidCitations: boolean;
	generationFindingCount: number;
}): Reliability {
	const { diagnosis } = input;
	if (diagnosis.findings.some((finding) => finding.code === "EVIDENCE_INSUFFICIENT")) return "insufficient_evidence";
	if (input.hasInvalidCitations) return "unreliable";
	if (diagnosis.status === "critical" || diagnosis.findings.some((finding) => finding.severity === "critical")) {
		return "unreliable";
	}
	if (!input.diagnosisAvailable) return "warning";
	if (diagnosis.status === "warning" || diagnosis.status === "insufficient_trace") return "warning";
	if (input.generationFindingCount > 0) return "warning";
	return "reliable";
}

function mergeSuggestions(diagnosis: RetrievalDiagnosis, agentSuggestions: string[]): string[] {
	const merged: string[] = [];
	for (const suggestion of [...diagnosis.findings.flatMap((finding) => finding.suggestions), ...agentSuggestions]) {
		const trimmed = suggestion.trim();
		if (trimmed.length === 0 || merged.includes(trimmed)) continue;
		merged.push(trimmed);
		if (merged.length === MAX_REPORT_SUGGESTIONS) break;
	}
	return merged;
}

/**
 * 合并 RAGDeck 确定性诊断与 Agent 语义判断，生成最终报告。
 * 非法引用会被剔除并记录为 CITATION_INVALID，绝不静默保留。
 */
export function buildReport(input: ReportInput): RagDiagnosticReport {
	const { valid, invalid } = checkCitations(input.citations, input.items);
	const generationFindings: GenerationFinding[] = [...input.generationFindings];
	if (invalid.length > 0) {
		generationFindings.unshift({
			code: "CITATION_INVALID",
			summary: `以下引用不属于本轮检索切片，已被移除：${invalid.map((entry) => entry.chunkId).join("、")}`,
			source: "pi_extension_rule",
		});
	}
	const reliability = computeReliability({
		diagnosis: input.diagnosis,
		diagnosisAvailable: input.diagnosisAvailable,
		hasInvalidCitations: invalid.length > 0,
		generationFindingCount: input.generationFindings.length,
	});
	const confidence = Math.min(input.diagnosis.confidence, CONFIDENCE_CAP[reliability]);
	return {
		requestId: input.requestId,
		answer: input.answer,
		citations: valid,
		reliability,
		retrievalFindings: input.diagnosis.findings,
		generationFindings,
		suggestions: mergeSuggestions(input.diagnosis, input.suggestions),
		confidence: Math.round(confidence * 100) / 100,
	};
}
