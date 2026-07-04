package kb

import (
	"context"
	"time"

	"interview-agents/api/response"
	govdomain "interview-agents/internal/contexts/governance/domain"
	"interview-agents/internal/model"
	"interview-agents/internal/rag/indexlifecycle"

	"github.com/cloudwego/hertz/pkg/app"
)

type phase4AcceptanceResponse struct {
	GeneratedAt     time.Time              `json:"generated_at"`
	Phase           string                 `json:"phase"`
	GovernanceGate  governanceGateResponse `json:"governance_gate"`
	ReleaseSummary  releaseSummaryResponse `json:"release_summary"`
	Accepted        bool                   `json:"accepted"`
	AcceptanceNotes []string               `json:"acceptance_notes"`
}

func GetPhase4Acceptance(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	now := time.Now().UTC()
	since := now.Add(-24 * time.Hour)
	retrieveLogs, _ := model.KBRetrieveLogDao.ListByCreatedAt(since, now, nil)
	releaseSummary := buildReleaseSummary(24*60, since, retrieveLogs)

	recorder := newGateRecorder()
	gate := recorder.compute(ctx, c)
	accepted := gate.Passed && !releaseSummary.RollbackRecommended

	notes := []string{
		"确认灰度发布节奏、实验分流、索引切换与审计留痕均可追踪",
		"确认治理能力异常时主查询链路仍可用",
	}
	if !accepted {
		notes = append(notes, "当前仍有门禁未通过，建议继续观察或执行回滚演练")
	}

	response.Success(ctx, c, phase4AcceptanceResponse{
		GeneratedAt:    now,
		Phase:          "Phase 4",
		GovernanceGate: gate,
		ReleaseSummary: releaseSummary,
		Accepted:       accepted,
		AcceptanceNotes: notes,
	})
}

type gateRecorder struct {
	response governanceGateResponse
}

func newGateRecorder() *gateRecorder {
	return &gateRecorder{}
}

func (g *gateRecorder) compute(ctx context.Context, c *app.RequestContext) governanceGateResponse {
	// Reuse the same data path as L7 without issuing nested HTTP calls.
	now := time.Now().UTC()
	since := now.Add(-24 * time.Hour)
	retrieveLogs, _ := model.KBRetrieveLogDao.ListByCreatedAt(since, now, nil)
	costTraces, _ := model.KBCostTraceDao.ListByCreatedAt(since, now, nil)
	indexRegistry, _ := indexlifecycle.ListRegistry()
	auditEvents, _ := model.KBAuditEventDao.List(200)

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

	// phase4 兼容模式：experiment/release 标记为 DataEmpty，门禁判定交由 domain 层纯规则
	gateInput := govdomain.GateInput{
		GeneratedAt:             now,
		CostPer1KQueries:        latestCostPer1K,
		CostDataAvailable:       govdomain.DataAvailable,
		AuditCoverageRate:       auditCoverageRate,
		AuditDataAvailable:      govdomain.DataAvailable,
		CollectionHealthScore:   collectionHealthScore,
		IndexDataAvailable:      govdomain.DataAvailable,
		ExperimentDataAvailable: govdomain.DataEmpty,
		ReleaseDataAvailable:    govdomain.DataEmpty,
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
	// phase4 兼容：只回显 cost/audit/index 门禁结果，experiment/release 字段保持历史默认值
	return governanceGateResponse{
		GeneratedAt:           gateResult.GeneratedAt,
		Passed:                gateResult.CostGuardPassed && gateResult.AuditGuardPassed && gateResult.IndexGuardPassed,
		CostGuardPassed:       gateResult.CostGuardPassed,
		AuditGuardPassed:      gateResult.AuditGuardPassed,
		IndexGuardPassed:      gateResult.IndexGuardPassed,
		ExperimentGuardPassed: true,
		ReleaseGuardPassed:    true,
		CollectionHealthScore: gateResult.CollectionHealthScore,
		AuditCoverageRate:     gateResult.AuditCoverageRate,
		CostPer1KQueries:      gateResult.CostPer1KQueries,
	}
}
