package infrastructure

import (
	"context"

	"interview-agents/internal/config"
	"interview-agents/internal/contexts/governance/domain"
	"interview-agents/internal/rag/phase3admin"
)

// StrategyFlagAdapter 策略标志端口适配器，包装遗留 phase3admin 包。
// config mutation 和 Milvus reconfigure 由 phase3admin 内部处理，不暴露给 domain。
type StrategyFlagAdapter struct {
	cfg *config.Config
}

// NewStrategyFlagAdapter 创建策略标志端口适配器。
// cfg 通常是 &config.Global，adapter 持有引用以支持 config mutation。
func NewStrategyFlagAdapter(cfg *config.Config) *StrategyFlagAdapter {
	return &StrategyFlagAdapter{cfg: cfg}
}

// ListFlags 列出所有策略标志状态。
func (a *StrategyFlagAdapter) ListFlags(ctx context.Context) ([]domain.FlagState, error) {
	states := phase3admin.ListFlags(a.cfg)
	result := make([]domain.FlagState, 0, len(states))
	for _, s := range states {
		result = append(result, toDomainFlagState(s))
	}
	return result, nil
}

// UpdateFlag 更新策略标志，委托给 phase3admin.UpdateFlag。
// config mutation 和 Milvus reconfigure 在 phase3admin 内部完成。
func (a *StrategyFlagAdapter) UpdateFlag(ctx context.Context, req domain.UpdateFlagRequest) (domain.FlagState, error) {
	state, err := phase3admin.UpdateFlag(ctx, a.cfg, req.FlagKey, req.Enabled, req.Status, req.RolloutPercentage, req.Reason, req.OperatorID)
	if err != nil {
		return domain.FlagState{}, err
	}
	return toDomainFlagState(state), nil
}

// ListVersions 列出策略版本记录。
func (a *StrategyFlagAdapter) ListVersions(ctx context.Context, flagKey string) ([]domain.VersionRecord, error) {
	records := phase3admin.ListVersions(a.cfg, flagKey)
	result := make([]domain.VersionRecord, 0, len(records))
	for _, r := range records {
		result = append(result, toDomainVersionRecord(r))
	}
	return result, nil
}

// GetVersion 获取指定策略版本记录。
func (a *StrategyFlagAdapter) GetVersion(ctx context.Context, versionID string) (domain.VersionRecord, bool, error) {
	record, ok := phase3admin.GetVersion(a.cfg, versionID)
	if !ok {
		return domain.VersionRecord{}, false, nil
	}
	return toDomainVersionRecord(record), true, nil
}

// Rollback 执行策略回滚，委托给 phase3admin.Rollback。
// rollback reconfigure 失败时 phase3admin 会恢复 config 快照，不污染状态。
func (a *StrategyFlagAdapter) Rollback(ctx context.Context, req domain.RollbackRequest) (domain.RollbackResult, error) {
	result, err := phase3admin.Rollback(ctx, a.cfg, req.TargetVersion, req.FlagKeys, req.Reason, req.OperatorID)
	if err != nil {
		return domain.RollbackResult{}, err
	}
	return toDomainRollbackResult(result), nil
}

// ListOperations 列出策略操作记录。
func (a *StrategyFlagAdapter) ListOperations(ctx context.Context, flagKey string) ([]domain.OperationRecord, error) {
	records := phase3admin.ListOperations(a.cfg, flagKey)
	result := make([]domain.OperationRecord, 0, len(records))
	for _, r := range records {
		result = append(result, toDomainOperationRecord(r))
	}
	return result, nil
}

func toDomainFlagState(s phase3admin.FlagState) domain.FlagState {
	return domain.FlagState{
		FlagKey:           s.FlagKey,
		Label:             s.Label,
		Status:            s.Status,
		Enabled:           s.Enabled,
		RolloutPercentage: s.RolloutPercentage,
		StrategyVersion:   s.StrategyVersion,
		RiskLevel:         s.RiskLevel,
		UpdatedAt:         s.UpdatedAt,
	}
}

func toDomainVersionRecord(r phase3admin.VersionRecord) domain.VersionRecord {
	return domain.VersionRecord{
		VersionID:         r.VersionID,
		FlagKey:           r.FlagKey,
		Label:             r.Label,
		CreatedAt:         r.CreatedAt,
		CreatedBy:         r.CreatedBy,
		GateStatus:        r.GateStatus,
		BaselineReportID:  r.BaselineReportID,
		CandidateReportID: r.CandidateReportID,
		Metadata:          r.Metadata,
	}
}

func toDomainOperationRecord(r phase3admin.OperationRecord) domain.OperationRecord {
	return domain.OperationRecord{
		ID:                    r.ID,
		OperatorID:            r.OperatorID,
		Operation:             r.Operation,
		FlagKey:               r.FlagKey,
		FromStatus:            r.FromStatus,
		ToStatus:              r.ToStatus,
		FromRolloutPercentage: r.FromRolloutPercentage,
		ToRolloutPercentage:   r.ToRolloutPercentage,
		Reason:                r.Reason,
		CreatedAt:             r.CreatedAt,
	}
}

func toDomainRollbackResult(r phase3admin.RollbackResult) domain.RollbackResult {
	changed := make([]domain.FlagState, 0, len(r.ChangedFlags))
	for _, s := range r.ChangedFlags {
		changed = append(changed, toDomainFlagState(s))
	}
	return domain.RollbackResult{
		RollbackID:    r.RollbackID,
		Status:        r.Status,
		ChangedFlags:  changed,
		TargetVersion: r.TargetVersion,
		StartedAt:     r.StartedAt,
		FinishedAt:    r.FinishedAt,
		ErrorMsg:      r.ErrorMsg,
	}
}
