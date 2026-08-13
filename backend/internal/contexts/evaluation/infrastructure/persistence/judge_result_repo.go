package persistence

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"interview-agents/internal/contexts/evaluation/domain"
	"interview-agents/internal/model"
)

type JudgeResultRepository struct{}

func NewJudgeResultRepository() *JudgeResultRepository { return &JudgeResultRepository{} }

func (r *JudgeResultRepository) Create(ctx context.Context, result *domain.JudgeResult) error {
	po := judgeResultToPO(result)
	if err := model.GetDB().WithContext(ctx).Create(po).Error; err != nil {
		return err
	}
	result.ID, result.CreatedAt = po.ID, po.CreatedAt
	return nil
}
func (r *JudgeResultRepository) Get(ctx context.Context, tenantID, id uint64) (*domain.JudgeResult, error) {
	var po JudgeResultPO
	err := model.GetDB().WithContext(ctx).Where("tenant_id = ? AND id = ?", tenantID, id).First(&po).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errors.New("judge result not found")
	}
	if err != nil {
		return nil, err
	}
	return judgeResultToDomain(&po), nil
}
func judgeResultToPO(r *domain.JudgeResult) *JudgeResultPO {
	return &JudgeResultPO{ID: r.ID, TenantID: r.TenantID, RunID: r.RunID, CaseID: r.CaseID, JudgeVersion: r.JudgeVersion, GoldenDatasetID: r.GoldenDatasetID, GoldenDatasetVersion: r.GoldenDatasetVersion, Score: r.Score, Reason: r.Reason, Status: r.Status, FallbackMetrics: r.FallbackMetrics, ManualReviewRequired: r.ManualReviewRequired, ErrorMessage: r.ErrorMessage, CreatedAt: r.CreatedAt}
}
func judgeResultToDomain(p *JudgeResultPO) *domain.JudgeResult {
	return &domain.JudgeResult{ID: p.ID, TenantID: p.TenantID, RunID: p.RunID, CaseID: p.CaseID, JudgeVersion: p.JudgeVersion, GoldenDatasetID: p.GoldenDatasetID, GoldenDatasetVersion: p.GoldenDatasetVersion, Score: p.Score, Reason: p.Reason, Status: p.Status, FallbackMetrics: p.FallbackMetrics, ManualReviewRequired: p.ManualReviewRequired, ErrorMessage: p.ErrorMessage, CreatedAt: p.CreatedAt}
}
