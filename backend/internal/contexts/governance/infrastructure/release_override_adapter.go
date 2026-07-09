package infrastructure

import (
	"context"

	"interview-agents/internal/contexts/governance/domain"
)

// ReleaseOverrideAdapter 发布运行时覆盖端口适配器，包装本包 release_store 的内存态覆盖存储。
// release 的运行时覆盖是内存态，不涉及 config mutation。
type ReleaseOverrideAdapter struct{}

// NewReleaseOverrideAdapter 创建发布运行时覆盖端口适配器。
func NewReleaseOverrideAdapter() *ReleaseOverrideAdapter {
	return &ReleaseOverrideAdapter{}
}

// GetOverride 获取当前发布运行时覆盖。
func (a *ReleaseOverrideAdapter) GetOverride(ctx context.Context) (domain.ReleaseOverride, error) {
	return toDomainReleaseOverride(GetRuntimeOverride()), nil
}

// SetOverride 设置发布运行时覆盖。
func (a *ReleaseOverrideAdapter) SetOverride(ctx context.Context, stage, reason string, updatedBy uint) (domain.ReleaseOverride, error) {
	o := SetRuntimeOverride(stage, reason, updatedBy)
	return toDomainReleaseOverride(o), nil
}

// ClearOverride 清除发布运行时覆盖。
func (a *ReleaseOverrideAdapter) ClearOverride(ctx context.Context) error {
	ClearRuntimeOverride()
	return nil
}

func toDomainReleaseOverride(o releaseRuntimeOverride) domain.ReleaseOverride {
	return domain.ReleaseOverride{
		Active:    o.Active,
		Stage:     o.Stage,
		Reason:    o.Reason,
		UpdatedBy: o.UpdatedBy,
		UpdatedAt: o.UpdatedAt,
	}
}
