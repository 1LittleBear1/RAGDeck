package kb

import (
	"context"
	"strings"
	"time"

	"interview-agents/api/response"
	governanceinfra "interview-agents/internal/contexts/governance/infrastructure"
	govinterfaces "interview-agents/internal/contexts/governance/interfaces"
	myerrors "interview-agents/internal/errors"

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

	gateSvc := governanceinfra.NewGateService()
	gateResult, err := gateSvc.Evaluate(ctx, since, now)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to evaluate governance gate", err))
		return
	}
	response.Success(ctx, c, govinterfaces.ToGateResponse(gateResult))
}

func CheckGovernanceGates(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	targetType := strings.TrimSpace(string(c.Query("target_type")))
	targetID := strings.TrimSpace(string(c.Query("target_id")))

	now := time.Now().UTC()
	since := now.Add(-24 * time.Hour)
	gateSvc := governanceinfra.NewGateService()
	gateResult, err := gateSvc.EvaluatePhase4Acceptance(ctx, since, now)
	if err != nil {
		response.InternalServerError(ctx, c, "无法读取治理验收数据")
		return
	}
	summary := govinterfaces.ToGateResponse(gateResult)

	response.Success(ctx, c, governanceGateCheckResponse{
		TargetType: targetType,
		TargetID:   targetID,
		Summary:    summary,
	})
}
