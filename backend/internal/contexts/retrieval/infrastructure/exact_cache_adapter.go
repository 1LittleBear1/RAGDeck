package infrastructure

import (
	"context"
	"time"

	"interview-agents/internal/cache/semantic"
	"interview-agents/internal/contexts/retrieval/domain"
)

// ExactCacheAdapter 将精确快照读写与触碰续期映射到同一版本化存储。
type ExactCacheAdapter struct {
	Store *semantic.Store
	TTL   time.Duration
	Limit int
}

func (a ExactCacheAdapter) Put(ctx context.Context, s semantic.Scope, q string, k int, payload []byte) error {
	return a.Store.PutExact(ctx, s, &semantic.Entry{Query: q, TopK: k, ResponsePayload: payload}, a.TTL, a.Limit)
}

// Version 在本次请求读取时固定版本快照，回填时不会重取版本。
func (a ExactCacheAdapter) Version(ctx context.Context, tenant uint64, ids []uint64, bindings map[uint64]string) (string, error) {
	return a.Store.CollectionVersion(ctx, tenant, ids, bindings)
}

// Get 只暴露结果快照和比较旧值后续期的操作。
func (a ExactCacheAdapter) Get(ctx context.Context, s domain.ExactScope, q string, k int) (*domain.CacheHit, error) {
	e, err := a.Store.GetExact(ctx, s, q, k)
	if err != nil || e == nil {
		return nil, err
	}
	return &domain.CacheHit{EntryID: e.EntryID, Payload: e.ResponsePayload, Touch: func(ctx context.Context) error { return a.Store.TouchExact(ctx, e, a.TTL) }}, nil
}

// DefaultExactCache 使用服务启动时注入的存储。
func DefaultExactCache(ttl time.Duration, limit int) domain.CachePort {
	st := semantic.DefaultStore()
	if st == nil {
		return nil
	}
	return ExactCacheAdapter{Store: st, TTL: ttl, Limit: limit}
}
