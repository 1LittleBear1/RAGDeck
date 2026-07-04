package infrastructure

import (
	"context"

	"interview-agents/internal/config"
	"interview-agents/internal/contexts/governance/domain"
	"interview-agents/internal/rag/indexlifecycle"
)

// IndexSwitchAdapter 索引切换端口适配器，包装遗留 indexlifecycle 包。
// 索引构建、健康检查属 Index Ops，不在此适配器范围内。
// config mutation（cfg.Milvus.Collections）和 Milvus reconfigure 在 indexlifecycle 内部完成。
type IndexSwitchAdapter struct {
	cfg *config.Config
}

// NewIndexSwitchAdapter 创建索引切换端口适配器。
func NewIndexSwitchAdapter(cfg *config.Config) *IndexSwitchAdapter {
	return &IndexSwitchAdapter{cfg: cfg}
}

// CanSwitch 判断指定索引版本是否可切换为 active。
// 仅检查 collection switch guard 是否开启，实际索引存在性和状态由 SwitchActive 内部处理。
func (a *IndexSwitchAdapter) CanSwitch(ctx context.Context, indexVersion string) (bool, error) {
	return a.cfg.RAG.FeatureFlags.EnableCollectionSwitchGuard, nil
}

// SwitchActive 切换 active 索引版本，委托给 indexlifecycle.SwitchActive。
// DB 角色变更和 Milvus reconfigure 在 indexlifecycle 内部完成。
func (a *IndexSwitchAdapter) SwitchActive(ctx context.Context, indexVersion string, operatorID uint, reason string) (domain.IndexSwitchResult, error) {
	result, err := indexlifecycle.SwitchActive(ctx, a.cfg, indexVersion, operatorID, reason)
	if err != nil {
		return domain.IndexSwitchResult{}, err
	}
	return domain.IndexSwitchResult{
		ActiveIndexVersion:   result.ActiveIndexVersion,
		PreviousIndexVersion: result.PreviousIndexVersion,
		SwitchedAt:           result.SwitchedAt,
	}, nil
}

// RollbackActive 回滚到上一个 active 索引版本，委托给 indexlifecycle.RollbackActive。
func (a *IndexSwitchAdapter) RollbackActive(ctx context.Context, operatorID uint, reason string) (domain.IndexSwitchResult, error) {
	result, err := indexlifecycle.RollbackActive(ctx, a.cfg, operatorID, reason)
	if err != nil {
		return domain.IndexSwitchResult{}, err
	}
	return domain.IndexSwitchResult{
		ActiveIndexVersion:   result.ActiveIndexVersion,
		PreviousIndexVersion: result.PreviousIndexVersion,
		SwitchedAt:           result.SwitchedAt,
	}, nil
}
