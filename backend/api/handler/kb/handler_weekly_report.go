// Package kb（周报模块）提供周报生成 Handler。
package kb

import (
	"context"

	"interview-agents/api/response"

	"github.com/cloudwego/hertz/pkg/app"
)

// GetWeeklyReport 处理获取周报的请求。
// 请求：需管理员权限；调用 buildWeeklyReport 聚合最近一周的指标数据生成周报，返回报告内容。
func GetWeeklyReport(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	report, err := buildWeeklyReport(ctx)
	if err != nil {
		response.ErrorFromErr(ctx, c, err)
		return
	}
	response.Success(ctx, c, report)
}
