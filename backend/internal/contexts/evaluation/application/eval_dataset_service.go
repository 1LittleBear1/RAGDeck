package application

import (
	"context"
	"fmt"
	"strings"

	"interview-agents/internal/contexts/evaluation/domain"
	myerrors "interview-agents/internal/errors"
)

// CreateDatasetRequest 创建评估数据集的 application 层请求。
type CreateDatasetRequest struct {
	TenantID            uint64
	Name                string
	Description         string
	CoverageDescription string
	Purpose             string
	KBID                uint64
	CreatedBy           uint
}

// CreateCaseRequest 创建评估用例的 application 层请求。
type CreateCaseRequest struct {
	DatasetID       uint64
	CaseKey         string
	Query           string
	TopK            int
	RelevantIDs     []string
	CitationTargets []domain.CitationTarget
	QueryType       string
	Tags            []string
	KBIDs           []uint64
	Collection      string
	Notes           string
}

// ImportResult 导入用例的结果。
type ImportResult struct {
	Imported int
	Failed   int
	Errors   []ImportError
}

// ImportError 导入单条用例的错误。
type ImportError struct {
	Index   int
	CaseKey string
	Message string
}

// ValidationResult 校验数据集的结果。
type ValidationResult struct {
	DatasetID      uint64
	Status         string
	CaseCount      int
	ValidCount     int
	InvalidCount   int
	UncheckedCount int
	Issues         []ValidationIssue
}

// ValidationIssue 单条用例的校验问题。
type ValidationIssue struct {
	CaseID  uint64
	CaseKey string
	Errors  []string
}

// EvalDatasetService 评估数据集应用服务。
type EvalDatasetService struct {
	datasetRepo domain.EvalDatasetRepository
	caseRepo    domain.EvalCaseRepository
}

// NewEvalDatasetService 创建评估数据集应用服务。
func NewEvalDatasetService(
	datasetRepo domain.EvalDatasetRepository,
	caseRepo domain.EvalCaseRepository,
) *EvalDatasetService {
	return &EvalDatasetService{
		datasetRepo: datasetRepo,
		caseRepo:    caseRepo,
	}
}

// CreateDataset 创建评估数据集。
func (s *EvalDatasetService) CreateDataset(ctx context.Context, req CreateDatasetRequest) (*domain.EvalDataset, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, fmt.Errorf("name is required")
	}

	var kbID *uint64
	if req.KBID > 0 {
		kbID = &req.KBID
	}

	dataset := &domain.EvalDataset{
		TenantID:            req.TenantID,
		Version:             1,
		Name:                name,
		Description:         strings.TrimSpace(req.Description),
		CoverageDescription: strings.TrimSpace(req.CoverageDescription),
		Purpose:             normalizeDatasetPurpose(req.Purpose),
		KbID:                kbID,
		CaseCount:           0,
		Status:              domain.EvalDatasetStatusDraft,
		CreatedBy:           req.CreatedBy,
	}
	if err := s.datasetRepo.Create(ctx, dataset); err != nil {
		return nil, fmt.Errorf("failed to create evaluation dataset: %w", err)
	}
	return dataset, nil
}

// CloneDataset 将任意历史版本复制为新的草稿版本，避免修改 ready 数据。
func (s *EvalDatasetService) CloneDataset(ctx context.Context, sourceID uint64, createdBy uint) (*domain.EvalDataset, error) {
	source, err := s.datasetRepo.GetByID(ctx, sourceID)
	if err != nil {
		return nil, err
	}
	clone := &domain.EvalDataset{TenantID: source.TenantID, Version: source.Version + 1, ParentID: &source.ID, Name: source.Name, Description: source.Description, CoverageDescription: source.CoverageDescription, Purpose: source.Purpose, KbID: source.KbID, Status: domain.EvalDatasetStatusDraft, CreatedBy: createdBy}
	if err := s.datasetRepo.Create(ctx, clone); err != nil {
		return nil, fmt.Errorf("failed to clone evaluation dataset: %w", err)
	}
	cases, err := s.caseRepo.ListAllByDatasetID(ctx, sourceID)
	if err != nil {
		return nil, err
	}
	for _, item := range cases {
		copied := *item
		copied.ID = 0
		copied.DatasetID = clone.ID
		copied.ValidationStatus = domain.EvalCaseValidationStatusUnchecked
		copied.ValidationErrors = []string{}
		if err := s.caseRepo.Create(ctx, &copied); err != nil {
			return nil, err
		}
	}
	clone.CaseCount = len(cases)
	if err := s.datasetRepo.UpdateCaseCount(ctx, clone.ID, len(cases)); err != nil {
		return nil, err
	}
	return clone, nil
}

func normalizeDatasetPurpose(value string) string {
	if strings.EqualFold(strings.TrimSpace(value), domain.EvalDatasetPurposeGroundTruth) {
		return domain.EvalDatasetPurposeGroundTruth
	}
	return domain.EvalDatasetPurposeRegression
}

// GetDataset 根据 ID 获取评估数据集。
func (s *EvalDatasetService) GetDataset(ctx context.Context, id uint64) (*domain.EvalDataset, error) {
	return s.datasetRepo.GetByID(ctx, id)
}

// ListDatasets 按过滤条件列出评估数据集。
func (s *EvalDatasetService) ListDatasets(ctx context.Context, filter domain.EvalDatasetFilter) ([]*domain.EvalDataset, int64, error) {
	return s.datasetRepo.ListWithFilter(ctx, filter)
}

// ListCases 按过滤条件列出评估用例。
func (s *EvalDatasetService) ListCases(ctx context.Context, filter domain.EvalCaseFilter) ([]*domain.EvalCase, int64, error) {
	return s.caseRepo.ListWithFilter(ctx, filter)
}

// CreateCase 创建单条评估用例。
func (s *EvalDatasetService) CreateCase(ctx context.Context, req CreateCaseRequest) (*domain.EvalCase, error) {
	dataset, err := s.datasetRepo.GetByID(ctx, req.DatasetID)
	if err != nil {
		return nil, err
	}
	if !dataset.Editable() {
		return nil, myerrors.NewInvalidParamError("ready or archived dataset is immutable; clone a new version before editing")
	}

	evalCase, err := buildEvalCase(dataset, req)
	if err != nil {
		return nil, err
	}

	exists, err := s.caseRepo.ExistsByDatasetIDAndCaseKey(ctx, req.DatasetID, evalCase.CaseKey)
	if err != nil {
		return nil, fmt.Errorf("failed to check duplicate evaluation case: %w", err)
	}
	if exists {
		return nil, fmt.Errorf("case_key already exists in dataset")
	}

	if err := s.caseRepo.Create(ctx, evalCase); err != nil {
		return nil, fmt.Errorf("failed to create evaluation case: %w", err)
	}
	if err := s.syncCaseCount(ctx, req.DatasetID); err != nil {
		return nil, err
	}
	return evalCase, nil
}

// ImportCases 批量导入评估用例。
func (s *EvalDatasetService) ImportCases(ctx context.Context, datasetID uint64, items []domain.DatasetCase) (*ImportResult, error) {
	dataset, err := s.datasetRepo.GetByID(ctx, datasetID)
	if err != nil {
		return nil, err
	}
	if !dataset.Editable() {
		return nil, myerrors.NewInvalidParamError("ready or archived dataset is immutable; clone a new version before importing")
	}

	seenInPayload := make(map[string]struct{}, len(items))
	result := &ImportResult{Errors: make([]ImportError, 0)}

	for index, item := range items {
		req := CreateCaseRequest{
			DatasetID:       datasetID,
			CaseKey:         strings.TrimSpace(item.ID),
			Query:           item.Query,
			TopK:            item.TopK,
			RelevantIDs:     item.RelevantIDs,
			CitationTargets: item.CitationTargets,
			QueryType:       item.QueryType,
			Tags:            item.Tags,
			KBIDs:           item.KBIDs,
			Collection:      item.Collection,
			Notes:           item.Notes,
		}
		evalCase, buildErr := buildEvalCase(dataset, req)
		if buildErr != nil {
			result.Errors = append(result.Errors, ImportError{
				Index:   index,
				CaseKey: strings.TrimSpace(item.ID),
				Message: buildErr.Error(),
			})
			continue
		}
		if _, exists := seenInPayload[evalCase.CaseKey]; exists {
			result.Errors = append(result.Errors, ImportError{
				Index:   index,
				CaseKey: evalCase.CaseKey,
				Message: "duplicate case_key in import payload",
			})
			continue
		}
		seenInPayload[evalCase.CaseKey] = struct{}{}

		exists, existsErr := s.caseRepo.ExistsByDatasetIDAndCaseKey(ctx, datasetID, evalCase.CaseKey)
		if existsErr != nil {
			return nil, fmt.Errorf("failed to check duplicate evaluation case: %w", existsErr)
		}
		if exists {
			result.Errors = append(result.Errors, ImportError{
				Index:   index,
				CaseKey: evalCase.CaseKey,
				Message: "case_key already exists in dataset",
			})
			continue
		}

		if err := s.caseRepo.Create(ctx, evalCase); err != nil {
			result.Errors = append(result.Errors, ImportError{
				Index:   index,
				CaseKey: evalCase.CaseKey,
				Message: err.Error(),
			})
			continue
		}
		result.Imported++
	}

	result.Failed = len(result.Errors)
	if err := s.syncCaseCount(ctx, datasetID); err != nil {
		return nil, err
	}
	return result, nil
}

// ExportCases 导出数据集的全部用例为 DatasetCase 列表。
func (s *EvalDatasetService) ExportCases(ctx context.Context, datasetID uint64) ([]domain.DatasetCase, error) {
	items, err := s.caseRepo.ListAllByDatasetID(ctx, datasetID)
	if err != nil {
		return nil, fmt.Errorf("failed to export evaluation cases: %w", err)
	}
	exported := make([]domain.DatasetCase, 0, len(items))
	for _, item := range items {
		exported = append(exported, item.ToDatasetCase())
	}
	return exported, nil
}

// ValidateDataset 校验数据集中的全部用例并更新校验状态。
func (s *EvalDatasetService) ValidateDataset(ctx context.Context, datasetID uint64) (*ValidationResult, error) {
	dataset, err := s.datasetRepo.GetByID(ctx, datasetID)
	if err != nil {
		return nil, err
	}

	items, err := s.caseRepo.ListAllByDatasetID(ctx, datasetID)
	if err != nil {
		return nil, fmt.Errorf("failed to load evaluation cases: %w", err)
	}

	caseKeyCounts := make(map[string]int, len(items))
	for _, item := range items {
		caseKeyCounts[item.CaseKey]++
	}

	result := &ValidationResult{
		DatasetID: datasetID,
		CaseCount: len(items),
		Issues:    make([]ValidationIssue, 0),
	}

	for _, item := range items {
		validationErrors := validateEvalCaseAgainstDataset(item, dataset, caseKeyCounts)
		status := domain.EvalCaseValidationStatusValid
		if len(validationErrors) > 0 {
			status = domain.EvalCaseValidationStatusInvalid
			result.InvalidCount++
			result.Issues = append(result.Issues, ValidationIssue{
				CaseID:  item.ID,
				CaseKey: item.CaseKey,
				Errors:  validationErrors,
			})
		} else {
			result.ValidCount++
		}

		if err := s.caseRepo.UpdateValidation(ctx, datasetID, item.ID, status, validationErrors); err != nil {
			return nil, fmt.Errorf("failed to update case validation: %w", err)
		}
	}

	nextStatus := domain.EvalDatasetStatusDraft
	switch {
	case len(items) == 0:
		nextStatus = domain.EvalDatasetStatusDraft
	case result.InvalidCount > 0:
		nextStatus = domain.EvalDatasetStatusInvalid
	default:
		nextStatus = domain.EvalDatasetStatusReady
	}
	result.Status = nextStatus

	if err := s.datasetRepo.MarkValidated(ctx, datasetID, nextStatus, len(items)); err != nil {
		return nil, fmt.Errorf("failed to update dataset status: %w", err)
	}
	return result, nil
}

// syncCaseCount 同步数据集的用例计数。
func (s *EvalDatasetService) syncCaseCount(ctx context.Context, datasetID uint64) error {
	count, err := s.caseRepo.CountByDatasetID(ctx, datasetID)
	if err != nil {
		return fmt.Errorf("failed to count evaluation cases: %w", err)
	}
	return s.datasetRepo.UpdateCaseCount(ctx, datasetID, int(count))
}

// buildEvalCase 根据请求构建评估用例实体，执行基本字段校验。
func buildEvalCase(dataset *domain.EvalDataset, req CreateCaseRequest) (*domain.EvalCase, error) {
	caseKey := strings.TrimSpace(req.CaseKey)
	query := strings.TrimSpace(req.Query)
	queryType := strings.TrimSpace(req.QueryType)
	collection := strings.TrimSpace(req.Collection)
	notes := strings.TrimSpace(req.Notes)
	if caseKey == "" {
		return nil, myerrors.NewInvalidParamError("case_key is required")
	}
	if query == "" {
		return nil, myerrors.NewInvalidParamError("query is required")
	}
	if req.TopK <= 0 {
		return nil, myerrors.NewInvalidParamError("top_k must be greater than 0")
	}

	evalCase := &domain.EvalCase{
		DatasetID:        dataset.ID,
		CaseKey:          caseKey,
		Query:            query,
		TopK:             req.TopK,
		RelevantIDs:      normalizeStringList(req.RelevantIDs),
		CitationTargets:  req.CitationTargets,
		QueryType:        queryType,
		Tags:             normalizeStringList(req.Tags),
		KBIDs:            req.KBIDs,
		Collection:       collection,
		Notes:            notes,
		ValidationStatus: domain.EvalCaseValidationStatusUnchecked,
		ValidationErrors: []string{},
	}
	return evalCase, nil
}

// validateEvalCaseAgainstDataset 校验单条用例是否符合数据集约束。
func validateEvalCaseAgainstDataset(evalCase *domain.EvalCase, dataset *domain.EvalDataset, caseKeyCounts map[string]int) []string {
	errorsList := make([]string, 0)
	if strings.TrimSpace(evalCase.Query) == "" {
		errorsList = append(errorsList, "query is required")
	}
	if evalCase.TopK <= 0 {
		errorsList = append(errorsList, "top_k must be greater than 0")
	}
	if len(evalCase.RelevantIDs) == 0 && len(evalCase.CitationTargets) == 0 {
		errorsList = append(errorsList, "relevant_ids or citation_targets is required")
	}
	if caseKeyCounts[evalCase.CaseKey] > 1 {
		errorsList = append(errorsList, "case_key must be unique within dataset")
	}
	if dataset.KbID != nil && len(evalCase.KBIDs) > 0 && !containsUint64(evalCase.KBIDs, *dataset.KbID) {
		errorsList = append(errorsList, "kb_ids must include dataset kb_id when dataset is bound to a knowledge base")
	}
	return errorsList
}

func normalizeStringList(items []string) []string {
	result := make([]string, 0, len(items))
	for _, item := range items {
		trimmed := strings.TrimSpace(item)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

func containsUint64(items []uint64, target uint64) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}
