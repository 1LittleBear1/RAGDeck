package application

import (
	"context"
	"fmt"
	"hash/fnv"
	"strings"
	"time"

	"interview-agents/internal/config"
	"interview-agents/internal/contexts/governance/domain"
)

// Release 常量（与 domain 层 wire value 一致），供 handler 与测试引用，避免直接依赖 infrastructure 层。
const (
	ReleaseStrategyPhase1 = domain.StrategyPhase1
	ReleaseStrategyPhase2 = domain.StrategyPhase2

	ReleaseStagePhase1   = domain.StagePhase1
	ReleaseStageInternal = domain.StageInternal
	ReleaseStageSmall    = domain.StageSmall
	ReleaseStageBatch    = domain.StageBatch
	ReleaseStageFull     = domain.StageFull
)

// ReleaseDecision 发布决策 DTO。
type ReleaseDecision struct {
	Strategy  string `json:"strategy"`
	Stage     string `json:"stage"`
	Reason    string `json:"reason"`
	UsePhase2 bool   `json:"use_phase2"`
}

// ReleaseRuntimeOverride 发布运行时覆盖 DTO。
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
// 纯决策逻辑内联在本包；运行时覆盖的内存态经 domain.ReleaseOverridePort 端口委托给 infrastructure 层。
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

// Decide 基于配置、phase2 可用性与当前运行时覆盖计算发布决策。
func (s *ReleaseGovernanceService) Decide(ctx context.Context, ragCfg config.RAGConfig, phase2Available bool, userID uint, userRole string) ReleaseDecision {
	return decide(ragCfg, phase2Available, userID, userRole, s.GetRuntimeOverride(ctx))
}

// GetRuntimeOverride 获取当前发布运行时覆盖，返回 DTO。
func (s *ReleaseGovernanceService) GetRuntimeOverride(ctx context.Context) ReleaseRuntimeOverride {
	o, err := s.overridePort.GetOverride(ctx)
	if err != nil {
		// 内存态适配器不会返回错误；端口契约要求检查，出错时按无覆盖处理
		return ReleaseRuntimeOverride{}
	}
	return toReleaseRuntimeOverride(o)
}

// SetRuntimeOverride 设置发布运行时覆盖，返回 DTO。
func (s *ReleaseGovernanceService) SetRuntimeOverride(ctx context.Context, stage, reason string, updatedBy uint) ReleaseRuntimeOverride {
	o, err := s.overridePort.SetOverride(ctx, stage, reason, updatedBy)
	if err != nil {
		return ReleaseRuntimeOverride{}
	}
	return toReleaseRuntimeOverride(o)
}

// ClearRuntimeOverride 清除发布运行时覆盖。
func (s *ReleaseGovernanceService) ClearRuntimeOverride(ctx context.Context) {
	if err := s.overridePort.ClearOverride(ctx); err != nil {
		// 内存态适配器不会返回错误；方法无返回值，保持与历史 ClearRuntimeOverride 行为一致
		return
	}
}

// NormalizeStage 归一化发布阶段标识。
func (s *ReleaseGovernanceService) NormalizeStage(stage string) string {
	return domain.NormalizeStage(stage)
}

// StagePlan 返回指定阶段的发布计划。
func (s *ReleaseGovernanceService) StagePlan(stage string, releaseCfg config.RAGReleaseConfig) []string {
	return stagePlan(stage, releaseCfg)
}

// RollbackPlan 返回发布回滚步骤。
func (s *ReleaseGovernanceService) RollbackPlan() []string {
	return rollbackPlan()
}

// GetReleaseStatus 聚合发布状态，包装 handler 遗留编排逻辑（handler.go 3702-3727）。
func (s *ReleaseGovernanceService) GetReleaseStatus(ctx context.Context, ragCfg config.RAGConfig) ReleaseStatus {
	stage := ragCfg.Release.Stage
	strategy := domain.StrategyPhase1
	if ragCfg.FeatureFlags.EnableHybridRetrieval {
		strategy = domain.StrategyPhase2
	}
	override := s.GetRuntimeOverride(ctx)
	if override.Active {
		stage = override.Stage
		if domain.NormalizeStage(stage) == domain.StagePhase1 {
			strategy = domain.StrategyPhase1
		}
	} else if !ragCfg.Release.Enabled {
		stage = "legacy_full"
	} else if domain.NormalizeStage(stage) == domain.StagePhase1 {
		strategy = domain.StrategyPhase1
	}
	return ReleaseStatus{
		Config:          ragCfg.Release,
		RuntimeOverride: override,
		EffectiveStage:  stage,
		CurrentStrategy: strategy,
		StagePlan:       stagePlan(stage, ragCfg.Release),
		RollbackPlan:    rollbackPlan(),
	}
}

// RollbackRelease 执行发布回滚，包装 handler 遗留编排逻辑（handler.go 3729-3743）。
func (s *ReleaseGovernanceService) RollbackRelease(ctx context.Context, reason string, userID uint) RollbackReleaseResult {
	override := s.SetRuntimeOverride(ctx, ReleaseStagePhase1, reason, userID)
	return RollbackReleaseResult{
		RolledBack:      true,
		RuntimeOverride: override,
		RollbackPlan:    s.RollbackPlan(),
	}
}

// ActivateRelease 清除运行时覆盖恢复发布，包装 handler 遗留编排逻辑（handler.go 3745-3757）。
func (s *ReleaseGovernanceService) ActivateRelease(ctx context.Context, ragCfg config.RAGConfig) ActivateReleaseResult {
	s.ClearRuntimeOverride(ctx)
	return ActivateReleaseResult{
		RolledBack:      false,
		RuntimeOverride: s.GetRuntimeOverride(ctx),
		StagePlan:       s.StagePlan(ragCfg.Release.Stage, ragCfg.Release),
	}
}

func toReleaseRuntimeOverride(o domain.ReleaseOverride) ReleaseRuntimeOverride {
	return ReleaseRuntimeOverride{
		Active:    o.Active,
		Stage:     o.Stage,
		Reason:    o.Reason,
		UpdatedBy: o.UpdatedBy,
		UpdatedAt: o.UpdatedAt,
	}
}

// decide 发布决策纯函数。override 由调用方经端口读取后传入，避免直接访问可变状态。
func decide(ragCfg config.RAGConfig, phase2Available bool, userID uint, userRole string, override ReleaseRuntimeOverride) ReleaseDecision {
	if !phase2Available {
		return ReleaseDecision{
			Strategy: domain.StrategyPhase1,
			Stage:    domain.StagePhase1,
			Reason:   "phase2_unavailable",
		}
	}

	if override.Active {
		stage := domain.NormalizeStage(override.Stage)
		if stage == domain.StagePhase1 {
			return ReleaseDecision{
				Strategy: domain.StrategyPhase1,
				Stage:    domain.StagePhase1,
				Reason:   firstNonEmpty(strings.TrimSpace(override.Reason), "runtime_override_phase1"),
			}
		}
		return evaluateStage(ragCfg.Release, stage, userID, userRole, firstNonEmpty(strings.TrimSpace(override.Reason), "runtime_override"))
	}

	if !ragCfg.Release.Enabled {
		return ReleaseDecision{
			Strategy:  domain.StrategyPhase2,
			Stage:     domain.StageFull,
			Reason:    "legacy_flags",
			UsePhase2: true,
		}
	}

	return evaluateStage(ragCfg.Release, domain.NormalizeStage(ragCfg.Release.Stage), userID, userRole, "")
}

func evaluateStage(releaseCfg config.RAGReleaseConfig, stage string, userID uint, userRole string, reasonPrefix string) ReleaseDecision {
	if isAllowlisted(userID, releaseCfg.UserAllowlist) {
		return phase2Decision(stage, firstNonEmpty(reasonPrefix, "allowlist"))
	}
	if isInternalRole(userRole, releaseCfg.InternalRoles) {
		return phase2Decision(stage, firstNonEmpty(reasonPrefix, "internal_role"))
	}

	switch stage {
	case domain.StagePhase1:
		return ReleaseDecision{Strategy: domain.StrategyPhase1, Stage: domain.StagePhase1, Reason: firstNonEmpty(reasonPrefix, "release_stage_phase1")}
	case domain.StageInternal:
		return ReleaseDecision{Strategy: domain.StrategyPhase1, Stage: domain.StageInternal, Reason: firstNonEmpty(reasonPrefix, "not_internal")}
	case domain.StageSmall:
		if matchesStableBucket(userID, releaseCfg.CanaryPercent) {
			return phase2Decision(stage, firstNonEmpty(reasonPrefix, "canary_bucket"))
		}
		return ReleaseDecision{Strategy: domain.StrategyPhase1, Stage: stage, Reason: firstNonEmpty(reasonPrefix, "outside_canary_bucket")}
	case domain.StageBatch:
		if matchesStableBucket(userID, releaseCfg.BatchPercent) {
			return phase2Decision(stage, firstNonEmpty(reasonPrefix, "batch_bucket"))
		}
		return ReleaseDecision{Strategy: domain.StrategyPhase1, Stage: stage, Reason: firstNonEmpty(reasonPrefix, "outside_batch_bucket")}
	case domain.StageFull:
		return phase2Decision(stage, firstNonEmpty(reasonPrefix, "full_release"))
	default:
		return ReleaseDecision{Strategy: domain.StrategyPhase1, Stage: domain.StagePhase1, Reason: firstNonEmpty(reasonPrefix, "invalid_stage")}
	}
}

func phase2Decision(stage, reason string) ReleaseDecision {
	return ReleaseDecision{
		Strategy:  domain.StrategyPhase2,
		Stage:     stage,
		Reason:    reason,
		UsePhase2: true,
	}
}

func stagePlan(stage string, releaseCfg config.RAGReleaseConfig) []string {
	stage = domain.NormalizeStage(stage)
	switch stage {
	case domain.StageInternal:
		return []string{
			"Internal environment full traffic validation",
			"Only internal roles receive Phase 2 strategy",
			"Verify rewrite hit rate, route contribution, and rerank latency before public traffic",
		}
	case domain.StageSmall:
		return []string{
			"Keep internal roles fully on Phase 2",
			fmt.Sprintf("Expose Phase 2 to %d%% stable user bucket", releaseCfg.CanaryPercent),
			"Watch error rate, P95 latency, and Empty-After-Filter ratio for at least one observation window",
		}
	case domain.StageBatch:
		return []string{
			"Keep internal roles fully on Phase 2",
			fmt.Sprintf("Expand Phase 2 to %d%% stable user bucket", releaseCfg.BatchPercent),
			"Run acceptance summary before moving to full traffic",
		}
	case domain.StageFull:
		return []string{
			"Enable Phase 2 for all traffic",
			"Keep rollback endpoint and alert rules active until post-release review finishes",
			"Archive acceptance summary and release retrospective",
		}
	default:
		return []string{
			"Stay on Phase 1 baseline",
			"Use release status endpoint to confirm no user is routed to Phase 2",
		}
	}
}

func rollbackPlan() []string {
	return []string{
		"Set runtime release stage to phase1 via /api/admin/kb/release/rollback",
		"Disable RAG_ENABLE_HYBRID_RETRIEVAL in persistent config after emergency rollback",
		"Disable RAG_ENABLE_QUERY_REWRITE and RAG_ENABLE_DYNAMIC_TOPK if online metrics still regress",
		"Disable RAG_ENABLE_ADVANCED_RERANK when rerank latency keeps rising",
		"Confirm retrieve P95, empty-after-filter, and error rate return to Phase 1 baseline",
	}
}

func isAllowlisted(userID uint, allowlist []uint) bool {
	if userID == 0 {
		return false
	}
	for _, id := range allowlist {
		if id == userID {
			return true
		}
	}
	return false
}

func isInternalRole(role string, internalRoles []string) bool {
	role = strings.TrimSpace(strings.ToLower(role))
	if role == "" {
		return false
	}
	if len(internalRoles) == 0 {
		internalRoles = []string{"admin"}
	}
	for _, candidate := range internalRoles {
		if role == strings.TrimSpace(strings.ToLower(candidate)) {
			return true
		}
	}
	return false
}

func matchesStableBucket(userID uint, percent int) bool {
	if userID == 0 || percent <= 0 {
		return false
	}
	if percent >= 100 {
		return true
	}
	hasher := fnv.New32a()
	_, _ = hasher.Write([]byte(fmt.Sprintf("%d", userID)))
	return int(hasher.Sum32()%100) < percent
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
