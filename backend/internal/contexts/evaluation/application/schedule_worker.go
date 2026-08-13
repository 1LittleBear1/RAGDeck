package application

import (
	"context"
	"fmt"
	"time"

	"interview-agents/internal/contexts/evaluation/domain"
)

// ScheduleRunner 是 Worker 所需的最小调度能力。
type ScheduleRunner interface {
	RunDueOnce(context.Context, string, time.Time) error
}

// ScheduleErrorReporter 保证扫描失败不会静默丢失。
type ScheduleErrorReporter func(error)

// RunScheduleWorker 立即扫描一次，之后按固定间隔扫描，直到上下文取消。
func RunScheduleWorker(ctx context.Context, runner ScheduleRunner, owner string, interval time.Duration, report ScheduleErrorReporter) {
	if interval <= 0 {
		interval = 30 * time.Second
	}
	run := func() {
		if err := runner.RunDueOnce(ctx, owner, time.Now().UTC()); err != nil && report != nil {
			report(err)
		}
	}
	run()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			run()
		}
	}
}

// EvalRunScheduleStarter 将到期计划转换为带租户和数据集版本快照的 EvalRun。
type EvalRunScheduleStarter struct{ service *EvalRunService }

func NewEvalRunScheduleStarter(service *EvalRunService) *EvalRunScheduleStarter {
	return &EvalRunScheduleStarter{service: service}
}

func (s *EvalRunScheduleStarter) Start(ctx context.Context, schedule domain.EvalSchedule) (string, error) {
	if s == nil || s.service == nil {
		return "", fmt.Errorf("evaluation run service is required")
	}
	run, err := s.service.CreateAndExecuteRun(ctx, CreateRunRequest{TenantID: schedule.TenantID, DatasetID: schedule.DatasetID})
	if err != nil {
		return "", err
	}
	return run.RunID, nil
}
