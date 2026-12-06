package kb

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strconv"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"
	"interview-agents/api/response"
	"interview-agents/internal/contexts/kb/application"
	"interview-agents/internal/contexts/kb/domain"
)

func ImportURLDocument(ctx context.Context, c *app.RequestContext) {
	scope := actorScope(c)
	if scope.UserID == 0 {
		response.Unauthorized(ctx, c, "请先登录")
		return
	}
	id, err := strconv.ParseUint(c.Param("kb_id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(ctx, c, "kb_id 必须为正整数")
		return
	}
	var body struct {
		URL   string `json:"url"`
		Title string `json:"title"`
	}
	if err := json.Unmarshal(c.Request.Body(), &body); err != nil || strings.TrimSpace(body.URL) == "" {
		response.BadRequest(ctx, c, "请提供包含网页 URL 的 JSON 请求体")
		return
	}
	factory := getKBFactory()
	if factory == nil {
		response.InternalServerError(ctx, c, "网页导入服务暂不可用")
		return
	}
	result, err := factory.URLImportService().ImportURL(ctx, application.ImportURLCommand{Scope: scope, KBID: id, URL: body.URL, Title: body.Title})
	if err != nil {
		writeURLImportError(ctx, c, err)
		return
	}
	response.Success(ctx, c, result)
}

func writeURLImportError(ctx context.Context, c *app.RequestContext, err error) {
	if errors.Is(err, application.ErrKBNotFound) {
		response.NotFound(ctx, c, "知识库不存在")
		return
	}
	for _, item := range []struct {
		cause  error
		status int
	}{
		{domain.ErrInvalidImportURL, 400}, {domain.ErrSSRFBlocked, 400}, {domain.ErrURLContentTypeUnsupported, 400}, {domain.ErrURLBodyTooLarge, 413},
		{domain.ErrURLContentInsufficient, 422}, {domain.ErrURLFetchRateLimited, 429}, {domain.ErrURLFetchFailed, 502},
	} {
		if errors.Is(err, item.cause) {
			response.Error(ctx, c, item.status, item.cause.Error())
			return
		}
	}
	log.Printf("网页导入失败：%v", err)
	response.InternalServerError(ctx, c, "网页导入失败")
}
