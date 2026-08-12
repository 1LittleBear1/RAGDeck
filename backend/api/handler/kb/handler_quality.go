package kb

import (
	"context"
	"strconv"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"
	"interview-agents/api/response"
	"interview-agents/internal/contexts/evaluation/application"
	"interview-agents/internal/contexts/evaluation/domain"
	"interview-agents/internal/contexts/evaluation/infrastructure/persistence"
	"interview-agents/internal/middleware"
	"interview-agents/internal/model"
)

func qualityService() *application.QualityService {
	return application.NewQualityService(persistence.NewQualityRepository())
}

func CreateQualityFeedback(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	var req model.KBQualityFeedback
	if err := c.BindAndValidate(&req); err != nil {
		response.BadRequest(ctx, c, "invalid request: "+err.Error())
		return
	}
	req.ID, req.TenantID, req.CreatedBy = 0, getCurrentTenantID(c), middleware.GetUserID(c)
	if err := qualityService().CreateFeedback(ctx, &req); err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}
	response.Success(ctx, c, &req)
}

func ListQualityFeedback(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	items, err := qualityService().ListFeedback(ctx, getCurrentTenantID(c))
	if err != nil {
		response.InternalServerError(ctx, c, "failed to list quality feedback")
		return
	}
	response.Success(ctx, c, map[string]interface{}{"items": items})
}

type qualityReasonRequest struct {
	Reason string `json:"reason"`
}

func ConvertQualityFeedback(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	id, err := strconv.ParseUint(c.Param("feedback_id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(ctx, c, "invalid feedback_id")
		return
	}
	var req qualityReasonRequest
	if err := c.BindAndValidate(&req); err != nil {
		response.BadRequest(ctx, c, "invalid request")
		return
	}
	issue, err := qualityService().ConvertFeedback(ctx, getCurrentTenantID(c), id, middleware.GetUserID(c), req.Reason)
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}
	response.Success(ctx, c, issue)
}

type qualityTransitionRequest struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
}

func TransitionQualityIssue(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	id, err := strconv.ParseUint(c.Param("issue_id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(ctx, c, "invalid issue_id")
		return
	}
	var req qualityTransitionRequest
	if err := c.BindAndValidate(&req); err != nil || strings.TrimSpace(req.Status) == "" {
		response.BadRequest(ctx, c, "invalid request")
		return
	}
	issue, err := qualityService().TransitionIssue(ctx, getCurrentTenantID(c), id, domain.QualityIssueStatus(req.Status), req.Reason, middleware.GetUserID(c))
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}
	response.Success(ctx, c, issue)
}

func ListQualityIssueTimeline(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	id, err := strconv.ParseUint(c.Param("issue_id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(ctx, c, "invalid issue_id")
		return
	}
	items, err := qualityService().ListIssueHistory(ctx, getCurrentTenantID(c), id)
	if err != nil {
		response.InternalServerError(ctx, c, "failed to list quality issue timeline")
		return
	}
	response.Success(ctx, c, map[string]interface{}{"items": items})
}
