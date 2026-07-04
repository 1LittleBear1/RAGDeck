package domain

import "strings"

// 证据门控结果常量。
const (
	EvidenceGateResultDisabled     = "disabled"
	EvidenceGateResultPass         = "pass"
	EvidenceGateResultRefused      = "refused"
	EvidenceGateResultDegradedPass = "degraded_pass"
)

// 拒答原因常量，记录证据门控拒绝的具体原因。
const (
	RefusalReasonNoRetrievalHit            = "No-Retrieval-Hit"
	RefusalReasonLowRerankConfidence       = "Low-Rerank-Confidence"
	RefusalReasonInsufficientCitationCover = "Insufficient-Citation-Coverage"
	RefusalReasonContradictoryEvidence     = "Contradictory-Evidence"
	RefusalReasonOutOfKBScope              = "Out-Of-KB-Scope"
)

// EvidenceGateResult 表示证据门控评估的领域结果。
type EvidenceGateResult struct {
	Result               string
	RefusalReason        string
	CitationSupportScore float64
	Error                string
}

// Refused 判断证据门控是否拒绝。
func (r EvidenceGateResult) Refused() bool {
	return strings.EqualFold(strings.TrimSpace(r.Result), EvidenceGateResultRefused)
}

// FusedCandidate 表示融合后、去重前的候选项，携带融合分数和路由贡献信息。
type FusedCandidate struct {
	Doc          CandidateDoc
	Key          string
	Score        float64
	PrimaryRoute string
	Strategy     string
}

// FusionPolicy 定义多路候选融合策略接口。
// 由 infrastructure 层实现，application 层通过此接口编排融合。
type FusionPolicy interface {
	// Fuse 对 dense 和 sparse 候选做归一化并生成统一主分。
	Fuse(dense, sparse []CandidateDoc) []FusedCandidate
}

// TopKPolicy 定义动态 TopK 决策策略接口。
// 由 infrastructure 层实现，application 层通过此接口决定最终保留数量。
type TopKPolicy interface {
	// Decide 根据查询和候选数量决定最终 TopK。
	Decide(query string, candidateTopK, requestedTopK int) RetrieveDecision
}

// EvidencePolicy 定义证据门控评估策略接口。
// 由 infrastructure 层实现，application 层通过此接口评估检索结果质量。
type EvidencePolicy interface {
	// Evaluate 评估检索结果的证据质量，返回门控结果。
	Evaluate(query string, candidates []CandidateDoc, decision RetrieveDecision) EvidenceGateResult
}

// RerankPolicy 定义重排策略接口。
// 由 infrastructure 层实现，application 层通过此接口对候选进行重排。
type RerankPolicy interface {
	// Rerank 对候选文档进行重排，返回重排后的候选和元数据。
	Rerank(query string, candidates []CandidateDoc) ([]CandidateDoc, RerankMeta, error)
}

// RerankMeta 包含重排过程的元数据，用于 metrics 和审计。
type RerankMeta struct {
	Model    string
	Version  string
	Fallback bool
	Reason   string
}
