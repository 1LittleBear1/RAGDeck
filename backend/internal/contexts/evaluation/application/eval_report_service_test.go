package application

import (
	"testing"
	"time"

	"interview-agents/internal/contexts/evaluation/domain"
)

func TestClassifyFailureReasonsKeepsAllMatchedReasons(t *testing.T) {
	baseline := domain.QueryMetrics{RecallAtK: 1, MRR: 1, NDCG: 1, CitationAccuracy: 1, Latency: 10 * time.Millisecond}
	candidate := domain.QueryMetrics{RecallAtK: .5, MRR: .6, NDCG: .7, CitationAccuracy: .8, Latency: 20 * time.Millisecond}
	reasons := classifyFailureReasons(&domain.Report{Gate: domain.GateResult{Passed: false}}, baseline, candidate)
	if len(reasons) != 6 {
		t.Fatalf("expected all six reasons, got %v", reasons)
	}
	if reasons[0] != "recall_miss" || reasons[5] != "gate_failed" {
		t.Fatalf("unexpected stable reason order: %v", reasons)
	}
}
