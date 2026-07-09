package interfaces

// 治理上下文 HTTP API 路由前缀常量（与历史 governance 实现保持一致，不修改对外 wire value）。
// 属于接口层（HTTP 路由），按 DDD 分层规则不得放入 domain。
const (
	CostAPIPrefix       = "/api/admin/kb/cost"
	VectorAPIPrefix     = "/api/admin/kb/vector"
	AuditAPIPrefix      = "/api/admin/kb/audit"
	AlertsAPIPrefix     = "/api/admin/kb/alerts"
	ReportsAPIPrefix    = "/api/admin/kb/reports"
	GovernanceAPIPrefix = "/api/admin/kb/governance"
)
