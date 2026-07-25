package kb

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"interview-agents/api/response"
	govapplication "interview-agents/internal/contexts/governance/application"
	govdomain "interview-agents/internal/contexts/governance/domain"
	governanceinfra "interview-agents/internal/contexts/governance/infrastructure"
	"interview-agents/internal/middleware"
	"interview-agents/internal/model"
	"interview-agents/internal/repository"

	"github.com/cloudwego/hertz/pkg/app"
)

type releaseTransitionRequest struct {
	Target string `json:"target"`
	Reason string `json:"reason"`
}
type releaseRollbackRequest struct {
	Reason string `json:"reason"`
}

func releaseWorkflowService() *govapplication.ReleaseWorkflowService {
	return govapplication.NewReleaseWorkflowService(governanceinfra.NewReleaseWorkflowRepository(repository.GetDB()))
}

func CreateReleaseRequest(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	var release model.KBReleaseRequest
	if err := c.BindAndValidate(&release); err != nil {
		response.BadRequest(ctx, c, "invalid request: "+err.Error())
		return
	}
	release.ID, release.TenantID, release.CreatedBy = 0, getCurrentTenantID(c), middleware.GetUserID(c)
	if err := releaseWorkflowService().Create(ctx, &release); err != nil {
		writeReleaseWorkflowError(ctx, c, err)
		return
	}
	persistReleaseAudit(&release, "release_create", "", release.Status, "创建发布申请", release.CreatedBy)
	response.Success(ctx, c, &release)
}

func GetReleaseRequest(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	id, ok := releaseIDParam(ctx, c)
	if !ok {
		return
	}
	release, err := governanceinfra.NewReleaseWorkflowRepository(repository.GetDB()).Get(ctx, getCurrentTenantID(c), id)
	if err != nil {
		writeReleaseWorkflowError(ctx, c, err)
		return
	}
	response.Success(ctx, c, release)
}

func TransitionReleaseRequest(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	id, ok := releaseIDParam(ctx, c)
	if !ok {
		return
	}
	var req releaseTransitionRequest
	if err := c.BindAndValidate(&req); err != nil {
		response.BadRequest(ctx, c, "invalid request")
		return
	}
	release, err := releaseWorkflowService().Advance(ctx, getCurrentTenantID(c), id, strings.TrimSpace(req.Target), req.Reason, middleware.GetUserID(c))
	if err != nil {
		writeReleaseWorkflowError(ctx, c, err)
		return
	}
	persistReleaseAudit(release, "release_transition", "", release.Status, req.Reason, middleware.GetUserID(c))
	response.Success(ctx, c, release)
}

func ObserveReleaseRequest(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	id, ok := releaseIDParam(ctx, c)
	if !ok {
		return
	}
	var observation model.KBReleaseObservation
	if err := c.BindAndValidate(&observation); err != nil {
		response.BadRequest(ctx, c, "invalid request")
		return
	}
	release, err := releaseWorkflowService().Observe(ctx, getCurrentTenantID(c), id, &observation, middleware.GetUserID(c))
	if err != nil {
		writeReleaseWorkflowError(ctx, c, err)
		return
	}
	persistReleaseAudit(release, "release_observe", "", release.Status, "记录灰度观测", middleware.GetUserID(c))
	response.Success(ctx, c, map[string]interface{}{"release": release, "observation": &observation})
}

func RollbackReleaseRequest(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	id, ok := releaseIDParam(ctx, c)
	if !ok {
		return
	}
	var req releaseRollbackRequest
	if err := c.BindAndValidate(&req); err != nil || strings.TrimSpace(req.Reason) == "" {
		response.BadRequest(ctx, c, "reason is required")
		return
	}
	release, err := releaseWorkflowService().Rollback(ctx, getCurrentTenantID(c), id, req.Reason, middleware.GetUserID(c))
	if err != nil {
		writeReleaseWorkflowError(ctx, c, err)
		return
	}
	persistReleaseAudit(release, "release_rollback", "", release.Status, req.Reason, middleware.GetUserID(c))
	response.Success(ctx, c, release)
}

func releaseIDParam(ctx context.Context, c *app.RequestContext) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("release_id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(ctx, c, "invalid release_id")
		return 0, false
	}
	return id, true
}

func writeReleaseWorkflowError(ctx context.Context, c *app.RequestContext, err error) {
	switch {
	case errors.Is(err, govdomain.ErrReleaseNotFound):
		response.NotFound(ctx, c, err.Error())
	case errors.Is(err, govdomain.ErrReleaseInvalidState):
		response.Error(ctx, c, 409, err.Error())
	case errors.Is(err, govdomain.ErrReleaseGateBlocked), errors.Is(err, govdomain.ErrReleaseEvidenceNeeded):
		response.Error(ctx, c, 422, err.Error())
	default:
		response.InternalServerError(ctx, c, "release workflow failed")
	}
}

func persistReleaseAudit(release *model.KBReleaseRequest, action, before, after, reason string, operator uint) {
	persistAuditEvent(&model.KBAuditEvent{AuditTraceID: fmt.Sprintf("audit-release-%d-%s", release.ID, action), TenantID: release.TenantID, OperatorID: operator, UserID: operator, Action: action, ResourceType: "release_request", ResourceID: strconv.FormatUint(release.ID, 10), BeforeData: before, AfterData: after, Result: after, Reason: reason})
}
