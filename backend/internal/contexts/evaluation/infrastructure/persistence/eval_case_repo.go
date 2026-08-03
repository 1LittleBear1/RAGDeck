package persistence

import (
	"context"
	"strings"

	"interview-agents/internal/contexts/evaluation/domain"
	"interview-agents/internal/model"
)

// evalCaseRepo 评估用例仓储实现，实现 domain.EvalCaseRepository 接口。
type evalCaseRepo struct{}

// NewEvalCaseRepository 创建评估用例仓储实现。
func NewEvalCaseRepository() domain.EvalCaseRepository {
	return &evalCaseRepo{}
}

// Create 创建评估用例记录，自动标准化 PO 字段。
func (r *evalCaseRepo) Create(ctx context.Context, evalCase *domain.EvalCase) error {
	po := EvalCaseDomainToPO(evalCase)
	normalizeEvalCasePO(po)
	return model.GetDB().Create(po).Error
}

// GetByID 根据 ID 获取评估用例。
func (r *evalCaseRepo) GetByID(ctx context.Context, id uint64) (*domain.EvalCase, error) {
	var po EvalCasePO
	if err := model.GetDB().Where("id = ?", id).First(&po).Error; err != nil {
		return nil, err
	}
	return EvalCasePOToDomain(&po), nil
}

// ListAllByDatasetID 列出指定数据集下的所有评估用例，按创建时间升序排列。
func (r *evalCaseRepo) ListAllByDatasetID(ctx context.Context, datasetID uint64) ([]*domain.EvalCase, error) {
	var list []*EvalCasePO
	if err := model.GetDB().Where("dataset_id = ?", datasetID).
		Order("created_at ASC").
		Find(&list).Error; err != nil {
		return nil, err
	}
	for _, po := range list {
		normalizeEvalCasePO(po)
	}
	result := make([]*domain.EvalCase, 0, len(list))
	for _, po := range list {
		result = append(result, EvalCasePOToDomain(po))
	}
	return result, nil
}

// ListWithFilter 按筛选条件分页查询评估用例列表，支持按查询类型、验证状态、关键词、标签过滤。
func (r *evalCaseRepo) ListWithFilter(ctx context.Context, filter domain.EvalCaseFilter) ([]*domain.EvalCase, int64, error) {
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.PageSize <= 0 {
		filter.PageSize = 20
	}

	query := model.GetDB().Model(&EvalCasePO{}).Where("dataset_id = ?", filter.DatasetID)
	if filter.QueryType != nil {
		query = query.Where("query_type = ?", strings.TrimSpace(*filter.QueryType))
	}
	if filter.ValidationStatus != nil {
		query = query.Where("validation_status = ?", *filter.ValidationStatus)
	}
	if filter.Keyword != nil {
		keyword := strings.TrimSpace(*filter.Keyword)
		if keyword != "" {
			query = query.Where(
				"case_key LIKE ? OR query LIKE ? OR notes LIKE ?",
				"%"+keyword+"%",
				"%"+keyword+"%",
				"%"+keyword+"%",
			)
		}
	}

	var list []*EvalCasePO
	if err := query.Order("created_at DESC").Find(&list).Error; err != nil {
		return nil, 0, err
	}

	for _, po := range list {
		normalizeEvalCasePO(po)
	}

	if filter.Tag != nil {
		tag := strings.TrimSpace(*filter.Tag)
		if tag != "" {
			filtered := make([]*EvalCasePO, 0, len(list))
			for _, po := range list {
				if po.Tags.Contains(tag) {
					filtered = append(filtered, po)
				}
			}
			list = filtered
		}
	}

	total := int64(len(list))
	start := (filter.Page - 1) * filter.PageSize
	if start >= len(list) {
		return []*domain.EvalCase{}, total, nil
	}
	end := start + filter.PageSize
	if end > len(list) {
		end = len(list)
	}

	result := make([]*domain.EvalCase, 0, end-start)
	for _, po := range list[start:end] {
		result = append(result, EvalCasePOToDomain(po))
	}
	return result, total, nil
}

// CountByDatasetID 统计指定数据集下的评估用例数量。
func (r *evalCaseRepo) CountByDatasetID(ctx context.Context, datasetID uint64) (int64, error) {
	var count int64
	if err := model.GetDB().Model(&EvalCasePO{}).Where("dataset_id = ?", datasetID).Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

// ExistsByDatasetIDAndCaseKey 检查指定数据集下是否存在指定 case_key 的用例。
func (r *evalCaseRepo) ExistsByDatasetIDAndCaseKey(ctx context.Context, datasetID uint64, caseKey string) (bool, error) {
	var count int64
	if err := model.GetDB().Model(&EvalCasePO{}).
		Where("dataset_id = ? AND case_key = ?", datasetID, caseKey).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// UpdateValidation 更新评估用例的验证状态和验证错误信息。
func (r *evalCaseRepo) UpdateValidation(ctx context.Context, datasetID uint64, caseID uint64, status string, errors []string) error {
	if errors == nil {
		errors = []string{}
	}
	return model.GetDB().Model(&EvalCasePO{}).
		Where("dataset_id = ? AND id = ?", datasetID, caseID).
		Updates(map[string]interface{}{
			"validation_status": status,
			"validation_errors": jsonStringList(errors),
		}).Error
}
