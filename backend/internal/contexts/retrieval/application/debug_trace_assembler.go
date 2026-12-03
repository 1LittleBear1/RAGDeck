package application

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"interview-agents/internal/contexts/retrieval/domain"
)

// standardRefusalTemplateVersion 标准拒答模板版本。
const standardRefusalTemplateVersion = "phase3-standard-refusal-v1"

// DebugTraceLogInput 从 KBRetrieveLog 提取的调试追踪输入数据。
// 避免 application 层直接依赖 model.KBRetrieveLog（GORM 模型）。
type DebugTraceLogInput struct {
	RequestID               string
	FusionStrategy          string
	RRFK                    int
	KBIDs                   string
	Query                   string
	Rewrite                 string
	FinalQuery              string
	RewriteStrategy         string
	RewriteGainBucket       string
	TopKDecisionReason      string
	RefusalReason           string
	SemanticCacheSimilarity float64
	SemanticCacheLookupMs   int64
	SemanticCacheReason     string
	SemanticCacheEntryID    string
	SemanticCacheHit        bool
	SemanticCacheEnabled    bool
	EmbeddingCacheEnabled   bool
	EmbeddingCacheHit       bool
	EmbeddingCacheLookupMs  int64
	EmbeddingCacheReason    string
	ParentFillStrategy      string
	ParentFillCount         int
	ParentFillFallback      int
	ParentFillTokens        int
	CreatedAt               time.Time
	EvidenceGateResult      string
	EvidenceGateError       string
	CitationCheckVersion    string
	CitationCheckLatencyMs  int64
	CitationCheckError      string
	UnsupportedClaimCount   int
}

// DebugTraceThresholds 调试追踪中展示的阈值配置。
type DebugTraceThresholds struct {
	MinRerankScore                   float64
	MinDensity                       float64
	MinCitationCoverage              float64
	SemanticCacheSimilarityThreshold float64
}

// --- 调试追踪响应类型（从 handler 层 retrieval_debug_trace_v2.go 迁入） ---
// JSON tag 与原 handler 层类型保持一致，不改 response shape。

// DebugTraceResponse 完整调试追踪响应。
type DebugTraceResponse struct {
	domain.AgenticMetrics
	RetrievalMode string `json:"retrieval_mode,omitempty"`
	domain.TreeNavMetrics
	StrategyProfile       string                           `json:"strategy_profile"`
	StrategyProfileSource string                           `json:"strategy_profile_source"`
	MetadataFilterDigest  string                           `json:"metadata_filter_digest"`
	MetadataFilterFields  []string                         `json:"metadata_filter_fields"`
	EffectiveDenseWeight  float64                          `json:"effective_dense_weight"`
	EffectiveSparseWeight float64                          `json:"effective_sparse_weight"`
	MetadataFilterApplied bool                             `json:"metadata_filter_applied"`
	RequestID             string                           `json:"request_id"`
	DebugAvailable        bool                             `json:"debug_available"`
	FusionStrategy        string                           `json:"fusion_strategy,omitempty"`
	RRFK                  int                              `json:"rrf_k,omitempty"`
	KBIDs                 []uint64                         `json:"kb_ids,omitempty"`
	OriginalQuery         string                           `json:"original_query,omitempty"`
	RewrittenQuery        string                           `json:"rewritten_query,omitempty"`
	RewriteStrategy       string                           `json:"rewrite_strategy,omitempty"`
	RewriteGainBucket     string                           `json:"rewrite_gain_bucket,omitempty"`
	TermHits              []string                         `json:"term_hits,omitempty"`
	RouteFinalQueries     map[string]string                `json:"route_final_queries,omitempty"`
	RouteHits             []DebugTraceRouteHitResponse     `json:"route_hits,omitempty"`
	FusionResults         DebugTraceFusionResponse         `json:"fusion_results,omitempty"`
	DedupeResults         DebugTraceDedupeResponse         `json:"dedupe_results,omitempty"`
	RerankResults         DebugTraceRerankResponse         `json:"rerank_results,omitempty"`
	FilterResults         DebugTraceFilterResponse         `json:"filter_results,omitempty"`
	ParentChild           DebugTraceParentChildResponse    `json:"parent_child"`
	TopKDecision          DebugTraceTopKDecisionResponse   `json:"topk_decision"`
	SemanticCache         DebugTraceSemanticCacheResponse  `json:"semantic_cache"`
	EmbeddingCache        DebugTraceEmbeddingCacheResponse `json:"embedding_cache"`
	EvidenceGate          DebugTraceEvidenceGateResponse   `json:"evidence_gate"`
	CitationCheck         DebugTraceCitationCheckResponse  `json:"citation_check"`
	FinalResults          interface{}                      `json:"final_results,omitempty"`
	StageDurations        map[string]int64                 `json:"stage_durations,omitempty"`
	Degradation           DebugTraceDegradationResponse    `json:"degradation"`
	ContractGaps          []string                         `json:"contract_gaps,omitempty"`
	CreatedAt             time.Time                        `json:"created_at"`
}

// DebugTraceRouteHitResponse 路由调试命中信息。
type DebugTraceRouteHitResponse struct {
	Route                  string          `json:"route"`
	Query                  string          `json:"query,omitempty"`
	Hits                   []DebugDocument `json:"hits,omitempty"`
	HitsCount              int             `json:"hits_count,omitempty"`
	ParticipationCount     int             `json:"participation_count,omitempty"`
	PrimaryCount           int             `json:"primary_count,omitempty"`
	Contribution           int             `json:"contribution"`
	SparseTerms            []string        `json:"sparse_terms,omitempty"`
	PerTermCandidateCounts map[string]int  `json:"per_term_candidate_counts,omitempty"`
	CandidateCountBefore   int             `json:"candidate_count_before_bm25,omitempty"`
	CandidateCountAfter    int             `json:"candidate_count_after_bm25,omitempty"`
	LatencyMs              int64           `json:"latency_ms,omitempty"`
	Error                  string          `json:"error,omitempty"`
}

// DebugTraceFusionResponse 融合调试信息。
type DebugTraceFusionResponse struct {
	Before                   []DebugDocument `json:"before,omitempty"`
	After                    []DebugDocument `json:"after,omitempty"`
	DenseParticipationCount  int             `json:"dense_participation_count,omitempty"`
	SparseParticipationCount int             `json:"sparse_participation_count,omitempty"`
	DualRouteFinalCount      int             `json:"dual_route_final_count,omitempty"`
	PrimaryRouteDistribution map[string]int  `json:"primary_route_distribution,omitempty"`
}

// DebugTraceDedupeResponse 去重调试信息。
type DebugTraceDedupeResponse struct {
	BeforeCount int             `json:"before_count"`
	AfterCount  int             `json:"after_count"`
	Removed     []DebugDocument `json:"removed,omitempty"`
}

// DebugTraceRerankResponse 重排调试信息。
type DebugTraceRerankResponse struct {
	Before        []DebugDocument `json:"before,omitempty"`
	After         []DebugDocument `json:"after,omitempty"`
	RerankModel   string          `json:"rerank_model,omitempty"`
	RerankVersion string          `json:"rerank_version,omitempty"`
	Fallback      bool            `json:"fallback,omitempty"`
	Reason        string          `json:"reason,omitempty"`
}

// DebugTraceFilterResponse 过滤调试信息。
type DebugTraceFilterResponse struct {
	BeforeCount    int             `json:"before_count"`
	AfterCount     int             `json:"after_count"`
	Removed        []DebugDocument `json:"removed,omitempty"`
	DropReasons    map[string]int  `json:"drop_reasons,omitempty"`
	TruncateReason string          `json:"truncate_reason,omitempty"`
}

// DebugTraceParentChildResponse 父子补全调试信息。
type DebugTraceParentChildResponse struct {
	ParentChildEnabled   bool            `json:"parent_child_enabled"`
	ParentFillStrategy   string          `json:"parent_fill_strategy,omitempty"`
	ParentFillCount      int             `json:"parent_fill_count"`
	ParentFillFallback   int             `json:"parent_fill_fallback"`
	ParentFillTokens     int             `json:"parent_fill_tokens"`
	ParentFillReason     string          `json:"parent_fill_reason,omitempty"`
	ChildHits            []DebugDocument `json:"child_hits,omitempty"`
	ParentContexts       []DebugDocument `json:"parent_contexts,omitempty"`
	ParentChildAvailable bool            `json:"parent_child_available"`
	FallbackReason       string          `json:"fallback_reason,omitempty"`
}

// DebugTraceTopKDecisionResponse TopK 决策调试信息。
type DebugTraceTopKDecisionResponse struct {
	TopKPolicyVersion    string  `json:"topk_policy_version,omitempty"`
	CandidateTopK        int     `json:"candidate_topk"`
	FinalTopK            int     `json:"final_topk"`
	ScoreDistribution    string  `json:"score_distribution,omitempty"`
	RerankGap            float64 `json:"rerank_gap,omitempty"`
	EvidenceDensity      float64 `json:"evidence_density,omitempty"`
	TokenBudget          int     `json:"token_budget"`
	TokenBudgetRemaining int     `json:"token_budget_remaining"`
	TopKDecisionReason   string  `json:"topk_decision_reason,omitempty"`
}

// DebugTraceSemanticCacheResponse 语义缓存调试信息。
type DebugTraceSemanticCacheResponse struct {
	Mode              string  `json:"mode,omitempty"`
	Enabled           bool    `json:"enabled"`
	Hit               bool    `json:"hit"`
	Reason            string  `json:"reason,omitempty"`
	EntryID           string  `json:"entry_id,omitempty"`
	Similarity        float64 `json:"similarity,omitempty"`
	Threshold         float64 `json:"threshold,omitempty"`
	CandidateCount    int     `json:"candidate_count"`
	HighestSimilarity float64 `json:"highest_similarity,omitempty"`
	LookupMs          int64   `json:"lookup_ms,omitempty"`
}

// DebugTraceEmbeddingCacheResponse 嵌入缓存调试信息。
type DebugTraceEmbeddingCacheResponse struct {
	Enabled  bool   `json:"enabled"`
	Hit      bool   `json:"hit"`
	Reason   string `json:"reason,omitempty"`
	LookupMs int64  `json:"lookup_ms,omitempty"`
}

// DebugTraceEvidenceGateResponse 证据门控调试信息。
type DebugTraceEvidenceGateResponse struct {
	EvidenceGateResult     string                       `json:"evidence_gate_result,omitempty"`
	RefusalReason          string                       `json:"refusal_reason,omitempty"`
	Thresholds             DebugTraceEvidenceThresholds `json:"thresholds"`
	EvidenceGateError      string                       `json:"evidence_gate_error,omitempty"`
	RefusalTemplateVersion string                       `json:"refusal_template_version,omitempty"`
}

// DebugTraceEvidenceThresholds 证据门控阈值。
type DebugTraceEvidenceThresholds struct {
	MinRerankScore      float64 `json:"min_rerank_score"`
	MinDensity          float64 `json:"min_density"`
	MinCitationCoverage float64 `json:"min_citation_coverage"`
}

// DebugTraceCitationCheckResponse 引用检查调试信息。
type DebugTraceCitationCheckResponse struct {
	CitationSupported      bool     `json:"citation_supported"`
	CitationSupportScore   float64  `json:"citation_support_score,omitempty"`
	UnsupportedClaims      []string `json:"unsupported_claims,omitempty"`
	CitationCheckVersion   string   `json:"citation_check_version,omitempty"`
	CitationCheckLatencyMs int64    `json:"citation_check_latency_ms,omitempty"`
}

// DebugTraceDegradationResponse 降级调试信息。
type DebugTraceDegradationResponse struct {
	Enabled          bool   `json:"enabled"`
	Reason           string `json:"reason,omitempty"`
	FallbackStrategy string `json:"fallback_strategy,omitempty"`
	ErrorCode        string `json:"error_code,omitempty"`
}

// BuildDebugTraceResponse 组装调试追踪响应。
// 从 handler 层 retrieval_debug_trace_v2.go 迁入，属于 debug trace 组装逻辑。
// logInput 从 KBRetrieveLog 提取的日志数据；finalResults 为最终结果项（由 handler 传入）。
func BuildDebugTraceResponse(
	logInput DebugTraceLogInput,
	searchMetrics SearchMetrics,
	finalResults interface{},
	debugTrace *DebugTrace,
	thresholds DebugTraceThresholds,
) DebugTraceResponse {
	response := DebugTraceResponse{
		AgenticMetrics: searchMetrics.AgenticMetrics, RetrievalMode: searchMetrics.RetrievalMode,
		TreeNavMetrics:        searchMetrics.TreeNavMetrics,
		StrategyProfile:       searchMetrics.StrategyProfile,
		StrategyProfileSource: searchMetrics.StrategyProfileSource,
		MetadataFilterDigest:  searchMetrics.MetadataFilterDigest,
		MetadataFilterFields:  searchMetrics.MetadataFilterFields,
		EffectiveDenseWeight:  searchMetrics.EffectiveDenseWeight,
		EffectiveSparseWeight: searchMetrics.EffectiveSparseWeight,
		MetadataFilterApplied: searchMetrics.MetadataFilterApplied,
		RequestID:             logInput.RequestID,
		DebugAvailable:        debugTrace != nil,
		FusionStrategy:        firstNonEmptyString(searchMetrics.FusionStrategy, strings.TrimSpace(logInput.FusionStrategy)),
		RRFK: func() int {
			if searchMetrics.RRFK > 0 {
				return searchMetrics.RRFK
			}
			return logInput.RRFK
		}(),
		KBIDs:          parseDebugKBIDs(logInput.KBIDs),
		OriginalQuery:  firstNonEmptyString(searchMetrics.OriginalQuery, logInput.Query),
		RewrittenQuery: firstNonEmptyString(searchMetrics.RewriteQuery, logInput.Rewrite),
		RewriteStrategy: firstNonEmptyString(
			searchMetrics.RewriteStrategy,
			strings.TrimSpace(logInput.RewriteStrategy),
		),
		RewriteGainBucket: strings.TrimSpace(logInput.RewriteGainBucket),
		TermHits:          append([]string(nil), searchMetrics.TermHits...),
		RouteFinalQueries: map[string]string{
			"dense":  firstNonEmptyString(searchMetrics.DenseQuery, searchMetrics.FinalQuery, logInput.FinalQuery),
			"sparse": firstNonEmptyString(searchMetrics.SparseQuery, searchMetrics.FinalQuery, logInput.FinalQuery),
		},
		TopKDecision: DebugTraceTopKDecisionResponse{
			TopKPolicyVersion:    searchMetrics.TopKPolicyVersion,
			CandidateTopK:        searchMetrics.CandidateTopK,
			FinalTopK:            searchMetrics.FinalTopK,
			ScoreDistribution:    searchMetrics.ScoreDistribution,
			RerankGap:            searchMetrics.RerankGap,
			EvidenceDensity:      searchMetrics.EvidenceDensity,
			TokenBudget:          searchMetrics.TokenBudget,
			TokenBudgetRemaining: searchMetrics.TokenBudgetRemain,
			TopKDecisionReason:   firstNonEmptyString(searchMetrics.TopKDecisionReason, logInput.TopKDecisionReason),
		},
		SemanticCache: DebugTraceSemanticCacheResponse{
			Mode: func() string {
				if searchMetrics.SemanticCacheReason == "hit_exact" || logInput.SemanticCacheReason == "hit_exact" {
					return "exact_v2"
				}
				return ""
			}(),
			Enabled:           boolValue(searchMetrics.SemanticCacheEnabled, logInput.SemanticCacheEnabled),
			Hit:               boolValue(searchMetrics.SemanticCacheHit, logInput.SemanticCacheHit),
			Reason:            firstNonEmptyString(searchMetrics.SemanticCacheReason, strings.TrimSpace(logInput.SemanticCacheReason)),
			EntryID:           firstNonEmptyString(searchMetrics.SemanticCacheEntryID, strings.TrimSpace(logInput.SemanticCacheEntryID)),
			Similarity:        firstNonEmptyFloat(searchMetrics.SemanticCacheSimilarity, logInput.SemanticCacheSimilarity),
			Threshold:         firstNonEmptyFloat(searchMetrics.SemanticCacheThreshold, thresholds.SemanticCacheSimilarityThreshold),
			CandidateCount:    searchMetrics.SemanticCacheCandidateCount,
			HighestSimilarity: maxFloat64(searchMetrics.SemanticCacheHighestSimilarity, searchMetrics.SemanticCacheSimilarity),
			LookupMs:          maxInt64(searchMetrics.SemanticCacheLookupMs, logInput.SemanticCacheLookupMs),
		},
		EmbeddingCache: DebugTraceEmbeddingCacheResponse{
			Enabled:  boolValue(searchMetrics.EmbeddingCacheEnabled, logInput.EmbeddingCacheEnabled),
			Hit:      boolValue(searchMetrics.EmbeddingCacheHit, logInput.EmbeddingCacheHit),
			Reason:   firstNonEmptyString(searchMetrics.EmbeddingCacheReason, strings.TrimSpace(logInput.EmbeddingCacheReason)),
			LookupMs: maxInt64(searchMetrics.EmbeddingCacheLookupMs, logInput.EmbeddingCacheLookupMs),
		},
		EvidenceGate: DebugTraceEvidenceGateResponse{
			EvidenceGateResult: searchMetrics.EvidenceGateResult,
			RefusalReason:      firstNonEmptyString(searchMetrics.RefusalReason, logInput.RefusalReason),
			Thresholds: DebugTraceEvidenceThresholds{
				MinRerankScore:      thresholds.MinRerankScore,
				MinDensity:          thresholds.MinDensity,
				MinCitationCoverage: thresholds.MinCitationCoverage,
			},
			EvidenceGateError:      searchMetrics.EvidenceGateError,
			RefusalTemplateVersion: standardRefusalTemplateVersion,
		},
		CitationCheck: DebugTraceCitationCheckResponse{
			CitationSupported:      searchMetrics.CitationSupported,
			CitationSupportScore:   searchMetrics.CitationSupportScore,
			UnsupportedClaims:      append([]string(nil), searchMetrics.UnsupportedClaims...),
			CitationCheckVersion:   searchMetrics.CitationCheckVersion,
			CitationCheckLatencyMs: searchMetrics.CitationCheckLatencyMs,
		},
		ParentChild: DebugTraceParentChildResponse{
			ParentChildEnabled:   searchMetrics.ParentChildEnabled,
			ParentFillStrategy:   firstNonEmptyString(searchMetrics.ParentFillStrategy, logInput.ParentFillStrategy),
			ParentFillCount:      maxInt(searchMetrics.ParentFillCount, logInput.ParentFillCount),
			ParentFillFallback:   maxInt(searchMetrics.ParentFillFallback, logInput.ParentFillFallback),
			ParentFillTokens:     maxInt(searchMetrics.ParentFillTokens, logInput.ParentFillTokens),
			ParentFillReason:     searchMetrics.ParentFillReason,
			ParentChildAvailable: searchMetrics.ParentChildEnabled,
		},
		FinalResults:   finalResults,
		StageDurations: buildDebugStageDurations(searchMetrics, debugTrace),
		CreatedAt:      logInput.CreatedAt,
	}

	if debugTrace != nil {
		response.RouteHits = make([]DebugTraceRouteHitResponse, 0, len(debugTrace.RouteHits))
		for _, route := range debugTrace.RouteHits {
			response.RouteHits = append(response.RouteHits, DebugTraceRouteHitResponse{
				Route:                  route.Route,
				Query:                  route.Query,
				Hits:                   append([]DebugDocument(nil), route.Hits...),
				HitsCount:              route.HitsCount,
				ParticipationCount:     route.ParticipationCount,
				PrimaryCount:           route.PrimaryCount,
				Contribution:           route.Contribution,
				SparseTerms:            append([]string(nil), route.SparseTerms...),
				PerTermCandidateCounts: cloneIntMap(route.PerTermCandidateCounts),
				CandidateCountBefore:   route.CandidateCountBefore,
				CandidateCountAfter:    route.CandidateCountAfter,
				LatencyMs:              route.LatencyMs,
				Error:                  route.Error,
			})
		}
		response.FusionResults = DebugTraceFusionResponse{
			Before:                   append([]DebugDocument(nil), debugTrace.Fusion.Before...),
			After:                    append([]DebugDocument(nil), debugTrace.Fusion.After...),
			DenseParticipationCount:  debugTrace.Fusion.DenseParticipationCount,
			SparseParticipationCount: debugTrace.Fusion.SparseParticipationCount,
			DualRouteFinalCount:      debugTrace.Fusion.DualRouteFinalCount,
			PrimaryRouteDistribution: cloneIntMap(debugTrace.Fusion.PrimaryRouteDistribution),
		}
		response.DedupeResults = DebugTraceDedupeResponse{
			BeforeCount: debugTrace.Dedupe.BeforeCount,
			AfterCount:  debugTrace.Dedupe.AfterCount,
			Removed:     append([]DebugDocument(nil), debugTrace.Dedupe.Removed...),
		}
		response.RerankResults = DebugTraceRerankResponse{
			Before:        append([]DebugDocument(nil), debugTrace.Rerank.Before...),
			After:         append([]DebugDocument(nil), debugTrace.Rerank.After...),
			RerankModel:   firstNonEmptyString(debugTrace.Rerank.RerankModel, searchMetrics.RerankModel),
			RerankVersion: firstNonEmptyString(debugTrace.Rerank.RerankVersion, searchMetrics.RerankVersion),
			Fallback:      debugTrace.Rerank.Fallback || searchMetrics.RerankFallback,
			Reason:        firstNonEmptyString(debugTrace.Rerank.Reason, searchMetrics.RerankReason),
		}
		response.FilterResults = DebugTraceFilterResponse{
			BeforeCount:    debugTrace.Filter.BeforeCount,
			AfterCount:     debugTrace.Filter.AfterCount,
			Removed:        append([]DebugDocument(nil), debugTrace.Filter.Removed...),
			DropReasons:    cloneIntMap(debugTrace.Filter.DropReasons),
			TruncateReason: firstNonEmptyString(debugTrace.Filter.TruncateReason, searchMetrics.TruncateReason),
		}
		response.ParentChild.ChildHits = append([]DebugDocument(nil), debugTrace.ParentChild.ChildHits...)
		response.ParentChild.ParentContexts = append([]DebugDocument(nil), debugTrace.ParentChild.ParentContexts...)
		response.ParentChild.FallbackReason = debugTrace.ParentChild.FallbackReason
		if response.ParentChild.ParentFillReason == "" {
			response.ParentChild.ParentFillReason = debugTrace.ParentChild.FallbackReason
		}
		response.Degradation = DebugTraceDegradationResponse{
			Enabled:          debugTrace.Degradation.Enabled,
			Reason:           debugTrace.Degradation.Reason,
			FallbackStrategy: debugTrace.Degradation.FallbackStrategy,
			ErrorCode:        debugTrace.Degradation.ErrorCode,
		}
	} else {
		response.RouteHits = buildFallbackRouteHits(searchMetrics)
		response.ContractGaps = []string{
			"route_hits",
			"fusion_results",
			"dedupe_results",
			"rerank_results",
			"filter_results",
			"parent_child.child_hits",
			"parent_child.parent_contexts",
		}
	}

	if len(response.CitationCheck.UnsupportedClaims) == 0 && logInput.UnsupportedClaimCount > 0 {
		response.ContractGaps = append(response.ContractGaps, "citation_check.unsupported_claims")
	}
	// 缺少完整 Debug Trace 只说明诊断信息不完整（由 debug_available=false 与 contract_gaps 表达），
	// 不能组装成真实的检索链路降级：否则每个正常公共检索都会被诊断为 PIPELINE_DEGRADED。
	// 真正的降级（Reranker fallback、组件异常、超时）仍由 debugTrace.Degradation 原样传递。
	if !response.DebugAvailable {
		response.Degradation = DebugTraceDegradationResponse{
			Enabled:   false,
			Reason:    domain.LegacyDebugTraceMissingReason,
			ErrorCode: "debug_trace_unavailable",
		}
	}
	return response
}

// SemanticCacheTraceInput 语义缓存命中时可核对的真实事实。
type SemanticCacheTraceInput struct {
	Query       string
	Items       []DebugDocument
	EmbeddingMs int64
	LookupMs    int64
}

// BuildSemanticCacheDebugTrace 为语义缓存命中构造 Debug Trace。
// 缓存命中不会重新执行召回、融合和重排，这些阶段没有"缺失的事实"，而是本次确实没有发生，
// 因此只记录真实发生的事情：一次缓存查找与被复用的最终上下文。
// 该 Trace 不声明任何未发生的阶段结果（Rerank 前后一律留空，避免猜测 RERANK_DEMOTION），
// 也不标记链路降级。
func BuildSemanticCacheDebugTrace(input SemanticCacheTraceInput) *DebugTrace {
	items := append([]DebugDocument(nil), input.Items...)
	return &DebugTrace{
		RouteHits: []RouteDebugHit{{
			Route:              "semantic_cache",
			Query:              input.Query,
			Hits:               items,
			HitsCount:          len(items),
			ParticipationCount: len(items),
			PrimaryCount:       len(items),
			Contribution:       len(items),
		}},
		Fusion:       FusionDebugInfo{After: items},
		Dedupe:       DedupeDebugInfo{BeforeCount: len(items), AfterCount: len(items)},
		Filter:       FilterDebugInfo{BeforeCount: len(items), AfterCount: len(items)},
		FinalResults: items,
		StageDurations: map[string]int64{
			"embedding_ms":             input.EmbeddingMs,
			"semantic_cache_lookup_ms": input.LookupMs,
		},
		Degradation: DegradationDebugInfo{Enabled: false},
	}
}

// EncodeDebugTraceResponse 将调试追踪响应编码为 JSON 字符串。
func EncodeDebugTraceResponse(trace DebugTraceResponse) string {
	data, err := json.Marshal(trace)
	if err != nil {
		return ""
	}
	return string(data)
}

// DecodeDebugTraceResponse 从 JSON 字符串解码调试追踪响应。
func DecodeDebugTraceResponse(raw string) (*DebugTraceResponse, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	var trace DebugTraceResponse
	if err := json.Unmarshal([]byte(raw), &trace); err != nil {
		return nil, err
	}
	return &trace, nil
}

func buildFallbackRouteHits(metrics SearchMetrics) []DebugTraceRouteHitResponse {
	return []DebugTraceRouteHitResponse{
		{
			Route:              "dense",
			Query:              firstNonEmptyString(metrics.DenseQuery, metrics.FinalQuery, metrics.OriginalQuery),
			HitsCount:          metrics.DenseHits,
			ParticipationCount: metrics.DenseParticipation,
			PrimaryCount:       metrics.PrimaryDenseCount,
			Contribution:       metrics.DenseContribution,
			LatencyMs:          metrics.SearchMs,
		},
		{
			Route:                "sparse",
			Query:                firstNonEmptyString(metrics.SparseQuery, metrics.FinalQuery, metrics.OriginalQuery),
			HitsCount:            metrics.SparseHits,
			ParticipationCount:   metrics.SparseParticipation,
			PrimaryCount:         metrics.PrimarySparseCount,
			Contribution:         metrics.SparseContribution,
			CandidateCountBefore: metrics.SparseCandidateBefore,
			CandidateCountAfter:  metrics.SparseCandidateAfter,
		},
	}
}

func cloneIntMap(source map[string]int) map[string]int {
	if len(source) == 0 {
		return nil
	}
	cloned := make(map[string]int, len(source))
	for key, value := range source {
		cloned[key] = value
	}
	return cloned
}

func buildDebugStageDurations(metrics SearchMetrics, debugTrace *DebugTrace) map[string]int64 {
	result := map[string]int64{
		"embedding_ms":   metrics.EmbeddingMs,
		"search_ms":      metrics.SearchMs,
		"postprocess_ms": metrics.PostprocessMs,
		"rerank_ms":      metrics.RerankMs,
	}
	if debugTrace == nil || len(debugTrace.StageDurations) == 0 {
		return result
	}
	for key, value := range debugTrace.StageDurations {
		result[key] = value
	}
	return result
}

func parseDebugKBIDs(raw string) []uint64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	result := make([]uint64, 0, len(parts))
	for _, part := range parts {
		value := strings.TrimSpace(part)
		if value == "" {
			continue
		}
		parsed, err := strconv.ParseUint(value, 10, 64)
		if err != nil {
			continue
		}
		result = append(result, parsed)
	}
	return result
}
