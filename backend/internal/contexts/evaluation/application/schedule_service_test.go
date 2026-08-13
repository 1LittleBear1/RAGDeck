package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"interview-agents/internal/contexts/evaluation/domain"
)

type scheduleStoreFake struct {
	due       []domain.EvalSchedule
	completed int
	failed    int
	alerts    []domain.QualityAlert
}

func (f *scheduleStoreFake) ClaimDue(context.Context, string, time.Time, time.Duration, int) ([]domain.EvalSchedule, error) {
	return f.due, nil
}
func (f *scheduleStoreFake) Complete(context.Context, uint64, string, string, time.Time) error {
	f.completed++
	return nil
}
func (f *scheduleStoreFake) Fail(context.Context, uint64, string, string, time.Time) error {
	f.failed++
	return nil
}
func (f *scheduleStoreFake) UpsertQualityAlert(_ context.Context, a domain.QualityAlert) error {
	f.alerts = append(f.alerts, a)
	return nil
}

type starterFake struct{ err error }

func (f starterFake) Start(context.Context, domain.EvalSchedule) (string, error) {
	return "run-1", f.err
}

func TestScheduleServiceCompletesClaimedSchedule(t *testing.T) {
	store := &scheduleStoreFake{due: []domain.EvalSchedule{{ID: 1, IntervalSeconds: 60}}}
	err := NewScheduleService(store, starterFake{}, time.Minute).RunDueOnce(context.Background(), "worker", time.Now())
	if err != nil || store.completed != 1 || store.failed != 0 {
		t.Fatalf("unexpected result err=%v completed=%d failed=%d", err, store.completed, store.failed)
	}
}

func TestScheduleServicePersistsAlertAfterFailure(t *testing.T) {
	store := &scheduleStoreFake{due: []domain.EvalSchedule{{ID: 2, TenantID: 9, MaxRetries: 0}}}
	err := NewScheduleService(store, starterFake{err: errors.New("milvus unavailable")}, time.Minute).RunDueOnce(context.Background(), "worker", time.Now())
	if err != nil || store.failed != 1 || len(store.alerts) != 1 || store.alerts[0].Status != "manual_required" {
		t.Fatalf("failure was not persisted: %#v err=%v", store, err)
	}
}
