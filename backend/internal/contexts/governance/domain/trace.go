package domain

// TraceContext 治理追踪上下文，贯穿一次请求的治理元信息。
type TraceContext struct {
	ExperimentID      string `json:"experiment_id"`
	StrategyVersion   string `json:"strategy_version"`
	IndexVersion      string `json:"index_version"`
	CollectionVersion string `json:"collection_version"`
	CostTraceID       string `json:"cost_trace_id"`
	AuditTraceID      string `json:"audit_trace_id"`
	ReleaseID         string `json:"release_id"`
}
