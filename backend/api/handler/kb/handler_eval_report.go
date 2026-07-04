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
