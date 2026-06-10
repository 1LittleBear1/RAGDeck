package cache

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// SemanticCache 语义缓存 - 基于 Embedding 相似度实现查询结果复用
type SemanticCache struct {
	rdb          *redis.Client
	embeddingDim int
	similarityTh float64
	ttl          time.Duration
	enabled      bool
}

// CacheItem 缓存项
type CacheItem struct {
	QueryText      string          `json:"query_text"`
	QueryEmbedding []float64       `json:"query_embedding"`
	Results        json.RawMessage `json:"results"`
	CreatedAt      time.Time       `json:"created_at"`
	HitCount       int             `json:"hit_count"`
}

// NewSemanticCache 创建语义缓存实例
func NewSemanticCache(rdb *redis.Client, embeddingDim int, similarityTh float64, ttl time.Duration, enabled bool) *SemanticCache {
	return &SemanticCache{
		rdb:          rdb,
		embeddingDim: embeddingDim,
		similarityTh: similarityTh,
		ttl:          ttl,
		enabled:      enabled,
	}
}

// IsEnabled 返回缓存是否启用
func (c *SemanticCache) IsEnabled() bool {
	return c.enabled
}

// Get 查找缓存 - 遍历知识库下所有缓存 key，找相似度最高的
func (c *SemanticCache) Get(ctx context.Context, kbID string, queryEmbedding []float64) (*CacheItem, bool, error) {
	if !c.enabled {
		return nil, false, nil
	}

	pattern := fmt.Sprintf("rag:cache:%s:*", kbID)
	keys, err := c.rdb.Keys(ctx, pattern).Result()
	if err != nil {
		return nil, false, fmt.Errorf("semantic cache: failed to scan keys: %w", err)
	}
	if len(keys) == 0 {
		return nil, false, nil
	}

	var bestItem *CacheItem
	bestSim := c.similarityTh

	for _, key := range keys {
		data, err := c.rdb.HGetAll(ctx, key).Result()
		if err != nil || len(data) == 0 {
			continue
		}

		var cachedEmbedding []float64
		if err := json.Unmarshal([]byte(data["query_embedding"]), &cachedEmbedding); err != nil {
			continue
		}

		sim := cosineSimilarity(queryEmbedding, cachedEmbedding)
		if sim > bestSim {
			bestSim = sim
			item := &CacheItem{
				QueryText: data["query_text"],
				Results:   json.RawMessage(data["results"]),
			}
			if t, err := time.Parse(time.RFC3339, data["created_at"]); err == nil {
				item.CreatedAt = t
			}
			if hc, err := strconv.Atoi(data["hit_count"]); err == nil {
				item.HitCount = hc
			}
			bestItem = item
		}
	}

	if bestItem != nil {
		// 更新命中次数
		hk := fmt.Sprintf("rag:cache:%s:%x", kbID, hashEmbeddingPrefix(queryEmbedding))
		_ = c.rdb.HIncrBy(ctx, hk, "hit_count", 1)
		return bestItem, true, nil
	}

	return nil, false, nil
}

// Set 写入缓存
func (c *SemanticCache) Set(ctx context.Context, kbID string, queryText string, queryEmbedding []float64, results interface{}) error {
	if !c.enabled {
		return nil
	}

	resultsJSON, err := json.Marshal(results)
	if err != nil {
		return fmt.Errorf("semantic cache: failed to marshal results: %w", err)
	}

	embeddingJSON, err := json.Marshal(queryEmbedding)
	if err != nil {
		return fmt.Errorf("semantic cache: failed to marshal embedding: %w", err)
	}

	key := fmt.Sprintf("rag:cache:%s:%x", kbID, hashEmbeddingPrefix(queryEmbedding))

	item := map[string]interface{}{
		"query_text":      queryText,
		"query_embedding": string(embeddingJSON),
		"results":         string(resultsJSON),
		"created_at":      time.Now().Format(time.RFC3339),
		"hit_count":       0,
	}

	if err := c.rdb.HSet(ctx, key, item).Err(); err != nil {
		return fmt.Errorf("semantic cache: failed to hset: %w", err)
	}

	return c.rdb.Expire(ctx, key, c.ttl).Err()
}

// cosineSimilarity 计算两个向量的余弦相似度
// 返回值范围 [-1, 1]，值越接近 1 表示越相似
func cosineSimilarity(a, b []float64) float64 {
	if len(a) != len(b) {
		return 0.0
	}

	var dotProduct float64
	var normA float64
	var normB float64

	for i := 0; i < len(a); i++ {
		dotProduct += a[i] * b[i]
		normA += a[i] * a[i]
		normB += b[i] * b[i]
	}

	if normA == 0 || normB == 0 {
		return 0.0
	}

	return dotProduct / (math.Sqrt(normA) * math.Sqrt(normB))
}

// hashEmbeddingPrefix 取 Embedding 前 8 个值生成 key 前缀
func hashEmbeddingPrefix(embedding []float64) []byte {
	n := 8
	if len(embedding) < n {
		n = len(embedding)
	}
	var buf [32]byte
	for i := 0; i < n; i++ {
		bits := math.Float64bits(embedding[i])
		buf[i*4] = byte(bits >> 56)
		buf[i*4+1] = byte(bits >> 48)
		buf[i*4+2] = byte(bits >> 40)
		buf[i*4+3] = byte(bits >> 32)
	}
	return buf[:n*4]
}
