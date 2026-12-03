package infrastructure

import (
	"context"
	"testing"
	"time"

	"interview-agents/internal/cache/semantic"
	"interview-agents/internal/contexts/retrieval/domain"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestExactCacheAdapterPreservesImmutableHit(t *testing.T) {
	srv := miniredis.RunT(t)
	cl := redis.NewClient(&redis.Options{Addr: srv.Addr()})
	t.Cleanup(func() {
		if err := cl.Close(); err != nil {
			t.Error(err)
		}
	})
	a := ExactCacheAdapter{Store: semantic.NewStore(cl), TTL: time.Minute, Limit: 3}
	s := domain.ExactScope{TenantID: 1, KBIDs: []uint64{5}, StrategyVersion: "s", QueryType: "fast", StrategyProfile: "standard", PermissionDigest: "perm", CollectionVersion: "v", MetadataFilterDigest: "none"}
	ctx := context.Background()
	if err := a.Put(ctx, s, "Ｘ？", 2, []byte("{}")); err != nil {
		t.Fatal(err)
	}
	hit, err := a.Get(ctx, s, "x", 2)
	if err != nil || hit == nil {
		t.Fatal(hit, err)
	}
	if err := a.Put(ctx, s, "x", 2, []byte("[]")); err != nil {
		t.Fatal(err)
	}
	if err := hit.Touch(ctx); err != nil {
		t.Fatal(err)
	}
	next, err := a.Get(ctx, s, "x", 2)
	if err != nil || next == nil || string(next.Payload) != "[]" {
		t.Fatal(next, err)
	}
}
