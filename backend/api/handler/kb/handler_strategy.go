package kb

import (
	"context"
	"strings"

	"interview-agents/api/response"
	"interview-agents/internal/config"
	govdomain "interview-agents/internal/contexts/governance/domain"
	governanceinfra "interview-agents/internal/contexts/governance/infrastructure"
	govinterfaces "interview-agents/internal/contexts/governance/interfaces"
	myerrors "interview-agents/internal/errors"
	"interview-agents/internal/middleware"
	"interview-agents/internal/model"

	"github.com/cloudwego/hertz/pkg/app"
)

// strategyFlagListResponse 策略特性标志列表响应体
type strategyFlagListResponse struct {
	Items []govinterfaces.FlagStateDTO `json:"items"` // 特性标志状态列表
}

// updateStrategyFlagRequest 更新策略特性标志的请求参数
type updateStrategyFlagRequest struct {
	Enabled           bool   `json:"enabled"`            // 是否启用该特性标志
	Status            string `json:"status"`             // 标志状态（如 enabled/disabled/rolling_out）
	RolloutPercentage int    `json:"rollout_percentage"` // 灰度发布百分比（0-100）
	Reason            string `json:"reason"`             // 变更原因说明
}

// strategyVersionListResponse 策略版本列表响应体（含分页信息）
type strategyVersionListResponse struct {
	Items    []govinterfaces.VersionRecordDTO `json:"items"`     // 版本记录列表
	Total    int                              `json:"total"`     // 总记录数
	Page     int                              `json:"page"`      // 当前页码
	PageSize int                              `json:"page_size"` // 每页条数
}

// rollbackStrategyRequest 策略回滚请求参数
type rollbackStrategyRequest struct {
	TargetVersion string   `json:"target_version"` // 目标回滚版本号，为空时回滚到阶段2基线
	FlagKeys      []string `json:"flag_keys"`      // 需要回滚的特性标志键列表
	Reason        string   `json:"reason"`         // 回滚原因说明
}

// ListStrategyFlags 列出当前所有策略治理特性标志的状态。
// 处理 GET 请求，调用 governanceinfra.StrategyGovernanceService.ListFlags 获取全部标志，
// 转换为 FlagStateDTO 列表后返回 strategyFlagListResponse。
func ListStrategyFlags(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	svc := governanceinfra.NewStrategyGovernanceService(&config.Global)
	flags, err := svc.ListFlags(ctx)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to list strategy flags", err))
		return
	}
	items := make([]govinterfaces.FlagStateDTO, 0, len(flags))
	for _, f := range flags {
		items = append(items, govinterfaces.ToFlagStateDTO(f))
	}
	response.Success(ctx, c, strategyFlagListResponse{
		Items: items,
	})
}

// UpdateStrategyFlag 更新指定策略特性标志的状态。
// 处理 PATCH/PUT 请求，从路径参数 flag_key 获取标志键，绑定 updateStrategyFlagRequest 请求体，
// 调用 governanceinfra.StrategyGovernanceService.UpdateFlag 更新标志，
// 并通过 persistAuditEvent 记录审计事件，返回更新后的 FlagStateDTO。
func UpdateStrategyFlag(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	flagKey := strings.TrimSpace(c.Param("flag_key"))
	if flagKey == "" {
		response.BadRequest(ctx, c, "flag_key is required")
		return
	}

	var req updateStrategyFlagRequest
	if err := c.BindAndValidate(&req); err != nil {
		response.BadRequest(ctx, c, "invalid request: "+err.Error())
		return
	}

	svc := governanceinfra.NewStrategyGovernanceService(&config.Global)
	state, err := svc.UpdateFlag(ctx, govdomain.UpdateFlagRequest{
		FlagKey:           flagKey,
		Enabled:           req.Enabled,
		Status:            strings.TrimSpace(req.Status),
		RolloutPercentage: req.RolloutPercentage,
		Reason:            strings.TrimSpace(req.Reason),
		OperatorID:        middleware.GetUserID(c),
	})
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewValidationError(err.Error()))
		return
	}
	persistAuditEvent(&model.KBAuditEvent{
		AuditTraceID: "audit-strategy-" + flagKey,
		OperatorID:   middleware.GetUserID(c),
		UserID:       middleware.GetUserID(c),
		Action:       govdomain.ActionStrategyFlagUpdate,
		ResourceType: "strategy_flag",
		ResourceID:   flagKey,
		AfterData:    state.StrategyVersion,
		Result:       state.Status,
		Reason:       strings.TrimSpace(req.Reason),
	})

	response.Success(ctx, c, govinterfaces.ToFlagStateDTO(state))
}

// ListStrategyVersions 分页列出策略版本记录。
// 处理 GET 请求，支持按 flag_key 过滤（仅允许受管理的特性标志），
// 调用 governanceinfra.StrategyGovernanceService.ListVersions 获取版本列表，
// 返回 strategyVersionListResponse（含分页信息）。
func ListStrategyVersions(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	page, pageSize := getPagination(c)
	flagKey := strings.TrimSpace(string(c.Query("flag_key")))
	if flagKey != "" && !govdomain.IsManagedFeatureFlag(flagKey) {
		response.ErrorFromErr(ctx, c, myerrors.NewValidationError("unsupported flag_key: "+flagKey))
		return
	}

	svc := governanceinfra.NewStrategyGovernanceService(&config.Global)
	versions, err := svc.ListVersions(ctx, flagKey)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to list strategy versions", err))
		return
	}
	total := len(versions)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	items := make([]govinterfaces.VersionRecordDTO, 0, end-start)
	for i := start; i < end; i++ {
		items = append(items, govinterfaces.ToVersionRecordDTO(versions[i]))
	}

	response.Success(ctx, c, strategyVersionListResponse{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	})
}

// GetStrategyVersion 获取指定策略版本的详情。
// 处理 GET 请求，从路径参数 version_id 获取版本 ID，
// 调用 governanceinfra.StrategyGovernanceService.GetVersion 查询版本记录，
// 不存在则返回 404，存在则返回 VersionRecordDTO。
func GetStrategyVersion(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	versionID := strings.TrimSpace(c.Param("version_id"))
	if versionID == "" {
		response.BadRequest(ctx, c, "version_id is required")
		return
	}

	svc := governanceinfra.NewStrategyGovernanceService(&config.Global)
	record, ok, err := svc.GetVersion(ctx, versionID)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to get strategy version", err))
		return
	}
	if !ok {
		response.NotFound(ctx, c, "strategy version not found")
		return
	}

	response.Success(ctx, c, govinterfaces.ToVersionRecordDTO(record))
}

// RollbackStrategy 回滚策略到指定版本。
// 处理 POST 请求，绑定 rollbackStrategyRequest 请求体，
// 调用 governanceinfra.StrategyGovernanceService.Rollback 执行回滚（target_version 为空时回滚到阶段2基线），
// 并通过 persistAuditEvent 记录审计事件，返回 RollbackResultDTO。
func RollbackStrategy(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	var req rollbackStrategyRequest
	if err := c.BindAndValidate(&req); err != nil {
		response.BadRequest(ctx, c, "invalid request: "+err.Error())
		return
	}

	targetVersion := strings.TrimSpace(req.TargetVersion)
	if targetVersion == "" {
		targetVersion = govdomain.StrategyTargetPhase2Baseline
	}

	svc := governanceinfra.NewStrategyGovernanceService(&config.Global)
	result, err := svc.Rollback(ctx, govdomain.RollbackRequest{
		TargetVersion: targetVersion,
		FlagKeys:      req.FlagKeys,
		Reason:        strings.TrimSpace(req.Reason),
		OperatorID:    middleware.GetUserID(c),
	})
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewValidationError(err.Error()))
		return
	}
	persistAuditEvent(&model.KBAuditEvent{
		AuditTraceID: "audit-strategy-rollback-" + targetVersion,
		OperatorID:   middleware.GetUserID(c),
		UserID:       middleware.GetUserID(c),
		Action:       govdomain.ActionStrategyRollback,
		ResourceType: "strategy_flag",
		ResourceID:   targetVersion,
		AfterData:    result.Status,
		Result:       result.Status,
		Reason:       strings.TrimSpace(req.Reason),
	})

	response.Success(ctx, c, govinterfaces.ToRollbackResultDTO(result))
}
