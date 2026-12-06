package domain

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Scope 决定“哪些请求可以共享同一片缓存池”。
// 这里不是 query 本身，而是缓存的隔离边界。
type ExactScope struct {
	CollectionVersion    string
	StrategyProfile      string
	MetadataFilterDigest string
	PermissionDigest     string
	TenantID             uint64
	KBIDs                []uint64
	StrategyVersion      string
	QueryType            string
}

// Normalize 对 Scope 做标准化：排序并去重 KBIDs，去除字段前后空白。
// 确保 [1,2] 和 [2,1] 等价 scope 生成同一组 key。
func (s ExactScope) Normalize() ExactScope {
	// 先排序再去重，是为了让 [1,2] 和 [2,1] 这种等价 scope 生成同一组 key。
	normalized := ExactScope{
		CollectionVersion:    s.CollectionVersion,
		StrategyProfile:      s.StrategyProfile,
		MetadataFilterDigest: s.MetadataFilterDigest,
		PermissionDigest:     s.PermissionDigest,
		TenantID:             s.TenantID,
		KBIDs:                append([]uint64(nil), s.KBIDs...),
		StrategyVersion:      strings.TrimSpace(s.StrategyVersion),
		QueryType:            strings.TrimSpace(s.QueryType),
	}
	sort.Slice(normalized.KBIDs, func(i, j int) bool {
		return normalized.KBIDs[i] < normalized.KBIDs[j]
	})
	deduped := normalized.KBIDs[:0]
	var last uint64
	for i, kbID := range normalized.KBIDs {
		if i == 0 || kbID != last {
			deduped = append(deduped, kbID)
			last = kbID
		}
	}
	normalized.KBIDs = deduped
	return normalized
}

// Validate 校验 Scope 的必填字段：TenantID、KBIDs、StrategyVersion、QueryType 均不能为空。
func (s ExactScope) Validate() error {
	normalized := s.Normalize()
	if strings.TrimSpace(s.PermissionDigest) == "" || strings.TrimSpace(s.CollectionVersion) == "" || strings.TrimSpace(s.StrategyProfile) == "" || strings.TrimSpace(s.MetadataFilterDigest) == "" {
		return fmt.Errorf("缺少缓存隔离维度")
	}
	if len(normalized.KBIDs) > 0 && normalized.KBIDs[0] == 0 {
		return fmt.Errorf("知识库编号无效")
	}
	if normalized.TenantID == 0 {
		return fmt.Errorf("tenant_id must be > 0")
	}
	if len(normalized.KBIDs) == 0 {
		return fmt.Errorf("kb_ids must not be empty")
	}
	if normalized.StrategyVersion == "" {
		return fmt.Errorf("strategy_version must not be empty")
	}
	if normalized.QueryType == "" {
		return fmt.Errorf("query_type must not be empty")
	}
	return nil
}

// CacheHit 为当前请求提供不可变的检索快照和条件续期操作。
type CacheHit struct {
	EntryID string
	Payload []byte
	Touch   func(context.Context) error
}

// CachePort 只接受已授权且带内容版本的精确作用域。
type CachePort interface {
	Version(context.Context, uint64, []uint64, map[uint64]string) (string, error)
	Get(context.Context, ExactScope, string, int) (*CacheHit, error)
	Put(context.Context, ExactScope, string, int, []byte) error
}

// Digest 对结构化数据计算稳定指纹，JSON 序列化会按键排序。
func CacheDigest(value any) (string, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}
