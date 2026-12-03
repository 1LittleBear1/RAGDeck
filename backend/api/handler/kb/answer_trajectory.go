package kb

import (
	"context"
	"errors"
	"github.com/cloudwego/hertz/pkg/app"
	"interview-agents/api/response"
	authpkg "interview-agents/internal/auth"
	answerapp "interview-agents/internal/contexts/answer/application"
	"strconv"
)

var trajectoryQueries answerapp.TrajectoryRepository

func InitTrajectoryHandler(repo answerapp.TrajectoryRepository) { trajectoryQueries = repo }
func trajectoryTenant(ctx context.Context, c *app.RequestContext) (uint64, bool) {
	identity := authpkg.GetIdentity(ctx)
	if !isAnswerIdentityAllowed(identity) || identity.TenantID == 0 {
		response.Error(ctx, c, 401, "缺少有效租户身份")
		return 0, false
	}
	if trajectoryQueries == nil {
		response.Error(ctx, c, 503, "轨迹查询服务尚未初始化")
		return 0, false
	}
	return identity.TenantID, true
}

// ListAnswerTrajectories 返回认证租户的分页轨迹摘要。
func ListAnswerTrajectories(ctx context.Context, c *app.RequestContext) {
	tenant, ok := trajectoryTenant(ctx, c)
	if !ok {
		return
	}
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil || page < 1 {
		response.Error(ctx, c, 400, "page 无效")
		return
	}
	size, err := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if err != nil || size < 1 {
		response.Error(ctx, c, 400, "page_size 无效")
		return
	}
	size = min(size, 50)
	if page > int(^uint(0)>>1)/size {
		response.Error(ctx, c, 400, "page 超出范围")
		return
	}
	q := answerapp.TrajectoryListQuery{TenantID: tenant, Page: page, PageSize: size, StrategyProfile: c.Query("strategy_profile"), FinishReason: c.Query("finish_reason"), ConversationID: c.Query("conversation_id")}
	items, total, err := trajectoryQueries.List(ctx, q)
	if err != nil {
		response.Error(ctx, c, 500, "读取问答轨迹失败")
		return
	}
	response.Success(ctx, c, map[string]any{"items": items, "total": total, "page": page, "page_size": size})
}

// GetAnswerTrajectory 返回当前租户一次回答的步骤、引用和用量。
func GetAnswerTrajectory(ctx context.Context, c *app.RequestContext) {
	tenant, ok := trajectoryTenant(ctx, c)
	if !ok {
		return
	}
	item, err := trajectoryQueries.GetByRequestID(ctx, tenant, c.Param("request_id"))
	if errors.Is(err, answerapp.ErrTrajectoryNotFound) {
		response.Error(ctx, c, 404, "问答轨迹不存在")
		return
	}
	if err != nil {
		response.Error(ctx, c, 500, "读取问答轨迹失败")
		return
	}
	response.Success(ctx, c, item)
}
