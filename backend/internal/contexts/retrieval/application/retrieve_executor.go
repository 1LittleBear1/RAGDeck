package application

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"interview-agents/internal/contexts/retrieval/infrastructure"
	"interview-agents/internal/milvus"
	"interview-agents/internal/milvus/retrieval"

	"github.com/cloudwego/eino/schema"
)

// RetrieveTargetSpec specifies a single knowledge base target for retrieval.
// It groups KB IDs by their Milvus collection, as one collection may serve multiple KBs.
type RetrieveTargetSpec struct {
	Collection string
	KBIDs      []uint64
}

// ExecuteSearchParams holds all parameters needed to execute a multi-target retrieval search.
type ExecuteSearchParams struct {
	Query              string
	TopK               int
	RequestID          string
	QueryType          string
	UseHybrid          bool
	Targets            []RetrieveTargetSpec
	Collection         string
	ExperimentDecision ExperimentDecision
}

// RetrieveExecutor orchestrates the actual retrieval search across KB targets.
//
// 这是第二轮 DDD 重构的 application 层检索入口。handler 通过此执行器发起检索，
// 而不再直接调用 internal/milvus/retrieval 的 HybridRetriever 或 RetrieverService。
// 旧检索实现通过 infrastructure adapter 被间接调用，满足"旧检索实现只通过 adapter 被调用"的约束。
//
// 旧路径 searchKnowledgeBaseTarget / mergeKnowledgeBaseSearchResults 保留在 handler 包中，
// 作为回滚路径。当新路径稳定后可在后续波次中删除。
//
// 第三轮 Wave 6：返回类型从 retrieval.SearchResult 切换为 application.SearchResult，
// handler 不再需要直接引用 internal/milvus/retrieval 的数据类型。
type RetrieveExecutor struct {
	manager   *milvus.MilvusManager
	retriever *retrieval.RetrieverService
}

// NewRetrieveExecutor creates a RetrieveExecutor with the given milvus dependencies.
// manager 和 retriever 由 handler 在每次请求时从 milvus.GetMilvusManager() 获取后传入。
func NewRetrieveExecutor(manager *milvus.MilvusManager, retriever *retrieval.RetrieverService) *RetrieveExecutor {
	return &RetrieveExecutor{manager: manager, retriever: retriever}
}

// ExecuteSearch performs retrieval across one or more KB targets.
// For a single target, it searches directly. For multiple targets, it searches
// each target sequentially and merges the results by display score.
func (e *RetrieveExecutor) ExecuteSearch(ctx context.Context, params ExecuteSearchParams) (*SearchResult, error) {
	if len(params.Targets) == 0 {
		return &SearchResult{Documents: []*schema.Document{}}, nil
	}
	if len(params.Targets) == 1 {
		return e.searchTarget(ctx, params, params.Targets[0])
	}

	results := make([]*SearchResult, 0, len(params.Targets))
	for _, target := range params.Targets {
		result, err := e.searchTarget(ctx, params, target)
		if err != nil {
			return nil, err
		}
		results = append(results, result)
	}
	return e.mergeResults(results, params.Collection, params.TopK, params.UseHybrid), nil
}

// searchTarget executes a search against a single KB target, using the appropriate
// retriever (hybrid or dense) based on the useHybrid flag.
func (e *RetrieveExecutor) searchTarget(ctx context.Context, params ExecuteSearchParams, target RetrieveTargetSpec) (*SearchResult, error) {
	expr := buildKBFilterExpr(target.KBIDs)
	activeKBID := uint64(0)
	if len(target.KBIDs) == 1 {
		activeKBID = target.KBIDs[0]
	}

	if params.UseHybrid {
		searchOpts := &RetrieveOptions{
			TopK:             params.TopK,
			Collection:       target.Collection,
			Expr:             expr,
			KBScope:          "global",
			ActiveGlobalKBID: activeKBID,
			RequestID:        params.RequestID,
			OriginalQuery:    params.Query,
			QueryType:        params.QueryType,
			ExperimentID:     params.ExperimentDecision.ExperimentID,
			StrategyVersion:  params.ExperimentDecision.CandidateVersion,
			ReleaseID:        params.ExperimentDecision.ExperimentID,
		}
		if params.ExperimentDecision.Matched {
			searchOpts.ForceRewriteOff = params.ExperimentDecision.Override.ForceRewriteOff
			if params.ExperimentDecision.Override.CandidateTopK > 0 {
				searchOpts.CandidateTopK = params.ExperimentDecision.Override.CandidateTopK
			}
		}
		adapter := infrastructure.NewHybridRetrieverAdapter(e.manager.GetHybridRetriever())
		result, err := adapter.SearchRaw(ctx, params.Query, RetrieveOptionsFromApp(searchOpts))
		if err != nil {
			return nil, err
		}
		return SearchResultToApp(result), nil
	}

	searchOpts := &RetrieveOptions{
		TopK:             params.TopK,
		Collection:       target.Collection,
		Expr:             expr,
		KBScope:          "global",
		ActiveGlobalKBID: activeKBID,
	}
	adapter := infrastructure.NewDenseRetrieverAdapter(e.retriever)
	result, err := adapter.SearchRaw(ctx, params.Query, RetrieveOptionsFromApp(searchOpts))
	if err != nil {
		return nil, err
	}
	return SearchResultToApp(result), nil
}

// mergeResults merges multiple SearchResult from different KB targets into one,
// sorting by display score and truncating to topK.
func (e *RetrieveExecutor) mergeResults(results []*SearchResult, collectionLabel string, topK int, useHybrid bool) *SearchResult {
	merged := &SearchResult{
		Documents: []*schema.Document{},
	}
	if len(results) == 0 {
		return merged
	}

	merged.Metrics = results[0].Metrics
	merged.Metrics.CollectionVersion = collectionLabel
	merged.Metrics.EmbeddingMs = 0
	merged.Metrics.SearchMs = 0
	merged.Metrics.PostprocessMs = 0
	merged.Metrics.RerankMs = 0
	merged.Metrics.HitCount = 0
	merged.Metrics.TruncatedCount = 0
	merged.Metrics.DenseHits = 0
	merged.Metrics.SparseHits = 0
	merged.Metrics.DenseParticipation = 0
	merged.Metrics.SparseParticipation = 0
	merged.Metrics.PrimaryDenseCount = 0
	merged.Metrics.PrimarySparseCount = 0
	merged.Metrics.DualRouteFinalCount = 0
	merged.Metrics.DenseContribution = 0
	merged.Metrics.SparseContribution = 0
	merged.Metrics.SparseCandidateBefore = 0
	merged.Metrics.SparseCandidateAfter = 0

	candidateTopK := 0
	docs := make([]*schema.Document, 0)
	for _, result := range results {
		if result == nil {
			continue
		}
		docs = append(docs, result.Documents...)
		merged.Metrics.EmbeddingMs += result.Metrics.EmbeddingMs
		merged.Metrics.SearchMs += result.Metrics.SearchMs
		merged.Metrics.PostprocessMs += result.Metrics.PostprocessMs
		merged.Metrics.RerankMs += result.Metrics.RerankMs
		merged.Metrics.HitCount += result.Metrics.HitCount
		merged.Metrics.TruncatedCount += result.Metrics.TruncatedCount
		merged.Metrics.DenseHits += result.Metrics.DenseHits
		merged.Metrics.SparseHits += result.Metrics.SparseHits
		merged.Metrics.DenseParticipation += result.Metrics.DenseParticipation
		merged.Metrics.SparseParticipation += result.Metrics.SparseParticipation
		merged.Metrics.PrimaryDenseCount += result.Metrics.PrimaryDenseCount
		merged.Metrics.PrimarySparseCount += result.Metrics.PrimarySparseCount
		merged.Metrics.DualRouteFinalCount += result.Metrics.DualRouteFinalCount
		merged.Metrics.DenseContribution += result.Metrics.DenseContribution
		merged.Metrics.SparseContribution += result.Metrics.SparseContribution
		merged.Metrics.SparseCandidateBefore += result.Metrics.SparseCandidateBefore
		merged.Metrics.SparseCandidateAfter += result.Metrics.SparseCandidateAfter
		if result.Metrics.CandidateTopK > candidateTopK {
			candidateTopK = result.Metrics.CandidateTopK
		}
	}

	sortRetrieveDocsByDisplayScore(docs)
	if topK > 0 && len(docs) > topK {
		docs = docs[:topK]
	}

	merged.Documents = docs
	merged.Metrics.CandidateTopK = candidateTopK
	merged.Metrics.FinalTopK = len(docs)
	merged.Debug = mergeDebugTraces(results)
	finalSummary := summarizeMergedKnowledgeBaseRoutes(docs)
	merged.Metrics.DenseParticipation = finalSummary.DenseParticipation
	merged.Metrics.SparseParticipation = finalSummary.SparseParticipation
	merged.Metrics.PrimaryDenseCount = finalSummary.PrimaryDenseCount
	merged.Metrics.PrimarySparseCount = finalSummary.PrimarySparseCount
	merged.Metrics.DualRouteFinalCount = finalSummary.DualRouteFinalCount
	return merged
}

// mergeDebugTraces 合并多个知识库目标的调试链路，避免多 KB 检索直接丢失 Trace。
// 只合并可以跨目标相加的事实：路由命中、去重与过滤数量、真实降级信息。
// 跨目标合并后重新排序会让单目标的 Rerank 前后排名失去意义，因此 Rerank 前后数组一律留空，
// 由诊断规则按"排名事实缺失"处理，不做跨目标猜测。
func mergeDebugTraces(results []*SearchResult) *DebugTrace {
	merged := &DebugTrace{StageDurations: map[string]int64{}}
	found := false
	for _, result := range results {
		if result == nil || result.Debug == nil {
			continue
		}
		found = true
		merged.RouteHits = append(merged.RouteHits, result.Debug.RouteHits...)
		merged.Dedupe.BeforeCount += result.Debug.Dedupe.BeforeCount
		merged.Dedupe.AfterCount += result.Debug.Dedupe.AfterCount
		merged.Filter.BeforeCount += result.Debug.Filter.BeforeCount
		merged.Filter.AfterCount += result.Debug.Filter.AfterCount
		if merged.Filter.TruncateReason == "" {
			merged.Filter.TruncateReason = result.Debug.Filter.TruncateReason
		}
		merged.Fusion.After = append(merged.Fusion.After, result.Debug.Fusion.After...)
		merged.Rerank.Fallback = merged.Rerank.Fallback || result.Debug.Rerank.Fallback
		if merged.Rerank.Reason == "" {
			merged.Rerank.Reason = result.Debug.Rerank.Reason
		}
		if result.Debug.Degradation.Enabled {
			merged.Degradation = result.Debug.Degradation
		}
		for key, value := range result.Debug.StageDurations {
			merged.StageDurations[key] += value
		}
	}
	if !found {
		return nil
	}
	return merged
}

// ---- helper functions (moved from handler package) ----

// buildKBFilterExpr builds a Milvus filter expression for the given KB IDs.
func buildKBFilterExpr(kbIDs []uint64) string {
	if len(kbIDs) == 0 {
		return ""
	}
	if len(kbIDs) == 1 {
		return fmt.Sprintf("metadata['kb_id'] == %d", kbIDs[0])
	}

	conditions := make([]string, 0, len(kbIDs))
	for _, id := range kbIDs {
		conditions = append(conditions, fmt.Sprintf("metadata['kb_id'] == %d", id))
	}
	return strings.Join(conditions, " || ")
}

type mergedRouteSummary struct {
	DenseParticipation  int
	SparseParticipation int
	PrimaryDenseCount   int
	PrimarySparseCount  int
	DualRouteFinalCount int
}

func summarizeMergedKnowledgeBaseRoutes(docs []*schema.Document) mergedRouteSummary {
	summary := mergedRouteSummary{}
	for _, doc := range docs {
		if doc == nil || doc.MetaData == nil {
			continue
		}
		routeContrib, _ := doc.MetaData["route_contrib"].(map[string]interface{})
		if _, ok := routeContrib["dense"]; ok {
			summary.DenseParticipation++
		}
		if _, ok := routeContrib["sparse"]; ok {
			summary.SparseParticipation++
		}
		if _, ok := routeContrib["dense"]; ok {
			if _, dual := routeContrib["sparse"]; dual {
				summary.DualRouteFinalCount++
			}
		}
		switch strings.ToLower(strings.TrimSpace(getStringMetadata(doc.MetaData, "route"))) {
		case "sparse":
			summary.PrimarySparseCount++
		default:
			summary.PrimaryDenseCount++
		}
	}
	return summary
}

func readRetrieveDocScore(doc *schema.Document) float64 {
	if doc == nil {
		return 0
	}
	if score := getFloat64Metadata(doc.MetaData, "rerank_score"); score > 0 {
		return score
	}
	return getFloat64Metadata(doc.MetaData, "score")
}

func sortRetrieveDocsByDisplayScore(docs []*schema.Document) {
	sort.SliceStable(docs, func(i, j int) bool {
		return readRetrieveDocScore(docs[i]) > readRetrieveDocScore(docs[j])
	})
}

func getStringMetadata(metadata map[string]interface{}, key string) string {
	if metadata == nil {
		return ""
	}
	v, ok := metadata[key]
	if !ok || v == nil {
		return ""
	}
	switch val := v.(type) {
	case string:
		return val
	case fmt.Stringer:
		return val.String()
	default:
		return fmt.Sprintf("%v", v)
	}
}

func getFloat64Metadata(metadata map[string]interface{}, key string) float64 {
	if metadata == nil {
		return 0
	}
	v, ok := metadata[key]
	if !ok || v == nil {
		return 0
	}
	switch val := v.(type) {
	case float64:
		return val
	case float32:
		return float64(val)
	case int:
		return float64(val)
	case int64:
		return float64(val)
	default:
		return 0
	}
}
