package ragrouter

import (
	"context"
	"log"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	authhandler "interview-agents/api/handler/auth"
	kb "interview-agents/api/handler/kb"
	rag "interview-agents/api/handler/rag"
	authpkg "interview-agents/internal/auth"
	"interview-agents/internal/config"
	kbinfra "interview-agents/internal/contexts/kb/infrastructure"
	retrievalapp "interview-agents/internal/contexts/retrieval/application"
	retrievalinfra "interview-agents/internal/contexts/retrieval/infrastructure"
	"interview-agents/internal/middleware"
	"interview-agents/internal/service"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/route"
	"gorm.io/gorm"
)

var jwtManager *authpkg.JWTManager

// SetJWTManager 设置路由层使用的 JWT 管理器（在 Register 之前调用）
func SetJWTManager(m *authpkg.JWTManager) {
	jwtManager = m
	rag.SetInternalAgentJWTManager(m)
	authhandler.SetModelCenterJWTManager(m)
}

// Register wires the RAG admin and public retrieval routes.
// adminGroup is the /api/admin group with auth middleware already applied.
func Register(h *server.Hertz, adminGroup *route.RouterGroup) {
	// ── 认证路由：始终注册，不受 RAG 开关影响 ──
	log.Println("[RAG] Registering auth routes")
	// 公开路由（不需要认证）
	publicAuth := h.Group("/v1/auth")
	{
		publicAuth.POST("/register", authhandler.Register)
		publicAuth.POST("/login", authhandler.Login)
		publicAuth.POST("/refresh", authhandler.Refresh)
	}
	// 需要认证的路由
	// SEC-04: jwtManager 必须在 Register 前注入，否则受保护路由不得在无认证下降级注册（fail-fast）
	if jwtManager == nil {
		panic("[RAG] jwtManager not set, refusing to register protected auth routes (SEC-04)")
	}
	protectedAuth := h.Group("/v1/auth")
	protectedAuth.Use(middleware.JWTAuth(jwtManager))
	{
		protectedAuth.GET("/me", authhandler.Me)
		protectedAuth.PUT("/password", authhandler.ChangePassword)
		protectedAuth.POST("/agent-token", rag.IssueInternalAgentToken)
	}
	usageGroup := h.Group("/api/auth/model-center/usage")
	usageGroup.Use(middleware.JWTAuth(jwtManager))
	usageGroup.GET("/summary", authhandler.ModelUsageSummary)
	usageGroup.GET("/logs", authhandler.ModelUsageLogs)
	modelCenterGroup := h.Group("/v1/me")
	modelCenterGroup.Use(middleware.JWTAuth(jwtManager))
	{
		modelCenterGroup.GET("/model-providers", authhandler.ListModelProviders)
		modelCenterGroup.POST("/model-providers", authhandler.CreateModelProvider)
		modelCenterGroup.GET("/models", authhandler.ListUserModels)
		modelCenterGroup.POST("/models", authhandler.CreateUserModel)
		modelCenterGroup.PUT("/models/:id", authhandler.UpdateUserModel)
		modelCenterGroup.DELETE("/models/:id", authhandler.DeleteUserModel)
		modelCenterGroup.POST("/models/:id/test", authhandler.TestUserModel)
		modelCenterGroup.GET("/model-bindings", authhandler.ListModelBindings)
		modelCenterGroup.PUT("/model-bindings", authhandler.SaveModelBinding)
		modelCenterGroup.GET("/agent-diagnosis-snapshots", authhandler.ListAgentDiagnosisSnapshots)
		modelCenterGroup.POST("/agent-diagnosis-snapshots", authhandler.CreateAgentDiagnosisSnapshot)
		modelCenterGroup.GET("/agent-diagnosis-snapshots/:id", authhandler.GetAgentDiagnosisSnapshot)
		modelCenterGroup.DELETE("/agent-diagnosis-snapshots/:id", authhandler.DeleteAgentDiagnosisSnapshot)
	}
	h.GET("/v1/internal/agent-model", authhandler.GetPiAgentRuntimeConfig)

	// API Key 管理路由（需要 JWT 认证）
	if jwtManager != nil {
		log.Println("[RAG] Registering API key management routes")
		apiKeyGroup := h.Group("/v1/api-keys")
		apiKeyGroup.Use(middleware.JWTAuth(jwtManager))
		{
			apiKeyGroup.GET("", authhandler.ListAPIKeys)
			apiKeyGroup.POST("", authhandler.CreateAPIKey)
			apiKeyGroup.PUT("/:id", authhandler.UpdateAPIKey)
			apiKeyGroup.POST("/:id/rotate", authhandler.RotateAPIKey)
			apiKeyGroup.DELETE("/:id", authhandler.DeleteAPIKey)
		}

		log.Println("[RAG] Registering tenant routes")
		tenantGroup := h.Group("/v1/tenant")
		tenantGroup.Use(middleware.JWTAuth(jwtManager))
		{
			tenantGroup.GET("", authhandler.GetTenant)
			tenantGroup.GET("/usage", authhandler.GetTenantUsage)
		}
	}

	// ── RAG 相关路由：仅在 RAG 开启时注册 ──
	if !config.Global.RAG.Enabled {
		log.Println("[RAG] rag.enabled=false, skip RAG route registration")
		return
	}

	log.Println("[RAG] Registering knowledge base routes")
	registerKBGroup(h.Group("/api/kb"), false)
	registerKBGroup(adminGroup.Group("/kb"), true)
	adminGroup.GET("/answer/trajectories", kb.ListAnswerTrajectories)
	adminGroup.GET("/answer/trajectories/:request_id", kb.GetAnswerTrajectory)

	log.Println("[RAG] Registering v1 public RAG routes")
	sessions := h.Group("/api/v1/chat/sessions", middleware.JWTAuth(jwtManager))
	sessions.GET("", kb.ChatSessions)
	sessions.POST("", kb.ChatSessions)
	sessions.GET("/:id", kb.ChatSessions)
	sessions.PATCH("/:id", kb.ChatSessions)
	sessions.DELETE("/:id", kb.ChatSessions)
	publicShares := h.Group("/api/public/shares")
	publicShares.GET("/:token", kb.PublicKBShare)
	publicShares.POST("/:token/answer", kb.PublicKBShare)
	h.POST("/api/v1/answer/stream", middleware.JWTAuth(jwtManager), kb.AnswerStream)
	registerRAGPublicRoutes(h.Group(""))
}

func registerRAGPublicRoutes(r *route.RouterGroup) {
	v1 := r.Group("/v1")
	{
		// 全局中间件注入已验证的 JWT 身份，检索入口还支持 API Key 和短期 Agent 凭证。
		v1.POST("/retrieve", rag.Retrieve)
		v1.GET("/knowledge-bases", rag.ListKnowledgeBases)
		v1.GET("/docs/:doc_id/outline", rag.GetDocumentOutline)
		v1.GET("/docs/:doc_id/chunks/window", rag.GetDocumentChunkWindow)
		v1.GET("/ingest-jobs/:job_id", rag.GetIngestJob)
		v1.POST("/ingest-jobs/:job_id/cancel", rag.CancelIngestJob)
		v1.POST("/knowledge-bases/:kb_id/ingest", rag.IngestDocument)
		// 只读检索诊断接口，仅支持 API Key 认证，且要求 diagnosis:read 权限
		v1.GET("/retrieve/:request_id/diagnosis", rag.GetRetrieveDiagnosis)
	}
}

// InitAuthHandler initializes auth handler dependencies (call after DB is ready)
func InitAuthHandler(db *gorm.DB, cfg *config.Config) {
	authhandler.InitAuthHandler(db, cfg)
	authhandler.InitAPIKeyHandler(db)
	authhandler.InitAgentDiagnosisSnapshotHandler(db)
	if err := authhandler.InitModelCenterHandler(db); err != nil {
		log.Printf("[RAG] model center disabled: %v", err)
	}
}

// InitMCPPublicAPIHandler 将 API Key 认证和共享 KB 服务装配到外部接口。
func InitMCPPublicAPIHandler(db *gorm.DB, ingestQueueReady bool) {
	if db != nil {
		factory, err := kbinfra.SharedFactory()
		if err == nil {
			authenticator := service.NewAPIKeyAuthServiceFromDB(db)
			if ingestQueueReady {
				rag.InitMCPPublicAPIHandler(authenticator, factory.KBService(), factory.DocumentReadService(), factory.URLImportService(), factory.DocumentCommandService())
			} else {
				rag.InitMCPPublicAPIHandler(authenticator, factory.KBService(), factory.DocumentReadService(), nil, nil)
			}
			rag.InitMCPPublicTaskHandler(factory.JobService())
			return
		}
		log.Printf("外部知识库服务初始化失败：%v", err)
	}
	rag.InitMCPPublicAPIHandler(nil, nil, nil, nil, nil)
}

// InitRetrievalDiagnosisHandler 组装检索诊断接口依赖，是该接口的组合根。
// 在数据库就绪后调用：db 为空时不注入依赖，Handler 返回 503 SERVICE_UNAVAILABLE。
func InitRetrievalDiagnosisHandler(db *gorm.DB) {
	traces, audit, available := retrievalinfra.NewDiagnosisPorts(db)
	if !available {
		log.Println("[RAG] database is not ready, skip retrieval diagnosis wiring")
		rag.InitDiagnosisHandler(nil, nil)
		return
	}
	rag.InitDiagnosisHandler(
		service.NewAPIKeyAuthServiceFromDB(db),
		retrievalapp.NewDiagnosisService(traces, audit),
	)
}

func registerKBGroup(group *route.RouterGroup, adminOnly bool) {
	group.GET("/dashboard/stats", kb.GetDashboardStats)
	group.POST("/bases", kb.CreateKnowledgeBase)
	group.GET("/bases", kb.ListKnowledgeBases)
	group.DELETE("/bases/:kb_id", kb.DeleteKnowledgeBase)
	group.POST("/documents/upload", kb.UploadDocument)
	group.POST("/:kb_id/docs/import-url", kb.ImportURLDocument)
	group.GET("/documents", kb.ListDocuments)
	group.GET("/docs/:doc_id/outline", kb.GetDocumentOutline)
	if adminOnly {
		group.POST("/docs/:doc_id/outline/summarize", kb.SummarizeDocumentOutline)
	}
	group.GET("/docs/:doc_id/chunks/window", kb.GetDocumentChunkWindow)
	group.GET("/jobs", kb.ListJobs)
	group.GET("/jobs/:job_id", kb.GetJob)
	group.POST("/jobs/:job_id/retry", kb.RetryJob)
	group.POST("/jobs/:job_id/cancel", kb.CancelJob)
	group.DELETE("/documents/:document_id", kb.DeleteDocument)
	group.POST("/retrieve", kb.Retrieve)
	group.GET("/retrieve/audit/:request_id", kb.GetRetrieveAuditLog)
	group.GET(LegacyRetrievalDebugRoute, kb.GetRetrieveDebugView)
	group.GET(RetrievalDebugRoute, kb.GetRetrieveDebugView)
	group.GET("/retrieve/audit", kb.ListRetrieveAuditLogs)
	group.GET("/metrics/overview", kb.GetMetricsOverview)
	group.GET("/logs/ingest", kb.ListIngestLogs)
	group.GET("/logs/ingest/:job_id", kb.GetIngestLogDetail)
	group.POST("/ingest/pause", kb.PauseIngest)
	group.POST("/ingest/resume", kb.ResumeIngest)
	group.GET("/ingest/status", kb.GetIngestStatus)
	if adminOnly {
		group.POST("/:kb_id/shares", kb.ManageKBShares)
		group.GET("/:kb_id/shares", kb.ManageKBShares)
		group.DELETE("/:kb_id/shares/:share_id", kb.ManageKBShares)
		group.POST("/answers/stream", kb.AnswerStream)
		group.GET("/eval/datasets", kb.ListEvalDatasets)
		group.POST("/eval/datasets", kb.CreateEvalDataset)
		group.GET("/eval/datasets/:dataset_id/items", kb.ListEvalCases)
		group.POST("/eval/datasets/:dataset_id/items", kb.CreateEvalCase)
		group.POST("/eval/datasets/:dataset_id/items/import", kb.ImportEvalCases)
		group.GET("/eval/datasets/:dataset_id/items/export", kb.ExportEvalCases)
		group.POST("/eval/datasets/:dataset_id/validate", kb.ValidateEvalDataset)
		group.GET("/eval/runs", kb.ListEvalRuns)
		group.POST("/eval/runs", kb.CreateEvalRun)
		group.POST("/eval/judge/calibrations", kb.CalibrateShadowJudge)
		group.GET("/eval/judge/results/:result_id", kb.GetShadowJudgeResult)
		group.GET("/eval/runs/:run_id", kb.GetEvalRun)
		group.GET("/eval/runs/:run_id/report", kb.GetEvalReport)
		group.GET("/eval/runs/:run_id/cases", kb.ListEvalFailureCases)
		group.GET("/eval/runs/:run_id/report/export", kb.ExportEvalReport)
		group.GET("/quality/feedback", kb.ListQualityFeedback)
		group.POST("/quality/feedback", kb.CreateQualityFeedback)
		group.POST("/quality/feedback/:feedback_id/issues", kb.ConvertQualityFeedback)
		group.PATCH("/quality/issues/:issue_id/status", kb.TransitionQualityIssue)
		group.GET("/quality/issues/:issue_id/timeline", kb.ListQualityIssueTimeline)
		group.GET("/strategy/flags", kb.ListStrategyFlags)
		group.PATCH("/strategy/flags/:flag_key", kb.UpdateStrategyFlag)
		group.GET("/strategy/versions", kb.ListStrategyVersions)
		group.GET("/strategy/versions/:version_id", kb.GetStrategyVersion)
		group.POST("/strategy/rollback", kb.RollbackStrategy)
		group.GET("/strategy/impact", kb.GetStrategyImpact)
		group.GET("/strategy/gates", kb.GetStrategyGates)
		group.GET("/strategy/operations", kb.ListStrategyOperations)
		group.GET("/experiments", kb.ListExperiments)
		group.POST("/experiments", kb.SaveExperiment)
		group.POST("/experiments/:experiment_id/rollback", kb.RollbackExperiment)
		group.GET("/experiments/summary", kb.GetExperimentSummaries)
		group.GET("/index-lifecycle/registry", kb.ListIndexRegistry)
		group.POST("/index-lifecycle/register", kb.RegisterIndexFromConfig)
		group.POST("/index-lifecycle/build", kb.BuildCandidateIndex)
		group.GET("/index-lifecycle/health/:index_version", kb.GetIndexHealth)
		group.POST("/index-lifecycle/switch/:index_version", kb.SwitchActiveIndex)
		group.POST("/index-lifecycle/rollback", kb.RollbackActiveIndex)
		group.GET("/index-lifecycle/operations", kb.ListIndexOperations)
		group.GET("/cost/summary", kb.GetCostSummary)
		group.GET("/cost/timeseries", kb.GetCostTimeseries)
		group.GET("/cost/by-kb", kb.GetCostByKB)
		group.GET("/cost/by-strategy", kb.GetCostByStrategy)
		group.GET("/cost/by-model", kb.GetCostByModel)
		group.GET("/cost/high-cost-queries", kb.ListHighCostQueries)
		group.GET("/vector/collections", kb.ListVectorCollections)
		group.GET("/vector/collections/:name/health", kb.GetVectorCollectionHealth)
		group.GET("/vector/collections/:name/capacity", kb.GetVectorCollectionCapacity)
		group.POST("/vector/collections/:name/rebuild", kb.RebuildVectorCollection)
		group.POST("/vector/collections/:name/switch", kb.SwitchVectorCollection)
		group.POST("/vector/collections/:name/rollback", kb.RollbackVectorCollection)
		group.GET("/vector/operations", kb.ListVectorOperations)
		group.GET("/audit/events", kb.ListAuditEvents)
		group.GET("/audit/events/:event_id", kb.GetAuditEventDetail)
		group.POST("/audit/events/export", kb.ExportAuditEvents)
		group.GET("/alerts", kb.ListAlerts)
		group.PATCH("/alerts/:alert_id/ack", kb.AckAlert)
		group.PATCH("/alerts/:alert_id/resolve", kb.ResolveAlert)
		group.POST("/reports/weekly", kb.CreateWeeklyReport)
		group.GET("/reports/weekly", kb.ListWeeklyReports)
		group.GET("/reports/weekly/:report_id", kb.GetWeeklyReportDetail)
		group.POST("/reports/weekly/:report_id/export", kb.ExportWeeklyReport)
		group.GET("/weekly-report", kb.GetWeeklyReport)
		group.GET("/governance/gates", kb.GetGovernanceGate)
		group.POST("/governance/gates/check", kb.CheckGovernanceGates)
		group.GET("/governance/gate", kb.GetGovernanceGate)
		group.GET("/phase4/acceptance", kb.GetPhase4Acceptance)
		group.GET("/embedding-cache/gate", kb.GetEmbeddingCacheGate)
		group.GET("/embedding-cache/acceptance", kb.GetEmbeddingCacheAcceptance)
		group.GET("/embedding-cache/report", kb.GetEmbeddingCacheReport)
		group.GET("/semantic-cache/gate", kb.GetSemanticCacheGate)
		group.GET("/semantic-cache/acceptance", kb.GetSemanticCacheAcceptance)
		group.GET("/semantic-cache/report", kb.GetSemanticCacheReport)
		group.GET("/release/status", kb.GetReleaseStatus)
		group.POST("/releases", kb.CreateReleaseRequest)
		group.GET("/releases/:release_id", kb.GetReleaseRequest)
		group.POST("/releases/:release_id/transitions", kb.TransitionReleaseRequest)
		group.POST("/releases/:release_id/observations", kb.ObserveReleaseRequest)
		group.POST("/releases/:release_id/rollback", kb.RollbackReleaseRequest)
		group.GET("/release/summary", kb.GetReleaseSummary)
		group.POST("/release/rollback", kb.RollbackRelease)
		group.POST("/release/activate", kb.ActivateRelease)
	}
}

// authRateLimitEnvKey 是控制认证接口速率限制阈值的环境变量名（SEC-08）。
const authRateLimitEnvKey = "RAG_AUTH_RATE_LIMIT_PER_MIN"

// defaultAuthRateLimitPerMin 是未配置环境变量时的默认速率限制阈值（次/分钟）。
const defaultAuthRateLimitPerMin = 10

// authRateLimitState 是认证速率限制器的内部计数状态。
// 采用固定窗口算法：每个分钟窗口内允许 burst 次请求，超过返回 429。
type authRateLimitState struct {
	mu     sync.Mutex
	count  int
	window int64 // 当前窗口的 unix 分钟戳
	burst  int
}

// allow 判断当前请求是否放行。线程安全。
func (s *authRateLimitState) allow() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().Unix() / 60
	if now != s.window {
		// 进入新窗口，重置计数
		s.window = now
		s.count = 0
	}
	if s.count >= s.burst {
		return false
	}
	s.count++
	return true
}

// buildAuthRateLimiter 构建认证接口的速率限制中间件（SEC-08）。
// 阈值从环境变量 RAG_AUTH_RATE_LIMIT_PER_MIN 读取，默认 10/min。
// 超过阈值的请求返回 429 Too Many Requests。
func buildAuthRateLimiter() app.HandlerFunc {
	burst := defaultAuthRateLimitPerMin
	if v := os.Getenv(authRateLimitEnvKey); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			burst = n
		}
	}
	state := &authRateLimitState{burst: burst}
	return func(ctx context.Context, c *app.RequestContext) {
		if !state.allow() {
			c.JSON(http.StatusTooManyRequests, map[string]string{"error": "rate limit exceeded"})
			c.Abort()
			return
		}
		c.Next(ctx)
	}
}
