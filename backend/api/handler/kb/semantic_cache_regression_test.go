package kb

import (
	"context"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	semanticcache "interview-agents/internal/cache/semantic"
	"interview-agents/internal/config"
	"interview-agents/internal/model"
	"math"
	"testing"
)

// 历史缓存包的行为回归在实际使用的检索缓存路径上执行。
func TestCosineSimilarity(t *testing.T) {
	for _, tc := range []struct {
		vector []float32
		score  float64
		valid  bool
	}{
		{[]float32{1, 0, 0}, 1, true}, {[]float32{-1, 0, 0}, -1, true}, {[]float32{0, 1, 0}, 0, true}, {[]float32{1}, 0, false},
	} {
		score, ok := cosineSimilarity32([]float32{1, 0, 0}, tc.vector)
		if math.Abs(score-tc.score) > 0.001 || ok != tc.valid {
			t.Fatalf("相似度 %v, %v", score, ok)
		}
	}
}
func TestCosineSimilarity_ZeroVector(t *testing.T) {
	zero := []float32{0, 0, 0}
	other := []float32{1, 2, 3}
	for _, pair := range [][2][]float32{{zero, other}, {other, zero}} {
		score, ok := cosineSimilarity32(pair[0], pair[1])
		if score != 0 || ok {
			t.Fatalf("零向量得到 %v, %v", score, ok)
		}
	}
}

type cacheFixture struct {
	store    *semanticcache.Store
	input    semanticCacheLookupInput
	embedder *fakeSemanticCacheEmbedder
}

func newCacheFixture(t *testing.T) cacheFixture {
	t.Helper()
	saved := config.Global
	previous := semanticcache.DefaultStore()
	t.Cleanup(func() { config.Global = saved; semanticcache.SetDefaultStore(previous) })
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	store := semanticcache.NewStore(client)
	semanticcache.SetDefaultStore(store)
	config.Global.RAG.FeatureFlags.EnableSemanticCache = true
	config.Global.RAG.SemanticCache.TTLSeconds = 60
	config.Global.RAG.SemanticCache.MaxEntriesPerScope = 10
	config.Global.RAG.SemanticCache.MaxCandidates = 5
	config.Global.RAG.SemanticCache.SimilarityThreshold = 0.95
	return cacheFixture{store: store, input: semanticCacheLookupInput{TenantID: 9, KBIDs: []uint64{1}, StrategyVersion: "v1", QueryType: "general", Query: "什么是 RAG？", TopK: 1}, embedder: &fakeSemanticCacheEmbedder{vectors: [][]float64{{1, 0}}}}
}
func (f cacheFixture) write(t *testing.T) {
	t.Helper()
	i := f.input
	err := backfillSemanticCache(context.Background(), semanticCacheBackfillInput{TenantID: i.TenantID, KBIDs: i.KBIDs, Query: i.Query, QueryType: i.QueryType, StrategyVersion: i.StrategyVersion, TopK: i.TopK, ResultStatus: model.RetrieveResultStatusSuccess, Response: retrieveResponse{Items: []retrieveItem{{Content: "doc-1", Citation: citation{KBID: 1}}}}}, f.store, f.embedder)
	if err != nil {
		t.Fatal(err)
	}
}
func (f cacheFixture) read(t *testing.T) *semanticCacheHit {
	t.Helper()
	hit, _, err := trySemanticCacheHit(context.Background(), f.input, f.store, f.embedder)
	if err != nil {
		t.Fatal(err)
	}
	return hit
}
func TestNewSemanticCache(t *testing.T) {
	f := newCacheFixture(t)
	if f.store == nil || semanticCacheBypassReason(f.input) != "" {
		t.Fatal("启用状态异常")
	}
	config.Global.RAG.FeatureFlags.EnableSemanticCache = false
	if semanticCacheBypassReason(f.input) != "disabled" {
		t.Fatal("关闭状态异常")
	}
}
func TestSemanticCache_SetAndGet_Hit(t *testing.T) {
	f := newCacheFixture(t)
	f.write(t)
	hit := f.read(t)
	if hit == nil || len(hit.Response.Items) != 1 || hit.Response.Items[0].Content != "doc-1" {
		t.Fatalf("读取缓存结果: %+v", hit)
	}
}
func TestSemanticCache_Get_Miss_DifferentEmbedding(t *testing.T) {
	f := newCacheFixture(t)
	f.write(t)
	f.embedder.vectors = [][]float64{{0, 1}}
	if f.read(t) != nil {
		t.Fatal("正交向量不应命中")
	}
}
func TestSemanticCache_Get_Disabled(t *testing.T) {
	f := newCacheFixture(t)
	f.write(t)
	config.Global.RAG.FeatureFlags.EnableSemanticCache = false
	if f.read(t) != nil {
		t.Fatal("关闭缓存后仍然命中")
	}
	if reason := shouldSemanticCacheBackfill(semanticCacheBackfillInput{}); reason != "disabled" {
		t.Fatalf("未阻止回填: %s", reason)
	}
}
func TestSemanticCache_Get_EmptyKeySpace(t *testing.T) {
	f := newCacheFixture(t)
	if f.read(t) != nil {
		t.Fatal("空缓存不应命中")
	}
}
