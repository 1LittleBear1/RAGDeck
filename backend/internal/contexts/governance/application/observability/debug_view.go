package observability

import (
	retrievalapp "interview-agents/internal/contexts/retrieval/application"
	myerrors "interview-agents/internal/errors"
	"interview-agents/internal/model"
)

func DebugView(logEntry *model.KBRetrieveLog) (*retrievalapp.DebugTraceResponse, error) {
	trace, err := retrievalapp.DecodeDebugTraceResponse(logEntry.DebugTrace)
	if err != nil {
		return nil, myerrors.NewInternalError("failed to decode retrieve debug trace", err)
	}
	if trace == nil {
		fallback := retrievalapp.BuildDebugTraceResponse(
			retrievalapp.BuildDebugTraceLogInput(logEntry),
			retrievalapp.SearchMetrics{
				OriginalQuery:          logEntry.Query,
				RewriteQuery:           logEntry.Rewrite,
				FinalQuery:             logEntry.FinalQuery,
				RewriteStrategy:        logEntry.RewriteStrategy,
				RewriteApplied:         logEntry.RewriteApplied,
				ParentChildEnabled:     logEntry.ParentChildEnabled,
				ParentFillStrategy:     logEntry.ParentFillStrategy,
				ParentFillCount:        logEntry.ParentFillCount,
				ParentFillFallback:     logEntry.ParentFillFallback,
				ParentFillTokens:       logEntry.ParentFillTokens,
				TopKDecisionReason:     logEntry.TopKDecisionReason,
				EvidenceGateResult:     logEntry.EvidenceGateResult,
				RefusalReason:          logEntry.RefusalReason,
				CitationSupported:      logEntry.CitationSupported,
				CitationSupportScore:   logEntry.CitationSupportScore,
				UnsupportedClaimCount:  logEntry.UnsupportedClaimCount,
				CitationCheckVersion:   logEntry.CitationCheckVersion,
				CitationCheckLatencyMs: logEntry.CitationCheckLatencyMs,
				EvidenceGateError:      logEntry.EvidenceGateError,
				CitationCheckError:     logEntry.CitationCheckError,
				CandidateTopK:          logEntry.CandidateTopK,
				FinalTopK:              logEntry.FinalTopK,
				TokenBudget:            logEntry.TokenBudget,
				TruncateReason:         logEntry.TruncateReason,
				DenseHits:              logEntry.DenseHits,
				SparseHits:             logEntry.SparseHits,
				DenseParticipation:     logEntry.DenseParticipation,
				SparseParticipation:    logEntry.SparseParticipation,
				PrimaryDenseCount:      logEntry.PrimaryDenseCount,
				PrimarySparseCount:     logEntry.PrimarySparseCount,
				DualRouteFinalCount:    logEntry.DualRouteFinalCount,
				DenseContribution:      logEntry.DenseContribution,
				SparseContribution:     logEntry.SparseContribution,
				SparseCandidateBefore:  logEntry.SparseCandidateBefore,
				SparseCandidateAfter:   logEntry.SparseCandidateAfter,
			}, nil, nil, retrievalapp.BuildDebugTraceThresholds(),
		)
		trace = &fallback
	}
	if trace.RequestID == "" {
		trace.RequestID = logEntry.RequestID
	}
	if trace.CreatedAt.IsZero() {
		trace.CreatedAt = logEntry.CreatedAt
	}

	return trace, nil
}
