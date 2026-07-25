package application

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type workerRunnerFake struct {
	mu    sync.Mutex
	calls int
	err   error
}

func (f *workerRunnerFake) RunDueOnce(context.Context, string, time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.err
}
func (f *workerRunnerFake) count() int { f.mu.Lock(); defer f.mu.Unlock(); return f.calls }

func TestRunScheduleWorkerTriggersAndStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	runner := &workerRunnerFake{}
	stopped := make(chan struct{})
	go func() { defer close(stopped); RunScheduleWorker(ctx, runner, "worker-1", 5*time.Millisecond, nil) }()
	deadline := time.Now().Add(200 * time.Millisecond)
	for runner.count() < 2 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if runner.count() < 2 {
		t.Fatalf("worker calls = %d", runner.count())
	}
	cancel()
	select {
	case <-stopped:
	case <-time.After(100 * time.Millisecond):
		t.Fatal("worker did not stop")
	}
	count := runner.count()
	time.Sleep(15 * time.Millisecond)
	if runner.count() != count {
		t.Fatal("worker continued after stop")
	}
}

func TestRunScheduleWorkerReportsFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	reported := make(chan error, 1)
	runner := &workerRunnerFake{err: errors.New("claim failed")}
	go RunScheduleWorker(ctx, runner, "worker-1", time.Hour, func(err error) { reported <- err; cancel() })
	select {
	case err := <-reported:
		if err.Error() != "claim failed" {
			t.Fatal(err)
		}
	case <-time.After(100 * time.Millisecond):
		t.Fatal("failure was silent")
	}
}
