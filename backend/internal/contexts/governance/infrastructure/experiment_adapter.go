package infrastructure

import (
	"context"

	"interview-agents/internal/config"
	"interview-agents/internal/contexts/governance/application"
	"interview-agents/internal/contexts/governance/domain"
	retrievalapp "interview-agents/internal/contexts/retrieval/application"
)

// ExperimentAdapter 实验端口适配器，包装 experiment_store 的实验管理能力。
// 同时实现 domain.ExperimentPort、application.ExperimentSummaryPort 和 retrieval/application.ExperimentPort。
type ExperimentAdapter struct {
	cfg *config.Config
}

// NewExperimentAdapter 创建实验端口适配器。
func NewExperimentAdapter(cfg *config.Config) *ExperimentAdapter {
	return &ExperimentAdapter{cfg: cfg}
}

// ListExperiments 列出所有实验。
func (a *ExperimentAdapter) ListExperiments(ctx context.Context) ([]domain.ExperimentRecord, error) {
	records := List()
	result := make([]domain.ExperimentRecord, 0, len(records))
	for _, r := range records {
		result = append(result, toDomainExperimentRecord(r))
	}
	return result, nil
}

// GetExperiment 获取指定实验。
func (a *ExperimentAdapter) GetExperiment(ctx context.Context, experimentID string) (domain.ExperimentRecord, bool, error) {
	record, ok := Get(experimentID)
	if !ok {
		return domain.ExperimentRecord{}, false, nil
	}
	return toDomainExperimentRecord(record), true, nil
}

// SaveExperiment 创建或更新实验。
func (a *ExperimentAdapter) SaveExperiment(ctx context.Context, record domain.ExperimentRecord) (domain.ExperimentRecord, error) {
	saved, err := Save(toExperimentConfigRecord(record))
	if err != nil {
		return domain.ExperimentRecord{}, err
	}
	return toDomainExperimentRecord(saved), nil
}

// RollbackExperiment 回滚实验，委托给 experiment_store.Rollback。
func (a *ExperimentAdapter) RollbackExperiment(ctx context.Context, experimentID, reason string) (domain.ExperimentRecord, error) {
	record, err := RollbackExperimentConfig(ctx, a.cfg, experimentID, reason)
	if err != nil {
		return domain.ExperimentRecord{}, err
	}
	return toDomainExperimentRecord(record), nil
}

// BuildSummary 构建实验汇总，委托给 experiment_store.BuildSummary。
func (a *ExperimentAdapter) BuildSummary(ctx context.Context, logs []application.RetrieveLogLike) ([]application.ExperimentSummary, error) {
	experimentLogs := make([]RetrieveLogLike, 0, len(logs))
	for _, l := range logs {
		experimentLogs = append(experimentLogs, l)
	}
	summaries := BuildSummary(experimentLogs)
	result := make([]application.ExperimentSummary, 0, len(summaries))
	for _, s := range summaries {
		result = append(result, toApplicationExperimentSummary(s))
	}
	return result, nil
}

// Decide 实验决策，实现 retrieval/application.ExperimentPort 接口。
// 包装 experiment_store.Decide，返回 retrieval/application 层 DTO。
func (a *ExperimentAdapter) Decide(ctx context.Context, cfg *config.Config, userID uint, userRole string, kbIDs []uint64, query, requestID string, topK int) retrievalapp.ExperimentDecision {
	d := Decide(cfg, userID, userRole, kbIDs, query, requestID, topK)
	return retrievalapp.ExperimentDecision{
		ExperimentID:      d.ExperimentID,
		ExperimentName:    d.ExperimentName,
		StrategyType:      d.StrategyType,
		Group:             d.Group,
		BaselineVersion:   d.BaselineVersion,
		CandidateVersion:  d.CandidateVersion,
		TrafficRatio:      d.TrafficRatio,
		TargetKBIDs:       append([]uint64(nil), d.TargetKBIDs...),
		TargetQueryTypes:  append([]string(nil), d.TargetQueryTypes...),
		TargetEnvironment: d.TargetEnvironment,
		ShadowMode:        d.ShadowMode,
		Matched:           d.Matched,
		Reason:            d.Reason,
		Override: retrievalapp.ExperimentOverride{
			QueryType:       d.Override.QueryType,
			CandidateTopK:   d.Override.CandidateTopK,
			ForceRewriteOff: d.Override.ForceRewriteOff,
		},
	}
}

func toApplicationExperimentSummary(s experimentSummary) application.ExperimentSummary {
	return application.ExperimentSummary{
		ExperimentID:          s.ExperimentID,
		ExperimentName:        s.ExperimentName,
		StrategyType:          s.StrategyType,
		Status:                s.Status,
		ShadowMode:            s.ShadowMode,
		TrafficRatio:          s.TrafficRatio,
		BaselineVersion:       s.BaselineVersion,
		CandidateVersion:      s.CandidateVersion,
		StartTime:             s.StartTime,
		EndTime:               s.EndTime,
		Owner:                 s.Owner,
		BaselineSampleSize:    s.BaselineSampleSize,
		CandidateSampleSize:   s.CandidateSampleSize,
		ShadowSampleSize:      s.ShadowSampleSize,
		AvgDurationDeltaMS:    s.AvgDurationDeltaMS,
		AvgContextTokensDelta: s.AvgContextTokensDelta,
		ErrorRateDelta:        s.ErrorRateDelta,
		UpdatedAt:             s.UpdatedAt,
	}
}

func toDomainExperimentRecord(r experimentConfigRecord) domain.ExperimentRecord {
	return domain.ExperimentRecord{
		ExperimentID:      r.ExperimentID,
		ExperimentName:    r.ExperimentName,
		StrategyType:      r.StrategyType,
		BaselineVersion:   r.BaselineVersion,
		CandidateVersion:  r.CandidateVersion,
		TrafficRatio:      r.TrafficRatio,
		TargetKBIDs:       append([]uint64(nil), r.TargetKBIDs...),
		TargetQueryTypes:  append([]string(nil), r.TargetQueryTypes...),
		TargetEnvironment: r.TargetEnvironment,
		ShadowMode:        r.ShadowMode,
		StartTime:         r.StartTime,
		EndTime:           r.EndTime,
		Owner:             r.Owner,
		Status:            r.Status,
		CreatedAt:         r.CreatedAt,
		UpdatedAt:         r.UpdatedAt,
	}
}

func toExperimentConfigRecord(r domain.ExperimentRecord) experimentConfigRecord {
	return experimentConfigRecord{
		ExperimentID:      r.ExperimentID,
		ExperimentName:    r.ExperimentName,
		StrategyType:      r.StrategyType,
		BaselineVersion:   r.BaselineVersion,
		CandidateVersion:  r.CandidateVersion,
		TrafficRatio:      r.TrafficRatio,
		TargetKBIDs:       append([]uint64(nil), r.TargetKBIDs...),
		TargetQueryTypes:  append([]string(nil), r.TargetQueryTypes...),
		TargetEnvironment: r.TargetEnvironment,
		ShadowMode:        r.ShadowMode,
		StartTime:         r.StartTime,
		EndTime:           r.EndTime,
		Owner:             r.Owner,
		Status:            r.Status,
	}
}
