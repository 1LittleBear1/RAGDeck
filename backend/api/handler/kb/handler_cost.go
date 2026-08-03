// Package kb（成本模块）提供成本追踪的汇总、时序、分组和高成本查询 Handler。
package kb

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"interview-agents/api/response"
	myerrors "interview-agents/internal/errors"
	"interview-agents/internal/model"

	"github.com/cloudwego/hertz/pkg/app"
)

// costSummaryResponse 成本汇总响应体，聚合指定时间窗口内的各项成本指标。
type costSummaryResponse struct {
	Range              string    `json:"range"`                           // 时间范围（1h/24h/7d/30d）
	TotalEstimatedCost *float64  `json:"total_estimated_cost,omitempty"`  // 总预估成本（USD）
	TotalTokens        *int      `json:"total_tokens,omitempty"`          // 总 token 数
	TokensPer1KQueries *float64  `json:"tokens_per_1k_queries,omitempty"` // 每千次查询 token 数
	AvgTokensPerQuery  *float64  `json:"avg_tokens_per_query,omitempty"`  // 平均每次查询 token 数
	Currency           string    `json:"currency,omitempty"`              // 货币单位
	CostPer1KQueries   *float64  `json:"cost_per_1k_queries,omitempty"`   // 每千次查询成本
	EmbeddingCost      *float64  `json:"embedding_cost,omitempty"`        // 向量化成本
	LLMCost            *float64  `json:"llm_cost,omitempty"`              // LLM 调用成本
	RerankCost         *float64  `json:"rerank_cost,omitempty"`           // 重排成本
	VectorStorageCost  *float64  `json:"vector_storage_cost,omitempty"`   // 向量存储成本
	IndexRebuildCost   *float64  `json:"index_rebuild_cost,omitempty"`    // 索引重建成本
	AvgContextTokens   *float64  `json:"avg_context_tokens,omitempty"`    // 平均上下文 token 数
	AvgCandidateCount  *float64  `json:"avg_candidate_count,omitempty"`   // 平均候选数
	HighCostQueryCount *int      `json:"high_cost_query_count,omitempty"` // 高成本查询数（>=0.01 USD）
	ContractGaps       []string  `json:"contract_gaps,omitempty"`         // 契约缺口标记
	GeneratedAt        time.Time `json:"generated_at"`                    // 生成时间
}

// costTimeseriesPointResponse 成本时序单点数据。
type costTimeseriesPointResponse struct {
	Bucket             time.Time `json:"bucket"`               // 时间桶起点
	TotalEstimatedCost float64   `json:"total_estimated_cost"` // 总预估成本
	TotalTokens        int       `json:"total_tokens"`         // 总 token 数
	TokensPer1KQueries float64   `json:"tokens_per_1k_queries"` // 每千次查询 token 数
	AvgTokensPerQuery  float64   `json:"avg_tokens_per_query"`  // 平均每次查询 token 数
	CostPer1KQueries   float64   `json:"cost_per_1k_queries"`   // 每千次查询成本
	EmbeddingCost      float64   `json:"embedding_cost"`        // 向量化成本
	LLMCost            float64   `json:"llm_cost"`              // LLM 调用成本
	RerankCost         float64   `json:"rerank_cost"`           // 重排成本
	VectorStorageCost  float64   `json:"vector_storage_cost"`   // 向量存储成本
	AvgContextTokens   float64   `json:"avg_context_tokens"`    // 平均上下文 token 数
	AvgCandidateCount  float64   `json:"avg_candidate_count"`   // 平均候选数
}

// costTimeseriesResponse 成本时序响应体。
type costTimeseriesResponse struct {
	Range        string                        `json:"range"`                   // 时间范围
	Bucket       string                        `json:"bucket"`                  // 时间桶粒度标签
	Items        []costTimeseriesPointResponse `json:"items"`                   // 时序数据点列表
	ContractGaps []string                      `json:"contract_gaps,omitempty"` // 契约缺口标记
}

// costBreakdownItemResponse 成本分组明细条目。
type costBreakdownItemResponse struct {
	Key                string  `json:"key"`                 // 分组键（KB ID/策略版本/模型名）
	Label              string  `json:"label"`               // 显示标签
	TotalEstimatedCost float64 `json:"total_estimated_cost"` // 总预估成本
	CostPer1KQueries   float64 `json:"cost_per_1k_queries"` // 每千次查询成本
	RequestCount       int     `json:"request_count"`       // 请求数
	Share              float64 `json:"share"`               // 成本占比（0~1）
}

// costBreakdownListResponse 成本分组列表响应体。
type costBreakdownListResponse struct {
	Range        string                      `json:"range"`                   // 时间范围
	Items        []costBreakdownItemResponse `json:"items"`                   // 分组明细列表
	ContractGaps []string                    `json:"contract_gaps,omitempty"` // 契约缺口标记
}

// highCostQueryItemResponse 高成本查询条目。
type highCostQueryItemResponse struct {
	RequestID       string    `json:"request_id"`              // 请求 ID
	KBID            uint64    `json:"kb_id,omitempty"`         // 知识库 ID
	QueryType       string    `json:"query_type,omitempty"`    // 查询类型
	StrategyVersion string    `json:"strategy_version,omitempty"` // 策略版本
	ExperimentID    string    `json:"experiment_id,omitempty"` // 实验 ID
	ModelName       string    `json:"model_name,omitempty"`    // 模型名称
	EstimatedCost   float64   `json:"estimated_cost"`          // 预估成本（USD）
	Currency        string    `json:"currency"`                // 货币单位
	ContextTokens   int       `json:"context_tokens,omitempty"` // 上下文 token 数
	CandidateCount  int       `json:"candidate_count,omitempty"` // 候选数
	FinalCount      int       `json:"final_count,omitempty"`   // 最终结果数
	CreatedAt       time.Time `json:"created_at"`              // 创建时间
}

// highCostQueryListResponse 高成本查询列表响应体。
type highCostQueryListResponse struct {
	Items        []highCostQueryItemResponse `json:"items"`                   // 高成本查询列表
	Total        int                         `json:"total"`                   // 总条数
	Page         int                         `json:"page"`                    // 当前页码
	PageSize     int                         `json:"page_size"`               // 每页条数
	ContractGaps []string                    `json:"contract_gaps,omitempty"` // 契约缺口标记
}

// costQueryFilter 成本查询过滤条件。
type costQueryFilter struct {
	kbID            *uint64 // 知识库 ID 过滤
	strategyVersion string  // 策略版本过滤
	experimentID    string  // 实验 ID 过滤
	modelName       string  // 模型名称过滤
	queryType       string  // 查询类型过滤
}

const defaultCostTimezone = "Asia/Shanghai"

// GetCostSummary 处理获取成本汇总的请求。
// 请求：需管理员权限，查询参数 range（1h/24h/7d/30d）和可选 kb_id/strategy_version 等过滤条件；
// 按时间窗口加载成本追踪记录，聚合各类成本指标，返回 costSummaryResponse。
func GetCostSummary(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	rangeName, startInclusive, queryEnd, _, _, err := resolveCostWindow(c)
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}
	filter, err := parseCostQueryFilter(c)
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}
	traces, err := listCostTracesForFilter(startInclusive, queryEnd, filter)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to load cost summary", err))
		return
	}

	summary := buildCostSummaryResponse(rangeName, traces)
	response.Success(ctx, c, summary)
}

// GetCostTimeseries 处理获取成本时序数据的请求。
// 请求：需管理员权限，查询参数 range/bucket/start_time/end_time 确定时间窗口和桶粒度；
// 按时间桶聚合成本追踪记录，返回 costTimeseriesResponse。
func GetCostTimeseries(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	rangeName, startInclusive, queryEnd, bucketSize, bucketLabel, err := resolveCostWindow(c)
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}
	filter, err := parseCostQueryFilter(c)
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}
	traces, err := listCostTracesForFilter(startInclusive, queryEnd, filter)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to load cost timeseries", err))
		return
	}

	items := buildCostTimeseriesResponse(traces, startInclusive, queryEnd, bucketSize)
	resp := costTimeseriesResponse{
		Range:  rangeName,
		Bucket: bucketLabel,
		Items:  items,
	}
	if len(traces) == 0 {
		resp.ContractGaps = []string{"cost_trace"}
	}
	response.Success(ctx, c, resp)
}

// GetCostByKB 处理按知识库分组获取成本明细的请求。
// 请求：需管理员权限；按 KB ID 分组聚合成本，返回 costBreakdownListResponse。
func GetCostByKB(ctx context.Context, c *app.RequestContext) {
	getCostBreakdown(ctx, c, func(trace *model.KBCostTrace) (string, string) {
		if trace == nil || trace.KBID == 0 {
			return "unknown", "unknown"
		}
		key := uint64ToString(trace.KBID)
		return key, key
	})
}

// GetCostByStrategy 处理按策略版本分组获取成本明细的请求。
// 请求：需管理员权限；按策略版本分组聚合成本，返回 costBreakdownListResponse。
func GetCostByStrategy(ctx context.Context, c *app.RequestContext) {
	getCostBreakdown(ctx, c, func(trace *model.KBCostTrace) (string, string) {
		if trace == nil || strings.TrimSpace(trace.StrategyVersion) == "" {
			return "unknown", "unknown"
		}
		value := strings.TrimSpace(trace.StrategyVersion)
		return value, value
	})
}

// GetCostByModel 处理按模型名称分组获取成本明细的请求。
// 请求：需管理员权限；按 LLM 模型分组聚合成本，返回 costBreakdownListResponse。
func GetCostByModel(ctx context.Context, c *app.RequestContext) {
	getCostBreakdown(ctx, c, func(trace *model.KBCostTrace) (string, string) {
		if trace == nil || strings.TrimSpace(trace.LLMModel) == "" {
			return "unknown", "unknown"
		}
		value := strings.TrimSpace(trace.LLMModel)
		return value, value
	})
}

// ListHighCostQueries 处理分页列出高成本查询记录的请求。
// 请求：需管理员权限，查询参数 range 和分页参数；按成本降序排列，
// 返回 highCostQueryListResponse。
func ListHighCostQueries(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	rangeName, startInclusive, queryEnd, _, _, err := resolveCostWindow(c)
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}
	filter, err := parseCostQueryFilter(c)
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}
	traces, err := listCostTracesForFilter(startInclusive, queryEnd, filter)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to load high cost queries", err))
		return
	}

	sort.SliceStable(traces, func(i, j int) bool {
		if traces[i] == nil {
			return false
		}
		if traces[j] == nil {
			return true
		}
		if traces[i].TotalCost == traces[j].TotalCost {
			return traces[i].CreatedAt.After(traces[j].CreatedAt)
		}
		return traces[i].TotalCost > traces[j].TotalCost
	})

	page, pageSize := getPagination(c)
	total := len(traces)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}

	items := make([]highCostQueryItemResponse, 0, end-start)
	for _, trace := range traces[start:end] {
		if trace == nil {
			continue
		}
		items = append(items, highCostQueryItemResponse{
			RequestID:       trace.RequestID,
			KBID:            trace.KBID,
			QueryType:       trace.QueryType,
			StrategyVersion: trace.StrategyVersion,
			ExperimentID:    trace.ExperimentID,
			ModelName:       trace.LLMModel,
			EstimatedCost:   trace.TotalCost,
			Currency:        "USD",
			ContextTokens:   trace.ContextTokens,
			CandidateCount:  candidateCountForTrace(trace),
			FinalCount:      0,
			CreatedAt:       trace.CreatedAt,
		})
	}

	resp := highCostQueryListResponse{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}
	if total == 0 {
		resp.ContractGaps = []string{"cost_trace"}
	}
	_ = rangeName
	response.Success(ctx, c, resp)
}

func getCostBreakdown(ctx context.Context, c *app.RequestContext, resolveKey func(*model.KBCostTrace) (string, string)) {
	if !requireAdmin(ctx, c) {
		return
	}

	rangeName, startInclusive, queryEnd, _, _, err := resolveCostWindow(c)
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}
	filter, err := parseCostQueryFilter(c)
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}
	traces, err := listCostTracesForFilter(startInclusive, queryEnd, filter)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to load cost breakdown", err))
		return
	}

	resp := costBreakdownListResponse{
		Range: rangeName,
		Items: buildCostBreakdownItems(traces, resolveKey),
	}
	if len(traces) == 0 {
		resp.ContractGaps = []string{"cost_trace"}
	}
	response.Success(ctx, c, resp)
}

func buildCostSummaryResponse(rangeName string, traces []*model.KBCostTrace) costSummaryResponse {
	resp := costSummaryResponse{
		Range:       rangeName,
		Currency:    "USD",
		GeneratedAt: time.Now().UTC(),
	}
	if len(traces) == 0 {
		resp.ContractGaps = []string{"cost_trace", "index_rebuild_cost"}
		return resp
	}

	var totalCost float64
	var totalTokens int
	var embeddingCost float64
	var llmCost float64
	var rerankCost float64
	var vectorStorageCost float64
	var contextTokens int
	var candidateCount int
	var highCostCount int

	for _, trace := range traces {
		if trace == nil {
			continue
		}
		totalCost += trace.TotalCost
		totalTokens += totalTokensForTrace(trace)
		embeddingCost += trace.EmbeddingCost
		llmCost += trace.LLMCost
		rerankCost += trace.RerankCost
		vectorStorageCost += trace.VectorStorageCost
		contextTokens += trace.ContextTokens
		candidateCount += candidateCountForTrace(trace)
		if trace.TotalCost >= 0.01 {
			highCostCount++
		}
	}

	count := len(nonNilCostTraces(traces))
	if count == 0 {
		resp.ContractGaps = []string{"cost_trace", "index_rebuild_cost"}
		return resp
	}

	costPer1K := totalCost / float64(count) * 1000
	tokensPer1K := float64(totalTokens) / float64(count) * 1000
	avgTokensPerQuery := float64(totalTokens) / float64(count)
	avgContextTokens := float64(contextTokens) / float64(count)
	avgCandidateCount := float64(candidateCount) / float64(count)

	resp.TotalEstimatedCost = float64Ptr(totalCost)
	resp.TotalTokens = intPtr(totalTokens)
	resp.TokensPer1KQueries = float64Ptr(tokensPer1K)
	resp.AvgTokensPerQuery = float64Ptr(avgTokensPerQuery)
	resp.CostPer1KQueries = float64Ptr(costPer1K)
	resp.EmbeddingCost = float64Ptr(embeddingCost)
	resp.LLMCost = float64Ptr(llmCost)
	resp.RerankCost = float64Ptr(rerankCost)
	resp.VectorStorageCost = float64Ptr(vectorStorageCost)
	resp.AvgContextTokens = float64Ptr(avgContextTokens)
	resp.AvgCandidateCount = float64Ptr(avgCandidateCount)
	resp.HighCostQueryCount = intPtr(highCostCount)
	resp.ContractGaps = []string{"index_rebuild_cost"}
	return resp
}

func buildCostTimeseriesResponse(
	traces []*model.KBCostTrace,
	startInclusive time.Time,
	queryEnd time.Time,
	bucketSize time.Duration,
) []costTimeseriesPointResponse {
	if len(traces) == 0 {
		return []costTimeseriesPointResponse{}
	}
	bucketCount := int(queryEnd.Add(time.Nanosecond).Sub(startInclusive) / bucketSize)
	if bucketCount <= 0 {
		return []costTimeseriesPointResponse{}
	}

	type aggregate struct {
		totalCost         float64
		totalTokens       int
		embeddingCost     float64
		llmCost           float64
		rerankCost        float64
		vectorStorageCost float64
		contextTokens     int
		candidateCount    int
		queries           int
	}

	aggregates := make([]aggregate, bucketCount)
	for _, trace := range traces {
		if trace == nil {
			continue
		}
		index := bucketIndex(trace.CreatedAt.UTC(), startInclusive, bucketSize, bucketCount)
		if index < 0 {
			continue
		}
		aggregates[index].totalCost += trace.TotalCost
		aggregates[index].totalTokens += totalTokensForTrace(trace)
		aggregates[index].embeddingCost += trace.EmbeddingCost
		aggregates[index].llmCost += trace.LLMCost
		aggregates[index].rerankCost += trace.RerankCost
		aggregates[index].vectorStorageCost += trace.VectorStorageCost
		aggregates[index].contextTokens += trace.ContextTokens
		aggregates[index].candidateCount += candidateCountForTrace(trace)
		aggregates[index].queries++
	}

	items := make([]costTimeseriesPointResponse, 0, bucketCount)
	for i := 0; i < bucketCount; i++ {
		item := costTimeseriesPointResponse{
			Bucket:             startInclusive.Add(time.Duration(i) * bucketSize),
			TotalEstimatedCost: aggregates[i].totalCost,
			TotalTokens:        aggregates[i].totalTokens,
			EmbeddingCost:      aggregates[i].embeddingCost,
			LLMCost:            aggregates[i].llmCost,
			RerankCost:         aggregates[i].rerankCost,
			VectorStorageCost:  aggregates[i].vectorStorageCost,
		}
		if aggregates[i].queries > 0 {
			item.TokensPer1KQueries = float64(aggregates[i].totalTokens) / float64(aggregates[i].queries) * 1000
			item.AvgTokensPerQuery = float64(aggregates[i].totalTokens) / float64(aggregates[i].queries)
			item.CostPer1KQueries = aggregates[i].totalCost / float64(aggregates[i].queries) * 1000
			item.AvgContextTokens = float64(aggregates[i].contextTokens) / float64(aggregates[i].queries)
			item.AvgCandidateCount = float64(aggregates[i].candidateCount) / float64(aggregates[i].queries)
		}
		items = append(items, item)
	}
	return items
}

func buildCostBreakdownItems(
	traces []*model.KBCostTrace,
	resolveKey func(*model.KBCostTrace) (string, string),
) []costBreakdownItemResponse {
	type aggregate struct {
		key       string
		label     string
		totalCost float64
		requests  int
	}

	grouped := make(map[string]*aggregate)
	totalCost := 0.0
	for _, trace := range traces {
		if trace == nil {
			continue
		}
		key, label := resolveKey(trace)
		entry, ok := grouped[key]
		if !ok {
			entry = &aggregate{key: key, label: label}
			grouped[key] = entry
		}
		entry.totalCost += trace.TotalCost
		entry.requests++
		totalCost += trace.TotalCost
	}

	items := make([]costBreakdownItemResponse, 0, len(grouped))
	for _, entry := range grouped {
		item := costBreakdownItemResponse{
			Key:                entry.key,
			Label:              entry.label,
			TotalEstimatedCost: entry.totalCost,
			RequestCount:       entry.requests,
		}
		if entry.requests > 0 {
			item.CostPer1KQueries = entry.totalCost / float64(entry.requests) * 1000
		}
		if totalCost > 0 {
			item.Share = entry.totalCost / totalCost
		}
		items = append(items, item)
	}

	sort.SliceStable(items, func(i, j int) bool {
		if items[i].TotalEstimatedCost == items[j].TotalEstimatedCost {
			return items[i].Key < items[j].Key
		}
		return items[i].TotalEstimatedCost > items[j].TotalEstimatedCost
	})
	return items
}

func resolveCostWindow(c *app.RequestContext) (string, time.Time, time.Time, time.Duration, string, error) {
	if hasExplicitCostWindowParams(c) {
		return resolveExplicitCostWindow(c)
	}

	rangeName := strings.TrimSpace(string(c.Query("range")))
	if rangeName == "" {
		rangeName = "24h"
	}

	window := 24 * time.Hour
	defaultBucket := time.Hour
	switch rangeName {
	case "1h":
		window = time.Hour
		defaultBucket = 5 * time.Minute
	case "24h":
		window = 24 * time.Hour
		defaultBucket = time.Hour
	case "7d":
		window = 7 * 24 * time.Hour
		defaultBucket = 6 * time.Hour
	case "30d":
		window = 30 * 24 * time.Hour
		defaultBucket = 24 * time.Hour
	default:
		return "", time.Time{}, time.Time{}, 0, "", myerrors.NewValidationError("range must be one of 1h, 24h, 7d, 30d")
	}

	bucketLabel := strings.TrimSpace(string(c.Query("bucket")))
	bucketSize := defaultBucket
	if bucketLabel != "" {
		switch bucketLabel {
		case "5m":
			bucketSize = 5 * time.Minute
		case "1h":
			bucketSize = time.Hour
		case "6h":
			bucketSize = 6 * time.Hour
		case "1d":
			bucketSize = 24 * time.Hour
		default:
			return "", time.Time{}, time.Time{}, 0, "", myerrors.NewValidationError("bucket must be one of 5m, 1h, 6h, 1d")
		}
	} else {
		bucketLabel = formatDurationBucket(defaultBucket)
	}

	endExclusive := alignTimeBucket(time.Now().UTC(), bucketSize).Add(bucketSize)
	startInclusive := endExclusive.Add(-window)
	queryEnd := endExclusive.Add(-time.Nanosecond)
	return rangeName, startInclusive, queryEnd, bucketSize, bucketLabel, nil
}

func hasExplicitCostWindowParams(c *app.RequestContext) bool {
	startTimeRaw := strings.TrimSpace(string(c.Query("start_time")))
	endTimeRaw := strings.TrimSpace(string(c.Query("end_time")))
	bucketLabel := strings.TrimSpace(string(c.Query("bucket")))
	return startTimeRaw != "" || endTimeRaw != "" || bucketLabel != ""
}

func resolveExplicitCostWindow(c *app.RequestContext) (string, time.Time, time.Time, time.Duration, string, error) {
	startTimeRaw := strings.TrimSpace(string(c.Query("start_time")))
	endTimeRaw := strings.TrimSpace(string(c.Query("end_time")))
	bucketLabel := strings.TrimSpace(string(c.Query("bucket")))
	timezoneName := strings.TrimSpace(string(c.Query("tz")))

	if startTimeRaw == "" || endTimeRaw == "" || bucketLabel == "" {
		return "", time.Time{}, time.Time{}, 0, "", myerrors.NewValidationError(
			"start_time, end_time and bucket must be provided together",
		)
	}

	location, err := loadCostLocation(timezoneName)
	if err != nil {
		return "", time.Time{}, time.Time{}, 0, "", err
	}

	bucketSize, err := parseCostBucket(bucketLabel)
	if err != nil {
		return "", time.Time{}, time.Time{}, 0, "", err
	}

	startInclusive, err := parseCostWindowTime(startTimeRaw, location)
	if err != nil {
		return "", time.Time{}, time.Time{}, 0, "", myerrors.NewValidationError("start_time must be a valid timestamp")
	}

	queryEnd, err := parseCostWindowTime(endTimeRaw, location)
	if err != nil {
		return "", time.Time{}, time.Time{}, 0, "", myerrors.NewValidationError("end_time must be a valid timestamp")
	}

	if queryEnd.Before(startInclusive) {
		return "", time.Time{}, time.Time{}, 0, "", myerrors.NewValidationError("end_time must be greater than or equal to start_time")
	}

	return "custom", startInclusive, queryEnd, bucketSize, bucketLabel, nil
}

func loadCostLocation(timezoneName string) (*time.Location, error) {
	if timezoneName == "" {
		timezoneName = defaultCostTimezone
	}

	location, err := time.LoadLocation(timezoneName)
	if err != nil {
		return nil, myerrors.NewValidationError("tz must be a valid IANA timezone")
	}
	return location, nil
}

func parseCostBucket(bucketLabel string) (time.Duration, error) {
	switch bucketLabel {
	case "5m":
		return 5 * time.Minute, nil
	case "1h":
		return time.Hour, nil
	case "6h":
		return 6 * time.Hour, nil
	case "1d":
		return 24 * time.Hour, nil
	default:
		return 0, myerrors.NewValidationError("bucket must be one of 5m, 1h, 6h, 1d")
	}
}

func parseCostWindowTime(raw string, location *time.Location) (time.Time, error) {
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04:05",
		"2006-01-02",
	}

	for _, layout := range layouts {
		var (
			parsed time.Time
			err    error
		)
		if layout == time.RFC3339Nano || layout == time.RFC3339 {
			parsed, err = time.Parse(layout, raw)
		} else {
			parsed, err = time.ParseInLocation(layout, raw, location)
		}
		if err == nil {
			return parsed, nil
		}
	}

	return time.Time{}, myerrors.NewValidationError("invalid timestamp")
}

func parseCostQueryFilter(c *app.RequestContext) (costQueryFilter, error) {
	var filter costQueryFilter

	kbIDRaw := strings.TrimSpace(string(c.Query("kb_id")))
	if kbIDRaw != "" {
		parsed, err := parseUint64(kbIDRaw, "kb_id")
		if err != nil {
			return filter, myerrors.NewValidationError(err.Error())
		}
		filter.kbID = &parsed
	}

	filter.strategyVersion = strings.TrimSpace(string(c.Query("strategy_version")))
	filter.experimentID = strings.TrimSpace(string(c.Query("experiment_id")))
	filter.modelName = strings.TrimSpace(string(c.Query("model_name")))
	filter.queryType = strings.TrimSpace(string(c.Query("query_type")))
	return filter, nil
}

func listCostTracesForFilter(startInclusive, queryEnd time.Time, filter costQueryFilter) ([]*model.KBCostTrace, error) {
	items, err := model.KBCostTraceDao.ListByCreatedAt(startInclusive, queryEnd, filter.kbID)
	if err != nil {
		return nil, err
	}
	if filter.strategyVersion == "" && filter.experimentID == "" && filter.modelName == "" && filter.queryType == "" {
		return items, nil
	}

	filtered := make([]*model.KBCostTrace, 0, len(items))
	for _, item := range items {
		if item == nil {
			continue
		}
		if filter.strategyVersion != "" && !strings.EqualFold(strings.TrimSpace(item.StrategyVersion), filter.strategyVersion) {
			continue
		}
		if filter.experimentID != "" && !strings.EqualFold(strings.TrimSpace(item.ExperimentID), filter.experimentID) {
			continue
		}
		if filter.modelName != "" && !strings.EqualFold(strings.TrimSpace(item.LLMModel), filter.modelName) {
			continue
		}
		if filter.queryType != "" && !strings.EqualFold(strings.TrimSpace(item.QueryType), filter.queryType) {
			continue
		}
		filtered = append(filtered, item)
	}
	return filtered, nil
}

func candidateCountForTrace(trace *model.KBCostTrace) int {
	if trace == nil {
		return 0
	}
	if trace.RerankCandidateCount > 0 {
		return trace.RerankCandidateCount
	}
	return trace.RetrievalCandidateCount
}

func totalTokensForTrace(trace *model.KBCostTrace) int {
	if trace == nil {
		return 0
	}
	return trace.EmbeddingTokens + trace.ContextTokens + trace.CompletionTokens
}

func nonNilCostTraces(items []*model.KBCostTrace) []*model.KBCostTrace {
	out := make([]*model.KBCostTrace, 0, len(items))
	for _, item := range items {
		if item != nil {
			out = append(out, item)
		}
	}
	return out
}

func intPtr(value int) *int {
	return &value
}

func uint64ToString(value uint64) string {
	return strconv.FormatUint(value, 10)
}

func formatDurationBucket(value time.Duration) string {
	switch value {
	case 5 * time.Minute:
		return "5m"
	case time.Hour:
		return "1h"
	case 6 * time.Hour:
		return "6h"
	case 24 * time.Hour:
		return "1d"
	default:
		return value.String()
	}
}
