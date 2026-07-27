package application

import (
	"context"
	"fmt"
	"strings"

	"interview-agents/internal/contexts/governance/domain"
)

// IndexSwitchGovernanceService 索引切换治理应用服务，负责索引切换的编排。
// 只做 can switch/approve/rollback 编排，不直接处理 Milvus reconfigure。
// 索引构建、健康检查属 Index Ops，不在此服务范围内。
type IndexSwitchGovernanceService struct {
	switchPort domain.IndexSwitchPort
}

// NewIndexSwitchGovernanceService 创建索引切换治理应用服务。
func NewIndexSwitchGovernanceService(switchPort domain.IndexSwitchPort) *IndexSwitchGovernanceService {
	return &IndexSwitchGovernanceService{switchPort: switchPort}
}

// CanSwitch 判断指定索引版本是否可切换为 active。
func (s *IndexSwitchGovernanceService) CanSwitch(ctx context.Context, indexVersion string) (bool, error) {
	return s.switchPort.CanSwitch(ctx, indexVersion)
}

// SwitchActive 切换 active 索引版本，先校验 reason 再调用端口。
func (s *IndexSwitchGovernanceService) SwitchActive(ctx context.Context, indexVersion string, operatorID uint, reason string) (domain.IndexSwitchResult, error) {
	if strings.TrimSpace(reason) == "" {
		return domain.IndexSwitchResult{}, fmt.Errorf("reason is required")
	}
	return s.switchPort.SwitchActive(ctx, indexVersion, operatorID, reason)
}

// RollbackActive 回滚到上一个 active 索引版本，先校验 reason 再调用端口。
func (s *IndexSwitchGovernanceService) RollbackActive(ctx context.Context, operatorID uint, reason string) (domain.IndexSwitchResult, error) {
	if strings.TrimSpace(reason) == "" {
		return domain.IndexSwitchResult{}, fmt.Errorf("reason is required")
	}
	return s.switchPort.RollbackActive(ctx, operatorID, reason)
}
