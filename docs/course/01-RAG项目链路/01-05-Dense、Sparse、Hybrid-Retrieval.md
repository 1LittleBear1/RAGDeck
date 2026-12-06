# 01-05 Dense、Sparse、Hybrid Retrieval：项目功能精读

这一节不讲"Dense 和 Sparse 哪个更好"这种泛泛的概念。目标是：**读懂当前项目里 Dense 检索怎么走、Sparse 检索怎么走、两路怎么并发编排、怎么融合、为什么企业 RAG 不能只靠向量检索**。

很多同学第一次看这块代码会有一堆疑问：

- 为什么项目里已经有向量检索了，还要再搞一套 `SparseRetriever`？
- Sparse 路线为什么先用 Milvus `like` 查候选，再在应用层做 BM25 排序，而不是直接接一个 Elasticsearch？
- `HybridRetriever` 为什么要用两个 goroutine 并发跑 dense 和 sparse？
- 两路结果分数量纲不一样（向量相似度 vs BM25 分数），怎么合并？
- `HybridSearchRequest` 和 `RetrieveOptions` 看起来字段重叠，为什么要分两层？
- 单路失败时为什么不全链路报错？

这一节就围绕这些问题展开。读完以后，你应该能把本项目"从 query 进入到 dense + sparse 并发召回、融合、去重、重排"的完整链路讲出来，并且能判断哪些 query 适合关键词增强。

> **DDD 重构导航**：HTTP 请求由 `backend/internal/contexts/retrieval/application/retrieve_executor.go` 的 `RetrieveExecutor.ExecuteSearch` 承接，根据 `UseHybrid` 选择 `infrastructure/HybridRetrieverAdapter.SearchRaw` 或 `DenseRetrieverAdapter.SearchRaw`，再委托 `backend/internal/milvus/retrieval/*`。`RetrieveCoreService` 目前不是 HTTP 主链。

```mermaid
flowchart LR
  A["kb.Retrieve"] --> B["RetrieveExecutor"]
  B -->|"混合"| C["HybridRetrieverAdapter"] --> E["Milvus 混合检索"]
  B -->|"Dense"| D["DenseRetrieverAdapter"] --> F["Milvus Dense 检索"]
```

## 1. 学完这一节你应该能看懂什么

学完这一节，你应该能看懂以下项目内容：

| 能力 | 对应项目文件 |
|---|---|
| Dense 向量检索的执行入口与结果组装 | `backend/internal/milvus/retrieval/search.go` |
| Sparse 关键词检索的候选获取与 BM25 排序 | `backend/internal/milvus/retrieval/sparse_search.go` |
| 应用层显式倒排索引与 BM25 打分 | `backend/internal/milvus/retrieval/sparse_inverted_index.go` |
| 混合检索编排：并发召回、融合、去重、重排 | `backend/internal/milvus/retrieval/hybrid_search.go` |
| 多路结果融合策略（MinMax 归一化与 RRF） | `backend/internal/milvus/retrieval/fusion.go` |
| 融合后去重与路由贡献标注 | `backend/internal/milvus/retrieval/dedupe.go` |
| 检索参数与统一过滤表达式 | `backend/internal/milvus/retrieval/options.go` |
| 底层向量检索服务封装 | `backend/internal/milvus/retrieval/retriever.go` |
| 项目已有的混合检索实现教程 | `backend/docs/rag/kb-l1-hybrid-retrieval-implementation-tutorial.md` |

## 2. 先用业务场景讲清楚它为什么存在

假设知识库里有这样一批 Go 面试文档，其中一篇讲了 GMP 调度模型。

现在有四个不同的用户提问：

```text
Query A: "Go 里面协程调度是怎么做的？"
Query B: "GMP 模型的抢占式调度原理"
Query C: "runtime.GOMAXPROCS 怎么影响 P 的数量"
Query D: "什么是 GMP"
```

如果系统只有 Dense 向量检索（Dense Retrieval，即把 query 和文档都转成向量，按向量距离找最接近的文档），会出现什么问题？

```text
问题 1：Query A 和 Query B 语义接近，Dense 通常能找到。
因为 "协程调度" 和 "GMP 调度模型" 在向量空间里距离较近。

问题 2：Query C 包含一个精确的函数名 runtime.GOMAXPROCS。
Dense 会把它理解成 "运行时配置" 的语义，
但文档里真正写的是 "runtime.GOMAXPROCS" 这个函数名。
如果 embedding 模型对这个函数名的编码不够精确，
Dense 可能找出一堆讲 "运行时" 的文档，但漏掉了真正包含这个函数名的文档。

问题 3：Query D 只有三个字母 "GMP"。
Dense 把 "GMP" 转成一个向量，这个向量可能和 "公司""企业管理" 的语义更近，
因为 "GMP" 在通用语料里更多指 "Good Manufacturing Practice"（药品生产质量管理规范）。
但在 Go 面试语境下，"GMP" 指的是 Goroutine-Machine-Processor 调度模型。
Dense 完全可能找错方向。
```

这就是企业 RAG 不能只靠向量检索的核心原因：

1. **Dense 擅长语义相近**：意思接近但用词不同的内容，向量检索能找到。
2. **Dense 不擅长精确匹配**：函数名、组件名、缩写词、产品名、版本号这类"必须字面命中"的词，向量检索容易漏。
3. **短 query 向量表达不充分**：像 "GMP" 这样的短 query，embedding 模型能提取的语义信息很少，向量检索容易跑偏。

所以项目引入了 Sparse Retrieval（关键词检索），它的工作方式是：

1. 从 query 里拆出关键词（term）。
2. 找出文档内容里真正包含这些关键词的文档。
3. 用 BM25 公式根据词命中情况给文档排序。

然后再把 Dense 和 Sparse 两路结果合并，这就是 Hybrid Retrieval（混合检索）。

```text
没有 Sparse 时：
  "runtime.GOMAXPROCS" 可能被 Dense 理解成 "运行时配置"，漏掉真正讲这个函数的文档。

有了 Sparse 后：
  Sparse 从 query 拆出 "runtime" 和 "gomaxprocs" 两个词，
  用 Milvus like 查询找出 content 里包含这些词的文档，
  再用 BM25 排序，把真正讲这个函数的文档排到前面。
  最后 Dense 和 Sparse 的结果合并，既不丢语义召回，也不丢关键词命中。
```

## 3. 先补齐必须懂的基础概念

### 3.1 Dense Retrieval（稠密检索）

Dense Retrieval（稠密检索）= 把文本转成向量，按向量距离找最接近的文档。

本项目里 Dense 检索的执行入口是 `backend/internal/milvus/retrieval/search.go` 的 `SearchWithExprAndMetrics`，它的工作流程是：

```text
query 文本
  -> embedding 模型转成向量
  -> Milvus 用向量做 ANN 搜索（近似最近邻）
  -> 返回 topK 个最接近的文档
```

Dense 检索的版本号是 `DenseRetrieverVersion = "phase1-dense-v1"`，标记在每条返回结果的 `metadata["retriever_version"]` 里。

### 3.2 Sparse Retrieval（稀疏检索）

Sparse Retrieval（稀疏检索）= 按关键词命中找文档，再用词频统计公式排序。

本项目里 Sparse 检索不是直接接一个 Elasticsearch，而是用了一个两段式设计：

```text
第一段：用 Milvus Query + like 做候选集筛选
  -> 从 query 拆出关键词（term）
  -> 对每个 term 构造 content like "%term%" 表达式
  -> 在 Milvus 里查出包含这些词的候选文档

第二段：在应用层做 BM25 精排
  -> 对候选文档构建显式倒排索引
  -> 用 BM25 公式重新打分排序
  -> 返回 topK 个最相关的文档
```

这个设计的执行入口是 `backend/internal/milvus/retrieval/sparse_search.go` 的 `SparseRetriever.Search`。

### 3.3 BM25 是什么

BM25（Best Matching 25）= 一个经典的关键词相关性打分公式。

它的核心思想是：

1. 一个词在很多文档里都出现（DF 高），说明区分度低，权重小（IDF 低）。
2. 一个词只在少数文档里出现（DF 低），说明区分度高，权重大（IDF 高）。
3. 同一个词在文档里出现次数越多（TF 高），相关性越高，但有饱和效应。
4. 长文档天然更容易命中更多词，所以要做长度归一化。

本项目的 BM25 实现在 `backend/internal/milvus/retrieval/sparse_inverted_index.go`，核心公式是：

```go
// idf：词的逆文档频率。df 是包含该词的文档数（postings 长度），totalDocs 是候选集文档总数。
// 词在越多文档出现，分母越大，idf 越低——区分度小的词权重被压低。
// +0.5 和 +1 是 BM25 的平滑项，避免除零和极端值。
idf := math.Log(1 + (idx.totalDocs-df+0.5)/(df+0.5))
// norm：文档长度归一化系数。docLength 是当前文档长度，avgDocLength 是候选集平均长度。
// B 控制长度归一化强度（0=不归一化，1=完全归一化），K1 控制词频饱和速度。
// 长文档 norm 更大、分母变大、单词增益变小，避免长文本靠篇幅刷分。
norm := idx.config.K1 * (1 - idx.config.B + idx.config.B*(docLength/idx.avgDocLength))
// 该词对当前文档的 BM25 贡献分。tf 是该词在文档中的出现次数；K1+1 放大分子，
// tf+norm 让词频有饱和效应（出现越多增益越小）。直接累加进 scores，
// 多 term query 时每个词独立贡献并累加，所以命中更多关键词的文档分数更高。
scores[posting.docID] += idf * (tf * (idx.config.K1 + 1) / (tf + norm))
```

其中 `K1=1.2`、`B=0.75` 是 BM25 的标准默认参数。

### 3.4 term 是什么

term（查询词）= 从 query 里拆出来的一个关键词。

比如 query 是 `golang runtime scheduler`，拆出来的 term 可能就是：

- `golang`
- `runtime`
- `scheduler`

本项目的 term 提取逻辑在 `extractSparseTermsDetailed`，它做的事是：转小写 → 按非字母数字切词 → 过滤停用词 → 过滤过短词 → 去重 → 截断到 `MaxTerms`。

### 3.5 route 是什么

route（检索路线）= 一次查询走的一条检索通道。

本项目里有两条 route：

| route 名称 | 常量 | 含义 |
|---|---|---|
| `dense` | `routeDense = "dense"` | 向量检索路线 |
| `sparse` | `routeSparse = "sparse"` | 关键词检索路线 |

每条 route 返回的文档都会在 `metadata["route"]` 里标记自己来自哪条路，方便后面排障和统计贡献度。

### 3.6 Hybrid Retrieval（混合检索）

Hybrid Retrieval（混合检索）= 同一个 query 同时走 dense 和 sparse 两条路，再把结果合并。

本项目的混合检索编排器是 `HybridRetriever`，版本号是 `HybridRetrieverVersion = "phase2-hybrid-v1"`。

### 3.7 Fusion（融合）

Fusion（融合）= 把 dense 和 sparse 两路结果合并成一个统一排序列表。

难点在于：dense 的分数是向量相似度（比如 0 到 1 的余弦相似度），sparse 的分数是 BM25 分数（可能是 0 到几十），两者量纲不同，不能直接比大小。

本项目实现了两种融合策略，在 `backend/internal/milvus/retrieval/fusion.go` 里：

| 策略 | 常量 | 原理 |
|---|---|---|
| MinMax 归一化 | `minmax_v1` | 把每路分数缩放到 0-1，再按权重加权 |
| RRF（倒数排名融合） | `rrf_v1` | 不看绝对分数，只看排名，按 `1/(K+rank)` 打分 |

### 3.8 CandidateTopK vs TopK

| 参数 | 含义 |
|---|---|
| `CandidateTopK` | 每路召回的候选数量，通常大于最终返回数 |
| `TopK` | 最终返回给用户的结果数 |

为什么要有两个？因为如果每路只召回最终 TopK 条，融合和重排就没有操作空间。所以每路先多拿一些候选（`CandidateTopK`），融合去重重排后再截断到 `TopK`。

## 4. 本项目真实功能链路总览

### 4.1 整体架构

```mermaid
flowchart TD
  A[用户 query] --> B[HybridRetriever.SearchWithRequestAndMetrics]
  B --> C[applyControlledRewrite 查询改写]
  C --> D[DecideDynamicTopK 动态 TopK 决策]
  D --> E[并发执行两路召回]
  E --> F[dense route: searchDenseWithMetrics]
  E --> G[sparse route: SparseRetriever.Search]
  F --> H[向量检索结果]
  G --> I[关键词候选 + BM25 排序结果]
  H --> J[FuseRouteCandidates 融合]
  I --> J
  J --> K[DeduplicateFusedDocuments 去重]
  K --> L[applyTitleMatchBoost 标题加权]
  L --> M[Reranker 重排]
  M --> N[ApplyScoreCliffGuard 分数悬崖截断]
  N --> O[ParentChild 父子回填]
  O --> P[ApplyTokenBudgetGuard token 预算截断]
  P --> Q[CitationConsistency 引用一致性检查]
  Q --> R[EvidenceGate 证据门禁]
  R --> S[最终结果 + Metrics + DebugTrace]
```

### 4.2 链路 A：Dense 路线执行流程

```mermaid
flowchart TD
  A[dense route 入口 searchDenseWithMetrics] --> B[构造 RetrieveOptions]
  B --> C[RetrieverService.RetrieveWithOptionsAndMetrics]
  C --> D[BuildFilterExpr 构造过滤表达式]
  D --> E[SearchWithExprAndMetrics]
  E --> F[embedding 模型把 query 转向量]
  F --> G[Milvus client.Search 向量搜索]
  G --> H[解析结果集: id/content/metadata]
  H --> I[写入 route=dense, dense_score, score]
  I --> J[applyTitleMatchBoost 标题加权]
  J --> K[返回 SearchResult]
```

Dense 路线的核心是 `backend/internal/milvus/retrieval/search.go` 的 `SearchWithExprAndMetrics`。它做了四件事：

1. 用 embedding 模型把 query 转成向量。
2. 用 Milvus `client.Search` 做向量 ANN 搜索。
3. 解析返回的 `id`、`content`、`metadata` 字段，组装成 `schema.Document`。
4. 给每条文档写入 `metadata["route"] = "dense"`、`metadata["dense_score"]`、`metadata["score"]`。

### 4.3 链路 B：Sparse 路线执行流程

```mermaid
flowchart TD
  A[sparse route 入口 SparseRetriever.Search] --> B[extractSparseTermsDetailed 提取关键词]
  B --> C{关键词列表是否为空?}
  C -->|是| D[返回空结果]
  C -->|否| E[MilvusLikeCandidateProvider.SearchCandidates]
  E --> F[对每个 term 构造 content like 表达式]
  F --> G[Milvus client.Query 查候选]
  G --> H[合并去重候选文档]
  H --> I[BuildSparseInvertedIndex 构建倒排索引]
  I --> J[SparseInvertedIndex.Search BM25 排序]
  J --> K[写入 route=sparse, sparse_score, score]
  K --> L[返回结果]
```

Sparse 路线的核心是 `backend/internal/milvus/retrieval/sparse_search.go`。它的两段式设计是本项目的关键工程决策：

1. **第一段（候选获取）**：用 Milvus `Query + like` 找出包含关键词的文档，不改变底层存储结构。
2. **第二段（BM25 精排）**：在应用层对这些候选构建倒排索引，用 BM25 公式重新排序。

### 4.4 链路 C：Hybrid 编排与并发召回

```mermaid
sequenceDiagram
  participant H as HybridRetriever
  participant D as dense route
  participant S as sparse route
  participant F as Fusion

  H->>H: applyControlledRewrite 查询改写
  H->>H: DecideDynamicTopK 动态 TopK
  par 并发执行
    H->>D: searchDenseWithMetrics
    D-->>H: denseDocs + denseMetric
  and
    H->>S: SparseRetriever.Search
    S-->>H: sparseDocs + sparseStats
  end
  alt 两路都失败
    H-->>H: 返回错误
  else 至少一路成功
    H->>F: FuseRouteCandidates 融合
    F-->>H: fused 候选列表
    H->>H: DeduplicateFusedDocuments 去重
    H->>H: Rerank 重排
    H->>H: 截断 + 证据门禁
    H-->>H: 返回最终结果
  end
```

编排逻辑在 `backend/internal/milvus/retrieval/hybrid_search.go` 的 `SearchWithRequestAndMetrics`。它用两个 goroutine 并发执行 dense 和 sparse，通过 channel 收集结果。

## 5. 本项目核心代码精读

### 5.1 Dense 检索：`SearchWithExprAndMetrics`

文件：`backend/internal/milvus/retrieval/search.go`

这段代码是 Dense 路线的核心。它解决的问题是：把 query 文本变成向量，在 Milvus 里找到最接近的文档，并组装成统一的结果结构。

```go
// SearchWithExprAndMetrics 是 Dense 检索路线的核心入口。
// 它把 query 文本转成向量，在 Milvus 里做 ANN（近似最近邻）搜索，再把结果组装成统一结构。
// 输入：ctx、Milvus 客户端、检索配置（含 embedding 模型和向量场信息）、query 文本、过滤表达式、检索参数。
// 输出：包含文档列表和耗时观测指标（SearchMetrics）的 SearchResult。
func SearchWithExprAndMetrics(
	ctx context.Context,
	client milvusClient.Client,
	config *milvusRetriever.RetrieverConfig,
	query string,
	expr string,
	opts *RetrieveOptions,
) (*SearchResult, error) {
	// 拿到 embedding 模型，没有就直接报错——没有 embedder，向量检索无从谈起。
	embedder := config.Embedding
	if embedder == nil {
		return nil, fmt.Errorf("embedding is nil")
	}

	// 给 ctx 挂上 embedding 缓存追踪上下文，用于观测本次向量化是否命中缓存。
	traceCtx := storage.WithEmbeddingCacheTrace(ctx)
	embedStart := time.Now()
	// 把 query 文本转成向量；传 slice 是因为 embedder 接口支持批量，这里只查一条。
	vectors, err := embedder.EmbedStrings(traceCtx, []string{query})
	embeddingMs := time.Since(embedStart).Milliseconds()
	// 取出并消费缓存追踪结果（命中/未命中/原因/耗时），后面无论成功失败都要写进 metrics。
	embeddingCacheTrace := storage.ConsumeEmbeddingCacheTrace(traceCtx)
	if err != nil {
		// embedding 失败时不返回 nil，而是返回带 metrics 的空结果，
		// 这样上层即使拿不到文档，也能拿到 embedding 阶段的观测数据用于排障。
		return &SearchResult{
			Metrics: SearchMetrics{
				EmbeddingMs:            embeddingMs,
				EmbeddingCacheEnabled:  embeddingCacheTrace.Enabled,
				EmbeddingCacheHit:      embeddingCacheTrace.Hit,
				EmbeddingCacheLookupMs: embeddingCacheTrace.LookupMs,
				EmbeddingCacheReason:   embeddingCacheTrace.Reason,
			},
		}, fmt.Errorf("failed to embed query: %w", err)
	}
```

这段代码做了两件事：

1. 用 embedding 模型把 query 转成向量，同时记录 embedding 耗时。
2. 如果 embedding 失败，返回一个带 metrics 的空结果和错误，而不是直接返回 nil。这样上层即使拿不到文档，也能拿到 embedding 阶段的观测数据。

接下来是 Milvus 搜索：

```go
	// embedding 模型可能返回 float64/float32，而 Milvus 的 FloatVector 需要 []float32，这里做一次类型转换。
	queryVector := make([]float32, len(vectors[0]))
	for i, value := range vectors[0] {
		queryVector[i] = float32(value)
	}

	// TopK 三级回退：优先用请求级 opts.TopK，其次配置级 config.TopK，最后兜底 10。
	// 保证任何一层缺省都不会导致 topK=0 的空查询。
	topK := 0
	if opts != nil && opts.TopK > 0 {
		topK = opts.TopK
	}
	if topK <= 0 {
		topK = config.TopK
		if topK <= 0 {
			topK = 10
		}
	}

	// Collection 同样支持请求级覆盖，没指定就用配置里的默认 Collection。
	collectionName := config.Collection
	if opts != nil && opts.Collection != "" {
		collectionName = opts.Collection
	}

	// 调用 Milvus 做向量 ANN 搜索。
	// 输出字段固定取 id/content/metadata，向量场和度量类型由配置决定，topK 控制返回条数。
	// expr 是过滤表达式，保证只在与 dense 同一知识库边界内检索。
	searchStart := time.Now()
	searchResults, err := client.Search(
		ctx,
		collectionName,
		[]string{},
		expr,
		[]string{"id", "content", "metadata"},
		[]entity.Vector{entity.FloatVector(queryVector)},
		config.VectorField,
		config.MetricType,
		topK,
		searchParam,
	)
	searchMs := time.Since(searchStart).Milliseconds()
```

注意 TopK 的回退逻辑：优先用 `opts.TopK`，没有就用 `config.TopK`，再没有就默认 10。这种三级回退在企业系统里很常见，保证缺省值不会导致空结果。

搜索完成后，结果组装阶段会给每条文档写入路由标识：

```go
			// 把原始相似度分数写入 metadata["score"]，供融合阶段读取（readRouteScore 会用到）。
			doc.MetaData["score"] = result.Scores[i]
			// 标记检索器版本，便于排障和灰度对比（DenseRetrieverVersion = "phase1-dense-v1"）。
			doc.MetaData["retriever_version"] = DenseRetrieverVersion
			if collectionName != "" {
				doc.MetaData["collection"] = collectionName
			}
			// source 是嵌套在 metadata 里的 map，专门记录"这条结果从哪来"，
			// 和业务元数据（document_id、chunk_id）分开，避免互相污染。
			source := ensureSourceMetadata(doc)
			// route=dense 让后面的融合、去重、排障都能区分这条结果来自向量检索路线。
			source["route"] = routeDense
			source["retriever_version"] = DenseRetrieverVersion
			if collectionName != "" {
				source["collection"] = collectionName
			}
			doc.MetaData["source"] = source
```

`source` 是一个嵌套在 `metadata` 里的 map，专门记录"这条结果从哪来"。`route = "dense"` 让后面的融合、去重、排障都能区分来源。

### 5.2 Sparse 候选获取：`MilvusLikeCandidateProvider.SearchCandidates`

文件：`backend/internal/milvus/retrieval/sparse_search.go`

这段代码解决的问题是：在不改变底层存储结构的前提下，用 Milvus 现有能力找出包含关键词的候选文档。

```go
// SearchCandidates 是 Sparse 路线"第一段：候选获取"的实现。
// 在不改变底层存储结构的前提下，用 Milvus Query + like 找出包含关键词的候选文档，供第二段 BM25 精排。
// 输入：ctx、混合检索请求（含过滤边界和候选数量）、从 query 拆出的关键词列表 terms。
// 输出：去重后的候选文档列表、候选获取阶段的统计信息、错误。
func (p *MilvusLikeCandidateProvider) SearchCandidates(ctx context.Context, req *HybridSearchRequest, terms []string) ([]*schema.Document, SparseCandidateProviderStats, error) {
	// 初始化统计对象，记录 provider 名称/版本/term 数量，便于排障和监控。
	stats := SparseCandidateProviderStats{
		ProviderName:         "milvus_like",
		ProviderVersion:      "v1",
		TermCount:            len(terms),
		PerTermCandidateCount: make(map[string]int, len(terms)),
	}
	// baseExpr 是知识库过滤边界。优先用请求已构造好的 expr；
	// 没有但有 KBScope/KBID 时现场构造一份，保证 sparse 和 dense 遵守同一知识库边界，不会串库。
	baseExpr := strings.TrimSpace(req.Expr)
	if baseExpr == "" && (strings.TrimSpace(req.KBScope) != "" || req.KBID > 0) {
		baseExpr = BuildFilterExpr(&RetrieveOptions{
			KBScope:          req.KBScope,
			ActiveGlobalKBID: req.KBID,
		})
	}
	// Collection 优先用请求指定的，回退到 provider 初始化时绑定的默认 Collection。
	collection := strings.TrimSpace(req.Collection)
	if collection == "" {
		collection = p.collection
	}
	// perTermLimit：每个 term 最多查多少条候选 = CandidateTopK * PerTermFactor（默认放大 4 倍）。
	// MinPerTermK 下限保护：即使最终只要 3 条结果，每个 term 也至少查 20 条，给 BM25 排序留足空间。
	perTermLimit := req.CandidateTopK * p.config.PerTermFactor
	if perTermLimit < p.config.MinPerTermK {
		perTermLimit = p.config.MinPerTermK
	}
	stats.PerTermLimit = perTermLimit
```

注意 `perTermLimit` 的计算：`CandidateTopK * PerTermFactor`，并且有 `MinPerTermK` 下限保护。这保证了即使最终只要 3 条结果，每个 term 也会至少查 20 条候选，给后面的 BM25 排序留足空间。

然后对每个 term 构造 like 表达式并查询：

```go
	// merged 用 docID 做键，跨 term 合并去重：同一文档被多个 term 命中只保留一份。
	merged := make(map[string]*schema.Document, perTermLimit)
	// 对每个关键词构造 like 表达式并查询 Milvus。每个 term 一次 Query，串行执行。
	for _, term := range terms {
		// 用 content like "%term%" 做字面包含匹配；escapeLikeValue 转义 % _ " \ 等特殊字符，
		// 防止它们破坏表达式或改变查询语义（类似防注入）。
		likeExpr := fmt.Sprintf("content like \"%%%s%%\"", escapeLikeValue(term))
		expr := likeExpr
		// 有知识库边界时，把 baseExpr 和 likeExpr 用 && 拼接，保证只在指定知识库内匹配关键词。
		if baseExpr != "" {
			expr = fmt.Sprintf("(%s) && (%s)", baseExpr, likeExpr)
		}
		// Milvus Query 做标量过滤查询（不是向量搜索），WithLimit 限制每个 term 的候选条数。
		resultSet, err := p.client.Query(
			ctx,
			collection,
			nil,
			expr,
			[]string{"id", "content", "metadata"},
			milvusClient.WithLimit(int64(perTermLimit)),
		)
		if err != nil {
			return nil, stats, fmt.Errorf("sparse query failed, term=%q expr=%q: %w", term, expr, err)
		}
		// 记录该 term 命中多少条，以及累计原始候选数，供排障和监控。
		stats.PerTermCandidateCount[term] = resultSet.Len()
		stats.RawCandidateCount += resultSet.Len()
		// 解析结果集并去重合并。
		for _, doc := range parseQueryResultSet(resultSet) {
			// 优先用文档自带 ID；没有就用 document_id+chunk_id 拼伪 ID；都没有退化成 content。
			docID := strings.TrimSpace(doc.ID)
			if docID == "" {
				docID = buildPseudoDocID(doc)
			}
			// 连伪 ID 都拿不到的文档直接跳过——无法去重就没法保证一致性。
			if docID == "" {
				continue
			}
			// 已经在 merged 里的跳过——跨 term 去重，保证候选集无重复。
			if _, exists := merged[docID]; exists {
				continue
			}
			// ... 写入 route=sparse 等来源标识（和 dense 路线对称）...
			merged[docID] = doc
		}
	}
```

两个关键设计：

1. `baseExpr` 和 `likeExpr` 用 `&&` 拼接，保证 sparse route 和 dense route 遵守同一知识库边界，不会串库。
2. `escapeLikeValue` 对 term 做转义，防止 `%`、`_`、引号、反斜杠破坏表达式或改变查询语义。

### 5.3 BM25 倒排索引：`SparseInvertedIndex.Search`

文件：`backend/internal/milvus/retrieval/sparse_inverted_index.go`

这段代码解决的问题是：对候选文档集做精确的关键词相关性打分，而不是只按命中次数排序。

```go
// Search 是 Sparse 路线"第二段：BM25 精排"的核心。
// 对候选文档集用 BM25 公式重新打分，按相关性排序后返回 topK 条命中。
// 输入：从 query 拆出的关键词列表 queryTerms、最终需要的返回条数 topK。
// 输出：按 BM25 分数降序排列的 SparseSearchHit 列表。
func (idx *SparseInvertedIndex) Search(queryTerms []string, topK int) []SparseSearchHit {
	// 防御性检查：索引为空、没有文档、没有查询词时直接返回空，避免后续空指针或无意义计算。
	if idx == nil || idx.totalDocs == 0 || len(queryTerms) == 0 {
		return []SparseSearchHit{}
	}

	// scores 累加每个文档的 BM25 总分；explains 记录每个文档各词的打分明细，供调试追踪。
	scores := make(map[string]float64, len(idx.documents))
	explains := make(map[string]SparseBM25Explain, len(idx.documents))
	// seenTerms 用于查询词去重，同一个词只算一次，避免重复累加分数。
	seenTerms := make(map[string]struct{}, len(queryTerms))
	// 外层循环遍历每个查询词，逐词累加贡献分。
	for _, rawTerm := range queryTerms {
		// 清洗查询词：去空格 + 转小写，和建索引时 tokenizeWithFreq 的归一化方式保持一致，否则匹配不上。
		term := strings.TrimSpace(strings.ToLower(rawTerm))
		if term == "" {
			continue
		}
		// 跳过重复查询词。
		if _, exists := seenTerms[term]; exists {
			continue
		}
		seenTerms[term] = struct{}{}

		// 从倒排索引取出该词的倒排表（包含该词的所有文档及其词频）。没有命中就跳过该词。
		postings := idx.postings[term]
		if len(postings) == 0 {
			continue
		}

		// df：该词的文档频率 = 命中文档数。idf 越高说明该词区分度越大。
		df := float64(len(postings))
		idf := math.Log(1 + (idx.totalDocs-df+0.5)/(df+0.5))

		// 内层循环遍历所有包含该词的文档，计算并累加该词对每篇文档的贡献分。
		for _, posting := range postings {
			// 文档长度兜底为 1，防止除零。
			docLength := float64(idx.docLengths[posting.docID])
			if docLength <= 0 {
				docLength = 1
			}

			// tf：该词在当前文档的出现次数。norm：长度归一化系数，惩罚长文档。
			tf := float64(posting.tf)
			norm := idx.config.K1 * (1 - idx.config.B + idx.config.B*(docLength/idx.avgDocLength))
			// increment：该词对当前文档的 BM25 贡献分，累加进文档总分。
			increment := idf * (tf * (idx.config.K1 + 1) / (tf + norm))
			scores[posting.docID] += increment
```

这段 BM25 公式的含义：

- `idf`：词的逆文档频率。词在越多文档出现，IDF 越低，权重越小。
- `tf`：词在当前文档的出现次数。
- `norm`：文档长度归一化系数。长文档被惩罚，避免长文本靠篇幅刷分。
- `increment`：该词对当前文档分数的贡献，累加到总分上。

多 term query 时，每个词的贡献独立计算并累加，所以命中更多关键词的文档分数更高。

排序时还做了稳定性处理：

```go
	// 稳定排序：分数不同时按分数降序（高分在前、最相关优先）。
	// 分数相同时按 DocID 升序——稳定排序 + 确定性 tiebreaker 保证结果可复现，
	// 这对评测对比和回归测试很重要，否则同分文档顺序随机会导致指标波动。
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Score == hits[j].Score {
			return hits[i].DocID < hits[j].DocID
		}
		return hits[i].Score > hits[j].Score
	})
```

分数相同时按 DocID 升序，保证结果稳定可复现。

### 5.4 Hybrid 并发编排：`SearchWithRequestAndMetrics`

文件：`backend/internal/milvus/retrieval/hybrid_search.go`

这段代码是整个混合检索的核心编排逻辑。它解决的问题是：如何让 dense 和 sparse 两路并发执行，收集结果，并处理单路失败。

```go
	// 用带缓冲 channel（容量 2=两路）收集两路结果，避免 goroutine 写入时阻塞。
	resultCh := make(chan routeResult, 2)
	var wg sync.WaitGroup
	wg.Add(2)

	// dense 路线 goroutine：执行向量检索，记录耗时和结果。
	go func() {
		defer wg.Done()
		routeStart := time.Now()
		denseResult, err := h.searchDenseWithMetrics(ctx, req)
		// 即使失败也组装 routeResult，把 route/err/duration 带回去，后面统一处理单路失败。
		routeRes := routeResult{route: routeDense, err: err, duration: time.Since(routeStart)}
		if denseResult != nil {
			routeRes.docs = denseResult.Documents
			routeRes.metrics = denseResult.Metrics
		}
		resultCh <- routeRes
	}()

	// sparse 路线 goroutine：执行关键词候选获取 + BM25 排序。
	// 和 dense 并发执行，整条链路延迟约等于 max(dense_ms, sparse_ms) 而非两者之和。
	go func() {
		defer wg.Done()
		routeStart := time.Now()
		docs, sparseStats, err := h.sparseRetriever.Search(ctx, req)
		// 把 sparse 专有统计（term 列表、候选数、降级原因等）转成统一 SearchMetrics 一并带回。
		resultCh <- routeResult{
			route:    routeSparse,
			docs:     docs,
			err:      err,
			duration: time.Since(routeStart),
			metrics: SearchMetrics{
				SparseHits:            len(docs),
				SparseTerms:           append([]string(nil), sparseStats.Terms...),
				SparseFallbackReason:  sparseStats.FallbackReason,
				TermSources:           copyStringMap(sparseStats.TermSources),
				DroppedTerms:          copyStringMap(sparseStats.DroppedTerms),
				SparseCandidateBefore: sparseStats.CandidateCountBefore,
				SparseCandidateAfter:  sparseStats.CandidateCountAfter,
			},
		}
	}()

	// 等两路都跑完再关闭 channel，保证后面 range resultCh 能正常结束，既不丢数据也不死锁。
	wg.Wait()
	close(resultCh)
```

为什么用 channel 而不是共享变量加锁？因为这里是"固定数量子任务 → 汇总结果"的模型，channel 表达更直观，也更不容易把路由结果和状态耦死在共享内存上。

结果收集后的单路失败处理：

```go
	// 只有 dense 和 sparse 两路都失败才整体报错。
	// 如果只失败一路，另一路结果仍可用——这是混合检索提升系统可用性的关键设计：
	// 不能因为加了 sparse 反而让本来单路 dense 能用的请求更容易失败。
	// （此处日志用 ... 简写省略了完整字段，真实代码会一次性打全 request_id/query/各路耗时/错误等排障信息。）
	if denseErr != nil && sparseErr != nil {
		totalMS := time.Since(start).Milliseconds()
		log.Printf(
			"[RAG:L1] request_id=%s query=%q ... routes=%s route_hits={dense:0,sparse:0} final_count=0 empty_reason=empty-after-retrieve duration_ms=%d dense_error=%q sparse_error=%q",
			req.RequestID, req.OriginalQuery, ...,
		)
		return nil, fmt.Errorf("hybrid retrieval failed: dense=%v sparse=%v", denseErr, sparseErr)
	}
```

只有两路都失败才报错。如果只有一路失败，另一路的结果仍然可用。这是混合检索提升系统可用性的关键设计。

### 5.5 融合：`FuseRouteCandidates`

文件：`backend/internal/milvus/retrieval/fusion.go`

这段代码解决的问题是：dense 分数（向量相似度）和 sparse 分数（BM25）量纲不同，怎么合并成一个统一排序列表。

默认策略是 MinMax 归一化：

```go
// fuseMinMaxCandidates 用 MinMax 归一化融合 dense 和 sparse 两路结果。
// 先把每路分数缩放到 0-1，再按权重加权，让量纲不同的两路分数（向量相似度 vs BM25）可以统一比较。
// 输入：dense 路文档列表、sparse 路文档列表、融合配置（含权重和策略）。
// 输出：融合后未去重的 FusedDocument 列表（按加权分数降序）。
func fuseMinMaxCandidates(denseDocs, sparseDocs []*schema.Document, cfg FusionConfig) []*FusedDocument {
	// 先把权重归一化（保证 DenseWeight+SparseWeight=1），避免加权后分数超出合理范围。
	cfg = normalizeFusionConfig(cfg)
	// 把两路打包成统一结构，循环处理时对 dense/sparse 用同一套逻辑，避免重复代码。
	inputs := []struct {
		route  string
		weight float64
		docs   []*schema.Document
	}{
		{route: routeDense, weight: cfg.DenseWeight, docs: denseDocs},
		{route: routeSparse, weight: cfg.SparseWeight, docs: sparseDocs},
	}

	results := make([]*FusedDocument, 0, len(denseDocs)+len(sparseDocs))
	// 逐路归一化：每路独立计算自己的 min/max，互不影响。
	for _, input := range inputs {
		// 收集该路所有文档的原始分数，用于算 min/max。
		rawScores := collectRouteScores(input.docs, input.route)
		// 算出该路的分数上下界 stats，归一化时用。
		stats := buildScoreStats(rawScores)
		for _, doc := range input.docs {
			// 读取该文档在本路的原始分数（dense 读 dense_score，sparse 读 sparse_score）。
			rawScore := readRouteScore(doc, input.route)
			// 用 (score-min)/(max-min) 把分数缩放到 0-1，消除量纲差异。
			normalizedScore := normalizeRouteScore(rawScore, stats)
			// 归一化后乘以该路权重，得到统一量纲下的加权分数，两路结果即可直接比较。
			weightedScore := normalizedScore * input.weight
```

`normalizeRouteScore` 把每路分数缩放到 0-1：

```go
// normalizeRouteScore 把单路原始分数按该路的 min/max 缩放到 0-1。
// 输入：单个文档的原始分数、该路的分数统计（min/max）。
// 输出：归一化后的分数，范围 [0,1]。
func normalizeRouteScore(score float64, stats scoreStats) float64 {
	// 防御性处理：当该路所有分数相同（max<=min，比如只有一条结果或全同分）时，
	// 除法会除零。此时正分映射为 1、零分映射为 0，保证仍有区分度且不 panic。
	if stats.max <= stats.min {
		if score <= 0 {
			return 0
		}
		return 1
	}
	// 标准 MinMax 归一化公式。
	normalized := (score - stats.min) / (stats.max - stats.min)
	// 兜底裁剪到 [0,1]，防止浮点误差或异常分数越界。
	if normalized < 0 {
		return 0
	}
	if normalized > 1 {
		return 1
	}
	return normalized
}
```

归一化后乘以权重（默认 dense 0.7、sparse 0.3），得到统一分数。这样两路结果就可以直接比较了。

权重归一化在 `normalizeFusionConfig` 里：

```go
// normalizeFusionConfig 给融合权重填默认值并做归一化，保证两路权重之和为 1。
// 这样加权后分数不会超出合理范围，也支持用户用任意比例配置（如 7:3 或 70:30 都等价）。
func normalizeFusionConfig(cfg FusionConfig) FusionConfig {
	// 权重未配置（<=0）时给默认值：dense 主导 0.7、sparse 补充 0.3。
	if cfg.DenseWeight <= 0 {
		cfg.DenseWeight = 0.7
	}
	if cfg.SparseWeight <= 0 {
		cfg.SparseWeight = 0.3
	}
	total := cfg.DenseWeight + cfg.SparseWeight
	// 极端情况下两者都非正仍兜底返回默认 0.7/0.3，避免除零。
	if total <= 0 {
		return FusionConfig{DenseWeight: 0.7, SparseWeight: 0.3}
	}
	// 归一化：即使用户配 DenseWeight=7、SparseWeight=3，也会被缩成 0.7/0.3。
	cfg.DenseWeight = cfg.DenseWeight / total
	cfg.SparseWeight = cfg.SparseWeight / total
	return cfg
}
```

注意最末尾的归一化：即使用户配了 `DenseWeight=7, SparseWeight=3`，也会被归一化成 `0.7, 0.3`，保证加权后分数不会超出合理范围。

## 6. 专业字段和设计细节拆解

### 6.1 `routeDense` 和 `routeSparse`

这两个常量是路由标识，定义在 `backend/internal/milvus/retrieval/hybrid_search.go`：

```go
const (
	// routeDense：向量检索路线标识，写入每条 dense 结果的 metadata["route"]，供融合/去重/排障区分来源。
	routeDense             = "dense"
	// routeSparse：关键词检索路线标识，写入每条 sparse 结果的 metadata["route"]。
	routeSparse            = "sparse"
	// HybridRetrieverVersion：混合检索器版本号，标记在结果 metadata["retriever_version"]，用于灰度对比和回滚识别。
	HybridRetrieverVersion = "phase2-hybrid-v1"
)
```

每条返回结果的 `metadata["route"]` 会写入 `"dense"` 或 `"sparse"`。后面去重、融合、排障、统计贡献度都依赖这个标识。

### 6.2 `CandidateTopK` 默认为什么是 `Milvus.TopK * 2`

在 `backend/internal/milvus/init.go` 的装配逻辑里：

```go
// 默认候选数 = 最终返回数 TopK 的 2 倍。乘 2 是给融合、去重、重排留操作空间：
// 候选池太小重排没意义，太大延迟和成本上升，2 倍是默认平衡点。
candidateTopK := cfg.Milvus.TopK * 2
// 如果配置里显式指定了 Phase2.CandidateTopK，就用配置值覆盖默认值。
// 这个 candidateTopK 最终装配进 HybridRetrieverConfig.CandidateTopK，作为每路召回的候选数量。
if cfg.RAG.Phase2.CandidateTopK > 0 {
    candidateTopK = cfg.RAG.Phase2.CandidateTopK
}
```

`CandidateTopK` 是每路召回的候选数量。默认乘 2 是因为：最终返回 `TopK` 条，但融合、去重、重排都需要操作空间。候选池太小，重排没有意义；候选池太大，延迟和成本上升。乘 2 是一个合理的默认平衡点。

### 6.3 `MaxTerms`、`PerTermFactor`、`MinPerTermK` 三个参数

这三个参数控制 sparse 路线的候选获取行为，定义在 `SparseRetrieverConfig`：

| 参数 | 默认值 | 含义 |
|---|---|---|
| `MaxTerms` | 6 | 从 query 最多拆多少个关键词 |
| `PerTermFactor` | 4 | 每个 term 的候选放大倍数 |
| `MinPerTermK` | 20 | 每个 term 至少查多少条候选 |

举例：最终想要 5 条结果（`TopK=5`），`CandidateTopK=10`：

- `perTermLimit = CandidateTopK * PerTermFactor = 10 * 4 = 40`
- 但如果 `CandidateTopK=3`，`3 * 4 = 12 < 20`，则用 `MinPerTermK=20` 兜底

这三个参数平衡的是：召回面（多拿候选）、排序空间（给 BM25 留余地）、查询次数（每个 term 一次 Milvus Query）、延迟成本。

### 6.4 `SparseWeight = 0.3` 为什么不是 0.5

默认配置是 `DenseWeight = 0.7`、`SparseWeight = 0.3`，dense 占主导。原因是：

1. 大多数语义类 query 主要靠 dense 召回。
2. sparse 是补充，负责救关键词、缩写、实体词这类 dense 容易漏的场景。
3. 如果 sparse 权重太高，关键词命中但语义不相关的文档会挤掉语义相关的文档。

这个权重可以通过配置调整，也可以通过实验和评测来优化。

### 6.5 `HybridSearchRequest` 和 `RetrieveOptions` 为什么要分两层

| 结构体 | 职责 | 服务对象 |
|---|---|---|
| `RetrieveOptions` | 底层执行参数：TopK、Expr、Collection、语言分类 | `RetrieverService`（具体查 Milvus 的检索器） |
| `HybridSearchRequest` | 编排层任务参数：OriginalQuery、RewriteQuery、DenseQuery、SparseQuery、实验信息 | `HybridRetriever`（混合检索总控器） |

如果把编排层字段（如 `RewriteQuery`、`DenseQuery`、`SparseQuery`、`ExperimentID`）都塞进 `RetrieveOptions`，会导致：

1. dense 检索器收到一堆自己用不到的字段。
2. sparse 检索器也收到一堆自己用不到的字段。
3. 以后新增编排字段时，底层结构体越来越胖，职责污染。

所以分两层是"隔离"：`RetrieveOptions` 解决"某条路怎么查"，`HybridSearchRequest` 解决"整条混合检索链路怎么组织"。

### 6.6 `emptyReason` 空结果原因分类

在 `backend/internal/milvus/retrieval/fusion.go` 定义的常量：

| 常量 | 含义 |
|---|---|
| `EmptyReasonNone` | 有结果 |
| `EmptyReasonAfterRetrieve` | 多路召回结束后候选池就为空 |
| `EmptyReasonAfterFusion` | 召回有结果，但融合/去重后被全部淘空 |
| `EmptyReasonAfterFilter` | 后续重排/过滤/截断后结果为空 |
| `EmptyReasonAfterParentBudget` | 父子回填后 token 预算截断导致为空 |

这个分类让排障时能快速定位"空结果发生在哪个阶段"，而不是只能猜"检索不到"。

### 6.7 `route_contrib` 路由贡献记录

去重后的文档会在 `metadata["route_contrib"]` 里记录每条路由的贡献分：

```go
// 去重后把每条路由的归一化贡献分写入 metadata["route_contrib"]（如 {"dense":0.65,"sparse":0.30}）。
// floatMapToInterfaceMap 把 map[string]float64 转成 map[string]interface{}，以适配 metadata 的值类型；
// 后面统计 DenseContribution/SparseContribution 就靠这个字段判断每条结果主要来自哪条路。
doc.MetaData["route_contrib"] = floatMapToInterfaceMap(contrib)
```

比如一个文档同时被 dense 和 sparse 命中，`route_contrib` 可能是：

```json
{
  "dense": 0.65,
  "sparse": 0.30
}
```

这让后面统计 `DenseContribution`（dense 贡献数）和 `SparseContribution`（sparse 贡献数）成为可能，知道最终结果里有多少条主要来自 dense、多少条主要来自 sparse。

## 7. 当时 AI 为什么可能会这样设计

### 7.1 为什么 Sparse 用两段式（Milvus like + 应用层 BM25）而不是直接接 Elasticsearch

因为项目数据已经在 Milvus 里，如果为了 sparse 检索再引入 Elasticsearch，会带来：

1. 双写一致性：文档入库时要同时写 Milvus 和 ES，一致性维护复杂。
2. 运维成本：多一个中间件，多一份监控、备份、升级。
3. 数据同步延迟：ES 的索引更新可能有延迟，刚入库的文档搜不到。

用 Milvus `like` 做候选获取，不动底层存储架构，BM25 排序完全在应用层，可测试、可替换、可调参。这是"先把系统长出来，再逐步升级局部能力"的典型做法。

### 7.2 为什么 dense 和 sparse 要并发执行

因为 dense 和 sparse 的输入相同（同一个 query）、依赖独立（dense 依赖 embedding 模型 + Milvus 向量索引，sparse 依赖 Milvus like 查询），没有串行等待的理由。

并发执行后，整条链路的延迟约等于 `max(dense_ms, sparse_ms)`，而不是 `dense_ms + sparse_ms`。

更重要的是，并发后整条链路的认知模型更清楚：route 独立执行 → route 独立产出 → route 独立打点 → 编排层统一汇总。这是后面继续扩多路召回的基础形状。

### 7.3 为什么单路失败不整体报错

因为混合检索的目标之一是提升系统鲁棒性。如果 sparse 一时失败（比如某个 term 的 like 查询超时），但 dense 还能工作，这个请求从用户视角仍然可能是成功的。

如果要求任何一路失败就整个报错，那混合检索反而把系统可用性做差了——本来单路 dense 能用的，加了 sparse 后反而更容易失败。

只有两路都失败才报错，这是多路召回提升可用性的关键设计。

### 7.4 为什么融合默认用 MinMax 而不是 RRF

MinMax 归一化保留了绝对分数差异信息：一个 dense 分数 0.95 的文档比 0.60 的文档明显更相关，归一化后差异仍在。

RRF 只看排名，不看分数差异：排名第 1 和第 2 的文档，即使分数差很大，RRF 给的分差也很小。

在项目早期，dense 分数的区分度通常还不错，MinMax 能利用这个信息。RRF 更适合分数区分度差、或者不同 route 分数完全不可比的场景。

项目两种策略都实现了，默认用 `minmax_v1`，可以通过配置切换到 `rrf_v1`，方便后续用评测对比。

### 7.5 为什么要在每条文档上写 `source` 嵌套 map

因为检索结果最终会传给前端、SDK、Agent，`metadata` 是公共输出。如果路由信息直接散落在 `metadata` 顶层，容易和业务元数据混淆。

`source` 是一个专门的嵌套 map，只记录"这条结果从哪来"：route、retriever_version、collection。这样业务元数据（document_id、chunk_id、kb_id）和检索来源信息分开，不会互相污染。

### 7.6 为什么 `HybridRetriever` 初始化时就把 `SparseRetriever` 建好

因为混合检索属于热路径（每次用户查询都会走），不适合每次请求临时组装依赖。初始化时就把对象图准备好，请求路径只做执行，不做依赖拼装，延迟和复杂度都会更稳。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

### 8.1 让 AI 先读懂当前实现

```text
请你先阅读当前项目里的混合检索（Hybrid Retrieval）相关代码。
请先不要改代码。

重点文件包括但不限于：
1. backend/internal/milvus/retrieval/search.go（Dense 检索入口）
2. backend/internal/milvus/retrieval/sparse_search.go（Sparse 检索入口）
3. backend/internal/milvus/retrieval/sparse_inverted_index.go（BM25 倒排索引）
4. backend/internal/milvus/retrieval/hybrid_search.go（混合检索编排）
5. backend/internal/milvus/retrieval/fusion.go（融合策略）
6. backend/internal/milvus/retrieval/dedupe.go（去重）
7. backend/internal/milvus/retrieval/options.go（检索参数）

请输出：
1. Dense 路线的执行链路：从 query 到 Milvus 搜索到结果组装。
2. Sparse 路线的两段式设计：Milvus like 候选获取 + 应用层 BM25 排序。
3. Hybrid 编排器如何并发执行两路、如何收集结果、如何处理单路失败。
4. 融合策略 MinMax 和 RRF 的区别，默认用的是哪个。
5. 去重的 key 是什么，route_contrib 记录了什么。
6. 你认为最容易出问题的地方。
```

### 8.2 让 AI 设计一个 sparse 参数调优方案

```text
我想在当前项目中优化 Sparse 路线的参数，比如 MaxTerms、PerTermFactor、MinPerTermK、DenseWeight、SparseWeight。

请先基于现有 sparse_search.go 和 hybrid_search.go 设计调优方案，不要直接写代码。

要求：
1. 先说明每个参数当前默认值和影响。
2. 设计一组对照实验：只改一个参数，看指标变化。
3. 说明需要观察哪些指标（Recall@K、MRR、P95、sparse_hits、dense_hits）。
4. 说明如何用项目的评测框架跑对比。
5. 说明参数调整后可能导致什么副作用。
6. 输出需要修改的配置、测试点、回滚方案。
```

### 8.3 让 AI 扩展第三路召回

```text
我想在当前项目的 HybridRetriever 里增加第三路召回（比如：规则召回 / tag 召回 / query 分解召回）。

请先基于现有 hybrid_search.go 的并发编排模式设计扩展方案，不要直接写代码。

要求：
1. 不破坏现有 dense + sparse 两路的逻辑。
2. 新 route 必须实现什么接口才能接入。
3. HybridSearchRequest 需要新增哪些字段。
4. 融合策略 FusionConfig 需要怎么扩展（从两路变三路）。
5. 去重逻辑是否需要改动。
6. route 级监控和日志需要补什么。
7. 如何用 feature flag 控制新 route 的开关。
8. 输出需要修改的文件、关键函数、测试点、回滚方案。
```

### 8.4 让 AI 审查混合检索链路的安全性

```text
请审查当前项目的混合检索链路是否存在以下风险：

1. sparse route 的 like 查询是否有 SQL 注入风险（escapeLikeValue 是否覆盖所有特殊字符）。
2. dense 和 sparse 是否遵守了同一知识库过滤边界（baseExpr 是否正确拼接）。
3. 单路失败时是否会污染另一路的结果。
4. 融合后的分数是否可能溢出或变成 NaN。
5. 去重 key 是否在文档没有 document_id 时仍然稳定。
6. BM25 的 totalDocs 为 0 时是否会 panic。
7. 并发 goroutine 是否有资源泄漏（channel 是否正确关闭）。

请按"风险点、当前代码是否已处理、建议补充测试"三列输出。
```

### 8.5 让 AI 补测试

```text
请为当前项目的混合检索链路补充测试。

要求覆盖：
1. BM25 排序：多 term query 时命中更多词的文档分数更高。
2. BM25 边界：空候选集、空 query terms 时不 panic。
3. MinMax 融合：归一化后分数在 0-1 范围内。
4. RRF 融合：排名越高分数越高。
5. 去重：同一文档被两路命中时只保留一份，route_contrib 合并。
6. 单路失败：dense 失败但 sparse 成功时仍返回结果。
7. 两路都失败时返回错误。
8. extractSparseTerms：停用词过滤、过短词过滤、去重。

请先列测试清单，再说明每个测试应该放在哪个 package。
```

## 9. 如何检查 AI 写得对不对

以后让 AI 改这块功能，可以按下面清单审查。

| 检查项 | 为什么重要 |
|---|---|
| dense 和 sparse 是否遵守同一过滤边界（baseExpr 拼接） | 防止 sparse 串库，查出越权数据 |
| sparse route 的 like 表达式是否做了 escapeLikeValue | 防止特殊字符破坏表达式或改变查询语义 |
| 并发执行后 channel 是否正确关闭（close(resultCh)） | 防止 goroutine 泄漏 |
| 单路失败时是否仍然返回另一路结果 | 保证混合检索提升可用性而不是降低 |
| 两路都失败时是否返回错误 | 不能静默吞错 |
| 融合后分数是否经过归一化 | 防止量纲不同的分数直接比较导致排序错误 |
| 权重是否做了归一化（DenseWeight + SparseWeight = 1） | 防止加权后分数超出合理范围 |
| 去重 key 在没有 document_id 时是否用 pseudo ID 兜底 | 防止同一 chunk 被两路命中后无法去重 |
| BM25 在 totalDocs=0 或空 terms 时是否安全返回空 | 防止 panic |
| 每条结果是否写入 route 标识 | 排障和贡献度统计的前提 |
| CandidateTopK 是否大于最终 TopK | 给融合和重排留操作空间 |
| sparse term 提取是否过滤了停用词和过短词 | 防止无效词污染候选集 |
| 是否有 route 级监控指标（ObserveRetrieveRoute） | P95 变慢时能定位是 dense 还是 sparse |
| 结构化日志是否一次性打全关键信息 | 排障时不用翻多条日志 |
| feature flag 是否能控制混合检索开关 | 新链路出问题时可秒回滚 |

## 10. 常见问题和排障方法

### 10.1 Sparse 路线一直返回空结果

症状：dense 能搜到结果，但 sparse 的 `SparseHits` 一直是 0。

可能原因：

1. **term 提取为空**：query 全是停用词或过短词，被 `extractSparseTermsDetailed` 全部过滤。
2. **like 查询没命中**：Milvus Collection 的 `content` 字段内容为空，或者 term 和文档内容大小写不一致（项目已转小写，但需确认文档入库时也做了归一化）。
3. **过滤表达式太严**：`baseExpr` 里 `kb_id` 或 `kb_scope` 条件把候选全过滤掉了。
4. **Collection 错误**：sparse 查的 Collection 和 dense 不一样（检查 `req.Collection` 是否正确传递）。

排查方法：

1. 看 trace 里的 `SparseTerms` 是否为空——如果为空，说明 term 提取就失败了。
2. 看 `SparseCandidateBefore` 是否为 0——如果为 0，说明 Milvus like 查询没命中任何文档。
3. 看 `SparseFallbackReason` 是否有值——`provider_error` 说明 Milvus Query 报错了。
4. 用 `milvusctl -cmd retrieve` 直接查同一个 Collection，确认数据是否存在。

### 10.2 混合检索后结果反而比纯 Dense 差

症状：开了混合检索后，某些 query 的召回质量下降。

可能原因：

1. **SparseWeight 太高**：关键词命中但语义不相关的文档挤掉了语义相关的文档。尝试调低 `SparseWeight`。
2. **MaxTerms 太大**：从 query 拆出太多关键词，噪音词污染了候选集。
3. **BM25 长文档偏向**：长文档天然更容易命中更多词，BM25 虽然有长度归一化，但极端情况仍可能偏向长文档。
4. **融合策略不适合**：MinMax 可能被极端分数拉偏，尝试切换到 RRF。

排查方法：

1. 用检索实验室（Debug Trace）看每条最终结果的 `route` 和 `route_contrib`，判断是 sparse 挤掉了 dense 的好结果，还是 dense 本身就没召回。
2. 对比开/关混合检索的评测指标（Recall@K、MRR）。
3. 尝试用 `ForceRewriteOff` 和 `FeatureFlags.EnableHybridRetrieval` 关闭混合检索，对比效果。

### 10.3 并发执行后偶发超时

症状：混合检索的 P95 延迟比纯 dense 高很多，偶发超时。

可能原因：

1. **sparse 的 Milvus like 查询慢**：`content like "%term%"` 是全表扫描，数据量大时很慢。
2. **MaxTerms 太大**：每个 term 一次 Milvus Query，6 个 term 就是 6 次查询，串行执行。
3. **perTermLimit 太大**：每个 term 查太多候选，传输和解析耗时。

排查方法：

1. 看 trace 里的 `dense_ms` 和 `sparse_ms`，确认慢在哪一路。
2. 看 `PerTermCandidateCount`，确认每个 term 查了多少条。
3. 考虑调小 `MaxTerms` 或 `PerTermFactor`。
4. 考虑给 sparse route 设置 `TimeoutMS`，超时后降级返回空。

### 10.4 去重后结果数量异常减少

症状：dense 召回 10 条，sparse 召回 8 条，但去重后只剩 5 条。

可能原因：

1. **两路命中了大量相同文档**：这是正常现象，说明两路在某些 query 上高度重叠。
2. **pseudo ID 不稳定**：如果文档没有 `document_id` + `chunk_id`，pseudo ID 会退化成 `content`，而 dense 和 sparse 返回的 content 可能有微小差异（比如空格），导致同一文档被识别成两个 key。

排查方法：

1. 看 trace 里 `Dedupe.BeforeCount` 和 `Dedupe.AfterCount`，确认去重比例。
2. 检查文档入库时是否正确写入了 `document_id` 和 `chunk_id` 元数据。
3. 看 `Removed` 列表里被去重的文档 key，确认是否真的是同一文档。

### 10.5 BM25 分数全是 0

症状：sparse route 返回了文档，但 `sparse_score` 全是 0。

可能原因：

1. **候选文档的 content 为空**：`tokenizeWithFreq` 对空文本返回空 map，BM25 无词可算。
2. **term 和文档内容大小写不一致**：项目在 term 提取和文档切词时都做了 `ToLower`，但如果文档入库时 content 有异常大小写，可能不匹配。
3. **所有 term 的 DF 都是 0**：term 不在任何候选文档中出现（like 查询命中了，但 BM25 切词方式和 like 匹配方式不同）。

排查方法：

1. 检查候选文档的 `content` 字段是否有值。
2. 对比 `extractSparseTermsDetailed` 和 `tokenizeWithFreq` 的切词规则是否一致——两者都用 `strings.FieldsFunc` + 非字母数字切词 + `ToLower`，应该一致。
3. 看 `SparseCandidateBefore` 和 `SparseCandidateAfter` 的差异，确认 BM25 排序是否淘汰了大量候选。

## 11. 本节总结和练习

这一节真正要记住的是三句话：

1. **Dense 擅长语义相近，Sparse 擅长关键词、实体、缩写**。企业 RAG 不能只靠向量检索，因为函数名、产品名、缩写词这类"必须字面命中"的词，向量检索容易漏。混合检索让两路互补，既不丢语义召回，也不丢关键词命中。
2. **本项目的 Sparse 路线采用两段式设计**：先用 Milvus `Query + like` 做候选获取（不改底层存储），再在应用层构建显式倒排索引做 BM25 精排。这个设计让 sparse 检索可以快速落地，同时保持可测试、可替换、可调参。
3. **Hybrid 编排器的核心是并发执行 + 单路容错**。dense 和 sparse 用两个 goroutine 并发跑，通过 channel 收集结果。单路失败时另一路结果仍可用，只有两路都失败才报错。这既降低了延迟，又提升了系统可用性。

练习题：

1. 用自己的话解释：为什么 query `runtime.GOMAXPROCS 怎么影响 P 的数量` 适合用 sparse 增强？而 query `Go 里面协程调度是怎么做的` 主要靠 dense？
2. 找到 `backend/internal/milvus/retrieval/hybrid_search.go` 的 `SearchWithRequestAndMetrics`，画出从 query 进入到最终结果返回的完整流程，标出并发执行、融合、去重、重排发生的位置。
3. 找到 `backend/internal/milvus/retrieval/sparse_inverted_index.go` 的 `Search` 方法，解释 BM25 公式里 `idf`、`tf`、`norm` 三个部分分别惩罚了什么。
4. 找到 `backend/internal/milvus/retrieval/fusion.go` 的 `fuseMinMaxCandidates` 和 `fuseRRFCandidates`，解释两种融合策略的区别，以及为什么默认用 MinMax。
5. 找到 `backend/internal/milvus/retrieval/sparse_search.go` 的 `SearchCandidates`，解释 `baseExpr` 和 `likeExpr` 为什么要用 `&&` 拼接，如果漏了 `baseExpr` 会发生什么。
6. 让 AI 根据第 8.3 节提示词为本项目设计第三路召回（比如 tag 召回），然后你自己检查 AI 是否正确处理了：并发编排扩展、融合权重扩展、去重 key 一致性、route 标识、feature flag 开关这五个点。
