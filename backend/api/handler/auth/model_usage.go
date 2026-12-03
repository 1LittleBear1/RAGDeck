package auth

import (
	"context"
	"errors"
	"github.com/cloudwego/hertz/pkg/app"
	"interview-agents/api/response"
	identity "interview-agents/internal/auth"
	a "interview-agents/internal/contexts/modelgateway/application"
	"strconv"
	"time"
)

var usageQuery *a.UsageQueryService

func InitModelUsageHandler(s *a.UsageQueryService) { usageQuery = s }
func usageFilter(ctx context.Context, c *app.RequestContext) (a.UsageFilter, bool) {
	id, ok := identity.GetIdentityOk(ctx)
	if !ok || id.AuthType != identity.AuthTypeJWT || id.TenantID == 0 || id.UserID == 0 {
		response.Unauthorized(ctx, c, "请先登录")
		return a.UsageFilter{}, false
	}
	if usageQuery == nil {
		response.Error(ctx, c, 503, "用量服务未初始化")
		return a.UsageFilter{}, false
	}
	f := a.UsageFilter{TenantID: id.TenantID, Scene: string(c.Query("scene"))}
	if !identity.IsAdmin(ctx) {
		f.UserID = uint64(id.UserID)
	}
	return f, true
}
func parseNumber(value string, def int) (int, error) {
	if value == "" {
		return def, nil
	}
	return strconv.Atoi(value)
}
func parseBoundary(value string, end bool) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, value); err == nil {
		return t, nil
	}
	t, err := time.Parse("2006-01-02", value)
	if end {
		t = t.AddDate(0, 0, 1)
	}
	return t, err
}
func writeUsageError(ctx context.Context, c *app.RequestContext, err error) {
	if errors.Is(err, a.ErrInvalidFilter) {
		response.BadRequest(ctx, c, "用量查询参数无效")
		return
	}
	response.InternalServerError(ctx, c, "用量查询失败")
}

// ModelUsageSummary 按登录身份查询指定时间段的用量汇总。
func ModelUsageSummary(ctx context.Context, c *app.RequestContext) {
	f, ok := usageFilter(ctx, c)
	if !ok {
		return
	}
	from, to := string(c.Query("from")), string(c.Query("to"))
	if from != "" || to != "" {
		var err error
		f.From, err = parseBoundary(from, false)
		if err == nil {
			f.To, err = parseBoundary(to, true)
		}
		if err != nil {
			writeUsageError(ctx, c, a.ErrInvalidFilter)
			return
		}
	} else {
		days, err := parseNumber(string(c.Query("days")), 7)
		if err != nil || days < 1 || days > 3660 {
			writeUsageError(ctx, c, a.ErrInvalidFilter)
			return
		}
		f.To = time.Now()
		f.From = f.To.AddDate(0, 0, -days)
	}
	out, err := usageQuery.GetSummary(ctx, f.TenantID, f.UserID, f.From, f.To, f.Scene)
	if err != nil {
		writeUsageError(ctx, c, err)
		return
	}
	response.Success(ctx, c, out)
}

// ModelUsageLogs 分页读取当前租户及授权用户的调用明细。
func ModelUsageLogs(ctx context.Context, c *app.RequestContext) {
	f, ok := usageFilter(ctx, c)
	if !ok {
		return
	}
	var err error
	f.Page, err = parseNumber(string(c.Query("page")), 1)
	if err == nil {
		f.PageSize, err = parseNumber(string(c.Query("page_size")), 20)
	}
	if err != nil {
		writeUsageError(ctx, c, a.ErrInvalidFilter)
		return
	}
	f.Status = string(c.Query("status"))
	rows, count, err := usageQuery.ListLogs(ctx, f)
	if err != nil {
		writeUsageError(ctx, c, err)
		return
	}
	response.Success(ctx, c, map[string]any{"items": rows, "total": count, "page": f.Page, "page_size": f.PageSize})
}
