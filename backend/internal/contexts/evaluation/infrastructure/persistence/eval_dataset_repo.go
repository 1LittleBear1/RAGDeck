package persistence

import (
	"context"
	"errors"
	"strings"

	"interview-agents/internal/contexts/evaluation/domain"
	myerrors "interview-agents/internal/errors"
	"interview-agents/internal/model"

	"gorm.io/gorm"
)

// evalDatasetRepo 评估数据集仓储实现，实现 domain.EvalDatasetRepository 接口。
type evalDatasetRepo struct{}

// NewEvalDatasetRepository 创建评估数据集仓储实现。
func NewEvalDatasetRepository() domain.EvalDatasetRepository {
	return &evalDatasetRepo{}
}

// Create 创建评估数据集记录。
func (r *evalDatasetRepo) Create(ctx context.Context, dataset *domain.EvalDataset) error {
	po := EvalDatasetDomainToPO(dataset)
	return model.GetDB().Create(po).Error
}

// GetByID 根据 ID 获取评估数据集，不存在时返回 NotFoundError。
func (r *evalDatasetRepo) GetByID(ctx context.Context, id uint64) (*domain.EvalDataset, error) {
	var po EvalDatasetPO
	if err := model.GetDB().Where("id = ?", id).First(&po).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, myerrors.NewNotFoundError("evaluation dataset")
		}
		return nil, myerrors.NewDBError("failed to get evaluation dataset", err)
	}
	return EvalDatasetPOToDomain(&po), nil
}

// ListWithFilter 按筛选条件分页查询评估数据集列表，支持按 KB ID、状态、关键词过滤。
func (r *evalDatasetRepo) ListWithFilter(ctx context.Context, filter domain.EvalDatasetFilter) ([]*domain.EvalDataset, int64, error) {
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.PageSize <= 0 {
		filter.PageSize = 10
	}

	var list []*EvalDatasetPO
	var total int64

	query := applyEvalDatasetFilters(model.GetDB().Model(&EvalDatasetPO{}), filter)
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := query.Offset((filter.Page - 1) * filter.PageSize).
		Limit(filter.PageSize).
		Order("updated_at DESC").
		Find(&list).Error; err != nil {
		return nil, 0, err
	}

	result := make([]*domain.EvalDataset, 0, len(list))
	for _, po := range list {
		result = append(result, EvalDatasetPOToDomain(po))
	}
	return result, total, nil
}

// UpdateMetadata 更新评估数据集的元数据（名称、描述、状态）。
func (r *evalDatasetRepo) UpdateMetadata(ctx context.Context, id uint64, metadata domain.EvalDatasetMetadata) error {
	return model.GetDB().Model(&EvalDatasetPO{}).Where("id = ?", id).
		Updates(map[string]interface{}{
			"name":        metadata.Name,
			"description": metadata.Description,
			"status":      metadata.Status,
		}).Error
}

// MarkValidated 标记评估数据集已验证，更新状态和用例数量。
func (r *evalDatasetRepo) MarkValidated(ctx context.Context, id uint64, status string, caseCount int) error {
	return model.GetDB().Model(&EvalDatasetPO{}).Where("id = ?", id).
		Updates(map[string]interface{}{
			"status":            status,
			"case_count":        caseCount,
			"last_validated_at": gorm.Expr("CURRENT_TIMESTAMP"),
		}).Error
}

// UpdateCaseCount 更新评估数据集的用例数量。
func (r *evalDatasetRepo) UpdateCaseCount(ctx context.Context, id uint64, count int) error {
	return model.GetDB().Model(&EvalDatasetPO{}).Where("id = ?", id).
		Updates(map[string]interface{}{"case_count": count}).Error
}

// applyEvalDatasetFilters 应用数据集筛选条件到 GORM 查询。
func applyEvalDatasetFilters(query *gorm.DB, filter domain.EvalDatasetFilter) *gorm.DB {
	if filter.TenantID != nil {
		query = query.Where("tenant_id = ?", *filter.TenantID)
	}
	if filter.KBID != nil {
		query = query.Where("kb_id = ?", *filter.KBID)
	}
	if filter.Status != nil {
		query = query.Where("status = ?", *filter.Status)
	}
	if filter.Keyword != nil {
		keyword := strings.TrimSpace(*filter.Keyword)
		if keyword != "" {
			query = query.Where("name LIKE ? OR description LIKE ?", "%"+keyword+"%", "%"+keyword+"%")
		}
	}
	return query
}
