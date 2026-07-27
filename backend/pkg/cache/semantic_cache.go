package cache

import (
	"context"
	"encoding/hex"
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

// Get 查找缓存 - 搜索目标桶 + 邻居桶（Hamming 距离 ≤1），找相似度最高的
// 返回: 缓存项, 是否命中, 最高相似度, 最佳匹配的原始query, 错误
func (c *SemanticCache) Get(ctx context.Context, kbID string, queryEmbedding []float64) (*CacheItem, bool, float64, string, error) {
	if !c.enabled {
		return nil, false, 0, "", nil
	}

	// ★ 分桶优化：搜目标桶 + Hamming 距离 1~2 邻居桶（共 37 桶 / 256 桶 = 14.5%）
	// 原理：语义相近的文本 Embedding 前 8 维符号大概率一致，≤2 位翻转涵盖大部分接近 0 的维度
	bucketTag := computeBucketTag(queryEmbedding)
	var allKeys []string
	for _, bucket := range neighborBuckets(bucketTag, 2) {
		pattern := fmt.Sprintf("rag:cache:%s:%s:*", kbID, bucket)
		keys, err := c.rdb.Keys(ctx, pattern).Result()
		if err != nil {
			return nil, false, 0, "", fmt.Errorf("semantic cache: failed to scan keys: %w", err)
		}
		allKeys = append(allKeys, keys...)
	}
	if len(allKeys) == 0 {
		return nil, false, 0, "", nil
	}

	var bestItem *CacheItem
	bestSim := c.similarityTh
	bestQuery := ""
	maxSim := 0.0

	for _, key := range allKeys {
		data, err := c.rdb.HGetAll(ctx, key).Result()
		if err != nil || len(data) == 0 {
			continue
		}

		var cachedEmbedding []float64
		if err := json.Unmarshal([]byte(data["query_embedding"]), &cachedEmbedding); err != nil {
			continue
		}

		sim := cosineSimilarity(queryEmbedding, cachedEmbedding)
		if sim > maxSim {
			maxSim = sim
			bestQuery = data["query_text"]
		}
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
		// 更新命中次数（key 格式与 Set 保持一致: rag:cache:{kbID}:{bucket}:{hash}）
		hk := fmt.Sprintf("rag:cache:%s:%s:%x", kbID, bucketTag, hashEmbeddingPrefix(queryEmbedding))
		_ = c.rdb.HIncrBy(ctx, hk, "hit_count", 1)
		return bestItem, true, maxSim, bestQuery, nil
	}

	return nil, false, maxSim, bestQuery, nil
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

	// key 格式: rag:cache:{kbID}:{bucket}:{hash}
	// bucket = 前 8 维符号标签（256 个桶），hash = 前 8 维高 4 字节 hex（唯一标识）
	bucketTag := computeBucketTag(queryEmbedding)
	key := fmt.Sprintf("rag:cache:%s:%s:%x", kbID, bucketTag, hashEmbeddingPrefix(queryEmbedding))

	item := map[string]interface{}{
		"query_text":      queryText,                       // 原始查询文本
		"query_embedding": string(embeddingJSON),           // 查询 Embedding
		"results":         string(resultsJSON),             // 查询结果
		"created_at":      time.Now().Format(time.RFC3339), // 创建时间
		"hit_count":       0,                               // 命中次数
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

// hashEmbeddingPrefix 取 Embedding 前 8 个值生成 key 唯一标识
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

// computeBucketTag 前 8 维符号分桶
// 原理：语义相近的文本 Embedding 前几维符号高度一致。
// 每维取正/负号 → 8 维共 256 个桶，均匀分布缓存条目。
// 当前 query 查缓存时搜目标桶 + 邻居桶，将无效计算量降低约 28 倍。
// 损失：某维接近 0 时符号可能翻转导致漏桶，邻居桶兜底覆盖。
func computeBucketTag(embedding []float64) string {
	n := 8
	if len(embedding) < n {
		n = len(embedding)
	}
	var tag byte
	for i := 0; i < n; i++ {
		if embedding[i] > 0 {
			tag |= 1 << i // 正数 → 第 i 位置 1
		}
		// 负数或零 → 第 i 位保持 0
	}
	// 用 2 位 hex 表示 8 位 bit，如 "1a", "00", "ff"
	buf := make([]byte, 1)
	buf[0] = tag
	return hex.EncodeToString(buf)
}

// neighborBuckets 返回目标桶 + 所有 Hamming 距离 ≤ maxDist 的邻居桶
// maxDist=1 → 9 桶, maxDist=2 → 37 桶, maxDist=3 → 93 桶
// 作用：当 embedding 某维接近 0 导致符号翻转时，邻居桶能兜底找到缓存
func neighborBuckets(hexTag string, maxDist int) []string {
	raw, _ := hex.DecodeString(hexTag)
	if len(raw) == 0 {
		return []string{hexTag}
	}
	tag := raw[0]

	set := map[string]bool{}
	// 遍历所有 256 个可能的桶标签，取 Hamming 距离 ≤ maxDist 的
	for b := 0; b < 256; b++ {
		if hammingDistance8(tag, byte(b)) <= maxDist {
			buf := []byte{byte(b)}
			set[hex.EncodeToString(buf)] = true
		}
	}

	result := make([]string, 0, len(set))
	for k := range set {
		result = append(result, k)
	}
	return result
}

// hammingDistance8 计算两个字节的 Hamming 距离（不同 bit 数）
func hammingDistance8(a, b byte) int {
	xor := a ^ b
	dist := 0
	for i := 0; i < 8; i++ {
		if xor&(1<<i) != 0 {
			dist++
		}
	}
	return dist
}
