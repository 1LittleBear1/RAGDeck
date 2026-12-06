package native

import (
	"context"
	"errors"
	"github.com/milvus-io/milvus/client/v2/entity"
	"interview-agents/internal/config"
	"testing"
	"time"
)

func TestCapabilityCache(t *testing.T) {
	ctx := context.Background()
	cfg := config.DefaultBM25Config()
	s, err := buildSchema("docs", 8, cfg)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	now := time.Unix(1000, 0)
	var failure error
	cache := NewCapabilityCache(time.Minute, func() time.Time { return now }, func(context.Context, string) (*entity.Schema, error) { calls++; return s, failure })
	check := func(want bool, n int) {
		t.Helper()
		c, e := cache.Capability(ctx, "docs")
		if e != nil || c.HasNativeBM25 != want || calls != n {
			t.Fatalf("能力=%+v 调用=%d 错误=%v", c, calls, e)
		}
	}
	check(true, 1)
	check(true, 1)
	now = now.Add(time.Minute)
	check(true, 2)
	cache.Invalidate("docs")
	s.Functions[0].OutputFieldNames = []string{"other"}
	check(false, 3)
	cfg.Enabled = false
	s, err = buildSchema("docs", 8, cfg)
	if err != nil {
		t.Fatal(err)
	}
	s.Functions = []*entity.Function{entity.NewFunction().WithType(entity.FunctionTypeBM25).WithInputFields("content").WithOutputFields("sparse")}
	cache.Invalidate("docs")
	check(false, 4)
	s.Functions = nil
	cache.Invalidate("docs")
	failure = errors.New("探测失败")
	if _, err := cache.Capability(ctx, "docs"); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	failure = nil
	check(false, 6)
}
