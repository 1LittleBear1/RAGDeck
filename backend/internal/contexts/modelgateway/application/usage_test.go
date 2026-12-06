package application

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

type blockingRepo struct {
	started, release chan struct{}
	n                atomic.Int32
	fail             bool
}

func (r *blockingRepo) WriteBatch(ctx context.Context, b []UsageRecord) error {
	if r.n.Load() == 0 {
		close(r.started)
	}
	select {
	case <-r.release:
	case <-ctx.Done():
		return ctx.Err()
	}
	r.n.Add(int32(len(b)))
	if r.fail {
		return errors.New("写入失败")
	}
	return nil
}
func TestBoundedQueueAndFlush(t *testing.T) {
	r := &blockingRepo{started: make(chan struct{}), release: make(chan struct{})}
	w := NewAsyncUsageRecorder(r, 1, 1, time.Hour, time.Minute)
	w.Record(UsageRecord{})
	<-r.started
	w.Record(UsageRecord{})
	done := make(chan struct{})
	go func() { w.Record(UsageRecord{}); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("入队阻塞")
	}
	if w.DroppedCount() != 1 {
		t.Fatal(w.DroppedCount())
	}
	close(r.release)
	if err := w.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if r.n.Load() != 2 {
		t.Fatal(r.n.Load())
	}
	w.Record(UsageRecord{})
	if w.DroppedCount() != 2 {
		t.Fatal("关闭后写入")
	}
}
func TestCloseFlushPartialBatchAndFailure(t *testing.T) {
	for _, fail := range []bool{false, true} {
		r := &blockingRepo{started: make(chan struct{}), release: make(chan struct{}), fail: fail}
		close(r.release)
		w := NewAsyncUsageRecorder(r, 4, 20, time.Hour, time.Second)
		w.Record(UsageRecord{})
		if err := w.Close(context.Background()); err != nil {
			t.Fatal(err)
		}
		if r.n.Load() != 1 || (w.DroppedCount() > 0) != fail {
			t.Fatal("尾批次结算错误")
		}
	}
}
