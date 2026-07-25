package persistence

import (
	"context"

	"gorm.io/gorm"
	"interview-agents/internal/model"
	"interview-agents/internal/repository"
)

// QualityRepository 使用事务保存问题状态与历史。
type QualityRepository struct{}

func NewQualityRepository() *QualityRepository { return &QualityRepository{} }

func (r *QualityRepository) CreateFeedback(ctx context.Context, item *model.KBQualityFeedback) error {
	return repository.GetDB().WithContext(ctx).Create(item).Error
}
func (r *QualityRepository) ListFeedback(ctx context.Context, tenantID uint64) ([]*model.KBQualityFeedback, error) {
	var out []*model.KBQualityFeedback
	err := repository.GetDB().WithContext(ctx).Where("tenant_id = ?", tenantID).Order("created_at DESC").Find(&out).Error
	return out, err
}
func (r *QualityRepository) GetFeedback(ctx context.Context, tenantID, id uint64) (*model.KBQualityFeedback, error) {
	var out model.KBQualityFeedback
	err := repository.GetDB().WithContext(ctx).Where("tenant_id = ? AND id = ?", tenantID, id).First(&out).Error
	return &out, err
}
func (r *QualityRepository) CreateIssue(ctx context.Context, issue *model.KBQualityIssue, history *model.KBQualityStatusHistory) error {
	return repository.GetDB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(issue).Error; err != nil {
			return err
		}
		history.EntityID = issue.ID
		return tx.Create(history).Error
	})
}
func (r *QualityRepository) GetIssue(ctx context.Context, tenantID, id uint64) (*model.KBQualityIssue, error) {
	var out model.KBQualityIssue
	err := repository.GetDB().WithContext(ctx).Where("tenant_id = ? AND id = ?", tenantID, id).First(&out).Error
	return &out, err
}
func (r *QualityRepository) TransitionIssue(ctx context.Context, issue *model.KBQualityIssue, history *model.KBQualityStatusHistory) error {
	return repository.GetDB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&model.KBQualityIssue{}).Where("tenant_id = ? AND id = ? AND status = ?", issue.TenantID, issue.ID, history.FromStatus).Update("status", issue.Status)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return gorm.ErrInvalidTransaction
		}
		return tx.Create(history).Error
	})
}
func (r *QualityRepository) ListHistory(ctx context.Context, tenantID uint64, entityType string, entityID uint64) ([]*model.KBQualityStatusHistory, error) {
	var out []*model.KBQualityStatusHistory
	err := repository.GetDB().WithContext(ctx).Where("tenant_id = ? AND entity_type = ? AND entity_id = ?", tenantID, entityType, entityID).Order("created_at ASC").Find(&out).Error
	return out, err
}
