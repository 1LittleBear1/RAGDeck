# 03-07 向量写入、Collection 绑定与一致性检查

这一节讲入库闭环的最后一步：把文档片段（chunk）写进正确的 Milvus Collection。这里最容易出现的问题是“上传和入库都成功了，但检索不到”，根因常常不是切分、解析或排序，而是写入 Collection 和检索 Collection 不一致，或者 embedding 维度和 Collection 的 `vector` 字段维度不一致。

## 1. 学完这一节你应该能看懂什么

| 能力 | 对应项目文件 |
|---|---|
| 看懂 MarkdownImporter 如何把文档写入 Milvus | `backend/internal/milvus/importer.go` |
| 看懂知识库默认 Collection 名称 | `backend/internal/milvus/kb_collection_binding.go` |
| 看懂知识库如何补齐 `vector_collection` | `backend/api/handler/kb/knowledge_base_binding.go` |
| 看懂运行期如何根据 embedding 维度选择 Collection | `backend/internal/milvus/collection_resolver.go` |
| 看懂异步入库 Consumer 如何解析 Collection 并写入 | `backend/internal/ragqueue/consumer.go` |
| 看懂写入时 chunk 与 embedding 如何保持一一对应 | `backend/internal/milvus/storage/indexer.go` |
| 看懂检索时如何使用同一模型空间的查询向量 | `backend/internal/milvus/retrieval/search.go` |
| 理解 Collection 不一致的排障路径 | `docs/实现-01-知识库绑定MilvusCollection功能实现教程.md`、`docs/问题-01-知识库与向量库映射问题分析.md` |

## 2. 先用业务场景讲清楚它为什么存在

用户上传一份文档，后台显示入库成功。但检索时没有任何结果。

常见原因不是文档内容问题，而是：

```text
入库写到了 kb_3_docs
检索却查了 knowledge_base
```

或者：

```text
旧 Collection 是 768 维向量
新 embedding 模型输出 1024 维
系统运行期切到了 knowledge_bge_dim1024
但某个知识库还绑定旧 Collection
```

所以企业级 RAG 平台必须把“业务知识库”和“物理 Collection”绑定清楚，并在启动期、上传期、异步入库期、检索期都尽量保持一致。这里的一致性不是抽象口号，而是三个很具体的项目契约：

1. 同一个知识库的 `vector_collection` 必须贯穿上传、入库、检索。
2. 每个 chunk 进入 Milvus 前，必须和它自己的 embedding 向量按顺序一一对应。
3. 查询向量和文档向量必须来自同一个 embedding 模型空间，并且维度匹配当前 Milvus Collection 的 `vector` 字段。

## 3. 先补齐必须懂的基础概念

### 3.1 Collection

Collection 是 Milvus 里的向量集合。你可以把它理解成向量数据库里的表。

在本项目里，知识库 3 默认会得到 `kb_3_docs`。这不是为了好看，而是为了让排障人员一眼知道：这批向量属于哪一个知识库。

### 3.2 向量维度

向量维度就是 embedding 模型输出的数字长度。比如模型 A 输出 768 维，模型 B 输出 1024 维。Milvus Collection 的 `vector` 字段维度必须和写入向量一致。

如果维度不一致，结果通常不是“效果变差”，而是更硬的故障：写入失败、查询失败，或者系统被迫切到另一个维度匹配的 Collection。

### 3.3 Collection 绑定

Collection 绑定就是在知识库记录上保存 `vector_collection`。这样上传、入库、检索都能使用同一个目标。

本项目的关键点是：绑定值不是只存在请求参数里，而是持久化在 `kb_knowledge_base.vector_collection`。异步 Consumer、重试任务、检索分组都可以重新读到它。

### 3.4 文档向量和查询向量的同一模型空间

文档入库时，chunk 会被 embedding 模型转成文档向量；用户检索时，问题文本也会被 embedding 模型转成查询向量。向量检索能成立的前提是两边在同一个模型空间里。

如果文档用模型 A 写入，查询用模型 B 检索，即使两个模型都输出 1024 维，也不代表它们的语义坐标系一致。本项目通过共享 `EmbeddingService` 和启动期维度探测，尽量把“模型空间”和“Collection schema”绑在一起处理。

### 3.5 一致性检查

一致性检查就是检查：

1. 知识库是否有 `vector_collection`。
2. 上传和重试 payload 是否携带或能解析出正确 Collection。
3. Consumer 写入是否按 Collection 创建 Indexer。
4. 写入前 chunk 数量是否和 embedding 结果数量一致。
5. 检索时是否按知识库分组到正确 Collection。
6. 查询向量和文档向量是否来自同一个 embedding 模型空间。
7. Collection 维度是否和当前 embedding 模型输出维度匹配。

## 4. 本项目真实功能链路总览

### 4.0 DDD 重构后的 Collection 与写入边界

当前 Collection 规则横跨 KB 上下文和 Document 上下文：KB 上下文负责分配/解析知识库绑定，Document 上下文负责把已经解析出的 Collection 交给索引端口，Milvus 目录继续负责真实 Collection 与向量存储。

| 责任 | 当前代码 |
|---|---|
| KB Collection 应用规则 | `backend/internal/contexts/kb/application/collection_binding_service.go` |
| KB 领域策略 | `backend/internal/contexts/kb/domain/collection_binding.go` |
| KB Milvus 适配器 | `backend/internal/contexts/kb/infrastructure/milvus_adapter.go` |
| Document 入库编排 | `backend/internal/contexts/document/application/ingest_service.go` |
| Document Collection/Indexer 适配 | `backend/internal/contexts/document/infrastructure/state_adapters.go`、`indexer_adapter.go` |
| Milvus 真实实现 | `backend/internal/milvus/kb_collection_binding.go`、`collection_resolver.go`、`storage/indexer.go` |

```mermaid
flowchart TD
  A[KB 创建/上传] --> B[CollectionBindingService]
  B --> C[KB 领域分配策略]
  C --> D[Milvus 绑定适配器]
  E[Consumer] --> F[IngestDocumentService]
  F --> G[CollectionResolverPort]
  G --> H[现有 Collection Resolver]
  F --> I[IndexerPort]
  I --> J[Milvus storage.Indexer]
```

建议阅读顺序：先看 `collection_binding_service.go` 理解“绑定如何产生”，再看 `ingest_service.go` 理解“消费端如何选择 Collection”，最后看 `indexer_adapter.go` 与 `milvus/storage/indexer.go` 理解“向量如何真正写入”。AI 修改时必须验证向量维度、Collection 字段、文档/片段元数据和绑定名称一致；DDD 适配层不是新的向量数据库实现。

### 4.1 Collection 写入与检索一致性链路

这张图只看一件事：`vector_collection` 如何从知识库记录一路传到 Milvus 写入，再被检索链路按同一个值读回来。

```mermaid
flowchart TD
  A["知识库记录"] --> B["vector_collection 字段"]
  B --> C["上传接口组装 Collection"]
  C --> D["队列消息"]
  D --> E["Consumer 解析写入 Collection"]
  E --> F["创建指定 Collection 的写入服务"]
  F --> G["写入 Milvus Collection"]
  B --> H["构造检索目标"]
  H --> I["按 Collection 分组检索"]
  I --> J["合并检索结果"]
```

链路入口是知识库的 `vector_collection`。入库链路把它写进 payload，Consumer 再用它创建指定 Collection 的 Indexer；检索链路则用同一个字段把多个知识库拆成多个检索目标。这里不能只检查“数据库有值”，还要检查值有没有进入异步消息和检索选项。

### 4.2 embedding 维度探测、Collection 选择与新建候选链路

这张图看启动期保护：当前 embedding 模型真实输出多少维，运行期就选择能承接这个维度的 Collection。

```mermaid
flowchart TD
  A["启动 MilvusManager"] --> B["解析知识库 Collection"]
  B --> C["探测 embedding 真实维度"]
  C --> D{"配置维度是否匹配"}
  D -->|不匹配| E["更新运行期维度"]
  D -->|匹配| F["保留配置维度"]
  E --> G["按维度解析 Collection 名"]
  F --> G
  G --> H{"基础 Collection 是否存在"}
  H -->|不存在| I["等待后续创建基础 Collection"]
  H -->|存在| J["读取向量字段维度"]
  J --> K{"字段维度是否匹配"}
  K -->|匹配| L["继续使用基础 Collection"]
  K -->|不匹配| M["构造维度专属 Collection"]
  M --> N{"候选 Collection 是否存在"}
  N -->|不存在| O["切换到候选名"]
  N -->|存在且匹配| P["复用候选 Collection"]
  N -->|存在但不匹配| Q["启动失败并暴露冲突"]
```

注意这里的“降级或新建”不是把向量强塞进旧 Collection。基础 Collection 不存在时可以沿用基础名等待后续创建；基础 Collection 已存在但维度不匹配时，会切到带模型和维度后缀的候选名。候选已存在但维度也错，代码会返回错误，避免继续写入一个无法正确检索的集合。

### 4.3 入库时 chunk 与 embedding 对齐链路

这张图看 `IndexerService.Store` 里最容易被忽略的契约：chunk 列表和 embedding 结果必须一一对应。

```mermaid
flowchart TD
  A["Consumer 得到文档片段"] --> B["补齐索引 metadata"]
  B --> C["提取向量化文本"]
  C --> D["批量生成向量"]
  D --> E{"向量数量是否等于片段数量"}
  E -->|否| F["返回长度不匹配错误"]
  E -->|是| G["片段和向量组成 Milvus 行"]
  G --> H["写入指定 Collection"]
  H --> I["Flush Collection"]
```

这里的核心不是“生成向量”四个字，而是顺序对齐。第 7 个 chunk 必须拿第 7 个向量写入。若中间过滤、重排或丢失其中一边，Milvus 里会出现“内容是 A、向量像 B”的脏数据，后续再怎么调检索参数也很难排查。

### 4.4 检索链路如何使用同一个 Collection

```mermaid
flowchart TD
  A["用户选择知识库"] --> B["构造检索目标"]
  B --> C{"是否跨多个 Collection"}
  C -->|否| D["单 Collection 检索"]
  C -->|是| E["每个 Collection 单独检索"]
  D --> F["执行向量检索"]
  E --> F
  F --> G["查询文本向量化"]
  G --> H["指定 Collection 搜索"]
  H --> I["结果写回 Collection 信息"]
  I --> J["合并并排序结果"]
```

检索链路和入库链路的边界也要分清：入库写文档向量，检索写查询向量。两者不是同一批文本，但必须使用同一套 embedding 模型语义空间，并且查同一个 Collection。

## 5. 本项目核心代码精读

### 5.1 默认知识库 Collection

文件：`backend/internal/milvus/kb_collection_binding.go`

这段代码解决的问题是：当知识库还没有显式绑定 Collection 时，系统要有一个稳定、可推导、可排障的默认名。

```go
// DefaultKnowledgeBaseCollectionName 位于知识库绑定链路的最前面。
// 下游上传、异步入库、检索分组都会把这个名字当成物理 Collection 目标；
// 如果这里的命名规则随意改变，旧知识库的向量可能还在旧 Collection，检索却跑到新 Collection。
func DefaultKnowledgeBaseCollectionName(kbID uint64) string {
	// kbID 为 0 说明上游没有给出有效知识库 ID。
	// 返回显式的 unknown 名称比返回空字符串更容易排障；
	// 如果改成空字符串，Consumer 可能退回默认 Collection，造成跨知识库污染。
	if kbID == 0 {
		return "kb_unknown_docs"
	}

	// 这个命名把业务知识库 ID 写进物理 Collection 名。
	// 下游 `ensureKnowledgeBaseCollectionAssigned` 会把它持久化到 `vector_collection`，
	// 后续检索才能按同一个名字定位已经写入的 chunk 向量。
	return fmt.Sprintf("kb_%d_docs", kbID)
}
```

默认规则很直接：知识库 3 对应 `kb_3_docs`。这种命名让排障人员一眼能看出 Collection 属于哪个知识库。

### 5.2 给知识库补齐 Collection

文件：`backend/api/handler/kb/knowledge_base_binding.go`

这段代码解决的问题是：兼容旧数据或未绑定数据，让“读取知识库”同时具备修复绑定的能力。

```go
// ensureKnowledgeBaseCollectionAssigned 是知识库入口处的绑定补齐函数。
// 上传、列表、检索和删除都会依赖它拿到同一个 Collection；
// 如果绕过它，异步入库和在线检索就可能各自推导出不同目标。
func ensureKnowledgeBaseCollectionAssigned(kb *model.KBKnowledgeBase) (string, error) {
	// 这里先阻断 nil，避免后面把空知识库误补成 `kb_0_docs` 或默认 Collection。
	// 下游依赖明确错误来返回 API 失败，而不是写入一个不可追踪的集合。
	if kb == nil {
		return "", fmt.Errorf("knowledge base is nil")
	}

	// 已有绑定时必须优先使用数据库里的值。
	// 这是为了尊重历史数据、手工切换、回滚或迁移后的 Collection；
	// 如果每次都重新计算默认名，旧向量所在 Collection 会被检索链路遗忘。
	collection := strings.TrimSpace(kb.VectorCollection)
	if collection != "" {
		return collection, nil
	}

	// 未绑定才使用默认命名规则，保证旧知识库可以在第一次被访问时补齐。
	// 这个值会被上传 payload、Consumer 和检索目标共同读取。
	collection = milvus.DefaultKnowledgeBaseCollectionName(kb.ID)
	if err := model.KBKnowledgeBaseDao.UpdateByID(kb.ID, map[string]interface{}{
		// 持久化字段名必须是 `vector_collection`。
		// 如果字段写错，页面可能显示已补齐，但数据库没有保存，重试任务仍会丢失 Collection。
		"vector_collection": collection,
	}); err != nil {
		return "", err
	}

	// 同步内存对象，保证当前请求后续代码不用再查一次数据库。
	// 如果漏掉这行，同一个 Handler 里后续读取 `kb.VectorCollection` 仍可能看到空值。
	kb.VectorCollection = collection
	return collection, nil
}
```

这不是单纯的“补默认值”。它是入库和检索的一致性入口：旧知识库只要被访问，就会得到一个持久 Collection，后续异步链路才能复用。

### 5.3 异步入库解析 Collection 并写入

文件：`backend/internal/ragqueue/consumer.go`

这段代码解决的问题是：Consumer 收到队列消息时，不能只相信全局默认 Collection，必须先解析出当前知识库的目标 Collection。

```go
// resolveKnowledgeBaseCollectionForIngest 位于异步入库链路。
// 它把上传 payload 和知识库持久绑定统一成一个最终 Collection；
// 下游 `NewIndexerServiceForCollection` 和 `Store` 都依赖这个名字决定写入位置。
func resolveKnowledgeBaseCollectionForIngest(kbID uint64, preferred string) (string, error) {
	// preferred 来自 `KnowledgeIngestPayload.Collection`。
	// 上传接口已经解析过知识库绑定时，优先使用它可以避免异步执行期间重复推导。
	// 如果这里忽略 preferred，重试或切换 Collection 时可能写到旧目标。
	collection := strings.TrimSpace(preferred)
	if collection != "" {
		return collection, nil
	}

	// payload 没带 Collection 时，回查知识库记录。
	// 这是异步队列的兜底：消息里上下文不完整时，仍然尽量从数据库恢复绑定。
	kb, err := model.KBKnowledgeBaseDao.GetByID(kbID)
	if err != nil {
		return "", err
	}

	// 数据库已经有 `vector_collection` 时继续沿用。
	// 检索链路也会读这个字段，所以这里不能临时换成全局默认 Collection。
	collection = strings.TrimSpace(kb.VectorCollection)
	if collection != "" {
		return collection, nil
	}

	// 老数据没有绑定时，使用同一套默认命名并立即持久化。
	// 如果只返回不保存，后续检索仍可能不知道这批 chunk 被写到了哪里。
	collection = milvus.DefaultKnowledgeBaseCollectionName(kbID)
	if err := model.KBKnowledgeBaseDao.UpdateByID(kbID, map[string]interface{}{
		"vector_collection": collection,
	}); err != nil {
		return "", err
	}
	return collection, nil
}
```

入库主流程里真正落到 Milvus 的片段如下：

```go
// 这段位于 `ingestKnowledgeDocument` 的切分之后、写 Milvus 之前。
// 上游已经把原始文档规范化并切成 chunks；下游 Store 会为每个 chunk 生成 embedding 并插入指定 Collection。
collection, err := resolveKnowledgeBaseCollectionForIngest(payload.KBID, payload.Collection)
if err != nil {
	return 0, knowledgeIngestStats{}, buildKnowledgeIngestError(knowledgeIngestErrorTypeMilvus, "failed to resolve knowledge base collection", err)
}

// metadata 里的 collection 同时服务于存储和排障。
// 检索结果会把 source.collection 或 metadata.collection 带回来；
// 如果这里漏写，排查“这条命中来自哪个 Collection”会很困难。
baseMeta.Extra["collection"] = collection

// PrepareChunksForIndexing 会准备上下文化 embedding 文本等索引期字段。
// 关键契约是：chunk.Content 是返回给用户看的片段，embedding 文本可能是带上下文前缀的文本；
// 二者不能错位，否则向量表达的语义和展示内容不对应。
chunkmeta.PrepareChunksForIndexing(chunks, chunkmeta.ContextOptions{
	Enabled:               config.Global.DocumentSplitter.ContextualEmbeddingEnabled,
	Strategy:              config.Global.DocumentSplitter.ContextualEmbeddingStrategy,
	MaxPrefixChars:        config.Global.DocumentSplitter.ContextualEmbeddingMaxPrefixChars,
	MaxContentChars:       config.Global.DocumentSplitter.ContextualEmbeddingMaxContentChars,
	SaveContentForDebug:   config.Global.DocumentSplitter.SaveEmbeddingContentForDebug,
	StoredContentMaxChars: config.Global.DocumentSplitter.EmbeddingContentMaxLength,
})

// 默认 Indexer 指向运行期 knowledge Collection。
// 只有解析到知识库专属 Collection 时才切换，避免空字符串创建出不可控写入目标。
indexerService := manager.GetIndexerService()
if strings.TrimSpace(collection) != "" {
	// 这个分支是 Collection 绑定真正落地的位置。
	// 下游 Store 使用这个 indexerConfig.Collection 调 Milvus InsertRows；
	// 如果删掉该分支，所有知识库可能都写到默认 Collection，检索按 `kb_x_docs` 查时就会为空。
	indexerService, err = manager.NewIndexerServiceForCollection(ctx, collection)
	if err != nil {
		return 0, knowledgeIngestStats{}, buildKnowledgeIngestError(knowledgeIngestErrorTypeMilvus, "failed to create collection-specific indexer", err)
	}
}

// Store 会把 chunks 和 embeddings 成对写入 Milvus。
// 这里传入的 chunks 顺序不能被无理由打乱；后面会校验 vectors 数量必须等于 chunks 数量。
if _, err := indexerService.Store(ctx, chunks); err != nil {
	errorCode := classifyKnowledgeIngestError(err)
	return 0, knowledgeIngestStats{}, buildKnowledgeIngestError(errorCode, "failed to store chunks to milvus", err)
}
```

这一段是“上传成功但检索不到”的第一排查点：确认 payload/数据库解析出来的 Collection，确实传给了 `NewIndexerServiceForCollection`。

### 5.4 指定 Collection 创建 Indexer

文件：`backend/internal/milvus/kb_collection_binding.go`

这段代码解决的问题是：同一个 MilvusManager 可以为不同知识库临时创建不同 Collection 的写入服务，同时复用同一个 embedding 服务和维度配置。

```go
// NewIndexerServiceForCollection 是入库写入位置的最后一道显式选择。
// 它不重新创建 embedding 模型，只替换 Indexer 的 Collection；
// 这样文档向量仍然和查询向量使用同一模型空间。
func (m *MilvusManager) NewIndexerServiceForCollection(ctx context.Context, collection string) (*storage.IndexerService, error) {
	// 这些 guard 看起来啰嗦，但每个都对应下游硬依赖。
	// 如果 manager/client/embedder/config 为空还继续写入，错误会延迟到 Milvus SDK 或 embedding 调用里，排障成本更高。
	if m == nil {
		return nil, fmt.Errorf("milvus manager is nil")
	}
	if strings.TrimSpace(collection) == "" {
		return nil, fmt.Errorf("collection name is empty")
	}
	if m.Client == nil {
		return nil, fmt.Errorf("milvus client is nil")
	}
	if m.EmbeddingService == nil {
		return nil, fmt.Errorf("embedding service is nil")
	}
	if m.Config == nil {
		return nil, fmt.Errorf("milvus config is nil")
	}

	// 这里把 Collection 切成知识库绑定值，但 Embedding 仍取 `m.EmbeddingService.GetEmbedder()`。
	// 检索链路也用同一个 EmbeddingService 生成查询向量；
	// 如果文档写入和查询检索使用不同模型空间，分数会失真，甚至完全搜不到。
	indexerConfig := &milvusIndexer.IndexerConfig{
		Client:     m.Client,
		Collection: strings.TrimSpace(collection),
		Embedding:  m.EmbeddingService.GetEmbedder(),
	}

	// 传入 `m.Config.Embedding.Dimensions` 是 Milvus schema 的关键。
	// 这个维度在启动期由 `probeEmbeddingDimension` 校准；
	// 如果维度和 Collection 的 vector 字段不匹配，Store/InsertRows 会失败。
	return storage.NewIndexerServiceWithDimension(ctx, indexerConfig, m.Config.Embedding.Dimensions, &m.Config.DocumentSplitter)
}
```

这里特别要分清两个概念：Collection 可以按知识库变化，但 embedding 模型不能在同一批知识库数据里随意变化。否则检索时的查询向量和已写入的文档向量不在同一语义空间。

### 5.5 写入时保证 chunk 与 embedding 对齐

文件：`backend/internal/milvus/storage/indexer.go`

这段代码解决的问题是：把一组 chunk 批量转向量时，必须保证第 N 个 chunk 使用第 N 个向量。

```go
// Store 是文档入库写 Milvus 的核心函数。
// 它位于 Consumer 切分之后、Milvus InsertRows 之前；
// 下游检索完全依赖这里写入的 content、metadata 和 vector 三者对应同一个 chunk。
func (s *IndexerService) Store(ctx context.Context, docs []*schema.Document) ([]string, error) {
	if s.indexer == nil || s.config == nil {
		return nil, fmt.Errorf("indexer is not initialized")
	}

	// texts 的顺序必须和 docs 的顺序完全一致。
	// `ResolveEmbeddingText` 可能读取上下文化 embedding 文本，但仍然属于当前 doc；
	// 如果这里过滤、排序或拼接错位，后面的 vectors 就会和 chunk 内容错配。
	texts := make([]string, 0, len(docs))
	for _, doc := range docs {
		texts = append(texts, chunkmeta.ResolveEmbeddingText(doc))
	}

	// 文档向量化入口。检索链路的查询向量也应使用同一套 embedding 服务。
	// 只有同一模型空间里的 query vector 和 chunk vector，Milvus 相似度才有业务意义。
	vectors, err := s.config.Embedding.EmbedStrings(ctx, texts)
	if err != nil {
		return nil, fmt.Errorf("failed to embed documents: %w", err)
	}

	// 这是 chunk 与 embedding 对齐的硬校验。
	// 少一个或多一个 vector 都不能继续写入；
	// 否则 Milvus 里会出现 content/metadata 指向 chunk A，vector 却来自 chunk B 的脏数据。
	if len(vectors) != len(docs) {
		return nil, fmt.Errorf("embedding result length mismatch: %d != %d", len(vectors), len(docs))
	}

	// 写入前移除只用于索引期的 metadata，避免把过长或临时字段污染检索结果。
	// 下游 Debug Trace 仍需要保留必要字段，例如 collection、kb_id、document_id。
	chunkmeta.StripIndexOnlyMetadata(docs, chunkmeta.ContextOptions{
		SaveContentForDebug:   s.saveEmbeddingContentForDebug,
		StoredContentMaxChars: s.embeddingContentMaxLength,
	})

	// DocumentConverter 把 docs[i] 和 vectors[i] 合成 Milvus row。
	// 这里依赖前面的顺序不变；改成 map 或并发无序收集都可能破坏一一对应。
	rows, err := s.config.DocumentConverter(ctx, docs, vectors)
	if err != nil {
		return nil, fmt.Errorf("failed to convert documents: %w", err)
	}

	// InsertRows 的 Collection 来自 IndexerConfig。
	// 对知识库入库来说，它应该是 `vector_collection` 解析后的目标；
	// 如果这里仍是默认 Collection，检索按知识库 Collection 查就会没有命中。
	results, err := s.config.Client.InsertRows(ctx, s.config.Collection, s.config.PartitionName, rows)
	if err != nil {
		return nil, fmt.Errorf("failed to insert rows: %w", err)
	}
	if err := s.config.Client.Flush(ctx, s.config.Collection, false); err != nil {
		return nil, fmt.Errorf("failed to flush collection: %w", err)
	}

	ids := make([]string, results.Len())
	for idx := 0; idx < results.Len(); idx++ {
		ids[idx], err = results.GetAsString(idx)
		if err != nil {
			return nil, fmt.Errorf("failed to read inserted id: %w", err)
		}
	}
	return ids, nil
}
```

排查写入异常时，先看错误是不是 `embedding result length mismatch`、`failed to insert rows` 或 `failed to flush collection`。它们分别对应“向量数量错位”“Milvus schema/连接/维度问题”“写入后未刷新”。

### 5.6 检索按 Collection 分组

文件：`backend/api/handler/kb/knowledge_base_binding.go`

这段代码解决的问题是：一次检索可以跨多个知识库，但不能假设所有知识库都在同一个 Collection。

```go
// buildKnowledgeBaseRetrieveTargets 位于知识库检索入口。
// 它把用户选择的 kbIDs 转成若干个 Collection 检索目标；
// 下游 searchKnowledgeBaseTarget 会把 target.Collection 放进 RetrieveOptions。
func buildKnowledgeBaseRetrieveTargets(kbIDs []uint64) ([]kbRetrieveTarget, string, error) {
	if len(kbIDs) == 0 {
		return nil, "", nil
	}

	kbs, err := model.KBKnowledgeBaseDao.ListByIDs(kbIDs)
	if err != nil {
		return nil, "", err
	}

	// 先按 ID 建索引，保证按用户传入顺序处理目标。
	// 如果直接遍历数据库返回顺序，跨库检索的 label 和结果合并可能不稳定。
	byID := make(map[uint64]*model.KBKnowledgeBase, len(kbs))
	for _, kb := range kbs {
		if kb != nil {
			byID[kb.ID] = kb
		}
	}

	targets := make([]kbRetrieveTarget, 0)
	byCollection := make(map[string]int)
	collections := make([]string, 0)
	for _, kbID := range kbIDs {
		kb := byID[kbID]
		if kb == nil {
			continue
		}

		// 检索前也会补齐 `vector_collection`。
		// 这样旧知识库即使创建时没绑定，第一次检索也能和入库默认规则保持一致。
		collection, err := ensureKnowledgeBaseCollectionAssigned(kb)
		if err != nil {
			return nil, "", err
		}

		// 多个知识库如果属于同一个 Collection，就合并 KB 过滤条件。
		// 如果不按 Collection 分组，而是只取第一个 Collection，其他知识库的向量会被漏检。
		if index, ok := byCollection[collection]; ok {
			targets[index].KBIDs = append(targets[index].KBIDs, kbID)
			continue
		}

		byCollection[collection] = len(targets)
		targets = append(targets, kbRetrieveTarget{
			Collection: collection,
			KBIDs:      []uint64{kbID},
		})
		collections = append(collections, collection)
	}

	if len(targets) == 0 {
		return nil, "", nil
	}

	// label 会写进检索 metrics 的 CollectionVersion，方便排障看到本次查了哪些集合。
	// 如果删掉 multi label，跨 Collection 查询为空时很难判断哪个 Collection 没被查。
	label := targets[0].Collection
	if len(collections) > 1 {
		label = "multi:" + strings.Join(collections, ",")
	}
	return targets, label, nil
}
```

跨库检索的关键不是“把所有 kb_id 拼成一个过滤条件”，而是先按 Collection 拆开，再在每个 Collection 内用 KB 过滤表达式缩小范围。

### 5.7 查询向量使用同一模型空间并指定 Collection

文件：`backend/internal/milvus/retrieval/search.go`

这段代码解决的问题是：检索时要把用户问题转成查询向量，并在指定 Collection 上搜索。

```go
// SearchWithExprAndMetrics 位于在线检索链路。
// 它处理的是 query embedding，不是文档 embedding；
// 但它必须和入库 Store 使用同一个 embedding 模型空间，否则相似度没有意义。
func SearchWithExprAndMetrics(
	ctx context.Context,
	client milvusClient.Client,
	config *milvusRetriever.RetrieverConfig,
	query string,
	expr string,
	opts *RetrieveOptions,
) (*SearchResult, error) {
	embedder := config.Embedding
	if embedder == nil {
		return nil, fmt.Errorf("embedding is nil")
	}

	// 查询向量化入口。文档入库在 `IndexerService.Store` 里向量化 chunks。
	// 两边文本不同，但 embedding provider/model 应保持一致；
	// 如果查询和文档来自不同模型空间，Milvus 仍可能返回结果，但分数和排序会失真。
	traceCtx := storage.WithEmbeddingCacheTrace(ctx)
	embedStart := time.Now()
	vectors, err := embedder.EmbedStrings(traceCtx, []string{query})
	embeddingMs := time.Since(embedStart).Milliseconds()
	embeddingCacheTrace := storage.ConsumeEmbeddingCacheTrace(traceCtx)
	if err != nil {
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
	if len(vectors) == 0 {
		return &SearchResult{
			Metrics: SearchMetrics{
				EmbeddingMs:            embeddingMs,
				EmbeddingCacheEnabled:  embeddingCacheTrace.Enabled,
				EmbeddingCacheHit:      embeddingCacheTrace.Hit,
				EmbeddingCacheLookupMs: embeddingCacheTrace.LookupMs,
				EmbeddingCacheReason:   firstNonEmptyString(embeddingCacheTrace.Reason, "embed_empty"),
			},
		}, fmt.Errorf("empty embedding result")
	}

	// Milvus SDK 搜索需要 float32 向量。
	// 这里不能裁剪或补零来“适配”维度；
	// 维度匹配应该由启动期 Collection resolver 和 Milvus schema 保证。
	queryVector := make([]float32, len(vectors[0]))
	for i, value := range vectors[0] {
		queryVector[i] = float32(value)
	}

	collectionName := config.Collection
	if opts != nil && opts.Collection != "" {
		// 这是检索链路承接 `buildKnowledgeBaseRetrieveTargets` 的位置。
		// 如果忽略 opts.Collection，就会查默认 Collection，而不是知识库绑定 Collection。
		collectionName = opts.Collection
	}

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
	if err != nil {
		return nil, fmt.Errorf("failed to search: %w", err)
	}

	// 下面开始把 Milvus 命中还原成 schema.Document。
	// 下游融合、去重、Debug Trace 和前端引用都依赖 content、metadata、score、collection 这些字段。
	postprocessStart := time.Now()
	documents := make([]*schema.Document, 0)
	rawHitCount := 0
	if len(searchResults) > 0 {
		result := searchResults[0]
		contentField := result.Fields.GetColumn("content")
		metadataField := result.Fields.GetColumn("metadata")
		idField := result.IDs

		rawHitCount = idField.Len()
		for i := 0; i < rawHitCount; i++ {
			idValue, idErr := idField.GetAsString(i)
			if idErr != nil {
				continue
			}

			doc := &schema.Document{
				ID:       idValue,
				MetaData: make(map[string]interface{}),
			}

			if contentField != nil {
				if content, contentErr := contentField.GetAsString(i); contentErr == nil {
					doc.Content = content
				}
			}
			if metadataField != nil {
				if metadataRaw, metadataErr := metadataField.Get(i); metadataErr == nil {
					doc.MetaData = parseMilvusMetadata(metadataRaw)
				}
			}
			if i < len(result.Scores) {
				// score 来自当前 Collection 的向量相似度搜索。
				// 后续排序、截断和展示会读取它；如果 score 和 doc 错位，结果排序会直接失真。
				doc.MetaData["score"] = result.Scores[i]
			}
			doc.MetaData["retriever_version"] = DenseRetrieverVersion
			if collectionName != "" {
				// 命中结果写回 collection metadata，方便后续 Debug Trace、融合、前端展示定位来源。
				// 如果这个字段丢失，跨 Collection 检索结果混合后很难判断是哪一路命中。
				doc.MetaData["collection"] = collectionName
			}
			source := ensureSourceMetadata(doc)
			source["route"] = routeDense
			source["retriever_version"] = DenseRetrieverVersion
			if collectionName != "" {
				// source.collection 是嵌套来源信息，和顶层 metadata.collection 互相补充。
				// 下游 `readCollectionFromDoc`、Debug Trace、融合来源统计都可能读取它。
				source["collection"] = collectionName
			}
			doc.MetaData["source"] = source
			annotateParentChildSource(doc)

			documents = append(documents, doc)
		}
	}
	documents = applyTitleMatchBoost(query, documents)
	postprocessMs := time.Since(postprocessStart).Milliseconds()

	return &SearchResult{
		Documents: documents,
		Metrics: SearchMetrics{
			EmbeddingMs:            embeddingMs,
			SearchMs:               searchMs,
			PostprocessMs:          postprocessMs,
			HitCount:               rawHitCount,
			TruncatedCount:         rawHitCount - len(documents),
			CandidateTopK:          topK,
			FinalTopK:              len(documents),
			Strategy:               "phase1",
			RetrieverVersion:       DenseRetrieverVersion,
			DenseHits:              len(documents),
			DenseParticipation:     len(documents),
			PrimaryDenseCount:      len(documents),
			DenseContribution:      len(documents),
			EmbeddingCacheEnabled:  embeddingCacheTrace.Enabled,
			EmbeddingCacheHit:      embeddingCacheTrace.Hit,
			EmbeddingCacheLookupMs: embeddingCacheTrace.LookupMs,
			EmbeddingCacheReason:   embeddingCacheTrace.Reason,
		},
	}, nil
}
```

### 5.8 运行期维度保护

文件：`backend/internal/milvus/collection_resolver.go`

这段代码解决的问题是：配置里写的维度不一定等于当前 embedding 模型真实输出维度，启动时必须用模型探测一次。

```go
// resolveKnowledgeCollection 位于 MilvusManager 启动初始化。
// 它把当前 embedding 模型、Milvus Collection schema 和运行期配置对齐；
// 下游 IndexerService 和 RetrieverService 都依赖这里解析出的 Collection 和维度。
func resolveKnowledgeCollection(
	ctx context.Context,
	cfg *config.Config,
	client milvusClient.Client,
	embeddingService *storage.EmbeddingService,
) (string, int, error) {
	baseCollection := strings.TrimSpace(cfg.Milvus.GetCollection(knowledgeCollectionKey))
	if baseCollection == "" {
		baseCollection = strings.TrimSpace(cfg.Milvus.CollectionName)
	}
	if baseCollection == "" {
		return "", 0, fmt.Errorf("milvus collection name is empty")
	}

	// 真实维度来自 embedding 模型，而不是只相信配置文件。
	// 如果模型升级后配置没改，这里会提前发现，避免写入时才报 Milvus 维度错误。
	actualDim, err := probeEmbeddingDimension(ctx, embeddingService)
	if err != nil {
		return "", 0, err
	}
	if cfg.Embedding.Dimensions != actualDim {
		log.Printf("[Milvus] embedding dimension updated from config value %d to runtime value %d for model %s",
			cfg.Embedding.Dimensions, actualDim, cfg.Embedding.Model)
		cfg.Embedding.Dimensions = actualDim
	}

	// 根据基础 Collection 的实际 schema 选择运行期 Collection。
	// 如果基础集合维度不匹配，会切到带 model/dim 后缀的候选 Collection，而不是强写旧 schema。
	resolvedCollection, err := resolveCollectionNameForDimension(ctx, client, baseCollection, cfg.Embedding.Model, actualDim)
	if err != nil {
		return "", 0, err
	}

	// 同时更新 `Collections["knowledge"]` 和 `CollectionName`。
	// 下游有的路径读命名集合，有的路径读默认集合；只更新一个会造成读写目标分裂。
	if cfg.Milvus.Collections == nil {
		cfg.Milvus.Collections = make(map[string]string)
	}
	cfg.Milvus.Collections[knowledgeCollectionKey] = resolvedCollection
	cfg.Milvus.CollectionName = resolvedCollection

	return resolvedCollection, actualDim, nil
}
```

具体选择逻辑在这里：

```go
// resolveCollectionNameForDimension 检查基础 Collection 的 vector 字段维度。
// 它保护的是 Milvus schema 与 embedding 输出维度的一致性；
// 如果这层保护被移除，错误会推迟到写入或搜索阶段，甚至造成部分 Collection 可写、部分不可查。
func resolveCollectionNameForDimension(ctx context.Context, client milvusClient.Client, baseCollection string, model string, expectedDim int) (string, error) {
	if client == nil {
		return "", fmt.Errorf("milvus client is nil")
	}
	if expectedDim <= 0 {
		return "", fmt.Errorf("embedding dimension must be positive, got %d", expectedDim)
	}

	// 基础 Collection 不存在时直接返回基础名。
	// 下游 Indexer 初始化可以按 expectedDim 创建新 Collection；
	// 如果这里强行构造后缀名，会让全新部署的默认配置变得不可预测。
	exists, err := client.HasCollection(ctx, baseCollection)
	if err != nil {
		return "", fmt.Errorf("failed to check milvus collection %s: %w", baseCollection, err)
	}
	if !exists {
		return baseCollection, nil
	}

	// 基础 Collection 已存在时必须读取 schema 里的 `vector` 维度。
	// 不能只看配置，因为 Milvus 里旧表的字段维度不会随配置自动变化。
	currentDim, err := getCollectionVectorDimension(ctx, client, baseCollection, vectorFieldName)
	if err != nil {
		return "", err
	}
	if currentDim == expectedDim {
		return baseCollection, nil
	}

	// 维度不匹配时，为当前模型和维度构造隔离 Collection。
	// 这相当于模型升级的兼容路径：旧 Collection 保留，新写入进入新 Collection。
	candidate := buildDimensionScopedCollectionName(baseCollection, model, expectedDim)
	candidateExists, err := client.HasCollection(ctx, candidate)
	if err != nil {
		return "", fmt.Errorf("failed to check milvus collection %s: %w", candidate, err)
	}
	if candidateExists {
		// 候选 Collection 已存在也不能盲目信任，仍要校验 vector 维度。
		// 如果候选名被错误复用，继续启动会把新模型向量写进错误 schema。
		candidateDim, err := getCollectionVectorDimension(ctx, client, candidate, vectorFieldName)
		if err != nil {
			return "", err
		}
		if candidateDim != expectedDim {
			return "", fmt.Errorf("collection %s already exists with dim=%d, expected dim=%d", candidate, candidateDim, expectedDim)
		}
	}

	log.Printf("[Milvus] collection %s uses dim=%d but model %s outputs dim=%d, switching runtime collection to %s",
		baseCollection, currentDim, cfgSafeModelName(model), expectedDim, candidate)
	return candidate, nil
}
```

维度保护要和知识库绑定一起看：运行期默认 knowledge Collection 会按模型维度解析；知识库自己的 `vector_collection` 如果指向旧 Collection，也需要通过诊断和迁移流程确认它是否还能被当前模型空间正确检索。

## 6. 专业字段和设计细节拆解

| 字段或函数 | 人话解释 | 谁写 | 谁读 | 改错后果 |
|---|---|---|---|---|
| `kb_knowledge_base.vector_collection` | 知识库绑定的物理 Collection 名 | `ensureKnowledgeBaseCollectionAssigned`、`resolveKnowledgeBaseCollectionForIngest`、创建/切换相关接口 | 上传接口、Consumer、检索分组、删除知识库、审计日志 | 入库和检索目标分裂，表现为“入库成功但检索为空” |
| `DefaultKnowledgeBaseCollectionName` | 未绑定知识库的默认命名规则 | 代码规则生成，不直接写库 | 绑定补齐函数、Consumer 兜底 | 改规则会让旧数据还在旧 Collection，新请求查新 Collection |
| `KnowledgeIngestPayload.Collection` | 上传投递给 Consumer 的目标集合 | 上传知识库文档时组装 payload，重试任务也会重新解析 | `parseKnowledgeIngestPayload`、`resolveKnowledgeBaseCollectionForIngest` | 异步消息丢上下文，Consumer 可能回落到错误 Collection |
| `baseMeta.Extra["collection"]` | 写进 chunk metadata 的 Collection 来源 | `ingestKnowledgeDocument` | 检索结果 metadata、Debug Trace、融合来源标注 | 命中结果无法反查来源 Collection，跨 Collection 排障困难 |
| `NewIndexerServiceForCollection` | 为指定 Collection 创建写入服务 | Consumer 在入库前调用 | `IndexerService.Store` | 文档向量可能写进默认 Collection，知识库专属 Collection 为空 |
| `IndexerService.Store` | 把 chunks 转向量并写入 Milvus | Consumer 调用 | Milvus、后续检索、排障日志 | chunk 和 embedding 错位会产生内容/向量不匹配的脏数据 |
| `len(vectors) != len(docs)` | chunk 与 embedding 数量对齐校验 | `IndexerService.Store` | 写入前的错误处理 | 如果删除校验，数据错位后很难通过检索参数修复 |
| `probeEmbeddingDimension` | 用当前 embedding 模型实际跑一次，探测真实维度 | MilvusManager 启动期 | `resolveKnowledgeCollection`、Indexer 初始化 | 配置维度过期时仍创建旧 schema，写入/查询报维度错误 |
| `resolveCollectionNameForDimension` | 根据 Collection 是否存在及维度是否匹配选择运行期 Collection | MilvusManager 启动期 | `cfg.Milvus.Collections["knowledge"]`、`cfg.Milvus.CollectionName` | 模型升级后继续写旧 Collection，或候选 Collection schema 冲突未暴露 |
| `buildDimensionScopedCollectionName` | 根据基础名、模型名、维度生成候选 Collection | Collection resolver | 启动期 Collection 切换日志、后续 Indexer | 候选命名不稳定会导致多次启动写到不同 Collection |
| `buildKnowledgeBaseRetrieveTargets` | 按 Collection 把多个知识库拆成检索目标 | 知识库检索入口 | `searchKnowledgeBaseTarget`、metrics `CollectionVersion` | 跨知识库检索漏查某些 Collection，结果缺失 |
| `RetrieveOptions.Collection` | 单次检索实际要查的 Collection | `searchKnowledgeBaseTarget` | `SearchWithExprAndMetrics`、Hybrid Retriever | 检索会退回默认 Collection，无法查到知识库专属向量 |
| `SearchMetrics.CollectionVersion` | 本次检索查了哪个 Collection 或 multi label | 检索合并逻辑 | 检索日志、前端/排障视图 | 空结果时看不到实际查询目标，难以定位写查不一致 |

### 6.1 `vector_collection` 为什么要持久化

它不是一个临时参数，而是知识库和向量库之间的契约。上传、重试、检索、删除都可能发生在不同请求、不同时间、不同 goroutine 里；只有持久化，异步链路才能重新找回同一个目标。

### 6.2 为什么不能用“全局默认 Collection”解决所有问题

全局默认 Collection 适合系统级 knowledge 集合，但知识库功能需要按库隔离和排障。所有知识库都写一个 Collection 会让删除、迁移、容量统计、跨租户隔离都变难；更严重的是，如果检索链路按 `vector_collection` 查，写入全局默认就会直接查不到。

### 6.3 为什么维度探测不能省

配置里的 `Dimensions` 是人的声明，`probeEmbeddingDimension` 是模型真实返回。模型供应商、模型版本或代理配置变化后，真实维度可能变。Milvus Collection 的 `vector` 字段维度是 schema 级别的硬约束，所以要在启动期尽早发现。

### 6.4 chunk 内容与 embedding 文本为什么要分清

本项目支持上下文化 embedding。也就是说，展示给用户的 `chunk.Content` 可能比较干净，而用于向量化的文本可能加了标题、父级上下文或前缀。二者可以不同，但必须属于同一个 chunk，不能错位。

## 7. 当时 AI 为什么可能会这样设计

1. 每个知识库默认独立 Collection，降低跨库污染风险，也方便删除和迁移。
2. `vector_collection` 持久化，避免运行期配置变化导致旧数据不可查。
3. 入库和检索都通过绑定函数补齐 Collection，兼容旧知识库数据。
4. 跨知识库检索按 Collection 分组，而不是强行假设一个集合，保证多 Collection 场景不会漏查。
5. 维度探测保护 embedding 模型升级，避免旧 Collection schema 和新模型输出冲突。
6. 写入前校验 embedding 数量和 chunk 数量，防止产生内容和向量错位的隐性脏数据。
7. 检索 metrics 写入 Collection label，是为了线上排障时能直接看到“查了哪里”。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

### 8.1 阅读类 Prompt

```text
请先阅读本项目知识库与 Milvus Collection 绑定实现，不要修改代码。
重点文件：
`backend/internal/milvus/kb_collection_binding.go`
`backend/api/handler/kb/knowledge_base_binding.go`
`backend/internal/ragqueue/consumer.go`
`backend/internal/milvus/storage/indexer.go`
`backend/internal/milvus/retrieval/search.go`
`backend/internal/milvus/collection_resolver.go`

请输出：
1. `vector_collection` 从知识库记录到上传 payload、Consumer 写入、检索分组的完整链路。
2. chunk 和 embedding 在 `IndexerService.Store` 中如何保持一一对应。
3. 查询向量和文档向量在哪里分别生成，如何保证处于同一模型空间。
4. embedding 维度如何影响 Milvus Collection 选择。
5. 哪些字段或日志能用于排查“入库成功但检索为空”。
```

### 8.2 设计类 Prompt

```text
请为本项目设计一个 Collection 一致性诊断接口，先不要实现代码。
诊断对象包括：
知识库 `vector_collection`、Milvus Collection 是否存在、`vector` 字段维度、
当前 embedding 模型真实维度、最近入库 job、最近检索 metrics、是否跨 Collection 检索。

请输出：
接口路径、请求参数、响应字段、风险等级规则、每个风险的修复建议、
需要读取的 DAO/Service、不能破坏的兼容性契约，以及回滚方案。
```

### 8.3 实现类 Prompt

```text
请在本项目中实现 Collection 一致性诊断接口。
实现前先列出你会修改的文件，确认只改与知识库 Collection 诊断相关的代码。

实现要求：
1. 复用 `ensureKnowledgeBaseCollectionAssigned` 获取知识库绑定，不能重新发明默认规则。
2. 读取 Milvus schema 时复用或参考 `getCollectionVectorDimension` 的维度判断。
3. 响应中明确区分：知识库绑定缺失、Collection 不存在、维度不匹配、最近写入失败、最近检索为空。
4. 不要改变现有入库和检索行为。
5. 增加最小必要测试，覆盖绑定为空、Collection 不存在、维度不匹配、健康通过四类场景。
```

### 8.4 Review 类 Prompt

```text
请以代码审查方式检查刚才的 Collection 诊断实现。
优先找 bug、兼容性风险和缺失测试，不要只总结优点。

请重点检查：
1. 是否误改 `vector_collection` 写入规则。
2. 是否导致 Consumer 写入默认 Collection。
3. 是否破坏 chunk 与 embedding 的顺序对齐。
4. 查询向量和文档向量是否仍使用同一 embedding 模型空间。
5. 维度不匹配时是否暴露风险，而不是裁剪/补零向量。
6. 跨知识库、跨 Collection 检索 metrics 是否还能看出实际查询目标。
7. 错误信息是否足够定位 Milvus schema、payload、DAO 或配置问题。
```

### 8.5 测试类 Prompt

```text
请为本项目的知识库 Collection 绑定与一致性诊断补测试计划。
请按单元测试、Handler 测试、集成测试、回归测试分组。

必须覆盖：
1. `ensureKnowledgeBaseCollectionAssigned` 对空 `vector_collection` 的补齐。
2. `resolveKnowledgeBaseCollectionForIngest` 对 payload.Collection、数据库绑定、默认命名的优先级。
3. `IndexerService.Store` 在 embedding 数量和 chunk 数量不一致时返回错误。
4. `resolveCollectionNameForDimension` 在基础 Collection 不存在、维度匹配、维度不匹配、候选维度冲突时的行为。
5. `buildKnowledgeBaseRetrieveTargets` 对多个知识库、多个 Collection 的分组结果。
6. 检索 metrics 中 CollectionVersion 是否能反映单 Collection 和 multi Collection。
```

## 9. 如何检查 AI 写得对不对

| 检查项 | 具体看哪里 | 正确信号 | 错误信号 |
|---|---|---|---|
| 是否保留 `vector_collection` 作为核心契约 | `KBKnowledgeBase.VectorCollection`、`ensureKnowledgeBaseCollectionAssigned` | 空值会补齐并持久化，已有值优先返回 | 每次重新计算默认名，或只存在内存不写库 |
| 上传 payload 是否携带 Collection | `KnowledgeIngestPayload.Collection`、上传文档 Handler | payload 里有 `collection`，或 Consumer 能从 DB 解析 | Consumer 只能读全局默认 Collection |
| Consumer 是否用专用 Indexer | `ingestKnowledgeDocument` | 非空 collection 调 `NewIndexerServiceForCollection` | 直接 `manager.GetIndexerService().Store` |
| chunk 与 embedding 是否一一对应 | `IndexerService.Store` | `texts` 由 docs 顺序生成，校验 `len(vectors) == len(docs)` | 中间重排 docs/vectors，或删除数量校验 |
| 文档向量和查询向量是否同模型空间 | `NewIndexerServiceForCollection`、`SearchWithExprAndMetrics` | 两边都来自同一 `EmbeddingService`/配置模型 | 入库新建一个 embedder，检索另用模型或 provider |
| 维度是否匹配 Milvus Collection | `probeEmbeddingDimension`、`resolveCollectionNameForDimension` | 启动期真实探测维度，Collection schema 不匹配会切候选或报错 | 用配置维度硬创建，或对 query vector 裁剪/补零 |
| 检索是否按 Collection 分组 | `buildKnowledgeBaseRetrieveTargets`、`searchKnowledgeBaseTarget` | 多 Collection 返回多个 target，`RetrieveOptions.Collection` 被设置 | 多知识库只查第一个 Collection |
| 检索日志是否可排查 | `SearchMetrics.CollectionVersion`、结果 metadata `collection` | 单 Collection 显示名称，多 Collection 显示 `multi:a,b` | metrics 里看不到实际查询目标 |
| 删除知识库是否处理 active jobs | `DeleteKnowledgeBase` | 有 pending/processing/retrying job 时阻止删除 | 仍在入库时 DropCollection |
| 错误是否可分类 | `classifyKnowledgeIngestError`、日志 | embedding/milvus/parse 错误有明显 error_type | 所有错误都变成 unknown，无法定位 |
| 测试是否覆盖核心分支 | `*_test.go` | 绑定补齐、维度选择、跨 Collection 分组、Store 对齐都有测试 | 只测 happy path，不测维度不匹配和空绑定 |

Review 时不要只问“代码能不能编译”，还要追问它有没有破坏三条链路：`vector_collection` 是否贯穿、chunk 与 embedding 是否对齐、查询和文档向量是否处在同一模型空间。

## 10. 常见问题和排障方法

| 现象 | 可能原因 | 查看位置 | 排障信号 | 修复成功的样子 |
|---|---|---|---|---|
| 入库成功但检索为空 | 写入和检索 Collection 不一致 | `kb_knowledge_base.vector_collection`、入库日志、`SearchMetrics.CollectionVersion` | 入库 metadata 是 `kb_3_docs`，检索 metrics 是 `knowledge_base` | 两边 Collection 一致，检索命中结果 metadata 带同一 collection |
| 写 Milvus 时报维度错误 | 当前 embedding 维度和 Collection `vector` 字段维度不一致 | `collection_resolver` 启动日志、Milvus schema | 日志出现 `uses dim=... outputs dim=... switching runtime collection` 或 Milvus insert/search dim error | 运行期 Collection 切到 `*_dim{n}`，或候选 Collection 维度校验通过 |
| 检索结果分数异常、语义不相关 | 文档向量和查询向量不是同一模型空间 | 入库 Indexer 的 `Embedding`、检索 `config.Embedding`、配置模型名 | 维度可能相同，但模型名、provider 或部署版本不同 | 入库和检索共享同一 embedding 模型配置，必要时重建 Collection |
| 命中内容和向量语义对不上 | chunk 与 embedding 顺序错位 | `IndexerService.Store`、`DocumentConverter`、任何并发改造 | `len(vectors)` 等于 `len(docs)` 但代码中有无序 map/并发 append/重排 | docs 和 texts/vectors 全程按 index 对齐，必要时增加测试 |
| 知识库显示待生成或 Collection 为空 | `ensureKnowledgeBaseCollectionAssigned` 没被执行或数据库更新失败 | 知识库详情页、`kb_knowledge_base` 表、Handler 错误 | `vector_collection` 为空，或接口返回没有 collection | 访问知识库后字段补齐为 `kb_{id}_docs` |
| 跨库检索结果缺一部分 | 多个知识库分属不同 Collection，但只查了一个 | `buildKnowledgeBaseRetrieveTargets`、`CollectionVersion` | metrics 只有一个 Collection，用户选择了多个 KB | targets 按 Collection 分组，metrics 显示 `multi:...` |
| 重试任务写错 Collection | retry payload 没重新解析知识库绑定 | `runKnowledgeRetryCompensation`、`resolveKnowledgeBaseCollectionNameForRetry` | 原始 payload 有 collection，retry 后变空或默认 | 重试 payload.Collection 等于当前知识库绑定 |
| 删除知识库失败 | 仍有 active ingest jobs | `DeleteKnowledgeBase`、`KBIngestJob` 状态 | 返回 `knowledge base has active ingest jobs` | 取消或等待 pending/processing/retrying job 后再删 |
| 检索结果无法判断来源 | metadata 没写 `collection` | `baseMeta.Extra["collection"]`、`SearchWithExprAndMetrics` 结果处理 | 命中 doc 没有 `metadata.collection` 或 `source.collection` | 每条命中都能看到来源 Collection |
| 新模型上线后部分旧知识库不可查 | 知识库绑定旧 Collection，当前查询模型已变 | `vector_collection`、embedding 模型配置、Collection schema | 旧 Collection 维度或模型空间与当前模型不一致 | 通过重建/迁移/切换流程让文档向量和查询向量回到同一模型空间 |

排障顺序建议很简单：

1. 先看 `vector_collection`：知识库绑定值是什么。
2. 再看入库：Consumer 最终写入哪个 Collection，是否有 `failed to store chunks to milvus`。
3. 再看维度：启动日志是否切换了 `*_dim{n}` Collection，Milvus schema 的 `vector` 维度是多少。
4. 再看检索：`RetrieveOptions.Collection` 和 `SearchMetrics.CollectionVersion` 是否等于预期。
5. 最后看数据质量：chunk 与 embedding 是否对齐，文档向量和查询向量是否同模型空间。

## 11. 本节总结和练习

三个要点：

1. `vector_collection` 是知识库、入库、检索之间的一致性锚点，不能被全局默认 Collection 悄悄替代。
2. embedding 维度变化会影响 Milvus Collection schema，必须在启动期探测并选择匹配的 Collection。
3. 排查“检索不到”时，要同时检查 Collection 绑定、chunk/embedding 对齐、查询和文档向量是否同模型空间。

练习：

1. 阅读 `ensureKnowledgeBaseCollectionAssigned`，说明它如何兼容旧数据，以及为什么已有 `vector_collection` 必须优先返回。
2. 阅读 `resolveKnowledgeBaseCollectionForIngest`，画出 payload 有 Collection、payload 没有但数据库有、两者都没有三种路径。
3. 阅读 `IndexerService.Store`，用自己的话解释为什么 `len(vectors) != len(docs)` 必须直接报错。
4. 阅读 `buildKnowledgeBaseRetrieveTargets`，画出两个知识库分属两个 Collection 时的检索流程。
5. 让 AI 生成 Collection 一致性诊断清单，再用本项目文件逐项验证它有没有漏掉 `vector_collection`、维度匹配、chunk/embedding 对齐和同模型空间这四个关键点。
