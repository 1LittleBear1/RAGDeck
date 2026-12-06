package semantic

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"
)

var shared atomic.Pointer[Store]

// SetDefaultStore 在服务启动时注入同一个存储供检索与变更路径使用。
func SetDefaultStore(store *Store) { shared.Store(store) }
func DefaultStore() *Store         { return shared.Load() }

const indexVersionKey = KeyPrefix + ":index_version"

func kbVersionKey(tenant, kb uint64) string {
	return fmt.Sprintf("%s:version:t%d:k%d", KeyPrefix, tenant, kb)
}

// CollectionVersion 读取全局索引及各知识库的版本，在检索和异步回填之间保持快照。
func (s *Store) CollectionVersion(ctx context.Context, tenant uint64, kbs []uint64, bindings any) (string, error) {
	if s == nil || s.client == nil {
		return "", fmt.Errorf("缓存存储未初始化")
	}
	keys := []string{indexVersionKey}
	for _, kb := range kbs {
		keys = append(keys, kbVersionKey(tenant, kb))
	}
	versions, err := s.client.MGet(ctx, keys...).Result()
	if err != nil {
		return "", err
	}
	return Digest([]any{bindings, versions})
}

// InvalidateKnowledgeBase 递增版本后清理全部关联范围，迟到的旧版本回填无法命中。
func InvalidateKnowledgeBase(ctx context.Context, tenant, kb uint64) error {
	s := DefaultStore()
	if s == nil || tenant == 0 {
		return nil
	}
	if kb == 0 {
		return fmt.Errorf("kb_id must be > 0")
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if err := s.client.Incr(ctx, kbVersionKey(tenant, kb)).Err(); err != nil {
		return fmt.Errorf("更新知识库缓存版本: %w", err)
	}
	return s.DeleteByKnowledgeBase(ctx, tenant, kb)
}

// InvalidateIndex 使所有租户的旧索引缓存不可达，数据按原 TTL 回收。
func InvalidateIndex(ctx context.Context) error {
	s := DefaultStore()
	if s == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	return s.client.Incr(ctx, indexVersionKey).Err()
}
