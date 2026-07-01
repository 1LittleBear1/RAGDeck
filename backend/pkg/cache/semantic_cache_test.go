package cache

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
)

func TestCosineSimilarity(t *testing.T) {
	// 相同向量 → 相似度 1.0
	a := []float64{1, 0, 0}
	b := []float64{1, 0, 0}
	assert.InDelta(t, 1.0, cosineSimilarity(a, b), 0.001)

	// 相反向量 → 相似度 -1.0
	c := []float64{-1, 0, 0}
	assert.InDelta(t, -1.0, cosineSimilarity(a, c), 0.001)

	// 正交向量 → 相似度 0.0
	d := []float64{0, 1, 0}
	assert.InDelta(t, 0.0, cosineSimilarity(a, d), 0.001)

	// 不同长度 → 0.0
	assert.InDelta(t, 0.0, cosineSimilarity(a, []float64{1}), 0.001)
}

func TestCosineSimilarity_ZeroVector(t *testing.T) {
	zero := []float64{0, 0, 0}
	nonZero := []float64{1, 2, 3}
	assert.InDelta(t, 0.0, cosineSimilarity(zero, nonZero), 0.001)
	assert.InDelta(t, 0.0, cosineSimilarity(nonZero, zero), 0.001)
}

func TestNewSemanticCache(t *testing.T) {
	mr, err := miniredis.Run()
	assert.NoError(t, err)
	defer mr.Close()

	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	cache := NewSemanticCache(rdb, 1536, 0.95, 24*time.Hour, true)

	assert.NotNil(t, cache)
	assert.True(t, cache.IsEnabled())

	cacheDisabled := NewSemanticCache(rdb, 1536, 0.95, 24*time.Hour, false)
	assert.False(t, cacheDisabled.IsEnabled())
}

func TestSemanticCache_SetAndGet_Hit(t *testing.T) {
	mr, err := miniredis.Run()
	assert.NoError(t, err)
	defer mr.Close()

	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	cache := NewSemanticCache(rdb, 3, 0.90, 24*time.Hour, true)

	ctx := context.Background()
	kbID := "kb-001"
	queryText := "什么是 RAG？"
	embedding := []float64{0.1, 0.2, 0.3}
	results := []map[string]interface{}{
		{"id": "doc-1", "text": "RAG 是检索增强生成"},
	}

	// 写入缓存
	err = cache.Set(ctx, kbID, queryText, embedding, results)
	assert.NoError(t, err)

	// 查找缓存 - 相同 Embedding 应该命中
	item, hit, _, _, err := cache.Get(ctx, kbID, embedding)
	assert.NoError(t, err)
	assert.True(t, hit)
	assert.Equal(t, queryText, item.QueryText)

	// 验证结果
	var cachedResults []map[string]interface{}
	err = json.Unmarshal(item.Results, &cachedResults)
	assert.NoError(t, err)
	assert.Equal(t, "doc-1", cachedResults[0]["id"])
}

func TestSemanticCache_Get_Miss_DifferentEmbedding(t *testing.T) {
	mr, err := miniredis.Run()
	assert.NoError(t, err)
	defer mr.Close()

	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	cache := NewSemanticCache(rdb, 3, 0.95, 24*time.Hour, true)

	ctx := context.Background()
	kbID := "kb-001"

	// 先写入一个
	err = cache.Set(ctx, kbID, "query1", []float64{0.1, 0.2, 0.3}, []string{"result1"})
	assert.NoError(t, err)

	// 查找一个完全不同的 embedding - 应该 miss
	_, hit, _, _, err := cache.Get(ctx, kbID, []float64{0.9, 0.8, 0.7})
	assert.NoError(t, err)
	assert.False(t, hit)
}

func TestSemanticCache_Get_Disabled(t *testing.T) {
	mr, err := miniredis.Run()
	assert.NoError(t, err)
	defer mr.Close()

	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	cache := NewSemanticCache(rdb, 3, 0.95, 24*time.Hour, false)

	ctx := context.Background()

	// 禁用的缓存 Get 应返回 nil, false
	_, hit, _, _, err := cache.Get(ctx, "kb-001", []float64{0.1, 0.2, 0.3})
	assert.NoError(t, err)
	assert.False(t, hit)

	// 禁用的缓存 Set 应返回 nil
	err = cache.Set(ctx, "kb-001", "query", []float64{0.1, 0.2, 0.3}, "result")
	assert.NoError(t, err)
}

func TestSemanticCache_Get_EmptyKeySpace(t *testing.T) {
	mr, err := miniredis.Run()
	assert.NoError(t, err)
	defer mr.Close()

	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	cache := NewSemanticCache(rdb, 3, 0.95, 24*time.Hour, true)

	ctx := context.Background()

	// 空 Redis 查找应返回 miss
	_, hit, _, _, err := cache.Get(ctx, "kb-empty", []float64{0.1, 0.2, 0.3})
	assert.NoError(t, err)
	assert.False(t, hit)
}
