package persistence

import (
	"interview-agents/internal/contexts/evaluation/domain"
)

// EvalRunPOToDomain 将 GORM 持久化对象转换为 domain 实体。
func EvalRunPOToDomain(po *EvalRunPO) *domain.EvalRun {
	if po == nil {
		return nil
	}
	return &domain.EvalRun{
		ID:               po.ID,
		TenantID:         po.TenantID,
		RunID:            po.RunID,
		DatasetID:        po.DatasetID,
		DatasetVersion:   po.DatasetVersion,
		ScheduleID:       po.ScheduleID,
		BaselineProfile:  po.BaselineProfile,
		CandidateProfile: po.CandidateProfile,
		Profiles:         []domain.StrategyProfile(po.Profiles),
		GateThresholds:   domain.GateThresholds(po.GateThresholds),
		Status:           po.Status,
		Progress:         po.Progress,
		CaseTotal:        po.CaseTotal,
		CaseFinished:     po.CaseFinished,
		ReportPath:       po.ReportPath,
		ErrorMsg:         po.ErrorMsg,
		CreatedBy:        po.CreatedBy,
		StartedAt:        po.StartedAt,
		FinishedAt:       po.FinishedAt,
		CreatedAt:        po.CreatedAt,
		UpdatedAt:        po.UpdatedAt,
	}
}

// EvalRunDomainToPO 将 domain 实体转换为 GORM 持久化对象。
func EvalRunDomainToPO(run *domain.EvalRun) *EvalRunPO {
	if run == nil {
		return nil
	}
	return &EvalRunPO{
		ID:               run.ID,
		TenantID:         run.TenantID,
		RunID:            run.RunID,
		DatasetID:        run.DatasetID,
		DatasetVersion:   run.DatasetVersion,
		ScheduleID:       run.ScheduleID,
		BaselineProfile:  run.BaselineProfile,
		CandidateProfile: run.CandidateProfile,
		Profiles:         strategyProfileList(run.Profiles),
		GateThresholds:   gateThresholdsValue(run.GateThresholds),
		Status:           run.Status,
		Progress:         run.Progress,
		CaseTotal:        run.CaseTotal,
		CaseFinished:     run.CaseFinished,
		ReportPath:       run.ReportPath,
		ErrorMsg:         run.ErrorMsg,
		CreatedBy:        run.CreatedBy,
		StartedAt:        run.StartedAt,
		FinishedAt:       run.FinishedAt,
		CreatedAt:        run.CreatedAt,
		UpdatedAt:        run.UpdatedAt,
	}
}

// EvalDatasetPOToDomain 将 GORM 持久化对象转换为 domain 实体。
func EvalDatasetPOToDomain(po *EvalDatasetPO) *domain.EvalDataset {
	if po == nil {
		return nil
	}
	return &domain.EvalDataset{
		ID:                  po.ID,
		TenantID:            po.TenantID,
		Version:             po.Version,
		ParentID:            po.ParentID,
		Name:                po.Name,
		Description:         po.Description,
		CoverageDescription: po.CoverageDescription,
		Purpose:             po.Purpose,
		KbID:                po.KbID,
		CaseCount:           po.CaseCount,
		Status:              po.Status,
		CreatedBy:           po.CreatedBy,
		LastValidatedAt:     po.LastValidatedAt,
		CreatedAt:           po.CreatedAt,
		UpdatedAt:           po.UpdatedAt,
	}
}

// EvalDatasetDomainToPO 将 domain 实体转换为 GORM 持久化对象。
func EvalDatasetDomainToPO(dataset *domain.EvalDataset) *EvalDatasetPO {
	if dataset == nil {
		return nil
	}
	return &EvalDatasetPO{
		ID:                  dataset.ID,
		TenantID:            dataset.TenantID,
		Version:             dataset.Version,
		ParentID:            dataset.ParentID,
		Name:                dataset.Name,
		Description:         dataset.Description,
		CoverageDescription: dataset.CoverageDescription,
		Purpose:             dataset.Purpose,
		KbID:                dataset.KbID,
		CaseCount:           dataset.CaseCount,
		Status:              dataset.Status,
		CreatedBy:           dataset.CreatedBy,
		LastValidatedAt:     dataset.LastValidatedAt,
		CreatedAt:           dataset.CreatedAt,
		UpdatedAt:           dataset.UpdatedAt,
	}
}

// EvalCasePOToDomain 将 GORM 持久化对象转换为 domain 实体。
func EvalCasePOToDomain(po *EvalCasePO) *domain.EvalCase {
	if po == nil {
		return nil
	}
	normalizeEvalCasePO(po)
	return &domain.EvalCase{
		ID:               po.ID,
		DatasetID:        po.DatasetID,
		CaseKey:          po.CaseKey,
		Query:            po.Query,
		TopK:             po.TopK,
		RelevantIDs:      []string(po.RelevantIDs),
		CitationTargets:  []domain.CitationTarget(po.CitationTargets),
		QueryType:        po.QueryType,
		Tags:             []string(po.Tags),
		KBIDs:            []uint64(po.KBIDs),
		Collection:       po.Collection,
		Notes:            po.Notes,
		ValidationStatus: po.ValidationStatus,
		ValidationErrors: []string(po.ValidationErrors),
		CreatedAt:        po.CreatedAt,
		UpdatedAt:        po.UpdatedAt,
	}
}

// EvalCaseDomainToPO 将 domain 实体转换为 GORM 持久化对象。
func EvalCaseDomainToPO(evalCase *domain.EvalCase) *EvalCasePO {
	if evalCase == nil {
		return nil
	}
	po := &EvalCasePO{
		ID:               evalCase.ID,
		DatasetID:        evalCase.DatasetID,
		CaseKey:          evalCase.CaseKey,
		Query:            evalCase.Query,
		TopK:             evalCase.TopK,
		RelevantIDs:      jsonStringList(evalCase.RelevantIDs),
		CitationTargets:  citationTargetList(evalCase.CitationTargets),
		QueryType:        evalCase.QueryType,
		Tags:             jsonStringList(evalCase.Tags),
		KBIDs:            jsonUint64List(evalCase.KBIDs),
		Collection:       evalCase.Collection,
		Notes:            evalCase.Notes,
		ValidationStatus: evalCase.ValidationStatus,
		ValidationErrors: jsonStringList(evalCase.ValidationErrors),
		CreatedAt:        evalCase.CreatedAt,
		UpdatedAt:        evalCase.UpdatedAt,
	}
	normalizeEvalCasePO(po)
	return po
}
