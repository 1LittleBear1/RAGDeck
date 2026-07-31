package application

import (
	"testing"

	"interview-agents/internal/contexts/retrieval/domain"
)

// 语义缓存命中时必须保存可诊断的 Trace：本次没有执行召回与重排，
// 因此不应产生 contract gaps，也不能声明链路降级。
func TestBuildSemanticCacheDebugTraceKeepsTraceAvailable(t *testing.T) {
	items := []DebugDocument{
		{ChunkID: "chunk-1", DocumentID: 7, FileName: "kb.md", Score: 0.82, Route: "dense"},
		{ChunkID: "chunk-2", DocumentID: 7, FileName: "kb.md", Score: 0.71, Route: "dense"},
	}
	debugTrace := BuildSemanticCacheDebugTrace(SemanticCacheTraceInput{
		Query:       "试用期员工如何审批？",
		Items:       items,
		EmbeddingMs: 4,
		LookupMs:    9,
	})
	if debugTrace == nil {
		t.Fatal("debugTrace = nil, want non-nil")
	}
	if debugTrace.Degradation.Enabled {
		t.Fatal("semantic cache hit must not be reported as degradation")
	}
	if len(debugTrace.Rerank.Before) != 0 || len(debugTrace.Rerank.After) != 0 {
		t.Fatal("semantic cache hit must not fabricate rerank rankings")
	}

	trace := BuildDebugTraceResponse(
		DebugTraceLogInput{RequestID: "req-cache-hit", Query: "试用期员工如何审批？", KBIDs: "9"},
		SearchMetrics{OriginalQuery: "试用期员工如何审批？", CandidateTopK: 5, FinalTopK: len(items)},
		items,
		debugTrace,
		DebugTraceThresholds{},
	)
	if !trace.DebugAvailable {
		t.Fatal("DebugAvailable = false, want true for semantic cache hit")
	}
	if len(trace.ContractGaps) != 0 {
		t.Fatalf("ContractGaps = %#v, want empty", trace.ContractGaps)
	}
	if trace.Degradation.Enabled {
		t.Fatalf("Degradation = %+v, want disabled", trace.Degradation)
	}
	if len(trace.RouteHits) != 1 || trace.RouteHits[0].Route != "semantic_cache" {
		t.Fatalf("RouteHits = %#v", trace.RouteHits)
	}
}

// 缓存命中 Trace 交给领域诊断后必须是 healthy，不得出现伪造的 PIPELINE_DEGRADED。
func TestSemanticCacheTraceDiagnosesHealthy(t *testing.T) {
	items := []DebugDocument{
		{ChunkID: "chunk-1", DocumentID: 7, FileName: "kb.md", Score: 0.82},
		{ChunkID: "chunk-2", DocumentID: 7, FileName: "kb.md", Score: 0.71},
	}
	trace := BuildDebugTraceResponse(
		DebugTraceLogInput{RequestID: "req-cache-hit", Query: "问题", KBIDs: "9"},
		SearchMetrics{OriginalQuery: "问题", CandidateTopK: len(items), FinalTopK: len(items)},
		items,
		BuildSemanticCacheDebugTrace(SemanticCacheTraceInput{Query: "问题", Items: items, LookupMs: 5}),
		DebugTraceThresholds{},
	)

	snapshot := buildTraceSnapshot("req-cache-hit", &domain.TraceRecord{FinalCount: len(items)}, &trace)
	diagnosis := domain.DiagnoseRetrieval(snapshot)

	if diagnosis.Status != domain.DiagnosisStatusHealthy {
		t.Fatalf("status = %s findings = %+v, want healthy", diagnosis.Status, diagnosis.Findings)
	}
}
