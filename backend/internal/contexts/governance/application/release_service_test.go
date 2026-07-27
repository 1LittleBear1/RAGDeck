package application

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"interview-agents/internal/config"
	"interview-agents/internal/contexts/governance/domain"
)

// inMemoryReleaseOverridePort 内存态 ReleaseOverridePort 实现，用于测试 release 包装方法。
// 与 infrastructure.ReleaseOverrideAdapter 行为一致：stage 经 domain.NormalizeStage 归一化。
type inMemoryReleaseOverridePort struct {
	mu       sync.RWMutex
	override domain.ReleaseOverride
}

func (p *inMemoryReleaseOverridePort) GetOverride(ctx context.Context) (domain.ReleaseOverride, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.override, nil
}

func (p *inMemoryReleaseOverridePort) SetOverride(ctx context.Context, stage, reason string, updatedBy uint) (domain.ReleaseOverride, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.override = domain.ReleaseOverride{
		Active:    true,
		Stage:     domain.NormalizeStage(stage),
		Reason:    strings.TrimSpace(reason),
		UpdatedBy: updatedBy,
		UpdatedAt: time.Now().UTC(),
	}
	return p.override, nil
}

func (p *inMemoryReleaseOverridePort) ClearOverride(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.override = domain.ReleaseOverride{}
	return nil
}

func newTestReleaseGovernanceService() *ReleaseGovernanceService {
	return NewReleaseGovernanceService(&inMemoryReleaseOverridePort{})
}

func TestReleaseGovernanceServiceDecide(t *testing.T) {
	svc := newTestReleaseGovernanceService()
	ctx := context.Background()
	// phase2 不可用时强制 phase1
	decision := svc.Decide(ctx, config.RAGConfig{}, false, 100, "admin")
	if decision.UsePhase2 || decision.Strategy != ReleaseStrategyPhase1 {
		t.Fatalf("expected phase1 when phase2 unavailable, got %+v", decision)
	}
	// legacy flags（Release 未启用）时走 phase2 full
	decision = svc.Decide(ctx, config.RAGConfig{}, true, 100, "user")
	if !decision.UsePhase2 || decision.Stage != ReleaseStageFull {
		t.Fatalf("expected legacy phase2 full, got %+v", decision)
	}
}

func TestReleaseGovernanceServiceRuntimeOverride(t *testing.T) {
	svc := newTestReleaseGovernanceService()
	ctx := context.Background()
	svc.ClearRuntimeOverride(ctx)
	defer svc.ClearRuntimeOverride(ctx)

	o := svc.SetRuntimeOverride(ctx, ReleaseStagePhase1, "test_reason", 7)
	if !o.Active || o.Stage != ReleaseStagePhase1 || o.Reason != "test_reason" || o.UpdatedBy != 7 {
		t.Fatalf("unexpected override: %+v", o)
	}
	got := svc.GetRuntimeOverride(ctx)
	if !got.Active || got.Stage != ReleaseStagePhase1 {
		t.Fatalf("expected active phase1 override, got %+v", got)
	}
	svc.ClearRuntimeOverride(ctx)
	got = svc.GetRuntimeOverride(ctx)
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
	ctx := context.Background()
	svc.ClearRuntimeOverride(ctx)
	defer svc.ClearRuntimeOverride(ctx)

	cfg := config.RAGConfig{
		Release:      config.RAGReleaseConfig{Enabled: true, Stage: ReleaseStageFull},
		FeatureFlags: config.RAGFeatureFlags{EnableHybridRetrieval: true},
	}
	status := svc.GetReleaseStatus(ctx, cfg)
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
	ctx := context.Background()
	defer svc.ClearRuntimeOverride(ctx)

	result := svc.RollbackRelease(ctx, "manual", 9)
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
	ctx := context.Background()
	// 先设置一个覆盖，再激活清除
	svc.SetRuntimeOverride(ctx, ReleaseStagePhase1, "temp", 1)
	defer svc.ClearRuntimeOverride(ctx)

	cfg := config.RAGConfig{
		Release: config.RAGReleaseConfig{Enabled: true, Stage: ReleaseStageFull},
	}
	result := svc.ActivateRelease(ctx, cfg)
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

// 以下用例迁移自历史 release controller_test.go，直接验证 decide 纯决策逻辑。

func TestDecideLegacyFlags(t *testing.T) {
	decision := decide(config.RAGConfig{}, true, 100, "user", ReleaseRuntimeOverride{})
	if !decision.UsePhase2 || decision.Strategy != ReleaseStrategyPhase2 {
		t.Fatalf("expected legacy decision to use phase2, got %+v", decision)
	}
}

func TestDecideInternalStage(t *testing.T) {
	cfg := config.RAGConfig{
		Release: config.RAGReleaseConfig{
			Enabled:       true,
			Stage:         "internal",
			InternalRoles: []string{"admin"},
		},
	}
	if d := decide(cfg, true, 100, "admin", ReleaseRuntimeOverride{}); !d.UsePhase2 {
		t.Fatalf("expected admin to receive phase2, got %+v", d)
	}
	if d := decide(cfg, true, 100, "user", ReleaseRuntimeOverride{}); d.UsePhase2 {
		t.Fatalf("expected normal user to stay on phase1, got %+v", d)
	}
}

func TestDecideCanaryStageAllowlist(t *testing.T) {
	cfg := config.RAGConfig{
		Release: config.RAGReleaseConfig{
			Enabled:       true,
			Stage:         "small_flow",
			CanaryPercent: 1,
			UserAllowlist: []uint{42},
		},
	}
	d := decide(cfg, true, 42, "user", ReleaseRuntimeOverride{})
	if !d.UsePhase2 || d.Reason != "allowlist" {
		t.Fatalf("expected allowlisted user to receive phase2, got %+v", d)
	}
}

func TestDecideRuntimeOverridePhase1(t *testing.T) {
	override := ReleaseRuntimeOverride{Active: true, Stage: ReleaseStagePhase1, Reason: "rollback"}
	d := decide(config.RAGConfig{}, true, 100, "admin", override)
	if d.UsePhase2 || d.Strategy != ReleaseStrategyPhase1 {
		t.Fatalf("expected runtime override to force phase1, got %+v", d)
	}
}
