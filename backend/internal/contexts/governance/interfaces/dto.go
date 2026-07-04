package interfaces

import "time"

// GateResponse 治理门响应 DTO，与历史 governanceGateResponse 结构一致。
// 用于保持 HTTP API 响应结构不变。
type GateResponse struct {
	GeneratedAt            time.Time `json:"generated_at"`
	Passed                 bool      `json:"passed"`
	CostGuardPassed        bool      `json:"cost_guard_passed"`
	AuditGuardPassed       bool      `json:"audit_guard_passed"`
	IndexGuardPassed       bool      `json:"index_guard_passed"`
	ExperimentGuardPassed  bool      `json:"experiment_guard_passed"`
	ReleaseGuardPassed     bool      `json:"release_guard_passed"`
	CollectionHealthScore  float64   `json:"collection_health_score"`
	AuditCoverageRate      float64   `json:"audit_coverage_rate"`
	RollbackSuccessRate    float64   `json:"rollback_success_rate"`
	StrategyRegressionRate float64   `json:"strategy_regression_rate"`
	CostPer1KQueries       float64   `json:"cost_per_1k_queries"`
	Risks                  []string  `json:"risks"`
}
