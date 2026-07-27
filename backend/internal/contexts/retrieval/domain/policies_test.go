package domain

import "testing"

func TestEvidenceGateResult_Refused(t *testing.T) {
	tests := []struct {
		name     string
		result   EvidenceGateResult
		expected bool
	}{
		{name: "refused", result: EvidenceGateResult{Result: EvidenceGateResultRefused}, expected: true},
		{name: "pass", result: EvidenceGateResult{Result: EvidenceGateResultPass}, expected: false},
		{name: "disabled", result: EvidenceGateResult{Result: EvidenceGateResultDisabled}, expected: false},
		{name: "degraded_pass", result: EvidenceGateResult{Result: EvidenceGateResultDegradedPass}, expected: false},
		{name: "case_insensitive", result: EvidenceGateResult{Result: "REFUSED"}, expected: true},
		{name: "with_spaces", result: EvidenceGateResult{Result: "  refused  "}, expected: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.result.Refused(); got != tt.expected {
				t.Errorf("Refused() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestRetrieveOutcome_IsRefused(t *testing.T) {
	tests := []struct {
		name     string
		outcome  RetrieveOutcome
		expected bool
	}{
		{
			name:     "refused by evidence gate",
			outcome:  RetrieveOutcome{EvidenceGate: EvidenceGateResult{Result: EvidenceGateResultRefused}},
			expected: true,
		},
		{
			name:     "passed evidence gate",
			outcome:  RetrieveOutcome{EvidenceGate: EvidenceGateResult{Result: EvidenceGateResultPass}},
			expected: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.outcome.IsRefused(); got != tt.expected {
				t.Errorf("IsRefused() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestRetrieveMetrics_WithSearchLatency(t *testing.T) {
	m := NewRetrieveMetrics().WithSearchLatency(10, 20, 5)
	if m.EmbeddingMs != 10 || m.SearchMs != 20 || m.PostprocessMs != 5 {
		t.Errorf("latency metrics not set correctly: %+v", m)
	}
}

func TestRetrieveMetrics_WithHits(t *testing.T) {
	m := NewRetrieveMetrics().WithHits(100, 60, 40)
	if m.HitCount != 100 || m.DenseHits != 60 || m.SparseHits != 40 {
		t.Errorf("hit metrics not set correctly: %+v", m)
	}
}

func TestRetrieveMetrics_WithCache(t *testing.T) {
	m := NewRetrieveMetrics().WithCache(true, true, 5)
	if !m.SemanticCacheEnabled || !m.SemanticCacheHit || m.SemanticCacheLookupMs != 5 {
		t.Errorf("cache metrics not set correctly: %+v", m)
	}
}
