# 05-05 Query Rewrite 与术语扩展

> **DDD 重构导航**：线上查询改写仍由 `backend/internal/milvus/retrieval/rewrite.go` 在混合检索链内执行，HTTP 入口经 `RetrieveExecutor` 和 `HybridRetrieverAdapter` 到达；DDD 契约在 `backend/internal/contexts/retrieval/domain/ports.go`，策略适配在 `infrastructure/policy_adapters.go`。`RetrieveCoreService.applyRewrite` 当前不是 HTTP 主链。

```mermaid
flowchart LR
  A["原问题"] --> B["RetrieveExecutor"] --> C["HybridRetrieverAdapter"] --> D["Query Rewrite"] --> E["Dense/Sparse 查询"]
```

这一节讲查询改写。Query Rewrite 不是把用户问题“美化一下”，而是在不丢失原问题的前提下，补齐缩写、别名、错拼和领域术语，让 Dense 和 Sparse 两路召回更容易命中正确证据。

## 1. 学完这一节你应该能看懂什么

| 能力 | 对应项目文件 |
|---|---|
| 看懂 Query Rewrite 请求和结果结构 | `backend/internal/milvus/retrieval/rewrite.go` |
| 看懂规则扩展、错拼修正、黑名单策略 | `backend/internal/milvus/retrieval/rewrite.go` |
| 看懂领域词典和模型辅助来源 | `backend/internal/milvus/retrieval/rewrite_sources.go` |
| 看懂 Rewrite 如何进入混合检索请求 | `backend/internal/milvus/retrieval/hybrid_search.go` |
| 看懂 Rewrite 单测 | `backend/internal/milvus/retrieval/rewrite_test.go` |
| 对照 L3/L6 教程 | `backend/docs/rag/kb-l3-query-rewrite-term-expansion-implementation-tutorial.md`、`backend/docs/rag/kb-l6-advanced-query-rewrite-implementation-tutorial.md` |

## 2. 先用业务场景讲清楚它为什么存在

用户问：“jvm stw 和 gc 调优怎么排查？”

文档里可能写的是：

```text
Java Virtual Machine Stop The World
Garbage Collection
G1 MaxGCPauseMillis
```

如果 Sparse 只按原 query 抽词，可能命中不足；如果 Dense 对缩写理解不稳定，也可能召回泛化内容。Rewrite 会把 `jvm` 扩成 `java virtual machine`，把 `gc` 扩成 `garbage collection`，同时保留原始 query，避免改写把用户意图改坏。

## 3. 先补齐必须懂的基础概念

Query Rewrite（查询改写）就是在检索前生成更适合召回的问题表达。

术语扩展，是把缩写、别名、领域词加入检索 query。例如 `mq` 扩成 `message queue`、`message broker`。

错拼修正，是把 `sprinboot` 改成 `springboot`。这对 Sparse 特别重要，因为拼错一个字符就可能完全不命中。

路由级改写，是 Dense 和 Sparse 可以使用不同 query。Sparse 往往更需要关键词扩展，Dense 有时保留自然语言表达更稳。

黑名单，是防止危险输入进入改写链路。例如包含 SQL 破坏词、URL、prompt injection 字样时，改写应跳过或阻断。

## 4. 本项目真实功能链路总览

### 4.1 Rewrite 架构图

```mermaid
flowchart TD
  A["OriginalQuery"] --> B["ControlledQueryRewriter"]
  B --> C{"黑名单检查"}
  C -->|命中| D["Strategy=blacklist, Skipped"]
  C -->|未命中| E["规则缩写/别名/错拼"]
  E --> F["领域词典 Domain Terms"]
  F --> G["可选模型辅助 Shadow"]
  G --> H["FinalQuery / DenseQuery / SparseQuery"]
```

### 4.2 Rewrite 进入检索流程

```mermaid
flowchart TD
  A["HybridSearchRequest"] --> B["applyControlledRewrite"]
  B --> C["OriginalQuery 保留"]
  B --> D["FinalQuery 更新"]
  B --> E["DenseQuery 更新"]
  B --> F["SparseQuery 更新"]
  D --> G["Dynamic TopK"]
  E --> H["Dense 召回"]
  F --> I["Sparse 抽词和召回"]
```

## 5. 本项目核心代码精读

文件：`backend/internal/milvus/retrieval/rewrite.go`

```go
// QueryRewriteResult 是改写链路和检索链路之间的契约。
// 它必须同时保留原问题、最终问题、路由问题和策略信息；
// 如果只返回一个 rewritten query，评测、缓存和排障都会失去依据。
type QueryRewriteResult struct {
	OriginalQuery         string
	RewriteQuery          string
	FinalQuery            string
	DenseQuery            string
	SparseQuery           string
	Strategy              string
	Applied               bool
	Skipped               bool
	ExpansionTerms        []string
	CorrectedTerms        []string
	BlockedByPolicy       bool
	RouteQueries          map[string]string
	RouteStrategies       map[string]string
	TermDictScope         string
	TermDictVersion       string
	TermHits              []string
	ModelRewriteApplied   bool
	ModelRewriteShadow    bool
	ModelRewriteRiskLevel string
	ModelRewriteTerms     []string
}
```

这个结构里最容易被忽略的是 `OriginalQuery`。它不能被覆盖，因为 Semantic Cache、日志、评测回放、用户审计都要知道用户到底问了什么。

文件：`backend/internal/milvus/retrieval/rewrite.go`

下面是 Rewrite 前置边界的教学摘录，保留了真实函数开头的初始化、空 query、黑名单和分词检查。后续缩写扩展、领域词典和模型辅助逻辑在原文件中继续展开。

```go
// Rewrite 是检索前的可控改写入口。
// 黑名单优先执行，因为危险输入不应该进入领域词典或模型辅助链路。
func (r *ControlledQueryRewriter) Rewrite(ctx context.Context, request QueryRewriteRequest) QueryRewriteResult {
	trimmed := strings.TrimSpace(request.Query)
	result := QueryRewriteResult{
		OriginalQuery:   trimmed,
		FinalQuery:      trimmed,
		DenseQuery:      trimmed,
		SparseQuery:     trimmed,
		Strategy:        RewriteStrategyNone,
		RouteQueries:    map[string]string{routeDense: trimmed, routeSparse: trimmed},
		RouteStrategies: map[string]string{routeDense: RewriteStrategyNone, routeSparse: RewriteStrategyNone},
	}
	if trimmed == "" {
		result.Skipped = true
		return result
	}

	lowerQuery := strings.ToLower(trimmed)
	for _, token := range r.blacklist {
		if strings.Contains(lowerQuery, token) {
			result.Strategy = RewriteStrategyBlacklist
			result.Skipped = true
			result.BlockedByPolicy = true
			return result
		}
	}

	tokens := tokenizeRewriteTerms(trimmed)
	if len(tokens) == 0 {
		result.Skipped = true
		return result
	}

	// 后续真实代码会继续执行缩写扩展、别名扩展、错拼修正、
	// 领域词典解析、路由级 query 生成和可选模型辅助 shadow。
	// 这里保留到安全校验和分词阶段，重点展示 Rewrite 的前置边界。
	_ = ctx
	_ = request
	_ = tokens
	return result
}
```

## 6. 专业字段和设计细节拆解

| 字段 | 含义 | 设计原因 |
|---|---|---|
| `OriginalQuery` | 用户原始问题 | 用于审计、回放、缓存安全 |
| `RewriteQuery` | 改写后的展示问题 | 解释改写发生了什么 |
| `FinalQuery` | 默认召回问题 | Dynamic TopK 和默认路由使用 |
| `DenseQuery` | Dense 路由问题 | 避免 Dense 被过度关键词化 |
| `SparseQuery` | Sparse 路由问题 | 可以加更多术语扩展 |
| `TermDictScope` | 术语词典范围 | 防止跨知识库词典污染 |
| `ModelRewriteShadow` | 模型辅助影子模式 | 先观察不直接影响结果 |

Rewrite Gain 的评测不应该只看“命中变多”，还要看正确证据是否上升、错误证据是否增加、拒答是否下降。

## 7. 当时 AI 为什么可能会这样设计

这套设计明显偏“可控改写”。先用规则、词典和超短超时，再让模型辅助进入 shadow，是为了避免 LLM 改写把 query 改坏后直接影响线上结果。

Dense/Sparse 分路 query 是很关键的工程判断。Sparse 更吃关键词，Dense 更吃自然语义；让两者共用一个过度扩展的 query，可能让 Dense 召回变差。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

```text
请阅读 `backend/internal/milvus/retrieval/rewrite.go`、`rewrite_sources.go` 和 `rewrite_test.go`。
我要为某个知识库增加领域术语词典。
请先输出：
1. 领域词典 scope 如何设计，避免跨知识库污染；
2. `OriginalQuery`、`DenseQuery`、`SparseQuery` 如何保持边界；
3. 高风险 query 如何跳过模型辅助；
4. Rewrite Gain 应该如何评测；
5. 需要补哪些测试和日志字段。
```

## 9. 如何检查 AI 写得对不对

| 检查项 | 为什么重要 |
|---|---|
| 是否保留原 query | 防止审计和回放断裂 |
| 是否支持关闭或跳过 Rewrite | 防止线上快速回滚困难 |
| 是否有黑名单优先级 | 防止危险输入进入模型辅助 |
| 是否区分 Dense/Sparse query | 防止两路召回被同一种改写污染 |
| 是否记录词典版本 | 评测和回滚需要版本 |
| 是否有 timeout fallback | 外部词典或模型不能拖慢检索 |

## 10. 常见问题和排障方法

现象：Rewrite 后召回变差。  
检查 `RewriteStrategy`、`TermHits`、`DenseQuery`、`SparseQuery`，确认是否过度扩展。

现象：模型辅助偶发生成奇怪术语。  
看 `ModelRewriteRiskLevel` 和 `ModelRewriteShadow`，高风险 query 应只 shadow 不生效。

现象：不同知识库术语串了。  
检查 `TermDictScope` 是否包含租户、知识库或业务范围。

## 11. 本节总结和练习

三个要点：

1. Rewrite 的底线是保留原 query，且可关闭、可回放。
2. Dense 和 Sparse 可以使用不同改写结果。
3. 术语扩展必须有 scope 和 version，否则容易污染。

练习：

1. 阅读 `rewrite.go`，列出所有 `RewriteStrategy*` 常量。
2. 阅读 `rewrite_test.go`，找出黑名单、超时、领域词典分别如何测试。
3. 让 AI 设计一份 Java 面试知识库术语词典，再用本节检查表审查。
