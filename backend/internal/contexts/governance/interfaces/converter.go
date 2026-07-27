package interfaces

import (
	"interview-agents/internal/contexts/governance/application"
	"interview-agents/internal/contexts/governance/domain"
)

// ToGateResponse 将 domain.GateResult 转换为 GateResponse DTO。
// 保持 HTTP API 响应结构与历史实现一致。
func ToGateResponse(result domain.GateResult) GateResponse {
	return GateResponse{
		GeneratedAt:            result.GeneratedAt,
		Passed:                 result.Passed,
		CostGuardPassed:        result.CostGuardPassed,
		AuditGuardPassed:       result.AuditGuardPassed,
		IndexGuardPassed:       result.IndexGuardPassed,
		ExperimentGuardPassed:  result.ExperimentGuardPassed,
		ReleaseGuardPassed:     result.ReleaseGuardPassed,
		CollectionHealthScore:  result.CollectionHealthScore,
		AuditCoverageRate:      result.AuditCoverageRate,
		RollbackSuccessRate:    result.RollbackSuccessRate,
		StrategyRegressionRate: result.StrategyRegressionRate,
		CostPer1KQueries:       result.CostPer1KQueries,
		Risks:                  result.Risks,
	}
}

// ToFlagStateDTO 将 domain.FlagState 转换为 FlagStateDTO。
func ToFlagStateDTO(s domain.FlagState) FlagStateDTO {
	return FlagStateDTO{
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

// ToVersionRecordDTO 将 domain.VersionRecord 转换为 VersionRecordDTO。
func ToVersionRecordDTO(r domain.VersionRecord) VersionRecordDTO {
	return VersionRecordDTO{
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

// ToOperationRecordDTO 将 domain.OperationRecord 转换为 OperationRecordDTO。
func ToOperationRecordDTO(r domain.OperationRecord) OperationRecordDTO {
	return OperationRecordDTO{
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

// ToRollbackResultDTO 将 domain.RollbackResult 转换为 RollbackResultDTO。
func ToRollbackResultDTO(r domain.RollbackResult) RollbackResultDTO {
	changed := make([]FlagStateDTO, 0, len(r.ChangedFlags))
	for _, s := range r.ChangedFlags {
		changed = append(changed, ToFlagStateDTO(s))
	}
	return RollbackResultDTO{
		RollbackID:    r.RollbackID,
		Status:        r.Status,
		ChangedFlags:  changed,
		TargetVersion: r.TargetVersion,
		StartedAt:     r.StartedAt,
		FinishedAt:    r.FinishedAt,
		ErrorMsg:      r.ErrorMsg,
	}
}

// ToExperimentRecordDTO 将 domain.ExperimentRecord 转换为 ExperimentRecordDTO。
func ToExperimentRecordDTO(r domain.ExperimentRecord) ExperimentRecordDTO {
	return ExperimentRecordDTO{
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

// ToExperimentSummaryDTO 将 application.ExperimentSummary 转换为 ExperimentSummaryDTO。
func ToExperimentSummaryDTO(s application.ExperimentSummary) ExperimentSummaryDTO {
	return ExperimentSummaryDTO{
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

// ToIndexSwitchResultDTO 将 domain.IndexSwitchResult 转换为 IndexSwitchResultDTO。
func ToIndexSwitchResultDTO(r domain.IndexSwitchResult) IndexSwitchResultDTO {
	return IndexSwitchResultDTO{
		ActiveIndexVersion:   r.ActiveIndexVersion,
		PreviousIndexVersion: r.PreviousIndexVersion,
		SwitchedAt:           r.SwitchedAt,
	}
}
