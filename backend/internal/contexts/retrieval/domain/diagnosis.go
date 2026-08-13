package domain

import (
	"errors"
	"fmt"
	"strings"
)

// ErrTraceNotFound 表示在给定作用域内找不到检索 Trace。
// 跨租户、跨 API Key 访问也必须映射到该错误，避免泄露请求是否存在。
var ErrTraceNotFound = errors.New("retrieve trace not found")

const (
	// DiagnosticVersion 本阶段诊断契约版本，Pi 侧按该值校验，不得单方面修改。
	DiagnosticVersion = "retrieval-diagnosis-v1"
	// TraceVersionV2 当前 Debug Trace 版本。
	TraceVersionV2 = "trace-v2"
	// LegacyDebugTraceMissingReason 表示"缺少完整 Debug Trace"，只说明诊断信息不完整。
	// 该原因不得被判定为真实的检索链路降级；历史数据里可能存在 enabled=true 的旧记录，
	// 因此诊断规则必须显式忽略它。
	LegacyDebugTraceMissingReason = "legacy_debug_trace_missing"
)

// 诊断问题码（稳定枚举）。
const (
	FindingCodeTraceIncomplete      = "TRACE_INCOMPLETE"
	FindingCodePipelineDegraded     = "PIPELINE_DEGRADED"
	FindingCodeRerankDemotion       = "RERANK_DEMOTION"
	FindingCodeTopKTruncationRisk   = "TOPK_TRUNCATION_RISK"
	FindingCodeEvidenceInsufficient = "EVIDENCE_INSUFFICIENT"
)

// 诊断阶段。
const (
	FindingStageTrace        = "trace"
	FindingStagePipeline     = "pipeline"
	FindingStageRerank       = "rerank"
	FindingStageTopK         = "topk"
	FindingStageEvidenceGate = "evidence_gate"
)

// 严重级别。
const (
	SeverityInfo     = "info"
	SeverityWarning  = "warning"
	SeverityCritical = "critical"
)

// 诊断总体状态。
const (
	DiagnosisStatusHealthy           = "healthy"
	DiagnosisStatusWarning           = "warning"
	DiagnosisStatusCritical          = "critical"
	DiagnosisStatusInsufficientTrace = "insufficient_trace"
)

// compact 响应的长度与数量上限，避免泄露完整候选正文。
const (
	MaxQueryRunes      = 500
	MaxEvidenceRunes   = 300
	MaxEvidenceCount   = 5
	MaxSuggestionCount = 3
)

const (
	// healthyConfidence 无 finding 且 Trace 完整时的固定总体置信度。
	healthyConfidence = 0.80
	// topKScoreGapThreshold TopK 边界候选分差阈值。
	topKScoreGapThreshold = 0.05
	// 各规则的固定置信度，全部由规则给出，不采用模型自报值。
	traceIncompleteConfidence      = 1.00
	pipelineDegradedConfidence     = 1.00
	rerankDemotionConfidence       = 0.85
	topKTruncationConfidence       = 0.80
	evidenceInsufficientConfidence = 1.00
)

// TraceScope 诊断读取作用域，必须同时限定租户、API Key 和 request_id。
type TraceScope struct {
	TenantID  uint64
	APIKeyID  uint64
	RequestID string
}

// TraceRecord 带作用域查询到的检索日志最小投影，不含候选正文。
type TraceRecord struct {
	RequestID  string
	KBIDs      []uint64
	RawTrace   string
	FinalCount int
	UserID     uint
}

// DiagnosisAuditEvent 诊断读取审计事件。
type DiagnosisAuditEvent struct {
	RequestID    string
	TenantID     uint64
	APIKeyID     uint64
	UserID       uint
	KBIDs        []uint64
	Status       string
	FindingCodes []string
	Result       string
}

// DiagnosisCandidate 诊断用候选快照，只保留排名判断必需字段，不含正文与 metadata。
type DiagnosisCandidate struct {
	ChunkID string
	Score   float64
}

// TraceSnapshot 诊断输入快照，由 application 层从 Debug Trace 转换而来。
// Domain 只依赖该纯数据结构，不感知 GORM 模型与 JSON 结构。
type TraceSnapshot struct {
	RequestID          string
	TraceVersion       string
	DebugAvailable     bool
	ContractGaps       []string
	DegradationEnabled bool
	DegradationReason  string
	RouteErrors        []string
	RerankFallback     bool
	RerankReason       string
	RerankBefore       []DiagnosisCandidate
	RerankAfter        []DiagnosisCandidate
	CandidateScores    []float64
	CandidateCount     int
	CandidateTopK      int
	FinalTopK          int
	TruncateReason     string
	EvidenceGateResult string
	RefusalReason      string
	FinalCount         int
	OriginalQuery      string
	RewrittenQuery     string
	StageDurations     map[string]int64
}

// RetrievalFinding 单条检索诊断结论。
type RetrievalFinding struct {
	Code        string
	Stage       string
	Severity    string
	Summary     string
	Evidence    []string
	Suggestions []string
	Confidence  float64
}

// DiagnosisSummary compact 诊断摘要。
type DiagnosisSummary struct {
	OriginalQuery      string
	RewrittenQuery     string
	CandidateTopK      int
	FinalTopK          int
	EvidenceGateResult string
	Degraded           bool
	StageDurationsMs   map[string]int64
}

// RetrievalDiagnosis 单次检索的确定性诊断结果。
type RetrievalDiagnosis struct {
	RequestID         string
	TraceVersion      string
	DiagnosticVersion string
	Status            string
	Confidence        float64
	Findings          []RetrievalFinding
	Summary           DiagnosisSummary
}

// DiagnoseRetrieval 执行纯规则诊断，不做任何 IO，也不重新计算离线指标。
func DiagnoseRetrieval(snapshot TraceSnapshot) RetrievalDiagnosis {
	findings := make([]RetrievalFinding, 0, 5)
	for _, rule := range []func(TraceSnapshot) (RetrievalFinding, bool){
		diagnoseTrace,
		diagnosePipeline,
		diagnoseRerank,
		diagnoseTopK,
		diagnoseEvidence,
	} {
		if finding, ok := rule(snapshot); ok {
			findings = append(findings, normalizeFinding(finding))
		}
	}

	return RetrievalDiagnosis{
		RequestID:         strings.TrimSpace(snapshot.RequestID),
		TraceVersion:      strings.TrimSpace(snapshot.TraceVersion),
		DiagnosticVersion: DiagnosticVersion,
		Status:            resolveStatus(findings),
		Confidence:        resolveConfidence(findings),
		Findings:          findings,
		Summary: DiagnosisSummary{
			OriginalQuery:      TruncateRunes(snapshot.OriginalQuery, MaxQueryRunes),
			RewrittenQuery:     TruncateRunes(snapshot.RewrittenQuery, MaxQueryRunes),
			CandidateTopK:      snapshot.CandidateTopK,
			FinalTopK:          snapshot.FinalTopK,
			EvidenceGateResult: strings.TrimSpace(snapshot.EvidenceGateResult),
			Degraded:           IsRealDegradation(snapshot),
			StageDurationsMs:   sanitizeStageDurations(snapshot.StageDurations),
		},
	}
}

// diagnoseTrace 规则一：Trace 不存在、debug_available=false 或 contract_gaps 非空。
func diagnoseTrace(snapshot TraceSnapshot) (RetrievalFinding, bool) {
	gaps := nonEmptyStrings(snapshot.ContractGaps)
	if snapshot.DebugAvailable && len(gaps) == 0 {
		return RetrievalFinding{}, false
	}

	evidence := make([]string, 0, 2)
	if !snapshot.DebugAvailable {
		evidence = append(evidence, "debug_available=false，本次请求未保存完整 Debug Trace")
	}
	if len(gaps) > 0 {
		evidence = append(evidence, "Trace 缺失字段："+strings.Join(gaps, "、"))
	}

	return RetrievalFinding{
		Code:     FindingCodeTraceIncomplete,
		Stage:    FindingStageTrace,
		Severity: SeverityWarning,
		Summary:  "本次检索的 Trace 不完整，诊断结论仅覆盖已保存的事实",
		Evidence: evidence,
		Suggestions: []string{
			"在开启完整 Debug Trace 后重放同一查询再复核",
			"确认该请求是否为旧版本遗留请求",
		},
		Confidence: traceIncompleteConfidence,
	}, true
}

// IsRealDegradation 判断本次检索是否发生真实的链路降级。
// "缺少完整 Debug Trace"（legacy_debug_trace_missing）只代表诊断信息不完整，
// 不代表检索链路降级，因此必须排除；真正的 Reranker fallback、组件异常和超时仍算降级。
func IsRealDegradation(snapshot TraceSnapshot) bool {
	if !snapshot.DegradationEnabled {
		return false
	}
	return strings.TrimSpace(snapshot.DegradationReason) != LegacyDebugTraceMissingReason
}

// diagnosePipeline 规则二：降级开启、任一路由报错或 Reranker fallback。
// "缺少完整 Debug Trace"不属于真实降级，只能由 TRACE_INCOMPLETE 表达，这里必须忽略。
func diagnosePipeline(snapshot TraceSnapshot) (RetrievalFinding, bool) {
	routeErrors := nonEmptyStrings(snapshot.RouteErrors)
	degraded := IsRealDegradation(snapshot)
	if !degraded && len(routeErrors) == 0 && !snapshot.RerankFallback {
		return RetrievalFinding{}, false
	}

	evidence := make([]string, 0, 3)
	if degraded {
		reason := strings.TrimSpace(snapshot.DegradationReason)
		if reason == "" {
			reason = "未提供降级原因"
		}
		evidence = append(evidence, "检索链路已降级，原因："+reason)
	}
	for _, routeError := range routeErrors {
		evidence = append(evidence, "检索路由报错："+routeError)
	}
	if snapshot.RerankFallback {
		reason := strings.TrimSpace(snapshot.RerankReason)
		if reason == "" {
			reason = "未提供 fallback 原因"
		}
		evidence = append(evidence, "Reranker 已 fallback，原因："+reason)
	}

	return RetrievalFinding{
		Code:     FindingCodePipelineDegraded,
		Stage:    FindingStagePipeline,
		Severity: SeverityCritical,
		Summary:  "检索链路发生降级或部分路由失败，本次结果不代表正常检索质量",
		Evidence: evidence,
		Suggestions: []string{
			"确认降级来源恢复后重新执行同一查询",
			"在 Baseline/Candidate 评测中复核该策略的真实表现",
		},
		Confidence: pipelineDegradedConfidence,
	}, true
}

// diagnoseRerank 规则三：Rerank 前进入 final_top_k 的候选，Rerank 后被挤出或消失。
// Rerank 数组缺失时不猜测，直接跳过。
func diagnoseRerank(snapshot TraceSnapshot) (RetrievalFinding, bool) {
	finalTopK := snapshot.FinalTopK
	if finalTopK <= 0 || len(snapshot.RerankBefore) == 0 || len(snapshot.RerankAfter) == 0 {
		return RetrievalFinding{}, false
	}

	afterRanks := make(map[string]int, len(snapshot.RerankAfter))
	for index, candidate := range snapshot.RerankAfter {
		chunkID := strings.TrimSpace(candidate.ChunkID)
		if chunkID == "" {
			continue
		}
		if _, exists := afterRanks[chunkID]; !exists {
			afterRanks[chunkID] = index + 1
		}
	}

	evidence := make([]string, 0, MaxEvidenceCount)
	for index, candidate := range snapshot.RerankBefore {
		beforeRank := index + 1
		if beforeRank > finalTopK {
			break
		}
		chunkID := strings.TrimSpace(candidate.ChunkID)
		if chunkID == "" {
			continue
		}
		afterRank, exists := afterRanks[chunkID]
		switch {
		case !exists:
			evidence = append(evidence, fmt.Sprintf(
				"chunk_id=%s Rerank 前排名 %d，Rerank 后从候选中消失", chunkID, beforeRank))
		case afterRank > finalTopK:
			evidence = append(evidence, fmt.Sprintf(
				"chunk_id=%s Rerank 前排名 %d，Rerank 后排名 %d，超出 final_top_k=%d",
				chunkID, beforeRank, afterRank, finalTopK))
		}
	}
	if len(evidence) == 0 {
		return RetrievalFinding{}, false
	}

	return RetrievalFinding{
		Code:     FindingCodeRerankDemotion,
		Stage:    FindingStageRerank,
		Severity: SeverityWarning,
		Summary:  "Rerank 把原本进入上下文的候选挤出了 final_top_k，存在相关内容丢失风险",
		Evidence: evidence,
		Suggestions: []string{
			"对该查询构造评测用例，比较 Rerank 开关的 Baseline/Candidate 指标",
			"复核 Reranker 版本与打分阈值",
		},
		Confidence: rerankDemotionConfidence,
	}, true
}

// diagnoseTopK 规则四：候选数大于 final_top_k，且边界分差不大于阈值或存在截断原因。
func diagnoseTopK(snapshot TraceSnapshot) (RetrievalFinding, bool) {
	finalTopK := snapshot.FinalTopK
	if finalTopK <= 0 {
		return RetrievalFinding{}, false
	}

	candidateCount := snapshot.CandidateCount
	if candidateCount == 0 {
		candidateCount = len(snapshot.CandidateScores)
	}
	if candidateCount == 0 {
		candidateCount = snapshot.CandidateTopK
	}
	if candidateCount <= finalTopK {
		return RetrievalFinding{}, false
	}

	evidence := make([]string, 0, MaxEvidenceCount)
	evidence = append(evidence, fmt.Sprintf(
		"候选数为 %d，最终仅保留 %d 条", candidateCount, finalTopK))

	gapTriggered := false
	if len(snapshot.CandidateScores) > finalTopK {
		gap := snapshot.CandidateScores[finalTopK-1] - snapshot.CandidateScores[finalTopK]
		if gap < 0 {
			gap = -gap
		}
		if gap <= topKScoreGapThreshold {
			gapTriggered = true
			evidence = append(evidence, fmt.Sprintf(
				"第 %d 与第 %d 名候选分差为 %.3f，不大于阈值 %.2f",
				finalTopK, finalTopK+1, gap, topKScoreGapThreshold))
		}
	}

	truncateReason := strings.TrimSpace(snapshot.TruncateReason)
	if truncateReason != "" {
		evidence = append(evidence, "截断原因："+truncateReason)
	}
	if !gapTriggered && truncateReason == "" {
		return RetrievalFinding{}, false
	}

	return RetrievalFinding{
		Code:     FindingCodeTopKTruncationRisk,
		Stage:    FindingStageTopK,
		Severity: SeverityWarning,
		Summary:  "相关候选可能在 TopK 边界被截断",
		Evidence: evidence,
		Suggestions: []string{
			"提高 candidate_top_k 或 final_top_k 后运行 Baseline/Candidate 评测",
			"复核 Reranker 的边界排序",
		},
		Confidence: topKTruncationConfidence,
	}, true
}

// diagnoseEvidence 规则五：Evidence Gate 拒答，或结果为空且存在拒答原因。
func diagnoseEvidence(snapshot TraceSnapshot) (RetrievalFinding, bool) {
	gateResult := strings.TrimSpace(snapshot.EvidenceGateResult)
	refusalReason := strings.TrimSpace(snapshot.RefusalReason)
	refused := strings.EqualFold(gateResult, "refused")
	emptyWithReason := snapshot.FinalCount == 0 && refusalReason != ""
	if !refused && !emptyWithReason {
		return RetrievalFinding{}, false
	}

	evidence := make([]string, 0, 2)
	if refused {
		evidence = append(evidence, "Evidence Gate 结果为 refused")
	}
	if refusalReason != "" {
		evidence = append(evidence, "拒答原因："+refusalReason)
	}
	if snapshot.FinalCount == 0 {
		evidence = append(evidence, "本次检索最终上下文为空")
	}

	return RetrievalFinding{
		Code:     FindingCodeEvidenceInsufficient,
		Stage:    FindingStageEvidenceGate,
		Severity: SeverityCritical,
		Summary:  "本次检索证据不足，不能基于当前切片给出确定结论",
		Evidence: evidence,
		Suggestions: []string{
			"确认知识库是否已收录该问题所需文档",
			"把该查询登记为评测用例后再调整证据门控阈值",
		},
		Confidence: evidenceInsufficientConfidence,
	}, true
}

// resolveStatus 按固定优先级计算总体状态：critical > warning > insufficient_trace > healthy。
// 唯一 finding 为 TRACE_INCOMPLETE 时状态为 insufficient_trace。
func resolveStatus(findings []RetrievalFinding) string {
	if len(findings) == 0 {
		return DiagnosisStatusHealthy
	}
	hasCritical := false
	hasWarning := false
	for _, finding := range findings {
		switch finding.Severity {
		case SeverityCritical:
			hasCritical = true
		case SeverityWarning:
			hasWarning = true
		}
	}
	if hasCritical {
		return DiagnosisStatusCritical
	}
	if len(findings) == 1 && findings[0].Code == FindingCodeTraceIncomplete {
		return DiagnosisStatusInsufficientTrace
	}
	if hasWarning {
		return DiagnosisStatusWarning
	}
	return DiagnosisStatusHealthy
}

// resolveConfidence 无 finding 时固定 0.80；否则取最高严重级别 findings 中的最高置信度。
func resolveConfidence(findings []RetrievalFinding) float64 {
	if len(findings) == 0 {
		return healthyConfidence
	}
	topSeverity := 0
	confidence := 0.0
	for _, finding := range findings {
		weight := severityWeight(finding.Severity)
		switch {
		case weight > topSeverity:
			topSeverity = weight
			confidence = finding.Confidence
		case weight == topSeverity && finding.Confidence > confidence:
			confidence = finding.Confidence
		}
	}
	return confidence
}

func severityWeight(severity string) int {
	switch severity {
	case SeverityCritical:
		return 3
	case SeverityWarning:
		return 2
	case SeverityInfo:
		return 1
	default:
		return 0
	}
}

// normalizeFinding 收敛证据与建议的数量和长度，确保 compact 响应稳定。
func normalizeFinding(finding RetrievalFinding) RetrievalFinding {
	evidence := make([]string, 0, MaxEvidenceCount)
	for _, item := range nonEmptyStrings(finding.Evidence) {
		if len(evidence) >= MaxEvidenceCount {
			break
		}
		evidence = append(evidence, TruncateRunes(item, MaxEvidenceRunes))
	}

	suggestions := make([]string, 0, MaxSuggestionCount)
	for _, item := range nonEmptyStrings(finding.Suggestions) {
		if len(suggestions) >= MaxSuggestionCount {
			break
		}
		suggestions = append(suggestions, TruncateRunes(item, MaxEvidenceRunes))
	}

	finding.Evidence = evidence
	finding.Suggestions = suggestions
	finding.Summary = TruncateRunes(finding.Summary, MaxEvidenceRunes)
	return finding
}

// TruncateRunes 按 Unicode 字符安全截断，不破坏多字节字符。
func TruncateRunes(value string, limit int) string {
	trimmed := strings.TrimSpace(value)
	if limit <= 0 {
		return ""
	}
	runes := []rune(trimmed)
	if len(runes) <= limit {
		return trimmed
	}
	return string(runes[:limit])
}

func nonEmptyStrings(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			continue
		}
		result = append(result, trimmed)
	}
	return result
}

// sanitizeStageDurations 过滤负数耗时，保证契约中的非负整数约束。
func sanitizeStageDurations(durations map[string]int64) map[string]int64 {
	result := make(map[string]int64, len(durations))
	for key, value := range durations {
		name := strings.TrimSpace(key)
		if name == "" || value < 0 {
			continue
		}
		result[name] = value
	}
	return result
}
