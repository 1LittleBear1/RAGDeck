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
	"interview-agents/internal/rag/governance"

	"github.com/cloudwego/hertz/pkg/app"
)

type strategyFlagListResponse struct {
	Items []govinterfaces.FlagStateDTO `json:"items"`
}

type updateStrategyFlagRequest struct {
	Enabled           bool   `json:"enabled"`
	Status            string `json:"status"`
	RolloutPercentage int    `json:"rollout_percentage"`
	Reason            string `json:"reason"`
}

type strategyVersionListResponse struct {
	Items    []govinterfaces.VersionRecordDTO `json:"items"`
	Total    int                              `json:"total"`
	Page     int                              `json:"page"`
	PageSize int                              `json:"page_size"`
}

type rollbackStrategyRequest struct {
	TargetVersion string   `json:"target_version"`
	FlagKeys      []string `json:"flag_keys"`
	Reason        string   `json:"reason"`
}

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
		Action:       governance.ActionStrategyFlagUpdate,
		ResourceType: "strategy_flag",
		ResourceID:   flagKey,
		AfterData:    state.StrategyVersion,
		Result:       state.Status,
		Reason:       strings.TrimSpace(req.Reason),
	})

	response.Success(ctx, c, govinterfaces.ToFlagStateDTO(state))
}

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
		Action:       governance.ActionStrategyRollback,
		ResourceType: "strategy_flag",
		ResourceID:   targetVersion,
		AfterData:    result.Status,
		Result:       result.Status,
		Reason:       strings.TrimSpace(req.Reason),
	})

	response.Success(ctx, c, govinterfaces.ToRollbackResultDTO(result))
}
