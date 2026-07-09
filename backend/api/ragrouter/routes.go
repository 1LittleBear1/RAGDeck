package ragrouter

// phase3 HTTP 路由常量（第三轮 Wave 3b 从 internal/rag/phase3 迁入）。
// 属于接口层（HTTP 路由），按 DDD 分层规则不得放入 domain。
const (
	RetrievalDebugRoute       = "/retrieve/audit/:request_id/debug"
	LegacyRetrievalDebugRoute = "/retrieve/debug/:request_id"
	StrategyRoutePrefix       = "/strategy"
)
