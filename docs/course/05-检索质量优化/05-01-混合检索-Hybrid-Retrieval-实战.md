# 05-01 混合检索 Hybrid Retrieval 实战

> **DDD 重构导航**：当前 HTTP 主链是 `backend/api/handler/kb/handler.go` → `backend/internal/contexts/retrieval/application/retrieve_executor.go` → `infrastructure/hybrid_retriever_adapter.go` → `backend/internal/milvus/retrieval/hybrid_search.go`。领域端口位于 `contexts/retrieval/domain/ports.go`；`RetrieveCoreService` 是端口化目标用例，尚未接管 HTTP 主链。

```mermaid
flowchart LR
  A["HTTP"] --> B["RetrieveExecutor"] --> C["HybridRetrieverAdapter"] --> D["Dense/Sparse"] --> E["融合与后处理"]
```

这一节讲本项目 Phase 2 检索质量优化的主干：混合检索。它不是简单把“向量检索 + 关键词检索”堆在一起，而是让 Dense（语义向量召回）和 Sparse（关键词/BM25 召回）并行工作，再把两路候选交给融合、去重、重排和证据治理。

## 1. 学完这一节你应该能看懂什么

| 能力 | 对应项目文件 |
|---|---|
| 看懂混合检索请求结构和主编排 | `backend/internal/milvus/retrieval/hybrid_search.go` |
| 看懂 Dense 召回如何接入普通向量检索 | `backend/internal/milvus/retrieval/search.go` |
| 看懂 Sparse 召回如何抽词、取候选、BM25 排序 | `backend/internal/milvus/retrieval/sparse_search.go` |
| 看懂内存倒排索引版 BM25 的教学实现 | `backend/internal/milvus/retrieval/sparse_inverted_index.go` |
| 看懂元数据过滤如何进入两路召回 | `backend/internal/milvus/retrieval/filter.go` |
| 看懂贡献度、路由命中数和 Debug Trace | `backend/internal/milvus/retrieval/debug_trace.go` |
| 对照已有实现教程复盘 Phase 2 | `backend/docs/rag/kb-l1-hybrid-retrieval-implementation-tutorial.md`、`docs/docs_teach/TASK-016-metadata-filtering.md` |

## 2. 先用业务场景讲清楚它为什么存在

用户问：“SpringBoot 里 AOP 失效的常见原因是什么？”

只用 Dense 检索时，系统可能召回“Spring 框架设计思想”“代理模式概述”这类语义相近但不够精确的片段。只用 Sparse 检索时，系统可能只抓住 `AOP`、`SpringBoot` 关键词，却漏掉“自调用”“final 方法”“代理对象”这些语义相关表达。

混合检索解决的是两个问题：

1. Dense 负责“意思像不像”，适合别名、同义表达、描述性问题。
2. Sparse 负责“词有没有命中”，适合缩写、代码名、错误码、精确术语。
3. 两路同时召回后，后面的融合和去重再决定最终顺序。

企业级 RAG 不能只追求“召回更多”，还要知道每条结果来自哪一路、哪一路失败了是否还能降级、哪些字段能支持线上排障。

## 3. 先补齐必须懂的基础概念

Dense 检索，就是把用户问题和文档片段都转成向量，再按相似度找最近的片段。它能理解“JVM 停顿”和 “Stop The World” 有关系，但对代码符号、错误码、专有缩写不一定稳定。

Sparse 检索，就是把文本拆成词，再按关键词命中和词频计算相关性。BM25 是常见稀疏排序算法，本项目里 `CandidateBM25Ranker` 会在候选池里按 query terms 重排。

Hybrid Retrieval（混合检索）就是让 Dense 和 Sparse 同时召回候选。注意它不是最终排序算法，最终排序还要经过 `FuseRouteCandidates`、`DeduplicateFusedDocuments` 和 `Rerank`。

路由贡献，是指最终结果来自哪一路。例如 Dense 命中 7 条、Sparse 命中 4 条，一条文档两路都命中，就要记录 `route_contrib`、`route_raw_scores`、`route_rank`，否则线上只能看到结果，无法解释为什么出现这个结果。

## 4. 本项目真实功能链路总览

### 4.1 混合检索架构图

```mermaid
flowchart TD
  A["用户问题 query"] --> B["HybridRetriever"]
  B --> C["ControlledQueryRewriter"]
  C --> D["Dense 语义召回"]
  C --> E["Sparse 关键词召回"]
  D --> F["Fusion 融合"]
  E --> F
  F --> G["Dedupe 去重"]
  G --> H["Rerank 重排"]
  H --> I["Parent-Child / TopK / Evidence Gate"]
  I --> J["返回证据片段"]
```

### 4.2 主流程图

```mermaid
flowchart TD
  A["构造 HybridSearchRequest"] --> B["补齐 query、top_k、collection"]
  B --> C["可控 Query Rewrite"]
  C --> D["计算 Dynamic TopK 决策"]
  D --> E["并发执行 Dense 和 Sparse"]
  E --> F{"两路是否都失败"}
  F -->|是| G["返回 hybrid retrieval failed"]
  F -->|否| H["记录 RouteHits 和降级信息"]
  H --> I["进入融合、去重、重排"]
```

链路从 `HybridRetriever.SearchWithRequestAndMetrics` 开始。它先把请求契约补齐，再调用 `req.applyControlledRewrite`，随后并发启动 Dense 和 Sparse。只要不是两路都失败，就会继续使用可用路由，这就是混合检索的降级价值。

## 5. 本项目核心代码精读

文件：`backend/internal/milvus/retrieval/hybrid_search.go`

下面这段是从真实函数里抽出的教学摘录，重点保留“请求补齐、Rewrite、TopK 决策、两路并行召回、收集路由结果”这几段。它不是完整函数全文，后续日志、融合、去重、重排和门禁分支在原文件里继续展开。注释是学习注释，用来说明链路位置和改错后果。

```go
// SearchWithRequestAndMetrics 是在线检索主链路入口。
// 它接收已经带有租户、知识库、Collection、TopK 等上下文的请求，
// 下游 Fusion、Dedupe、Rerank 和日志指标都依赖这里补齐的字段。
func (h *HybridRetriever) SearchWithRequestAndMetrics(ctx context.Context, req *HybridSearchRequest) (*SearchResult, error) {
	if req == nil {
		return nil, fmt.Errorf("hybrid search request is nil")
	}
	if strings.TrimSpace(req.Query) == "" {
		return nil, fmt.Errorf("query is empty")
	}
	if strings.TrimSpace(req.OriginalQuery) == "" {
		req.OriginalQuery = strings.TrimSpace(req.Query)
	}
	if strings.TrimSpace(req.FinalQuery) == "" {
		req.FinalQuery = req.OriginalQuery
	}
	if strings.TrimSpace(req.DenseQuery) == "" {
		req.DenseQuery = req.FinalQuery
	}
	if strings.TrimSpace(req.SparseQuery) == "" {
		req.SparseQuery = req.FinalQuery
	}

	// Rewrite 发生在召回前。
	// DenseQuery 和 SparseQuery 可能不同，后面的路由命中统计会用它解释召回差异。
	req.applyControlledRewrite(ctx, h.queryRewriter)

	// 这里先决定候选池和最终 TopK，后续 token budget 和证据门禁都会读取这个决策。
	topKDecision := DecideDynamicTopK(req.FinalQuery, req.CandidateTopK, req.TopK, h.config.DynamicTopK)

	type routeResult struct {
		route   string
		docs    []*schema.Document
		metrics SearchMetrics
		err     error
	}

	resultCh := make(chan routeResult, 2)
	var wg sync.WaitGroup
	wg.Add(2)

	// Dense 路由负责语义相似度召回。
	// 如果把它和 Sparse 串行执行，会直接抬高在线请求延迟。
	go func() {
		defer wg.Done()
		denseResult, err := h.searchDenseWithMetrics(ctx, req)
		routeRes := routeResult{route: routeDense, err: err}
		if denseResult != nil {
			routeRes.docs = denseResult.Documents
			routeRes.metrics = denseResult.Metrics
		}
		resultCh <- routeRes
	}()

	// Sparse 路由负责关键词和 BM25 候选。
	// 即使 Dense 失败，只要 Sparse 成功，后面仍可继续融合可用候选。
	go func() {
		defer wg.Done()
		docs, sparseStats, err := h.sparseRetriever.Search(ctx, req)
		resultCh <- routeResult{
			route: routeSparse,
			docs:  docs,
			err:   err,
			metrics: SearchMetrics{
				SparseHits:           len(docs),
				SparseTerms:          append([]string(nil), sparseStats.Terms...),
				SparseFallbackReason: sparseStats.FallbackReason,
			},
		}
	}()

	wg.Wait()
	close(resultCh)

	var denseDocs []*schema.Document
	var sparseDocs []*schema.Document
	var denseErr error
	var sparseErr error
	for routeRes := range resultCh {
		switch routeRes.route {
		case routeDense:
			denseDocs = routeRes.docs
			denseErr = routeRes.err
		case routeSparse:
			sparseDocs = routeRes.docs
			sparseErr = routeRes.err
		}
	}

	// 后续真实代码会继续处理 route 错误、DebugTrace、Fusion、Dedupe、Rerank、
	// Parent-Child、TopK 和 Evidence Gate。
	// 这里保留到“收集两路结果”为止，重点展示混合检索的并行召回契约。
	_ = denseDocs
	_ = sparseDocs
	_ = denseErr
	_ = sparseErr
	_ = topKDecision
	return nil, nil
}
```

上面是对真实函数的教学摘录：为了聚焦并行召回，省略了后续真实代码中较长的日志、DebugTrace、Fusion、Dedupe、Rerank 和 Evidence Gate 分支。摘录末尾的空返回只表示“本文不继续展开后续代码”，不是项目里的真实返回逻辑。最不能随意改的是三件事：请求字段补齐、两路并行、路由级错误降级。如果把 Dense 和 Sparse 的 query 混成一个字段，Rewrite 的路由差异会丢；如果一条路由失败就直接返回，混合检索会退化成“任一路失败即失败”。

## 6. 专业字段和设计细节拆解

| 字段 | 中文解释 | 谁会读取 |
|---|---|---|
| `OriginalQuery` | 用户原始问题，不能被覆盖 | 日志、缓存、Rewrite 复盘 |
| `FinalQuery` | 最终用于默认召回的问题 | Dense/Sparse 默认输入 |
| `DenseQuery` | Dense 路由实际使用的问题 | Dense 召回和 Debug Trace |
| `SparseQuery` | Sparse 路由实际使用的问题 | 抽词、BM25、Debug Trace |
| `CandidateTopK` | 每一路先召回多少候选 | Dense/Sparse 路由 |
| `TopK` | 最终希望返回多少条 | Dynamic TopK 和 Token Budget |
| `KBScope` | 知识库隔离范围 | Rewrite、缓存、日志 |
| `Collection` | Milvus 物理集合 | Dense/Sparse 查询 |

常见误解是把 `TopK` 当成“Milvus 只查这么多”。在本项目里，`CandidateTopK` 和 `TopK` 分开，是为了先多召回再融合重排，最后再按预算截断。

## 7. 当时 AI 为什么可能会这样设计

这套设计很像企业检索系统的稳妥写法：先把不同召回能力隔离成路由，再让融合层统一处理候选。这样 Dense、Sparse、Rewrite、Rerank 都能单独灰度和回滚。

并发路由是为了控制延迟；路由级 metrics 是为了线上排障；保留 `OriginalQuery` 是为了评测和缓存安全；`DebugTrace.RouteHits` 是为了让检索实验室能解释“为什么这一条被召回”。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

可以这样提示 AI：

```text
请先阅读 `backend/internal/milvus/retrieval/hybrid_search.go`、`search.go`、`sparse_search.go`。
不要先改代码。请输出：
1. 当前 Dense/Sparse 并行召回链路；
2. `HybridSearchRequest` 中哪些字段不能丢；
3. 一路失败时现在如何降级；
4. 如果我要新增一条 keyword_exact 路由，需要改哪些结构、日志、测试；
5. 需要补哪些单测和回滚方案。
```

## 9. 如何检查 AI 写得对不对

| 检查项 | 为什么重要 |
|---|---|
| 是否保留 `OriginalQuery`、`FinalQuery`、`DenseQuery`、`SparseQuery` | 防止 Rewrite 后无法复盘 |
| 是否仍然并发执行 Dense/Sparse | 防止延迟明显上升 |
| 是否一条路由失败仍可继续 | 防止可用召回被错误放弃 |
| 是否记录 `DenseHits`、`SparseHits`、`SparseTerms` | 支撑检索实验室排障 |
| 是否把 `Collection` 和过滤表达式传入两路 | 防止跨知识库或跨 Collection 污染 |
| 是否有路由级单测 | 防止后续融合指标失真 |

## 10. 常见问题和排障方法

现象：Dense 命中多，Sparse 为 0。  
优先检查 `SparseTerms` 是否为空、`DroppedTerms` 是否异常、query 是否全是停用词或符号。

现象：Sparse 命中多但最终结果少。  
看 Fusion 和 Dedupe 后的数量，可能是多路命中同一 chunk，被正确去重了。

现象：某个知识库检索不到。  
检查 `Collection`、`Expr`、`AllowedKBIDs`，确认 Dense 和 Sparse 都拿到了相同隔离条件。

现象：路由偶发失败但接口仍返回结果。  
看 `DebugTrace.Degradation`，这是预期降级，不是静默错误。

## 11. 本节总结和练习

三个要点：

1. 混合检索的价值是互补召回，不是简单扩大 TopK。
2. Dense 和 Sparse 必须保留各自 query、分数、命中数和错误。
3. 后续融合、去重、重排都依赖路由元数据。

练习：

1. 阅读 `hybrid_search.go`，画出 `SearchWithRequestAndMetrics` 的阶段顺序。
2. 阅读 `sparse_search.go`，找出 `SparseFallbackReason` 可能出现的场景。
3. 让 AI 帮你设计一条 `keyword_exact` 路由，然后用本节检查表审查它有没有破坏现有降级和日志契约。
