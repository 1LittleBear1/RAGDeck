package persistence

import (
	"context"
	"time"

	"gorm.io/gorm"
	"interview-agents/internal/contexts/evaluation/domain"
	"interview-agents/internal/model"
)

// ScheduleRepository 持久化定时回归计划，并通过条件更新保证租约唯一。
type ScheduleRepository struct{}

func NewScheduleRepository() *ScheduleRepository { return &ScheduleRepository{} }

func (r *ScheduleRepository) Create(ctx context.Context, schedule *domain.EvalSchedule) error {
	po := scheduleToPO(schedule)
	if err := model.GetDB().WithContext(ctx).Create(po).Error; err != nil {
		return err
	}
	schedule.ID = po.ID
	return nil
}

func (r *ScheduleRepository) ClaimDue(ctx context.Context, owner string, now time.Time, lease time.Duration, limit int) ([]domain.EvalSchedule, error) {
	if limit <= 0 {
		limit = 20
	}
	var candidates []EvalSchedulePO
	err := model.GetDB().WithContext(ctx).Where("status = ? AND next_run_at <= ? AND (lease_until IS NULL OR lease_until < ?)", domain.EvalScheduleStatusEnabled, now, now).Order("next_run_at ASC").Limit(limit).Find(&candidates).Error
	if err != nil {
		return nil, err
	}
	claimed := make([]domain.EvalSchedule, 0, len(candidates))
	until := now.Add(lease)
	for _, item := range candidates {
		result := model.GetDB().WithContext(ctx).Model(&EvalSchedulePO{}).Where("id = ? AND (lease_until IS NULL OR lease_until < ?)", item.ID, now).Updates(map[string]interface{}{"lease_owner": owner, "lease_until": until})
		if result.Error != nil {
			return nil, result.Error
		}
		if result.RowsAffected == 1 {
			item.LeaseOwner, item.LeaseUntil = owner, &until
			claimed = append(claimed, scheduleFromPO(item))
		}
	}
	return claimed, nil
}

func (r *ScheduleRepository) Complete(ctx context.Context, id uint64, owner, runID string, next time.Time) error {
	return model.GetDB().WithContext(ctx).Model(&EvalSchedulePO{}).Where("id = ? AND lease_owner = ?", id, owner).Updates(map[string]interface{}{"last_run_id": runID, "last_error": "", "retry_count": 0, "next_run_at": next, "lease_owner": "", "lease_until": nil}).Error
}

func (r *ScheduleRepository) Fail(ctx context.Context, id uint64, owner, message string, next time.Time) error {
	return model.GetDB().WithContext(ctx).Model(&EvalSchedulePO{}).Where("id = ? AND lease_owner = ?", id, owner).Updates(map[string]interface{}{"last_error": message, "retry_count": gorm.Expr("retry_count + 1"), "next_run_at": next, "lease_owner": "", "lease_until": nil}).Error
}

func scheduleToPO(s *domain.EvalSchedule) *EvalSchedulePO {
	return &EvalSchedulePO{ID: s.ID, TenantID: s.TenantID, DatasetID: s.DatasetID, Status: s.Status, IntervalSeconds: s.IntervalSeconds, MaxRetries: s.MaxRetries, RetryCount: s.RetryCount, NextRunAt: s.NextRunAt, LeaseOwner: s.LeaseOwner, LeaseUntil: s.LeaseUntil, LastRunID: s.LastRunID, LastError: s.LastError}
}
func scheduleFromPO(s EvalSchedulePO) domain.EvalSchedule {
	return domain.EvalSchedule{ID: s.ID, TenantID: s.TenantID, DatasetID: s.DatasetID, Status: s.Status, IntervalSeconds: s.IntervalSeconds, MaxRetries: s.MaxRetries, RetryCount: s.RetryCount, NextRunAt: s.NextRunAt, LeaseOwner: s.LeaseOwner, LeaseUntil: s.LeaseUntil, LastRunID: s.LastRunID, LastError: s.LastError, CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt}
}

// UpsertQualityAlert 按运行去重持久化质量告警。
func (r *ScheduleRepository) UpsertQualityAlert(ctx context.Context, alert domain.QualityAlert) error {
	po := QualityAlertPO{TenantID: alert.TenantID, DedupeKey: alert.DedupeKey, RunID: alert.RunID, Severity: alert.Severity, Status: alert.Status, Summary: alert.Summary}
	return model.GetDB().WithContext(ctx).Where("dedupe_key = ?", alert.DedupeKey).Assign(po).FirstOrCreate(&po).Error
}
