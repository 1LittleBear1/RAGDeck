package infrastructure

import (
	"context"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"testing"
	"time"
)

func TestShareQuotaAcrossProcesses(t *testing.T) {
	srv := miniredis.RunT(t)
	c := redis.NewClient(&redis.Options{Addr: srv.Addr()})
	defer func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
	}()
	a, b := NewShareLimiter(c), NewShareLimiter(c)
	ctx := context.Background()
	if ok, _, err := a.AllowAsk(ctx, "hash", "one", 1, 2); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if ok, reason, err := b.AllowAsk(ctx, "hash", "two", 1, 2); ok || reason != "share_daily_limit_exceeded" || err != nil {
		t.Fatal(reason, err)
	}
	if err := a.RecordPasswordFailure(ctx, "hash", "one", 1, time.Minute); err != nil {
		t.Fatal(err)
	}
	if locked, _, err := b.CheckPasswordLock(ctx, "hash", "one"); err != nil || !locked {
		t.Fatal(locked, err)
	}
}
func TestShareLimiterRedisAndFallback(t *testing.T) {
	for _, mode := range []string{"redis", "nil", "failed", "transition"} {
		t.Run(mode, func(t *testing.T) {
			var client *redis.Client
			var server *miniredis.Miniredis
			if mode != "nil" {
				server = miniredis.RunT(t)
				client = redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1, DialTimeout: 20 * time.Millisecond})
				defer func() {
					if err := client.Close(); err != nil {
						t.Error(err)
					}
				}()
				if mode == "failed" {
					server.Close()
				}
			}
			l := NewShareLimiter(client)
			ctx := context.Background()
			ask := func(ip, want string) {
				ok, r, err := l.AllowAsk(ctx, "token", ip, 2, 1)
				if err != nil || r != want || ok != (want == "") {
					t.Fatal(ok, r, err)
				}
			}
			ask("ip1", "")
			if mode == "transition" {
				server.Close()
			}
			ask("ip1", "rate_limited")
			ask("ip2", "")
			ask("ip3", "share_daily_limit_exceeded")
			for range 2 {
				if err := l.RecordPasswordFailure(ctx, "token", "ip1", 2, time.Minute); err != nil {
					t.Fatal(err)
				}
			}
			locked, n, err := l.CheckPasswordLock(ctx, "token", "ip1")
			if err != nil || !locked || n < 1 {
				t.Fatal(locked, n, err)
			}
			if locked, _, err = l.CheckPasswordLock(ctx, "token", "ip2"); err != nil || locked {
				t.Fatal(locked, err)
			}
			now := time.Now().Add(2 * time.Minute)
			l.now = func() time.Time { return now }
			if mode == "redis" {
				server.FastForward(2 * time.Minute)
			}
			if locked, _, err = l.CheckPasswordLock(ctx, "token", "ip1"); locked || err != nil {
				t.Fatal(locked, err)
			}
		})
	}
}
