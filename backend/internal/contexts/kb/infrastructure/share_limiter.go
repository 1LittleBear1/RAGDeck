package infrastructure

import (
	"context"
	"errors"
	"github.com/redis/go-redis/v9"
	"log"
	"strconv"
	"sync"
	"time"
)

type limitEntry struct {
	n     int
	until time.Time
}
type ShareLimiter struct {
	client    *redis.Client
	mu        sync.Mutex
	entries   map[string]limitEntry
	nextSweep time.Time
	warnOnce  sync.Once
	now       func() time.Time
}

func NewShareLimiter(client *redis.Client) *ShareLimiter {
	return &ShareLimiter{client: client, entries: make(map[string]limitEntry), now: time.Now}
}
func (l *ShareLimiter) warn() {
	l.warnOnce.Do(func() { log.Print("分享限流 Redis 不可用，启用进程内保护") })
}

// 两个额度一起扣减，拒绝请求不消耗另一维额度。
var askQuota = redis.NewScript(`local ip=tonumber(redis.call('GET',KEYS[1]) or 0)
local day=tonumber(redis.call('GET',KEYS[2]) or 0)
if ip>=tonumber(ARGV[1]) then return 1 end
if day>=tonumber(ARGV[2]) then return 2 end
if redis.call('INCR',KEYS[1])==1 then redis.call('PEXPIRE',KEYS[1],60000) end
if redis.call('INCR',KEYS[2])==1 then redis.call('PEXPIRE',KEYS[2],ARGV[3]) end
return 0`)

func (l *ShareLimiter) entry(k string, now time.Time) limitEntry {
	v := l.entries[k]
	if !now.Before(v.until) {
		v = limitEntry{}
		delete(l.entries, k)
	}
	return v
}
func (l *ShareLimiter) sweep(now time.Time) {
	if now.Before(l.nextSweep) {
		return
	}
	for k, v := range l.entries {
		if !now.Before(v.until) {
			delete(l.entries, k)
		}
	}
	l.nextSweep = now.Add(time.Minute)
}
func (l *ShareLimiter) AllowAsk(ctx context.Context, hash, ip string, daily, minute int) (bool, string, error) {
	now := l.now().UTC()
	end := now.Truncate(24 * time.Hour).Add(24 * time.Hour)
	prefix := "share:{" + hash + "}:"
	ik, dk := prefix+"ip:"+ip, prefix+now.Format("20060102")
	if l.client != nil {
		n, err := askQuota.Run(ctx, l.client, []string{ik, dk}, minute, daily, max(int64(1), end.Sub(now).Milliseconds())).Int()
		if err == nil {
			switch n {
			case 1:
				return false, "rate_limited", nil
			case 2:
				return false, "share_daily_limit_exceeded", nil
			}
		} else {
			l.warn()
		}
	} else {
		l.warn()
	}
	if err := ctx.Err(); err != nil {
		return false, "", err
	}
	// 同步本机已放行请求，Redis 故障或恢复时也保留本进程的历史用量。
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sweep(now)
	i, d := l.entry(ik, now), l.entry(dk, now)
	if i.n >= minute {
		return false, "rate_limited", nil
	}
	if d.n >= daily {
		return false, "share_daily_limit_exceeded", nil
	}
	if i.n == 0 {
		i.until = now.Add(time.Minute)
	}
	i.n++
	d.n++
	d.until = end
	l.entries[ik] = i
	l.entries[dk] = d
	return true, "", nil
}
func passwordKey(hash, ip string) string { return "share:{" + hash + "}:password:" + ip }
func (l *ShareLimiter) CheckPasswordLock(ctx context.Context, hash, ip string) (bool, int, error) {
	k := passwordKey(hash, ip)
	var remaining time.Duration
	if l.client != nil {
		v, err := l.client.Get(ctx, k).Result()
		if err == nil && v == "locked" {
			ttl, err := l.client.PTTL(ctx, k).Result()
			if err != nil {
				// 已经读到锁，剩余时长暂不可读时仍然执行冷却。
				l.warn()
				return true, 1, nil
			}
			return true, max(1, int(ttl.Seconds())+1), nil
		}
		if err != nil && !errors.Is(err, redis.Nil) {
			l.warn()
		}
	} else {
		l.warn()
	}
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sweep(now)
	v := l.entry(k, now)
	if v.n < 0 {
		remaining = v.until.Sub(now)
		return true, int(remaining.Seconds()) + 1, nil
	}
	return false, 0, ctx.Err()
}

var failPassword = redis.NewScript(`local v=redis.call('GET',KEYS[1])
if v=='locked' then return 1 end
if tonumber(v or 0)+1>=tonumber(ARGV[1]) then redis.call('SET',KEYS[1],'locked','PX',ARGV[2]); return 1 end
redis.call('INCR',KEYS[1]);redis.call('PEXPIRE',KEYS[1],ARGV[2]);return 0`)

func (l *ShareLimiter) RecordPasswordFailure(ctx context.Context, hash, ip string, threshold int, window time.Duration) error {
	k := passwordKey(hash, ip)
	locked := false
	if l.client != nil {
		n, err := failPassword.Run(ctx, l.client, []string{k}, strconv.Itoa(threshold), window.Milliseconds()).Int()
		if err != nil {
			l.warn()
		} else {
			locked = n == 1
		}
	} else {
		l.warn()
	}
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sweep(now)
	v := l.entry(k, now)
	if v.n < 0 {
		return ctx.Err()
	}
	v.n++
	if locked || v.n >= threshold {
		v.n = -1
	}
	v.until = now.Add(window)
	l.entries[k] = v
	return ctx.Err()
}

var resetPassword = redis.NewScript(`if redis.call('GET',KEYS[1])~='locked' then redis.call('DEL',KEYS[1]) end; return 0`)

func (l *ShareLimiter) ResetPasswordFailure(ctx context.Context, hash, ip string) error {
	k := passwordKey(hash, ip)
	if l.client != nil {
		if err := resetPassword.Run(ctx, l.client, []string{k}).Err(); err != nil {
			l.warn()
		}
	} else {
		l.warn()
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.entry(k, l.now()).n >= 0 {
		delete(l.entries, k)
	}
	return ctx.Err()
}
