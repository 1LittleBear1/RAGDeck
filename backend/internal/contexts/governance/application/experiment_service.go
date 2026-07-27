package application

import (
	"context"
	"fmt"
	"strings"
	"time"

	"interview-agents/internal/contexts/governance/domain"
)

// RetrieveLogLike 实验检索日志接口（与 experiment.RetrieveLogLike 方法集一致）。
type RetrieveLogLike interface {
	GetExperimentID() string
	GetExperimentGroup() string
	GetDurationMS() int64
	GetContextTokens() int
	GetResultStatus() string
}

// ExperimentSummary 实验汇总（JSON tag 与 experiment.Summary 一致）。
type ExperimentSummary struct {
	ExperimentID          string    `json:"experiment_id"`
	ExperimentName        string    `json:"experiment_name"`
	StrategyType          string    `json:"strategy_type"`
	Status                string    `json:"status"`
	ShadowMode            bool      `json:"shadow_mode"`
	TrafficRatio          int       `json:"traffic_ratio"`
	BaselineVersion       string    `json:"baseline_version"`
	CandidateVersion      string    `json:"candidate_version"`
	StartTime             time.Time `json:"start_time"`
	EndTime               time.Time `json:"end_time"`
	Owner                 string    `json:"owner"`
	BaselineSampleSize    int       `json:"baseline_sample_size"`
	CandidateSampleSize   int       `json:"candidate_sample_size"`
	ShadowSampleSize      int       `json:"shadow_sample_size"`
	AvgDurationDeltaMS    float64   `json:"avg_duration_delta_ms"`
	AvgContextTokensDelta float64   `json:"avg_context_tokens_delta"`
	ErrorRateDelta        float64   `json:"error_rate_delta"`
	UpdatedAt             time.Time `json:"updated_at"`
}

// ExperimentSummaryPort 实验汇总端口，由 infrastructure 层实现。
type ExperimentSummaryPort interface {
	BuildSummary(ctx context.Context, logs []RetrieveLogLike) ([]ExperimentSummary, error)
}

// ExperimentGovernanceService 实验治理应用服务，负责实验的决策编排。
// 不直接处理 config mutation，通过 ExperimentPort 端口调用遗留 experiment 包。
type ExperimentGovernanceService struct {
	experimentPort domain.ExperimentPort
	summaryPort    ExperimentSummaryPort
}

// NewExperimentGovernanceService 创建实验治理应用服务。
func NewExperimentGovernanceService(experimentPort domain.ExperimentPort, summaryPort ExperimentSummaryPort) *ExperimentGovernanceService {
	return &ExperimentGovernanceService{experimentPort: experimentPort, summaryPort: summaryPort}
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

// BuildSummary 构建实验汇总，委托给 ExperimentSummaryPort。
func (s *ExperimentGovernanceService) BuildSummary(ctx context.Context, logs []RetrieveLogLike) ([]ExperimentSummary, error) {
	return s.summaryPort.BuildSummary(ctx, logs)
}
