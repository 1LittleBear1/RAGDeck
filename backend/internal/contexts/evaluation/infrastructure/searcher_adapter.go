package infrastructure

import (
	"context"
	"fmt"
	app "interview-agents/internal/contexts/retrieval/application"
	"interview-agents/internal/contexts/retrieval/infrastructure/pageindex"
	"strconv"
	"strings"
	"time"

	"interview-agents/internal/config"
	"interview-agents/internal/contexts/evaluation/domain"
	policy "interview-agents/internal/contexts/retrieval/domain"
	"interview-agents/internal/milvus"
	"interview-agents/internal/milvus/retrieval"
	"interview-agents/internal/repository"

	"github.com/cloudwego/eino/schema"
)

// DefaultEvalRunExecutor 默认评估运行执行器，构建 Runner 并执行评估。
type DefaultEvalRunExecutor struct{}

// NewEvalRunExecutor 创建默认评估运行执行器。
func NewEvalRunExecutor() domain.EvalRunExecutor {
	return &DefaultEvalRunExecutor{}
}

// Execute 执行评估运行，构建 Searcher 工厂并调用 domain.Runner。
func (e *DefaultEvalRunExecutor) Execute(ctx context.Context, spec domain.RunExecutionSpec, dataset []domain.DatasetCase) (*domain.Report, error) {
	manager, err := milvus.GetMilvusManager()
	if err != nil {
		return nil, err
	}

	cfg := &config.Global
	runner := &domain.Runner{
		Factory: func(profile domain.StrategyProfile) (domain.Searcher, error) {
			return newRetrievalSearcher(cfg, manager, profile, cfg.Milvus.CollectionName, spec.RunID, false)
		},
	}
	if NeedsSnapshot(dataset) {
		snapshot, err := LoadActiveSnapshot(ctx, repository.GetDB(), dataset)
		if err != nil {
			return nil, err
		}
		runner.Snapshot = snapshot
	}
	return runner.Run(ctx, dataset, spec.Profiles, spec.GateThresholds, spec.BaselineProfile, spec.CandidateProfile)
}

type retrievalSearcher struct {
	requireNative bool
	cfg           *config.Config
	profile       domain.StrategyProfile
	runID         string
	retriever     *retrieval.RetrieverService
	hybrid        *retrieval.HybridRetriever
	collection    string
	timeout       time.Duration
}

type resolvedProfileConfig struct {
	mode           string
	candidateTopK  int
	hybrid         retrieval.HybridRetrieverConfig
	rewrite        *retrieval.QueryRewriterConfig
	advancedRerank bool
	rerankTimeout  time.Duration
	rerankModel    string
}

// NewRetrievalSearcher 根据评测 Profile 创建统一的检索执行器，供管理台与 CLI 共同使用。
func NewRetrievalSearcher(cfg *config.Config, manager *milvus.MilvusManager, profile domain.StrategyProfile, collection string) (domain.Searcher, error) {
	return newRetrievalSearcher(cfg, manager, profile, collection, "", false)
}

// NewPublicRetrievalSearcher 为公开基准启用原生 BM25，并拒绝将降级结果计为原生实验。
func NewPublicRetrievalSearcher(cfg *config.Config, manager *milvus.MilvusManager, profile domain.StrategyProfile, collection string) (domain.Searcher, error) {
	return newRetrievalSearcher(cfg, manager, profile, collection, "", true)
}

func newRetrievalSearcher(cfg *config.Config, manager *milvus.MilvusManager, profile domain.StrategyProfile, collection string, runID string, public bool) (domain.Searcher, error) {
	if cfg == nil {
		return nil, fmt.Errorf("evaluation config is nil")
	}
	if manager == nil {
		return nil, fmt.Errorf("milvus manager is nil")
	}
	resolved, err := resolveProfileConfig(cfg, profile)
	if err != nil {
		return nil, err
	}

	searcher := &retrievalSearcher{cfg: cfg, requireNative: public && resolved.mode == domain.ProfileModeHybrid,
		profile:    profile,
		runID:      runID,
		retriever:  manager.GetRetrieverService(),
		collection: collection,
		timeout:    time.Duration(cfg.RAG.Thresholds.RetrieveTimeoutMS) * time.Millisecond,
	}
	if searcher.timeout <= 0 {
		searcher.timeout = 3 * time.Second
	}

	if resolved.mode == domain.ProfileModeHybrid {
		hybridConfig := resolved.hybrid
		if public {
			if err := configurePublicSparse(hybridConfig.SparseConfig, manager, cfg.Milvus.BM25); err != nil {
				return nil, err
			}
		}
		fallbackReranker := retrieval.NewJaccardReranker(&retrieval.JaccardRerankerConfig{
			TopK:      resolved.candidateTopK,
			ModelName: retrieval.DefaultRerankModelJaccardV1,
			Version:   retrieval.DefaultRerankVersion,
		})
		if resolved.advancedRerank {
			primary, rerankErr := retrieval.NewOnlineReranker(
				cfg.RAG.Phase2.RerankAPIURL,
				cfg.RAG.Phase2.RerankAPIKey,
				resolved.rerankModel,
				resolved.candidateTopK,
				resolved.rerankTimeout,
			)
			if rerankErr != nil {
				fmt.Printf("Warning: Failed to initialize online reranker: %v, using Jaccard instead\n", rerankErr)
				hybridConfig.RerankerImpl = fallbackReranker
			} else {
				hybridConfig.RerankerImpl = primary
			}
		} else if !profile.SkipRerank {
			hybridConfig.RerankerImpl = fallbackReranker
		}
		if resolved.rewrite != nil {
			hybridConfig.QueryRewriter = retrieval.NewControlledQueryRewriter(resolved.rewrite)
		}
		hybridConfig.PageIndex = cfg.RAG.PageIndex
		hybridConfig.TreeNavigator = pageindex.New(cfg)
		hybridRetriever, err := retrieval.NewHybridRetriever(manager.GetRetrieverService(), &hybridConfig)
		if err != nil {
			return nil, err
		}
		searcher.hybrid = hybridRetriever
	}
	return searcher, nil
}

func configurePublicSparse(sparse *retrieval.SparseRetrieverConfig, manager *milvus.MilvusManager, bm25 config.BM25Config) error {
	if sparse == nil || manager == nil || manager.Native == nil || !bm25.Enabled {
		return fmt.Errorf("公开混合评测需要原生 BM25")
	}
	sparse.Native = manager.Native
	bm25.FallbackToLegacyLike = false
	sparse.BM25 = bm25
	return nil
}

func resolveProfileConfig(cfg *config.Config, profile domain.StrategyProfile) (resolvedProfileConfig, error) {
	var resolved resolvedProfileConfig
	if cfg == nil {
		return resolved, fmt.Errorf("evaluation config is nil")
	}
	if err := domain.ValidateStrategyProfile(profile); err != nil {
		return resolved, err
	}

	if profile.DomainProfile != "" {
		if _, err := policy.ResolveStrategyProfile(profile.DomainProfile); err != nil {
			return resolved, err
		}
	}
	resolved.mode = strings.ToLower(strings.TrimSpace(profile.Mode))
	resolved.candidateTopK = fallbackInt(profile.CandidateTopK, cfg.RAG.Phase2.CandidateTopK)
	if resolved.candidateTopK <= 0 {
		resolved.candidateTopK = cfg.Milvus.TopK * 2
	}
	if resolved.candidateTopK <= 0 {
		resolved.candidateTopK = 10
	}
	if resolved.mode == domain.ProfileModeDense {
		return resolved, nil
	}

	fusionStrategy := strings.ToLower(strings.TrimSpace(profile.FusionStrategy))
	if fusionStrategy == "" {
		fusionStrategy = strings.ToLower(strings.TrimSpace(cfg.RAG.Phase2.FusionStrategy))
	}
	if fusionStrategy == "" {
		fusionStrategy = domain.FusionStrategyMinMaxV1
	}
	if fusionStrategy != domain.FusionStrategyMinMaxV1 && fusionStrategy != domain.FusionStrategyRRFV1 {
		return resolved, fmt.Errorf("profile %q field %q: effective value %q is not supported", profile.Name, "fusion_strategy", fusionStrategy)
	}
	if fusionStrategy != domain.FusionStrategyRRFV1 && (profile.RRFK != 0 || profile.RRFDenseWeight != 0 || profile.RRFSparseWeight != 0) {
		return resolved, fmt.Errorf("profile %q field %q: can only be used with rrf_v1", profile.Name, "rrf_k/rrf_*_weight")
	}

	denseWeight := fallbackFloat(profile.DenseWeight, cfg.RAG.Phase2.HybridDenseWeight)
	sparseWeight := fallbackFloat(profile.SparseWeight, cfg.RAG.Phase2.HybridSparseWeight)
	resolved.hybrid = retrieval.HybridRetrieverConfig{
		SkipRerank:      profile.SkipRerank,
		CandidateTopK:   resolved.candidateTopK,
		FusionStrategy:  fusionStrategy,
		RRFK:            fallbackInt(profile.RRFK, cfg.RAG.Phase2.RRFK),
		RRFDenseWeight:  fallbackFloat(profile.RRFDenseWeight, cfg.RAG.Phase2.RRFDenseWeight),
		RRFSparseWeight: fallbackFloat(profile.RRFSparseWeight, cfg.RAG.Phase2.RRFSparseWeight),
		DenseWeight:     denseWeight,
		SparseWeight:    sparseWeight,
		SparseConfig: &retrieval.SparseRetrieverConfig{
			DefaultTopK: resolved.candidateTopK,
		},
		DynamicTopK: retrieval.DynamicTopKConfig{
			Enabled:              profile.EnableDynamicTopK,
			MinTopK:              fallbackInt(profile.MinTopK, cfg.RAG.Phase2.MinTopK),
			MaxTopK:              fallbackInt(profile.MaxTopK, cfg.RAG.Phase2.MaxTopK),
			TokenBudget:          fallbackInt(profile.TokenBudget, cfg.RAG.Phase2.TokenBudget),
			MinAnswerChunks:      fallbackInt(profile.MinAnswerChunks, cfg.RAG.Phase2.MinAnswerChunks),
			StrategicEnabled:     profile.EnableStrategicTopK,
			StrategicMinTopK:     fallbackInt(profile.StrategicTopKMinK, cfg.RAG.Phase3.StrategicTopKMinK),
			StrategicMaxTopK:     fallbackInt(profile.StrategicTopKMaxK, cfg.RAG.Phase3.StrategicTopKMaxK),
			StrategicBudgetRatio: fallbackFloat(profile.StrategicTopKBudgetRatio, cfg.RAG.Phase3.StrategicTopKBudgetRatio),
		},
		ParentChild: retrieval.ParentChildConfig{
			Enabled:      profile.EnableParentChildRetrieval,
			FillStrategy: firstNonEmpty(profile.ParentChildFillStrategy, cfg.RAG.Phase3.ParentChildFillStrategy),
			WindowSize:   fallbackInt(profile.ParentChildWindowSize, cfg.RAG.Phase3.ParentChildWindowSize),
			MaxTokens:    fallbackInt(profile.ParentChildMaxTokens, cfg.RAG.Phase3.ParentChildMaxTokens),
		},
		EvidenceGate: retrieval.EvidenceGateConfig{
			Enabled:             profile.EnableEvidenceRefusal,
			MinRerankScore:      fallbackFloat(profile.EvidenceMinRerankScore, cfg.RAG.Phase3.EvidenceMinRerankScore),
			MinEvidenceDensity:  fallbackFloat(profile.EvidenceMinDensity, cfg.RAG.Phase3.EvidenceMinDensity),
			MinCitationCoverage: fallbackFloat(profile.EvidenceMinCitationCoverage, cfg.RAG.Phase3.EvidenceMinCitationCoverage),
		},
		CitationCheck: retrieval.CitationConsistencyConfig{
			Enabled:   profile.EnableCitationConsistency,
			Threshold: fallbackFloat(profile.CitationCheckThreshold, cfg.RAG.Phase3.CitationCheckThreshold),
			Version:   firstNonEmpty(profile.CitationCheckVersion, cfg.RAG.Phase3.CitationCheckVersion),
		},
	}

	resolved.advancedRerank = profile.EnableAdvancedRerank
	resolved.rerankTimeout = time.Duration(fallbackInt(profile.RerankTimeoutMS, cfg.RAG.Phase2.RerankTimeoutMS)) * time.Millisecond
	resolved.rerankModel = firstNonEmpty(profile.RerankModel, cfg.RAG.Phase2.RerankModel)
	if profile.EnableQueryRewrite {
		resolved.rewrite = &retrieval.QueryRewriterConfig{
			MaxExpansions:              fallbackInt(profile.RewriteMaxExpansions, cfg.RAG.Phase2.RewriteMaxExpansions),
			EnableDomainTerms:          profile.EnableDomainTerms,
			EnableRouteSpecificRewrite: profile.EnableRouteSpecificRewrite,
			EnableModelAssistedRewrite: profile.EnableModelAssistedRewrite,
			DomainTermTimeout:          time.Duration(fallbackInt(profile.DomainTermTimeoutMS, cfg.RAG.Phase3.DomainTermTimeoutMS)) * time.Millisecond,
			ModelRewriteTimeout:        time.Duration(fallbackInt(profile.ModelRewriteTimeoutMS, cfg.RAG.Phase3.ModelRewriteTimeoutMS)) * time.Millisecond,
			ModelRewriteShadowRatio:    fallbackFloat(profile.ModelRewriteShadowRatio, cfg.RAG.Phase3.ModelRewriteShadowRatio),
		}
	}
	return resolved, nil
}

func (s *retrievalSearcher) Search(ctx context.Context, item domain.DatasetCase) (domain.SearchOutcome, error) {
	if err := ctx.Err(); err != nil {
		return domain.SearchOutcome{}, err
	}

	topK := item.TopK
	if topK <= 0 {
		topK = 5
	}
	collection := s.collection
	if strings.TrimSpace(item.Collection) != "" {
		collection = strings.TrimSpace(item.Collection)
	}
	opts := &retrieval.RetrieveOptions{
		TopK:             topK,
		CandidateTopK:    max(topK, s.profile.CandidateTopK),
		Collection:       collection,
		KBScope:          "global",
		ActiveGlobalKBID: firstKBID(item.KBIDs),
		OriginalQuery:    item.Query,
		Expr:             buildKBFilterExpr(item.KBIDs),
		RequestID:        domain.BuildEvalRequestID(s.runID, s.profile.Name, item.ID),
	}

	opts.EnableTreeNavigation = s.profile.EnableTreeNavigation
	if item.EnableTreeNavigation != nil {
		opts.EnableTreeNavigation = item.EnableTreeNavigation
	}
	filter, err := policy.CompileMetadataFilter(item.MetadataFilter)
	if err != nil {
		return domain.SearchOutcome{}, err
	}
	opts.TreeFilter = filter
	opts.MetadataFilterExpr, opts.MetadataFilterDigest, opts.MetadataFilterFields = filter.Expr, filter.Digest, filter.FieldNames
	if item.TenantID > 0 {
		if len(item.KBIDs) == 0 {
			return domain.SearchOutcome{}, fmt.Errorf("租户题目缺少 kb_ids")
		}
		opts.KBScope = ""
		opts.ActiveGlobalKBID = 0
		opts.Expr = ""
		opts.TenantID = item.TenantID
		opts.AllowedKBIDs = item.KBIDs
	}
	spec, err := policy.ResolveStrategyProfile(s.profile.DomainProfile)
	if err != nil {
		return domain.SearchOutcome{}, err
	}
	if s.profile.DomainProfile != "" {
		opts.StrategyProfile = spec.Name
		opts.StrategyProfileSource = "request"
		opts.TopK = policy.ResolveEffectiveTopK(spec, topK)
		opts.CandidateTopK = spec.CandidateTopK
		opts.DenseWeightOverride = spec.DenseWeight
		opts.SparseWeightOverride = spec.SparseWeight
		opts.EvidenceGateOverride = &retrieval.EvidenceGateConfig{Enabled: spec.EvidenceGateEnabled, MinRerankScore: spec.EvidenceMinRerankScore, MinEvidenceDensity: spec.EvidenceMinDensity, MinCitationCoverage: spec.EvidenceMinCitationCoverage}
		opts.DynamicTopKOverride = &retrieval.DynamicTopKConfig{Enabled: true, MinTopK: spec.MinTopK, MaxTopK: spec.MaxTopK, TokenBudget: spec.TokenBudget}
	}
	requested := firstNonEmpty(item.RetrievalMode, s.profile.RetrievalMode)
	mode, _, err := policy.ResolveRetrievalMode(spec, requested)
	if err != nil {
		return domain.SearchOutcome{}, err
	}
	queryCtx := ctx
	if !s.cfg.RAG.Agentic.Enabled || mode == policy.RetrievalModeFast {
		var cancel context.CancelFunc
		queryCtx, cancel = context.WithTimeout(ctx, s.timeout)
		defer cancel()
	}
	p := app.ExecuteSearchParams{Query: item.Query, RetrievalMode: requested, Profile: spec, MetadataFilter: filter, TenantID: item.TenantID, Targets: []app.RetrieveTargetSpec{{Collection: collection, KBIDs: item.KBIDs}}, TopK: opts.TopK, UseHybrid: s.hybrid != nil, Collection: collection, EnableTreeNavigation: opts.EnableTreeNavigation}
	var docs []*schema.Document
	result, err := app.ExecuteSearchRounds(queryCtx, s.cfg, p, s.hybrid, func(ctx context.Context, q string, o app.RoundExecOptions) (*app.SearchResult, error) {
		local := *opts
		local.OriginalQuery = q
		if o.SkipTree {
			off := false
			local.EnableTreeNavigation = &off
		}
		if o.TopK > 0 {
			local.TopK = min(local.TopK, o.TopK)
		}
		var raw *retrieval.SearchResult
		var err error
		if s.hybrid != nil {
			raw, err = s.hybrid.SearchWithMetrics(ctx, q, &local)
		} else {
			raw, err = s.retriever.RetrieveWithOptionsAndMetrics(ctx, q, &local)
		}
		if err != nil {
			return nil, err
		}
		if s.requireNative && (raw == nil || !raw.Metrics.SparseNativeBM25Used) {
			return nil, fmt.Errorf("用例 %s 未取得原生 BM25 执行回执；请检查集合 Schema、超时和服务健康", item.ID)
		}
		return app.SearchResultToApp(raw), nil
	})
	if err != nil {
		return domain.SearchOutcome{}, err
	}
	if result != nil {
		docs = result.Documents
	}

	results := make([]domain.RetrievedItem, 0, len(docs))
	for _, doc := range docs {
		if doc == nil {
			continue
		}
		metadata := doc.MetaData
		route := readString(metadata, "route")
		rawFields := cloneMap(metadata)
		if rawFields == nil {
			rawFields = map[string]any{}
		}
		rawFields["content"] = doc.Content
		results = append(results, domain.RetrievedItem{
			ResultID: normalizeResultID(doc),
			Score:    readFloat(metadata, "score"),
			Route:    route,
			Citation: domain.CitationTarget{
				DocumentID: readUint64(metadata, "document_id"),
				ChunkID:    firstNonEmpty(doc.ID, readString(metadata, "chunk_id")),
				FileName:   readString(metadata, "file_name"),
			},
			Source:    readSource(metadata),
			RawFields: rawFields,
		})
	}
	outcome := domain.SearchOutcome{Items: results}
	if result != nil {
		outcome.Refused = strings.EqualFold(result.Metrics.EvidenceGateResult, retrieval.EvidenceGateResultRefused)
		outcome.RefusalReason = result.Metrics.RefusalReason
		outcome.CitationSupportScore = result.Metrics.CitationSupportScore
		outcome.ParentFillCount = result.Metrics.ParentFillCount
		outcome.RewriteApplied = result.Metrics.RewriteApplied
		outcome.ModelRewriteApplied = result.Metrics.ModelRewriteApplied
		outcome.AgenticMetrics = result.Metrics.AgenticMetrics
		outcome.TreeNavMetrics = result.Metrics.TreeNavMetrics
		outcome.DenseHits = result.Metrics.DenseHits
		outcome.SparseHits = result.Metrics.SparseHits
		outcome.DenseParticipation = result.Metrics.DenseParticipation
		outcome.SparseParticipation = result.Metrics.SparseParticipation
		outcome.PrimaryDenseCount = result.Metrics.PrimaryDenseCount
		outcome.PrimarySparseCount = result.Metrics.PrimarySparseCount
		outcome.DualRouteFinalCount = result.Metrics.DualRouteFinalCount
		outcome.EmptyReason = result.Metrics.EmptyReason
		outcome.DenseContribution = result.Metrics.DenseContribution
		outcome.SparseContribution = result.Metrics.SparseContribution
		outcome.SparseCandidateBefore = result.Metrics.SparseCandidateBefore
		outcome.SparseCandidateAfter = result.Metrics.SparseCandidateAfter
	}
	return outcome, nil
}

func normalizeResultID(doc *schema.Document) string {
	if doc == nil {
		return ""
	}
	if strings.TrimSpace(doc.ID) != "" {
		return strings.TrimSpace(doc.ID)
	}
	if chunkID := readString(doc.MetaData, "chunk_id"); chunkID != "" {
		return chunkID
	}
	if documentID := readUint64(doc.MetaData, "document_id"); documentID > 0 {
		return strconv.FormatUint(documentID, 10)
	}
	return ""
}

func buildKBFilterExpr(kbIDs []uint64) string {
	if len(kbIDs) == 0 {
		return ""
	}
	conditions := make([]string, 0, len(kbIDs))
	for _, id := range kbIDs {
		if id > 0 {
			conditions = append(conditions, fmt.Sprintf("metadata['kb_id'] == %d", id))
		}
	}
	if len(conditions) == 0 {
		return ""
	}
	if len(conditions) == 1 {
		return conditions[0]
	}
	return "(" + strings.Join(conditions, " || ") + ")"
}

func firstKBID(ids []uint64) uint64 {
	for _, id := range ids {
		if id > 0 {
			return id
		}
	}
	return 0
}

func fallbackInt(primary, fallback int) int {
	if primary > 0 {
		return primary
	}
	return fallback
}

func fallbackFloat(primary, fallback float64) float64 {
	if primary > 0 {
		return primary
	}
	return fallback
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func readFloat(metadata map[string]interface{}, key string) float64 {
	if metadata == nil {
		return 0
	}
	switch value := metadata[key].(type) {
	case float64:
		return value
	case float32:
		return float64(value)
	case int:
		return float64(value)
	case int64:
		return float64(value)
	}
	return 0
}

func readString(metadata map[string]interface{}, key string) string {
	if metadata == nil {
		return ""
	}
	if value, ok := metadata[key]; ok && value != nil {
		return strings.TrimSpace(fmt.Sprint(value))
	}
	return ""
}

func readUint64(metadata map[string]interface{}, key string) uint64 {
	if metadata == nil {
		return 0
	}
	switch value := metadata[key].(type) {
	case uint64:
		return value
	case uint32:
		return uint64(value)
	case int:
		if value >= 0 {
			return uint64(value)
		}
	case int64:
		if value >= 0 {
			return uint64(value)
		}
	case float64:
		if value >= 0 {
			return uint64(value)
		}
	}
	return 0
}

func readSource(metadata map[string]interface{}) map[string]interface{} {
	if metadata == nil {
		return nil
	}
	source, ok := metadata["source"].(map[string]interface{})
	if !ok || source == nil {
		return nil
	}
	return cloneMap(source)
}

func cloneMap(source map[string]interface{}) map[string]interface{} {
	if source == nil {
		return nil
	}
	cloned := make(map[string]interface{}, len(source))
	for key, value := range source {
		cloned[key] = value
	}
	return cloned
}
