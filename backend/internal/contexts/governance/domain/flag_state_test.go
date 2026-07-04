package domain

import "testing"

func TestManagedFeatureFlags(t *testing.T) {
	flags := ManagedFeatureFlags()
	if len(flags) != 7 {
		t.Fatalf("expected 7 managed flags, got %d", len(flags))
	}
	if !IsManagedFeatureFlag(FlagStrategicTopK) {
		t.Fatal("expected FlagStrategicTopK to be managed")
	}
	if IsManagedFeatureFlag("RAG_UNKNOWN_FLAG") {
		t.Fatal("unexpected unknown flag managed")
	}
}

func TestRollbackOrder(t *testing.T) {
	order := RollbackOrder()
	if len(order) != 7 {
		t.Fatalf("expected 7 rollback entries, got %d", len(order))
	}
	if order[0] != FlagModelAssistedRewrite {
		t.Fatalf("expected first rollback entry to be model rewrite, got %s", order[0])
	}
}

func TestStrategyStatuses(t *testing.T) {
	if !IsStrategyStatus(FlagStatusEnabled) {
		t.Fatal("expected enabled to be valid status")
	}
	if IsStrategyStatus("unknown") {
		t.Fatal("unexpected unknown status valid")
	}
}

func TestIsHighRiskFlag(t *testing.T) {
	if !IsHighRiskFlag(FlagModelAssistedRewrite) {
		t.Fatal("expected model assisted rewrite to be high risk")
	}
	if IsHighRiskFlag(FlagDomainTerms) {
		t.Fatal("expected domain terms to not be high risk")
	}
}

func TestCanEnableDirectly(t *testing.T) {
	// 高风险标志从禁用切换到启用，必须经过 shadow 或 canary
	current := FlagState{FlagKey: FlagModelAssistedRewrite, Enabled: false}
	if CanEnableDirectly(current, true, FlagStatusEnabled) {
		t.Fatal("expected high-risk flag cannot be enabled directly")
	}
	if !CanEnableDirectly(current, true, FlagStatusShadow) {
		t.Fatal("expected high-risk flag can be enabled via shadow")
	}
	if !CanEnableDirectly(current, true, FlagStatusCanary) {
		t.Fatal("expected high-risk flag can be enabled via canary")
	}

	// 非高风险标志可以直接启用
	lowRisk := FlagState{FlagKey: FlagDomainTerms, Enabled: false}
	if !CanEnableDirectly(lowRisk, true, FlagStatusEnabled) {
		t.Fatal("expected low-risk flag can be enabled directly")
	}

	// 已启用的标志不限制
	enabled := FlagState{FlagKey: FlagModelAssistedRewrite, Enabled: true}
	if !CanEnableDirectly(enabled, true, FlagStatusEnabled) {
		t.Fatal("expected already enabled flag can stay enabled")
	}
}

func TestValidateFlagUpdate(t *testing.T) {
	if err := ValidateFlagUpdate(FlagStrategicTopK, FlagStatusEnabled, "reason", 50); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := ValidateFlagUpdate("RAG_UNKNOWN", FlagStatusEnabled, "reason", 50); err == nil {
		t.Fatal("expected error for unknown flag")
	}
	if err := ValidateFlagUpdate(FlagStrategicTopK, FlagStatusEnabled, "", 50); err == nil {
		t.Fatal("expected error for empty reason")
	}
	if err := ValidateFlagUpdate(FlagStrategicTopK, FlagStatusEnabled, "reason", 150); err == nil {
		t.Fatal("expected error for invalid rollout percentage")
	}
	if err := ValidateFlagUpdate(FlagStrategicTopK, "unknown", "reason", 50); err == nil {
		t.Fatal("expected error for invalid status")
	}
}

func TestComputeDisableRollback(t *testing.T) {
	current := FlagState{
		FlagKey:           FlagStrategicTopK,
		Enabled:           true,
		Status:            FlagStatusEnabled,
		RolloutPercentage: 100,
	}
	next := ComputeDisableRollback(current)
	if next.Enabled {
		t.Fatal("expected disabled after rollback")
	}
	if next.Status != FlagStatusDisabled {
		t.Fatalf("expected status disabled, got %s", next.Status)
	}
	if next.RolloutPercentage != 0 {
		t.Fatalf("expected rollout 0, got %d", next.RolloutPercentage)
	}
}

func TestResolveRollbackTargets(t *testing.T) {
	// 空列表返回完整回滚顺序
	targets, err := ResolveRollbackTargets(nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(targets) != 7 {
		t.Fatalf("expected 7 targets, got %d", len(targets))
	}

	// 指定子集按回滚顺序返回
	targets, err = ResolveRollbackTargets([]string{FlagStrategicTopK, FlagModelAssistedRewrite})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(targets) != 2 {
		t.Fatalf("expected 2 targets, got %d", len(targets))
	}
	// model assisted rewrite 应排在 strategic topk 之前
	if targets[0] != FlagModelAssistedRewrite || targets[1] != FlagStrategicTopK {
		t.Fatalf("unexpected order: %v", targets)
	}

	// 未知标志应报错
	_, err = ResolveRollbackTargets([]string{"RAG_UNKNOWN"})
	if err == nil {
		t.Fatal("expected error for unknown flag")
	}
}
