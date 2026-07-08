package infrastructure

import (
	"context"
	"time"

	"interview-agents/internal/contexts/governance/domain"
	"interview-agents/internal/milvus/retrieval"
	"interview-agents/internal/model"
	"interview-agents/internal/rag/experiment"
	"interview-agents/internal/rag/indexlifecycle"
	"interview-agents/internal/rag/release"
)

// GateDataCollector 治理门数据采集器实现，从 model DAO、indexlifecycle、experiment 等数据源聚合 GateInput。
// DAO 错误时设置对应指标 DataError 并返回 error，由 application 层决定是否忽略。
type GateDataCollector struct{}

// NewGateDataCollector 创建治理门数据采集器。
func NewGateDataCollector() *GateDataCollector {
	return &GateDataCollector{}
}

// CollectGateInput 采集指定时间窗口内的治理门输入数据。
// 尽可能采集所有数据源，即使部分 DAO 失败也继续采集其余数据。
// 返回第一个遇到的 DAO 错误，由 application 层决定严格或宽容处理。
func (c *GateDataCollector) CollectGateInput(ctx context.Context, since, until time.Time) (domain.GateInput, error) {
	now := time.Now().UTC()
	input := domain.GateInput{
		GeneratedAt:             now,
		CostDataAvailable:       domain.DataAvailable,
		AuditDataAvailable:      domain.DataAvailable,
		IndexDataAvailable:      domain.DataAvailable,
		ExperimentDataAvailable: domain.DataAvailable,
		ReleaseDataAvailable:    domain.DataAvailable,
	}

	var firstErr error

	// 采集检索日志
	retrieveLogs, err := model.KBRetrieveLogDao.ListByCreatedAt(since, until, nil)
	if err != nil {
		input.AuditDataAvailable = domain.DataError
		input.ExperimentDataAvailable = domain.DataError
		input.ReleaseDataAvailable = domain.DataError
		if firstErr == nil {
			firstErr = err
		}
		retrieveLogs = nil
	}

	// 采集成本追踪
	costTraces, err := model.KBCostTraceDao.ListByCreatedAt(since, until, nil)
	if err != nil {
		input.CostDataAvailable = domain.DataError
		if firstErr == nil {
			firstErr = err
		}
		costTraces = nil
	}

	// 采集索引注册
	indexRegistry, err := indexlifecycle.ListRegistry()
	if err != nil {
		input.IndexDataAvailable = domain.DataError
		if firstErr == nil {
			firstErr = err
		}
		indexRegistry = nil
	}

	// 采集审计事件
	auditEvents, err := model.KBAuditEventDao.List(200)
	if err != nil {
		input.AuditDataAvailable = domain.DataError
		if firstErr == nil {
			firstErr = err
		}
		auditEvents = nil
	}

	// 计算成本指标
	if input.CostDataAvailable != domain.DataError {
		input.CostPer1KQueries = computeLatestCostPer1K(costTraces, since)
		if len(costTraces) == 0 {
			input.CostDataAvailable = domain.DataEmpty
		}
	}

	// 计算审计指标
	if input.AuditDataAvailable != domain.DataError {
		input.AuditCoverageRate = computeAuditCoverageRate(retrieveLogs, auditEvents)
		if len(retrieveLogs) == 0 {
			input.AuditDataAvailable = domain.DataEmpty
		}
	}

	// 计算索引健康分
	if input.IndexDataAvailable != domain.DataError {
		input.CollectionHealthScore = computeCollectionHealthScore(indexRegistry)
		if len(indexRegistry) == 0 {
			input.IndexDataAvailable = domain.DataEmpty
		}
	}

	// 计算实验错误率回归
	if input.ExperimentDataAvailable != domain.DataError {
		input.ExperimentErrorDeltas = computeExperimentErrorDeltas(retrieveLogs)
		if len(input.ExperimentErrorDeltas) == 0 {
			input.ExperimentDataAvailable = domain.DataEmpty
		}
	}

	// 计算发布回滚建议
	if input.ReleaseDataAvailable != domain.DataError {
		input.RollbackRecommended = computeRollbackRecommended(retrieveLogs)
		if len(retrieveLogs) == 0 {
			input.ReleaseDataAvailable = domain.DataEmpty
		}
	}

	return input, firstErr
}

// computeLatestCostPer1K 计算最近一小时桶的每千次问答成本，与历史 buildCostOverviewSeries 行为一致。
func computeLatestCostPer1K(costs []*model.KBCostTrace, since time.Time) float64 {
	if len(costs) == 0 {
		return 0
	}
	bucketSize := time.Hour
	bucketCount := 24
	start := alignTimeBucket(since, bucketSize)

	type aggregate struct {
		totalCost float64
		queries   int
	}
	aggregates := make([]aggregate, bucketCount)
	for _, item := range costs {
		if item == nil {
			continue
		}
		index := costBucketIndex(item.CreatedAt.UTC(), start, bucketSize, bucketCount)
		if index < 0 {
			continue
		}
		aggregates[index].totalCost += item.TotalCost
		aggregates[index].queries++
	}
	last := aggregates[bucketCount-1]
	if last.queries > 0 {
		return last.totalCost / float64(last.queries) * 1000
	}
	return 0
}

// computeAuditCoverageRate 计算审计覆盖率，与历史 GetGovernanceGate 行为一致。
func computeAuditCoverageRate(retrieveLogs []*model.KBRetrieveLog, auditEvents []*model.KBAuditEvent) float64 {
	if len(retrieveLogs) == 0 {
		return 1.0
	}
	rate := float64(len(auditEvents)) / float64(len(retrieveLogs))
	if rate > 1 {
		rate = 1
	}
	return rate
}

// computeCollectionHealthScore 计算 collection 健康分，与历史 GetGovernanceGate 行为一致。
func computeCollectionHealthScore(registry []*model.KBIndexRegistry) float64 {
	if len(registry) == 0 {
		return 0.0
	}
	healthy := 0
	for _, item := range registry {
		if item != nil && (item.BuildStatus == model.IndexBuildStatusReady || item.BuildStatus == model.IndexBuildStatusSwitched) {
			healthy++
		}
	}
	return float64(healthy) / float64(len(registry))
}

// computeExperimentErrorDeltas 从检索日志计算实验错误率回归值列表。
func computeExperimentErrorDeltas(retrieveLogs []*model.KBRetrieveLog) []float64 {
	logs := make([]experiment.RetrieveLogLike, 0, len(retrieveLogs))
	for _, item := range retrieveLogs {
		if item != nil {
			logs = append(logs, governanceRetrieveLogAdapter{item})
		}
	}
	summary := experiment.BuildSummary(logs)
	deltas := make([]float64, 0, len(summary))
	for _, item := range summary {
		deltas = append(deltas, item.ErrorRateDelta)
	}
	return deltas
}

// computeRollbackRecommended 从检索日志计算是否建议回滚，与历史 buildReleaseSummary 行为一致。
// 触发回滚建议的条件：phase2 错误率 >3%、phase2 Empty-After-Filter >15%、或 P95 延迟 >2000ms。
func computeRollbackRecommended(logs []*model.KBRetrieveLog) bool {
	phase2Requests := 0
	phase2Failures := 0
	phase2EmptyAfterFilter := 0
	durationValues := make([]int64, 0, len(logs))
	for _, item := range logs {
		if item == nil {
			continue
		}
		if item.DurationMs > 0 {
			durationValues = append(durationValues, item.DurationMs)
		}
		if item.Strategy != release.StrategyPhase2 {
			continue
		}
		phase2Requests++
		if item.ResultStatus == model.RetrieveResultStatusError || item.ResultStatus == model.RetrieveResultStatusTimeout {
			phase2Failures++
		}
		if item.EmptyReason == retrieval.EmptyReasonAfterFilter {
			phase2EmptyAfterFilter++
		}
	}
	if phase2Requests > 0 {
		errorRate := float64(phase2Failures) / float64(phase2Requests)
		emptyAfterFilterRate := float64(phase2EmptyAfterFilter) / float64(phase2Requests)
		if errorRate > 0.03 || emptyAfterFilterRate > 0.15 {
			return true
		}
	}
	return percentileInt64(durationValues, 0.95) > 2000
}

// percentileInt64 计算有序切片的第 q 分位数值，与历史 handler.percentileInt64 行为一致。
func percentileInt64(values []int64, q float64) int64 {
	if len(values) == 0 {
		return 0
	}
	if q <= 0 {
		q = 0
	}
	if q >= 1 {
		q = 1
	}
	sorted := append([]int64(nil), values...)
	for i := 0; i < len(sorted); i++ {
		for j := i + 1; j < len(sorted); j++ {
			if sorted[j] < sorted[i] {
				sorted[i], sorted[j] = sorted[j], sorted[i]
			}
		}
	}
	index := int(float64(len(sorted)-1) * q)
	return sorted[index]
}

// governanceRetrieveLogAdapter 将 model.KBRetrieveLog 适配为 experiment.RetrieveLogLike。
type governanceRetrieveLogAdapter struct {
	entry *model.KBRetrieveLog
}

func (a governanceRetrieveLogAdapter) GetExperimentID() string {
	if a.entry == nil {
		return ""
	}
	return a.entry.ExperimentID
}

func (a governanceRetrieveLogAdapter) GetExperimentGroup() string {
	if a.entry == nil {
		return ""
	}
	return a.entry.ExperimentGroup
}

func (a governanceRetrieveLogAdapter) GetDurationMS() int64 {
	if a.entry == nil {
		return 0
	}
	return a.entry.DurationMs
}

func (a governanceRetrieveLogAdapter) GetContextTokens() int {
	if a.entry == nil {
		return 0
	}
	return a.entry.ContextTokens
}

func (a governanceRetrieveLogAdapter) GetResultStatus() string {
	if a.entry == nil {
		return ""
	}
	return string(a.entry.ResultStatus)
}

// alignTimeBucket 将时间对齐到桶边界，与历史 handler.alignTimeBucket 行为一致。
func alignTimeBucket(ts time.Time, bucketSize time.Duration) time.Time {
	if bucketSize <= 0 {
		return ts.UTC()
	}
	utc := ts.UTC()
	seconds := int64(bucketSize / time.Second)
	if seconds <= 0 {
		return utc
	}
	return time.Unix((utc.Unix()/seconds)*seconds, 0).UTC()
}

// costBucketIndex 计算时间戳所属的桶索引，与历史 handler.bucketIndex 行为一致。
func costBucketIndex(ts, start time.Time, bucketSize time.Duration, bucketCount int) int {
	if ts.Before(start) {
		return -1
	}
	offset := ts.Sub(start)
	if offset < 0 {
		return -1
	}
	index := int(offset / bucketSize)
	if index >= bucketCount {
		return -1
	}
	return index
}
