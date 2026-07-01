package evaluation

import (
	"strings"
	"testing"
)

// TestDefaultGateThresholds 验证默认阈值保持稳定，避免阈值漂移导致发布门禁失真。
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
	// 默认情况下，这些条件阈值应为 0，对应检查项不应被加入 gate。
	if thresholds.MaxP95LatencyRegressionMS != 0 {
		t.Fatalf("MaxP95LatencyRegressionMS = %.4f, want 0", thresholds.MaxP95LatencyRegressionMS)
	}
	if thresholds.MaxIngestP95RegressionMS != 0 {
		t.Fatalf("MaxIngestP95RegressionMS = %.4f, want 0", thresholds.MaxIngestP95RegressionMS)
	}
}

// TestEvaluateGatePassesWhenAllChecksMet 验证所有指标满足阈值时门禁通过。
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
	if result.Error() != nil {
		t.Fatalf("passed gate should return nil error, got %v", result.Error())
	}
	// 默认阈值下应包含 12 个基础检查项（不含条件触发项）。
	if len(result.Checks) != 12 {
		t.Fatalf("expected 12 base checks, got %d", len(result.Checks))
	}
}

// TestEvaluateGateFailsOnRecallDelta 验证召回率未达阈值时门禁失败并定位到对应检查项。
func TestEvaluateGateFailsOnRecallDelta(t *testing.T) {
	comparison := ComparisonSummary{
		RecallDelta:          0.05,
		P95LatencyDeltaRatio: 0.10,
	}
	thresholds := DefaultGateThresholds() // MinRecallDelta=0.08
	result := EvaluateGate(comparison, thresholds)
	if result.Passed {
		t.Fatalf("expected gate to fail on recall delta")
	}
	err := result.Error()
	if err == nil {
		t.Fatalf("expected non-nil error")
	}
	if !strings.Contains(err.Error(), "recall_at_k_delta") {
		t.Fatalf("expected error to reference recall_at_k_delta, got %v", err)
	}
}

// TestEvaluateGateFailsOnLatencyRegressionRatio 验证 P95 延迟回归比例超阈值时失败。
func TestEvaluateGateFailsOnLatencyRegressionRatio(t *testing.T) {
	comparison := ComparisonSummary{
		RecallDelta:          0.10,
		P95LatencyDeltaRatio: 0.30, // 超过默认 0.20
	}
	result := EvaluateGate(comparison, DefaultGateThresholds())
	if result.Passed {
		t.Fatalf("expected gate to fail on p95 latency regression ratio")
	}
	if !strings.Contains(result.Error().Error(), "p95_latency_regression_ratio") {
		t.Fatalf("expected error to reference p95_latency_regression_ratio, got %v", result.Error())
	}
}

// TestEvaluateGateFailsOnRefusalFalsePositive 验证拒识假阳性率超阈值时失败。
func TestEvaluateGateFailsOnRefusalFalsePositive(t *testing.T) {
	comparison := ComparisonSummary{
		RecallDelta:              0.10,
		P95LatencyDeltaRatio:     0.10,
		RefusalFalsePositiveRate: 0.10, // 超过默认 0.05
	}
	result := EvaluateGate(comparison, DefaultGateThresholds())
	if result.Passed {
		t.Fatalf("expected gate to fail on refusal false positive rate")
	}
	if !strings.Contains(result.Error().Error(), "refusal_false_positive_rate") {
		t.Fatalf("expected error to reference refusal_false_positive_rate, got %v", result.Error())
	}
}

// TestEvaluateGateConditionalRewriteCheck 验证 CandidateModelRewrite 触发 rewrite_gain_delta 检查。
func TestEvaluateGateConditionalRewriteCheck(t *testing.T) {
	// 候选策略启用了模型改写，应触发 rewrite 检查；负增益应导致失败。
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

	// MinRewriteGainDelta > 0 也应触发 rewrite 检查，即使候选未启用模型改写。
	t.Run("positive_threshold_triggers_check", func(t *testing.T) {
		comparison := ComparisonSummary{
			RecallDelta:          0.10,
			P95LatencyDeltaRatio: 0.10,
			RewriteGainDelta:     0.02,
		}
		thresholds := DefaultGateThresholds()
		thresholds.MinRewriteGainDelta = 0.01
		result := EvaluateGate(comparison, thresholds)
		if !result.Passed {
			t.Fatalf("expected gate to pass when rewrite gain meets threshold")
		}
		foundRewriteCheck := false
		for _, check := range result.Checks {
			if check.Name == "rewrite_gain_delta" {
				foundRewriteCheck = true
			}
		}
		if !foundRewriteCheck {
			t.Fatalf("expected rewrite_gain_delta check when MinRewriteGainDelta > 0")
		}
	})
}

// TestEvaluateGateConditionalMsBasedChecks 验证基于绝对值（>0）触发的条件检查项。
func TestEvaluateGateConditionalMsBasedChecks(t *testing.T) {
	// 当所有条件阈值 > 0 时，检查项数量应增加；任一超限即失败。
	t.Run("all_conditional_thresholds_enabled", func(t *testing.T) {
		comparison := ComparisonSummary{
			RecallDelta:              0.10,
			P95LatencyDeltaRatio:     0.10,
			P95LatencyDeltaMS:        50,
			IngestP95DeltaRatio:      0.10,
			IngestP95DeltaMS:         30,
			AvgEmbeddingLengthDelta:  10,
			P95EmbeddingLengthDelta:  20,
			AvgChunksPerDocDelta:     1,
			P95ChunksPerDocDelta:     2,
			RefusalFalsePositiveRate: 0.01,
		}
		thresholds := GateThresholds{
			MinRecallDelta:               0.08,
			MaxP95LatencyRegressionRatio: 0.20,
			MaxP95LatencyRegressionMS:    100,
			MaxIngestP95RegressionRatio:  0.20,
			MaxIngestP95RegressionMS:     100,
			MaxAvgEmbeddingLengthDelta:   50,
			MaxP95EmbeddingLengthDelta:   50,
			MaxAvgChunksPerDocDelta:      5,
			MaxP95ChunksPerDocDelta:      5,
			MaxRefusalFalsePositiveRate:  0.05,
		}
		result := EvaluateGate(comparison, thresholds)
		if !result.Passed {
			t.Fatalf("expected gate to pass, got: %v", result.Error())
		}
		// 12 基础 + 7 条件（rewrite 未触发：CandidateModelRewrite=false 且 MinRewriteGainDelta=0）= 19
		if len(result.Checks) != 19 {
			t.Fatalf("expected 19 checks (12 base + 7 conditional), got %d", len(result.Checks))
		}
	})

	// P95 延迟回归毫秒数超限应失败。
	t.Run("p95_latency_ms_regression_fails", func(t *testing.T) {
		comparison := ComparisonSummary{
			RecallDelta:          0.10,
			P95LatencyDeltaRatio: 0.10,
			P95LatencyDeltaMS:    150,
		}
		thresholds := DefaultGateThresholds()
		thresholds.MaxP95LatencyRegressionMS = 100
		result := EvaluateGate(comparison, thresholds)
		if result.Passed {
			t.Fatalf("expected gate to fail on p95 latency ms regression")
		}
		if !strings.Contains(result.Error().Error(), "p95_latency_regression_ms") {
			t.Fatalf("expected error to reference p95_latency_regression_ms, got %v", result.Error())
		}
	})

	// Ingest P95 回归比例超限应失败。
	t.Run("ingest_p95_ratio_regression_fails", func(t *testing.T) {
		comparison := ComparisonSummary{
			RecallDelta:         0.10,
			IngestP95DeltaRatio: 0.30,
		}
		thresholds := DefaultGateThresholds()
		thresholds.MaxIngestP95RegressionRatio = 0.20
		result := EvaluateGate(comparison, thresholds)
		if result.Passed {
			t.Fatalf("expected gate to fail on ingest p95 ratio regression")
		}
		if !strings.Contains(result.Error().Error(), "ingest_p95_regression_ratio") {
			t.Fatalf("expected error to reference ingest_p95_regression_ratio, got %v", result.Error())
		}
	})

	// 平均嵌入文本长度增长超限应失败。
	t.Run("avg_embedding_length_delta_fails", func(t *testing.T) {
		comparison := ComparisonSummary{
			RecallDelta:             0.10,
			AvgEmbeddingLengthDelta: 60,
		}
		thresholds := DefaultGateThresholds()
		thresholds.MaxAvgEmbeddingLengthDelta = 50
		result := EvaluateGate(comparison, thresholds)
		if result.Passed {
			t.Fatalf("expected gate to fail on avg embedding length delta")
		}
		if !strings.Contains(result.Error().Error(), "avg_embedding_text_length_delta") {
			t.Fatalf("expected error to reference avg_embedding_text_length_delta, got %v", result.Error())
		}
	})

	// P95 切片数增长超限应失败。
	t.Run("p95_chunks_per_doc_delta_fails", func(t *testing.T) {
		comparison := ComparisonSummary{
			RecallDelta:           0.10,
			P95ChunksPerDocDelta:  6,
		}
		thresholds := DefaultGateThresholds()
		thresholds.MaxP95ChunksPerDocDelta = 5
		result := EvaluateGate(comparison, thresholds)
		if result.Passed {
			t.Fatalf("expected gate to fail on p95 chunks per doc delta")
		}
		if !strings.Contains(result.Error().Error(), "p95_chunks_per_document_delta") {
			t.Fatalf("expected error to reference p95_chunks_per_document_delta, got %v", result.Error())
		}
	})
}

// TestGateResultErrorOnPassedGate 验证通过的门禁返回 nil error。
func TestGateResultErrorOnPassedGate(t *testing.T) {
	result := GateResult{Passed: true, Checks: []GateCheck{{Name: "x", Passed: true}}}
	if err := result.Error(); err != nil {
		t.Fatalf("passed gate should return nil error, got %v", err)
	}
}

// TestEvaluateGateBoundaryEquality 验证阈值边界相等时视为通过（>= / <= 语义）。
func TestEvaluateGateBoundaryEquality(t *testing.T) {
	comparison := ComparisonSummary{
		RecallDelta:              0.08, // 恰好等于 MinRecallDelta
		P95LatencyDeltaRatio:     0.20, // 恰好等于 MaxP95LatencyRegressionRatio
		RefusalFalsePositiveRate: 0.05, // 恰好等于 MaxRefusalFalsePositiveRate
	}
	result := EvaluateGate(comparison, DefaultGateThresholds())
	if !result.Passed {
		t.Fatalf("expected gate to pass at boundary equality (>= / <= semantics), got: %v", result.Error())
	}
}
