package domain

import "strings"

// 发布策略与阶段常量（wire value），供 application 与 infrastructure 层共享。
// 值与历史 release 实现保持一致，不得改动。
const (
	StrategyPhase1 = "phase1"
	StrategyPhase2 = "phase2"

	StagePhase1   = "phase1"
	StageInternal = "internal"
	StageSmall    = "small_flow"
	StageBatch    = "batch"
	StageFull     = "full"
)

// NormalizeStage 将外部传入的发布阶段标识归一化为标准 wire value。
// 纯函数，仅依赖标准库，供 application 决策逻辑与 infrastructure 覆盖存储共享。
func NormalizeStage(stage string) string {
	switch strings.ToLower(strings.TrimSpace(stage)) {
	case "", "full", "all":
		return StageFull
	case "phase1", "rollback", "off":
		return StagePhase1
	case "internal":
		return StageInternal
	case "small_flow", "small-flow", "canary":
		return StageSmall
	case "batch", "batch_flow", "batch-flow":
		return StageBatch
	default:
		return strings.ToLower(strings.TrimSpace(stage))
	}
}
