package kb

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/cloudwego/hertz/pkg/app"
	"interview-agents/api/response"
	a "interview-agents/internal/contexts/answer/application"
	"strconv"
)

var chatSessions *a.ChatSessionService

func InitChatSessionHandler(s *a.ChatSessionService) { chatSessions = s }
func ChatSessions(ctx context.Context, c *app.RequestContext) {
	if chatSessions == nil {
		response.Error(ctx, c, 503, "会话服务未就绪")
		return
	}
	var data any
	var err error
	id := c.Param("id")
	switch string(c.Method()) {
	case "GET":
		if id != "" {
			data, err = chatSessions.GetSessionWithMessages(ctx, id)
		} else {
			page, e1 := strconv.Atoi(c.DefaultQuery("page", "1"))
			size, e2 := strconv.Atoi(c.DefaultQuery("page_size", "40"))
			if e1 != nil || e2 != nil {
				response.BadRequest(ctx, c, "分页参数必须为整数")
				return
			}
			items, total, e := chatSessions.ListSessions(ctx, page, size)
			err = e
			data = map[string]any{"items": items, "total": total}
		}
	case "POST", "PATCH":
		var p a.SessionPatch
		if len(c.Request.Body()) > 0 {
			if err := json.Unmarshal(c.Request.Body(), &p); err != nil {
				response.BadRequest(ctx, c, "会话参数无效")
				return
			}
		}
		if id == "" {
			data, err = chatSessions.CreateSession(ctx, p)
		} else {
			err = chatSessions.RenameSession(ctx, id, p)
		}
	case "DELETE":
		err = chatSessions.DeleteSession(ctx, id)
	}
	if err != nil {
		switch {
		case errors.Is(err, a.ErrSessionIdentity):
			response.Unauthorized(ctx, c, err.Error())
		case errors.Is(err, a.ErrSessionNotFound):
			response.NotFound(ctx, c, err.Error())
		case errors.Is(err, a.ErrSessionInput):
			response.BadRequest(ctx, c, err.Error())
		default:
			response.InternalServerError(ctx, c, "会话操作失败")
		}
		return
	}
	response.Success(ctx, c, data)
}
