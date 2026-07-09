package application

import (
	"context"
	"testing"

	"interview-agents/internal/config"
	"interview-agents/internal/contexts/governance/domain"
)

// noopReleaseOverridePort 空实现 ReleaseOverridePort，用于测试不依赖端口的 release 包装方法。
type noopReleaseOverridePort struct{}

func (noopReleaseOverridePort) GetOverride(ctx context.Context) (domain.ReleaseOverride, error) {
	return domain.ReleaseOverride{}, nil
}
func (noopReleaseOverridePort) SetOverride(ctx context.Context, stage, reason string, updatedBy uint) (domain.ReleaseOverride, error) {
	return domain.ReleaseOverride{}, nil
}
func (noopReleaseOverridePort) ClearOverride(ctx context.Context) error { return nil }

func newTestReleaseGovernanceService() *ReleaseGovernanceService {
	return NewReleaseGovernanceService(noopReleaseOverridePort{})
}

func TestReleaseGovernanceServiceDecide(t *testing.T) {
	svc := newTestReleaseGovernanceService()
	// phase2 不可用时强制 phase1
	decision := svc.Decide(context.Background(), config.RAGConfig{}, false, 100, "admin")
	if decision.UsePhase2 || decision.Strategy != ReleaseStrategyPhase1 {
		t.Fatalf("expected phase1 when phase2 unavailable, got %+v", decision)
	}
	// legacy flags（Release 未启用）时走 phase2 full
	decision = svc.Decide(context.Background(), config.RAGConfig{}, true, 100, "user")
	if !decision.UsePhase2 || decision.Stage != ReleaseStageFull {
		t.Fatalf("expected legacy phase2 full, got %+v", decision)
	}
}

func TestReleaseGovernanceServiceRuntimeOverride(t *testing.T) {
	svc := newTestReleaseGovernanceService()
	svc.ClearRuntimeOverride()
	defer svc.ClearRuntimeOverride()

	o := svc.SetRuntimeOverride(ReleaseStagePhase1, "test_reason", 7)
	if !o.Active || o.Stage != ReleaseStagePhase1 || o.Reason != "test_reason" || o.UpdatedBy != 7 {
		t.Fatalf("unexpected override: %+v", o)
	}
	got := svc.GetRuntimeOverride()
	if !got.Active || got.Stage != ReleaseStagePhase1 {
		t.Fatalf("expected active phase1 override, got %+v", got)
	}
	svc.ClearRuntimeOverride()
	got = svc.GetRuntimeOverride()
	if got.Active {
		t.Fatalf("expected inactive override after clear, got %+v", got)
	}
}

func TestReleaseGovernanceServiceNormalizeStage(t *testing.T) {
	svc := newTestReleaseGovernanceService()
	cases := map[string]string{
		"full":     ReleaseStageFull,
		"rollback": ReleaseStagePhase1,
		"canary":   ReleaseStageSmall,
		"batch":    ReleaseStageBatch,
		"internal": ReleaseStageInternal,
	}
	for input, want := range cases {
		if got := svc.NormalizeStage(input); got != want {
			t.Fatalf("NormalizeStage(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestReleaseGovernanceServicePlans(t *testing.T) {
	svc := newTestReleaseGovernanceService()
	if plan := svc.RollbackPlan(); len(plan) == 0 {
		t.Fatal("expected non-empty rollback plan")
	}
	if plan := svc.StagePlan(ReleaseStageSmall, config.RAGReleaseConfig{CanaryPercent: 10}); len(plan) == 0 {
		t.Fatal("expected non-empty stage plan")
	}
}

func TestReleaseGovernanceServiceGetReleaseStatus(t *testing.T) {
	svc := newTestReleaseGovernanceService()
	svc.ClearRuntimeOverride()
	defer svc.ClearRuntimeOverride()

	cfg := config.RAGConfig{
		Release:      config.RAGReleaseConfig{Enabled: true, Stage: ReleaseStageFull},
		FeatureFlags: config.RAGFeatureFlags{EnableHybridRetrieval: true},
	}
	status := svc.GetReleaseStatus(context.Background(), cfg)
	if status.CurrentStrategy != ReleaseStrategyPhase2 {
		t.Fatalf("expected strategy phase2, got %q", status.CurrentStrategy)
	}
	if status.EffectiveStage != ReleaseStageFull {
		t.Fatalf("expected stage full, got %q", status.EffectiveStage)
	}
	if status.RuntimeOverride.Active {
		t.Fatal("expected inactive override")
	}
	if len(status.StagePlan) == 0 || len(status.RollbackPlan) == 0 {
		t.Fatal("expected non-empty plans")
	}
}

func TestReleaseGovernanceServiceRollbackRelease(t *testing.T) {
	svc := newTestReleaseGovernanceService()
	defer svc.ClearRuntimeOverride()

	result := svc.RollbackRelease(context.Background(), "manual", 9)
	if !result.RolledBack {
		t.Fatal("expected rolled_back=true")
	}
	if !result.RuntimeOverride.Active || result.RuntimeOverride.Stage != ReleaseStagePhase1 {
		t.Fatalf("expected active phase1 override, got %+v", result.RuntimeOverride)
	}
	if len(result.RollbackPlan) == 0 {
		t.Fatal("expected non-empty rollback plan")
	}
}

func TestReleaseGovernanceServiceActivateRelease(t *testing.T) {
	svc := newTestReleaseGovernanceService()
	// 先设置一个覆盖，再激活清除
	svc.SetRuntimeOverride(ReleaseStagePhase1, "temp", 1)
	defer svc.ClearRuntimeOverride()

	cfg := config.RAGConfig{
		Release: config.RAGReleaseConfig{Enabled: true, Stage: ReleaseStageFull},
	}
	result := svc.ActivateRelease(context.Background(), cfg)
	if result.RolledBack {
		t.Fatal("expected rolled_back=false")
	}
	if result.RuntimeOverride.Active {
		t.Fatal("expected inactive override after activate")
	}
	if len(result.StagePlan) == 0 {
		t.Fatal("expected non-empty stage plan")
	}
}
