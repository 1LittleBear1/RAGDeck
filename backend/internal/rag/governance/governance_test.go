package governance

import "testing"

// TestFeatureFlagKeys 验证 re-export 的 phase4 功能开关常量与函数。
// 补偿队列测试已迁移至 infrastructure/compensation_queue_test.go（Wave 2b）。
func TestFeatureFlagKeys(t *testing.T) {
	keys := FeatureFlagKeys()
	if len(keys) != 5 {
		t.Fatalf("FeatureFlagKeys len = %d, want 5", len(keys))
	}
	if !IsFeatureFlag(FlagAuditCenter) {
		t.Fatal("expected FlagAuditCenter to be managed")
	}
	if IsFeatureFlag("RAG_UNKNOWN_PHASE4_FLAG") {
		t.Fatal("unexpected unknown phase4 flag")
	}
}

func TestMetricKeys(t *testing.T) {
	keys := MetricKeys()
	if len(keys) != 7 {
		t.Fatalf("MetricKeys len = %d, want 7", len(keys))
	}
	if keys[0] != MetricQualityScore {
		t.Fatalf("MetricKeys[0] = %q, want %q", keys[0], MetricQualityScore)
	}
}
