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
	if len(result.Checks) != 11 {
		t.Fatalf("expected 11 base checks after citation alias deduplication, got %d", len(result.Checks))
	}
}

func TestEvaluateGateSkipsOptionalMetricWithoutApplicableSamples(t *testing.T) {
	comparison := ComparisonSummary{
		RecallDelta:          0.10,
		P95LatencyDeltaRatio: 0.10,
		Applicability: map[string]MetricApplicability{
			"recall_at_k":               {ApplicableCount: 2, TotalCount: 2},
			"mrr":                       {ApplicableCount: 2, TotalCount: 2},
			"ndcg":                      {ApplicableCount: 2, TotalCount: 2},
			"citation_target_precision": {ApplicableCount: 0, TotalCount: 2},
			"citation_target_recall":    {ApplicableCount: 0, TotalCount: 2},
			"p95_latency_ms":            {ApplicableCount: 2, TotalCount: 2},
		},
	}
	result := EvaluateGate(comparison, DefaultGateThresholds())
	if !result.Passed {
		t.Fatalf("optional citation checks should be skipped: %v", result.Error())
	}
	for _, check := range result.Checks {
		if check.Name == "citation_recall_delta" && check.Status != "skipped" {
			t.Fatalf("citation recall status = %q, want skipped", check.Status)
		}
	}
}

func TestEvaluateGateFailsWhenRequiredMetricHasNoApplicableSamples(t *testing.T) {
	comparison := ComparisonSummary{Applicability: map[string]MetricApplicability{
		"recall_at_k": {ApplicableCount: 0, TotalCount: 2},
	}}
	result := EvaluateGate(comparison, DefaultGateThresholds())
	if result.Passed {
		t.Fatal("required recall metric without applicable samples must fail")
	}
	if result.Checks[0].Status != "failed" {
		t.Fatalf("recall status = %q, want failed", result.Checks[0].Status)
	}
}

func TestEvaluateGateRejectsConflictingCitationCompatibilityThresholds(t *testing.T) {
	thresholds := DefaultGateThresholds()
	thresholds.MinCitationAccuracyDelta = 0.01
	thresholds.MinCitationRecallDelta = 0.02
	result := EvaluateGate(ComparisonSummary{RecallDelta: 0.10}, thresholds)
	if result.Passed {
		t.Fatal("conflicting citation thresholds must fail")
	}
	found := false
	for _, check := range result.Checks {
		if check.Name == "citation_threshold_conflict" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected citation_threshold_conflict check")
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
