package infrastructure

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"interview-agents/internal/contexts/governance/domain"
	"interview-agents/internal/model"
)

type ReleaseWorkflowRepository struct{ db *gorm.DB }

func NewReleaseWorkflowRepository(db *gorm.DB) *ReleaseWorkflowRepository {
	return &ReleaseWorkflowRepository{db: db}
}

func (r *ReleaseWorkflowRepository) Create(ctx context.Context, release *model.KBReleaseRequest, op *model.KBReleaseOperation) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(release).Error; err != nil {
			return err
		}
		op.ReleaseID = release.ID
		return tx.Create(op).Error
	})
}

func (r *ReleaseWorkflowRepository) Get(ctx context.Context, tenantID, id uint64) (*model.KBReleaseRequest, error) {
	var release model.KBReleaseRequest
	err := r.db.WithContext(ctx).Where("tenant_id = ? AND id = ?", tenantID, id).First(&release).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrReleaseNotFound
	}
	return &release, err
}

func (r *ReleaseWorkflowRepository) Transition(ctx context.Context, release *model.KBReleaseRequest, op *model.KBReleaseOperation, observation *model.KBReleaseObservation) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&model.KBReleaseRequest{}).Where("tenant_id = ? AND id = ? AND status = ?", release.TenantID, release.ID, op.FromStatus).Update("status", release.Status)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return domain.ErrReleaseInvalidState
		}
		if err := tx.Create(op).Error; err != nil {
			return err
		}
		if observation != nil {
			return tx.Create(observation).Error
		}
		return nil
	})
}
