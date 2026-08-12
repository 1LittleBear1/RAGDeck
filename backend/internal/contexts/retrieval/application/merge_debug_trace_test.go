package application

import "testing"

// 多知识库合并时不得丢弃 Debug Trace：路由命中、去重/过滤计数、真实降级与耗时都要合并。
func TestMergeDebugTracesAggregatesFacts(t *testing.T) {
	results := []*SearchResult{
		{
			Debug: &DebugTrace{
				RouteHits: []RouteDebugHit{{Route: "dense", HitsCount: 6}},
				Dedupe:    DedupeDebugInfo{BeforeCount: 6, AfterCount: 5},
				Filter:    FilterDebugInfo{BeforeCount: 5, AfterCount: 3, TruncateReason: "final_topk"},
				Fusion:    FusionDebugInfo{After: []DebugDocument{{ChunkID: "c1", Score: 0.9}}},
				Rerank:    RerankDebugInfo{Before: []DebugDocument{{ChunkID: "c1"}}, After: []DebugDocument{{ChunkID: "c1"}}},
				StageDurations: map[string]int64{"search_ms": 10, "dense_ms": 8},
			},
		},
		{
			Debug: &DebugTrace{
				RouteHits: []RouteDebugHit{{Route: "sparse", HitsCount: 4}},
				Dedupe:    DedupeDebugInfo{BeforeCount: 4, AfterCount: 4},
				Filter:    FilterDebugInfo{BeforeCount: 4, AfterCount: 2},
				Fusion:    FusionDebugInfo{After: []DebugDocument{{ChunkID: "c2", Score: 0.7}}},
				StageDurations: map[string]int64{"search_ms": 5},
			},
		},
	}

	merged := mergeDebugTraces(results)
	if merged == nil {
		t.Fatal("merged = nil, want non-nil")
	}
	if len(merged.RouteHits) != 2 {
		t.Fatalf("RouteHits = %#v, want 2 entries", merged.RouteHits)
	}
	if merged.Dedupe.BeforeCount != 10 || merged.Dedupe.AfterCount != 9 {
		t.Fatalf("Dedupe = %+v", merged.Dedupe)
	}
	if merged.Filter.BeforeCount != 9 || merged.Filter.AfterCount != 5 {
		t.Fatalf("Filter = %+v", merged.Filter)
	}
	if merged.Filter.TruncateReason != "final_topk" {
		t.Fatalf("TruncateReason = %q", merged.Filter.TruncateReason)
	}
	if len(merged.Fusion.After) != 2 {
		t.Fatalf("Fusion.After = %#v, want 2 candidates", merged.Fusion.After)
	}
	if merged.StageDurations["search_ms"] != 15 || merged.StageDurations["dense_ms"] != 8 {
		t.Fatalf("StageDurations = %#v", merged.StageDurations)
	}
	// 跨目标重排序后单目标排名失去意义，Rerank 前后必须留空，避免猜测 RERANK_DEMOTION。
	if len(merged.Rerank.Before) != 0 || len(merged.Rerank.After) != 0 {
		t.Fatalf("Rerank rankings must stay empty across targets: %+v", merged.Rerank)
	}
}

// 任一目标发生真实降级或 Reranker fallback 时，合并结果必须保留该事实。
func TestMergeDebugTracesKeepsRealDegradation(t *testing.T) {
	results := []*SearchResult{
		{Debug: &DebugTrace{RouteHits: []RouteDebugHit{{Route: "dense"}}}},
		{Debug: &DebugTrace{
			Rerank:      RerankDebugInfo{Fallback: true, Reason: "rerank_timeout"},
			Degradation: DegradationDebugInfo{Enabled: true, Reason: "sparse_route_unavailable"},
		}},
	}

	merged := mergeDebugTraces(results)
	if merged == nil {
		t.Fatal("merged = nil, want non-nil")
	}
	if !merged.Rerank.Fallback || merged.Rerank.Reason != "rerank_timeout" {
		t.Fatalf("Rerank = %+v", merged.Rerank)
	}
	if !merged.Degradation.Enabled || merged.Degradation.Reason != "sparse_route_unavailable" {
		t.Fatalf("Degradation = %+v", merged.Degradation)
	}
}

// 所有目标都没有 Debug Trace 时返回 nil，交给上层按 Trace 缺失处理，不得伪造空 Trace。
func TestMergeDebugTracesReturnsNilWhenAllMissing(t *testing.T) {
	if merged := mergeDebugTraces([]*SearchResult{{}, nil, {Debug: nil}}); merged != nil {
		t.Fatalf("merged = %+v, want nil", merged)
	}
	if merged := mergeDebugTraces(nil); merged != nil {
		t.Fatalf("merged = %+v, want nil", merged)
	}
}

// 合并结果必须能被诊断规则消费，且不产生伪造的 PIPELINE_DEGRADED。
func TestMergedDebugTraceProducesNoFakeDegradation(t *testing.T) {
	merged := mergeDebugTraces([]*SearchResult{
		{Debug: &DebugTrace{
			RouteHits:      []RouteDebugHit{{Route: "dense", HitsCount: 3}},
			Fusion:         FusionDebugInfo{After: []DebugDocument{{ChunkID: "c1", Score: 0.8}}},
			Filter:         FilterDebugInfo{BeforeCount: 3, AfterCount: 3},
			StageDurations: map[string]int64{"search_ms": 3},
		}},
	})
	trace := BuildDebugTraceResponse(
		DebugTraceLogInput{RequestID: "req-merged", Query: "问题", KBIDs: "9,10"},
		SearchMetrics{OriginalQuery: "问题", CandidateTopK: 1, FinalTopK: 1},
		nil,
		merged,
		DebugTraceThresholds{},
	)
	if !trace.DebugAvailable {
		t.Fatal("DebugAvailable = false, want true")
	}
	if trace.Degradation.Enabled {
		t.Fatalf("Degradation = %+v, want disabled", trace.Degradation)
	}
	if len(trace.ContractGaps) != 0 {
		t.Fatalf("ContractGaps = %#v, want empty", trace.ContractGaps)
	}
}
