package kb

import (
	"context"
	"time"

	"interview-agents/api/response"
	governanceinfra "interview-agents/internal/contexts/governance/infrastructure"
	govinterfaces "interview-agents/internal/contexts/governance/interfaces"
	"interview-agents/internal/model"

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
	retrieveLogs, err := model.KBRetrieveLogDao.ListByCreatedAt(since, now, nil)
	if err != nil {
		response.InternalServerError(ctx, c, "无法读取治理验收数据")
		return
	}
	releaseSummary := buildReleaseSummary(24*60, since, retrieveLogs)

	gateSvc := governanceinfra.NewGateService()
	gateResult, err := gateSvc.EvaluatePhase4Acceptance(ctx, since, now)
	if err != nil {
		response.InternalServerError(ctx, c, "无法读取治理验收数据")
		return
	}
	gate := govinterfaces.ToGateResponse(gateResult)
	accepted := gate.Passed && !releaseSummary.RollbackRecommended

	notes := []string{
		"确认灰度发布节奏、实验分流、索引切换与审计留痕均可追踪",
		"确认治理能力异常时主查询链路仍可用",
	}
	if !accepted {
		notes = append(notes, "当前仍有门禁未通过，建议继续观察或执行回滚演练")
	}

	response.Success(ctx, c, phase4AcceptanceResponse{
		GeneratedAt:     now,
		Phase:           "Phase 4",
		GovernanceGate:  gate,
		ReleaseSummary:  releaseSummary,
		Accepted:        accepted,
		AcceptanceNotes: notes,
	})
}
