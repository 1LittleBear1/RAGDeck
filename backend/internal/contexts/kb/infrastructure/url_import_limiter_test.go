package infrastructure

import (
	"errors"
	"interview-agents/internal/contexts/kb/domain"
	"testing"
	"time"
)

func TestURLImportLimiter(t *testing.T) {
	l := NewURLImportLimiter()
	take := func(scope domain.ActorScope) func() {
		t.Helper()
		release, err := l.Acquire(scope)
		if err != nil {
			t.Fatal(err)
		}
		return release
	}
	denied := func(scope domain.ActorScope) {
		t.Helper()
		if _, err := l.Acquire(scope); !errors.Is(err, domain.ErrURLFetchRateLimited) {
			t.Fatal(err)
		}
	}
	for i := range 5 {
		take(domain.ActorScope{TenantID: 2, UserID: uint(i + 1)})()
	}
	denied(domain.ActorScope{TenantID: 2, UserID: 17})
	take(domain.ActorScope{UserID: 2})()
	var releases []func()
	for i := range domain.DefaultURLGlobalConcurrency {
		releases = append(releases, take(domain.ActorScope{TenantID: uint64(i + 10)}))
	}
	denied(domain.ActorScope{TenantID: 30})
	for _, release := range releases {
		release()
	}
	take(domain.ActorScope{TenantID: 30})()
	stale := domain.ActorScope{TenantID: 2}
	l.buckets[stale].seen = time.Now().Add(-10 * time.Minute)
	l.lastSweep = time.Now().Add(-2 * time.Minute)
	take(domain.ActorScope{TenantID: 31})()
	if l.buckets[stale] != nil {
		t.Fatal("过期租户未回收")
	}
}
