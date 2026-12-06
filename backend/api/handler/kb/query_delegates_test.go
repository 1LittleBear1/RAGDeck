package kb

import (
	"time"

	obs "interview-agents/internal/contexts/governance/application/observability"
	access "interview-agents/internal/contexts/kb/application/access"
	retrievalapp "interview-agents/internal/contexts/retrieval/application"
	online "interview-agents/internal/contexts/retrieval/application/online"
	record "interview-agents/internal/contexts/retrieval/infrastructure/record"
	"interview-agents/internal/model"
)

var buildDebugTraceLogInput = retrievalapp.BuildDebugTraceLogInput
var buildDebugTraceThresholds = retrievalapp.BuildDebugTraceThresholds

type source = online.Source

var resolveRetrieveItemScore = online.ResolveRetrieveItemScore
var computeSnippetOffset = online.ComputeSnippetOffset
var buildRetrieveCostTrace = online.BuildRetrieveCostTrace
var classifyRetrieveResultStatus = online.ClassifyRetrieveResultStatus
var formatKBIDs = online.FormatKBIDs
var sortRetrieveDocsByDisplayScore = online.SortRetrieveDocsByDisplayScore
var isKnowledgeBaseAccessibleToActor = access.IsKnowledgeBaseAccessibleToActor
var retrieveLogPersistTimeout = record.DefaultLogTimeout

func persistRetrieveLog(entry *model.KBRetrieveLog) {
	record.PersistRetrieveLog(entry, retrieveLogPersistTimeout)
}

const semanticCacheLatencyGuardThresholdMs = obs.CacheLatencyGuardThresholdMs

func evaluateSemanticCacheGate(now time.Time, logs []*model.KBRetrieveLog, err error) obs.SemanticCacheGateResponse {
	return reportService().Evaluate(now, logs, err)
}
