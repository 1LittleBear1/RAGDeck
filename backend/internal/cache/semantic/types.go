package semantic

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"interview-agents/internal/contexts/retrieval/domain"
)

const (
	KeyPrefix        = "rag:semantic_cache"
	ResultPayloadTag = "retrieve_result_only"
)

// Scope 复用检索领域定义的隔离边界。
type Scope = domain.ExactScope

// Entry 是 Redis 中真正存储的一条语义缓存记录。
// 你可以把它理解成“一次历史检索结果的快照”。
type Entry struct {
	CollectionVersion    string          `json:"collection_version"`
	StrategyProfile      string          `json:"strategy_profile"`
	MetadataFilterDigest string          `json:"metadata_filter_digest"`
	PermissionDigest     string          `json:"permission_digest"`
	EntryID              string          `json:"entry_id"`
	TenantID             uint64          `json:"tenant_id"`
	KBScope              string          `json:"kb_scope"`
	KBIDs                []uint64        `json:"kb_ids"`
	StrategyVersion      string          `json:"strategy_version"`
	RetrieverVersion     string          `json:"retriever_version"`
	QueryType            string          `json:"query_type"`
	Query                string          `json:"query"`
	ResponsePayload      json.RawMessage `json:"response_payload"`
	ResultPayload        string          `json:"result_payload"`
	TopK                 int             `json:"top_k"`
	CreatedAt            time.Time       `json:"created_at"`
	ExpiresAt            time.Time       `json:"expires_at"`
	HitCount             int             `json:"hit_count"`
	LastHitAt            time.Time       `json:"last_hit_at"`
}

// Validate 校验 Entry 的完整性：Scope、Query、ResponsePayload、TopK 均需合法。
// 当前阶段只允许缓存 retrieve 结果（ResultPayload 为 "retrieve_result_only"）。
func (e *Entry) Validate() error {
	if e == nil {
		return fmt.Errorf("entry is nil")
	}
	scope := e.Scope()
	if err := scope.Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(e.Query) == "" {
		return fmt.Errorf("query must not be empty")
	}
	if len(e.ResponsePayload) == 0 {
		return fmt.Errorf("response_payload must not be empty")
	}
	if e.TopK <= 0 {
		return fmt.Errorf("top_k must be > 0")
	}
	if e.ResultPayload == "" {
		e.ResultPayload = ResultPayloadTag
	}
	// 当前阶段只允许缓存 retrieve 结果，不缓存最终 LLM answer。
	if e.ResultPayload != ResultPayloadTag {
		return fmt.Errorf("unsupported result_payload: %s", e.ResultPayload)
	}
	return nil
}

// Scope 从 Entry 中提取其所属的 Scope 信息。
func (e *Entry) Scope() Scope {
	return Scope{
		CollectionVersion:    e.CollectionVersion,
		StrategyProfile:      e.StrategyProfile,
		MetadataFilterDigest: e.MetadataFilterDigest,
		PermissionDigest:     e.PermissionDigest,
		TenantID:             e.TenantID,
		KBIDs:                append([]uint64(nil), e.KBIDs...),
		StrategyVersion:      e.StrategyVersion,
		QueryType:            e.QueryType,
	}
}
