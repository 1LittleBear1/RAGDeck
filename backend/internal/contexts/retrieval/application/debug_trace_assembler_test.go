package application

import (
	"testing"
	"time"

	"interview-agents/internal/contexts/retrieval/domain"
)

func TestBuildDebugTraceResponseFallback(t *testing.T) {
	logInput := DebugTraceLogInput{
		RequestID:     "req-fallback",
		Query:         "fallback query",
		FinalQuery:    "fallback final",
		KBIDs:         "1,2",
	}
	metrics := SearchMetrics{
		OriginalQuery:       "fallback query",
		FinalQuery:          "fallback final",
		DenseHits:           6,
		SparseHits:          4,
		DenseParticipation:  2,
		SparseParticipation: 1,
		SparseCandidateBefore: 9,
		SparseCandidateAfter:  4,
	}

	trace := BuildDebugTraceResponse(logInput, metrics, nil, nil, DebugTraceThresholds{})
	if trace.DebugAvailable {
		t.Fatal("DebugAvailable = true, want false")
	}
	if len(trace.ContractGaps) == 0 {
		t.Fatal("ContractGaps should not be empty for fallback")
	}
	// 缺少完整 Debug Trace 只标记诊断信息不完整，不得声明真实链路降级。
	if trace.Degradation.Enabled {
		t.Fatalf("Degradation.Enabled = true, want false: %+v", trace.Degradation)
	}
	if trace.Degradation.Reason != domain.LegacyDebugTraceMissingReason ||
		trace.Degradation.ErrorCode != "debug_trace_unavailable" {
		t.Fatalf("Degradation = %+v", trace.Degradation)
	}
	if len(trace.RouteHits) != 2 {
		t.Fatalf("RouteHits len = %d, want 2", len(trace.RouteHits))
	}
	if trace.RouteHits[0].HitsCount != 6 {
		t.Fatalf("dense hits = %d, want 6", trace.RouteHits[0].HitsCount)
	}
}

func TestBuildDebugTraceResponseWithDebugTrace(t *testing.T) {
	logInput := DebugTraceLogInput{
		RequestID:         "req-1",
		Query:             "java lock",
		FinalQuery:        "java lock",
		KBIDs:             "1,2",
		RewriteGainBucket: "route_gain_candidate",
	}
	metrics := SearchMetrics{
		OriginalQuery:    "java lock",
		CandidateTopK:    10,
		FinalTopK:        4,
		CitationSupported: true,
	}
	debugTrace := &DebugTrace{
		RouteHits: []RouteDebugHit{
			{Route: "dense", HitsCount: 5, ParticipationCount: 3, PrimaryCount: 2, Contribution: 2},
		},
	}

	trace := BuildDebugTraceResponse(logInput, metrics, nil, debugTrace, DebugTraceThresholds{})
	if !trace.DebugAvailable {
		t.Fatal("DebugAvailable = false, want true")
	}
	if len(trace.KBIDs) != 2 || trace.KBIDs[0] != 1 || trace.KBIDs[1] != 2 {
		t.Fatalf("KBIDs = %#v, want [1 2]", trace.KBIDs)
	}
	if len(trace.RouteHits) != 1 {
		t.Fatalf("RouteHits len = %d, want 1", len(trace.RouteHits))
	}
	if trace.RouteHits[0].HitsCount != 5 {
		t.Fatalf("RouteHits[0].HitsCount = %d, want 5", trace.RouteHits[0].HitsCount)
	}
}

func TestEncodeAndDecodeDebugTraceResponse(t *testing.T) {
	original := DebugTraceResponse{
		RequestID:      "req-roundtrip",
		DebugAvailable: true,
		CreatedAt:      time.Date(2026, 7, 9, 12, 0, 0, 0, time.UTC),
	}

	encoded := EncodeDebugTraceResponse(original)
	if encoded == "" {
		t.Fatal("encoded string should not be empty")
	}

	decoded, err := DecodeDebugTraceResponse(encoded)
	if err != nil {
		t.Fatalf("decode error = %v", err)
	}
	if decoded == nil {
		t.Fatal("decoded trace should not be nil")
	}
	if decoded.RequestID != "req-roundtrip" {
		t.Fatalf("RequestID = %q, want req-roundtrip", decoded.RequestID)
	}
	if !decoded.DebugAvailable {
		t.Fatal("DebugAvailable = false, want true")
	}
}

func TestDecodeDebugTraceResponseEmptyString(t *testing.T) {
	result, err := DecodeDebugTraceResponse("")
	if err != nil {
		t.Fatalf("error = %v", err)
	}
	if result != nil {
		t.Fatal("expected nil for empty string")
	}
}
