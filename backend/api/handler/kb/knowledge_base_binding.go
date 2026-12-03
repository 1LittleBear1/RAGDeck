package kb

import (
	"context"
	"errors"

	"interview-agents/api/response"
	"interview-agents/internal/contexts/kb/application"
	kbdto "interview-agents/internal/contexts/kb/interfaces"
	myerrors "interview-agents/internal/errors"
	"interview-agents/internal/middleware"

	"github.com/cloudwego/hertz/pkg/app"
)

// DeleteKnowledgeBase 处理删除知识库的请求。
// 请求：需登录，路径参数 kb_id；校验 actor 访问权限后调用 KBService().Delete，
// 有活跃任务返回 400，成功返回 DeleteKBResponse（含 vector_collection 信息）。
func DeleteKnowledgeBase(ctx context.Context, c *app.RequestContext) {
	userID := middleware.GetUserID(c)
	if userID == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}

	kbID, err := parseUint64(c.Param("kb_id"), "kb_id")
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}

	factory := getKBFactory()
	if factory == nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("KB factory not initialized", nil))
		return
	}

	result, err := factory.KBService().Delete(ctx, kbID, actorScope(c), getOperationReason(c))
	if err != nil {
		switch {
		case errors.Is(err, application.ErrKBNotFound):
			response.ErrorFromErr(ctx, c, myerrors.NewNotFoundError("knowledge base"))
		case errors.Is(err, application.ErrKBHasActiveJobs):
			response.BadRequest(ctx, c, "knowledge base has active ingest jobs, cancel or wait for them first")
		default:
			response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to delete knowledge base", err))
		}
		return
	}

	response.Success(ctx, c, kbdto.DeleteKBResponse{
		KBID:             result.KBID,
		Deleted:          true,
		VectorCollection: result.VectorCollection,
	})
}
