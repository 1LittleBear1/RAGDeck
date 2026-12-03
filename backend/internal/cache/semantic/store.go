// Package semantic 保存按授权范围隔离的 C0 精确检索快照。
package semantic

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"interview-agents/internal/contexts/retrieval/domain"

	"github.com/redis/go-redis/v9"
)

// Store 语义缓存的 Redis 存储层，封装 scope 索引、entry 读写和容量控制。
type Store struct {
	client redis.Cmdable
	now    func() time.Time
}

// NewStore 创建语义缓存存储实例。
// client 为 Redis 客户端，内部使用 UTC 时间。
func NewStore(client redis.Cmdable) *Store {
	if client == nil {
		return nil
	}
	return &Store{
		client: client,
		now: func() time.Time {
			return time.Now().UTC()
		},
	}
}

// PutExact 写入一条规范化精确检索快照。
// scope 决定缓存隔离边界，entry 为缓存内容，ttl 为过期时间，maxEntries 为该 scope 下最大条目数。
// 超过上限时自动淘汰更旧的 entry。入参均需通过各自的 Validate 校验。
func (s *Store) PutExact(ctx context.Context, scope Scope, entry *Entry, ttl time.Duration, maxEntries int) error {
	if s == nil || s.client == nil {
		return fmt.Errorf("semantic cache store is not initialized")
	}
	if ttl <= 0 {
		return fmt.Errorf("ttl must be > 0")
	}
	if maxEntries <= 0 {
		return fmt.Errorf("max_entries must be > 0")
	}
	if err := scope.Validate(); err != nil {
		return err
	}
	if entry == nil {
		return fmt.Errorf("缓存条目为空")
	}
	entry.Query = domain.NormalizeExactCacheQuery(entry.Query)
	normalizedScope := scope.Normalize()
	entry.TenantID = normalizedScope.TenantID
	entry.KBIDs = append([]uint64(nil), normalizedScope.KBIDs...)
	entry.KBScope = joinUint64s(normalizedScope.KBIDs)
	entry.StrategyVersion = normalizedScope.StrategyVersion
	entry.QueryType = normalizedScope.QueryType
	entry.CollectionVersion = normalizedScope.CollectionVersion
	entry.StrategyProfile = normalizedScope.StrategyProfile
	entry.MetadataFilterDigest = normalizedScope.MetadataFilterDigest
	entry.PermissionDigest = normalizedScope.PermissionDigest

	now := s.now()
	{
		entryID, err := BuildEntryID(normalizedScope, entry.Query, entry.TopK)
		if err != nil {
			return err
		}
		entry.EntryID = entryID
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = now
	}
	entry.LastHitAt = now
	entry.ExpiresAt = now.Add(ttl)

	entryKey, err := EntryKey(entry.EntryID)
	if err != nil {
		return err
	}
	scopeKey, err := ScopeKey(normalizedScope)
	if err != nil {
		return err
	}
	payload, err := EncodeEntry(entry)
	if err != nil {
		return err
	}

	keys, err := indexKeys(normalizedScope, entryKey, scopeKey)
	if err != nil {
		return err
	}
	return s.client.Eval(ctx, putScript, keys, payload, ttl.Milliseconds(), entry.CreatedAt.UnixMilli(), entry.EntryID, maxEntries, KeyPrefix+":entry:").Err()
}

// 写入、淘汰及反向索引维护由 Redis 原子执行，共享索引的过期时间只延长。
const extendIndexes = `
for i=2,#KEYS do
 if redis.call('PTTL',KEYS[i]) < tonumber(ARGV[2]) then redis.call('PEXPIRE',KEYS[i],ARGV[2]) end
end
`
const putScript = `
redis.call('SET',KEYS[1],ARGV[1],'PX',ARGV[2])
local recent=redis.call('ZREVRANGE',KEYS[2],0,0,'WITHSCORES')
local score=tonumber(ARGV[3])
if #recent>0 then score=math.max(score,tonumber(recent[2])+1) end
redis.call('ZADD',KEYS[2],score,ARGV[4])
for i=3,#KEYS do redis.call('SADD',KEYS[i],KEYS[2]) end
local stale=redis.call('ZREVRANGE',KEYS[2],ARGV[5],-1)
for _,id in ipairs(stale) do
 redis.call('ZREM',KEYS[2],id)
 redis.call('DEL',ARGV[6]..id)
end
` + extendIndexes + `return 1`

func indexKeys(scope Scope, entryKey, scopeKey string) ([]string, error) {
	keys := []string{entryKey, scopeKey}
	for _, id := range scope.KBIDs {
		key, err := KnowledgeBaseScopeIndexKey(scope.TenantID, id)
		if err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	return keys, nil
}

// GetExact 通过一个精确条目键读取，并复核载荷与请求的隔离维度。
func (s *Store) GetExact(ctx context.Context, scope Scope, query string, topK int) (*Entry, error) {
	if s == nil || s.client == nil {
		return nil, fmt.Errorf("精确缓存未初始化")
	}
	id, err := BuildEntryID(scope, query, topK)
	if err != nil {
		return nil, err
	}
	key, err := EntryKey(id)
	if err != nil {
		return nil, err
	}
	raw, err := s.client.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	e, err := DecodeEntry(raw)
	if err != nil {
		return nil, err
	}
	actual, err := BuildEntryID(e.Scope(), e.Query, e.TopK)
	if err != nil {
		return nil, err
	}
	if actual != id || e.EntryID != id {
		return nil, fmt.Errorf("精确缓存指纹不匹配")
	}
	return e, nil
}

// TouchExact 使用读取时的序列化值进行条件续期，不改写调用者持有的对象。
// 同步延长共享索引寿命，保留插入顺序。
func (s *Store) TouchExact(ctx context.Context, entry *Entry, ttl time.Duration) error {
	if s == nil || s.client == nil {
		return fmt.Errorf("semantic cache store is not initialized")
	}
	if ttl <= 0 {
		return fmt.Errorf("ttl must be > 0")
	}
	if err := entry.Validate(); err != nil {
		return err
	}

	old, err := EncodeEntry(entry)
	if err != nil {
		return err
	}
	next := *entry
	next.LastHitAt = s.now()
	next.HitCount++
	next.ExpiresAt = next.LastHitAt.Add(ttl)
	payload, err := EncodeEntry(&next)
	if err != nil {
		return err
	}
	entryKey, err := EntryKey(entry.EntryID)
	if err != nil {
		return err
	}
	scopeKey, err := ScopeKey(entry.Scope())
	if err != nil {
		return err
	}
	keys, err := indexKeys(entry.Scope(), entryKey, scopeKey)
	if err != nil {
		return err
	}
	// 比较旧值后续期，避免复活已失效或被重新写入的条目。
	err = s.client.Eval(ctx, `
 if redis.call('GET',KEYS[1])~=ARGV[3] or not redis.call('ZSCORE',KEYS[2],ARGV[4]) then return 0 end
 redis.call('SET',KEYS[1],ARGV[1],'PX',ARGV[2])
 for i=3,#KEYS do redis.call('SADD',KEYS[i],KEYS[2]) end
 `+extendIndexes+`return 1`, keys, payload, ttl.Milliseconds(), old, entry.EntryID).Err()
	return err
}

// DeleteScope 删除指定 scope 下的所有缓存条目及其索引。
func (s *Store) DeleteScope(ctx context.Context, scope Scope) error {
	if s == nil || s.client == nil {
		return fmt.Errorf("semantic cache store is not initialized")
	}
	if err := scope.Validate(); err != nil {
		return err
	}

	normalizedScope := scope.Normalize()
	scopeKey, err := ScopeKey(normalizedScope)
	if err != nil {
		return err
	}
	return s.deleteIndexedScope(ctx, normalizedScope.TenantID, normalizedScope.KBIDs, scopeKey)
}

// deleteIndexedScope 在一个原子操作内清除条目和全部反向引用，避免并发写入产生孤儿键。
func (s *Store) deleteIndexedScope(ctx context.Context, tenant uint64, ids []uint64, scopeKey string) error {
	keys := []string{scopeKey}
	for _, id := range ids {
		k, err := KnowledgeBaseScopeIndexKey(tenant, id)
		if err != nil {
			return err
		}
		keys = append(keys, k)
	}
	return s.client.Eval(ctx, `for _,id in ipairs(redis.call('ZRANGE',KEYS[1],0,-1)) do redis.call('DEL',ARGV[1]..id) end
 redis.call('DEL',KEYS[1])
 for i=2,#KEYS do redis.call('SREM',KEYS[i],KEYS[1]) end
 return 1`, keys, KeyPrefix+":entry:").Err()
}

// DeleteByKnowledgeBase 按知识库维度清理所有关联的语义缓存。
// 通过反向索引（kb_scope_index）找到所有关联的 scope，逐个删除 entry 和索引。
func (s *Store) DeleteByKnowledgeBase(ctx context.Context, tenantID uint64, kbID uint64) error {
	if s == nil || s.client == nil {
		return fmt.Errorf("semantic cache store is not initialized")
	}
	indexKey, err := KnowledgeBaseScopeIndexKey(tenantID, kbID)
	if err != nil {
		return err
	}
	scopeKeys, err := s.client.SMembers(ctx, indexKey).Result()
	if err != nil {
		if err == redis.Nil {
			return nil
		}
		return err
	}
	if len(scopeKeys) == 0 {
		return nil
	}

	// 清理流程是：
	// 1. 先从 kb_scope_index 找到相关 scopeKey
	// 2. 再从每个 scopeKey 找到所有 entry
	// 3. 删除 scope 和 entry，并把反向索引也一起移除
	for _, scopeKey := range scopeKeys {
		tenant, ids := extractScopeIndexFields(scopeKey)
		if err := s.deleteIndexedScope(ctx, tenant, ids, scopeKey); err != nil {
			return err
		}
	}
	return nil
}

func extractScopeIndexFields(scopeKey string) (uint64, []uint64) {
	parts := strings.Split(strings.TrimSpace(scopeKey), ":")
	var (
		tenantID uint64
		kbIDs    []uint64
	)
	for _, part := range parts {
		if strings.HasPrefix(part, "t") {
			if parsed, err := strconv.ParseUint(strings.TrimPrefix(part, "t"), 10, 64); err == nil && parsed > 0 {
				tenantID = parsed
			}
		}
		if strings.HasPrefix(part, "k") {
			rawIDs := strings.Split(strings.TrimPrefix(part, "k"), "-")
			kbIDs = make([]uint64, 0, len(rawIDs))
			for _, rawID := range rawIDs {
				parsed, err := strconv.ParseUint(strings.TrimSpace(rawID), 10, 64)
				if err == nil && parsed > 0 {
					kbIDs = append(kbIDs, parsed)
				}
			}
		}
	}
	return tenantID, kbIDs
}
