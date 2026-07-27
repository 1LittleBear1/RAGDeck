package domain

import (
	"strings"
	"testing"
)

func TestDefaultGateThresholds(t *testing.T) {
	thresholds := DefaultGateThresholds()
	if thresholds.MinRecallDelta != 0.08 {
		t.Fatalf("MinRecallDelta = %.4f, want 0.08", thresholds.MinRecallDelta)
	}
	if thresholds.MaxP95LatencyRegressionRatio != 0.20 {
		t.Fatalf("MaxP95LatencyRegressionRatio = %.4f, want 0.20", thresholds.MaxP95LatencyRegressionRatio)
	}
	if thresholds.MaxRefusalFalsePositiveRate != 0.05 {
		t.Fatalf("MaxRefusalFalsePositiveRate = %.4f, want 0.05", thresholds.MaxRefusalFalsePositiveRate)
	}
}

func TestEvaluateGatePassesWhenAllChecksMet(t *testing.T) {
	comparison := ComparisonSummary{
		RecallDelta:               0.10,
		MRRDelta:                  0.01,
		NDCGDelta:                 0.01,
		CitationAccuracyDelta:     0.01,
		CitationPrecisionDelta:    0.01,
		CitationRecallDelta:       0.01,
		ContextualRecallGainDelta: 0.01,
		ChunkPurityDelta:          0.01,
		ChunkSelfContainedDelta:   0.01,
		ParentFillGainDelta:       0.01,
		P95LatencyDeltaRatio:      0.10,
		RefusalFalsePositiveRate:  0.02,
	}
	result := EvaluateGate(comparison, DefaultGateThresholds())
	if !result.Passed {
		t.Fatalf("expected gate to pass, but failed: %v", result.Error())
	}
	if len(result.Checks) != 12 {
		t.Fatalf("expected 12 base checks, got %d", len(result.Checks))
	}
}

func TestEvaluateGateFailsOnRecallDelta(t *testing.T) {
	comparison := ComparisonSummary{
		RecallDelta:          0.05,
		P95LatencyDeltaRatio: 0.10,
	}
	result := EvaluateGate(comparison, DefaultGateThresholds())
	if result.Passed {
		t.Fatalf("expected gate to fail on recall delta")
	}
	if !strings.Contains(result.Error().Error(), "recall_at_k_delta") {
		t.Fatalf("expected error to reference recall_at_k_delta, got %v", result.Error())
	}
}

func TestEvaluateGateConditionalRewriteCheck(t *testing.T) {
	t.Run("candidate_model_rewrite_triggers_check_and_fails_on_negative_gain", func(t *testing.T) {
		comparison := ComparisonSummary{
			RecallDelta:           0.10,
			P95LatencyDeltaRatio:  0.10,
			CandidateModelRewrite: true,
			RewriteGainDelta:      -0.05,
		}
		result := EvaluateGate(comparison, DefaultGateThresholds())
		if result.Passed {
			t.Fatalf("expected gate to fail on negative rewrite gain")
		}
		foundRewriteCheck := false
		for _, check := range result.Checks {
			if check.Name == "rewrite_gain_delta" {
				foundRewriteCheck = true
				if check.Passed {
					t.Fatalf("rewrite_gain_delta should fail for negative gain")
				}
			}
		}
		if !foundRewriteCheck {
			t.Fatalf("expected rewrite_gain_delta check to be present when CandidateModelRewrite=true")
		}
	})
}

func TestEvaluateGateBoundaryEquality(t *testing.T) {
	comparison := ComparisonSummary{
		RecallDelta:              0.08,
		P95LatencyDeltaRatio:     0.20,
		RefusalFalsePositiveRate: 0.05,
	}
	result := EvaluateGate(comparison, DefaultGateThresholds())
	if !result.Passed {
		t.Fatalf("expected gate to pass at boundary equality, got: %v", result.Error())
	}
}

func TestGateResultErrorOnPassedGate(t *testing.T) {
	result := GateResult{Passed: true, Checks: []GateCheck{{Name: "x", Passed: true}}}
	if err := result.Error(); err != nil {
		t.Fatalf("passed gate should return nil error, got %v", err)
	}
}
