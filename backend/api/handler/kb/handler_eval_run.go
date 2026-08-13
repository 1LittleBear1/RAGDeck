package kb

import (
	"context"
	"strings"

	"interview-agents/api/response"
	"interview-agents/internal/contexts/evaluation/application"
	"interview-agents/internal/contexts/evaluation/domain"
	"interview-agents/internal/contexts/evaluation/infrastructure"
	"interview-agents/internal/contexts/evaluation/infrastructure/persistence"
	myerrors "interview-agents/internal/errors"
	"interview-agents/internal/middleware"
	"interview-agents/internal/model"

	"github.com/cloudwego/hertz/pkg/app"
)

// evalRunExecutor 评估运行执行器，可在测试中替换为 fake 实现。
var evalRunExecutor domain.EvalRunExecutor = infrastructure.NewEvalRunExecutor()

// newEvalRunService 每次调用时创建服务，确保使用当前的 evalRunExecutor。
func newEvalRunService() *application.EvalRunService {
	return application.NewEvalRunService(
		persistence.NewEvalRunRepository(),
		persistence.NewEvalDatasetRepository(),
		persistence.NewEvalCaseRepository(),
		infrastructure.NewReportStore(),
		evalRunExecutor,
	)
}

type createEvalRunRequest struct {
	DatasetID        uint64                   `json:"dataset_id"`
	BaselineProfile  string                   `json:"baseline_profile"`
	CandidateProfile string                   `json:"candidate_profile"`
	Profiles         []domain.StrategyProfile `json:"profiles"`
	GateThresholds   domain.GateThresholds    `json:"gate_thresholds"`
}

type evalRunListResponse struct {
	Items    []*domain.EvalRun `json:"items"`
	Total    int64             `json:"total"`
	Page     int               `json:"page"`
	PageSize int               `json:"page_size"`
}

func ListEvalRuns(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	page, pageSize := getPagination(c)
	filter := domain.EvalRunFilter{
		TenantID: func() *uint64 { value := getCurrentTenantID(c); return &value }(),
		Page:     page,
		PageSize: pageSize,
	}

	if raw := strings.TrimSpace(string(c.Query("dataset_id"))); raw != "" {
		datasetID, err := parseUint64(raw, "dataset_id")
		if err != nil {
			response.BadRequest(ctx, c, err.Error())
			return
		}
		filter.DatasetID = &datasetID
	}

	if raw := strings.TrimSpace(string(c.Query("status"))); raw != "" {
		status, ok := model.ParseKBEvalRunStatus(raw)
		if !ok {
			response.BadRequest(ctx, c, "invalid run status")
			return
		}
		statusStr := string(status)
		filter.Status = &statusStr
	}

	service := newEvalRunService()
	items, total, err := service.ListRuns(ctx, filter)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to list evaluation runs", err))
		return
	}

	response.Success(ctx, c, evalRunListResponse{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	})
}

func CreateEvalRun(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	var req createEvalRunRequest
	if err := c.BindAndValidate(&req); err != nil {
		response.BadRequest(ctx, c, "invalid request: "+err.Error())
		return
	}

	service := newEvalRunService()
	run, err := service.CreateAndExecuteRun(ctx, application.CreateRunRequest{
		TenantID:         getCurrentTenantID(c),
		DatasetID:        req.DatasetID,
		BaselineProfile:  req.BaselineProfile,
		CandidateProfile: req.CandidateProfile,
		Profiles:         req.Profiles,
		GateThresholds:   req.GateThresholds,
		CreatedBy:        middleware.GetUserID(c),
	})
	if err != nil {
		response.ErrorFromErr(ctx, c, err)
		return
	}

	response.Success(ctx, c, run)
}

func GetEvalRun(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	runID := strings.TrimSpace(c.Param("run_id"))
	if runID == "" {
		response.BadRequest(ctx, c, "run_id is required")
		return
	}

	service := newEvalRunService()
	run, err := service.GetRun(ctx, runID)
	if err != nil {
		response.ErrorFromErr(ctx, c, err)
		return
	}

	response.Success(ctx, c, run)
}
