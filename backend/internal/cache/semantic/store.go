// Package semantic 提供基于语义相似度的缓存能力。
//
// 主要能力：
//   - 语义缓存存储：将检索结果按 scope（租户+知识库+策略版本+查询类型）隔离缓存
//   - 候选查询：从缓存中召回最近的候选条目，供上层做相似度匹配
//   - 热点续期：命中缓存时刷新 TTL 和命中计数
//   - 按知识库清理：知识库变更时反向索引清理关联缓存
//
// 典型使用场景：RAG 检索前先查语义缓存，命中则跳过向量检索。
package semantic

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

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
	return &Store{
		client: client,
		now: func() time.Time {
			return time.Now().UTC()
		},
	}
}

// Put 写入一条语义缓存条目。
// scope 决定缓存隔离边界，entry 为缓存内容，ttl 为过期时间，maxEntries 为该 scope 下最大条目数。
// 超过上限时自动淘汰更旧的 entry。入参均需通过各自的 Validate 校验。
func (s *Store) Put(ctx context.Context, scope Scope, entry *Entry, ttl time.Duration, maxEntries int) error {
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
	if err := entry.Validate(); err != nil {
		return err
	}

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
	if entry.EntryID == "" {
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
redis.call('ZADD',KEYS[2],ARGV[3],ARGV[4])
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

// GetCandidates 从指定 scope 召回最近的候选缓存条目。
// maxCandidates 为最大召回数量，返回结果按创建时间倒序排列。
func (s *Store) GetCandidates(ctx context.Context, scope Scope, maxCandidates int) (*LookupResult, error) {
	if s == nil || s.client == nil {
		return nil, fmt.Errorf("semantic cache store is not initialized")
	}
	if maxCandidates <= 0 {
		return nil, fmt.Errorf("max_candidates must be > 0")
	}
	if err := scope.Validate(); err != nil {
		return nil, err
	}

	normalizedScope := scope.Normalize()
	scopeKey, err := ScopeKey(normalizedScope)
	if err != nil {
		return nil, err
	}

	// 先从 scopeKey 里拿最近 N 个 entry_id，再逐个取 entry payload。
	entryIDs, err := s.client.ZRevRange(ctx, scopeKey, 0, int64(maxCandidates-1)).Result()
	if err != nil {
		return nil, err
	}
	entries := make([]*Entry, 0, len(entryIDs))
	for _, entryID := range entryIDs {
		entryKey, keyErr := EntryKey(entryID)
		if keyErr != nil {
			return nil, keyErr
		}
		payload, getErr := s.client.Get(ctx, entryKey).Bytes()
		if getErr != nil {
			if getErr == redis.Nil {
				// 仅当条目仍不存在时移除，避免误删并发回填的候选。
				if err := s.client.Eval(ctx, `if redis.call('EXISTS',KEYS[1])==0 then return redis.call('ZREM',KEYS[2],ARGV[1]) end return 0`, []string{entryKey, scopeKey}, entryID).Err(); err != nil {
					return nil, err
				}
				continue
			}
			return nil, getErr
		}
		entry, decodeErr := DecodeEntry(payload)
		if decodeErr != nil {
			return nil, decodeErr
		}
		entryScopeKey, err := ScopeKey(entry.Scope())
		if err != nil {
			return nil, err
		}
		if entryScopeKey == scopeKey {
			entries = append(entries, entry)
		}
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].CreatedAt.After(entries[j].CreatedAt)
	})

	return &LookupResult{
		Scope:          normalizedScope,
		Candidates:     entries,
		CandidateCount: len(entries),
	}, nil
}

// Touch 刷新缓存条目的 TTL 和命中计数（热点续期）。
// 同步延长候选集及反向索引的寿命，保留候选排序。
func (s *Store) Touch(ctx context.Context, entry *Entry, ttl time.Duration) error {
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
	updated, err := s.client.Eval(ctx, `
 if redis.call('GET',KEYS[1])~=ARGV[3] or not redis.call('ZSCORE',KEYS[2],ARGV[4]) then return 0 end
 redis.call('SET',KEYS[1],ARGV[1],'PX',ARGV[2])
 for i=3,#KEYS do redis.call('SADD',KEYS[i],KEYS[2]) end
 `+extendIndexes+`return 1`, keys, payload, ttl.Milliseconds(), old, entry.EntryID).Int()
	if err == nil && updated == 1 {
		*entry = next
	}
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
	entryIDs, err := s.client.ZRevRange(ctx, scopeKey, 0, -1).Result()
	if err != nil {
		return err
	}

	keys := make([]string, 0, len(entryIDs)+1)
	keys = append(keys, scopeKey)
	for _, entryID := range entryIDs {
		entryKey, keyErr := EntryKey(entryID)
		if keyErr != nil {
			return keyErr
		}
		keys = append(keys, entryKey)
	}
	if err := s.client.Del(ctx, keys...).Err(); err != nil {
		return err
	}
	return s.removeScopeKeyFromKBIndexes(ctx, normalizedScope.TenantID, normalizedScope.KBIDs, scopeKey)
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
		entryIDs, rangeErr := s.client.ZRevRange(ctx, scopeKey, 0, -1).Result()
		if rangeErr != nil && rangeErr != redis.Nil {
			return rangeErr
		}
		keys := make([]string, 0, len(entryIDs)+1)
		keys = append(keys, scopeKey)
		for _, entryID := range entryIDs {
			entryKey, keyErr := EntryKey(entryID)
			if keyErr != nil {
				return keyErr
			}
			keys = append(keys, entryKey)
		}
		if err := s.client.Del(ctx, keys...).Err(); err != nil {
			return err
		}
		scopeTenantID, scopeKBIDs := extractScopeIndexFields(scopeKey)
		if removeErr := s.removeScopeKeyFromKBIndexes(ctx, scopeTenantID, scopeKBIDs, scopeKey); removeErr != nil {
			return removeErr
		}
	}
	return s.client.SRem(ctx, indexKey, toInterfaceSlice(scopeKeys)...).Err()
}

func (s *Store) removeScopeKeyFromKBIndexes(ctx context.Context, tenantID uint64, kbIDs []uint64, scopeKey string) error {
	if tenantID == 0 || len(kbIDs) == 0 || strings.TrimSpace(scopeKey) == "" {
		return nil
	}
	for _, kbID := range kbIDs {
		indexKey, err := KnowledgeBaseScopeIndexKey(tenantID, kbID)
		if err != nil {
			return err
		}
		if err := s.client.SRem(ctx, indexKey, scopeKey).Err(); err != nil {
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

func toInterfaceSlice(values []string) []interface{} {
	if len(values) == 0 {
		return nil
	}
	out := make([]interface{}, 0, len(values))
	for _, value := range values {
		out = append(out, value)
	}
	return out
}
