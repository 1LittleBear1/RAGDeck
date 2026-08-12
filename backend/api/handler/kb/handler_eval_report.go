package kb

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"interview-agents/api/response"
	"interview-agents/internal/contexts/evaluation/application"
	"interview-agents/internal/contexts/evaluation/domain"
	"interview-agents/internal/contexts/evaluation/infrastructure"
	"interview-agents/internal/contexts/evaluation/infrastructure/persistence"
	"interview-agents/internal/contexts/evaluation/interfaces"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
)

var evalReportService = application.NewEvalReportService(
	persistence.NewEvalRunRepository(),
	infrastructure.NewReportStore(),
	infrastructure.NewRetrieveLogFinder(),
)

// GetEvalReport 处理查询评测报告的请求。
// 请求：需管理员权限，路径参数 run_id；调用 evalReportService.GetReport 获取报告，返回报告详情。
func GetEvalReport(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	runID := strings.TrimSpace(c.Param("run_id"))
	report, err := evalReportService.GetReport(ctx, runID)
	if err != nil {
		response.ErrorFromErr(ctx, c, err)
		return
	}

	response.Success(ctx, c, report)
}

// ListEvalFailureCases 处理分页列出评测失败用例的请求。
// 请求：需管理员权限，路径参数 run_id，支持 failure_reason/query_type/tag 过滤；
// 调用 evalReportService.ListFailureCases 查询，返回失败用例列表。
func ListEvalFailureCases(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	runID := strings.TrimSpace(c.Param("run_id"))
	page, pageSize := getPagination(c)

	result, err := evalReportService.ListFailureCases(ctx, runID, application.FailureCaseFilter{
		FailureReason: strings.TrimSpace(string(c.Query("failure_reason"))),
		QueryType:     strings.TrimSpace(string(c.Query("query_type"))),
		Tag:           strings.TrimSpace(string(c.Query("tag"))),
		Page:          page,
		PageSize:      pageSize,
	})
	if err != nil {
		response.ErrorFromErr(ctx, c, err)
		return
	}

	response.Success(ctx, c, interfaces.ConvertFailureCaseList(result))
}

// ExportEvalReport 处理导出评测报告的请求。
// 请求：需管理员权限，路径参数 run_id，查询参数 format（json/markdown，默认 json）；
// 以文件下载形式返回报告内容。
func ExportEvalReport(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	runID := strings.TrimSpace(c.Param("run_id"))
	report, err := evalReportService.GetReport(ctx, runID)
	if err != nil {
		response.ErrorFromErr(ctx, c, err)
		return
	}

	format := strings.TrimSpace(string(c.Query("format")))
	switch format {
	case "", "json":
		c.Header("Content-Type", "application/json; charset=utf-8")
		c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s.json\"", runID))
		c.JSON(consts.StatusOK, report)
	case "markdown":
		c.Header("Content-Type", "text/markdown; charset=utf-8")
		c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s.md\"", runID))
		c.String(consts.StatusOK, domain.RenderMarkdownReport(report))
	default:
		response.BadRequest(ctx, c, "format must be json or markdown")
	}
}

// 确保 json 包被使用（ExportEvalReport 中间接使用 c.JSON）。
var _ = json.Marshal

// stringSliceContains 检查字符串切片中是否包含目标字符串（忽略大小写）。
// 保留此函数以兼容 handler_strategy_insights_test.go 中的测试断言。
func stringSliceContains(items []string, target string) bool {
	target = strings.TrimSpace(target)
	if target == "" {
		return false
	}
	for _, item := range items {
		if strings.EqualFold(strings.TrimSpace(item), target) {
			return true
		}
	}
	return false
}
