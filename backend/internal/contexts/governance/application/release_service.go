package application

import (
	"context"
	"strings"

	"interview-agents/internal/contexts/governance/domain"
)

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
