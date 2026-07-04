package infrastructure

import (
	"context"

	"interview-agents/internal/contexts/governance/domain"
	"interview-agents/internal/rag/release"
)

// ReleaseOverrideAdapter 发布运行时覆盖端口适配器，包装遗留 release 包。
// release 的运行时覆盖是内存态，不涉及 config mutation。
type ReleaseOverrideAdapter struct{}

// NewReleaseOverrideAdapter 创建发布运行时覆盖端口适配器。
func NewReleaseOverrideAdapter() *ReleaseOverrideAdapter {
	return &ReleaseOverrideAdapter{}
}

// GetOverride 获取当前发布运行时覆盖。
func (a *ReleaseOverrideAdapter) GetOverride(ctx context.Context) (domain.ReleaseOverride, error) {
	return toDomainReleaseOverride(release.GetRuntimeOverride()), nil
}

// SetOverride 设置发布运行时覆盖。
func (a *ReleaseOverrideAdapter) SetOverride(ctx context.Context, stage, reason string, updatedBy uint) (domain.ReleaseOverride, error) {
	o := release.SetRuntimeOverride(stage, reason, updatedBy)
	return toDomainReleaseOverride(o), nil
}

// ClearOverride 清除发布运行时覆盖。
func (a *ReleaseOverrideAdapter) ClearOverride(ctx context.Context) error {
	release.ClearRuntimeOverride()
	return nil
}

func toDomainReleaseOverride(o release.RuntimeOverride) domain.ReleaseOverride {
	return domain.ReleaseOverride{
		Active:    o.Active,
		Stage:     o.Stage,
		Reason:    o.Reason,
		UpdatedBy: o.UpdatedBy,
		UpdatedAt: o.UpdatedAt,
	}
}
