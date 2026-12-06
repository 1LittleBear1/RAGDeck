package kb

import (
	"context"
	"strings"

	"interview-agents/api/response"
	"interview-agents/internal/config"
	govapplication "interview-agents/internal/contexts/governance/application"
	ingestcontrol "interview-agents/internal/contexts/governance/application/ingestcontrol"
	obs "interview-agents/internal/contexts/governance/application/observability"
	governanceinfra "interview-agents/internal/contexts/governance/infrastructure"
	myerrors "interview-agents/internal/errors"
	"interview-agents/internal/middleware"
	"interview-agents/internal/model"
	"interview-agents/internal/observability/metrics"

	"github.com/cloudwego/hertz/pkg/app"
)

func requireAdmin(ctx context.Context, c *app.RequestContext) bool {
	if middleware.GetUserID(c) == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return false
	}
	role := strings.ToLower(strings.TrimSpace(middleware.GetUserRole(c)))
	if role != "admin" && role != "owner" {
		response.Error(ctx, c, 403, "admin role required")
		return false
	}
	return true
}

// GetRetrieveAuditLog 处理查询单条检索审计日志的请求。
// 请求：需登录，路径参数 request_id；调用 obs.RetrieveLog 查询，
// 日志不存在返回 404，成功返回 KBRetrieveLog 原始记录。
func GetRetrieveAuditLog(ctx context.Context, c *app.RequestContext) {
	userID := middleware.GetUserID(c)
	if userID == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}

	requestID := strings.TrimSpace(c.Param("request_id"))
	if requestID == "" {
		response.BadRequest(ctx, c, "request_id is required")
		return
	}

	logEntry, err := obs.RetrieveLog(requestID)
	if err != nil {
		if obs.IsNotFound(err) {
			response.NotFound(ctx, c, "retrieve log not found")
			return
		}
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to get retrieve log", err))
		return
	}

	response.Success(ctx, c, logEntry)
}

// GetRetrieveDebugView 处理查询检索调试视图的请求。
// 请求：需登录，路径参数 request_id；先尝试从日志中解码已存储的 debug trace，
// 若不存在则从日志字段重建，返回 retrievalapp.DebugTraceResponse。
func GetRetrieveDebugView(ctx context.Context, c *app.RequestContext) {
	userID := middleware.GetUserID(c)
	if userID == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}

	requestID := strings.TrimSpace(c.Param("request_id"))
	if requestID == "" {
		response.BadRequest(ctx, c, "request_id is required")
		return
	}

	logEntry, err := obs.RetrieveLog(requestID)
	if err != nil {
		if obs.IsNotFound(err) {
			response.NotFound(ctx, c, "retrieve log not found")
			return
		}
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to get retrieve debug trace", err))
		return
	}

	trace, err := obs.DebugView(logEntry)
	if err != nil {
		response.ErrorFromErr(ctx, c, err)
		return
	}
	response.Success(ctx, c, trace)
}

// retrieveAuditListResponse 检索审计日志分页列表响应。
type retrieveAuditListResponse struct {
	Items    []*model.KBRetrieveLog `json:"items"`     // 日志列表
	Total    int64                  `json:"total"`     // 总条数
	Page     int                    `json:"page"`      // 当前页码
	PageSize int                    `json:"page_size"` // 每页条数
}

type ingestLogDetailResponse struct {
	Job           *model.KBIngestJob         `json:"job"`            // 入库任务详情
	OperationLogs []*model.KBJobOperationLog `json:"operation_logs"` // 操作日志列表
}

// ListRetrieveAuditLogs 处理分页列出检索审计日志的请求。
// 请求：需登录，支持 kb_id、result_status、start_time、end_time、query_keyword、request_id 过滤，
// page、page_size 经 getPagination 规范化（FUNC-02 上限 100）。
// 调用 obs.RetrieveLogs 分页读取检索日志，
// 返回 retrieveAuditListResponse。
//
// PERF-01：本接口使用单次 ListWithFilter 查询同时获取分页数据与 total，无 N+1 问题。
func ListRetrieveAuditLogs(ctx context.Context, c *app.RequestContext) {
	userID := middleware.GetUserID(c)
	if userID == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}

	page, pageSize := getPagination(c)

	var kbID *uint64
	kbIDRaw := strings.TrimSpace(string(c.Query("kb_id")))
	if kbIDRaw != "" {
		parsed, err := parseUint64(kbIDRaw, "kb_id")
		if err != nil {
			response.BadRequest(ctx, c, err.Error())
			return
		}
		kbID = &parsed
	}

	statusRaw := strings.TrimSpace(string(c.Query("result_status")))
	var status *model.RetrieveResultStatus
	if statusRaw != "" {
		parsed, ok := model.ParseRetrieveResultStatus(statusRaw)
		if !ok {
			response.BadRequest(ctx, c, "result_status is invalid")
			return
		}
		status = &parsed
	}

	startTime, err := parseOptionalRFC3339Query(c, "start_time")
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}
	endTime, err := parseOptionalRFC3339Query(c, "end_time")
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}
	if startTime != nil && endTime != nil && startTime.After(*endTime) {
		response.BadRequest(ctx, c, "start_time cannot be later than end_time")
		return
	}

	queryKeywordRaw := strings.TrimSpace(string(c.Query("query_keyword")))
	var queryKeyword *string
	if queryKeywordRaw != "" {
		queryKeyword = &queryKeywordRaw
	}

	requestIDRaw := strings.TrimSpace(string(c.Query("request_id")))
	var requestID *string
	if requestIDRaw != "" {
		requestID = &requestIDRaw
	}

	items, total, err := obs.RetrieveLogs(model.KBRetrieveLogListFilter{
		UserID:       &userID,
		KBID:         kbID,
		ResultStatus: status,
		StartTime:    startTime,
		EndTime:      endTime,
		QueryKeyword: queryKeyword,
		RequestID:    requestID,
		Page:         page,
		PageSize:     pageSize,
	})
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to list retrieve logs", err))
		return
	}

	response.Success(ctx, c, retrieveAuditListResponse{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	})
}

// GetMetricsOverview 处理获取指标概览的请求。
// 请求：需登录，查询参数 range（1h/24h/7d，默认 24h）和可选 kb_id；
// 按时间窗口加载检索日志、成本追踪和入库任务，聚合生成多维指标时序数据，
// 返回 metricsOverviewResponse（含成功率、请求量、P95、空结果率、成本等）。
func GetMetricsOverview(ctx context.Context, c *app.RequestContext) {
	if middleware.GetUserID(c) == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}

	var kbID *uint64
	kbIDRaw := strings.TrimSpace(string(c.Query("kb_id")))
	if kbIDRaw != "" {
		parsed, err := parseUint64(kbIDRaw, "kb_id")
		if err != nil {
			response.BadRequest(ctx, c, err.Error())
			return
		}
		kbID = &parsed
	}

	rangeName := strings.TrimSpace(string(c.Query("range")))
	if rangeName == "" {
		rangeName = "24h"
	}
	window, bucketSize, bucketCount, ok := resolveMetricsOverviewRange(rangeName)
	if !ok {
		response.BadRequest(ctx, c, "range must be one of 1h, 24h, 7d")
		return
	}

	out, err := obs.Overview(rangeName, kbID, window, bucketSize, bucketCount)
	if err != nil {
		response.ErrorFromErr(ctx, c, err)
		return
	}
	response.Success(ctx, c, out)
}

// PERF-01：本接口使用单次 Count + 单次 Find，无 N+1 问题。
func ListIngestLogs(ctx context.Context, c *app.RequestContext) {
	userID := middleware.GetUserID(c)
	if userID == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}
	tenantID := getCurrentTenantID(c)

	var kbID *uint64
	kbIDRaw := strings.TrimSpace(string(c.Query("kb_id")))
	if kbIDRaw != "" {
		parsed, err := parseUint64(kbIDRaw, "kb_id")
		if err != nil {
			response.BadRequest(ctx, c, err.Error())
			return
		}
		kbID = &parsed
		if _, err := mustKnowledgeBaseExistForActor(c, parsed); err != nil {
			response.ErrorFromErr(ctx, c, err)
			return
		}
	}

	var status *model.KBIngestJobStatus
	statusRaw := strings.TrimSpace(string(c.Query("status")))
	if statusRaw != "" {
		parsed, ok := model.ParseKBIngestJobStatus(statusRaw)
		if !ok {
			response.BadRequest(ctx, c, "status is invalid")
			return
		}
		status = &parsed
	}

	errorCodeRaw := strings.TrimSpace(string(c.Query("error_code")))
	var errorCode *string
	if errorCodeRaw != "" {
		errorCode = &errorCodeRaw
	}

	startTime, err := parseOptionalRFC3339Query(c, "start_time")
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}
	endTime, err := parseOptionalRFC3339Query(c, "end_time")
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}
	if startTime != nil && endTime != nil && startTime.After(*endTime) {
		response.BadRequest(ctx, c, "start_time cannot be later than end_time")
		return
	}

	page, pageSize := getPagination(c)
	items, total, err := obs.IngestLogs(tenantID, userID, kbID, status, errorCode, startTime, endTime, page, pageSize)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to list ingest logs", err))
		return
	}

	response.Success(ctx, c, jobListResponse{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	})
}

// GetIngestLogDetail 处理查询单个入库任务详情的请求。
// 请求：需登录，路径参数 job_id；校验 actor 访问权限后加载任务及其操作日志，
// 返回 ingestLogDetailResponse（job + operation_logs）。
func GetIngestLogDetail(ctx context.Context, c *app.RequestContext) {
	if middleware.GetUserID(c) == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}

	jobID, err := parseUint64(c.Param("job_id"), "job_id")
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}

	job, err := mustJobExistForActor(c, jobID)
	if err != nil {
		response.ErrorFromErr(ctx, c, err)
		return
	}

	operationLogs, err := obs.OperationLogs(jobID)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to get ingest operation logs", err))
		return
	}

	response.Success(ctx, c, ingestLogDetailResponse{
		Job:           job,
		OperationLogs: operationLogs,
	})
}

// GetReleaseStatus 处理获取发布状态的请求。
// 请求：需管理员权限；调用 ReleaseGovernanceService().GetReleaseStatus 获取当前发布阶段和配置，
// 返回发布状态详情。
func GetReleaseStatus(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	svc := governanceinfra.NewReleaseGovernanceService()
	response.Success(ctx, c, svc.GetReleaseStatus(ctx, config.Global.RAG))
}

// RollbackRelease 处理回滚发布的请求。
// 请求：需管理员权限，查询参数或表单字段 reason（默认 manual_rollback）；
// 调用 ReleaseGovernanceService().RollbackRelease 回滚到 Phase1，记录 metrics，返回回滚结果。
func RollbackRelease(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	// 旧端点仅为兼容历史调用；新发布必须使用带 release_id 的受控工作流。
	c.Header("Deprecation", "true")
	c.Header("Link", "</api/admin/kb/releases/{release_id}/rollback>; rel=successor-version")

	userID := middleware.GetUserID(c)
	reason := firstNonEmptyString(strings.TrimSpace(string(c.Query("reason"))), strings.TrimSpace(c.PostForm("reason")), "manual_rollback")
	svc := governanceinfra.NewReleaseGovernanceService()
	result := svc.RollbackRelease(ctx, reason, userID)
	metrics.ObserveReleaseRollback("rollback", govapplication.ReleaseStagePhase1)
	response.Success(ctx, c, result)
}

// ActivateRelease 处理激活发布的请求。
// 请求：需管理员权限；调用 ReleaseGovernanceService().ActivateRelease 推进到下一发布阶段，
// 记录 metrics，返回激活结果。
func ActivateRelease(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	// 旧端点无法携带离线证据，显式标记弃用，避免被误认为新的发布状态源。
	c.Header("Deprecation", "true")
	c.Header("Link", "</api/admin/kb/releases/{release_id}/transitions>; rel=successor-version")

	svc := governanceinfra.NewReleaseGovernanceService()
	result := svc.ActivateRelease(ctx, config.Global.RAG)
	metrics.ObserveReleaseRollback("resume", svc.NormalizeStage(config.Global.RAG.Release.Stage))
	response.Success(ctx, c, result)
}

// GetReleaseSummary 处理获取发布摘要的请求。
// 请求：需管理员权限，查询参数 minutes（默认 60，上限 10080）；
// 按时间窗口加载检索日志，聚合策略分布、重写增益、P95 延迟等指标，
// 判断是否建议回滚，返回 releaseSummaryResponse。
func GetReleaseSummary(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	minutes := getIntWithDefault(string(c.Query("minutes")), defaultReleaseSummaryMinutes)
	if minutes <= 0 {
		minutes = defaultReleaseSummaryMinutes
	}
	if minutes > maxReleaseSummaryMinutes {
		minutes = maxReleaseSummaryMinutes
	}

	summary, err := obs.ReleaseSummary(minutes)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to load release summary logs", err))
		return
	}
	response.Success(ctx, c, summary)
}

// PauseIngest 处理暂停入库消费的请求。
// 请求：需登录；调用 ingestcontrol.PauseKnowledgeIngest 暂停消息消费，返回 {"paused": true}。
func PauseIngest(ctx context.Context, c *app.RequestContext) {
	if middleware.GetUserID(c) == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}

	ingestcontrol.PauseKnowledgeIngest()
	response.Success(ctx, c, map[string]interface{}{"paused": true})
}

// ResumeIngest 处理恢复入库消费的请求。
// 请求：需登录；调用 ingestcontrol.ResumeKnowledgeIngest 恢复消息消费，返回 {"paused": false}。
func ResumeIngest(ctx context.Context, c *app.RequestContext) {
	if middleware.GetUserID(c) == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}

	ingestcontrol.ResumeKnowledgeIngest()
	response.Success(ctx, c, map[string]interface{}{"paused": false})
}

// GetIngestStatus 处理查询入库消费状态的请求。
// 请求：需登录；调用 ingestcontrol.IsKnowledgeIngestPaused 查询当前消费是否暂停，返回 {"paused": bool}。
func GetIngestStatus(ctx context.Context, c *app.RequestContext) {
	if middleware.GetUserID(c) == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}

	paused := ingestcontrol.IsKnowledgeIngestPaused()
	response.Success(ctx, c, map[string]interface{}{"paused": paused})
}

// dashboardStatsResponse 仪表盘统计响应体（按当前用户/租户隔离聚合）。
func GetDashboardStats(ctx context.Context, c *app.RequestContext) {
	userID := middleware.GetUserID(c)
	if userID == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}
	tenantID := getCurrentTenantID(c)
	out, err := obs.Dashboard(tenantID, userID)
	if err != nil {
		response.ErrorFromErr(ctx, c, err)
		return
	}
	response.Success(ctx, c, out)
}
