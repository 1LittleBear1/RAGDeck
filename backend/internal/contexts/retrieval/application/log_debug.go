package application

import (
	"interview-agents/internal/config"
	"interview-agents/internal/model"
)

func BuildDebugTraceLogInput(logEntry *model.KBRetrieveLog) DebugTraceLogInput {
	if logEntry == nil {
		return DebugTraceLogInput{}
	}
	return DebugTraceLogInput{
		RequestID:               logEntry.RequestID,
		FusionStrategy:          logEntry.FusionStrategy,
		RRFK:                    logEntry.RRFK,
		KBIDs:                   logEntry.KBIDs,
		Query:                   logEntry.Query,
		Rewrite:                 logEntry.Rewrite,
		FinalQuery:              logEntry.FinalQuery,
		RewriteStrategy:         logEntry.RewriteStrategy,
		RewriteGainBucket:       logEntry.RewriteGainBucket,
		TopKDecisionReason:      logEntry.TopKDecisionReason,
		RefusalReason:           logEntry.RefusalReason,
		SemanticCacheSimilarity: logEntry.SemanticCacheSimilarity,
		SemanticCacheLookupMs:   logEntry.SemanticCacheLookupMs,
		SemanticCacheReason:     logEntry.SemanticCacheReason,
		SemanticCacheEntryID:    logEntry.SemanticCacheEntryID,
		SemanticCacheHit:        logEntry.SemanticCacheHit,
		SemanticCacheEnabled:    logEntry.SemanticCacheEnabled,
		EmbeddingCacheEnabled:   logEntry.EmbeddingCacheEnabled,
		EmbeddingCacheHit:       logEntry.EmbeddingCacheHit,
		EmbeddingCacheLookupMs:  logEntry.EmbeddingCacheLookupMs,
		EmbeddingCacheReason:    logEntry.EmbeddingCacheReason,
		ParentFillStrategy:      logEntry.ParentFillStrategy,
		ParentFillCount:         logEntry.ParentFillCount,
		ParentFillFallback:      logEntry.ParentFillFallback,
		ParentFillTokens:        logEntry.ParentFillTokens,
		CreatedAt:               logEntry.CreatedAt,
		EvidenceGateResult:      logEntry.EvidenceGateResult,
		EvidenceGateError:       logEntry.EvidenceGateError,
		CitationCheckVersion:    logEntry.CitationCheckVersion,
		CitationCheckLatencyMs:  logEntry.CitationCheckLatencyMs,
		CitationCheckError:      logEntry.CitationCheckError,
		UnsupportedClaimCount:   logEntry.UnsupportedClaimCount,
	}
}

// buildDebugTraceThresholds 从全局配置构建调试追踪阈值。
func BuildDebugTraceThresholds() DebugTraceThresholds {
	return DebugTraceThresholds{
		MinRerankScore:                   config.Global.RAG.Phase3.EvidenceMinRerankScore,
		MinDensity:                       config.Global.RAG.Phase3.EvidenceMinDensity,
		MinCitationCoverage:              config.Global.RAG.Phase3.EvidenceMinCitationCoverage,
		SemanticCacheSimilarityThreshold: config.Global.RAG.SemanticCache.SimilarityThreshold,
	}
}
