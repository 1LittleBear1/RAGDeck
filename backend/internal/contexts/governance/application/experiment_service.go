package application

import (
	"context"
	"fmt"
	"strings"

	"interview-agents/internal/contexts/governance/domain"
)

// ExperimentGovernanceService 实验治理应用服务，负责实验的决策编排。
// 不直接处理 config mutation，通过 ExperimentPort 端口调用遗留 experiment 包。
type ExperimentGovernanceService struct {
	experimentPort domain.ExperimentPort
}

// NewExperimentGovernanceService 创建实验治理应用服务。
func NewExperimentGovernanceService(experimentPort domain.ExperimentPort) *ExperimentGovernanceService {
	return &ExperimentGovernanceService{experimentPort: experimentPort}
}

// ListExperiments 列出所有实验。
func (s *ExperimentGovernanceService) ListExperiments(ctx context.Context) ([]domain.ExperimentRecord, error) {
	return s.experimentPort.ListExperiments(ctx)
}

// GetExperiment 获取指定实验。
func (s *ExperimentGovernanceService) GetExperiment(ctx context.Context, experimentID string) (domain.ExperimentRecord, bool, error) {
	return s.experimentPort.GetExperiment(ctx, experimentID)
}

// SaveExperiment 创建或更新实验。
func (s *ExperimentGovernanceService) SaveExperiment(ctx context.Context, record domain.ExperimentRecord) (domain.ExperimentRecord, error) {
	if strings.TrimSpace(record.ExperimentName) == "" {
		return domain.ExperimentRecord{}, fmt.Errorf("experiment_name is required")
	}
	return s.experimentPort.SaveExperiment(ctx, record)
}

// RollbackExperiment 回滚实验，先校验 reason 再调用端口。
func (s *ExperimentGovernanceService) RollbackExperiment(ctx context.Context, experimentID, reason string) (domain.ExperimentRecord, error) {
	if strings.TrimSpace(reason) == "" {
		return domain.ExperimentRecord{}, fmt.Errorf("reason is required")
	}
	return s.experimentPort.RollbackExperiment(ctx, experimentID, reason)
}
