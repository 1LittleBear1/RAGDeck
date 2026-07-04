package application

import (
	"context"
	"log"

	"interview-agents/internal/contexts/retrieval/domain"
)

// CacheDecorator 是 semantic cache 装饰器，包装 RetrieveCoreService。
//
// 设计位置：在 application 层，包裹 RetrieveCoreService.Retrieve。
// 行为：
//   - 检索前短路：若缓存命中，直接返回缓存结果，不执行检索。
//   - 检索后回填：若缓存未命中且检索结果未被证据门控拒绝，异步回填缓存。
//
// 第一轮迁移中，此装饰器仅作为设计存在，不替换现有 kb.Retrieve 中的 semantic cache 逻辑。
// 现有 semantic cache 外层短路位置保持不变。
type CacheDecorator struct {
	inner *RetrieveCoreService
	cache domain.CachePort
}

// NewCacheDecorator 创建 semantic cache 装饰器。
func NewCacheDecorator(inner *RetrieveCoreService, cache domain.CachePort) *CacheDecorator {
	return &CacheDecorator{
		inner: inner,
		cache: cache,
	}
}

// Retrieve 执行带 semantic cache 的检索。
// 1. 尝试缓存命中（检索前短路）
// 2. 未命中时执行实际检索
// 3. 检索后回填缓存（refusal 结果不回填）
func (d *CacheDecorator) Retrieve(ctx context.Context, intent domain.RetrieveIntent) (domain.RetrieveOutcome, error) {
	// 检索前短路：尝试缓存命中
	if d.cache != nil {
		hit, found, err := d.cache.Lookup(ctx, intent.ResolveFinalQuery(), intent)
		if err != nil {
			log.Printf("[CacheDecorator] cache lookup error: %v", err)
		} else if found {
			return domain.RetrieveOutcome{
				Candidates: hit.Candidates,
				Metrics: domain.RetrieveMetrics{
					SemanticCacheEnabled: true,
					SemanticCacheHit:     true,
				},
			}, nil
		}
	}

	// 执行实际检索
	outcome, err := d.inner.Retrieve(ctx, intent)
	if err != nil {
		return outcome, err
	}

	// 检索后回填：refusal 结果不回填
	if d.cache != nil && !outcome.IsRefused() && !outcome.IsEmpty() {
		go func() {
			bgCtx := context.Background()
			if backfillErr := d.cache.Backfill(bgCtx, intent.ResolveFinalQuery(), intent, outcome); backfillErr != nil {
				log.Printf("[CacheDecorator] cache backfill error: %v", backfillErr)
			}
		}()
	}

	return outcome, nil
}
