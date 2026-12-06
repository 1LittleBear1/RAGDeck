package kb

import (
	"context"
	"errors"
	"fmt"
	"interview-agents/internal/auth"
	docdomain "interview-agents/internal/contexts/document/domain"
	"log"
	"strconv"

	"github.com/cloudwego/hertz/pkg/app"
	"interview-agents/api/response"
	"interview-agents/internal/contexts/kb/application"
	"interview-agents/internal/contexts/kb/domain"
)

// GetDocumentOutline 解析文档版本，调用阅读服务并返回章节树。
func GetDocumentOutline(ctx context.Context, c *app.RequestContext) {
	cmd, svc, ok := documentReadRequest(ctx, c)
	if !ok {
		return
	}
	result, err := svc.GetOutline(ctx, cmd)
	if err != nil {
		documentReadError(ctx, c, err)
		return
	}
	response.Success(ctx, c, struct {
		application.DocumentOutlineResult
		Sections []outlineSection `json:"sections"`
	}{result, drawerSections(result.Nodes)})
}

// 兼容现有文档透视抽屉的字段，完整版本目录由 nodes 提供。
type outlineSection struct {
	ID         string           `json:"id"`
	Title      string           `json:"title"`
	Level      int              `json:"level"`
	ChunkIndex int              `json:"chunk_index"`
	PageNumber int              `json:"page_number,omitempty"`
	Children   []outlineSection `json:"children,omitempty"`
}

func drawerSections(nodes []*domain.OutlineTreeNode) []outlineSection {
	sections := make([]outlineSection, 0, len(nodes))
	for _, n := range nodes {
		sections = append(sections, outlineSection{ID: n.NodeKey, Title: n.Title, Level: n.Level, ChunkIndex: n.ChunkStart, PageNumber: n.PageStart, Children: drawerSections(n.Children)})
	}
	return sections
}

// GetDocumentChunkWindow 解析滑窗或章节区间，调用阅读服务并返回有序原文。
func GetDocumentChunkWindow(ctx context.Context, c *app.RequestContext) {
	base, svc, ok := documentReadRequest(ctx, c)
	if !ok {
		return
	}
	cmd := application.ReadChunkWindowCommand{QueryDocumentOutlineCommand: base}
	for _, arg := range []struct {
		name string
		dest **int
	}{
		{"chunk_index", &cmd.ChunkIndex}, {"before", &cmd.Before}, {"after", &cmd.After}, {"chunk_start", &cmd.ChunkStart}, {"chunk_end", &cmd.ChunkEnd}, {"max_chars", &cmd.MaxChars},
	} {
		if !c.QueryArgs().Has(arg.name) {
			continue
		}
		value, err := strconv.Atoi(c.Query(arg.name))
		if err != nil {
			response.BadRequest(ctx, c, fmt.Sprintf("%s 必须为整数", arg.name))
			return
		}
		*arg.dest = &value
	}
	result, err := svc.ReadChunkWindow(ctx, cmd)
	if err != nil {
		documentReadError(ctx, c, err)
		return
	}
	response.Success(ctx, c, result)
}

func documentReadRequest(ctx context.Context, c *app.RequestContext) (application.QueryDocumentOutlineCommand, *application.DocumentReadService, bool) {
	cmd := application.QueryDocumentOutlineCommand{Scope: actorScope(c)}
	if cmd.Scope.UserID == 0 {
		response.Unauthorized(ctx, c, "请先登录")
		return cmd, nil, false
	}
	id, err := strconv.ParseUint(c.Param("doc_id"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(ctx, c, "doc_id 必须为正整数")
		return cmd, nil, false
	}
	cmd.DocumentID = id
	if c.QueryArgs().Has("version") {
		v, err := strconv.ParseUint(c.Query("version"), 10, 32)
		if err != nil {
			response.BadRequest(ctx, c, "version 必须为非负整数")
			return cmd, nil, false
		}
		cmd.Version = uint32(v)
	}
	factory := getKBFactory()
	if factory == nil {
		response.InternalServerError(ctx, c, "文档阅读服务暂不可用")
		return cmd, nil, false
	}
	return cmd, factory.DocumentReadService(), true
}

func documentReadError(ctx context.Context, c *app.RequestContext, err error) {
	switch {
	case errors.Is(err, domain.ErrDocumentNotFound):
		response.NotFound(ctx, c, "文档不存在")
	case errors.Is(err, domain.ErrInvalidWindowRange):
		response.BadRequest(ctx, c, err.Error())
	case errors.Is(err, domain.ErrSnapshotNotReady):
		response.Error(ctx, c, 409, err.Error())
	default:
		log.Printf("文档阅读失败：%v", err)
		response.InternalServerError(ctx, c, "读取文档失败")
	}
}

func SummarizeDocumentOutline(ctx context.Context, c *app.RequestContext) {
	identity, ok := auth.GetIdentityOk(ctx)
	if !ok || identity.UserID == 0 {
		response.Unauthorized(ctx, c, "请先登录")
		return
	}
	if identity.AuthType != auth.AuthTypeJWT || !auth.HasPermission(identity.Role, auth.PermKBWrite) {
		response.Error(ctx, c, 403, "缺少知识库写权限")
		return
	}
	cmd, svc, ok := documentReadRequest(ctx, c)
	if !ok {
		return
	}
	if cmd.Scope.TenantID != identity.TenantID || cmd.Scope.UserID != identity.UserID {
		response.Error(ctx, c, 403, "身份作用域不一致")
		return
	}
	var body struct {
		Force      bool `json:"force"`
		OnlyFailed bool `json:"retry_failed_only"`
	}
	if len(c.Request.Body()) > 0 {
		if err := c.BindJSON(&body); err != nil {
			response.BadRequest(ctx, c, "摘要参数无效")
			return
		}
	}
	v, err := svc.StartSummary(ctx, cmd, docdomain.SummaryBuildOptions{OnlyFailed: body.OnlyFailed, ForceRebuild: body.Force})
	if errors.Is(err, application.ErrKBAccessDenied) {
		response.Error(ctx, c, 403, "无权为该文档生成摘要")
		return
	}
	if err != nil {
		documentReadError(ctx, c, err)
		return
	}
	response.Success(ctx, c, map[string]any{"status": "accepted", "version": v})
}
