package infrastructure

import (
	"sync"
	"time"

	"golang.org/x/time/rate"
	"interview-agents/internal/contexts/kb/domain"
)

type tenantBucket struct {
	limiter *rate.Limiter
	seen    time.Time
}
type URLImportLimiter struct {
	slots     chan struct{}
	mu        sync.Mutex
	buckets   map[domain.ActorScope]*tenantBucket
	lastSweep time.Time
}

func NewURLImportLimiter() *URLImportLimiter {
	return &URLImportLimiter{slots: make(chan struct{}, domain.DefaultURLGlobalConcurrency), buckets: make(map[domain.ActorScope]*tenantBucket)}
}

func (l *URLImportLimiter) Acquire(scope domain.ActorScope) (func(), error) {
	select {
	case l.slots <- struct{}{}:
	default:
		return nil, domain.ErrURLFetchRateLimited
	}
	// 不同认证入口共享同一个租户限额。
	scope.APIKey = false
	if scope.TenantID != 0 {
		scope.UserID = 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	// 请求驱动的周期回收，空闲时无需后台协程。
	if now.Sub(l.lastSweep) >= time.Minute {
		for key, b := range l.buckets {
			if now.Sub(b.seen) > 5*time.Minute {
				delete(l.buckets, key)
			}
		}
		l.lastSweep = now
	}
	bucket := l.buckets[scope]
	if bucket == nil {
		bucket = &tenantBucket{limiter: rate.NewLimiter(rate.Every(time.Minute/domain.DefaultURLTenantRatePerMin), 5)}
		l.buckets[scope] = bucket
	}
	bucket.seen = now
	release := func() { <-l.slots }
	if !bucket.limiter.AllowN(now, 1) {
		release()
		return nil, domain.ErrURLFetchRateLimited
	}
	return release, nil
}
