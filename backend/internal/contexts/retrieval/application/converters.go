package application

import (
	"github.com/cloudwego/eino/schema"

	retrieval "interview-agents/internal/milvus/retrieval"
)

// --- SearchMetrics 转换 ---

// SearchMetricsToApp 将 retrieval.SearchMetrics 转换为 application.SearchMetrics。
func SearchMetricsToApp(m retrieval.SearchMetrics) SearchMetrics {
	return SearchMetrics{AgenticMetrics: m.AgenticMetrics, RetrievalMode: m.RetrievalMode,
		TreeNavMetrics:                 m.TreeNavMetrics,
		StrategyProfile:                m.StrategyProfile,
		StrategyProfileSource:          m.StrategyProfileSource,
		MetadataFilterDigest:           m.MetadataFilterDigest,
		MetadataFilterFields:           m.MetadataFilterFields,
		EffectiveDenseWeight:           m.EffectiveDenseWeight,
		EffectiveSparseWeight:          m.EffectiveSparseWeight,
		MetadataFilterApplied:          m.MetadataFilterApplied,
		ExperimentID:                   m.ExperimentID,
		StrategyVersion:                m.StrategyVersion,
		FusionStrategy:                 m.FusionStrategy,
		RRFK:                           m.RRFK,
		IndexVersion:                   m.IndexVersion,
		CollectionVersion:              m.CollectionVersion,
		CostTraceID:                    m.CostTraceID,
		AuditTraceID:                   m.AuditTraceID,
		ReleaseID:                      m.ReleaseID,
		EmbeddingMs:                    m.EmbeddingMs,
		SparseMs:                       m.SparseMs,
		SearchMs:                       m.SearchMs,
		PostprocessMs:                  m.PostprocessMs,
		HitCount:                       m.HitCount,
		TruncatedCount:                 m.TruncatedCount,
		CandidateTopK:                  m.CandidateTopK,
		FinalTopK:                      m.FinalTopK,
		TokenBudget:                    m.TokenBudget,
		TruncateReason:                 m.TruncateReason,
		Strategy:                       m.Strategy,
		ReleaseStage:                   m.ReleaseStage,
		ReleaseReason:                  m.ReleaseReason,
		RetrieverVersion:               m.RetrieverVersion,
		RewriteStrategy:                m.RewriteStrategy,
		RewriteApplied:                 m.RewriteApplied,
		EmptyReason:                    m.EmptyReason,
		RerankMs:                       m.RerankMs,
		RerankModel:                    m.RerankModel,
		RerankVersion:                  m.RerankVersion,
		RerankFallback:                 m.RerankFallback,
		RerankReason:                   m.RerankReason,
		DenseHits:                      m.DenseHits,
		SparseHits:                     m.SparseHits,
		DenseParticipation:             m.DenseParticipation,
		SparseParticipation:            m.SparseParticipation,
		PrimaryDenseCount:              m.PrimaryDenseCount,
		PrimarySparseCount:             m.PrimarySparseCount,
		DualRouteFinalCount:            m.DualRouteFinalCount,
		DenseContribution:              m.DenseContribution,
		SparseContribution:             m.SparseContribution,
		SparseTerms:                    m.SparseTerms,
		SparseFallbackReason:           m.SparseFallbackReason,
		TermSources:                    m.TermSources,
		DroppedTerms:                   m.DroppedTerms,
		SparseCandidateBefore:          m.SparseCandidateBefore,
		SparseCandidateAfter:           m.SparseCandidateAfter,
		TopKPolicyVersion:              m.TopKPolicyVersion,
		ScoreDistribution:              m.ScoreDistribution,
		RerankGap:                      m.RerankGap,
		EvidenceDensity:                m.EvidenceDensity,
		TopKDecisionReason:             m.TopKDecisionReason,
		TokenBudgetRemain:              m.TokenBudgetRemain,
		ContextTokens:                  m.ContextTokens,
		OriginalQuery:                  m.OriginalQuery,
		RewriteQuery:                   m.RewriteQuery,
		FinalQuery:                     m.FinalQuery,
		QueryType:                      m.QueryType,
		DenseQuery:                     m.DenseQuery,
		SparseQuery:                    m.SparseQuery,
		RouteRewriteDense:              m.RouteRewriteDense,
		RouteRewriteSparse:             m.RouteRewriteSparse,
		TermDictScope:                  m.TermDictScope,
		TermDictVersion:                m.TermDictVersion,
		TermHits:                       m.TermHits,
		ModelRewriteApplied:            m.ModelRewriteApplied,
		ModelRewriteShadow:             m.ModelRewriteShadow,
		ModelRewriteRiskLevel:          m.ModelRewriteRiskLevel,
		ModelRewriteTerms:              m.ModelRewriteTerms,
		ParentChildEnabled:             m.ParentChildEnabled,
		ParentFillStrategy:             m.ParentFillStrategy,
		ParentFillCount:                m.ParentFillCount,
		ParentFillFallback:             m.ParentFillFallback,
		ParentFillTokens:               m.ParentFillTokens,
		ParentFillReason:               m.ParentFillReason,
		EvidenceGateResult:             m.EvidenceGateResult,
		RefusalReason:                  m.RefusalReason,
		CitationSupportScore:           m.CitationSupportScore,
		CitationSupported:              m.CitationSupported,
		UnsupportedClaims:              m.UnsupportedClaims,
		UnsupportedClaimCount:          m.UnsupportedClaimCount,
		CitationCheckVersion:           m.CitationCheckVersion,
		CitationCheckLatencyMs:         m.CitationCheckLatencyMs,
		EvidenceGateError:              m.EvidenceGateError,
		CitationCheckError:             m.CitationCheckError,
		ExperimentGroup:                m.ExperimentGroup,
		SemanticCacheEnabled:           m.SemanticCacheEnabled,
		SemanticCacheHit:               m.SemanticCacheHit,
		SemanticCacheLookupMs:          m.SemanticCacheLookupMs,
		SemanticCacheSimilarity:        m.SemanticCacheSimilarity,
		SemanticCacheEntryID:           m.SemanticCacheEntryID,
		SemanticCacheReason:            m.SemanticCacheReason,
		SemanticCacheCandidateCount:    m.SemanticCacheCandidateCount,
		SemanticCacheThreshold:         m.SemanticCacheThreshold,
		SemanticCacheHighestSimilarity: m.SemanticCacheHighestSimilarity,
		EmbeddingCacheEnabled:          m.EmbeddingCacheEnabled,
		EmbeddingCacheHit:              m.EmbeddingCacheHit,
		EmbeddingCacheLookupMs:         m.EmbeddingCacheLookupMs,
		EmbeddingCacheReason:           m.EmbeddingCacheReason,
	}
}

// SearchMetricsFromApp 将 application.SearchMetrics 转换为 retrieval.SearchMetrics。
func SearchMetricsFromApp(m SearchMetrics) retrieval.SearchMetrics {
	return retrieval.SearchMetrics{AgenticMetrics: m.AgenticMetrics, RetrievalMode: m.RetrievalMode,
		TreeNavMetrics:                 m.TreeNavMetrics,
		StrategyProfile:                m.StrategyProfile,
		StrategyProfileSource:          m.StrategyProfileSource,
		MetadataFilterDigest:           m.MetadataFilterDigest,
		MetadataFilterFields:           m.MetadataFilterFields,
		EffectiveDenseWeight:           m.EffectiveDenseWeight,
		EffectiveSparseWeight:          m.EffectiveSparseWeight,
		MetadataFilterApplied:          m.MetadataFilterApplied,
		ExperimentID:                   m.ExperimentID,
		StrategyVersion:                m.StrategyVersion,
		FusionStrategy:                 m.FusionStrategy,
		RRFK:                           m.RRFK,
		IndexVersion:                   m.IndexVersion,
		CollectionVersion:              m.CollectionVersion,
		CostTraceID:                    m.CostTraceID,
		AuditTraceID:                   m.AuditTraceID,
		ReleaseID:                      m.ReleaseID,
		EmbeddingMs:                    m.EmbeddingMs,
		SparseMs:                       m.SparseMs,
		SearchMs:                       m.SearchMs,
		PostprocessMs:                  m.PostprocessMs,
		HitCount:                       m.HitCount,
		TruncatedCount:                 m.TruncatedCount,
		CandidateTopK:                  m.CandidateTopK,
		FinalTopK:                      m.FinalTopK,
		TokenBudget:                    m.TokenBudget,
		TruncateReason:                 m.TruncateReason,
		Strategy:                       m.Strategy,
		ReleaseStage:                   m.ReleaseStage,
		ReleaseReason:                  m.ReleaseReason,
		RetrieverVersion:               m.RetrieverVersion,
		RewriteStrategy:                m.RewriteStrategy,
		RewriteApplied:                 m.RewriteApplied,
		EmptyReason:                    m.EmptyReason,
		RerankMs:                       m.RerankMs,
		RerankModel:                    m.RerankModel,
		RerankVersion:                  m.RerankVersion,
		RerankFallback:                 m.RerankFallback,
		RerankReason:                   m.RerankReason,
		DenseHits:                      m.DenseHits,
		SparseHits:                     m.SparseHits,
		DenseParticipation:             m.DenseParticipation,
		SparseParticipation:            m.SparseParticipation,
		PrimaryDenseCount:              m.PrimaryDenseCount,
		PrimarySparseCount:             m.PrimarySparseCount,
		DualRouteFinalCount:            m.DualRouteFinalCount,
		DenseContribution:              m.DenseContribution,
		SparseContribution:             m.SparseContribution,
		SparseTerms:                    m.SparseTerms,
		SparseFallbackReason:           m.SparseFallbackReason,
		TermSources:                    m.TermSources,
		DroppedTerms:                   m.DroppedTerms,
		SparseCandidateBefore:          m.SparseCandidateBefore,
		SparseCandidateAfter:           m.SparseCandidateAfter,
		TopKPolicyVersion:              m.TopKPolicyVersion,
		ScoreDistribution:              m.ScoreDistribution,
		RerankGap:                      m.RerankGap,
		EvidenceDensity:                m.EvidenceDensity,
		TopKDecisionReason:             m.TopKDecisionReason,
		TokenBudgetRemain:              m.TokenBudgetRemain,
		ContextTokens:                  m.ContextTokens,
		OriginalQuery:                  m.OriginalQuery,
		RewriteQuery:                   m.RewriteQuery,
		FinalQuery:                     m.FinalQuery,
		QueryType:                      m.QueryType,
		DenseQuery:                     m.DenseQuery,
		SparseQuery:                    m.SparseQuery,
		RouteRewriteDense:              m.RouteRewriteDense,
		RouteRewriteSparse:             m.RouteRewriteSparse,
		TermDictScope:                  m.TermDictScope,
		TermDictVersion:                m.TermDictVersion,
		TermHits:                       m.TermHits,
		ModelRewriteApplied:            m.ModelRewriteApplied,
		ModelRewriteShadow:             m.ModelRewriteShadow,
		ModelRewriteRiskLevel:          m.ModelRewriteRiskLevel,
		ModelRewriteTerms:              m.ModelRewriteTerms,
		ParentChildEnabled:             m.ParentChildEnabled,
		ParentFillStrategy:             m.ParentFillStrategy,
		ParentFillCount:                m.ParentFillCount,
		ParentFillFallback:             m.ParentFillFallback,
		ParentFillTokens:               m.ParentFillTokens,
		ParentFillReason:               m.ParentFillReason,
		EvidenceGateResult:             m.EvidenceGateResult,
		RefusalReason:                  m.RefusalReason,
		CitationSupportScore:           m.CitationSupportScore,
		CitationSupported:              m.CitationSupported,
		UnsupportedClaims:              m.UnsupportedClaims,
		UnsupportedClaimCount:          m.UnsupportedClaimCount,
		CitationCheckVersion:           m.CitationCheckVersion,
		CitationCheckLatencyMs:         m.CitationCheckLatencyMs,
		EvidenceGateError:              m.EvidenceGateError,
		CitationCheckError:             m.CitationCheckError,
		ExperimentGroup:                m.ExperimentGroup,
		SemanticCacheEnabled:           m.SemanticCacheEnabled,
		SemanticCacheHit:               m.SemanticCacheHit,
		SemanticCacheLookupMs:          m.SemanticCacheLookupMs,
		SemanticCacheSimilarity:        m.SemanticCacheSimilarity,
		SemanticCacheEntryID:           m.SemanticCacheEntryID,
		SemanticCacheReason:            m.SemanticCacheReason,
		SemanticCacheCandidateCount:    m.SemanticCacheCandidateCount,
		SemanticCacheThreshold:         m.SemanticCacheThreshold,
		SemanticCacheHighestSimilarity: m.SemanticCacheHighestSimilarity,
		EmbeddingCacheEnabled:          m.EmbeddingCacheEnabled,
		EmbeddingCacheHit:              m.EmbeddingCacheHit,
		EmbeddingCacheLookupMs:         m.EmbeddingCacheLookupMs,
		EmbeddingCacheReason:           m.EmbeddingCacheReason,
	}
}

// --- SearchResult 转换 ---

// SearchResultToApp 将 retrieval.SearchResult 转换为 application.SearchResult。
func SearchResultToApp(r *retrieval.SearchResult) *SearchResult {
	if r == nil {
		return nil
	}
	return &SearchResult{
		Documents: r.Documents,
		Metrics:   SearchMetricsToApp(r.Metrics),
		Debug:     DebugTraceToApp(r.Debug),
	}
}

// --- DebugTrace 转换 ---

// DebugTraceToApp 将 retrieval.DebugTrace 转换为 application.DebugTrace。
func DebugTraceToApp(d *retrieval.DebugTrace) *DebugTrace {
	if d == nil {
		return nil
	}
	return &DebugTrace{
		AgenticMetrics: d.AgenticMetrics, RetrievalMode: d.RetrievalMode, TreeNavMetrics: d.TreeNavMetrics,
		RouteHits:      routeDebugHitsToApp(d.RouteHits),
		Fusion:         fusionDebugInfoToApp(d.Fusion),
		Dedupe:         dedupeDebugInfoToApp(d.Dedupe),
		Rerank:         rerankDebugInfoToApp(d.Rerank),
		Filter:         filterDebugInfoToApp(d.Filter),
		ParentChild:    parentChildDebugInfoToApp(d.ParentChild),
		FinalResults:   debugDocumentsToApp(d.FinalResults),
		StageDurations: d.StageDurations,
		Degradation:    degradationDebugInfoToApp(d.Degradation),
	}
}

func debugDocumentsToApp(docs []retrieval.DebugDocument) []DebugDocument {
	if len(docs) == 0 {
		return nil
	}
	result := make([]DebugDocument, 0, len(docs))
	for _, d := range docs {
		result = append(result, DebugDocument{
			DocumentID:         d.DocumentID,
			ChunkID:            d.ChunkID,
			ParentID:           d.ParentID,
			FileName:           d.FileName,
			Route:              d.Route,
			Score:              d.Score,
			RerankScore:        d.RerankScore,
			Content:            d.Content,
			Collection:         d.Collection,
			SectionTitle:       d.SectionTitle,
			HierarchyPath:      d.HierarchyPath,
			SplitStrategy:      d.SplitStrategy,
			EmbeddingStrategy:  d.EmbeddingStrategy,
			ContextVersion:     d.ContextVersion,
			SemanticSplit:      d.SemanticSplit,
			ContextPrefix:      d.ContextPrefix,
			OriginalChild:      d.OriginalChild,
			ParentFillApplied:  d.ParentFillApplied,
			ParentFillStrategy: d.ParentFillStrategy,
			ParentFillReason:   d.ParentFillReason,
			Metadata:           d.Metadata,
		})
	}
	return result
}

func routeDebugHitsToApp(hits []retrieval.RouteDebugHit) []RouteDebugHit {
	if len(hits) == 0 {
		return nil
	}
	result := make([]RouteDebugHit, 0, len(hits))
	for _, h := range hits {
		result = append(result, RouteDebugHit{
			Route:                  h.Route,
			Query:                  h.Query,
			Hits:                   debugDocumentsToApp(h.Hits),
			HitsCount:              h.HitsCount,
			ParticipationCount:     h.ParticipationCount,
			PrimaryCount:           h.PrimaryCount,
			Contribution:           h.Contribution,
			SparseTerms:            h.SparseTerms,
			FallbackReason:         h.FallbackReason,
			TermSources:            h.TermSources,
			DroppedTerms:           h.DroppedTerms,
			PerTermCandidateCounts: h.PerTermCandidateCounts,
			CandidateCountBefore:   h.CandidateCountBefore,
			CandidateCountAfter:    h.CandidateCountAfter,
			LatencyMs:              h.LatencyMs,
			Error:                  h.Error,
		})
	}
	return result
}

func fusionDebugInfoToApp(f retrieval.FusionDebugInfo) FusionDebugInfo {
	return FusionDebugInfo{
		Before:                   debugDocumentsToApp(f.Before),
		After:                    debugDocumentsToApp(f.After),
		DenseParticipationCount:  f.DenseParticipationCount,
		SparseParticipationCount: f.SparseParticipationCount,
		DualRouteFinalCount:      f.DualRouteFinalCount,
		PrimaryRouteDistribution: f.PrimaryRouteDistribution,
	}
}

func dedupeDebugInfoToApp(d retrieval.DedupeDebugInfo) DedupeDebugInfo {
	return DedupeDebugInfo{
		BeforeCount: d.BeforeCount,
		AfterCount:  d.AfterCount,
		Removed:     debugDocumentsToApp(d.Removed),
	}
}

func rerankDebugInfoToApp(r retrieval.RerankDebugInfo) RerankDebugInfo {
	return RerankDebugInfo{
		Before:        debugDocumentsToApp(r.Before),
		After:         debugDocumentsToApp(r.After),
		RerankModel:   r.RerankModel,
		RerankVersion: r.RerankVersion,
		Fallback:      r.Fallback,
		Reason:        r.Reason,
	}
}

func filterDebugInfoToApp(f retrieval.FilterDebugInfo) FilterDebugInfo {
	return FilterDebugInfo{
		BeforeCount:    f.BeforeCount,
		AfterCount:     f.AfterCount,
		Removed:        debugDocumentsToApp(f.Removed),
		DropReasons:    f.DropReasons,
		TruncateReason: f.TruncateReason,
	}
}

func parentChildDebugInfoToApp(p retrieval.ParentChildDebugInfo) ParentChildDebugInfo {
	return ParentChildDebugInfo{
		ChildHits:      debugDocumentsToApp(p.ChildHits),
		ParentContexts: debugDocumentsToApp(p.ParentContexts),
		FallbackReason: p.FallbackReason,
	}
}

func degradationDebugInfoToApp(d retrieval.DegradationDebugInfo) DegradationDebugInfo {
	return DegradationDebugInfo{
		Enabled:          d.Enabled,
		Reason:           d.Reason,
		FallbackStrategy: d.FallbackStrategy,
		ErrorCode:        d.ErrorCode,
	}
}

// --- RetrieveOptions 转换 ---

// RetrieveOptionsFromApp 将 application.RetrieveOptions 转换为 retrieval.RetrieveOptions。
func RetrieveOptionsFromApp(opts *RetrieveOptions) *retrieval.RetrieveOptions {
	if opts == nil {
		return nil
	}
	return &retrieval.RetrieveOptions{
		EnableTreeNavigation: opts.EnableTreeNavigation, TreeFilter: opts.TreeFilter,
		StrategyProfile:       opts.StrategyProfile,
		StrategyProfileSource: opts.StrategyProfileSource,
		MetadataFilterExpr:    opts.MetadataFilterExpr,
		MetadataFilterDigest:  opts.MetadataFilterDigest,
		MetadataFilterFields:  opts.MetadataFilterFields,
		DenseWeightOverride:   opts.DenseWeightOverride,
		SparseWeightOverride:  opts.SparseWeightOverride,
		DynamicTopKOverride:   (*retrieval.DynamicTopKConfig)(opts.DynamicTopKOverride),
		EvidenceGateOverride:  (*retrieval.EvidenceGateConfig)(opts.EvidenceGateOverride),
		Language:              retrieval.DocumentLanguage(opts.Language),
		Category:              retrieval.DocumentCategory(opts.Category),
		Expr:                  opts.Expr,
		TenantID:              opts.TenantID,
		AllowedKBIDs:          opts.AllowedKBIDs,
		TopK:                  opts.TopK,
		CandidateTopK:         opts.CandidateTopK,
		Database:              opts.Database,
		Collection:            opts.Collection,
		RequestID:             opts.RequestID,
		KBScope:               opts.KBScope,
		ActiveGlobalKBID:      opts.ActiveGlobalKBID,
		OriginalQuery:         opts.OriginalQuery,
		RewriteQuery:          opts.RewriteQuery,
		FinalQuery:            opts.FinalQuery,
		RewriteStrategy:       opts.RewriteStrategy,
		RewriteApplied:        opts.RewriteApplied,
		QueryType:             opts.QueryType,
		ForceRewriteOff:       opts.ForceRewriteOff,
		ExperimentID:          opts.ExperimentID,
		StrategyVersion:       opts.StrategyVersion,
		ReleaseID:             opts.ReleaseID,
	}
}

// --- EvidenceGate 转换 ---

// EvidenceGateOutcomeToApp 将 retrieval.EvidenceGateOutcome 转换为 application.EvidenceGateOutcome。
func EvidenceGateOutcomeToApp(o retrieval.EvidenceGateOutcome) EvidenceGateOutcome {
	return EvidenceGateOutcome{
		Result:               o.Result,
		RefusalReason:        o.RefusalReason,
		CitationSupportScore: o.CitationSupportScore,
		Error:                o.Error,
	}
}

// EvaluateEvidenceGate 是 retrieval.EvaluateEvidenceGate 的 ACL 包装，
// 接收 application 层类型，内部转换为 retrieval 类型后委托给真实引擎。
func EvaluateEvidenceGate(query string, docs []*schema.Document, metrics SearchMetrics, cfg EvidenceGateConfig) EvidenceGateOutcome {
	outcome := retrieval.EvaluateEvidenceGate(query, docs, SearchMetricsFromApp(metrics), retrieval.EvidenceGateConfig{
		Enabled:             cfg.Enabled,
		MinRerankScore:      cfg.MinRerankScore,
		MinEvidenceDensity:  cfg.MinEvidenceDensity,
		MinCitationCoverage: cfg.MinCitationCoverage,
	})
	return EvidenceGateOutcomeToApp(outcome)
}
