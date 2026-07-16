# 01-02 Embedding、向量空间与相似度：项目功能精读

> **DDD 重构后的阅读导航（2026-07）**：查询向量化的在线 HTTP 主链是 `backend/api/handler/kb/handler.go` → `backend/internal/contexts/retrieval/application/retrieve_executor.go` → `backend/internal/contexts/retrieval/infrastructure/*_retriever_adapter.go` → `backend/internal/milvus/retrieval/search.go`；文档向量化则从 `backend/internal/contexts/document/application/ingest_service.go` 经 `backend/internal/contexts/document/infrastructure/indexer_adapter.go` 委托 `backend/internal/milvus/storage/indexer.go`。两者必须处于同一向量模型空间。`RetrieveCoreService` 目前不是 HTTP 主链。

```mermaid
flowchart LR
  A["查询文本"] --> B["RetrieveExecutor"] --> C["检索适配器"] --> D["查询向量与 Milvus 搜索"]
  E["归一化文档"] --> F["IngestDocumentService"] --> G["IndexerAdapter"] --> H["文档向量与 Milvus 写入"]
  D -. "同一模型与维度" .- H
```

这一节不急着让你从零实现一个向量检索系统。我们的目标更直接：**读懂当前项目里 Embedding、Milvus 向量检索、Semantic Cache 这几段代码为什么这样写**。

很多同学第一次看这块代码会有一个感觉：每个单词好像都认识，但串起来就不知道系统到底在干什么。比如：

- 为什么配置里有 `Dimensions`？
- 为什么启动时要探测 embedding 维度？
- 为什么有 `GetEmbedder()` 和 `GetQueryEmbedder()` 两个入口？
- 为什么 Milvus Collection 会和 embedding 模型绑定？
- 为什么 Semantic Cache 存的是 `QueryEmbedding`？
- 为什么缓存 scope 里要有 `tenant_id`、`kb_ids`、`strategy_version`、`query_type`？

这一节就围绕这些问题展开。读完以后，你应该不是只知道“Embedding 是把文本变成向量”，而是能把本项目中的真实链路讲出来。

## 1. 学完这一节你应该能看懂什么

查询向量与文档向量虽然共用模型空间，但生命周期不同：查询侧允许命中短期进程内缓存，文档侧必须让每个 chunk 与自己的向量一一对齐后再写入 Collection。

```mermaid
flowchart TD
  A["查询文本"] --> B{"查询向量缓存命中？"}
  B -->|"是"| C["复用 query embedding"]
  B -->|"否"| D["调用 embedding 模型"] --> E["写查询向量缓存"] --> C
  C --> F["Milvus 相似度搜索"]
  G["文档 chunk"] --> H["逐块生成 document embedding"] --> I["校验向量维度"] --> J["chunk 与向量对齐写入"]
```

学完这一节，你应该能看懂以下项目内容：

| 能力 | 对应项目文件 |
|---|---|
| Embedding 服务如何创建 | `backend/internal/milvus/storage/embedding.go` |
| query embedding 缓存为什么存在 | `backend/internal/milvus/storage/embedding_cache.go` |
| 启动时为什么要探测维度 | `backend/internal/milvus/collection_resolver.go` |
| 文档入库时如何生成向量 | `backend/internal/milvus/storage/indexer.go` |
| query 检索时如何生成向量并搜索 Milvus | `backend/internal/milvus/retrieval/search.go` |
| Semantic Cache 为什么保存 query embedding | `backend/internal/cache/semantic/types.go` |
| Semantic Cache 怎么判断相似 query 是否命中 | `backend/api/handler/kb/semantic_cache_l2.go` |
| Semantic Cache 成功检索后怎么回填 | `backend/api/handler/kb/semantic_cache_l3.go` |
| Embedding 和 Milvus 的关键配置 | `backend/config.rag.example.yaml`、`backend/internal/config/config.go` |

这一节的学习目标不是背文件名，而是看懂一条完整链路：

```text
文档文本 -> chunk -> document embedding -> Milvus vector 字段
用户问题 -> query embedding -> Milvus 相似度搜索 -> TopK chunk
用户问题 -> query embedding -> Redis 中历史 query embedding -> Semantic Cache 命中判断
```

## 2. 先用业务场景讲清楚它为什么存在

假设知识库里有一段内容：

```text
goroutine 长时间不退出，通常和 channel 阻塞、context 没有取消、后台任务没有释放有关。
排查时可以观察 goroutine dump，检查是否有大量相同调用栈。
```

用户可能会这样问：

```text
Go 协程泄漏一般怎么定位？
```

这里有两个难点：

1. 用户说“协程”，文档写的是 `goroutine`。
2. 用户说“泄漏”，文档写的是“长时间不退出”。

如果只靠关键词匹配，系统可能搜不到。Embedding 的价值就是：让模型理解这两句话语义接近，然后把它们放到向量空间里相近的位置。

可以先把向量空间想成一张语义地图：

```text
"Go 协程泄漏怎么定位"
"goroutine 长时间不退出怎么排查"
```

这两句话在地图上应该很近。

而下面这句话应该远一些：

```text
"Redis AOF 重写什么时候触发"
```

本项目里有三处地方用到了这个能力：

1. 文档入库：把知识库 chunk 变成向量，写进 Milvus。
2. 用户检索：把用户 query 变成向量，去 Milvus 找相似 chunk。
3. 语义缓存：把用户 query 变成向量，和历史 query 的向量比较，判断能不能复用历史检索结果。

## 3. 先补齐必须懂的基础概念

这一节先把后面会出现的词讲清楚。不要急着看代码，否则会被字段名绕住。

### 3.1 Embedding 是什么

Embedding 可以理解成：**把文本变成一串数字**。

例如为了方便理解，假设模型输出 3 个数字：

```text
"Go 协程泄漏" -> [0.81, 0.12, 0.44]
"goroutine 不退出" -> [0.79, 0.15, 0.41]
"Redis AOF 重写" -> [0.10, 0.88, 0.22]
```

真实模型不会只输出 3 个数字，可能输出 1024、1536、2048、2560 个数字。这一串数字就叫向量。

本项目里创建 Embedding 服务的代码在：

```text
backend/internal/milvus/storage/embedding.go
```

它支持三类 provider：

| Provider | 用途 |
|---|---|
| `ark` | 火山引擎/豆包类 embedding 服务 |
| `openai` | OpenAI 兼容 embedding 接口 |
| `mock` | 本地测试使用，不依赖真实模型 |

### 3.2 query 是什么

query 就是用户这次问的问题。

例如：

```text
Go 协程泄漏怎么定位？
```

在代码里，query 通常是一个字符串，但在检索系统里它不是普通字符串。它会先被 embedding 模型转成 query vector，然后再拿这个 vector 去 Milvus 搜。

### 3.3 chunk 是什么

chunk 是文档切分后的片段。

一篇文档可能有几千字，不能直接整篇塞给模型检索和回答。所以系统会先把文档切成一段一段，每段就是一个 chunk。

比如一篇 Go 排障文档可以被切成：

```text
chunk 1: goroutine 泄漏的表现
chunk 2: goroutine dump 的查看方法
chunk 3: channel 阻塞的排查方式
```

本项目后续入库时，不是“一篇文档生成一个向量”，而是“每个 chunk 生成一个向量”。

### 3.4 向量维度是什么

向量维度就是 embedding 模型输出的数字个数。

```text
[0.1, 0.2, 0.3] 是 3 维
如果一串向量里有 1024 个数字，就是 1024 维
```

为什么这个概念重要？

因为 Milvus 建 Collection 时，vector 字段必须提前声明维度。假设 Collection 的 vector 字段是 1024 维，那么你不能往里面写 2048 维的向量。

可以把它想成一个固定长度的表格列：

```text
Collection vector 字段要求：每条记录必须有 1024 个数字
模型实际输出：2048 个数字
结果：写不进去
```

所以项目里对 `Dimensions` 非常敏感。

配置示例在 `backend/config.rag.example.yaml`：

```yaml
Embedding:
  Provider: "${EMBEDDING_PROVIDER}"
  Model: "${EMBEDDING_MODEL}"
  Dimensions: 2048

Milvus:
  CollectionName: "documents"
  MetricType: "COSINE"
```

### 3.5 探测维度是什么意思

“探测维度”听起来很专业，其实就是：**启动时问 embedding 模型一句测试文本，看它到底返回多少个数字**。

项目里用的是类似这样的思路：

```text
给模型输入 "dimension probe"
模型返回一个向量
看这个向量长度是多少
这个长度就是模型真实输出维度
```

为什么不能完全相信配置里的 `Dimensions`？

因为配置可能写错。比如你原来用 1024 维模型，后来换成 2048 维模型，但忘记改配置。如果系统继续按旧维度创建或使用 Collection，就会造成写入失败，或者新旧向量混在同一个逻辑空间里。

项目里的维度探测代码在：

```text
backend/internal/milvus/collection_resolver.go
```

核心函数是 `probeEmbeddingDimension`。

### 3.6 Collection 是什么

Milvus 里的 Collection 可以先理解成“向量数据库里的一张表”。

本项目把文档 chunk 写入 Collection，每条记录大致包含：

| 字段 | 含义 |
|---|---|
| `id` | chunk 的唯一 ID |
| `vector` | chunk 的 embedding 向量 |
| `content` | chunk 原文 |
| `metadata` | 文档、知识库、来源等元数据 |

代码里字段定义在：

```text
backend/internal/milvus/storage/indexer.go
```

### 3.7 MetricType 是什么

MetricType 是 Milvus 用来判断“两个向量有多接近”的计算方式。

本项目配置里默认是：

```yaml
MetricType: "COSINE"
```

`COSINE` 就是余弦相似度，关注两个向量方向是否接近。你可以粗略理解为：

```text
越接近 1，语义越相近
越接近 0，语义越不相关
```

Semantic Cache 里也用余弦相似度比较当前 query 和历史 query。

### 3.8 TopK 是什么

TopK 表示“返回最相似的前 K 条结果”。

比如：

```yaml
TopK: 5
```

意思是用户问一个问题后，Milvus 最多返回 5 个最相似的 chunk。

### 3.9 Semantic Cache 是什么

Semantic Cache 是语义缓存。

普通缓存通常要求 key 完全相同。比如：

```text
query = "Go 协程泄漏怎么定位？"
```

只有下一次 query 字符串完全一样，才命中缓存。

Semantic Cache 不一样。它判断的是语义是否接近：

```text
"Go 协程泄漏怎么定位？"
"goroutine 泄漏如何排查？"
```

这两个 query 字面不一样，但语义很接近。Semantic Cache 会把它们都转成 query embedding，然后计算相似度。如果相似度超过阈值，就可以复用历史检索结果。

### 3.10 scope 是什么

scope 可以理解成：**缓存允许共享的边界**。

Semantic Cache 不能让所有请求共享同一个缓存池。否则 A 租户查过的结果，B 租户可能命中，这是严重越权。

所以项目规定：只有在同一个缓存边界内，历史结果才允许复用。

本项目的 scope 包含：

| 字段 | 人话解释 |
|---|---|
| `tenant_id` | 哪个租户，可以理解成哪家公司或哪个业务空间 |
| `kb_ids` | 这次查的是哪些知识库 |
| `strategy_version` | 这次用的是哪套检索策略 |
| `query_type` | 这次 query 属于哪种查询类型 |

另外，Semantic Cache 命中时还要求 `top_k` 一致。因为用户要 3 条结果和要 10 条结果，返回规模不同，不能随便复用。

## 4. 本项目真实功能链路总览

现在把概念放回项目。

本项目里和 Embedding 相关的链路有四条：

```text
链路 A：服务启动链路
链路 B：文档入库链路
链路 C：用户检索链路
链路 D：Semantic Cache 链路
```

### 4.1 链路 A：服务启动时发生了什么

入口在：

```text
backend/internal/milvus/init.go
```

核心流程是：

```text
InitMilvusManager
-> 连接 Milvus
-> NewEmbeddingService
-> resolveKnowledgeCollection
-> 初始化 Document Splitter
-> NewIndexerServiceWithDimension
-> NewRetrieverService
-> 初始化 Hybrid Retriever
```

这条链路解决的是：系统启动时，把 Milvus、Embedding、切块、入库、检索这些组件串起来。

其中最关键的是三步：

1. 先创建 Embedding 服务。
2. 用 Embedding 服务探测真实向量维度。
3. 用这个维度创建或选择正确的 Milvus Collection。

为什么顺序是这样？

因为 Collection 的 vector 字段维度依赖 embedding 模型。你不知道模型真实输出多少维，就不能安全地决定写哪个 Collection。

### 4.2 链路 B：文档入库时如何生成向量

文档入库的主链路是：

```text
MarkdownImporter.ImportFile
-> 读取 Markdown 文件
-> 生成文档 metadata
-> SplitMarkdownDocument 切成 chunks
-> PrepareChunksForIndexing 准备 embedding 文本
-> IndexerService.Store
-> Embedding.EmbedStrings
-> FloatVectorDocumentConverter
-> InsertRows 写入 Milvus
```

重点在 `IndexerService.Store`：

```go
// 预分配容量，避免 append 时频繁扩容拷贝。
texts := make([]string, 0, len(docs))
// 遍历每个 chunk，提取真正用于 embedding 的文本。
// 注意：这里不直接用 doc.Content，而是用 ResolveEmbeddingText，
// 因为向量化文本可能拼接了标题、章节等上下文，让生成的向量更容易被正确召回。
for _, doc := range docs {
	texts = append(texts, chunkmeta.ResolveEmbeddingText(doc))
}

// 批量调用 embedding 模型，一次性把所有 chunk 文本转成向量。
// 批量调用比逐条调用更高效，也便于底层 batchingEmbedder 做分批控制。
vectors, err := s.config.Embedding.EmbedStrings(ctx, texts)
```

这段代码做了两件事：

1. 从每个 chunk 中取出真正要送去 embedding 的文本。
2. 批量调用 embedding 模型，把文本变成向量。

注意这里不是简单地写：

```go
texts = append(texts, doc.Content)
```

而是用了：

```go
chunkmeta.ResolveEmbeddingText(doc)
```

这说明项目设计时已经考虑了一个问题：**真正用于生成向量的文本，不一定等于原始 chunk 内容**。

举个例子。

原始 chunk 可能是：

```text
默认阈值是 0.92。
```

如果只把这句话送去 embedding，模型不知道“阈值”指的是 Semantic Cache 阈值、Rerank 阈值，还是别的阈值。

所以项目后续可以在 embedding 文本里补充标题、章节、文档来源：

```text
文档：Semantic Cache 设计
章节：命中阈值
内容：默认阈值是 0.92。
```

这样生成的向量更容易被正确召回。

### 4.3 链路 C：用户检索时如何生成 query vector

用户检索的核心代码在：

```text
backend/internal/milvus/retrieval/search.go
```

关键流程是：

```text
SearchWithExprAndMetrics
-> 检查 embedder 是否存在
-> 给 ctx 注入 embedding cache trace
-> embedder.EmbedStrings(query)
-> 把 []float64 转成 []float32
-> client.Search 调 Milvus
-> 解析结果为 schema.Document
-> 返回 SearchResult 和 SearchMetrics
```

关键代码：

```go
// 往 ctx 注入一个轻量级 trace 收集器，后续 embedding cache 可以把
// hit/miss/reason 写进去，供检索链路消费做排障。
traceCtx := storage.WithEmbeddingCacheTrace(ctx)
// 记录 query embedding 的耗时，用于线上排障时定位"慢在哪一步"。
embedStart := time.Now()
// 用带 trace 的 ctx 调 embedding，单条 query 传入。
// 如果 query embedder 开了进程内缓存，这里可能直接命中缓存不调外部模型。
vectors, err := embedder.EmbedStrings(traceCtx, []string{query})
embeddingMs := time.Since(embedStart).Milliseconds()
// 取出并消费 trace 收集器里记录的结果（是否命中缓存、原因、耗时），
// 后面会塞进 SearchMetrics 返回给上层做可观测性。
embeddingCacheTrace := storage.ConsumeEmbeddingCacheTrace(traceCtx)
```

这段代码不是只为了拿向量。它还记录了：

| 字段 | 含义 |
|---|---|
| `EmbeddingMs` | query embedding 花了多久 |
| `EmbeddingCacheEnabled` | query embedding 缓存是否开启 |
| `EmbeddingCacheHit` | 是否命中 query embedding 缓存 |
| `EmbeddingCacheLookupMs` | 查缓存和生成向量总共耗时 |
| `EmbeddingCacheReason` | hit、miss、singleflight_shared 等原因 |

企业项目里这些字段很有价值。因为当用户说“检索慢”的时候，你必须知道慢在哪里：

```text
是 embedding API 慢？
是 Milvus Search 慢？
是后处理慢？
还是缓存没命中？
```

### 4.4 链路 D：Semantic Cache 如何判断相似 query

Semantic Cache 的缓存结构在：

```text
backend/internal/cache/semantic/types.go
```

核心字段是：

```go
// Entry 是 Redis 中一条语义缓存记录的简化示意（完整结构见 5.6 节）。
// 它保存的是"一次历史检索结果的快照"，核心目的是用 query embedding 做相似度比较。
type Entry struct {
	// Query 是原始问题文本，主要用于调试和日志，不参与相似度计算。
	Query string `json:"query"`
	// QueryEmbedding 是问题的向量表示，语义缓存用它和当前 query embedding 算余弦相似度。
	// 用 float32 是为了和 Milvus 向量字段精度保持一致，减少存储体积。
	QueryEmbedding []float32 `json:"query_embedding"`
	// ResponsePayload 是历史检索结果的原始 JSON，命中后直接反序列化返回，避免重复检索。
	// 用 json.RawMessage 是为了延迟解码，写入时不需要预知结构。
	ResponsePayload json.RawMessage `json:"response_payload"`
	// TopK 是这次检索当时要求返回的条数，命中时必须和当前请求的 TopK 完全一致，
	// 否则结果规模不同不允许复用。
	TopK int `json:"top_k"`
}
```

为什么这里保存的是 `QueryEmbedding`？

因为 Semantic Cache 判断的是“当前 query 和历史 query 是否语义相似”，不是判断当前 query 和文档 chunk 是否相似。

命中流程在：

```text
backend/api/handler/kb/semantic_cache_l2.go
```

核心流程：

```text
trySemanticCacheHit
-> 检查是否允许查缓存
-> 构造 scope
-> 对当前 query 做 embedding
-> 从 Redis 取同 scope 下的历史 entry
-> 逐个计算 cosine similarity
-> 相似度超过 threshold 且 top_k 相同
-> 返回历史 retrieve response
```

关键判断：

```go
// 计算当前 query 向量和历史候选 query 向量的余弦相似度。
// 返回的 ok=false 表示两个向量维度不一致或存在零向量，无法安全比较。
similarity, ok := cosineSimilarity32(queryEmbedding, candidate.QueryEmbedding)
if !ok {
	// 维度不匹配或零向量，跳过这个候选，避免拿不可比的向量做判断。
	continue
}
if similarity < threshold {
	// 相似度低于阈值（默认 0.92），不允许命中缓存。
	// 这道防线防止语义不接近的 query 误复用了不相关的历史结果。
	continue
}
```

默认阈值在配置里：

```yaml
rag:
  semantic_cache:
    similarity_threshold: 0.92
```

这意味着：历史 query 和当前 query 的相似度低于 0.92，不允许命中。

## 5. 本项目核心代码精读

下面开始精读几个最关键的代码点。每段都按同一个节奏讲：它在哪、输入是什么、输出是什么、为什么这样写。

### 5.1 `NewEmbeddingService`：为什么要封装 Embedding 服务

文件：

```text
backend/internal/milvus/storage/embedding.go
```

核心代码：

```go
// NewEmbeddingService 根据配置创建 Embedding 服务。
// 输入：ctx 和 EmbeddingConfig（包含 Provider、Model、APIKey 等）。
// 输出：组装好的 EmbeddingService（内含 document embedder 和 query embedder 两个入口）。
// 它做三件事：选 provider、包批量控制、按需给 query 链路包缓存。
func NewEmbeddingService(ctx context.Context, cfg *config.EmbeddingConfig) (*EmbeddingService, error) {
	// 防御性检查：配置为空直接报错，避免后面空指针。
	if cfg == nil {
		return nil, fmt.Errorf("embedding config is nil")
	}
	// Model 是必填项，没有模型名无法调用 embedding API。
	if cfg.Model == "" {
		return nil, fmt.Errorf("embedding model is required")
	}

	var embedder embedding.Embedder
	var err error

	// 根据配置的 Provider 选择底层 embedding 实现。
	// ark = 火山引擎，openai = OpenAI 兼容接口（也是默认值），mock = 本地测试。
	switch cfg.Provider {
	case "ark":
		embedder, err = newArkEmbedder(ctx, cfg)
	case "mock":
		embedder, err = newMockEmbedder(cfg)
	case "openai", "":
		// 空字符串也走 openai，因为国内大多数 API 都兼容 OpenAI 接口。
		embedder, err = newOpenAIEmbedder(ctx, cfg)
	default:
		return nil, fmt.Errorf("unsupported embedding provider %q, supported: ark, openai", cfg.Provider)
	}
	if err != nil {
		return nil, err
	}

	// 如果配置了 BatchSize，用 batchingEmbedder 包装一层。
	// 它会把超大批量文本自动切成多个小批次调用，避免单次 API 请求超限。
	if batchSize := resolveEmbeddingBatchSize(cfg); batchSize > 0 {
		embedder = &batchingEmbedder{
			embedder:     embedder,
			maxBatchSize: batchSize,
		}
	}

	// queryEmbedder 默认和 document embedder 相同。
	queryEmbedder := embedder
	// 如果开启缓存，给 query 链路单独包一层进程内缓存。
	// 缓存只服务"单条 query"场景，文档入库仍走不带缓存的 embedder。
	if cfg.EnableCache {
		queryEmbedder = newCachedQueryEmbedder(
			embedder,
			time.Duration(cfg.CacheTTLSeconds)*time.Second,
			cfg.CacheMaxEntries,
		)
	}

	// 最终组装：embedder 给入库用，queryEmbedder 给检索用，model 记录模型名供维度探测等场景读取。
	return &EmbeddingService{
		embedder:      embedder,
		queryEmbedder: queryEmbedder,
		model:         cfg.Model,
	}, nil
}
```

这段代码的输入是 `EmbeddingConfig`，输出是 `EmbeddingService`。

它解决三个问题：

1. 根据配置选择真实 provider，比如 `ark`、`openai`、`mock`。
2. 给批量 embedding 包一层 batch 控制。
3. 如果开启缓存，给 query embedding 单独包一层进程内缓存。

这里最容易困惑的是：

```go
embedder
queryEmbedder
```

项目为什么要两个？

因为使用场景不一样。

| 入口 | 使用场景 | 为什么这样设计 |
|---|---|---|
| `GetEmbedder()` | 文档入库、切块、索引构建 | 需要稳定生成文档向量，不希望和 query 热点缓存混在一起 |
| `GetQueryEmbedder()` | 用户检索 query | query 可能短时间重复，可以加缓存和 trace 降低延迟 |

如果只有一个 embedder，缓存逻辑就会混入所有 embedding 场景。文档入库通常是批量文本，query 检索通常是单条短文本，它们的缓存策略不一样。

### 5.2 `cachedQueryEmbedder`：为什么 query embedding 可以缓存

文件：

```text
backend/internal/milvus/storage/embedding_cache.go
```

核心代码：

```go
// 当传入的文本数量不等于 1 时，说明是批量 embedding（多用于文档入库），
// 直接绕过缓存。原因是批量场景缓存命中率低、收益不稳定，
// 还容易和单条 query 缓存的工作负载混在一起造成干扰。
if len(texts) != 1 {
	trace.Reason = "batch_bypass" // 记录绕过原因，供 trace 解释"为什么没走缓存"
	// 绕过缓存，直接调底层 embedder 处理整批文本。
	vectors, err := c.base.EmbedStrings(ctx, texts, opts...)
	trace.LookupMs = time.Since(start).Milliseconds()
	if err != nil {
		// 即使绕过缓存，失败时也要记录 trace，保证排障信息完整。
		trace.Reason = "embed_failed"
		recordEmbeddingCacheTrace(ctx, trace)
		return nil, err
	}
	recordEmbeddingCacheTrace(ctx, trace)
	// cloneVectors 深拷贝返回，避免调用方修改 slice 反向污染底层缓存数据。
	return cloneVectors(vectors), nil
}
```

这段代码说明：缓存只服务“一条 query -> 一个 embedding”的场景。

如果传进来的是多条文本 batch，直接绕过缓存。原因是批量 embedding 多用于文档入库或批处理，缓存收益不稳定，还容易把不同工作负载混在一起。

再看命中逻辑：

```go
// 对 query 做 trim 作为缓存 key，保证 "  abc  " 和 "abc" 能命中同一条缓存。
normalized := strings.TrimSpace(texts[0])
// 先查进程内缓存，看这条 query 之前是否已经算过 embedding。
if vector, ok := c.get(normalized); ok {
	// 命中缓存：标记 hit，记录耗时，直接返回缓存的向量。
	// 这里不再调外部 embedding 模型，省掉一次 API 往返。
	trace.Hit = true
	trace.Reason = "hit"
	trace.LookupMs = time.Since(start).Milliseconds()
	recordEmbeddingCacheTrace(ctx, trace)
	// 返回格式是 [][]float64（单条向量包一层 slice），和底层 embedder 接口保持一致。
	return [][]float64{vector}, nil
}
```

这里的 key 是 trim 后的 query 文本。命中后直接返回缓存里的向量，不再调外部 embedding 模型。

还有一个并发优化：

```go
// singleflight 用来收敛并发请求：
// 如果同一时刻有 10 个完全相同的 query 进来，只让第一个请求真正去调 embedding 模型，
// 其余请求阻塞等待并复用第一个请求的结果（shared=true）。
value, err, shared := c.group.Do(normalized, func() (interface{}, error) {
	// 进入闭包后再次查缓存：可能在等待期间已被其他请求填入。
	if vector, ok := c.get(normalized); ok {
		return vector, nil
	}

	// 缓存未命中，调底层 embedder 真正生成 embedding。
	vectors, embedErr := c.base.EmbedStrings(ctx, []string{normalized}, opts...)
	if embedErr != nil {
		return nil, embedErr
	}
	// 防御性检查：模型返回空向量属于异常，不能写入缓存否则后续都命中坏数据。
	if len(vectors) == 0 || len(vectors[0]) == 0 {
		return nil, fmt.Errorf("embedding is empty")
	}

	// 用 append([]float64(nil), ...) 做深拷贝，把向量写入缓存。
	// 这样缓存里的 vector 和返回给调用方的 vector 是独立的两份 slice，
	// 调用方修改自己的副本不会污染缓存。
	vector := append([]float64(nil), vectors[0]...)
	c.put(normalized, vector)
	// 再次深拷贝返回，保证 singleflight 共享的值也不会被任一调用方修改。
	return append([]float64(nil), vector...), nil
})
```

`singleflight` 的作用是：如果同一时刻有 10 个完全相同的 query 进来，只让第一个请求真的去调 embedding 模型，其余请求复用第一个请求的结果。

这就是 `singleflight_shared` 的含义。

### 5.3 `probeEmbeddingDimension`：为什么启动时要问模型真实维度

文件：

```text
backend/internal/milvus/collection_resolver.go
```

核心代码：

```go
// probeEmbeddingDimension 在启动时探测 embedding 模型真实输出的向量维度。
// 输入：ctx 和已创建好的 EmbeddingService。
// 输出：模型实际返回的向量维度（int）。
// 为什么不直接信任配置里的 Dimensions？因为配置可能写错或过时，
// 如果模型实际输出 2048 维但配置写 1024 维，按旧维度建 Collection 会导致写入失败。
func probeEmbeddingDimension(ctx context.Context, embeddingService *storage.EmbeddingService) (int, error) {
	// 防御性检查：embedding 服务未初始化就不能探测。
	if embeddingService == nil {
		return 0, fmt.Errorf("embedding service is nil")
	}

	// 用一句固定测试文本 "dimension probe" 调 embedding 模型。
	// 不关心向量内容是什么，只关心它返回了多少个数字。
	vectors, err := embeddingService.GetEmbedder().EmbedStrings(ctx, []string{"dimension probe"})
	if err != nil {
		return 0, fmt.Errorf("failed to probe embedding dimension: %w", err)
	}
	// 防御性检查：模型返回空向量属于异常，无法推断维度。
	if len(vectors) == 0 || len(vectors[0]) == 0 {
		return 0, fmt.Errorf("embedding dimension probe returned empty vectors")
	}

	// 向量的元素个数就是模型真实输出维度，后续用它来创建或选择正确的 Milvus Collection。
	return len(vectors[0]), nil
}
```

这段代码输入是一句测试文本，输出是模型真实向量维度。

人话解释：

```text
系统启动时先问模型一句 "dimension probe"。
模型返回一个向量。
len(vectors[0]) 就是这个模型实际输出多少维。
```

为什么要这样做？

因为配置文件可能不可信。比如：

```yaml
Embedding:
  Model: "new-embedding-model"
  Dimensions: 1024
```

但新模型实际输出 2048 维。如果项目不探测，继续按 1024 维去写 Milvus，就会出现维度不匹配。

接下来这段逻辑会检查已有 Collection：

```go
// 如果已有 Collection 的 vector 字段维度和模型探测出的维度一致，
// 说明可以安全复用现有 Collection，直接返回。
if currentDim == expectedDim {
	return baseCollection, nil
}

// 维度不一致：不能往旧 Collection 里写新维度的向量（会写入失败），
// 也不能混用不同维度的向量（语义空间不同）。
// 所以按模型名+维度生成一个新的 Collection 名称来隔离不同向量空间。
candidate := buildDimensionScopedCollectionName(baseCollection, model, expectedDim)
```

含义是：

```text
如果已有 Collection 维度和模型维度一致，继续用原 Collection。
如果不一致，就按模型和维度生成一个新的 Collection 名称。
```

例如：

```text
原 Collection: documents
新模型: doubao-embedding
新维度: 2048
新 Collection 可能变成: documents_doubao_embedding_dim2048
```

这样做是为了避免把不同维度、不同模型生成的向量混在一起。

### 5.4 `IndexerService.Store`：文档向量是怎么写进 Milvus 的

文件：

```text
backend/internal/milvus/storage/indexer.go
```

核心代码：

```go
// 从每个 chunk 中提取真正用于 embedding 的文本（可能含标题、章节等上下文）。
// 预分配容量避免频繁扩容。
texts := make([]string, 0, len(docs))
for _, doc := range docs {
	texts = append(texts, chunkmeta.ResolveEmbeddingText(doc))
}

// 批量调用 embedding 模型，把所有 chunk 文本一次性转成向量。
vectors, err := s.config.Embedding.EmbedStrings(ctx, texts)
if err != nil {
	return nil, fmt.Errorf("failed to embed documents: %w", err)
}
// 防御性检查：返回的向量数量必须和传入的 chunk 数量一致。
// 如果数量不匹配，后续无法确定哪个向量对应哪个 chunk，继续写入会造成数据错位。
if len(vectors) != len(docs) {
	return nil, fmt.Errorf("embedding result length mismatch: %d != %d", len(vectors), len(docs))
}
```

输入是 `docs []*schema.Document`，也就是切好的 chunks。

输出是写入 Milvus 后的 document IDs。

这段代码最关键的检查是：

```go
// 这个检查确保"每个 chunk 都有且仅有一个向量"。
// 传入 10 个 chunk，模型却只返回 9 个向量，就无法对齐，继续写入 Milvus 会造成数据错位。
len(vectors) != len(docs)
```

为什么要检查？

因为每个 chunk 应该对应一个向量。如果传入 10 个 chunk，模型却只返回 9 个向量，后面就不知道哪个向量对应哪个 chunk 了。继续写入会造成数据错位。

接着项目会把文档和向量转成 Milvus row：

```go
// 调用 DocumentConverter 把 chunk 文档和向量转成 Milvus 能写入的 row 结构。
// 这里传入的 vectors 是 []float64，converter 内部会转成 Milvus 需要的 []float32。
rows, err := s.config.DocumentConverter(ctx, docs, vectors)
```

对应 converter 在：

```text
backend/internal/milvus/storage/converter.go
```

其中会把 `[]float64` 转成 `[]float32`：

```go
// embedding SDK 返回的是 Go 的 float64，但 Milvus 的 FloatVector 字段要求 float32。
// 这里做存储格式适配：逐个元素从 float64 转成 float32。
// 精度损失可忽略（embedding 向量本身是浮点近似值），但体积减半，写入更快。
vector := make([]float32, len(vectors[idx]))
for i, v := range vectors[idx] {
	vector[i] = float32(v)
}
```

为什么要转？

因为 embedding SDK 返回的是 Go 里的 `float64`，而 Milvus 的 FloatVector 字段使用的是 `float32`。这里是在做存储格式适配。

### 5.5 `SearchWithExprAndMetrics`：query 是怎么变成检索结果的

文件：

```text
backend/internal/milvus/retrieval/search.go
```

核心代码：

```go
// 用带 trace 的 ctx 调 embedding，把用户 query 转成向量。
// 如果 query embedder 开了缓存，这里可能直接命中不调外部模型。
vectors, err := embedder.EmbedStrings(traceCtx, []string{query})
if err != nil {
	// 即使 embedding 失败，也要把已采集的 Metrics 带回去，
	// 这样上层能看到 EmbeddingMs 和缓存 trace，方便定位"为什么失败"。
	return &SearchResult{
		Metrics: SearchMetrics{
			EmbeddingMs:            embeddingMs,            // query embedding 耗时
			EmbeddingCacheEnabled:  embeddingCacheTrace.Enabled,  // query embedding 缓存是否开启
			EmbeddingCacheHit:      embeddingCacheTrace.Hit,      // 是否命中 query embedding 缓存
			EmbeddingCacheLookupMs: embeddingCacheTrace.LookupMs, // 查缓存+生成向量总耗时
			EmbeddingCacheReason:   embeddingCacheTrace.Reason,   // hit/miss/singleflight_shared 等原因
		},
	}, fmt.Errorf("failed to embed query: %w", err)
}

// embedding SDK 返回 float64，Milvus Search 需要 float32，这里做格式转换。
// 和文档入库时的 converter.go 转换逻辑一致，保证写入和检索用同一精度。
queryVector := make([]float32, len(vectors[0]))
for i, value := range vectors[0] {
	queryVector[i] = float32(value)
}
```

这一步把用户 query 转成 Milvus 能搜索的向量。

接着调用 Milvus：

```go
// 调用 Milvus 做向量相似度搜索，用 queryVector 去 VectorField 字段里找最相似的 chunk。
searchResults, err := client.Search(
	ctx,
	collectionName,                        // 搜哪个 Collection
	[]string{},                            // partition 列表，空表示搜所有分区
	expr,                                  // 过滤表达式，比如只查某个知识库的 chunk
	[]string{"id", "content", "metadata"}, // OutputFields：返回哪些字段
	[]entity.Vector{entity.FloatVector(queryVector)}, // 搜索向量，转成 Milvus 认识的 FloatVector 类型
	config.VectorField,                    // Milvus 中存向量的字段名，本项目是 "vector"
	config.MetricType,                     // 相似度算法，比如 COSINE（余弦相似度）
	topK,                                  // 返回前 K 条最相似的结果
	searchParam,                           // 索引搜索参数（如 AUTOINDEX 的搜索参数）
)
```

这段参数看起来多，我们拆开看：

| 参数 | 含义 |
|---|---|
| `collectionName` | 搜哪个 Collection |
| `expr` | 过滤表达式，比如只查某个知识库 |
| `OutputFields` | 返回哪些字段，这里要 `id`、`content`、`metadata` |
| `queryVector` | 用户问题生成的向量 |
| `VectorField` | Milvus 中哪个字段存向量，本项目是 `vector` |
| `MetricType` | 相似度算法，比如 `COSINE` |
| `topK` | 返回前几条 |

Milvus 返回的是向量相似结果。项目再把它转成 `schema.Document`，供后续 Rerank、证据拼接、回答生成使用。

### 5.6 `semantic.Entry`：为什么缓存里存 query embedding

文件：

```text
backend/internal/cache/semantic/types.go
```

核心结构：

```go
// Entry 是 Redis 中真正存储的一条语义缓存记录（此处为精简版，完整结构见源码 types.go）。
// 它保存的是"一次历史检索结果的快照"，核心目的是用 QueryEmbedding 做相似度比较。
type Entry struct {
	// === 标识与隔离字段 ===
	EntryID string `json:"entry_id"` // 缓存条目的唯一 ID，用于 Touch 续期和日志追踪

	// === 缓存共享边界（scope）字段，决定哪些请求可以互相复用 ===
	TenantID        uint64   `json:"tenant_id"`        // 哪个租户，防止跨租户越权命中
	KBIDs           []uint64 `json:"kb_ids"`           // 查的是哪些知识库，防止跨知识库复用结果
	StrategyVersion string   `json:"strategy_version"` // 检索策略版本，不同策略结果不应互相复用
	QueryType       string   `json:"query_type"`      // 查询类型（如普通问答、调试查询），策略不同不可复用

	// === 核心数据字段 ===
	Query          string    `json:"query"`           // 原始问题文本，主要用于调试和日志，不参与相似度计算
	QueryEmbedding []float32 `json:"query_embedding"` // 问题的向量表示，语义缓存用它和当前 query embedding 算余弦相似度
	ResponsePayload json.RawMessage `json:"response_payload"` // 历史检索结果的原始 JSON，命中后直接反序列化返回，避免重复检索

	// === 契约字段 ===
	TopK int `json:"top_k"` // 这次检索当时要求的返回条数，命中时必须和当前请求 TopK 完全一致
}
```

这里不要把 Semantic Cache 和 Milvus 向量检索混在一起。

Milvus 向量检索比较的是：

```text
当前 query embedding vs 文档 chunk embedding
```

Semantic Cache 比较的是：

```text
当前 query embedding vs 历史 query embedding
```

所以缓存 Entry 里要保存 `QueryEmbedding`。它不是为了搜文档，而是为了判断“这次问题和上次问题是不是足够像”。

### 5.7 `trySemanticCacheHit`：语义缓存怎么命中

文件：

```text
backend/api/handler/kb/semantic_cache_l2.go
```

核心流程：

```go
// scope 就是缓存隔离边界。
// 只有 tenant、kb、strategy、query_type 都一致的请求，才允许互相复用结果。
scope := semanticcache.Scope{
	TenantID:        input.TenantID,                       // 哪个租户，防止跨租户越权
	KBIDs:           append([]uint64(nil), input.KBIDs...), // 深拷贝，避免修改原始 slice
	StrategyVersion: strings.TrimSpace(input.StrategyVersion), // trim 防止前后空格导致 scope 不一致
	QueryType:       strings.TrimSpace(input.QueryType),   // 同上
}
```

这一步先确定缓存边界。

然后生成当前 query embedding：

```go
// 对当前 query 做 embedding，生成用于相似度比较的向量。
// trim 保证 "  abc  " 和 "abc" 生成同一个向量，避免空格差异导致缓存失效。
vectors, err := embedder.EmbedBatch(embedCtx, []string{strings.TrimSpace(input.Query)})
// Redis 里缓存的 QueryEmbedding 是 float32，这里把 embedding 返回的 float64
// 统一转成 float32 再算相似度，保证精度一致。
queryEmbedding := float64VectorTo32(vectors[0])
```

再取候选缓存：

```go
// 从 Redis 取同 scope 下的历史候选 entry，最多取 MaxCandidates 条。
// 这些候选是之前回填进来的历史检索结果，后续逐个算相似度判断能否命中。
lookup, err := store.GetCandidates(ctx, scope, config.Global.RAG.SemanticCache.MaxCandidates)
```

最后逐个算相似度：

```go
// 遍历所有候选 entry，逐个判断能否命中。
// 这段逻辑有三道防线：TopK 一致、相似度可计算、相似度超阈值。
for _, candidate := range lookup.Candidates {
	// 第一道防线：TopK 不一致直接跳过。
	// 用户要 10 条结果不能复用只存了 3 条结果的缓存，否则返回规模不够。
	if candidate == nil || candidate.TopK != input.TopK {
		continue
	}
	// 第二道防线：算余弦相似度，ok=false 表示维度不匹配或零向量，无法安全比较。
	similarity, ok := cosineSimilarity32(queryEmbedding, candidate.QueryEmbedding)
	if !ok {
		continue
	}
	// 第三道防线：相似度低于阈值（默认 0.92）不允许命中。
	// 防止语义不接近的 query 误复用了不相关的历史结果。
	if similarity < threshold {
		continue
	}
	// 三道防线都通过，记录相似度最高的候选作为最终命中。
	if bestEntry == nil || similarity > bestSimilarity {
		bestEntry = candidate
		bestSimilarity = similarity
	}
}
```

这段逻辑有三个关键防线：

1. scope 不一致，不会进入同一个候选池。
2. `TopK` 不一致，不允许复用。
3. 相似度低于阈值，不允许命中。

这不是“代码写复杂了”，而是在防止缓存污染。

### 5.8 `backfillSemanticCache`：为什么回填是异步的

文件：

```text
backend/api/handler/kb/semantic_cache_l3.go
```

回填意思是：一次真实检索成功以后，把这次 query、query embedding、检索结果保存到 Redis，供后续相似 query 复用。

调度代码：

```go
// 回填放到异步 goroutine 里执行。
// 因为回填缓存是"锦上添花"的优化项，用户这次请求已经拿到结果了，
// 不应该为了写缓存多等一次 Redis 和 embedding 处理。
go func() {
	// 用独立 context（不继承请求 ctx），设 3 秒超时防止 goroutine 泄漏。
	// 请求 ctx 可能在响应返回后就被取消，异步任务不能依赖它。
	ctx, cancel := context.WithTimeout(context.Background(), semanticCacheAsyncTimeout)
	defer cancel()

	// 真正执行回填：把 query、query embedding、检索结果写入 Redis。
	if err := backfillSemanticCache(ctx, input, store, embedder); err != nil {
		// 回填失败只记日志，不影响主流程。下次相同 query 会 miss 再算一次。
		log.Printf("[Semantic Cache] backfill failed request_id=%s tenant_id=%d kb_ids=%v err=%v", input.RequestID, input.TenantID, input.KBIDs, err)
	}
}()
```

为什么异步？

因为回填缓存是优化项，不是主流程必需项。用户这次请求已经拿到了检索结果，没必要为了写缓存多等一次 Redis 和 embedding 处理。

真正写入前还会检查：

```go
// 写入缓存前先过滤掉不可靠的结果，防止坏结果被后续相似 query 反复复用。
// 被 Evidence Gate 拒绝的结果不缓存，否则以后相似 query 会一直复用这次拒答。
if input.Response.Refusal != nil {
	return "evidence_refusal"
}
// 空结果不缓存：空结果可能是一次偶发情况，缓存了会让系统"越来越不会回答"。
if len(input.Response.Items) == 0 {
	return "empty_result"
}
// 失败结果不缓存：只缓存成功 retrieve 的结果，保证缓存池里都是可靠数据。
if input.ResultStatus != model.RetrieveResultStatusSuccess {
	return "result_not_success"
}
```

也就是说，拒答、空结果、失败结果都不会进入缓存。

原因很简单：如果把一次不可靠结果缓存起来，后面相似 query 会继续复用这个坏结果。

## 6. 专业字段和设计细节拆解

这一节专门拆那些看代码时容易卡住的点。

### 6.1 为什么要有 `GetEmbedder()` 和 `GetQueryEmbedder()`

本项目有两类 embedding 使用场景：

| 场景 | 特点 |
|---|---|
| 文档入库 | 一次处理很多 chunk，结果要长期写入 Milvus |
| 用户查询 | 一次通常只有一个 query，对延迟非常敏感 |

文档入库更关心稳定和批量处理。用户查询更关心低延迟和重复 query 优化。

所以项目拆成：

```go
// GetEmbedder 返回文档入库用的 embedder（不带缓存）。
// 文档入库是批量处理，需要稳定生成文档向量，不希望和 query 热点缓存混在一起。
func (s *EmbeddingService) GetEmbedder() embedding.Embedder
// GetQueryEmbedder 返回检索链路用的 embedder（可带进程内缓存）。
// query 可能短时间重复，缓存能显著降低延迟；还会注入 trace 记录 hit/miss。
func (s *EmbeddingService) GetQueryEmbedder() embedding.Embedder
```

前者给入库，后者给检索。后者可以包 query cache。

### 6.2 为什么要探测维度

因为模型真实输出维度比配置更重要。

如果配置写的是 1024，但模型实际输出 2048，继续运行会导致：

1. Collection schema 和向量长度不匹配。
2. 文档写入失败。
3. 新旧模型向量可能混到同一个逻辑 Collection。
4. 检索结果不可解释。

所以项目启动时直接调用模型，拿真实向量长度。

### 6.3 为什么 Collection 名称要带模型和维度

当旧 Collection 维度和新模型不一致时，项目会生成新的 Collection 名称。

例如：

```text
documents_doubao_embedding_dim2048
```

这样做的目的是隔离不同向量空间。

注意：即使两个模型都是 1024 维，也不一定应该混用。因为维度一样不代表语义空间一样。这个项目当前主要解决“维度不一致”的硬错误，模型切换带来的质量差异还需要通过评测和索引治理继续控制。

### 6.4 为什么 Semantic Cache 不直接按 query 字符串缓存

因为用户问题经常语义相同但表达不同。

```text
Go 协程泄漏怎么排查？
goroutine 泄漏如何定位？
```

字符串不相等，但语义接近。

如果只按字符串缓存，第二个问题无法复用第一个问题的检索结果。Semantic Cache 用 query embedding 相似度解决这个问题。

### 6.5 为什么 scope 要包含 tenant、kb、strategy、query_type

scope 是缓存共享边界。

如果没有 `tenant_id`，不同租户可能互相命中缓存，造成越权。

如果没有 `kb_ids`，查 A 知识库的问题可能复用 B 知识库的结果。

如果没有 `strategy_version`，不同检索策略的结果会混在一起。比如一套策略用了 Hybrid Retrieval，另一套策略只用 Dense Retrieval，结果不应该互相复用。

如果没有 `query_type`，不同类型问题可能混用结果。比如普通问答、调试查询、评测查询，召回策略可能不同。

所以 scope 不是“多余字段”，而是缓存安全边界。

### 6.6 为什么 Semantic Cache 还要求 TopK 一致

因为 `TopK=3` 和 `TopK=10` 返回结果数量不同。

如果用户这次请求要 10 条结果，却命中了一个只保存 3 条结果的缓存，后续回答可能缺证据。

所以代码里有：

```go
// TopK 一致性检查：采用 exact top_k 约束。
// candidate 为 nil 或 TopK 不匹配时直接跳过，不允许复用。
// 原因：TopK=3 的缓存只有 3 条结果，用户要 10 条时复用会导致证据不足。
if candidate == nil || candidate.TopK != input.TopK {
	continue
}
```

### 6.7 为什么要记录 `EmbeddingMs` 和 `EmbeddingCacheReason`

因为线上排障需要知道慢在哪里。

一次检索可以拆成：

```text
query embedding 耗时
Milvus search 耗时
后处理耗时
Rerank 耗时
Semantic Cache lookup 耗时
```

如果没有这些字段，只知道“接口慢”，但不知道该查 embedding provider、Milvus、Redis，还是后处理。

## 7. 当时 AI 为什么可能会这样设计

这一节不是给 AI 背书，而是帮你从工程角度复盘这些代码为什么会长这样。

### 7.1 为什么先做统一 EmbeddingService

如果业务代码到处直接调用 Ark 或 OpenAI，一旦换模型 provider，就要改很多地方。

封装成 `EmbeddingService` 后，其他模块只关心：

```go
EmbedStrings(ctx, texts)
```

至于底层是 Ark、OpenAI 还是 mock，由配置决定。

这是典型的“把供应商差异关在基础设施层里”。

### 7.2 为什么 query cache 没有放到业务 handler 里

如果把缓存写在 handler 里，向量检索、Semantic Cache、调试接口可能各写一套。

现在缓存包在 `GetQueryEmbedder()` 返回的 embedder 里，上层只要调用 `EmbedStrings`，自然就能获得缓存能力和 trace。

这让上层逻辑更干净。

### 7.3 为什么 Semantic Cache 有很多 bypass reason

Semantic Cache 不是任何请求都能查。

比如：

| 场景 | 为什么绕过缓存 |
|---|---|
| debug 请求 | 调试时希望看真实链路 |
| 空 query | 没有语义可比 |
| tenant 异常 | 权限边界不可信 |
| topK 或 kb 缺失 | 缓存契约不完整 |
| 高风险实验组 | 不希望实验流量污染缓存 |

这些 reason 会进入 trace，方便后续看日志时知道为什么没命中。

### 7.4 为什么回填时不缓存拒答和空结果

拒答和空结果可能是一次偶发情况。

如果缓存了拒答，后续相似问题可能一直复用拒答，导致系统看起来“越来越不会回答”。

所以项目只缓存成功的 retrieve result。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

这里的提示词不是让 AI 从零写一个玩具项目，而是让 AI 在当前项目里读代码、理解链路、做扩展。

### 8.1 让 AI 先读懂当前实现

```text
请你先阅读当前项目里的 Embedding、Milvus 入库、向量检索、Semantic Cache 相关代码。

重点文件包括但不限于：
1. backend/internal/milvus/storage/embedding.go
2. backend/internal/milvus/storage/embedding_cache.go
3. backend/internal/milvus/collection_resolver.go
4. backend/internal/milvus/storage/indexer.go
5. backend/internal/milvus/retrieval/search.go
6. backend/internal/cache/semantic/types.go
7. backend/api/handler/kb/semantic_cache_l2.go
8. backend/api/handler/kb/semantic_cache_l3.go

请先不要改代码。
请输出：
1. 服务启动链路。
2. 文档入库 embedding 链路。
3. query 检索 embedding 链路。
4. Semantic Cache 命中和回填链路。
5. 每条链路的输入、输出、关键配置。
6. 你认为最容易改错的地方。
```

### 8.2 让 AI 扩展一个新的 embedding provider

```text
我想在当前项目中新增一个 embedding provider。

请先基于现有 EmbeddingService 设计改动方案，不要直接写代码。

要求：
1. 不破坏现有 ark、openai、mock provider。
2. 新 provider 仍然通过 EmbeddingConfig 配置。
3. 必须兼容 probeEmbeddingDimension 维度探测。
4. 必须说明文档入库和 query 检索分别会走哪个 embedder。
5. 必须说明如何避免新旧模型向量污染同一个 Milvus Collection。
6. 输出需要修改的文件、关键函数、测试点、回滚方案。
```

### 8.3 让 AI 审查 Semantic Cache 是否安全

```text
请审查当前项目的 Semantic Cache 实现是否存在缓存污染或越权风险。

请重点检查：
1. scope 是否包含 tenant_id、kb_ids、strategy_version、query_type。
2. top_k 不一致时是否会命中。
3. debug 请求、空 query、异常 tenant 是否会绕过缓存。
4. 拒答、空结果、失败结果是否会被回填。
5. 命中后返回 payload 前是否再次按 kb_ids 过滤。
6. trace 中是否能解释 hit、miss、bypass 的原因。

请按“风险点、当前代码是否已处理、建议补充测试”三列输出。
```

### 8.4 让 AI 补测试

```text
请为当前项目的 Embedding 和 Semantic Cache 链路补充测试。

要求覆盖：
1. embedding 维度探测返回正确维度。
2. 维度不一致时 collection resolver 会切换到模型维度相关的 collection 名称。
3. query embedding cache 命中、miss、singleflight_shared 的 trace。
4. Semantic Cache 相似度低于 threshold 时 miss。
5. top_k 不一致时不命中。
6. tenant_id 或 kb_ids 不一致时不共享缓存。
7. 拒答和空结果不会回填缓存。

请先列测试清单，再说明每个测试应该放在哪个 package。
```

## 9. 如何检查 AI 写得对不对

以后让 AI 改这块功能，可以按下面清单审查。

| 检查项 | 为什么重要 |
|---|---|
| 是否仍然区分 document embedder 和 query embedder | 防止 query cache 污染文档入库链路 |
| 是否保留维度探测 | 防止配置维度和模型真实维度不一致 |
| 是否检查 embedding 返回数量和 docs 数量一致 | 防止 chunk 与向量错位 |
| 是否把 float64 正确转成 float32 | Milvus FloatVector 需要对应格式 |
| 是否记录 EmbeddingMs 和 cache trace | 方便线上排障 |
| Semantic Cache 是否校验 scope | 防止跨租户、跨知识库缓存污染 |
| 是否校验 TopK | 防止返回规模不一致 |
| 是否有 threshold | 防止低相似 query 误命中 |
| 是否有 bypass reason | 方便解释为什么没走缓存 |
| 回填是否过滤失败结果 | 防止坏结果进入缓存 |

如果 AI 改完以后没有测试这些点，代码大概率还不能算企业级可用。

## 10. 常见问题和排障方法

### 10.1 启动时报 embedding dimension 相关错误

优先检查：

1. `Embedding.Model` 是否换过。
2. `Embedding.Dimensions` 是否和模型真实输出一致。
3. Milvus 中旧 Collection 的 vector 字段维度是多少。
4. `collection_resolver.go` 是否生成了新的 dimension-scoped collection。

记住：配置写的维度只是期望，模型实际返回的向量长度才是事实。

### 10.2 检索结果很差

可能原因：

1. 文档入库和 query 检索使用了不同模型。
2. 换模型后没有重建文档向量。
3. chunk 内容太短，缺少上下文。
4. `ResolveEmbeddingText` 没有包含标题、章节等上下文。
5. `MetricType` 与向量模型推荐方式不匹配。

### 10.3 Semantic Cache 经常 miss

可能原因：

1. `enable_semantic_cache` 没开。
2. query 为空或 debug 请求被绕过。
3. scope 不一致，比如知识库 ID 或策略版本不同。
4. `top_k` 不一致。
5. 相似度低于 `similarity_threshold`。
6. Redis 中没有候选 entry，或 TTL 已过期。

### 10.4 Semantic Cache 命中了错误结果

优先检查：

1. `similarity_threshold` 是否过低。
2. scope 是否缺字段。
3. 回填时是否保存了失败结果或拒答结果。
4. 返回 payload 前是否按 `kb_ids` 再过滤。
5. 是否在策略变更后仍复用旧 `strategy_version`。

### 10.5 query embedding cache 没命中

可能原因：

1. `Embedding.EnableCache` 没开。
2. query 文本不完全一致。
3. 缓存 TTL 到期。
4. 超过 `CacheMaxEntries` 被淘汰。
5. 传入的是 batch，多文本会走 `batch_bypass`。

## 11. 本节总结和练习

这一节真正要记住的是三句话：

1. Embedding 把文本放进同一个语义空间，文档和 query 必须使用兼容的模型和维度。
2. Milvus 负责在文档向量里找相似 chunk，Semantic Cache 负责在历史 query 向量里找可复用结果。
3. 本项目的大量字段和 trace 不是装饰，而是为了解决维度不一致、缓存污染、线上排障这些企业级问题。

练习题：

1. 用自己的话解释“探测维度”是什么，为什么不能只相信配置里的 `Dimensions`。
2. 画出本项目文档入库时从 chunk 到 Milvus row 的链路。
3. 画出用户检索时从 query 到 `SearchResult` 的链路。
4. 解释为什么 Semantic Cache 保存的是 `QueryEmbedding`，不是 document embedding。
5. 找到 `semanticCacheBypassReason`，列出每个 bypass reason 的业务含义。
6. 让 AI 根据第 8 节提示词审查当前 Semantic Cache，然后你自己检查 AI 有没有漏掉 `top_k` 和 `kb_ids`。
