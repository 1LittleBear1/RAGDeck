package infrastructure

import "testing"

// TestReleaseStoreRuntimeOverride 验证有状态覆盖存储的设置、读取与清除。
func TestReleaseStoreRuntimeOverride(t *testing.T) {
	ClearRuntimeOverride()
	defer ClearRuntimeOverride()

	o := SetRuntimeOverride("phase1", "test", 1)
	if !o.Active || o.Stage != "phase1" || o.Reason != "test" || o.UpdatedBy != 1 {
		t.Fatalf("unexpected override: %+v", o)
	}

	got := GetRuntimeOverride()
	if !got.Active || got.Stage != "phase1" {
		t.Fatalf("expected active phase1 override, got %+v", got)
	}

	ClearRuntimeOverride()
	got = GetRuntimeOverride()
	if got.Active {
		t.Fatal("expected inactive override after clear")
	}
}

// TestReleaseStoreNormalizeStage 验证 SetRuntimeOverride 对 stage 的归一化。
func TestReleaseStoreNormalizeStage(t *testing.T) {
	ClearRuntimeOverride()
	defer ClearRuntimeOverride()

	o := SetRuntimeOverride("FULL", "normalize_check", 2)
	if o.Stage != "full" {
		t.Fatalf("expected stage normalized to full, got %q", o.Stage)
	}

	o = SetRuntimeOverride("canary", "normalize_check", 2)
	if o.Stage != "small_flow" {
		t.Fatalf("expected stage normalized to small_flow, got %q", o.Stage)
	}
}
