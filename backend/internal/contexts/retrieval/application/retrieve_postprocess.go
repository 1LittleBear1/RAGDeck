package application

import (
	"fmt"
	"strings"

	"github.com/cloudwego/eino/schema"
)

// AnnotateRetrieveDocs 为检索结果文档补充 collection、retriever_version、route 元数据。
// 从 handler 层迁入，属于检索后处理的 annotation 编排逻辑。
func AnnotateRetrieveDocs(docs []*schema.Document, collection, retrieverVersion string, useHybrid bool) {
	for _, doc := range docs {
		if doc == nil {
			continue
		}
		if doc.MetaData == nil {
			doc.MetaData = make(map[string]interface{})
		}
		doc.MetaData["collection"] = firstNonEmptyString(getStringMetadata(doc.MetaData, "collection"), collection)
		doc.MetaData["retriever_version"] = firstNonEmptyString(getStringMetadata(doc.MetaData, "retriever_version"), retrieverVersion)
		if getStringMetadata(doc.MetaData, "route") == "" {
			if useHybrid {
				doc.MetaData["route"] = "hybrid"
			} else {
				doc.MetaData["route"] = "dense"
			}
		}
	}
}

// ResolveEvidenceGateOutcome 解析证据门控结果。
// 若 metrics 已包含证据门控结果则直接返回，否则调用 EvaluateEvidenceGate 进行评估。
// 从 handler_refusal.go 迁入，属于 evidence gate 判定逻辑。
func ResolveEvidenceGateOutcome(query string, docs []*schema.Document, metrics SearchMetrics, cfg EvidenceGateConfig) EvidenceGateOutcome {
	if strings.TrimSpace(metrics.EvidenceGateResult) != "" {
		return EvidenceGateOutcome{
			Result:               metrics.EvidenceGateResult,
			RefusalReason:        metrics.RefusalReason,
			CitationSupportScore: metrics.CitationSupportScore,
			Error:                metrics.EvidenceGateError,
		}
	}
	return EvaluateEvidenceGate(query, docs, metrics, cfg)
}

// RefusalPayload 标准拒答载荷，与 handler 层 refusalPayload 保持 JSON 一致。
type RefusalPayload struct {
	Reason               string   `json:"reason"`
	Message              string   `json:"message"`
	Suggestions          []string `json:"suggestions,omitempty"`
	CitationSupportScore float64  `json:"citation_support_score,omitempty"`
}

// BuildStandardRefusalPayload 根据证据门控结果构建标准拒答载荷。
// 从 handler_refusal.go 迁入，属于 evidence gate 编排逻辑。
func BuildStandardRefusalPayload(outcome EvidenceGateOutcome) *RefusalPayload {
	if !outcome.Refused() {
		return nil
	}
	reasonLabel := NormalizeRefusalReason(outcome.RefusalReason)
	return &RefusalPayload{
		Reason:               outcome.RefusalReason,
		Message:              fmt.Sprintf("当前知识库证据不足，暂时不能可靠回答这个问题。触发原因：%s。", reasonLabel),
		Suggestions:          RefusalSuggestions(outcome.RefusalReason),
		CitationSupportScore: outcome.CitationSupportScore,
	}
}

// NormalizeRefusalReason 将拒答原因机器码转换为中文可读标签。
func NormalizeRefusalReason(reason string) string {
	switch strings.TrimSpace(reason) {
	case RefusalReasonNoRetrievalHit:
		return "未检索到可用证据"
	case RefusalReasonLowRerankConfidence:
		return "候选证据置信度不足"
	case RefusalReasonInsufficientCitationCover:
		return "引用覆盖不足"
	case RefusalReasonContradictoryEvidence:
		return "候选证据存在冲突"
	case RefusalReasonOutOfKBScope:
		return "问题超出知识库覆盖范围"
	default:
		if strings.TrimSpace(reason) == "" {
			return "证据校验未通过"
		}
		return strings.TrimSpace(reason)
	}
}

// RefusalSuggestions 根据拒答原因生成建议列表。
func RefusalSuggestions(reason string) []string {
	base := []string{
		"补充更相关的知识库文档后再试。",
		"把问题缩小到更具体的模块、版本或场景。",
	}
	switch strings.TrimSpace(reason) {
	case RefusalReasonNoRetrievalHit, RefusalReasonOutOfKBScope:
		return append(base, "确认问题是否属于当前知识库范围。")
	case RefusalReasonInsufficientCitationCover:
		return append(base, "优先上传包含明确章节、文件名或原始出处的材料。")
	case RefusalReasonContradictoryEvidence:
		return append(base, "补充权威版本文档，或明确你希望采用的规范来源。")
	default:
		return base
	}
}

// CitationCheckResult 引用检查结果，与 handler 层 citationCheckResponse 保持 JSON 一致。
type CitationCheckResult struct {
	Supported             bool     `json:"supported"`
	SupportScore          float64  `json:"support_score"`
	UnsupportedClaims     []string `json:"unsupported_claims,omitempty"`
	UnsupportedClaimCount int      `json:"unsupported_claim_count"`
	Version               string   `json:"version,omitempty"`
	LatencyMs             int64    `json:"latency_ms,omitempty"`
	Error                 string   `json:"error,omitempty"`
}

// BuildCitationCheckResponse 根据检索指标构建引用检查响应。
// 从 handler.go 迁入，属于 annotation 编排逻辑。
func BuildCitationCheckResponse(metrics SearchMetrics) *CitationCheckResult {
	if metrics.CitationCheckVersion == "" && metrics.CitationCheckLatencyMs == 0 && metrics.CitationCheckError == "" && metrics.UnsupportedClaimCount == 0 {
		return nil
	}
	return &CitationCheckResult{
		Supported:             metrics.CitationSupported,
		SupportScore:          metrics.CitationSupportScore,
		UnsupportedClaims:     append([]string(nil), metrics.UnsupportedClaims...),
		UnsupportedClaimCount: metrics.UnsupportedClaimCount,
		Version:               metrics.CitationCheckVersion,
		LatencyMs:             metrics.CitationCheckLatencyMs,
		Error:                 metrics.CitationCheckError,
	}
}

// ClassifyRewriteGainBucket 分类改写增益桶。
// 从 handler.go 迁入，resultStatus 参数使用 string 替代 model.RetrieveResultStatus。
func ClassifyRewriteGainBucket(metrics SearchMetrics, finalCount int, resultStatus string) string {
	if !metrics.RewriteApplied {
		return "not_applied"
	}
	switch resultStatus {
	case "error", "timeout":
		return "error"
	case "filtered_out":
		if strings.EqualFold(metrics.EvidenceGateResult, EvidenceGateResultRefused) {
			return "risk_refusal"
		}
		return "risk_filtered"
	}
	if finalCount <= 0 {
		return "risk_no_result"
	}
	if metrics.ModelRewriteApplied {
		return "model_gain_candidate"
	}
	if metrics.RouteRewriteDense != "" || metrics.RouteRewriteSparse != "" {
		return "route_gain_candidate"
	}
	return "gain_candidate"
}

// --- 通用辅助函数（从 handler 包迁入，供 application 层内部使用） ---

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func firstNonEmptyFloat(primary float64, fallback float64) float64 {
	if primary > 0 {
		return primary
	}
	return fallback
}

func maxInt(a int, b int) int {
	if b > a {
		return b
	}
	return a
}

func maxInt64(a int64, b int64) int64 {
	if b > a {
		return b
	}
	return a
}

func maxFloat64(a float64, b float64) float64 {
	if b > a {
		return b
	}
	return a
}

func boolValue(primary bool, fallback bool) bool {
	if primary {
		return true
	}
	return fallback
}
