package kb

import (
	"context"
	"time"

	"interview-agents/api/response"
	obs "interview-agents/internal/contexts/governance/application/observability"

	"github.com/cloudwego/hertz/pkg/app"
)

// GetSemanticCacheGate 处理获取语义缓存 Gate 判定结果的请求。
// 请求：需管理员权限；计算过去 24 小时的命中率、lookup P95、误命中、成本节省等指标，
// 返回 semanticCacheGateResponse。
func GetSemanticCacheGate(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	response.Success(ctx, c, computeSemanticCacheGate(time.Now().UTC()))
}

// GetSemanticCacheAcceptance 处理获取语义缓存 L5 验收报告的请求。
// 请求：需管理员权限；基于 Gate 结果生成验收判定、灰度计划和回滚计划，
// 返回 semanticCacheAcceptanceResponse。
func GetSemanticCacheAcceptance(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	now := time.Now().UTC()
	gate := computeSemanticCacheGate(now)
	accepted := gate.Passed
	notes := []string{
		"确认关闭 enable_semantic_cache 后主链路恢复为原始检索路径",
		"确认回填停止后仅保留旧 Redis 数据，不再新增读取依赖",
		"确认命中日志、成本日志、调试视图都能解释缓存行为",
	}
	if !accepted {
		notes = append(notes, "当前语义缓存专项 Gate 未通过，建议继续内部观察或执行回滚演练")
	}

	response.Success(ctx, c, semanticCacheAcceptanceResponse{
		GeneratedAt:     now,
		Phase:           "L5",
		Gate:            gate,
		CanaryPlan:      semanticCacheCanaryPlan(),
		RollbackPlan:    semanticCacheRollbackPlan(),
		Accepted:        accepted,
		AcceptanceNotes: notes,
	})
}

// GetSemanticCacheReport 处理获取语义缓存 L6 综合报告的请求。
// 请求：需管理员权限；汇总 Gate 结果、发布摘要、实施流程、测试覆盖和收益数据，
// 返回 semanticCacheReportResponse。
func GetSemanticCacheReport(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	response.Success(ctx, c, buildSemanticCacheReport(time.Now().UTC()))
}

var listSemanticCacheRetrieveLogs = obs.DefaultCacheReportService().Logs
var listSemanticCacheCostTraces = obs.DefaultCacheReportService().Costs

func reportService() obs.CacheReportService {
	return obs.CacheReportService{Logs: listSemanticCacheRetrieveLogs, Costs: listSemanticCacheCostTraces}
}
func computeSemanticCacheGate(now time.Time) obs.SemanticCacheGateResponse {
	return reportService().Gate(now)
}
func buildSemanticCacheReport(now time.Time) obs.SemanticCacheReportResponse {
	return reportService().Report(now)
}

type semanticCacheGateResponse = obs.SemanticCacheGateResponse
type semanticCacheAcceptanceResponse = obs.SemanticCacheAcceptanceResponse
type semanticCacheReportResponse = obs.SemanticCacheReportResponse

var uniqueSemanticCacheStrings = obs.UniqueSemanticCacheStrings
var semanticCacheCanaryPlan = obs.SemanticCacheCanaryPlan
var semanticCacheRollbackPlan = obs.SemanticCacheRollbackPlan
