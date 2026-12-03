package application

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"interview-agents/internal/auth"
	"interview-agents/internal/cache/semantic"
	"interview-agents/internal/contexts/retrieval/domain"
	"interview-agents/internal/contexts/retrieval/infrastructure"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func cacheFixture(t *testing.T) (CacheDecorator, context.Context, ExecuteSearchParams, *miniredis.Miniredis) {
	t.Helper()
	srv := miniredis.RunT(t)
	cl := redis.NewClient(&redis.Options{Addr: srv.Addr(), MaxRetries: -1, ContextTimeoutEnabled: true})
	t.Cleanup(func() {
		if err := cl.Close(); err != nil {
			t.Error(err)
		}
	})
	d := CacheDecorator{enabled: true, lookup: time.Second, backfill: time.Second, adapter: infrastructure.ExactCacheAdapter{Store: semantic.NewStore(cl), TTL: time.Hour, Limit: 30}}
	id := &auth.Identity{AuthType: auth.AuthTypeJWT, TenantID: 2, UserID: 3, Role: "reader"}
	p := ExecuteSearchParams{Query: "  ＧａＮ－１４０Ｗ 保价？！", TopK: 3, TenantID: 2, AuthorizedKBIDs: []uint64{4}, Targets: []RetrieveTargetSpec{{Collection: "kb", KBIDs: []uint64{4}}}, Profile: domain.StrategyProfileSpec{Name: "standard"}, ReleaseVersion: "release", QueryType: "general"}
	return d, auth.WithIdentity(context.Background(), id), p, srv
}

// 等待已经提交的后台工作，避免用固定睡眠猜测写入时间。
func drainCache(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for len(cacheSlots) > 0 {
		if time.Now().After(deadline) {
			t.Fatal("后台回填未退出")
		}
		time.Sleep(time.Millisecond)
	}
}
func TestExactCacheEndToEnd(t *testing.T) {
	d, ctx, p, _ := cacheFixture(t)
	realCalls, embeddingCalls := 0, 0
	run := func(context.Context, ExecuteSearchParams) (*SearchResult, error) {
		realCalls++
		embeddingCalls++
		return &SearchResult{Documents: []*SearchDocument{{ID: "chunk", Content: "保价条款", MetaData: map[string]any{"document_id": uint64(1<<60) + 1}}}}, nil
	}
	query := func(ctx context.Context, x ExecuteSearchParams, want string) *SearchResult {
		t.Helper()
		r, e := d.Search(ctx, x, run)
		if e != nil || r == nil || r.Metrics.SemanticCacheReason != want {
			t.Fatalf("期望 %s，实际 %+v %v", want, r, e)
		}
		r.ConfirmVisibleEvidence(true)
		drainCache(t)
		return r
	}
	query(ctx, p, "miss")
	p.Query = "gan-140w 保价"
	r := query(ctx, p, "hit_exact")
	if realCalls != 1 || embeddingCalls != 1 || r.Documents[0].MetaData["document_id"] != uint64(1<<60)+1 || r.Metrics.SemanticCacheSimilarity != 1 {
		t.Fatal(realCalls, embeddingCalls, r)
	}
	for _, change := range []func(*ExecuteSearchParams){func(x *ExecuteSearchParams) { x.Profile.Name = "strict_policy" }, func(x *ExecuteSearchParams) {
		x.MetadataFilter = domain.CompiledMetadataFilter{Applied: true, Digest: "f"}
	}, func(x *ExecuteSearchParams) { x.TopK++ }, func(x *ExecuteSearchParams) { x.ExperimentDecision.Group = "candidate" }, func(x *ExecuteSearchParams) { x.UseHybrid = true }, func(x *ExecuteSearchParams) {
		x.AuthorizedKBIDs = []uint64{5}
		x.Targets = []RetrieveTargetSpec{{Collection: "kb", KBIDs: []uint64{5}}}
	}, func(x *ExecuteSearchParams) { x.Query = "gan-65w 保价" }, func(x *ExecuteSearchParams) {
		x.Targets = []RetrieveTargetSpec{{Collection: "kb2", KBIDs: []uint64{4}}}
	}} {
		x := p
		change(&x)
		query(ctx, x, "miss")
	}
	for _, q := range []string{"2025年双11退货", "2026年双11退货", "未拆封能否退货", "已拆封能否退货", "7天退货", "15天退货"} {
		x := p
		x.Query = q
		query(ctx, x, "miss")
	}
	id := *auth.GetIdentity(ctx)
	id.Permissions = []string{"different"}
	query(auth.WithIdentity(ctx, &id), p, "miss")
	id.TenantID++
	x := p
	x.TenantID = id.TenantID
	query(auth.WithIdentity(ctx, &id), x, "miss")
	previous := semantic.DefaultStore()
	semantic.SetDefaultStore(d.adapter.(infrastructure.ExactCacheAdapter).Store)
	defer semantic.SetDefaultStore(previous)
	if err := semantic.InvalidateKnowledgeBase(ctx, 2, 4); err != nil {
		t.Fatal(err)
	}
	query(ctx, p, "miss")
	query(ctx, p, "hit_exact")
}
func TestExactCacheWriteAndBypassGates(t *testing.T) {
	d, ctx, p, srv := cacheFixture(t)
	for i, reason := range []string{"refused", "empty", "error", "degraded", "not_visible", "debug_bypass", "force_refresh", "disabled", "invalid_scope", "dynamic_bypass"} {
		t.Run(reason, func(t *testing.T) {
			x := p
			x.Query = fmt.Sprint(i)
			copyD := d
			run := func(context.Context, ExecuteSearchParams) (*SearchResult, error) {
				r := &SearchResult{Documents: []*SearchDocument{{Content: "条款"}}}
				switch reason {
				case "refused":
					r.Metrics.EvidenceGateResult = EvidenceGateResultRefused
				case "empty":
					r.Documents = nil
				case "error":
					return nil, errors.New("引擎故障")
				case "degraded":
					r.Metrics.EvidenceGateError = "gate_error"
				}
				return r, nil
			}
			switch reason {
			case "debug_bypass":
				x.Debug = true
			case "force_refresh":
				x.ForceRefresh = true
			case "disabled":
				x.DisableCache = true
			case "invalid_scope":
				x.AuthorizedKBIDs = nil
			case "dynamic_bypass":
				copyD.agentic = true
				x.RetrievalMode = domain.RetrievalModeAgentic
			}
			r, err := copyD.Search(ctx, x, run)
			if (err != nil) != (reason == "error") {
				t.Fatal(err)
			}
			r.ConfirmVisibleEvidence(reason != "not_visible")
			drainCache(t)
			if len(srv.Keys()) != 0 {
				t.Fatal(reason, srv.Keys())
			}
			if i >= 5 && r.Metrics.SemanticCacheReason != reason {
				t.Fatal(r.Metrics.SemanticCacheReason)
			}
		})
	}
	for _, why := range []string{"lookup_error", "lookup_timeout"} {
		d2 := d
		if why == "lookup_error" {
			srv.SetError("ERR test")
		} else {
			srv.SetError("")
			d2.lookup = time.Nanosecond
		}
		r, err := d2.Search(ctx, p, func(context.Context, ExecuteSearchParams) (*SearchResult, error) {
			return &SearchResult{Documents: []*SearchDocument{{Content: "回源"}}}, nil
		})
		if err != nil || r.Documents[0].Content != "回源" || r.Metrics.SemanticCacheReason != why {
			t.Fatal(why, r, err)
		}
		r.ConfirmVisibleEvidence(true)
		drainCache(t)
	}
	for _, k := range srv.Keys() {
		if strings.Contains(k, ":entry:") {
			t.Fatal("错误回填", k)
		}
	}
}

func TestExactCacheBackgroundBudget(t *testing.T) {
	d, ctx, _, _ := cacheFixture(t)
	d.backfill = 5 * time.Second
	release := make(chan struct{})
	parent, cancel := context.WithCancel(ctx)
	cancel()
	entered := make(chan struct{}, cap(cacheSlots))
	done := make(chan struct{}, cap(cacheSlots))
	for i := 0; i < cap(cacheSlots); i++ {
		d.async(parent, func(bg context.Context) error {
			if bg.Err() != nil {
				t.Error("后台工作继承了已取消的请求")
			}
			if _, ok := bg.Deadline(); !ok {
				t.Error("后台工作缺少超时")
			}
			entered <- struct{}{}
			select {
			case <-release:
			case <-bg.Done():
			}
			done <- struct{}{}
			return nil
		})
	}
	for i := 0; i < cap(cacheSlots); i++ {
		select {
		case <-entered:
		case <-time.After(time.Second):
			t.Fatal("后台槽位未就绪")
		}
	}
	extra := make(chan struct{}, 1)
	d.async(ctx, func(context.Context) error { extra <- struct{}{}; return nil })
	close(release)
	for i := 0; i < cap(cacheSlots); i++ {
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("有界后台工作没有退出")
		}
	}
	drainCache(t)
	select {
	case <-extra:
		t.Fatal("满载时仍创建了新任务")
	default:
	}
}

func TestExactCacheIOTimeout(t *testing.T) {
	ready := make(chan struct{})
	release := make(chan struct{})
	// 停止响应以验证真实 TCP 读超时，不依赖模拟 Redis 立即返回错误。
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		conn, e := ln.Accept()
		if e != nil {
			return
		}
		defer func() {
			if e := conn.Close(); e != nil {
				t.Error(e)
			}
		}()
		close(ready)
		<-release
	}()
	defer func() {
		close(release)
		if err := ln.Close(); err != nil {
			t.Error(err)
		}
	}()
	d, ctx, p, _ := cacheFixture(t)
	cl := redis.NewClient(&redis.Options{Addr: ln.Addr().String(), ContextTimeoutEnabled: true, MaxRetries: -1})
	defer func() {
		if err := cl.Close(); err != nil {
			t.Error(err)
		}
	}()
	d.adapter = infrastructure.ExactCacheAdapter{Store: semantic.NewStore(cl), TTL: time.Hour, Limit: 5}
	d.lookup = 50 * time.Millisecond
	start := time.Now()
	out, err := d.Search(ctx, p, func(context.Context, ExecuteSearchParams) (*SearchResult, error) {
		return &SearchResult{Documents: []*SearchDocument{{Content: "回源"}}}, nil
	})
	if err != nil || out.Metrics.SemanticCacheReason != "lookup_timeout" || time.Since(start) > time.Second {
		t.Fatalf("故障回退结果 %v %v，耗时 %v", out, err, time.Since(start))
	}
	select {
	case <-ready:
	default:
		t.Fatal("未测试到 TCP 阻塞")
	}
}
