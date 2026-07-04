package application

import (
	"context"
	"fmt"
	"strings"

	"interview-agents/internal/contexts/governance/domain"
)

// StrategyGovernanceService 策略治理应用服务，负责策略标志的决策编排。
// 只做输入校验和端口调用，不直接修改 config 或触发 Milvus reconfigure。
// config mutation 和 Milvus reconfigure 由 infrastructure 层的 StrategyFlagPort 实现处理。
type StrategyGovernanceService struct {
	flagPort domain.StrategyFlagPort
}

// NewStrategyGovernanceService 创建策略治理应用服务。
func NewStrategyGovernanceService(flagPort domain.StrategyFlagPort) *StrategyGovernanceService {
	return &StrategyGovernanceService{flagPort: flagPort}
}

// ListFlags 列出所有策略标志状态。
func (s *StrategyGovernanceService) ListFlags(ctx context.Context) ([]domain.FlagState, error) {
	return s.flagPort.ListFlags(ctx)
}

// UpdateFlag 更新策略标志，先执行领域校验再调用端口。
func (s *StrategyGovernanceService) UpdateFlag(ctx context.Context, req domain.UpdateFlagRequest) (domain.FlagState, error) {
	if err := domain.ValidateFlagUpdate(req.FlagKey, req.Status, req.Reason, req.RolloutPercentage); err != nil {
		return domain.FlagState{}, err
	}
	return s.flagPort.UpdateFlag(ctx, req)
}

// ListVersions 列出策略版本记录。
func (s *StrategyGovernanceService) ListVersions(ctx context.Context, flagKey string) ([]domain.VersionRecord, error) {
	return s.flagPort.ListVersions(ctx, flagKey)
}

// GetVersion 获取指定策略版本记录。
func (s *StrategyGovernanceService) GetVersion(ctx context.Context, versionID string) (domain.VersionRecord, bool, error) {
	return s.flagPort.GetVersion(ctx, versionID)
}

// Rollback 执行策略回滚，先校验 reason 再调用端口。
func (s *StrategyGovernanceService) Rollback(ctx context.Context, req domain.RollbackRequest) (domain.RollbackResult, error) {
	if strings.TrimSpace(req.Reason) == "" {
		return domain.RollbackResult{}, fmt.Errorf("reason is required")
	}
	return s.flagPort.Rollback(ctx, req)
}

// ListOperations 列出策略操作记录。
func (s *StrategyGovernanceService) ListOperations(ctx context.Context, flagKey string) ([]domain.OperationRecord, error) {
	return s.flagPort.ListOperations(ctx, flagKey)
}
