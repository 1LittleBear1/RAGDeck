package application

import (
	"context"
	"fmt"
	"time"

	"interview-agents/internal/contexts/evaluation/domain"
)

// ScheduleStore 隔离定时调度应用层与 GORM 实现。
type ScheduleStore interface {
	ClaimDue(context.Context, string, time.Time, time.Duration, int) ([]domain.EvalSchedule, error)
	Complete(context.Context, uint64, string, string, time.Time) error
	Fail(context.Context, uint64, string, string, time.Time) error
	UpsertQualityAlert(context.Context, domain.QualityAlert) error
}

// ScheduledRunStarter 创建一条带数据集版本快照的评测运行。
type ScheduledRunStarter interface {
	Start(context.Context, domain.EvalSchedule) (string, error)
}

type ScheduleService struct {
	store   ScheduleStore
	starter ScheduledRunStarter
	lease   time.Duration
}

func NewScheduleService(store ScheduleStore, starter ScheduledRunStarter, lease time.Duration) *ScheduleService {
	if lease <= 0 {
		lease = time.Minute
	}
	return &ScheduleService{store: store, starter: starter, lease: lease}
}

// RunDueOnce 领取并执行一批到期计划；失败会持久化告警并进入退避重试。
func (s *ScheduleService) RunDueOnce(ctx context.Context, owner string, now time.Time) error {
	items, err := s.store.ClaimDue(ctx, owner, now, s.lease, 20)
	if err != nil {
		return err
	}
	for _, item := range items {
		runID, startErr := s.starter.Start(ctx, item)
		if startErr == nil {
			next := now.Add(time.Duration(item.IntervalSeconds) * time.Second)
			if err := s.store.Complete(ctx, item.ID, owner, runID, next); err != nil {
				return err
			}
			continue
		}
		retry := item.RetryCount + 1
		backoff := time.Duration(1<<min(retry, 8)) * time.Minute
		if err := s.store.Fail(ctx, item.ID, owner, startErr.Error(), now.Add(backoff)); err != nil {
			return err
		}
		severity := "medium"
		status := "open"
		if retry > item.MaxRetries {
			severity, status = "high", "manual_required"
		}
		alert := domain.QualityAlert{TenantID: item.TenantID, DedupeKey: fmt.Sprintf("eval-schedule-%d", item.ID), RunID: runID, Severity: severity, Status: status, Summary: startErr.Error()}
		if err := s.store.UpsertQualityAlert(ctx, alert); err != nil {
			return err
		}
	}
	return nil
}
