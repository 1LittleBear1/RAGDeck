# 01-04 向量数据库与 Milvus Collection：项目功能精读

这一节不讲“向量数据库是什么”这种泛泛的概念。我们的目标是：**读懂当前项目里 Collection 怎么选、怎么建、怎么和知识库绑定、配错后会发生什么**。

很多同学第一次看这块代码会有一堆疑问：

- 为什么配置里有 `CollectionName` 还有 `Collections` map？
- 为什么启动时要探测 embedding 维度，还自动改 Collection 名？
- 为什么知识库表里有 `vector_collection` 字段，它和配置里的 Collection 是什么关系？
- 为什么 `IndexerService` 在启动时绑定一个默认 Collection，入库时又能按知识库切换？
- 为什么删知识库时要 `DropCollection`？
- `milvusctl` 命令行工具能做什么？

这一节就围绕这些问题展开。读完以后，你应该能把本项目“从配置到运行时 Collection 解析，再到知识库绑定”的完整链路讲出来，并且知道如何排查“有数据但检索不到”的问题。

> **DDD 重构导航**：Collection 解析的入库边界在 `backend/internal/contexts/document/application/ingest_service.go`，端口在 `domain/ports.go`，适配实现在 `infrastructure/*adapter.go`；检索侧由 `backend/internal/contexts/retrieval/application/retrieve_executor.go` 按 Collection 目标执行。`backend/internal/milvus/collection_resolver.go` 与 `storage/indexer.go` 仍是基础设施。

```mermaid
flowchart LR
  A["知识库绑定"] --> B["CollectionResolverPort"] --> C["Milvus Collection 解析"]
  C --> D["Document 入库"]
  C --> E["RetrieveExecutor 检索"]
```

## 1. 学完这一节你应该能看懂什么

学完这一节，你应该能看懂以下项目内容：

| 能力 | 对应项目文件 |
|---|---|
| 服务启动时如何解析 Collection | `backend/internal/milvus/init.go` |
| 维度探测与 Collection 自动切换 | `backend/internal/milvus/collection_resolver.go` |
| 维度探测的单测 | `backend/internal/milvus/collection_resolver_test.go` |
| 知识库默认 Collection 名生成 | `backend/internal/milvus/kb_collection_binding.go` |
| 知识库 Collection 懒分配与多 Collection 检索 | `backend/api/handler/kb/knowledge_base_binding.go` |
| IndexerService 如何建 Collection schema | `backend/internal/milvus/storage/indexer.go` |
| Milvus 配置结构（含多 Collection map） | `backend/internal/config/config.go` |
| 命令行工具 milvusctl | `backend/internal/milvus/cmd/milvusctl/main.go` |
| 知识库与向量库映射问题分析 | `docs/问题-01-知识库与向量库映射问题分析.md` |
| 绑定功能实现教程 | `docs/实现-01-知识库绑定MilvusCollection功能实现教程.md` |

## 2. 先用业务场景讲清楚它为什么存在

假设平台上有三个租户：

- 租户 A：面试吧，知识库叫“Go 面试题库”
- 租户 B：某企业，知识库叫“内部运维手册”
- 租户 C：某教育机构，知识库叫“Java 课程”

如果系统只有一个全局 Collection（比如 `documents`），会出现什么问题？

```text
问题 1：向量空间混在一起
租户 A 的 Go 面试题和租户 B 的运维手册在同一个 Collection 里。
虽然检索时可以按 tenant_id / kb_id 过滤，但向量索引是混在一起的，
性能和隔离性都不理想。

问题 2：删除知识库时向量数据清理不干净
删除租户 B 的知识库时，只能按 metadata["kb_id"] 删向量。
如果 metadata 丢失或 kb_id 写错，向量就残留了。
更彻底的做法是直接 DropCollection。

问题 3：换 embedding 模型后维度冲突
租户 A 用 2048 维模型入库，后来换成 2560 维模型。
如果还往同一个 Collection 写，维度不匹配，写入直接失败。

问题 4：无法按知识库独立管理索引
租户 C 的 Java 课程数据量很大，需要单独建 HNSW 索引参数。
但全局 Collection 的索引参数是统一的，无法按知识库调优。
```

本项目的 Collection 机制就是为了解决这些问题：

1. **维度探测**：启动时自动探测 embedding 模型真实维度，维度不匹配时自动切换到维度隔离的 Collection 名。
2. **知识库绑定**：每个知识库可以有自己的 `vector_collection` 字段，入库时写到对应 Collection。
3. **懒分配**：旧知识库在第一次被使用时自动补齐 Collection 名，不需要批量迁移。
4. **跨 Collection 检索**：多知识库检索时按 Collection 分组，分别检索后合并排序。

## 3. 先补齐必须懂的基础概念

### 3.1 Collection 是什么

Collection（集合）是 Milvus 里的顶层存储单元，可以先理解成“向量数据库里的一张表”。

本项目把文档 chunk 写入 Collection，每条记录包含：

| 字段 | 含义 |
|---|---|
| `id` | chunk 的唯一 ID（VarChar 主键） |
| `vector` | chunk 的 embedding 向量（FloatVector） |
| `content` | chunk 原文（VarChar，最大 4096） |
| `metadata` | 文档、知识库、来源等元数据（JSON） |

这些字段定义在 `backend/internal/milvus/storage/indexer.go` 的 `NewIndexerServiceWithDimension` 函数里。

### 3.2 Vector Field 是什么

Vector Field（向量字段）是 Collection 里专门存向量的字段。

本项目固定用 `vector` 作为字段名，类型是 `FieldTypeFloatVector`（浮点向量），维度由 embedding 模型决定。

```go
entity.NewField().
    WithName("vector"). // 字段名固定为 "vector"，检索时按这个名字取向量做相似度计算
    WithDataType(entity.FieldTypeFloatVector). // 用浮点向量而非二值向量，适配 HNSW 等浮点索引
    WithDim(int64(dimension)), // 维度由探测逻辑传入，必须和已有 Collection 维度一致，否则写入失败
```

为什么维度这么重要？

因为 Milvus 建 Collection 时，vector 字段的维度是**固定不可变**的。假设建的时候是 2048 维，就不能往里写 2560 维的向量。

### 3.3 Index 是什么

Index（索引）是 Milvus 用来加速向量搜索的数据结构。

本项目默认用 HNSW（Hierarchical Navigable Small World）索引，适合浮点向量的近似最近邻搜索。索引在 `milvus.NewIndexer` 时由 eino-ext 框架自动创建。

索引建好后，Milvus 才能高效地按向量相似度搜索。如果没有索引，Milvus 只能暴力扫描所有向量，数据量大时根本不可用。

### 3.4 MetricType 是什么

MetricType（度量类型）是 Milvus 用来判断“两个向量有多接近”的计算方式。

本项目配置里默认是 `COSINE`（余弦相似度），定义在 `MilvusConfig.MetricType`：

```yaml
Milvus:
  MetricType: "COSINE"
```

`COSINE` 关注两个向量方向是否接近，越接近 1 语义越相近。

### 3.5 探测维度是什么

探测维度（probe dimension）= 启动时问 embedding 模型一句测试文本，看它真实返回多少个数字。

```text
给模型输入 "dimension probe"
模型返回一个向量
len(vectors[0]) 就是模型真实输出维度
```

为什么不相信配置里的 `Dimensions`？

因为配置可能写错。比如原来用 1024 维模型，后来换成 2048 维模型但忘记改配置。如果不探测，继续按旧维度建 Collection，就会造成维度不匹配。

### 3.6 维度隔离的 Collection 名是什么

当已有 Collection 的维度和模型真实维度不一致时，本项目会自动生成一个新的 Collection 名，格式是：

```text
{base}_{model}_dim{dimension}
```

例如：

```text
documents_doubao_embedding_text_240715_dim2560
```

这样不同维度、不同模型的向量不会混在同一个 Collection 里。

### 3.7 知识库绑定 Collection 是什么

本项目在知识库表 `kb_knowledge_base` 里增加了一个 `vector_collection` 字段，表示“这个知识库的向量数据存在哪个 Milvus Collection”。

默认命名规则是 `kb_{kbID}_docs`，比如知识库 ID 为 5，Collection 名就是 `kb_5_docs`。

这个绑定关系不是创建知识库时就必须写死，而是**懒分配**：旧知识库在第一次被使用（上传、检索、删除）时自动补齐。

### 3.8 懒分配是什么

懒分配（lazy assignment）= 不要求所有旧数据先批量迁移完才上线，而是在第一次真正用到这个知识库时，再自动补齐 `vector_collection`。

```text
旧知识库没有 vector_collection
  -> 第一次上传文档时
  -> ensureKnowledgeBaseCollectionAssigned
  -> 自动生成 kb_5_docs 并写入数据库
  -> 后续都用这个 Collection
```

这个设计让改造可以渐进落地，旧知识库不需要先跑一轮复杂迁移。

## 4. 本项目真实功能链路总览

本项目里和 Collection 相关的链路有四条：

```mermaid
flowchart TD
  A[服务启动 InitMilvusManager] --> B[连接 Milvus]
  B --> C[创建 EmbeddingService]
  C --> D[resolveKnowledgeCollection]
  D --> E[probeEmbeddingDimension 探测真实维度]
  E --> F{已有 Collection 维度是否匹配?}
  F -->|匹配| G[继续用原 Collection]
  F -->|不匹配| H[生成维度隔离 Collection 名]
  G --> I[初始化 IndexerService]
  H --> I
  I --> J[初始化 RetrieverService]
  J --> K[初始化 HybridRetriever]
  K --> L[全局 Manager 就绪]
```

### 4.1 链路 A：服务启动时如何解析 Collection

入口在 `backend/internal/milvus/init.go` 的 `InitMilvusManager`：

```text
InitMilvusManager
-> 连接 Milvus
-> NewEmbeddingService
-> resolveKnowledgeCollection
   -> probeEmbeddingDimension（问模型一句测试文本）
   -> resolveCollectionNameForDimension（检查已有 Collection 维度）
   -> 如果维度不匹配，生成维度隔离 Collection 名
   -> 把解析结果写回 cfg.Milvus.Collections["knowledge"]
-> NewIndexerServiceWithDimension（用解析后的 Collection 和维度）
-> NewRetrieverService
-> NewHybridRetriever
```

这条链路最关键的是 `resolveKnowledgeCollection`。它决定了“服务启动后，默认往哪个 Collection 写数据、从哪个 Collection 搜数据”。

### 4.2 链路 B：文档入库时如何确定 Collection

文档入库有两条路径：

**路径 1：全局默认 Collection（旧路径）**

`MarkdownImporter.ImportFile` 直接用 `manager.IndexerService.Store`，这个 `IndexerService` 在启动时就绑定了全局 Collection。

**路径 2：知识库专属 Collection（新路径）**

异步消费者（`ragqueue/consumer.go`）在入库时：

```text
消费者拿到 kb_id
-> resolveKnowledgeBaseCollectionByID(kb_id)
   -> 查知识库记录
   -> ensureKnowledgeBaseCollectionAssigned
   -> 如果 vector_collection 为空，自动生成 kb_{id}_docs
-> manager.NewIndexerServiceForCollection(ctx, collection)
-> 把 chunk 写入知识库专属 Collection
```

### 4.3 链路 C：用户检索时如何确定 Collection

检索入口在 `backend/api/handler/kb/knowledge_base_binding.go`：

```text
buildKnowledgeBaseRetrieveTargets(kbIDs)
-> 查所有知识库记录
-> 对每个知识库调 ensureKnowledgeBaseCollectionAssigned
-> 按 Collection 分组
   -> 同一个 Collection 的知识库合并成一组
-> 返回 []kbRetrieveTarget
-> 对每个 target 分别检索
-> mergeKnowledgeBaseSearchResults 合并排序
```

为什么按 Collection 分组？

因为不同知识库可能绑定了不同的 Collection。如果只调一次全局检索器，就会搜错 Collection。按 Collection 分组后，每组分别检索，最后合并结果。

### 4.4 链路 D：删除知识库时如何清理 Collection

删除知识库时（`DeleteKnowledgeBase`）：

```text
-> 确认没有活跃入库任务
-> 删除业务记录（文档、job、知识库）
-> 删除本地源文件
-> 如果 RAG 启用：
   -> 查知识库的 vector_collection
   -> HasCollection 检查是否存在
   -> DropCollection 删除整个 Collection
```

为什么直接 DropCollection？

因为按 `metadata["kb_id"]` 逐条删除向量不够彻底，可能有残留。如果一个知识库独占一个 Collection，直接 DropCollection 是最干净的清理方式。

## 5. 本项目核心代码精读

### 5.1 `resolveKnowledgeCollection`：启动时解析 Collection

文件：`backend/internal/milvus/collection_resolver.go`

```go
// resolveKnowledgeCollection 在服务启动时解析知识库真正要用的 Collection 名和向量维度。
// 它会探测 embedding 模型的真实输出维度，如果和已有 Collection 的维度不一致，
// 就自动切换到维度隔离的 Collection 名，避免维度冲突导致写入失败。
// 输入：ctx、全局配置、Milvus 客户端、Embedding 服务。
// 输出：解析后的 Collection 名、真实向量维度、error。
func resolveKnowledgeCollection(
	ctx context.Context,
	cfg *config.Config,
	client milvusClient.Client,
	embeddingService *storage.EmbeddingService,
) (string, int, error) {
	// 优先从 Collections map 取 "knowledge" 专用名，没有再回退到全局 CollectionName，
	// 这样旧配置只写 CollectionName 也能兼容。
	baseCollection := strings.TrimSpace(cfg.Milvus.GetCollection(knowledgeCollectionKey))
	if baseCollection == "" {
		baseCollection = strings.TrimSpace(cfg.Milvus.CollectionName)
	}
	// 防御性检查：配置里 Collection 名为空就直接报错，否则后面建 schema 会失败。
	if baseCollection == "" {
		return "", 0, fmt.Errorf("milvus collection name is empty")
	}

	// 探测 embedding 模型真实输出维度——不信任配置里的 Dimensions，因为换模型后可能忘记改配置。
	actualDim, err := probeEmbeddingDimension(ctx, embeddingService)
	if err != nil {
		return "", 0, err
	}
	// 如果配置维度和真实维度不一致，用真实维度覆盖配置，并打日志方便排查。
	if cfg.Embedding.Dimensions != actualDim {
		log.Printf("[Milvus] embedding dimension updated from config value %d to runtime value %d for model %s",
			cfg.Embedding.Dimensions, actualDim, cfg.Embedding.Model)
		cfg.Embedding.Dimensions = actualDim
	}

	// 检查已有 Collection 的维度是否匹配，不匹配则生成维度隔离的 Collection 名。
	resolvedCollection, err := resolveCollectionNameForDimension(ctx, client, baseCollection, cfg.Embedding.Model, actualDim)
	if err != nil {
		return "", 0, err
	}

	// 把解析后的 Collection 名写回配置，保证后续 IndexerService、RetrieverService 都用同一个 Collection。
	if cfg.Milvus.Collections == nil {
		cfg.Milvus.Collections = make(map[string]string)
	}
	cfg.Milvus.Collections[knowledgeCollectionKey] = resolvedCollection
	cfg.Milvus.CollectionName = resolvedCollection

	return resolvedCollection, actualDim, nil
}
```

输入是配置、Milvus 客户端、Embedding 服务。输出是解析后的 Collection 名和真实维度。

这段代码做了三件事：

1. 从配置里取基础 Collection 名（优先取 `Collections["knowledge"]`，没有就取 `CollectionName`）。
2. 探测 embedding 模型真实维度，如果不匹配配置就更新配置。
3. 调 `resolveCollectionNameForDimension` 检查已有 Collection 维度，必要时切换到维度隔离的 Collection 名。

最后把解析结果写回配置，这样后续所有服务（IndexerService、RetrieverService）都用解析后的 Collection。

### 5.2 `resolveCollectionNameForDimension`：维度不匹配时切换 Collection

```go
// resolveCollectionNameForDimension 检查已有 Collection 的向量维度是否和模型真实维度匹配。
// 匹配则继续用原 Collection；不匹配则生成维度隔离的 Collection 名，避免维度冲突。
// 输入：ctx、Milvus 客户端、基础 Collection 名、模型名、期望维度。
// 输出：最终要用的 Collection 名、error。
func resolveCollectionNameForDimension(ctx context.Context, client milvusClient.Client, baseCollection string, model string, expectedDim int) (string, error) {
	// 先检查基础 Collection 是否已存在。
	exists, err := client.HasCollection(ctx, baseCollection)
	if err != nil {
		return "", fmt.Errorf("failed to check milvus collection %s: %w", baseCollection, err)
	}
	// 不存在说明是全新环境，直接用基础名——后面 NewIndexer 时会按 schema 自动创建。
	if !exists {
		return baseCollection, nil
	}

	// Collection 已存在，读取它 vector 字段的真实维度。
	currentDim, err := getCollectionVectorDimension(ctx, client, baseCollection, vectorFieldName)
	if err != nil {
		return "", err
	}
	// 维度匹配就继续用原 Collection，不需要切换。
	if currentDim == expectedDim {
		return baseCollection, nil
	}

	// 维度不匹配，生成维度隔离的候选 Collection 名（格式 {base}_{model}_dim{dim}）。
	candidate := buildDimensionScopedCollectionName(baseCollection, model, expectedDim)
	candidateExists, err := client.HasCollection(ctx, candidate)
	if err != nil {
		return "", fmt.Errorf("failed to check milvus collection %s: %w", candidate, err)
	}
	// 候选 Collection 如果已经存在，要再校验一次维度，防止脏数据导致名称撞了但维度不对。
	if candidateExists {
		candidateDim, err := getCollectionVectorDimension(ctx, client, candidate, vectorFieldName)
		if err != nil {
			return "", err
		}
		if candidateDim != expectedDim {
			return "", fmt.Errorf("collection %s already exists with dim=%d, expected dim=%d", candidate, candidateDim, expectedDim)
		}
	}

	// 打日志记录切换原因，方便排查"为什么启动后 Collection 名变了"。
	log.Printf("[Milvus] collection %s uses dim=%d but model %s outputs dim=%d, switching runtime collection to %s",
		baseCollection, currentDim, cfgSafeModelName(model), expectedDim, candidate)
	return candidate, nil
}
```

这段代码的逻辑是：

1. 如果基础 Collection 不存在，直接用它（后面建 Collection 时会自动创建）。
2. 如果存在，检查它的 vector 字段维度。
3. 维度匹配，继续用原 Collection。
4. 维度不匹配，生成维度隔离的 Collection 名（`{base}_{model}_dim{dim}`）。
5. 如果候选 Collection 也存在但维度不对，报错（防止名称冲突但维度不一致的脏数据）。

为什么不能直接报错让用户手动改配置？

因为换模型后，用户可能不知道该改成什么名字。自动生成维度隔离的 Collection 名，让系统自己解决维度冲突，是更安全的选择。

### 5.3 `buildDimensionScopedCollectionName`：生成维度隔离的 Collection 名

```go
// buildDimensionScopedCollectionName 生成维度隔离的 Collection 名，格式为 {base}_{model}_dim{dim}。
// 当模型换维度时，用这个新名字避免往旧 Collection 里写不兼容的向量。
// 输入：基础 Collection 名、模型名、维度。
// 输出：经过 sanitize 和超长截断处理的 Collection 名。
func buildDimensionScopedCollectionName(baseCollection string, model string, dim int) string {
	// sanitize 把非字母数字字符替换成下划线，满足 Milvus Collection 命名规则。
	base := sanitizeCollectionName(baseCollection)
	modelPart := sanitizeCollectionName(model)
	// 模型名清洗后可能为空（比如模型名全是特殊字符），兜底用 "embedding" 占位。
	if modelPart == "" {
		modelPart = "embedding"
	}
	// 把模型名截短到 96 字符以内，给 base 和维度后缀留出空间。
	modelPart = shortenIdentifier(modelPart, 96)
	// 拼出最终名字，例如 documents_doubao_embedding_text_240715_dim2560。
	name := fmt.Sprintf("%s_%s_dim%d", base, modelPart, dim)
	// 名字没超 255 字符就直接返回——255 是 Milvus 的 Collection 名长度上限。
	if len(name) <= maxCollectionNameLen {
		return name
	}

	// 名字超长了，用 SHA1 哈希生成短后缀替换原始名字，保证唯一性同时不超长。
	hash := sha1.Sum([]byte(name))
	suffix := "_" + hex.EncodeToString(hash[:6])
	trimmedBase := base
	// 倒推 base 能用的最大长度：总长减去后缀、模型段、"_dim"、维度数字、两个下划线分隔符。
	maxBaseLen := maxCollectionNameLen - len(suffix) - len(modelPart) - len("_dim") - len(strconv.Itoa(dim)) - 2
	// base 至少保留 8 个字符，保证还有辨识度。
	if maxBaseLen < 8 {
		maxBaseLen = 8
	}
	trimmedBase = shortenIdentifier(trimmedBase, maxBaseLen)
	return fmt.Sprintf("%s_%s_dim%d%s", trimmedBase, modelPart, dim, suffix)
}
```

这段代码生成格式 `{base}_{model}_dim{dim}` 的 Collection 名。

需要注意两个保护：

1. `sanitizeCollectionName` 把非字母数字字符替换成下划线，因为 Milvus Collection 名有字符限制。
2. 如果名字超过 255 字符（`maxCollectionNameLen`），用 SHA1 哈希截断，保证不超长。

单测验证在 `backend/internal/milvus/collection_resolver_test.go`：

```go
// TestBuildDimensionScopedCollectionName 验证维度隔离 Collection 名的生成格式是否正确。
// 传入 "documents" 作为基础名、"doubao-embedding-text-240715" 作为模型名、2560 作为维度，
// 期望输出 "documents_doubao_embedding_text_240715_dim2560"（模型名里的横线被替换成下划线）。
func TestBuildDimensionScopedCollectionName(t *testing.T) {
	name := buildDimensionScopedCollectionName("documents", "doubao-embedding-text-240715", 2560)
	want := "documents_doubao_embedding_text_240715_dim2560"
	if name != want {
		t.Fatalf("expected %s, got %s", want, name)
	}
}
```

### 5.4 `NewIndexerServiceWithDimension`：建 Collection schema

文件：`backend/internal/milvus/storage/indexer.go`

```go
// NewIndexerServiceWithDimension 创建绑定到指定 Collection 和维度的索引器服务。
// 它定义了 Collection 的 schema（id、vector、content、metadata 四个字段），
// 维度由上层探测后传入，保证 schema 和已有 Collection 一致。
// 输入：ctx、Milvus IndexerConfig（含 Client/Collection/Embedding）、向量维度、切分器配置。
// 输出：初始化好的 IndexerService、error。
func NewIndexerServiceWithDimension(ctx context.Context, config *milvus.IndexerConfig, dimension int, splitterConfig *appconfig.SplitterConfig) (*IndexerService, error) {
	// 防御性检查：维度必须为正数，否则建 Collection 时 Milvus 会拒绝。
	if dimension <= 0 {
		return nil, fmt.Errorf("dimension must be positive, got %d", dimension)
	}
	// 构建 Milvus Indexer 配置，显式指定四个字段，使用 FloatVector 而非默认的 BinaryVector。
	indexerConfig := &milvus.IndexerConfig{
		Client:     config.Client,
		Collection: config.Collection,
		Embedding:  config.Embedding,
		Fields: []*entity.Field{
			// id 字段：VarChar 主键，存 chunk 的唯一 ID。
			entity.NewField().
				WithName("id").
				WithIsPrimaryKey(true).
				WithDataType(entity.FieldTypeVarChar).
				WithMaxLength(255),
			// vector 字段：浮点向量，维度由探测结果决定，建表后不可变。
			entity.NewField().
				WithName("vector").
				WithDataType(entity.FieldTypeFloatVector).
				WithDim(int64(dimension)),
			// content 字段：存 chunk 原文，最大 4096 字符，支持较长文档片段。
			entity.NewField().
				WithName("content").
				WithDataType(entity.FieldTypeVarChar).
				WithMaxLength(4096),
			// metadata 字段：JSON 类型，存文档 ID、知识库 ID、来源等元数据。
			entity.NewField().
				WithName("metadata").
				WithDataType(entity.FieldTypeJSON),
		},
		// 用 COSINE 度量类型，关注向量方向是否接近，适合语义相似度场景。
		MetricType:        milvus.COSINE,
		// DocumentConverter 负责把 schema.Document 转成 Milvus 行数据。
		DocumentConverter: FloatVectorDocumentConverter,
	}
	// 创建 Indexer——内部会检查 Collection 是否存在：不存在则按上面 schema 创建，存在则验证 schema 是否匹配。
	indexer, err := milvus.NewIndexer(ctx, indexerConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create milvus indexer: %w", err)
	}
	return &IndexerService{
		indexer:                      indexer, // 底层 eino-ext 的 Indexer 实例
		config:                       indexerConfig, // 保存配置，后续 Store 时要用 Collection 名和 Embedding
		// 是否把 embedding 文本存进 metadata 供调试，从切分器配置读取。
		saveEmbeddingContentForDebug: splitterConfig != nil && splitterConfig.SaveEmbeddingContentForDebug,
		// 调试文本的最大长度，splitterConfig 为空时设为 0 表示不限制。
		embeddingContentMaxLength: func() int {
			if splitterConfig == nil {
				return 0
			}
			return splitterConfig.EmbeddingContentMaxLength
		}(),
	}, nil
}
```

这段代码定义了 Collection 的 schema：四个字段（`id`、`vector`、`content`、`metadata`），维度用传入的 `dimension`。

`milvus.NewIndexer` 内部会检查 Collection 是否存在：如果不存在，按这个 schema 创建；如果存在，验证 schema 是否匹配。

如果改错了会怎样？

- 把 `vector` 字段维度改了，但已有 Collection 是旧维度 → 写入失败。
- 把 `content` 的 `MaxLength` 改小了 → 长 chunk 写不进去。
- 把 `metadata` 类型改了 → 旧数据读不出来。

### 5.5 `DefaultKnowledgeBaseCollectionName`：知识库默认 Collection 名

文件：`backend/internal/milvus/kb_collection_binding.go`

```go
// DefaultKnowledgeBaseCollectionName 根据知识库 ID 生成默认的 Collection 名。
// 规则是 kb_{kbID}_docs，用数字 ID 而不是知识库名，避免中文名或特殊字符导致 Milvus 拒绝创建。
// 输入：知识库 ID。
// 输出：Collection 名字符串。
func DefaultKnowledgeBaseCollectionName(kbID uint64) string {
	// kbID 为 0 属于异常情况（还没分配 ID），用固定占位名兜底，保证不报错。
	if kbID == 0 {
		return "kb_unknown_docs"
	}
	// 正常情况拼出 kb_5_docs 这样的名字，每个知识库独占一个 Collection。
	return fmt.Sprintf("kb_%d_docs", kbID)
}
```

这个函数生成知识库的默认 Collection 名。规则很简单：`kb_{kbID}_docs`。

为什么用 `kbID` 而不是知识库名？

因为知识库名可能包含中文、空格、特殊字符，不适合做 Collection 名。`kbID` 是数字，生成的名字天然安全。

### 5.6 `NewIndexerServiceForCollection`：按知识库 Collection 动态创建 Indexer

```go
// NewIndexerServiceForCollection 按指定 Collection 名动态创建一个 IndexerService。
// 启动时的 IndexerService 绑定全局 Collection，但每个知识库可能有自己的 Collection，
// 所以入库时需要调这个方法按知识库的 Collection 重新创建一个 Indexer。
// 输入：ctx、Collection 名。
// 输出：绑定到该 Collection 的 IndexerService、error。
func (m *MilvusManager) NewIndexerServiceForCollection(ctx context.Context, collection string) (*storage.IndexerService, error) {
	// 防御性检查：Collection 名为空就报错，避免建出无名 Collection。
	if strings.TrimSpace(collection) == "" {
		return nil, fmt.Errorf("collection name is empty")
	}
	// Milvus 客户端必须已初始化，否则没法操作 Collection。
	if m.Client == nil {
		return nil, fmt.Errorf("milvus client is nil")
	}
	// Embedding 服务必须已初始化，Indexer 内部要把文本转成向量。
	if m.EmbeddingService == nil {
		return nil, fmt.Errorf("embedding service is nil")
	}

	// 组装 IndexerConfig，Client 和 Embedding 复用全局 Manager 的实例。
	indexerConfig := &milvusIndexer.IndexerConfig{
		Client:     m.Client,
		Collection: strings.TrimSpace(collection), // TrimSpace 防止前后空格导致 Collection 名不匹配
		Embedding:  m.EmbeddingService.GetEmbedder(),
	}
	// 用全局配置的维度（已被启动时探测逻辑修正过）创建 IndexerService，
	// 内部会按这个维度验证或创建 Collection schema。
	return storage.NewIndexerServiceWithDimension(ctx, indexerConfig, m.Config.Embedding.Dimensions, &m.Config.DocumentSplitter)
}
```

这个方法解决了“启动时绑定一个默认 Collection，但入库时需要写不同 Collection”的问题。

每次调用都会创建一个新的 `IndexerService`，绑定到指定的 Collection。维度用的是全局配置的 `Embedding.Dimensions`（已经被探测逻辑修正过）。

为什么不复用启动时的 `IndexerService`？

因为 `IndexerService` 在创建时就绑定了 Collection，不能动态切换。每个知识库可能有自己的 Collection，所以需要按需创建。

### 5.7 `ensureKnowledgeBaseCollectionAssigned`：懒分配 Collection

文件：`backend/api/handler/kb/knowledge_base_binding.go`

```go
// ensureKnowledgeBaseCollectionAssigned 实现知识库 Collection 的懒分配。
// 如果知识库已有 vector_collection 就直接返回；没有就生成默认名并写回数据库。
// 这样旧知识库不需要批量迁移，第一次被使用时自动补齐。
// 输入：知识库对象指针。
// 输出：该知识库绑定的 Collection 名、error。
func ensureKnowledgeBaseCollectionAssigned(kb *model.KBKnowledgeBase) (string, error) {
	// 防御性检查：kb 为 nil 说明上游查数据库失败，不能继续。
	if kb == nil {
		return "", fmt.Errorf("knowledge base is nil")
	}

	// 先看知识库是否已经绑定了 Collection——旧知识库升级后或新知识库创建时可能没绑。
	collection := strings.TrimSpace(kb.VectorCollection)
	if collection != "" {
		// 已有绑定，直接返回，不重复写库。
		return collection, nil
	}

	// 没有绑定，用知识库 ID 生成默认 Collection 名（kb_{id}_docs）。
	collection = milvus.DefaultKnowledgeBaseCollectionName(kb.ID)
	// 把生成的 Collection 名持久化到数据库，下次就不用再生成了。
	if err := model.KBKnowledgeBaseDao.UpdateByID(kb.ID, map[string]interface{}{
		"vector_collection": collection,
	}); err != nil {
		return "", err
	}
	// 同步更新内存对象，保证当前请求后续逻辑用的也是这个 Collection。
	kb.VectorCollection = collection
	return collection, nil
}
```

这段代码实现了懒分配：

1. 如果知识库已经有 `vector_collection`，直接返回。
2. 如果没有，用 `DefaultKnowledgeBaseCollectionName` 生成默认名。
3. 写回数据库，更新内存对象。
4. 返回 Collection 名。

为什么不在创建知识库时就分配？

因为旧知识库创建时还没有这个字段。如果要求所有旧知识库先迁移才能上线，改造成本太大。懒分配让旧知识库在第一次被使用时自动补齐，不需要批量迁移。

### 5.8 `buildKnowledgeBaseRetrieveTargets`：多知识库按 Collection 分组

```go
// buildKnowledgeBaseRetrieveTargets 把多个知识库按 Collection 分组，生成检索目标列表。
// 因为不同知识库可能绑定了不同的 Collection，不能只调一次全局检索器。
// 按 Collection 分组后，每个 target 包含一个 Collection 名和它下面的所有 kbIDs，检索时分别查再合并。
// 输入：知识库 ID 列表。
// 输出：检索目标列表、用于 trace 的 Collection 标签、error。
func buildKnowledgeBaseRetrieveTargets(kbIDs []uint64) ([]kbRetrieveTarget, string, error) {
	// 一次性查出所有知识库记录，避免在循环里逐个查库。
	kbs, err := model.KBKnowledgeBaseDao.ListByIDs(kbIDs)
	if err != nil {
		return nil, "", err
	}

	// 把知识库列表转成以 ID 为 key 的 map，后面按 kbIDs 顺序取用时是 O(1)。
	byID := make(map[uint64]*model.KBKnowledgeBase, len(kbs))
	for _, kb := range kbs {
		if kb != nil {
			byID[kb.ID] = kb
		}
	}

	// targets 是最终的检索目标列表；byCollection 记录某个 Collection 在 targets 里的下标，用于分组合并。
	targets := make([]kbRetrieveTarget, 0)
	byCollection := make(map[string]int)
	// 按入参顺序遍历 kbIDs，保证返回的 target 顺序稳定可预测。
	for _, kbID := range kbIDs {
		kb := byID[kbID]
		if kb == nil {
			continue // 知识库不存在（可能已删除），跳过不报错。
		}
		// 懒分配：确保这个知识库有 Collection 名，没有就自动补齐。
		collection, err := ensureKnowledgeBaseCollectionAssigned(kb)
		if err != nil {
			return nil, "", err
		}
		// 如果这个 Collection 已经在 targets 里了，把当前 kbID 追加到同一组，避免重复建 target。
		if index, ok := byCollection[collection]; ok {
			targets[index].KBIDs = append(targets[index].KBIDs, kbID)
			continue
		}
		// 新 Collection，创建一个新 target，记录它在 targets 里的下标。
		byCollection[collection] = len(targets)
		targets = append(targets, kbRetrieveTarget{
			Collection: collection,
			KBIDs:      []uint64{kbID},
		})
	}

	// 生成用于 trace 的标签：只有一个 Collection 时用 Collection 名，多个时用 "multi:" 前缀加逗号拼接。
	// 注意：真实源码里 collections 是一个收集了所有不同 Collection 名的切片（每次新增 target 时 append），
	// 此处文档为简化版，省略了 collections 的声明和赋值，逻辑以真实源码为准。
	label := targets[0].Collection
	if len(collections) > 1 {
		label = "multi:" + strings.Join(collections, ",")
	}
	return targets, label, nil
}
```

这段代码解决“多知识库检索时，不同知识库可能在不同 Collection”的问题：

1. 查所有知识库记录。
2. 对每个知识库调 `ensureKnowledgeBaseCollectionAssigned` 获取 Collection。
3. 按 Collection 分组：同一个 Collection 的知识库合并成一组。
4. 返回 `[]kbRetrieveTarget`，每个 target 包含 Collection 名和该 Collection 下的 kbIDs。

检索时对每个 target 分别调 `searchKnowledgeBaseTarget`，最后用 `mergeKnowledgeBaseSearchResults` 合并排序。

### 5.9 `milvusctl` 命令行工具

文件：`backend/internal/milvus/cmd/milvusctl/main.go`

`milvusctl` 是一个命令行工具，用于开发和调试时直接操作 Milvus。主要命令：

| 命令 | 用途 |
|---|---|
| `init` | 初始化 Milvus Manager（测试连接） |
| `health` | 健康检查 |
| `embed` | 测试 embedding（看维度和前 5 个数字） |
| `split` | 测试文档切分 |
| `index` | 直接索引文本或文件 |
| `retrieve` | 检索测试 |
| `import-file` | 导入单个 Markdown 文件 |
| `import-dir` | 导入目录 |
| `batch-import` | 批量导入 |
| `text-import` | 从命令行文本直接导入 |
| `full-workflow` | 完整流程演示（切分→存储→检索） |

配置加载在 `backend/internal/milvus/cmd/milvusctl/config.go` 的 `getTestConfig`：

1. 优先尝试加载 `config.yaml`。
2. 如果找不到，用环境变量 + 默认值生成配置。
3. 默认 Collection 是 `feishu_docs_20251126`（这是一个历史遗留的测试 Collection 名）。

为什么需要这个工具？

因为开发时需要快速验证“连接是否正常、维度是否正确、切分是否合理、检索是否命中”，不需要每次都走完整的 HTTP API。

## 6. 专业字段和设计细节拆解

### 6.1 `CollectionName` vs `Collections["knowledge"]`

配置里有两个地方可以指定 Collection：

```yaml
Milvus:
  CollectionName: "documents"       # 默认 Collection
  Collections:                      # 多 Collection 命名映射
    knowledge: "documents_v2"       # 知识库专用 Collection
```

`GetCollection("knowledge")` 的逻辑是：先查 `Collections` map，没有就回退到 `CollectionName`。

```go
// GetCollection 按名字获取 Collection，先查 Collections map，没有就回退到全局 CollectionName。
// 这个回退设计让旧配置只写了 CollectionName 也能正常工作，不需要强制补 Collections map。
// 输入：Collection 逻辑名（如 "knowledge"）。
// 输出：实际的 Collection 名。
func (c *MilvusConfig) GetCollection(name string) string {
	if c.Collections != nil {
		// 优先从多 Collection 映射里按名字查，命中就直接返回专用 Collection。
		if col, ok := c.Collections[name]; ok {
			return col
		}
	}
	// 没命中就回退到全局默认 CollectionName，兼容旧配置。
	return c.CollectionName
}
```

为什么要两个？

因为早期系统只有一个全局 Collection（`CollectionName`）。后来需要支持多 Collection，但不想破坏旧配置，所以加了 `Collections` map。旧配置只写 `CollectionName` 也能跑。

### 6.2 `vector_collection` vs `CollectionName`

这两个字段来自不同层级：

| 字段 | 来源 | 含义 |
|---|---|---|
| `Milvus.CollectionName` | 配置文件 | 全局默认 Collection |
| `kb_knowledge_base.vector_collection` | 业务数据库 | 知识库绑定的 Collection |

入库时优先用 `vector_collection`，没有才回退到全局 `CollectionName`。

检索时同理：先查知识库的 `vector_collection`，没有就用全局 Collection。

### 6.3 `probeEmbeddingDimension` 为什么用 `"dimension probe"` 作为测试文本

```go
// 用 "dimension probe" 这句测试文本向 embedding 模型发一次请求，拿到真实向量。
// 文本内容不重要，只要非空就行——目的是让模型返回一个向量，用它的长度判断真实维度。
// 不能传空字符串，否则有些 embedding API 会直接报错。
vectors, err := embeddingService.GetEmbedder().EmbedStrings(ctx, []string{"dimension probe"})
```

测试文本的内容不重要，重要的是“让模型返回一个向量”。用 `"dimension probe"` 只是约定俗成，换成任何非空文本都行。

但注意：测试文本不能为空，否则有些 embedding API 会报错。

### 6.4 `sanitizeCollectionName` 为什么要做字符替换

Milvus Collection 名有限制：只能包含字母、数字、下划线，且首字符必须是字母。

```go
// sanitizeCollectionName 把 Collection 名清洗成 Milvus 允许的格式：只能含字母、数字、下划线。
// 因为模型名、知识库名可能包含横线、斜杠、中文等字符，不清洗会被 Milvus 拒绝创建。
// 输入：原始名字字符串。
// 输出：清洗后的合法 Collection 名。
func sanitizeCollectionName(value string) string {
	// 先去首尾空格再转小写，保证名字统一格式。
	sanitized := strings.ToLower(strings.TrimSpace(value))
	// nonAlphaNumericPattern 是正则 [^a-z0-9]+，把所有非字母数字字符替换成下划线。
	sanitized = nonAlphaNumericPattern.ReplaceAllString(sanitized, "_")
	// 去掉首尾可能产生的多余下划线（比如原名以横线开头，替换后变成下划线开头）。
	sanitized = strings.Trim(sanitized, "_")
	// 如果清洗后为空（原名全是特殊字符），用 "documents" 兜底，保证有合法名字可用。
	if sanitized == "" {
		return "documents"
	}
	return sanitized
}
```

`nonAlphaNumericPattern` 是正则 `[^a-z0-9]+`，把所有非字母数字字符替换成下划线。

比如：

```text
"Knowledge Base/V2" -> "knowledge_base_v2"
"doubao-embedding-text-240715" -> "doubao_embedding_text_240715"
```

如果不做替换，Milvus 会拒绝创建 Collection。

### 6.5 `DropCollection` vs 按 `kb_id` 删向量

删除知识库时，本项目选择 `DropCollection`：

```go
// 删除知识库时，先检查 Collection 是否存在，存在就直接 DropCollection 整个删掉。
// 之所以不用 DeleteByExpr 按 metadata["kb_id"] 逐条删，是因为 metadata 可能丢失或写错导致残留。
// DropCollection 是最干净的清理方式，前提是每个知识库独占一个 Collection。
if exists, existsErr := manager.GetClient().HasCollection(ctx, collection); existsErr != nil {
    // 检查 Collection 是否存在时出错，只记日志不阻断删除流程（业务记录已经删了）。
    log.Printf("[KB Delete] failed to inspect collection: ...")
} else if exists {
    // Collection 存在，直接删除整个 Collection 及其全部向量数据。
    if err := manager.GetClient().DropCollection(ctx, collection); err != nil {
        // 删 Collection 失败也只记日志，不回滚已删除的业务记录，后续可手动清理残留。
        log.Printf("[KB Delete] failed to drop collection: ...")
    }
}
```

为什么不用 `DeleteByExpr`？

因为 `DeleteByExpr` 按 `metadata["kb_id"]` 删，如果 metadata 丢失或 kb_id 写错，向量就残留了。`DropCollection` 直接删整个 Collection，最干净。

但前提是：一个知识库独占一个 Collection。如果多个知识库共享一个 Collection，就不能 DropCollection，否则会误删别人的数据。

### 6.6 `maxCollectionNameLen = 255`

Milvus Collection 名最大长度是 255 字符。`buildDimensionScopedCollectionName` 里如果生成的名字超过 255，会用 SHA1 哈希截断。

单测验证：

```go
// TestBuildDimensionScopedCollectionNameLongModel 验证当模型名超长时，
// buildDimensionScopedCollectionName 生成名字不会超过 Milvus 的 255 字符上限。
// 用 80 个 "model-" 拼成一个超长模型名（480 字符），远超限制，测试截断逻辑是否生效。
func TestBuildDimensionScopedCollectionNameLongModel(t *testing.T) {
	// 构造一个 480 字符的超长模型名，触发名字超长截断逻辑。
	longModel := strings.Repeat("model-", 80)
	name := buildDimensionScopedCollectionName("knowledge_base", longModel, 3072)
	// 截断后名字必须不超过 255 字符，否则 Milvus 会拒绝创建 Collection。
	if len(name) > maxCollectionNameLen {
		t.Fatalf("expected collection name length <= %d, got %d", maxCollectionNameLen, len(name))
	}
}
```

## 7. 当时 AI 为什么可能会这样设计

### 7.1 为什么启动时探测维度而不是信任配置

因为配置是人写的，人会犯错。模型真实输出维度是客观事实。

如果信任配置，换模型后维度不匹配会导致：

1. 写入失败（维度超出 Collection schema）。
2. 或者更糟：维度刚好匹配但模型不同，新旧向量混在同一个语义空间，检索质量不可解释。

探测维度让系统自己发现问题，而不是等用户报错。

### 7.2 为什么用维度隔离的 Collection 名而不是报错

如果维度不匹配直接报错，用户必须手动改配置、手动建新 Collection、手动迁移数据。这在生产环境非常痛苦。

自动生成维度隔离的 Collection 名（`{base}_{model}_dim{dim}`），让系统自己解决冲突，用户只需要重新启动服务。

### 7.3 为什么知识库绑定用懒分配而不是创建时强制

如果创建知识库时就强制分配 Collection，旧知识库怎么办？它们没有 `vector_collection` 字段，不能用。

懒分配让旧知识库在第一次被使用时自动补齐，不需要批量迁移。这是典型的“渐进式改造”策略。

### 7.4 为什么 `IndexerService` 不支持动态切换 Collection

因为 `IndexerService` 在创建时绑定了 Collection schema（字段、维度、索引）。Milvus 的 Collection 是不可变的，不能动态改 schema。

如果要切换 Collection，就必须创建新的 `IndexerService`。所以 `NewIndexerServiceForCollection` 每次都 new 一个新实例。

### 7.5 为什么多知识库检索要按 Collection 分组

如果不同知识库绑定了不同 Collection，就不能只调一次全局检索器。必须按 Collection 分组，分别检索，再合并。

合并时按 `rerank_score` 或 `score` 重新排序，保证最相关的结果排在前面，不管它来自哪个 Collection。

### 7.6 为什么 `milvusctl` 的默认 Collection 是 `feishu_docs_20251126`

这是历史遗留。早期项目从飞书文档导入开始，用了一个带日期的 Collection 名。后来支持了配置文件加载，但默认值还保留着。

实际使用时应该通过 `config.yaml` 或环境变量指定正确的 Collection，不应该依赖这个默认值。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

### 8.1 让 AI 先读懂当前实现

```text
请你先阅读当前项目里的 Milvus Collection 解析、知识库绑定、IndexerService 创建相关代码。

重点文件包括但不限于：
1. backend/internal/milvus/init.go（InitMilvusManager、newDefaultChunkingStrategy）
2. backend/internal/milvus/collection_resolver.go
3. backend/internal/milvus/kb_collection_binding.go
4. backend/api/handler/kb/knowledge_base_binding.go
5. backend/internal/milvus/storage/indexer.go
6. backend/internal/config/config.go（MilvusConfig、EmbeddingConfig）
7. backend/internal/milvus/cmd/milvusctl/main.go

请先不要改代码。
请输出：
1. 服务启动时 Collection 是如何解析的。
2. 维度探测在什么情况下会触发 Collection 名切换。
3. 知识库的 vector_collection 是如何懒分配的。
4. 多知识库检索时如何按 Collection 分组。
5. IndexerService 的 schema 有哪些字段，维度从哪里来。
6. 你认为最容易配错的地方。
```

### 8.2 让 AI 为新场景设计 Collection 策略

```text
我想在当前项目中为某个场景（比如：多租户隔离 / 按数据源分 Collection / 按文档类型分 Collection）设计 Collection 策略。

请先基于现有 collection_resolver.go 和 kb_collection_binding.go 设计改动方案，不要直接写代码。

要求：
1. 不破坏现有维度探测和知识库绑定逻辑。
2. 必须说明 Collection 名的生成规则。
3. 必须说明入库时如何路由到正确的 Collection。
4. 必须说明检索时如何跨 Collection 搜索。
5. 必须说明删除时如何清理 Collection。
6. 输出需要修改的文件、关键函数、测试点、回滚方案。
```

### 8.3 让 AI 审查 Collection 配置是否安全

```text
请审查当前项目的 Milvus Collection 配置是否存在以下风险：

1. 维度不匹配时是否会自动切换 Collection，还是直接报错。
2. 知识库的 vector_collection 为空时是否会正确回退到全局 Collection。
3. 多知识库检索时是否正确按 Collection 分组。
4. 删除知识库时是否安全清理 Collection（不会误删共享 Collection）。
5. IndexerService 的 schema 是否和已有 Collection 一致。
6. milvusctl 的默认配置是否可能导致数据写错 Collection。

请按“风险点、当前代码是否已处理、建议补充测试”三列输出。
```

### 8.4 让 AI 补测试

```text
请为当前项目的 Collection 解析链路补充测试。

要求覆盖：
1. buildDimensionScopedCollectionName 生成正确格式。
2. buildDimensionScopedCollectionName 超长时正确截断。
3. sanitizeCollectionName 正确替换特殊字符。
4. resolveCollectionNameForDimension 在维度匹配时返回原 Collection。
5. resolveCollectionNameForDimension 在维度不匹配时返回维度隔离 Collection。
6. DefaultKnowledgeBaseCollectionName 生成 kb_{id}_docs。
7. ensureKnowledgeBaseCollectionAssigned 在已有 Collection 时不重复写库。

请先列测试清单，再说明每个测试应该放在哪个 package。
```

## 9. 如何检查 AI 写得对不对

以后让 AI 改这块功能，可以按下面清单审查。

| 检查项 | 为什么重要 |
|---|---|
| 是否保留维度探测逻辑 | 防止配置维度和模型真实维度不一致 |
| 维度不匹配时是否自动切换 Collection | 防止写入失败或向量空间混乱 |
| Collection 名是否经过 sanitize | 防止特殊字符导致 Milvus 拒绝创建 |
| Collection 名是否超过 255 字符 | Milvus 限制 |
| 知识库绑定是否用懒分配 | 兼容旧知识库，不需要批量迁移 |
| 入库时是否用知识库的 vector_collection | 防止数据写错 Collection |
| 检索时是否按 Collection 分组 | 防止搜错 Collection |
| 删除知识库时是否检查 Collection 是否共享 | 防止误删其他知识库的向量 |
| IndexerService schema 是否和已有 Collection 一致 | 防止写入失败 |
| 多知识库检索合并后是否重新排序 | 保证最相关结果排前面 |
| 是否有维度探测和 Collection 名生成的测试 | 防止回归 |

## 10. 常见问题和排障方法

### 10.1 有数据但检索不到

这是最常见的问题。症状：文档已经入库，但检索返回空结果。

可能原因：

1. **写错 Collection**：入库写了 `kb_5_docs`，检索查的是全局 `documents`。
2. **维度不匹配**：入库用 2048 维模型，检索换了 2560 维模型，向量空间不一致。
3. **metadata 过滤条件错误**：`expr` 里的 `kb_id` 和实际写入的不一致。
4. **Collection 还没 Flush**：刚写入的数据还没落盘，Milvus 搜索不到。

排查方法：

1. 检查入库和检索用的是不是同一个 Collection。
2. 用 `milvusctl -cmd retrieve -query "测试"` 直接检索，看是否能命中。
3. 检查 chunk 的 `MetaData["kb_id"]` 是否正确。
4. 检查 `IndexerService.Store` 是否调用了 `Flush`。
5. 用 Milvus Attu 或命令行检查 Collection 里的数据量。

### 10.2 启动报维度相关错误

症状：服务启动时报 `embedding dimension mismatch` 或 `collection already exists with dim=X`。

可能原因：

1. `Embedding.Dimensions` 配置和模型真实输出不一致。
2. 换了 embedding 模型但没改配置。
3. 维度隔离的 Collection 名已存在但维度不对。

排查方法：

1. 看启动日志里的 `[Milvus] embedding dimension updated from config value X to runtime value Y`。
2. 看启动日志里的 `[Milvus] collection X uses dim=Y but model Z outputs dim=W, switching runtime collection to ...`。
3. 用 `milvusctl -cmd embed -text "test"` 看模型真实维度。
4. 检查 Milvus 里已有 Collection 的 vector 字段维度。

### 10.3 删除知识库后向量数据残留

症状：删除知识库后，检索还能搜到该知识库的内容。

可能原因：

1. 删除时没有 `DropCollection`，只删了业务记录。
2. 多个知识库共享一个 Collection，`DropCollection` 被跳过。
3. `vector_collection` 为空，回退到全局 Collection，不敢 Drop。

排查方法：

1. 检查 `DeleteKnowledgeBase` 是否执行了 `DropCollection`。
2. 检查知识库的 `vector_collection` 是否非空。
3. 检查 Collection 是否被多个知识库共享（看 `kb_knowledge_base` 表里有多少条记录用同一个 Collection）。
4. 用 Milvus Attu 检查 Collection 是否还存在。

### 10.4 多知识库检索结果不正确

症状：检索多个知识库时，结果数量不对或排序异常。

可能原因：

1. 没有按 Collection 分组，只查了一个 Collection。
2. 合并结果时没有重新排序。
3. `kbRetrieveTarget` 的 `KBIDs` 没有正确传递。

排查方法：

1. 检查 `buildKnowledgeBaseRetrieveTargets` 是否返回了多个 target。
2. 检查 `mergeKnowledgeBaseSearchResults` 是否调用了 `sortRetrieveDocsByDisplayScore`。
3. 检查 `searchKnowledgeBaseTarget` 的 `expr` 是否正确按 `kb_id` 过滤。
4. 看 trace 里的 `CollectionVersion` 是否是 `multi:...` 格式。

### 10.5 milvusctl 连不上 Milvus

症状：`milvusctl` 命令报连接错误。

可能原因：

1. `config.yaml` 里 Milvus 地址配错。
2. 环境变量 `MILVUS_ADDRESS` 没设置。
3. Milvus 服务没启动。

排查方法：

1. 检查 `config.yaml` 里的 `Milvus.Address`。
2. 检查环境变量 `MILVUS_ADDRESS`。
3. 用 `milvusctl -cmd health` 测试连接。
4. 确认 Milvus 服务已启动且端口可达。

### 10.6 Collection 名包含特殊字符导致创建失败

症状：Milvus 报 Collection 名非法。

可能原因：

1. 知识库名包含中文或特殊字符，直接用做 Collection 名。
2. `buildDimensionScopedCollectionName` 的 `sanitizeCollectionName` 没生效。

排查方法：

1. 检查 `vector_collection` 的值是否只包含字母、数字、下划线。
2. 检查 `sanitizeCollectionName` 是否被调用。
3. 检查 `nonAlphaNumericPattern` 正则是否正确。

## 11. 本节总结和练习

这一节真正要记住的是三句话：

1. Collection 是 Milvus 的顶层存储单元，本项目通过维度探测和维度隔离的 Collection 名，保证不同 embedding 模型的向量不会混在一起。
2. 知识库和 Collection 的绑定是企业管理的关键：每个知识库可以有自己的 `vector_collection`，通过懒分配渐进落地，入库和检索都按绑定关系路由到正确的 Collection。
3. "有数据但检索不到"最常见的原因是写错 Collection、维度不匹配、或 metadata 过滤条件错误。排查时先确认入库和检索用的是同一个 Collection。

练习题：

1. 用自己的话解释 `probeEmbeddingDimension` 做了什么，为什么不能只信任配置里的 `Dimensions`。
2. 画出从服务启动到 `IndexerService` 就绪的完整链路，标出维度探测和 Collection 名切换发生的位置。
3. 找到 `backend/internal/milvus/collection_resolver.go` 里的 `resolveCollectionNameForDimension`，解释维度匹配和维度不匹配时分别返回什么。
4. 找到 `backend/api/handler/kb/knowledge_base_binding.go` 里的 `ensureKnowledgeBaseCollectionAssigned`，解释懒分配的流程。
5. 找到 `backend/internal/milvus/storage/indexer.go` 里的 `NewIndexerServiceWithDimension`，列出 Collection schema 的四个字段及其类型。
6. 让 AI 根据第 8.2 节提示词为本项目设计一种新的 Collection 策略（比如按租户分 Collection），然后你自己检查 AI 是否正确处理了维度探测、懒分配、跨 Collection 检索、删除清理这四个点。
