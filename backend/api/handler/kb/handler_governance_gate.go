package kb

import (
	"context"
	"strings"
	"time"

	"interview-agents/api/response"
	govdomain "interview-agents/internal/contexts/governance/domain"
	govinterfaces "interview-agents/internal/contexts/governance/interfaces"
	myerrors "interview-agents/internal/errors"
	"interview-agents/internal/model"
	"interview-agents/internal/rag/experiment"
	"interview-agents/internal/rag/indexlifecycle"

	"github.com/cloudwego/hertz/pkg/app"
)

// governanceGateResponse 复用 governance 上下文 interfaces 层的 GateResponse DTO，
// 保持 HTTP API 响应结构不变。
type governanceGateResponse = govinterfaces.GateResponse

type governanceGateCheckResponse struct {
	TargetType string                 `json:"target_type"`
	TargetID   string                 `json:"target_id"`
	Summary    governanceGateResponse `json:"summary"`
}

func GetGovernanceGate(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	now := time.Now().UTC()
	since := now.Add(-24 * time.Hour)

	retrieveLogs, err := model.KBRetrieveLogDao.ListByCreatedAt(since, now, nil)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to load retrieve logs", err))
		return
	}
	costTraces, err := model.KBCostTraceDao.ListByCreatedAt(since, now, nil)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to load cost traces", err))
		return
	}
	indexRegistry, err := indexlifecycle.ListRegistry()
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to load index registry", err))
		return
	}
	auditEvents, err := model.KBAuditEventDao.List(200)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to load audit events", err))
		return
	}

	costSeries := buildCostOverviewSeries(costTraces, alignTimeBucket(since, time.Hour), time.Hour, 24)
	latestCostPer1K := 0.0
	if len(costSeries) > 0 {
		latestCostPer1K = costSeries[len(costSeries)-1].CostPer1KQueries
	}

	auditCoverageRate := 1.0
	if len(retrieveLogs) > 0 {
		auditCoverageRate = float64(len(auditEvents)) / float64(len(retrieveLogs))
		if auditCoverageRate > 1 {
			auditCoverageRate = 1
		}
	}

	collectionHealthScore := 0.0
	if len(indexRegistry) > 0 {
		healthy := 0
		for _, item := range indexRegistry {
			if item != nil && (item.BuildStatus == model.IndexBuildStatusReady || item.BuildStatus == model.IndexBuildStatusSwitched) {
				healthy++
			}
		}
		collectionHealthScore = float64(healthy) / float64(len(indexRegistry))
	}

	experimentLogs := make([]experiment.RetrieveLogLike, 0, len(retrieveLogs))
	for _, item := range retrieveLogs {
		if item != nil {
			experimentLogs = append(experimentLogs, retrieveLogAdapter{item})
		}
	}
	experimentSummary := experiment.BuildSummary(experimentLogs)
	experimentErrorDeltas := make([]float64, 0, len(experimentSummary))
	for _, item := range experimentSummary {
		experimentErrorDeltas = append(experimentErrorDeltas, item.ErrorRateDelta)
	}

	releaseSummary := buildReleaseSummary(24*60, since, retrieveLogs)

	// 组装治理门输入，交由 domain 层纯规则统一判定
	gateInput := govdomain.GateInput{
		GeneratedAt:             now,
		CostPer1KQueries:        latestCostPer1K,
		CostDataAvailable:       govdomain.DataAvailable,
		AuditCoverageRate:       auditCoverageRate,
		AuditDataAvailable:      govdomain.DataAvailable,
		CollectionHealthScore:   collectionHealthScore,
		IndexDataAvailable:      govdomain.DataAvailable,
		ExperimentErrorDeltas:   experimentErrorDeltas,
		ExperimentDataAvailable: govdomain.DataAvailable,
		RollbackRecommended:     releaseSummary.RollbackRecommended,
		ReleaseDataAvailable:    govdomain.DataAvailable,
	}
	if len(costTraces) == 0 {
		gateInput.CostDataAvailable = govdomain.DataEmpty
	}
	if len(retrieveLogs) == 0 {
		gateInput.AuditDataAvailable = govdomain.DataEmpty
	}
	if len(indexRegistry) == 0 {
		gateInput.IndexDataAvailable = govdomain.DataEmpty
	}

	gateResult := govdomain.EvaluateGate(gateInput, govdomain.DefaultGateThresholds())
	response.Success(ctx, c, govinterfaces.ToGateResponse(gateResult))
}

func CheckGovernanceGates(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	targetType := strings.TrimSpace(string(c.Query("target_type")))
	targetID := strings.TrimSpace(string(c.Query("target_id")))
	recorder := newGateRecorder()
	summary := recorder.compute(ctx, c)
	response.Success(ctx, c, governanceGateCheckResponse{
		TargetType: targetType,
		TargetID:   targetID,
		Summary:    summary,
	})
}
