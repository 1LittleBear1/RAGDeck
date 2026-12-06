package kb

import (
	"context"
	"strings"

	"interview-agents/api/response"
	indexops "interview-agents/internal/contexts/governance/application/indexops"
	myerrors "interview-agents/internal/errors"
	"interview-agents/internal/middleware"
	"interview-agents/internal/model"

	"github.com/cloudwego/hertz/pkg/app"
)

type buildCandidateIndexRequest struct {
	IndexVersion string `json:"index_version"` // 索引版本号（为空时自动生成）
	ProfileName  string `json:"profile_name"`  // 构建配置 Profile 名称
	Reason       string `json:"reason"`        // 构建原因
}

// indexRegistryListResponse 索引注册表列表响应体。
type indexRegistryListResponse struct {
	Items []*model.KBIndexRegistry `json:"items"` // 索引注册记录列表
}

// indexOperationListResponse 索引操作日志列表响应体。
type indexOperationListResponse struct {
	Items []*model.KBIndexOperationLog `json:"items"` // 操作日志列表
}

func ListIndexRegistry(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	items, err := indexops.ListRegistry()
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to list index registry", err))
		return
	}
	response.Success(ctx, c, indexRegistryListResponse{Items: items})
}

func RegisterIndexFromConfig(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	record, err := indexops.Register()
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewValidationError(err.Error()))
		return
	}
	response.Success(ctx, c, record)
}

func BuildCandidateIndex(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	var req buildCandidateIndexRequest
	if err := c.BindAndValidate(&req); err != nil {
		response.BadRequest(ctx, c, "invalid request: "+err.Error())
		return
	}
	profile, ok := benchmarkProfileByName(strings.TrimSpace(req.ProfileName))
	if !ok {
		response.ErrorFromErr(ctx, c, myerrors.NewValidationError("unknown profile_name"))
		return
	}
	indexVersion := strings.TrimSpace(req.IndexVersion)
	record, err := indexops.Build(ctx, indexVersion, profile, middleware.GetUserID(c), strings.TrimSpace(req.Reason))
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewValidationError(err.Error()))
		return
	}
	response.Success(ctx, c, record)
}

// GetIndexHealth 处理查询索引健康状态的请求。
// 请求：需管理员权限，路径参数 index_version；调用 indexlifecycle.HealthCheck，
// 返回健康检查报告。
func GetIndexHealth(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	indexVersion := strings.TrimSpace(c.Param("index_version"))
	if indexVersion == "" {
		response.BadRequest(ctx, c, "index_version is required")
		return
	}
	report, err := indexops.Health(ctx, indexVersion)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewValidationError(err.Error()))
		return
	}
	response.Success(ctx, c, report)
}

// SwitchActiveIndex 处理切换活跃索引的请求。
// 请求：需管理员权限，路径参数 index_version；调用 indexlifecycle.SwitchActive 切换，
// 记录审计日志，返回切换结果。
func SwitchActiveIndex(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	indexVersion := strings.TrimSpace(c.Param("index_version"))
	if indexVersion == "" {
		response.BadRequest(ctx, c, "index_version is required")
		return
	}
	result, err := indexops.Switch(ctx, indexVersion, middleware.GetUserID(c), getOperationReason(c))
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewValidationError(err.Error()))
		return
	}
	response.Success(ctx, c, result)
}

func RollbackActiveIndex(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	result, err := indexops.Rollback(ctx, middleware.GetUserID(c), getOperationReason(c))
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewValidationError(err.Error()))
		return
	}
	response.Success(ctx, c, result)
}

// ListIndexOperations 处理列出索引操作日志的请求。
// 请求：需管理员权限；调用 indexlifecycle.ListOperations 获取最近 100 条操作记录，
// 返回 indexOperationListResponse。
func ListIndexOperations(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	items, err := indexops.Operations(100)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to list index operations", err))
		return
	}
	response.Success(ctx, c, indexOperationListResponse{Items: items})
}

var benchmarkProfileByName = indexops.ProfileByName
