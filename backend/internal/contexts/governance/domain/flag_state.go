package domain

import (
	"fmt"
	"strings"
	"time"
)

// 策略标志状态常量（与历史 phase3 实现保持一致，不修改对外 wire value）。
const (
	FlagStatusEnabled     = "enabled"
	FlagStatusDisabled    = "disabled"
	FlagStatusShadow      = "shadow"
	FlagStatusCanary      = "canary"
	FlagStatusRollingBack = "rolling_back"
	FlagStatusError       = "error"
)

// 策略标志 key 常量（与历史 phase3 实现保持一致，不修改对外 wire value）。
// domain 层自包含定义，infrastructure wrapper 负责与遗留 phase3 包的映射。
const (
	FlagParentChildRetrieval = "RAG_ENABLE_PARENT_CHILD_RETRIEVAL"
	FlagStrategicTopK        = "RAG_ENABLE_STRATEGIC_TOPK"
	FlagEvidenceRefusal      = "RAG_ENABLE_EVIDENCE_REFUSAL"
	FlagCitationConsistency  = "RAG_ENABLE_CITATION_CONSISTENCY"
	FlagDomainTerms          = "RAG_ENABLE_DOMAIN_TERMS"
	FlagRouteSpecificRewrite = "RAG_ENABLE_ROUTE_SPECIFIC_REWRITE"
	FlagModelAssistedRewrite = "RAG_ENABLE_MODEL_ASSISTED_REWRITE"
)

// StrategyTargetPhase2Baseline 回滚目标版本常量（与历史 phase3 实现一致）。
const StrategyTargetPhase2Baseline = "phase2_baseline"

// managedFeatureFlags 治理上下文管理的策略标志列表。
var managedFeatureFlags = []string{
	FlagParentChildRetrieval,
	FlagStrategicTopK,
	FlagEvidenceRefusal,
	FlagCitationConsistency,
	FlagDomainTerms,
	FlagRouteSpecificRewrite,
	FlagModelAssistedRewrite,
}

// rollbackOrder 策略回滚顺序。
var rollbackOrder = []string{
	FlagModelAssistedRewrite,
	FlagRouteSpecificRewrite,
	FlagDomainTerms,
	FlagEvidenceRefusal,
	FlagCitationConsistency,
	FlagStrategicTopK,
	FlagParentChildRetrieval,
}

// strategyStatuses 合法的策略标志状态列表。
var strategyStatuses = []string{
	FlagStatusEnabled,
	FlagStatusDisabled,
	FlagStatusShadow,
	FlagStatusCanary,
	FlagStatusRollingBack,
	FlagStatusError,
}

// ManagedFeatureFlags 返回治理上下文管理的策略标志列表（副本）。
func ManagedFeatureFlags() []string {
	return append([]string(nil), managedFeatureFlags...)
}

// RollbackOrder 返回策略回滚顺序（副本）。
func RollbackOrder() []string {
	return append([]string(nil), rollbackOrder...)
}

// StrategyStatuses 返回合法策略标志状态列表（副本）。
func StrategyStatuses() []string {
	return append([]string(nil), strategyStatuses...)
}

// IsManagedFeatureFlag 判断 flagKey 是否为治理上下文管理的策略标志。
func IsManagedFeatureFlag(flagKey string) bool {
	for _, candidate := range managedFeatureFlags {
		if candidate == flagKey {
			return true
		}
	}
	return false
}

// IsStrategyStatus 判断 status 是否为合法策略标志状态。
func IsStrategyStatus(status string) bool {
	for _, candidate := range strategyStatuses {
		if candidate == status {
			return true
		}
	}
	return false
}

// FlagState 策略标志状态（纯领域类型，不携带 JSON tag）。
type FlagState struct {
	FlagKey           string
	Label             string
	Status            string
	Enabled           bool
	RolloutPercentage int
	StrategyVersion   string
	RiskLevel         string
	UpdatedAt         time.Time
}

// IsHighRiskFlag 判断标志是否为高风险，高风险标志必须先经过 shadow 或 canary 才能直接启用。
func IsHighRiskFlag(flagKey string) bool {
	return flagKey == FlagModelAssistedRewrite
}

// CanEnableDirectly 判断当前状态是否允许直接启用（非 shadow/canary 路径）。
// 高风险标志在从禁用切换到启用时，必须先经过 shadow 或 canary。
func CanEnableDirectly(current FlagState, enabled bool, targetStatus string) bool {
	if !IsHighRiskFlag(current.FlagKey) {
		return true
	}
	if current.Enabled || !enabled {
		return true
	}
	return targetStatus == FlagStatusShadow || targetStatus == FlagStatusCanary
}

// ValidateFlagUpdate 校验标志更新请求的合法性（纯规则，不触碰 config）。
func ValidateFlagUpdate(flagKey, status, reason string, rolloutPercentage int) error {
	if !IsManagedFeatureFlag(flagKey) {
		return fmt.Errorf("unsupported flag_key: %s", flagKey)
	}
	if strings.TrimSpace(reason) == "" {
		return fmt.Errorf("reason is required")
	}
	if rolloutPercentage < 0 || rolloutPercentage > 100 {
		return fmt.Errorf("rollout_percentage must be between 0 and 100")
	}
	if !IsStrategyStatus(status) {
		return fmt.Errorf("unsupported status: %s", status)
	}
	return nil
}

// RollbackChange 描述一次回滚操作中标志状态的变更。
type RollbackChange struct {
	Previous FlagState
	Next     FlagState
}

// ComputeDisableRollback 计算将标志回滚到禁用状态后的下一个状态（纯函数）。
func ComputeDisableRollback(current FlagState) FlagState {
	next := current
	next.Enabled = false
	next.Status = FlagStatusDisabled
	next.RolloutPercentage = 0
	return next
}

// ResolveRollbackTargets 按回滚顺序解析目标标志列表（纯函数）。
func ResolveRollbackTargets(flagKeys []string) ([]string, error) {
	if len(flagKeys) == 0 {
		return RollbackOrder(), nil
	}
	targets := make([]string, 0, len(flagKeys))
	allowed := make(map[string]struct{}, len(flagKeys))
	for _, flagKey := range flagKeys {
		trimmed := strings.TrimSpace(flagKey)
		if !IsManagedFeatureFlag(trimmed) {
			return nil, fmt.Errorf("unsupported flag_key: %s", trimmed)
		}
		allowed[trimmed] = struct{}{}
	}
	for _, flagKey := range rollbackOrder {
		if _, ok := allowed[flagKey]; ok {
			targets = append(targets, flagKey)
		}
	}
	return targets, nil
}
