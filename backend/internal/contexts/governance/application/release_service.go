package application

import (
	"context"
	"strings"
	"time"

	"interview-agents/internal/config"
	"interview-agents/internal/contexts/governance/domain"
	"interview-agents/internal/rag/release"
)

// Release 常量（与 release 包保持一致），供 handler 与测试引用，避免直接依赖 release 包。
const (
	ReleaseStrategyPhase1 = release.StrategyPhase1
	ReleaseStrategyPhase2 = release.StrategyPhase2

	ReleaseStagePhase1   = release.StagePhase1
	ReleaseStageInternal = release.StageInternal
	ReleaseStageSmall    = release.StageSmall
	ReleaseStageBatch    = release.StageBatch
	ReleaseStageFull     = release.StageFull
)

// ReleaseDecision 发布决策 DTO（与 release.Decision 字段一致）。
type ReleaseDecision struct {
	Strategy  string `json:"strategy"`
	Stage     string `json:"stage"`
	Reason    string `json:"reason"`
	UsePhase2 bool   `json:"use_phase2"`
}

// ReleaseRuntimeOverride 发布运行时覆盖 DTO（与 release.RuntimeOverride 字段一致）。
type ReleaseRuntimeOverride struct {
	Active    bool      `json:"active"`
	Stage     string    `json:"stage"`
	Reason    string    `json:"reason"`
	UpdatedBy uint      `json:"updated_by"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ReleaseStatus 发布状态 DTO，聚合配置、运行时覆盖与生效阶段信息。
type ReleaseStatus struct {
	Config          config.RAGReleaseConfig `json:"config"`
	RuntimeOverride ReleaseRuntimeOverride  `json:"runtime_override"`
	EffectiveStage  string                  `json:"effective_stage"`
	CurrentStrategy string                  `json:"current_strategy"`
	StagePlan       []string                `json:"stage_plan"`
	RollbackPlan    []string                `json:"rollback_plan"`
}

// RollbackReleaseResult 回滚发布结果 DTO。
type RollbackReleaseResult struct {
	RolledBack      bool                   `json:"rolled_back"`
	RuntimeOverride ReleaseRuntimeOverride `json:"runtime_override"`
	RollbackPlan    []string               `json:"rollback_plan"`
}

// ActivateReleaseResult 激活发布结果 DTO。
type ActivateReleaseResult struct {
	RolledBack      bool                   `json:"rolled_back"`
	RuntimeOverride ReleaseRuntimeOverride `json:"runtime_override"`
	StagePlan       []string               `json:"stage_plan"`
}

// ReleaseGovernanceService 发布治理应用服务，负责发布运行时覆盖的编排。
// 不直接修改 config，通过 ReleaseOverridePort 端口调用遗留 release 包。
type ReleaseGovernanceService struct {
	overridePort domain.ReleaseOverridePort
}

// NewReleaseGovernanceService 创建发布治理应用服务。
func NewReleaseGovernanceService(overridePort domain.ReleaseOverridePort) *ReleaseGovernanceService {
	return &ReleaseGovernanceService{overridePort: overridePort}
}

// GetOverride 获取当前发布运行时覆盖。
func (s *ReleaseGovernanceService) GetOverride(ctx context.Context) (domain.ReleaseOverride, error) {
	return s.overridePort.GetOverride(ctx)
}

// SetOverride 设置发布运行时覆盖。
func (s *ReleaseGovernanceService) SetOverride(ctx context.Context, stage, reason string, updatedBy uint) (domain.ReleaseOverride, error) {
	return s.overridePort.SetOverride(ctx, strings.TrimSpace(stage), strings.TrimSpace(reason), updatedBy)
}

// ClearOverride 清除发布运行时覆盖。
func (s *ReleaseGovernanceService) ClearOverride(ctx context.Context) error {
	return s.overridePort.ClearOverride(ctx)
}

// Decide 包装 release.Decide，返回 ReleaseDecision。
func (s *ReleaseGovernanceService) Decide(ctx context.Context, ragCfg config.RAGConfig, phase2Available bool, userID uint, userRole string) ReleaseDecision {
	return toReleaseDecision(release.Decide(ragCfg, phase2Available, userID, userRole))
}

// GetRuntimeOverride 包装 release.GetRuntimeOverride，返回 ReleaseRuntimeOverride。
func (s *ReleaseGovernanceService) GetRuntimeOverride() ReleaseRuntimeOverride {
	return toReleaseRuntimeOverride(release.GetRuntimeOverride())
}

// SetRuntimeOverride 包装 release.SetRuntimeOverride，返回 ReleaseRuntimeOverride。
func (s *ReleaseGovernanceService) SetRuntimeOverride(stage, reason string, updatedBy uint) ReleaseRuntimeOverride {
	return toReleaseRuntimeOverride(release.SetRuntimeOverride(stage, reason, updatedBy))
}

// ClearRuntimeOverride 包装 release.ClearRuntimeOverride。
func (s *ReleaseGovernanceService) ClearRuntimeOverride() {
	release.ClearRuntimeOverride()
}

// NormalizeStage 包装 release.NormalizeStage。
func (s *ReleaseGovernanceService) NormalizeStage(stage string) string {
	return release.NormalizeStage(stage)
}

// StagePlan 包装 release.StagePlan。
func (s *ReleaseGovernanceService) StagePlan(stage string, releaseCfg config.RAGReleaseConfig) []string {
	return release.StagePlan(stage, releaseCfg)
}

// RollbackPlan 包装 release.RollbackPlan。
func (s *ReleaseGovernanceService) RollbackPlan() []string {
	return release.RollbackPlan()
}

// GetReleaseStatus 聚合发布状态，包装 handler 遗留编排逻辑（handler.go 3702-3727）。
func (s *ReleaseGovernanceService) GetReleaseStatus(ctx context.Context, ragCfg config.RAGConfig) ReleaseStatus {
	stage := ragCfg.Release.Stage
	strategy := release.StrategyPhase1
	if ragCfg.FeatureFlags.EnableHybridRetrieval {
		strategy = release.StrategyPhase2
	}
	override := s.GetRuntimeOverride()
	if override.Active {
		stage = override.Stage
		if release.NormalizeStage(stage) == release.StagePhase1 {
			strategy = release.StrategyPhase1
		}
	} else if !ragCfg.Release.Enabled {
		stage = "legacy_full"
	} else if release.NormalizeStage(stage) == release.StagePhase1 {
		strategy = release.StrategyPhase1
	}
	return ReleaseStatus{
		Config:          ragCfg.Release,
		RuntimeOverride: override,
		EffectiveStage:  stage,
		CurrentStrategy: strategy,
		StagePlan:       release.StagePlan(stage, ragCfg.Release),
		RollbackPlan:    release.RollbackPlan(),
	}
}

// RollbackRelease 执行发布回滚，包装 handler 遗留编排逻辑（handler.go 3729-3743）。
func (s *ReleaseGovernanceService) RollbackRelease(ctx context.Context, reason string, userID uint) RollbackReleaseResult {
	override := s.SetRuntimeOverride(release.StagePhase1, reason, userID)
	return RollbackReleaseResult{
		RolledBack:      true,
		RuntimeOverride: override,
		RollbackPlan:    s.RollbackPlan(),
	}
}

// ActivateRelease 清除运行时覆盖恢复发布，包装 handler 遗留编排逻辑（handler.go 3745-3757）。
func (s *ReleaseGovernanceService) ActivateRelease(ctx context.Context, ragCfg config.RAGConfig) ActivateReleaseResult {
	s.ClearRuntimeOverride()
	return ActivateReleaseResult{
		RolledBack:      false,
		RuntimeOverride: s.GetRuntimeOverride(),
		StagePlan:       s.StagePlan(ragCfg.Release.Stage, ragCfg.Release),
	}
}

func toReleaseDecision(d release.Decision) ReleaseDecision {
	return ReleaseDecision{
		Strategy:  d.Strategy,
		Stage:     d.Stage,
		Reason:    d.Reason,
		UsePhase2: d.UsePhase2,
	}
}

func toReleaseRuntimeOverride(o release.RuntimeOverride) ReleaseRuntimeOverride {
	return ReleaseRuntimeOverride{
		Active:    o.Active,
		Stage:     o.Stage,
		Reason:    o.Reason,
		UpdatedBy: o.UpdatedBy,
		UpdatedAt: o.UpdatedAt,
	}
}
