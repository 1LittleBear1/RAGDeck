package domain

// 治理指标 key 常量（与历史 governance 实现保持一致，不修改对外 wire value）。
const (
	MetricQualityScore       = "quality_score"
	MetricCostPer1KQueries   = "cost_per_1k_queries"
	MetricAvgContextTokens   = "avg_context_tokens"
	MetricStrategyRegression = "strategy_regression_rate"
	MetricRollbackSuccess    = "rollback_success_rate"
	MetricAuditCoverage      = "audit_coverage_rate"
	MetricCollectionHealth   = "collection_health_score"
)

// phase4MetricKeys 治理上下文 phase4 指标 key 列表（只读）。
var phase4MetricKeys = []string{
	MetricQualityScore,
	MetricCostPer1KQueries,
	MetricAvgContextTokens,
	MetricStrategyRegression,
	MetricRollbackSuccess,
	MetricAuditCoverage,
	MetricCollectionHealth,
}

// MetricKeys 返回 phase4 指标 key 列表（副本）。
func MetricKeys() []string {
	return append([]string(nil), phase4MetricKeys...)
}
