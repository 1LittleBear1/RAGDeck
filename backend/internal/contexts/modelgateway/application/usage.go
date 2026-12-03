package application

import (
	"context"
	"errors"
	"log"
	"sync"
	"sync/atomic"
	"time"
)

type AsyncUsageRecorder struct {
	queue   chan UsageRecord
	done    chan struct{}
	dropped atomic.Int64
	mu      sync.RWMutex
	closed  bool
}

func NewAsyncUsageRecorder(repo UsageWriter, queueSize, batchSize int, interval, timeout time.Duration) *AsyncUsageRecorder {
	if queueSize <= 0 {
		queueSize = 1024
	}
	if batchSize <= 0 {
		batchSize = 20
	}
	if interval <= 0 {
		interval = time.Second
	}
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	r := &AsyncUsageRecorder{queue: make(chan UsageRecord, queueSize), done: make(chan struct{})}
	go func() {
		defer close(r.done)
		t := time.NewTicker(interval)
		defer t.Stop()
		batch := make([]UsageRecord, 0, batchSize)
		var lastReported int64
		flush := func() {
			if dropped := r.dropped.Load(); dropped > lastReported {
				log.Printf("用量记录累计丢弃 %d 条", dropped)
				lastReported = dropped
			}
			if len(batch) == 0 {
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			err := repo.WriteBatch(ctx, batch)
			cancel()
			if err != nil {
				log.Printf("用量写入失败，丢弃 %d 条记录", len(batch))
				r.dropped.Add(int64(len(batch)))
			}
			batch = batch[:0]
		}
		for {
			select {
			case rec, ok := <-r.queue:
				if !ok {
					flush()
					return
				}
				batch = append(batch, rec)
				if len(batch) >= batchSize {
					flush()
				}
			case <-t.C:
				flush()
			}
		}
	}()
	return r
}
func (r *AsyncUsageRecorder) Record(rec UsageRecord) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if !r.closed {
		select {
		case r.queue <- rec:
			return
		default:
		}
	}
	r.dropped.Add(1)
}
func (r *AsyncUsageRecorder) DroppedCount() int64 { return r.dropped.Load() }
func (r *AsyncUsageRecorder) Close(ctx context.Context) error {
	r.mu.Lock()
	if !r.closed {
		r.closed = true
		close(r.queue)
	}
	r.mu.Unlock()
	select {
	case <-r.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

type UsageQueryService struct{ Repo UsageRepository }

var ErrInvalidFilter = errors.New("用量查询参数无效")

func (s UsageQueryService) GetSummary(ctx context.Context, tenantID, userID uint64, from, to time.Time, scene string) (UsageSummary, error) {
	if tenantID == 0 || !from.Before(to) {
		return UsageSummary{}, ErrInvalidFilter
	}
	return s.Repo.Summary(ctx, UsageFilter{TenantID: tenantID, UserID: userID, From: from, To: to, Scene: scene})
}
func (s UsageQueryService) ListLogs(ctx context.Context, f UsageFilter) ([]UsageRecord, int64, error) {
	if f.TenantID == 0 || f.Page < 1 || f.PageSize < 1 || f.PageSize > 100 || f.Page > 1000000 {
		return nil, 0, ErrInvalidFilter
	}
	return s.Repo.Logs(ctx, f)
}
