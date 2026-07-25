package kb

import (
	"context"
	"errors"
	"strconv"

	"github.com/cloudwego/hertz/pkg/app"
	"interview-agents/api/response"
	"interview-agents/internal/contexts/evaluation/application"
	"interview-agents/internal/contexts/evaluation/domain"
	"interview-agents/internal/contexts/evaluation/infrastructure/persistence"
)

type unavailableShadowJudge struct{}

func (unavailableShadowJudge) Version() string { return "shadow-unconfigured-v1" }
func (unavailableShadowJudge) Evaluate(context.Context, domain.JudgeInput) (domain.JudgeVerdict, error) {
	return domain.JudgeVerdict{}, errors.New("shadow judge is unavailable")
}

// CalibrateShadowJudge 是可控影子入口；未配置生产 Judge 时只持久化降级结果，不发起外部请求。
func CalibrateShadowJudge(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	var req application.JudgeCalibrationRequest
	if err := c.BindAndValidate(&req); err != nil {
		response.BadRequest(ctx, c, "invalid request")
		return
	}
	req.TenantID = getCurrentTenantID(c)
	svc := application.NewJudgeService(unavailableShadowJudge{}, persistence.NewJudgeResultRepository(), persistence.NewEvalDatasetRepository())
	result, err := svc.Calibrate(ctx, req)
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}
	response.Success(ctx, c, result)
}

func GetShadowJudgeResult(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	id, err := strconv.ParseUint(c.Param("result_id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(ctx, c, "invalid result_id")
		return
	}
	result, err := persistence.NewJudgeResultRepository().Get(ctx, getCurrentTenantID(c), id)
	if err != nil {
		response.NotFound(ctx, c, "judge result not found")
		return
	}
	response.Success(ctx, c, result)
}
