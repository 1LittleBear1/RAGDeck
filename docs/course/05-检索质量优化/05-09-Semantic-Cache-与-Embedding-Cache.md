# 05-09 Semantic Cache 与 Embedding Cache

> **DDD 重构导航**：当前 HTTP 语义缓存短路仍在 `backend/api/handler/kb/semantic_cache_l2.go`，未迁入 `RetrieveCoreService`；未命中后才进入 `backend/internal/contexts/retrieval/application/retrieve_executor.go`。DDD 已定义 `domain.CachePort` 和 `application/cache_decorator.go` 作为目标边界，但不能把它写成当前线上调用链。查询向量缓存仍由 `backend/internal/milvus/storage/embedding_cache.go` 承担。

```mermaid
flowchart LR
  A["HTTP 请求"] --> B["Handler 语义缓存"]
  B -->|"命中"| C["直接返回"]
  B -->|"未命中"| D["RetrieveExecutor"] --> E["检索适配器/Milvus"] --> F["回填缓存"]
```

这一节讲两种缓存：Semantic Cache（语义缓存）和 Embedding Cache（向量化缓存）。它们都能降低成本和延迟，但缓存对象完全不同。Semantic Cache 缓的是一次检索结果快照；Embedding Cache 缓的是 query 的向量化结果。

## 1. 学完这一节你应该能看懂什么

| 能力 | 对应项目文件 |
|---|---|
| 看懂语义缓存查找流程 | `backend/api/handler/kb/semantic_cache_l2.go` |
| 看懂语义缓存 Redis 数据结构 | `backend/internal/cache/semantic/types.go`、`keys.go`、`store.go` |
| 看懂语义缓存 key 与 scope 隔离 | `backend/internal/cache/semantic/keys.go` |
| 看懂 query embedding 进程内缓存 | `backend/internal/milvus/storage/embedding_cache.go` |
| 看懂缓存管理页面 | `admin/src/components/admin/semantic-cache-page.tsx`、`embedding-cache-page.tsx` |
| 对照语义缓存教程 | `docs/docs_teach/TASK-001-semantic-cache.md`、`backend/docs/rag/semantic-cache-implementation-tutorial.md` |

## 2. 先用业务场景讲清楚它为什么存在

同一个租户反复问：“Spring AOP 失效原因有哪些？”

如果每次都重新 embedding、检索、融合、重排，成本和延迟都会浪费。Semantic Cache 可以发现“这个 query 和历史 query 语义很像，并且知识库、策略、query 类型、TopK 都一致”，于是直接复用历史 retrieve 结果。

但如果另一个租户问了类似问题，不能复用；如果策略版本变了，也不能复用；如果 TopK 不同，也不能复用。这就是缓存安全边界。

## 3. 先补齐必须懂的基础概念

Semantic Cache（语义缓存）缓存的是检索结果。它通过 query embedding 的余弦相似度判断新问题是否接近历史问题。

Embedding Cache（向量化缓存）缓存的是 query 到 embedding 向量的计算结果。它不缓存文档结果，也不应该用于文档入库。

Scope（缓存隔离范围）决定哪些请求可以共享同一片缓存池。本项目的 scope 包含 `tenant_id`、`kb_ids`、`strategy_version`、`query_type`。

TTL 是缓存有效期。命中后 `Touch` 会续期并更新命中次数。

## 4. 本项目真实功能链路总览

### 4.1 缓存架构图

```mermaid
flowchart TD
  A["Retrieve 请求"] --> B["semanticCacheBypassReason"]
  B --> C{"是否允许查缓存"}
  C -->|否| D["走正常检索"]
  C -->|是| E["生成 query embedding"]
  E --> F["Embedding Cache 可能命中"]
  F --> G["按 Scope 从 Redis 取候选"]
  G --> H["相似度 + top_k 校验"]
  H --> I{"命中"}
  I -->|是| J["反序列化 retrieve response"]
  I -->|否| D
```

### 4.2 Scope 隔离流程

```mermaid
flowchart TD
  A["tenant_id"] --> E["ScopeKey"]
  B["kb_ids 排序去重"] --> E
  C["strategy_version"] --> E
  D["query_type"] --> E
  E --> F["Redis 候选集合"]
  F --> G["entry_id"]
  G --> H["Entry payload"]
```

## 5. 本项目核心代码精读

文件：`backend/internal/cache/semantic/types.go`

```go
// Scope 决定“哪些请求可以共享同一片缓存池”。
// 这里故意不只用 query，因为相同问题在不同租户、知识库、策略下答案可能完全不同。
type Scope struct {
	TenantID        uint64
	KBIDs           []uint64
	StrategyVersion string
	QueryType       string
}

// Entry 是 Redis 中真正存储的一条语义缓存记录。
// 它缓存的是 retrieve 结果快照，不是最终 LLM answer；
// 如果缓存最终答案，证据门禁、引用和权限变化都会更难控制。
type Entry struct {
	EntryID          string          `json:"entry_id"`
	TenantID         uint64          `json:"tenant_id"`
	KBScope          string          `json:"kb_scope"`
	KBIDs            []uint64        `json:"kb_ids"`
	StrategyVersion  string          `json:"strategy_version"`
	RetrieverVersion string          `json:"retriever_version"`
	QueryType        string          `json:"query_type"`
	Query            string          `json:"query"`
	QueryEmbedding   []float32       `json:"query_embedding"`
	ResponsePayload  json.RawMessage `json:"response_payload"`
	ResultPayload    string          `json:"result_payload"`
	TopK             int             `json:"top_k"`
	CreatedAt        time.Time       `json:"created_at"`
	ExpiresAt        time.Time       `json:"expires_at"`
	HitCount         int             `json:"hit_count"`
	LastHitAt        time.Time       `json:"last_hit_at"`
}
```

文件：`backend/api/handler/kb/semantic_cache_l2.go`

```go
// semanticCacheBypassReason 集中定义哪些请求不能查缓存。
// 这个函数是缓存安全闸门：debug、无租户、无策略版本、影子实验都不能直接复用历史结果。
func semanticCacheBypassReason(input semanticCacheLookupInput) string {
	if !config.Global.RAG.FeatureFlags.EnableSemanticCache {
		return "disabled"
	}
	if strings.TrimSpace(input.Query) == "" {
		return "empty_query"
	}
	if input.DebugRequested {
		return "debug_request"
	}
	if input.TenantID == 0 {
		return "authorization_abnormal"
	}
	if input.TopK <= 0 || len(input.KBIDs) == 0 {
		return "contract_incomplete"
	}
	if strings.TrimSpace(input.QueryType) == "" || strings.TrimSpace(input.StrategyVersion) == "" {
		return "contract_incomplete"
	}
	if strings.EqualFold(strings.TrimSpace(input.ExperimentDecision.Group), experiment.GroupShadow) {
		return "high_risk_experiment"
	}
	return ""
}
```

## 6. 专业字段和设计细节拆解

| 概念 | 缓存对象 | 风险边界 |
|---|---|---|
| Semantic Cache | retrieve response payload | 不能跨租户、知识库、策略、query type |
| Embedding Cache | query embedding 向量 | 只用于在线 query，不用于文档入库 |
| `top_k` | 返回条数契约 | 不同 TopK 不复用 |
| `strategy_version` | 检索策略版本 | 策略不同结果不可复用 |
| `query_type` | 问题类型 | Adaptive RAG 后不同类型策略不同 |
| `ResultPayloadTag` | 只缓存 retrieve 结果 | 不缓存最终答案 |

Embedding Cache 的关键边界是“query embedding vs document embedding”。文档入库的 embedding 不能走这个热点缓存，否则会把批量入库工作负载和在线 query 缓存混在一起。

## 7. 当时 AI 为什么可能会这样设计

Semantic Cache 使用 scope 而不是全局相似度，是为了防止跨租户、跨知识库、跨策略污染。TopK 精确匹配是保守设计：结果条数不同会影响下游回答上下文。

Embedding Cache 使用进程内小缓存和 `singleflight`，是为了压低高频重复 query 的 embedding 延迟，同时避免 Redis 化带来的复杂度。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

```text
请阅读 `backend/api/handler/kb/semantic_cache_l2.go`、`backend/internal/cache/semantic/*` 和 `backend/internal/milvus/storage/embedding_cache.go`。
我要调整语义缓存，让相同 scope 下 TopK=5 可以复用 TopK=10 的前 5 条。
请先输出：
1. 当前为什么采用 exact top_k；
2. 放宽复用会带来哪些错误答案风险；
3. response payload 如何安全裁剪；
4. Debug Trace 和 hit reason 如何记录；
5. 需要哪些单测和灰度策略。
```

## 9. 如何检查 AI 写得对不对

| 检查项 | 为什么重要 |
|---|---|
| 是否校验 tenant/kb/strategy/query_type | 防止缓存污染 |
| 是否保留 TopK 契约 | 防止结果规模不一致 |
| 是否不缓存最终 LLM answer | 防止答案陈旧和引用不一致 |
| 是否过滤 payload 中的 KBID | 防止权限越界 |
| Embedding Cache 是否只处理单 query | 防止入库向量污染 |
| 是否记录 hit/miss/bypass reason | 排障命中率需要 |

## 10. 常见问题和排障方法

现象：相似问题没有命中缓存。  
看 bypass reason、scope 是否一致、TopK 是否一致、相似度是否低于阈值。

现象：缓存命中但结果为空。  
检查 payload 反序列化和 `sanitizeSemanticCacheItems`，可能被 KB 权限过滤掉了。

现象：Embedding Cache 命中率低。  
它只缓存完全相同的单 query embedding，不是语义相似缓存；语义相似由 Semantic Cache 负责。

## 11. 本节总结和练习

三个要点：

1. Semantic Cache 缓检索结果，Embedding Cache 缓 query 向量。
2. 缓存安全边界比命中率更重要。
3. 命中、未命中、绕过都要可解释。

练习：

1. 阅读 `keys.go`，手算一个 scope key 的组成。
2. 阅读 `embedding_cache.go`，解释为什么 batch 请求会绕过缓存。
3. 让 AI 设计 TopK 可降级复用方案，再用本节检查表审查。
