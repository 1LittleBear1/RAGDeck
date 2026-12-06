package observability

import (
	"fmt"
	"strings"
	"time"

	govapplication "interview-agents/internal/contexts/governance/application"
	queries "interview-agents/internal/contexts/governance/infrastructure/observations"
	retrievalapp "interview-agents/internal/contexts/retrieval/application"
	myerrors "interview-agents/internal/errors"
	"interview-agents/internal/model"
)

type ReleaseSummaryResponse struct {
	WindowMinutes         int            `json:"window_minutes"`           // 统计时间窗口（分钟）
	Since                 time.Time      `json:"since"`                    // 统计起始时间
	TotalRequests         int            `json:"total_requests"`           // 总请求数
	StrategyCounts        map[string]int `json:"strategy_counts"`          // 按策略分组计数
	ReleaseStageCounts    map[string]int `json:"release_stage_counts"`     // 按发布阶段分组计数
	ResultStatusCounts    map[string]int `json:"result_status_counts"`     // 按结果状态分组计数
	EmptyReasonCounts     map[string]int `json:"empty_reason_counts"`      // 按空结果原因分组计数
	RouteContribution     map[string]int `json:"route_contribution"`       // 路由贡献度（dense/sparse）
	RewriteGainBuckets    map[string]int `json:"rewrite_gain_buckets"`     // 重写增益分布
	RewriteAppliedRate    float64        `json:"rewrite_applied_rate"`     // 重写应用率
	ParentFillRate        float64        `json:"parent_fill_rate"`         // 父填充应用率
	EvidenceRefusalRate   float64        `json:"evidence_refusal_rate"`    // 证据拒绝率
	ModelRewriteErrorRate float64        `json:"model_rewrite_error_rate"` // 模型重写错误率
	AvgCitationSupport    float64        `json:"avg_citation_support"`     // 平均引用支持度
	P95DurationMs         int64          `json:"p95_duration_ms"`          // P95 检索延迟（毫秒）
	P95RerankMs           int64          `json:"p95_rerank_ms"`            // P95 重排延迟（毫秒）
	RollbackRecommended   bool           `json:"rollback_recommended"`     // 是否建议回滚
	Risks                 []string       `json:"risks"`                    // 风险提示列表
	AcceptanceTemplate    string         `json:"acceptance_template"`      // 验收模板路径
}

func PercentileInt64(values []int64, q float64) int64 {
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

func ResolveMetricsOverviewRange(rangeName string) (time.Duration, time.Duration, int, bool) {
	switch rangeName {
	case "1h":
		return time.Hour, 5 * time.Minute, 12, true
	case "24h":
		return 24 * time.Hour, time.Hour, 24, true
	case "7d":
		return 7 * 24 * time.Hour, 6 * time.Hour, 28, true
	default:
		return 0, 0, 0, false
	}
}

func AlignTimeBucket(ts time.Time, bucketSize time.Duration) time.Time {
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

func BuildIngestSuccessRateSeries(jobs []*model.KBIngestJob, start time.Time, bucketSize time.Duration, bucketCount int) []MetricsOverviewBucketRate {
	if len(jobs) == 0 {
		return []MetricsOverviewBucketRate{}
	}

	type aggregate struct {
		total   int
		success int
	}

	aggregates := make([]aggregate, bucketCount)
	for _, job := range jobs {
		if job == nil {
			continue
		}
		index := BucketIndex(job.CreatedAt.UTC(), start, bucketSize, bucketCount)
		if index < 0 {
			continue
		}
		switch job.Status {
		case model.KBIngestJobStatusCompleted:
			aggregates[index].total++
			aggregates[index].success++
		case model.KBIngestJobStatusFailed, model.KBIngestJobStatusDead:
			aggregates[index].total++
		}
	}

	series := make([]MetricsOverviewBucketRate, 0, bucketCount)
	for i := 0; i < bucketCount; i++ {
		rate := 0.0
		if aggregates[i].total > 0 {
			rate = float64(aggregates[i].success) / float64(aggregates[i].total)
		}
		series = append(series, MetricsOverviewBucketRate{
			Bucket:  start.Add(time.Duration(i) * bucketSize),
			Rate:    rate,
			Total:   aggregates[i].total,
			Success: aggregates[i].success,
		})
	}
	return series
}

func BuildRetrieveRequestCountSeries(logs []*model.KBRetrieveLog, start time.Time, bucketSize time.Duration, bucketCount int) []MetricsOverviewBucketCount {
	if len(logs) == 0 {
		return []MetricsOverviewBucketCount{}
	}

	counts := make([]int, bucketCount)
	for _, logEntry := range logs {
		if logEntry == nil {
			continue
		}
		index := BucketIndex(logEntry.CreatedAt.UTC(), start, bucketSize, bucketCount)
		if index >= 0 {
			counts[index]++
		}
	}

	series := make([]MetricsOverviewBucketCount, 0, bucketCount)
	for i := 0; i < bucketCount; i++ {
		series = append(series, MetricsOverviewBucketCount{
			Bucket: start.Add(time.Duration(i) * bucketSize),
			Count:  counts[i],
		})
	}
	return series
}

func BuildRetrieveP95Series(logs []*model.KBRetrieveLog, start time.Time, bucketSize time.Duration, bucketCount int) []MetricsOverviewBucketP95 {
	if len(logs) == 0 {
		return []MetricsOverviewBucketP95{}
	}

	valuesByBucket := make([][]int64, bucketCount)
	for _, logEntry := range logs {
		if logEntry == nil {
			continue
		}
		index := BucketIndex(logEntry.CreatedAt.UTC(), start, bucketSize, bucketCount)
		if index >= 0 {
			valuesByBucket[index] = append(valuesByBucket[index], logEntry.DurationMs)
		}
	}

	series := make([]MetricsOverviewBucketP95, 0, bucketCount)
	for i := 0; i < bucketCount; i++ {
		series = append(series, MetricsOverviewBucketP95{
			Bucket: start.Add(time.Duration(i) * bucketSize),
			P95Ms:  PercentileInt64(valuesByBucket[i], 0.95),
		})
	}
	return series
}

func BuildRetrieveEmptyRateSeries(logs []*model.KBRetrieveLog, start time.Time, bucketSize time.Duration, bucketCount int) []MetricsOverviewBucketRate {
	if len(logs) == 0 {
		return []MetricsOverviewBucketRate{}
	}

	type aggregate struct {
		total int
		empty int
	}

	aggregates := make([]aggregate, bucketCount)
	for _, logEntry := range logs {
		if logEntry == nil {
			continue
		}
		index := BucketIndex(logEntry.CreatedAt.UTC(), start, bucketSize, bucketCount)
		if index < 0 {
			continue
		}
		aggregates[index].total++
		if logEntry.ResultStatus == model.RetrieveResultStatusNoResult {
			aggregates[index].empty++
		}
	}

	series := make([]MetricsOverviewBucketRate, 0, bucketCount)
	for i := 0; i < bucketCount; i++ {
		rate := 0.0
		if aggregates[i].total > 0 {
			rate = float64(aggregates[i].empty) / float64(aggregates[i].total)
		}
		series = append(series, MetricsOverviewBucketRate{
			Bucket: start.Add(time.Duration(i) * bucketSize),
			Rate:   rate,
			Total:  aggregates[i].total,
			Empty:  aggregates[i].empty,
		})
	}
	return series
}

func BuildParentFillAppliedRateSeries(logs []*model.KBRetrieveLog, start time.Time, bucketSize time.Duration, bucketCount int) []MetricsOverviewBucketRate {
	return BuildBucketRateSeries(logs, start, bucketSize, bucketCount, func(logEntry *model.KBRetrieveLog) bool {
		return logEntry.ParentFillCount > 0
	})
}

func BuildEvidenceRefusalRateSeries(logs []*model.KBRetrieveLog, start time.Time, bucketSize time.Duration, bucketCount int) []MetricsOverviewBucketRate {
	return BuildBucketRateSeries(logs, start, bucketSize, bucketCount, func(logEntry *model.KBRetrieveLog) bool {
		return strings.EqualFold(logEntry.EvidenceGateResult, retrievalapp.EvidenceGateResultRefused)
	})
}

func BuildRouteSpecificRewriteGainRateSeries(logs []*model.KBRetrieveLog, start time.Time, bucketSize time.Duration, bucketCount int) []MetricsOverviewBucketRate {
	return BuildBucketScopedRateSeries(logs, start, bucketSize, bucketCount,
		func(logEntry *model.KBRetrieveLog) bool {
			return strings.Contains(strings.ToLower(logEntry.RewriteStrategy), retrievalapp.RewriteStrategyRouteSpecific)
		},
		func(logEntry *model.KBRetrieveLog) bool {
			bucket := strings.TrimSpace(strings.ToLower(logEntry.RewriteGainBucket))
			return bucket == "gain_candidate" || bucket == "route_gain_candidate" || bucket == "model_gain_candidate"
		},
	)
}

func BuildModelRewriteErrorRateSeries(logs []*model.KBRetrieveLog, start time.Time, bucketSize time.Duration, bucketCount int) []MetricsOverviewBucketRate {
	return BuildBucketScopedRateSeries(logs, start, bucketSize, bucketCount,
		func(logEntry *model.KBRetrieveLog) bool {
			return strings.Contains(strings.ToLower(logEntry.RewriteStrategy), retrievalapp.RewriteStrategyModelAssistedShadow)
		},
		func(logEntry *model.KBRetrieveLog) bool {
			bucket := strings.TrimSpace(strings.ToLower(logEntry.RewriteGainBucket))
			return logEntry.ResultStatus == model.RetrieveResultStatusError ||
				logEntry.ResultStatus == model.RetrieveResultStatusTimeout ||
				strings.HasPrefix(bucket, "risk_") ||
				bucket == "error"
		},
	)
}

func BuildCitationSupportScoreSeries(logs []*model.KBRetrieveLog, start time.Time, bucketSize time.Duration, bucketCount int) []MetricsOverviewBucketAverage {
	if len(logs) == 0 {
		return []MetricsOverviewBucketAverage{}
	}

	type aggregate struct {
		total float64
		count int
	}
	aggregates := make([]aggregate, bucketCount)
	for _, logEntry := range logs {
		if logEntry == nil {
			continue
		}
		index := BucketIndex(logEntry.CreatedAt.UTC(), start, bucketSize, bucketCount)
		if index < 0 {
			continue
		}
		aggregates[index].total += logEntry.CitationSupportScore
		aggregates[index].count++
	}

	series := make([]MetricsOverviewBucketAverage, 0, bucketCount)
	for i := 0; i < bucketCount; i++ {
		avg := 0.0
		if aggregates[i].count > 0 {
			avg = aggregates[i].total / float64(aggregates[i].count)
		}
		series = append(series, MetricsOverviewBucketAverage{
			Bucket:  start.Add(time.Duration(i) * bucketSize),
			Average: avg,
			Count:   aggregates[i].count,
		})
	}
	return series
}

func BuildRouteContributionTotal(logs []*model.KBRetrieveLog) map[string]int {
	total := map[string]int{
		"dense":  0,
		"sparse": 0,
	}
	for _, logEntry := range logs {
		if logEntry == nil {
			continue
		}
		total["dense"] += logEntry.DenseContribution
		total["sparse"] += logEntry.SparseContribution
	}
	return total
}

func BuildRewriteGainBucketCounts(logs []*model.KBRetrieveLog) map[string]int {
	counts := make(map[string]int)
	for _, logEntry := range logs {
		if logEntry == nil {
			continue
		}
		bucket := strings.TrimSpace(logEntry.RewriteGainBucket)
		if bucket == "" {
			bucket = "unknown"
		}
		counts[bucket]++
	}
	return counts
}

func BuildBucketRateSeries(logs []*model.KBRetrieveLog, start time.Time, bucketSize time.Duration, bucketCount int, matched func(*model.KBRetrieveLog) bool) []MetricsOverviewBucketRate {
	return BuildBucketScopedRateSeries(logs, start, bucketSize, bucketCount,
		func(*model.KBRetrieveLog) bool { return true },
		matched,
	)
}

func BuildBucketScopedRateSeries(
	logs []*model.KBRetrieveLog,
	start time.Time,
	bucketSize time.Duration,
	bucketCount int,
	scoped func(*model.KBRetrieveLog) bool,
	matched func(*model.KBRetrieveLog) bool,
) []MetricsOverviewBucketRate {
	if len(logs) == 0 {
		return []MetricsOverviewBucketRate{}
	}

	type aggregate struct {
		total   int
		matched int
	}
	aggregates := make([]aggregate, bucketCount)
	for _, logEntry := range logs {
		if logEntry == nil || !scoped(logEntry) {
			continue
		}
		index := BucketIndex(logEntry.CreatedAt.UTC(), start, bucketSize, bucketCount)
		if index < 0 {
			continue
		}
		aggregates[index].total++
		if matched(logEntry) {
			aggregates[index].matched++
		}
	}

	series := make([]MetricsOverviewBucketRate, 0, bucketCount)
	for i := 0; i < bucketCount; i++ {
		rate := 0.0
		if aggregates[i].total > 0 {
			rate = float64(aggregates[i].matched) / float64(aggregates[i].total)
		}
		series = append(series, MetricsOverviewBucketRate{
			Bucket: start.Add(time.Duration(i) * bucketSize),
			Rate:   rate,
			Total:  aggregates[i].total,
			Empty:  aggregates[i].matched,
		})
	}
	return series
}

func BuildRetrieveErrorTopN(logs []*model.KBRetrieveLog) []MetricsOverviewErrorType {
	if len(logs) == 0 {
		return []MetricsOverviewErrorType{}
	}

	counts := make(map[string]int)
	for _, logEntry := range logs {
		if logEntry == nil || logEntry.ResultStatus != model.RetrieveResultStatusError {
			continue
		}
		errorCode := strings.TrimSpace(logEntry.ErrorCode)
		if errorCode == "" {
			errorCode = "unknown"
		}
		counts[errorCode]++
	}
	if len(counts) == 0 {
		return []MetricsOverviewErrorType{}
	}

	items := make([]MetricsOverviewErrorType, 0, len(counts))
	for errorCode, count := range counts {
		items = append(items, MetricsOverviewErrorType{
			ErrorCode: errorCode,
			Count:     count,
		})
	}

	for i := 0; i < len(items); i++ {
		for j := i + 1; j < len(items); j++ {
			if items[j].Count > items[i].Count || (items[j].Count == items[i].Count && items[j].ErrorCode < items[i].ErrorCode) {
				items[i], items[j] = items[j], items[i]
			}
		}
	}
	if len(items) > 5 {
		items = items[:5]
	}
	return items
}

func BuildCostOverviewSeries(costs []*model.KBCostTrace, start time.Time, bucketSize time.Duration, bucketCount int) []MetricsOverviewCostBreakdown {
	if len(costs) == 0 {
		return []MetricsOverviewCostBreakdown{}
	}

	type aggregate struct {
		totalCost         float64
		embeddingCost     float64
		retrievalCost     float64
		rerankCost        float64
		llmCost           float64
		vectorStorageCost float64
		contextTokens     int
		queries           int
	}

	aggregates := make([]aggregate, bucketCount)
	for _, item := range costs {
		if item == nil {
			continue
		}
		index := BucketIndex(item.CreatedAt.UTC(), start, bucketSize, bucketCount)
		if index < 0 {
			continue
		}
		aggregates[index].totalCost += item.TotalCost
		aggregates[index].embeddingCost += item.EmbeddingCost
		aggregates[index].retrievalCost += item.RetrievalCost
		aggregates[index].rerankCost += item.RerankCost
		aggregates[index].llmCost += item.LLMCost
		aggregates[index].vectorStorageCost += item.VectorStorageCost
		aggregates[index].contextTokens += item.ContextTokens
		aggregates[index].queries++
	}

	series := make([]MetricsOverviewCostBreakdown, 0, bucketCount)
	for i := 0; i < bucketCount; i++ {
		item := MetricsOverviewCostBreakdown{
			Bucket:            start.Add(time.Duration(i) * bucketSize),
			TotalCost:         aggregates[i].totalCost,
			EmbeddingCost:     aggregates[i].embeddingCost,
			RetrievalCost:     aggregates[i].retrievalCost,
			RerankCost:        aggregates[i].rerankCost,
			LLMCost:           aggregates[i].llmCost,
			VectorStorageCost: aggregates[i].vectorStorageCost,
		}
		if aggregates[i].queries > 0 {
			item.CostPer1KQueries = aggregates[i].totalCost / float64(aggregates[i].queries) * 1000
			item.AvgContextTokens = float64(aggregates[i].contextTokens) / float64(aggregates[i].queries)
		}
		series = append(series, item)
	}
	return series
}

func BucketIndex(ts, start time.Time, bucketSize time.Duration, bucketCount int) int {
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

type MetricsOverviewBucketRate struct {
	Bucket  time.Time `json:"bucket"`            // 时间桶起点
	Rate    float64   `json:"rate"`              // 比率值（0~1）
	Total   int       `json:"total"`             // 总数
	Success int       `json:"success,omitempty"` // 成功数
	Empty   int       `json:"empty,omitempty"`   // 空结果数
}

// metricsOverviewBucketCount 指标概览中的计数时序桶。
type MetricsOverviewBucketCount struct {
	Bucket time.Time `json:"bucket"` // 时间桶起点
	Count  int       `json:"count"`  // 计数值
}

// metricsOverviewBucketP95 指标概览中的 P95 延迟时序桶。
type MetricsOverviewBucketP95 struct {
	Bucket time.Time `json:"bucket"` // 时间桶起点
	P95Ms  int64     `json:"p95_ms"` // P95 延迟（毫秒）
}

// metricsOverviewBucketAverage 指标概览中的均值时序桶。
type MetricsOverviewBucketAverage struct {
	Bucket  time.Time `json:"bucket"`  // 时间桶起点
	Average float64   `json:"average"` // 均值
	Count   int       `json:"count"`   // 样本数
}

// metricsOverviewErrorType 错误类型分布条目。
type MetricsOverviewErrorType struct {
	ErrorCode string `json:"error_code"` // 错误码
	Count     int    `json:"count"`      // 出现次数
}

// metricsOverviewCostBreakdown 成本概览时序桶，按时间粒度拆分各类成本。
type MetricsOverviewCostBreakdown struct {
	Bucket            time.Time `json:"bucket"`              // 时间桶起点
	TotalCost         float64   `json:"total_cost"`          // 总成本
	CostPer1KQueries  float64   `json:"cost_per_1k_queries"` // 每千次查询成本
	EmbeddingCost     float64   `json:"embedding_cost"`      // 向量化成本
	RetrievalCost     float64   `json:"retrieval_cost"`      // 检索成本
	RerankCost        float64   `json:"rerank_cost"`         // 重排成本
	LLMCost           float64   `json:"llm_cost"`            // LLM 调用成本
	VectorStorageCost float64   `json:"vector_storage_cost"` // 向量存储成本
	AvgContextTokens  float64   `json:"avg_context_tokens"`  // 平均上下文 token 数
}

// metricsOverviewResponse 指标概览响应体，聚合多维时序指标数据。
type MetricsOverviewResponse struct {
	Range                        string                         `json:"range"`                            // 时间范围（1h/24h/7d）
	IngestSuccessRate            []MetricsOverviewBucketRate    `json:"ingest_success_rate"`              // 入库成功率时序
	RetrieveRequestCount         []MetricsOverviewBucketCount   `json:"retrieve_request_count"`           // 检索请求量时序
	RetrieveP95Ms                []MetricsOverviewBucketP95     `json:"retrieve_p95_ms"`                  // 检索 P95 延迟时序
	RetrieveEmptyRate            []MetricsOverviewBucketRate    `json:"retrieve_empty_rate"`              // 检索空结果率时序
	ParentFillAppliedRate        []MetricsOverviewBucketRate    `json:"parent_fill_applied_rate"`         // 父填充应用率时序
	EvidenceRefusalRate          []MetricsOverviewBucketRate    `json:"evidence_refusal_rate"`            // 证据拒绝率时序
	RouteSpecificRewriteGainRate []MetricsOverviewBucketRate    `json:"route_specific_rewrite_gain_rate"` // 路由重写增益率时序
	ModelRewriteErrorRate        []MetricsOverviewBucketRate    `json:"model_rewrite_error_rate"`         // 模型重写错误率时序
	CitationSupportScore         []MetricsOverviewBucketAverage `json:"citation_support_score"`           // 引用支持度时序
	RouteContributionTotal       map[string]int                 `json:"route_contribution_total"`         // 路由贡献度汇总
	RewriteGainBucketCounts      map[string]int                 `json:"rewrite_gain_bucket_counts"`       // 重写增益分布
	ErrorTypeTopN                []MetricsOverviewErrorType     `json:"error_type_topn"`                  // Top N 错误类型
	CostOverview                 []MetricsOverviewCostBreakdown `json:"cost_overview"`                    // 成本概览时序
}

func BuildReleaseSummary(minutes int, since time.Time, logs []*model.KBRetrieveLog) ReleaseSummaryResponse {
	summary := ReleaseSummaryResponse{
		WindowMinutes:      minutes,
		Since:              since,
		StrategyCounts:     map[string]int{},
		ReleaseStageCounts: map[string]int{},
		ResultStatusCounts: map[string]int{},
		EmptyReasonCounts:  map[string]int{},
		RewriteGainBuckets: map[string]int{},
		RouteContribution: map[string]int{
			"dense":  0,
			"sparse": 0,
		},
		AcceptanceTemplate: "backend/docs/kb-l8-phase2-rollout-acceptance-template.md",
	}
	if len(logs) == 0 {
		return summary
	}

	rewriteApplied := 0
	durationValues := make([]int64, 0, len(logs))
	rerankValues := make([]int64, 0, len(logs))
	phase2Requests := 0
	phase2Failures := 0
	phase2EmptyAfterFilter := 0
	parentFillRequests := 0
	evidenceRefusals := 0
	modelRewriteRequests := 0
	modelRewriteErrors := 0
	totalCitationSupport := 0.0

	for _, item := range logs {
		if item == nil {
			continue
		}
		summary.TotalRequests++
		summary.StrategyCounts[FirstNonEmptyString(item.Strategy, "unknown")]++
		summary.ReleaseStageCounts[FirstNonEmptyString(item.ReleaseStage, "unknown")]++
		summary.ResultStatusCounts[string(item.ResultStatus)]++
		summary.EmptyReasonCounts[FirstNonEmptyString(item.EmptyReason, retrievalapp.EmptyReasonNone)]++
		summary.RewriteGainBuckets[FirstNonEmptyString(item.RewriteGainBucket, "unknown")]++
		summary.RouteContribution["dense"] += item.DenseContribution
		summary.RouteContribution["sparse"] += item.SparseContribution
		if item.RewriteApplied {
			rewriteApplied++
		}
		if item.ParentFillCount > 0 {
			parentFillRequests++
		}
		if strings.EqualFold(item.EvidenceGateResult, retrievalapp.EvidenceGateResultRefused) {
			evidenceRefusals++
		}
		if strings.Contains(strings.ToLower(item.RewriteStrategy), retrievalapp.RewriteStrategyModelAssistedShadow) {
			modelRewriteRequests++
			if item.ResultStatus == model.RetrieveResultStatusError ||
				item.ResultStatus == model.RetrieveResultStatusTimeout ||
				strings.HasPrefix(strings.ToLower(item.RewriteGainBucket), "risk_") ||
				strings.EqualFold(item.RewriteGainBucket, "error") {
				modelRewriteErrors++
			}
		}
		totalCitationSupport += item.CitationSupportScore
		if item.DurationMs > 0 {
			durationValues = append(durationValues, item.DurationMs)
		}
		if item.RerankMs > 0 {
			rerankValues = append(rerankValues, item.RerankMs)
		}
		if item.Strategy == govapplication.ReleaseStrategyPhase2 {
			phase2Requests++
			if item.ResultStatus == model.RetrieveResultStatusError || item.ResultStatus == model.RetrieveResultStatusTimeout {
				phase2Failures++
			}
			if item.EmptyReason == retrievalapp.EmptyReasonAfterFilter {
				phase2EmptyAfterFilter++
			}
		}
	}

	summary.RewriteAppliedRate = float64(rewriteApplied) / float64(len(logs))
	summary.ParentFillRate = float64(parentFillRequests) / float64(len(logs))
	summary.EvidenceRefusalRate = float64(evidenceRefusals) / float64(len(logs))
	summary.AvgCitationSupport = totalCitationSupport / float64(len(logs))
	if modelRewriteRequests > 0 {
		summary.ModelRewriteErrorRate = float64(modelRewriteErrors) / float64(modelRewriteRequests)
	}
	summary.P95DurationMs = PercentileInt64(durationValues, 0.95)
	summary.P95RerankMs = PercentileInt64(rerankValues, 0.95)
	if phase2Requests > 0 {
		errorRate := float64(phase2Failures) / float64(phase2Requests)
		emptyAfterFilterRate := float64(phase2EmptyAfterFilter) / float64(phase2Requests)
		if errorRate > 0.03 {
			summary.RollbackRecommended = true
			summary.Risks = append(summary.Risks, fmt.Sprintf("phase2 error rate %.2f%% exceeds 3%%", errorRate*100))
		}
		if emptyAfterFilterRate > 0.15 {
			summary.RollbackRecommended = true
			summary.Risks = append(summary.Risks, fmt.Sprintf("phase2 Empty-After-Filter ratio %.2f%% exceeds 15%%", emptyAfterFilterRate*100))
		}
	}
	if summary.P95DurationMs > 2000 {
		summary.RollbackRecommended = true
		summary.Risks = append(summary.Risks, fmt.Sprintf("retrieve P95 latency %dms exceeds 2000ms", summary.P95DurationMs))
	}
	if summary.P95RerankMs > 800 {
		summary.Risks = append(summary.Risks, fmt.Sprintf("rerank P95 latency %dms exceeds 800ms", summary.P95RerankMs))
	}
	if summary.ModelRewriteErrorRate > 0.2 {
		summary.Risks = append(summary.Risks, fmt.Sprintf("model rewrite error rate %.2f%% exceeds 20%%", summary.ModelRewriteErrorRate*100))
	}

	return summary
}
func FirstNonEmptyString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func Overview(rangeName string, kbID *uint64, window, bucketSize time.Duration, bucketCount int) (MetricsOverviewResponse, error) {
	endExclusive := AlignTimeBucket(time.Now().UTC(), bucketSize).Add(bucketSize)
	startInclusive := endExclusive.Add(-window)
	queryEnd := endExclusive.Add(-time.Nanosecond)

	retrieveLogs, err := queries.RetrieveWindow(startInclusive, queryEnd, kbID)
	if err != nil {
		return MetricsOverviewResponse{}, myerrors.NewDBError("failed to load retrieve logs for metrics overview", err)
	}
	costTraces, err := queries.CostWindow(startInclusive, queryEnd, kbID)
	if err != nil {
		return MetricsOverviewResponse{}, myerrors.NewDBError("failed to load cost traces for metrics overview", err)
	}

	ingestJobs, err := queries.IngestWindow(startInclusive, queryEnd, kbID)
	if err != nil {
		return MetricsOverviewResponse{}, myerrors.NewDBError("failed to load ingest jobs for metrics overview", err)
	}

	return MetricsOverviewResponse{
		Range:                        rangeName,
		IngestSuccessRate:            BuildIngestSuccessRateSeries(ingestJobs, startInclusive, bucketSize, bucketCount),
		RetrieveRequestCount:         BuildRetrieveRequestCountSeries(retrieveLogs, startInclusive, bucketSize, bucketCount),
		RetrieveP95Ms:                BuildRetrieveP95Series(retrieveLogs, startInclusive, bucketSize, bucketCount),
		RetrieveEmptyRate:            BuildRetrieveEmptyRateSeries(retrieveLogs, startInclusive, bucketSize, bucketCount),
		ParentFillAppliedRate:        BuildParentFillAppliedRateSeries(retrieveLogs, startInclusive, bucketSize, bucketCount),
		EvidenceRefusalRate:          BuildEvidenceRefusalRateSeries(retrieveLogs, startInclusive, bucketSize, bucketCount),
		RouteSpecificRewriteGainRate: BuildRouteSpecificRewriteGainRateSeries(retrieveLogs, startInclusive, bucketSize, bucketCount),
		ModelRewriteErrorRate:        BuildModelRewriteErrorRateSeries(retrieveLogs, startInclusive, bucketSize, bucketCount),
		CitationSupportScore:         BuildCitationSupportScoreSeries(retrieveLogs, startInclusive, bucketSize, bucketCount),
		RouteContributionTotal:       BuildRouteContributionTotal(retrieveLogs),
		RewriteGainBucketCounts:      BuildRewriteGainBucketCounts(retrieveLogs),
		ErrorTypeTopN:                BuildRetrieveErrorTopN(retrieveLogs),
		CostOverview:                 BuildCostOverviewSeries(costTraces, startInclusive, bucketSize, bucketCount),
	}, nil
}

func ReleaseSummary(minutes int) (ReleaseSummaryResponse, error) {
	since := time.Now().Add(-time.Duration(minutes) * time.Minute)
	logs, err := queries.ReleaseLogs(since)
	if err != nil {
		return ReleaseSummaryResponse{}, err
	}
	return BuildReleaseSummary(minutes, since, logs), nil
}
