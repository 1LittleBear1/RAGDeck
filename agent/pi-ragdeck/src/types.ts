// RAGDeck 检索诊断扩展的严格类型定义。
// 所有类型对应 retrieval-diagnosis-v1 冻结契约，禁止 any / unknown[] 逃逸到模型侧。

/** RAGDeck 诊断问题码（由 RAGDeck 规则产生，Pi 不得新增或改名）。 */
export type RetrievalFindingCode =
	| "TRACE_INCOMPLETE"
	| "PIPELINE_DEGRADED"
	| "RERANK_DEMOTION"
	| "TOPK_TRUNCATION_RISK"
	| "EVIDENCE_INSUFFICIENT";

/** 问题所属检索阶段。 */
export type RetrievalFindingStage = "trace" | "pipeline" | "rerank" | "topk" | "evidence_gate";

/** 问题严重级别。 */
export type RetrievalFindingSeverity = "info" | "warning" | "critical";

/** RAGDeck 诊断总体状态。 */
export type RetrievalDiagnosisStatus = "healthy" | "warning" | "critical" | "insufficient_trace";

/** Evidence Gate 结果，空字符串表示未知。 */
export type EvidenceGateResult = "pass" | "refused" | "disabled" | "degraded_pass" | "";

/** Pi 最终报告可靠性等级。 */
export type Reliability = "reliable" | "warning" | "unreliable" | "insufficient_evidence";

/** 生成侧问题码，全部由 Agent 语义判断或 Pi 规则产生。 */
export type GenerationFindingCode =
	| "ANSWER_INCOMPLETE"
	| "ANSWER_UNSUPPORTED"
	| "ANSWER_SPECULATIVE"
	| "CITATION_INVALID";

/** 生成侧问题来源，必须显式区分模型判断与扩展规则判断。 */
export type GenerationFindingSource = "agent_model_judgment" | "pi_extension_rule";

/** 单条检索诊断问题。 */
export interface RetrievalFinding {
	code: RetrievalFindingCode;
	stage: RetrievalFindingStage;
	severity: RetrievalFindingSeverity;
	summary: string;
	evidence: string[];
	suggestions: string[];
	confidence: number;
}

/** compact 诊断摘要。 */
export interface RetrievalDiagnosisSummary {
	originalQuery: string;
	rewrittenQuery: string;
	candidateTopK: number;
	finalTopK: number;
	evidenceGateResult: EvidenceGateResult;
	degraded: boolean;
	stageDurationsMs: Record<string, number>;
}

/** GET /v1/retrieve/{request_id}/diagnosis?detail=compact 的解析结果。 */
export interface RetrievalDiagnosis {
	requestId: string;
	traceVersion: string;
	diagnosticVersion: string;
	status: RetrievalDiagnosisStatus;
	confidence: number;
	findings: RetrievalFinding[];
	summary: RetrievalDiagnosisSummary;
}

/** 本轮检索命中的单个切片。 */
export interface RetrievedChunk {
	chunkId: string;
	documentId: number;
	fileName: string;
	content: string;
	score: number | undefined;
}

/** POST /v1/retrieve 的解析结果。 */
export interface RetrieveResult {
	requestId: string;
	items: RetrievedChunk[];
}

/** 最终报告引用，字段固定为契约 3.4 定义。 */
export interface Citation {
	chunkId: string;
	documentId: number;
	fileName: string;
}

/** 生成侧语义判断。 */
export interface GenerationFinding {
	code: GenerationFindingCode;
	summary: string;
	source: GenerationFindingSource;
}

/** Pi 最终结构化报告，字段与契约 3.4 一一对应。 */
export interface RagDiagnosticReport {
	requestId: string;
	answer: string;
	citations: Citation[];
	reliability: Reliability;
	retrievalFindings: RetrievalFinding[];
	generationFindings: GenerationFinding[];
	suggestions: string[];
	confidence: number;
}
