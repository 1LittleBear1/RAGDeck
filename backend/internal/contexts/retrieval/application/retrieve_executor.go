package application

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"interview-agents/internal/config"
	"interview-agents/internal/contexts/retrieval/domain"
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
	AuthorizedKBIDs                   []uint64
	ReleaseVersion                    string
	Debug, ForceRefresh, DisableCache bool
	StepObserver                      func(domain.AgenticStepTrace)
	RetrievalMode                     string
	treeBatch                         func() (domain.TreeNavigateResult, domain.TreeNavMetrics)
	EnableTreeNavigation              *bool
	TenantID                          uint64
	Profile                           domain.StrategyProfileSpec
	MetadataFilter                    domain.CompiledMetadataFilter
	Query                             string
	TopK                              int
	RequestID                         string
	QueryType                         string
	UseHybrid                         bool
	Targets                           []RetrieveTargetSpec
	Collection                        string
	ExperimentDecision                ExperimentDecision
}

// RetrieveExecutor orchestrates the actual retrieval search across KB targets.
//
// 这是第二轮 DDD 重构的 application 层检索入口。handler 通过此执行器发起检索，
// 而不再直接调用 internal/milvus/retrieval 的 HybridRetriever 或 RetrieverService。
// 旧检索实现通过 infrastructure adapter 被间接调用，满足"旧检索实现只通过 adapter 被调用"的约束。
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
	return productionCacheDecorator().Search(ctx, params, e.executeUncached)
}

// executeUncached 执行真实检索轮次，不读写 C0。
func (e *RetrieveExecutor) executeUncached(ctx context.Context, params ExecuteSearchParams) (*SearchResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var engine *retrieval.HybridRetriever
	if params.UseHybrid && e.manager != nil {
		engine = e.manager.GetHybridRetriever()
	}
	return ExecuteSearchRounds(ctx, &config.Global, params, engine, func(ctx context.Context, query string, opts RoundExecOptions) (*SearchResult, error) {
		p := params
		p.Query = query
		if opts.SkipTree {
			off := false
			p.EnableTreeNavigation = &off
		}
		if opts.TopK > 0 {
			p.TopK = min(opts.TopK, domain.ResolveEffectiveTopK(p.Profile, p.TopK))
		}
		return e.executeRound(ctx, p)
	})
}

// ExecuteSearchRounds 让线上和评测共用预算、权限和证据收口，调用方保留单轮引擎配置。
func ExecuteSearchRounds(ctx context.Context, cfg *config.Config, p ExecuteSearchParams, engine *retrieval.HybridRetriever, run func(context.Context, string, RoundExecOptions) (*SearchResult, error)) (*SearchResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c := cfg.RAG.Agentic
	if c == (config.AgenticRetrievalConfig{}) {
		c = config.DefaultAgenticRetrievalConfig()
	}
	mode, _, err := domain.ResolveRetrievalMode(p.Profile, p.RetrievalMode)
	if err != nil {
		return nil, err
	}
	loop := AgenticLoop{Config: c, StepObserver: p.StepObserver}
	tree := cfg.RAG.PageIndex
	scope := domain.TreeNavigateRequest{TenantID: p.TenantID, MetadataFilter: p.MetadataFilter, MaxDocs: tree.MaxCandidateDocs, MaxNodesInPrompt: tree.MaxTreeNodesInPrompt, MaxSelectedNodes: tree.MaxSelectedNodes, MaxChunksPerNode: tree.MaxChunksPerNode, MaxTotalChunks: tree.MaxTreeChunks}
	for _, t := range p.Targets {
		if c.Enabled && mode != domain.RetrievalModeFast && len(t.KBIDs) == 0 {
			return nil, fmt.Errorf("检索目标缺少授权知识库")
		}
		scope.AllowedKBIDs = append(scope.AllowedKBIDs, t.KBIDs...)
	}
	if c.Enabled && mode != domain.RetrievalModeFast {
		ports := infrastructure.NewAgenticPorts(cfg, engine, p.Profile.TreeEnabled(p.EnableTreeNavigation))
		loop.Planner, loop.WindowExpander, loop.TreeNavigator, loop.Reranker = ports.Planner, ports.Window, ports.Tree, ports.Reranker
	}
	var fastResult *SearchResult
	out, err := loop.Run(ctx, p.Query, p.Profile, p.RetrievalMode, scope, func(ctx context.Context, q string, o RoundExecOptions) (RoundExecResult, error) {
		r, err := run(ctx, q, o)
		if err != nil {
			return RoundExecResult{}, err
		}
		if r == nil {
			return RoundExecResult{}, fmt.Errorf("检索返回空响应")
		}
		if o.Mode == domain.RetrievalModeFast {
			fastResult = r
			return RoundExecResult{}, nil
		}
		v := RoundExecResult{Metrics: r.Metrics, Debug: r.Debug}
		v.Candidates = infrastructure.SchemaDocsToCandidates(r.Documents)
		for i, c := range v.Candidates {
			if c.Metadata["chunk_index"] == nil {
				v.Candidates[i].Citation.ChunkIndex = -1
			}
			if _, ok := c.Metadata["rerank_score"]; ok {
				v.Candidates[i].Score = getFloat64Metadata(c.Metadata, "rerank_score")
			}
		}
		return v, nil
	})
	if err != nil {
		return &SearchResult{Metrics: SearchMetrics{AgenticMetrics: out.Metrics, RetrievalMode: out.Metrics.EffectiveMode}, Debug: &DebugTrace{AgenticMetrics: out.Metrics, RetrievalMode: out.Metrics.EffectiveMode}}, err
	}
	result := fastResult
	if result == nil {
		rounds := make([]*SearchResult, 0, len(out.Rounds))
		for _, r := range out.Rounds {
			rounds = append(rounds, &SearchResult{Metrics: r.Metrics, Debug: r.Debug})
		}
		result = MergeSearchResults(rounds, p.Collection, 0, p.UseHybrid)
		if len(rounds) == 1 {
			result = rounds[0]
		}
		result.Metrics.OriginalQuery = p.Query
		docs := out.Candidates
		topK := p.TopK
		if p.Profile.Name != "" {
			topK = domain.ResolveEffectiveTopK(p.Profile, topK)
		}
		if topK > 0 && len(docs) > topK {
			docs = docs[:topK]
		}
		result.Documents = infrastructure.CandidatesToSchemaDocs(docs)
		summary := summarizeMergedKnowledgeBaseRoutes(result.Documents)
		result.Metrics.DenseParticipation = summary.DenseParticipation
		result.Metrics.SparseParticipation = summary.SparseParticipation
		result.Metrics.PrimaryDenseCount = summary.PrimaryDenseCount
		result.Metrics.PrimarySparseCount = summary.PrimarySparseCount
		result.Metrics.DualRouteFinalCount = summary.DualRouteFinalCount
		result.Metrics.FinalTopK = len(docs)
		if engine != nil && p.Profile.Name != "" {
			applyMergedProfile(p, result, engine)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	result.Metrics.AgenticMetrics = out.Metrics
	result.Metrics.RetrievalMode = out.Metrics.EffectiveMode
	if result.Debug == nil {
		result.Debug = &DebugTrace{}
	}
	result.Debug.AgenticMetrics = out.Metrics
	result.Debug.RetrievalMode = out.Metrics.EffectiveMode
	return result, nil
}

func (e *RetrieveExecutor) executeRound(ctx context.Context, params ExecuteSearchParams) (*SearchResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(params.Targets) == 0 {
		return &SearchResult{Documents: []*schema.Document{}}, nil
	}
	if len(params.Targets) == 1 {
		return e.searchTarget(ctx, params, params.Targets[0])
	}

	if params.UseHybrid {
		var ids []uint64
		for _, target := range params.Targets {
			ids = append(ids, target.KBIDs...)
		}
		wait, cancel := e.manager.GetHybridRetriever().StartTreeBatch(ctx, domain.TreeNavigateRequest{TenantID: params.TenantID, AllowedKBIDs: ids, Query: params.Query, MetadataFilter: params.MetadataFilter}, params.Profile.Name, params.EnableTreeNavigation)
		defer cancel()
		params.treeBatch = wait
	}
	results := make([]*SearchResult, 0, len(params.Targets))
	for _, target := range params.Targets {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		result, err := e.searchTarget(ctx, params, target)
		if err != nil {
			return nil, err
		}
		results = append(results, result)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	merged := MergeSearchResults(results, params.Collection, params.TopK, params.UseHybrid)
	if params.UseHybrid && params.Profile.Name != "" {
		applyMergedProfile(params, merged, e.manager.GetHybridRetriever())
	}
	return merged, nil
}

// searchTarget executes a search against a single KB target, using the appropriate
// retriever (hybrid or dense) based on the useHybrid flag.
func (e *RetrieveExecutor) searchTarget(ctx context.Context, params ExecuteSearchParams, target RetrieveTargetSpec) (*SearchResult, error) {
	var baseline DynamicTopKConfig
	if params.UseHybrid && params.Profile.Name != "" {
		baseline = DynamicTopKConfig(e.manager.GetHybridRetriever().DynamicTopKBaseline())
	}
	opts := targetRetrieveOptions(params, target, baseline)
	var result *retrieval.SearchResult
	var err error
	if params.UseHybrid {
		adapter := infrastructure.NewHybridRetrieverAdapter(e.manager.GetHybridRetriever())
		raw := RetrieveOptionsFromApp(opts)
		raw.TreeBatch = params.treeBatch
		result, err = adapter.SearchRaw(ctx, params.Query, raw)
	} else {
		adapter := infrastructure.NewDenseRetrieverAdapter(e.retriever)
		result, err = adapter.SearchRaw(ctx, params.Query, RetrieveOptionsFromApp(opts))
	}
	if err != nil {
		return nil, err
	}
	out := SearchResultToApp(result)
	if !params.UseHybrid && out != nil {
		out.Metrics.StrategyProfile, out.Metrics.StrategyProfileSource = params.Profile.Name, params.Profile.Source
		out.Metrics.MetadataFilterApplied = params.MetadataFilter.Applied
		out.Metrics.MetadataFilterDigest, out.Metrics.MetadataFilterFields = params.MetadataFilter.Digest, params.MetadataFilter.FieldNames
		out.Metrics.EffectiveDenseWeight = 1
		out.Metrics.TreeNavStatus = "skipped_dense_only"
		out.Metrics.TreeNavDegradeReason = "hybrid_disabled"
	}
	return out, nil
}

func ProfileEvidenceGate(p domain.StrategyProfileSpec) EvidenceGateConfig {
	return EvidenceGateConfig{Enabled: p.EvidenceGateEnabled, MinRerankScore: p.EvidenceMinRerankScore, MinEvidenceDensity: p.EvidenceMinDensity, MinCitationCoverage: p.EvidenceMinCitationCoverage}
}

func targetRetrieveOptions(params ExecuteSearchParams, target RetrieveTargetSpec, baseline DynamicTopKConfig) *RetrieveOptions {
	opts := &RetrieveOptions{
		EnableTreeNavigation: params.EnableTreeNavigation, TreeFilter: params.MetadataFilter, TenantID: params.TenantID, AllowedKBIDs: target.KBIDs, Expr: buildKBFilterExpr(target.KBIDs),
		TopK: params.TopK, Collection: target.Collection, KBScope: "global", RequestID: params.RequestID,
		OriginalQuery: params.Query, QueryType: params.QueryType, ExperimentID: params.ExperimentDecision.ExperimentID,
		StrategyVersion: params.ExperimentDecision.CandidateVersion, ReleaseID: params.ExperimentDecision.ExperimentID,
		MetadataFilterExpr: params.MetadataFilter.Expr, MetadataFilterDigest: params.MetadataFilter.Digest, MetadataFilterFields: params.MetadataFilter.FieldNames,
	}
	if len(target.KBIDs) == 1 {
		opts.ActiveGlobalKBID = target.KBIDs[0]
	}
	if p := params.Profile; p.Name != "" {
		opts.StrategyProfile, opts.StrategyProfileSource = p.Name, p.Source
		opts.DenseWeightOverride, opts.SparseWeightOverride = p.DenseWeight, p.SparseWeight
		opts.CandidateTopK = p.CandidateTopK
		opts.TopK = domain.ResolveEffectiveTopK(p, params.TopK)
		baseline.MinTopK, baseline.MaxTopK = p.MinTopK, p.MaxTopK
		baseline.StrategicMinTopK, baseline.StrategicMaxTopK = p.MinTopK, p.MaxTopK
		baseline.TokenBudget = p.TokenBudget
		baseline.MinAnswerChunks = min(baseline.MinAnswerChunks, opts.TopK)
		gate := ProfileEvidenceGate(p)
		opts.DynamicTopKOverride, opts.EvidenceGateOverride = &baseline, &gate
	}
	if exp := params.ExperimentDecision; exp.Matched {
		opts.ForceRewriteOff = exp.Override.ForceRewriteOff
		if exp.Override.CandidateTopK > 0 {
			opts.CandidateTopK = exp.Override.CandidateTopK
		}
	}
	return opts
}

// MergeSearchResults 按最终展示分数排序并截断，同时保留各集合的原始召回统计。
func MergeSearchResults(results []*SearchResult, collectionLabel string, topK int, useHybrid bool) *SearchResult {
	merged := &SearchResult{
		Documents: []*schema.Document{},
	}
	if len(results) == 0 {
		return merged
	}

	merged.Metrics = results[0].Metrics
	merged.Metrics.CollectionVersion = collectionLabel
	merged.Metrics.EmbeddingMs = 0
	merged.Metrics.SparseMs = 0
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
		merged.Metrics.SparseMs += result.Metrics.SparseMs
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
	if merged.Debug != nil {
		merged.Debug.TreeNavMetrics = merged.Metrics.TreeNavMetrics
	}
	finalSummary := summarizeMergedKnowledgeBaseRoutes(docs)
	merged.Metrics.DenseParticipation = finalSummary.DenseParticipation
	merged.Metrics.SparseParticipation = finalSummary.SparseParticipation
	merged.Metrics.PrimaryDenseCount = finalSummary.PrimaryDenseCount
	merged.Metrics.PrimarySparseCount = finalSummary.PrimarySparseCount
	merged.Metrics.DualRouteFinalCount = finalSummary.DualRouteFinalCount
	return merged
}

// applyMergedProfile 对最终保留的证据统一核算预算和门禁，避免首个集合决定整个请求的拒答结果。
func applyMergedProfile(params ExecuteSearchParams, result *SearchResult, engine *retrieval.HybridRetriever) {
	p := params.Profile
	topK := domain.ResolveEffectiveTopK(p, params.TopK)
	decision := retrieval.TopKDecision{FinalTopK: topK, TokenBudget: p.TokenBudget}
	docs, decision := retrieval.ApplyTokenBudgetGuard(result.Documents, decision, retrieval.DynamicTopKConfig{})
	m := &result.Metrics
	m.TruncatedCount += len(result.Documents) - len(docs)
	m.FinalTopK, m.TokenBudget, m.ContextTokens, m.TokenBudgetRemain = len(docs), decision.TokenBudget, decision.EstimatedContextTokens, decision.TokenBudgetRemaining
	result.Documents = docs
	citation := engine.CheckCitations(params.Query, docs)
	m.CitationSupported, m.CitationSupportScore = citation.Supported, citation.SupportScore
	m.CitationCheckVersion, m.CitationCheckError = citation.Version, citation.Error
	m.CitationCheckLatencyMs = citation.Latency.Milliseconds()
	m.UnsupportedClaims, m.UnsupportedClaimCount = citation.UnsupportedClaims, len(citation.UnsupportedClaims)
	m.EvidenceDensity = 0
	outcome := EvaluateEvidenceGate(params.Query, docs, *m, ProfileEvidenceGate(p))
	m.EvidenceGateResult, m.RefusalReason, m.EvidenceGateError = outcome.Result, outcome.RefusalReason, outcome.Error
	m.CitationSupportScore = outcome.CitationSupportScore
	if len(docs) > 0 {
		m.EmptyReason = EmptyReasonNone
	}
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
		case "tree_nav":
			continue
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

func productionCacheDecorator() CacheDecorator {
	cfg := config.Global.RAG
	c := cfg.SemanticCache
	return CacheDecorator{adapter: infrastructure.DefaultExactCache(time.Duration(c.TTLSeconds)*time.Second, c.MaxEntriesPerScope), enabled: cfg.FeatureFlags.EnableSemanticCache, stub: config.Global.Benchmark.StubMode, agentic: cfg.Agentic.Enabled, tree: cfg.PageIndex.Enabled, lookup: 50 * time.Millisecond, backfill: 300 * time.Millisecond}
}
