# 01-03 文档切块、Overlap 与元数据：项目功能精读

这一节不讲“什么叫切块”这种泛泛的概念。我们的目标是：**读懂当前项目里 `chunking`、`chunkmeta`、`document_metadata.go` 这几段代码为什么这样写**。

很多同学第一次看这块代码会有一堆疑问：

- 为什么切个块要搞 `markdown`、`table-aware`、`ocr-aware`、`structure-aware` 四种策略？
- 为什么每个 chunk 的 `MetaData` 里要塞 `parent_id`、`child_start_offset`、`hierarchy_path` 这么多字段？
- `Overlap` 到底在哪里生效？为什么新的 `chunking` 包里看不到 overlap 参数？
- 为什么 `DocumentMetadata` 要带 `tenant_id`、`kb_id`、`document_id`？切个块和权限有什么关系？
- 为什么切完块还要 `finalizeChunks` 再补一轮元数据？

这一节就围绕这些问题展开。读完以后，你应该能把本项目“从一份归一化文档到一批带完整元数据的 chunk”的真实链路讲出来。

> **DDD 重构导航**：先读 `backend/internal/contexts/document/application/ingest_service.go`，再读 `backend/internal/contexts/document/domain/chunk.go`、`metadata.go`，最后沿 `backend/internal/contexts/document/infrastructure/chunking_adapter.go` 与 `indexer_adapter.go` 下钻到仍真实执行的 `backend/internal/milvus/chunking/*`、`chunkmeta/*` 和 `storage/indexer.go`。

```mermaid
flowchart LR
  A["消费命令"] --> B["IngestDocumentService"] --> C["Document 领域契约"] --> D["ChunkingAdapter"] --> E["milvus/chunking"]
  B --> F["IndexerAdapter"] --> G["milvus/storage/indexer"]
```

## 1. 学完这一节你应该能看懂什么

学完这一节，你应该能看懂以下项目内容：

| 能力 | 对应项目文件 |
|---|---|
| 切块策略接口长什么样 | `backend/internal/milvus/chunking/strategy.go` |
| 四种策略如何路由 | `backend/internal/milvus/chunking/router.go` |
| 路由如何组装并注入到 Manager | `backend/internal/milvus/init.go` |
| Markdown 按标题章节切块 | `backend/internal/milvus/chunking/markdown_strategy.go` |
| 表格单独切块 | `backend/internal/milvus/chunking/table_strategy.go` |
| OCR 文档按置信度标注弱证据 | `backend/internal/milvus/chunking/ocr_strategy.go` |
| 结构化文档按 block 窗口聚合 | `backend/internal/milvus/chunking/structure_strategy.go` |
| 父子元数据如何补齐 | `backend/internal/milvus/chunking/helpers.go` |
| 切块策略版本与默认值 | `backend/internal/milvus/chunkmeta/chunkmeta.go` |
| Embedding 内容如何准备 | `backend/internal/milvus/chunkmeta/contextual.go` |
| 文档元数据结构 | `backend/internal/milvus/document_metadata.go` |
| chunk 溯源信息标注 | `backend/internal/documentparser/provenance.go` |
| Overlap 在旧 splitter 路径里如何生效 | `backend/internal/milvus/splitter/markdown.go` |
| 入库时切块与元数据如何串起来 | `backend/internal/milvus/importer.go` |
| 多格式文档清洗与切分需求基线 | `docs/开发文档-多格式文档清洗开发文档/00-wubo分支-富文档解析与切分链路-反推需求文档.md` |

这一节的学习目标不是背文件名，而是看懂一条完整链路：

```text
归一化文档 NormalizedDocument
  -> StrategyRouter 按文档特征路由
  -> 具体策略（markdown / table-aware / ocr-aware / structure-aware）切出 chunks
  -> finalizeChunks 补齐父子元数据
  -> AnnotateChunksWithProvenance 补溯源信息
  -> PrepareChunksForIndexing 准备 embedding 内容
  -> 写入 Milvus
```

## 2. 先用业务场景讲清楚它为什么存在

假设知识运营上传了一份 PDF：**《云服务计费说明》**。这份文档里有：

- 大段说明文字（按章节组织）
- 一张计费公式表格（单价 × 时长 × 折扣）
- 几页扫描件（OCR 识别出来的文字，置信度参差不齐）

如果系统只会一种切法——按固定字数硬切，会出现什么问题？

```text
问题 1：表格被从中间切断
chunk A: | 项目 | 单价 |
chunk B: | CPU | 0.5 元/小时 |
检索时用户问“CPU 单价多少”，chunk A 只有表头，chunk B 只有数据行，单独都无法回答。

问题 2：OCR 低置信度文字和正常文字混在一起
用户问“退款规则”，系统召回了一段 OCR 识别成乱码的内容，回答变成“退K款规R则见附件”。
没有任何标记告诉检索侧“这段话不可信”。

问题 3：章节边界被忽略
“计费公式”这一节被切成三个 chunk，但没有一个 chunk 带着章节标题。
向量模型只看到“0.5 × 24 × 0.8 = 9.6”，完全不知道这是在算什么。

问题 4：权限无法追溯
检索回来的 chunk 不知道它属于哪个租户、哪个知识库、哪份文档。
A 租户的用户可能看到 B 租户的计费数据。
```

本项目的 `chunking` 包就是为了解决这些问题而存在的。它不是“把文本切成段”这么简单，而是：

1. **按文档特征路由到不同切法**：有表格走表格策略，OCR 文档走 OCR 策略，结构化文档走结构化策略，普通 Markdown 走标题策略。
2. **给每个 chunk 打满元数据**：章节标题、层级路径、页码、表格 ID、OCR 置信度、父子关系、租户/知识库/文档 ID。
3. **为检索侧留好钩子**：父子元数据让检索时可以回填更完整的上下文；弱证据标记让检索侧可以降权或过滤。

## 3. 先补齐必须懂的基础概念

这一节先把后面会出现的词讲清楚。不要急着看代码，否则会被字段名绕住。

### 3.1 Chunk 是什么

chunk 是文档切分后的片段。

一篇文档可能有几千字，不能直接整篇塞给模型检索和回答。所以系统会先把文档切成一段一段，每段就是一个 chunk。

比如一篇计费文档可以被切成：

```text
chunk 1: 计费概述（第一章）
chunk 2: 计费公式（第二章正文）
chunk 3: 计费公式表格（第二章的表格）
chunk 4: 退款规则（第三章）
```

本项目后续入库时，不是“一篇文档生成一个向量”，而是“每个 chunk 生成一个向量”。

### 3.2 Overlap 是什么

Overlap 是重叠区。

按固定大小切文档时，如果硬切，可能会把一句话从中间断开：

```text
chunk A: goroutine 泄漏通常和 channel
chunk B: 阻塞、context 没有取消有关
```

chunk A 和 chunk B 单独看都不完整。Overlap 的做法是：切完 chunk A 后，往回退几个字/几句，让 chunk B 的开头和 chunk A 的结尾有一部分重叠：

```text
chunk A: goroutine 泄漏通常和 channel 阻塞
chunk B: channel 阻塞、context 没有取消有关
```

这样即使切分边界不理想，每个 chunk 也能保留一定上下文完整性。

本项目的 Overlap 配置在 `DocumentSplitter.OverlapSize`，它作用于旧的 `splitter` 路径（递归切分器）。新的 `chunking` 路径更强调按结构切分（标题、表格、block），不依赖 overlap 来保证完整性。

### 3.3 NormalizedDocument 是什么

NormalizedDocument（归一化文档）是本项目统一文档模型。

不管原始文件是 PDF、Word、HTML 还是 Markdown，经过解析和归一化后，都会变成同一个结构：

```text
ContentMarkdown：正文（Markdown 格式）
Blocks：结构化块（段落、标题、表格单元格等，带页码和置信度）
Tables：表格列表（带 ID、span、行列、质量）
Quality：解析质量（状态、分数、告警）
Source：来源信息（文件名、类型、页数）
Extractor：解析器信息（provider、version）
```

定义在 `backend/internal/documentparser/types.go`。

切块策略的输入不是原始文件，而是这份归一化文档。这意味着切块阶段**只面对一份稳定正文**，不需要关心文件格式差异。

### 3.4 Block 是什么

Block 是归一化文档里的结构化块。

一个 Block 大致对应文档里的一个语义单元：一个段落、一个标题、一个表格单元格、一个列表项。每个 Block 带：

| 字段 | 含义 |
|---|---|
| `ID` | 块的唯一标识 |
| `Type` | 块类型（paragraph、heading、table_cell 等） |
| `Page` | 所在页码 |
| `MarkdownStart` | 在正文 Markdown 里的起始字节偏移 |
| `MarkdownEnd` | 在正文 Markdown 里的结束字节偏移 |
| `Confidence` | OCR 置信度（0-1，非 OCR 文档为 0） |

`MarkdownStart` 和 `MarkdownEnd` 非常关键。它们让切块策略知道“这个 block 对应正文里的哪一段文字”，从而可以按 block 窗口聚合切分，而不是按字数硬切。

### 3.5 父子关系（Parent-Child）是什么

父子关系是本项目 Phase3 引入的切块协议。

简单说：

- **子块（child）**：实际送去向量化和检索的小 chunk。
- **父块（parent）**：子块所属的更大语义单元（比如一个标题章节、一张表格、一段连续段落）。

为什么要区分？

检索时用子块（小而精准，向量匹配度高），但回答时用父块（大而完整，包含上下文信息）。

举个例子：

```text
父块（整个“计费公式”章节）：
  ## 计费公式
  计费公式为：单价 × 时长 × 折扣
  | 项目 | 单价 |
  | CPU | 0.5 |

子块 1：计费公式为：单价 × 时长 × 折扣
子块 2：| 项目 | 单价 | CPU | 0.5 |
```

用户问“计费公式是什么”，向量检索命中子块 1。但子块 1 太短，回答时可以回填父块，把表格也带上。

本项目的父子元数据版本是 `phase3-parent-child-v1`，定义在 `backend/internal/milvus/chunking/helpers.go`。

### 3.6 chunking_route、chunking_strategy、chunking_unit 是什么

这三个字段都写在 chunk 的 `MetaData` 里，但含义不同：

| 字段 | 含义 | 示例值 |
|---|---|---|
| `chunking_route` | 路由器最终选择了哪条策略路径 | `table-aware` |
| `chunking_strategy` | 这个 chunk 实际是用什么策略切出来的 | `markdown`、`table-aware`、`structure-aware`、`ocr-aware` |
| `chunking_unit` | 切分单元，更细粒度地说明这一块是怎么来的 | `markdown_heading_section`、`table`、`block_window`、`formula` |

为什么三个都要？

因为一个 chunk 可能经过策略委托。比如 `TableAwareStrategy` 会先委托 `StructureAwareStrategy` 生成基础 chunk，再为每张表格生成专门 chunk。基础 chunk 的 `chunking_strategy` 是 `structure-aware`，表格 chunk 的 `chunking_strategy` 是 `table-aware`，但它们的 `chunking_route` 都是 `table-aware`。

### 3.7 weak_evidence 是什么

weak_evidence（弱证据）是 OCR 文档专用的标记。

OCR 识别出来的文字有置信度（confidence）。如果一段文字的平均置信度低于阈值（默认 0.8），系统会给这个 chunk 打上：

```text
weak_evidence: true
weak_evidence_reason: low_ocr_confidence
```

检索侧看到这个标记，可以决定是否降权、过滤，或者在回答里提示“此内容来自扫描件，可能不准确”。

### 3.8 kb_scope、tenant_id、kb_id、document_id 是什么

这四个字段是权限和隔离边界。

| 字段 | 人话解释 |
|---|---|
| `tenant_id` | 哪个租户，可以理解成哪家公司或哪个业务空间 |
| `kb_id` | 属于哪个知识库 |
| `document_id` | 属于哪份文档 |
| `kb_scope` | 知识库范围，目前默认 `global` |
| `operator_admin_id` | 谁操作上传的 |

切个块为什么要带这些？

因为 chunk 写进 Milvus 后，检索时必须能按 `tenant_id` 和 `kb_id` 过滤。否则 A 租户的用户会检索到 B 租户的文档 chunk，这是严重越权。

这些字段定义在 `backend/internal/milvus/document_metadata.go` 的 `DocumentMetadata` 结构里。

## 4. 本项目真实功能链路总览

现在把概念放回项目。

本项目里和切块相关的链路有两条：一条是旧的 `splitter` 路径，一条是新的 `chunking` 路径。

### 4.1 两条切块路径的关系

```mermaid
flowchart TD
  A[归一化文档 NormalizedDocument] --> B{走哪条切块路径?}
  B -->|MarkdownImporter 旧入口| C[splitter.SplitMarkdownDocument]
  C --> C1[recursive splitter 按 OverlapSize 切分]
  C1 --> C2[annotateSplitChunks 补父子元数据]
  C2 --> C3[PrepareChunksForIndexing]
  C3 --> Z[写入 Milvus]
  B -->|ChunkingStrategy 新入口| D[StrategyRouter 路由]
  D --> D1{按文档特征匹配}
  D1 -->|有表格| D2[TableAwareStrategy]
  D1 -->|PDF 且 OCR| D3[OCRAwareStrategy]
  D1 -->|docx/pdf/html 有 blocks| D4[StructureAwareStrategy]
  D1 -->|兜底| D5[MarkdownStrategy]
  D2 --> D6[finalizeChunks 补父子元数据]
  D3 --> D6
  D4 --> D6
  D5 --> D6
  D6 --> D7[AnnotateChunksWithProvenance 补溯源]
  D7 --> C3
```

旧的 `splitter` 路径主要服务于 `MarkdownImporter`（本地 Markdown 文件导入），依赖 `recursive.Config` 里的 `ChunkSize` 和 `OverlapSize`。

新的 `chunking` 路径是 wubo 分支引入的富文档切分链路，服务于多格式文档（PDF/Word/HTML）的入库。它不依赖 overlap，而是按文档结构（标题、表格、block）切分。

两条路径最终都会经过 `PrepareChunksForIndexing` 准备 embedding 内容，然后写入 Milvus。

### 4.2 链路 A：新的 chunking 路由如何工作

入口在 `backend/internal/milvus/init.go` 的 `newDefaultChunkingStrategy`：

```text
newDefaultChunkingStrategy
-> 创建 markdownStrategy（默认/兜底）
-> 创建 structureStrategy（fallback = markdownStrategy）
-> 创建 ocrStrategy（delegate = structureStrategy）
-> 创建 tableStrategy（delegate = structureStrategy）
-> 组装 StrategyRouter：
     routes = [table-aware, ocr-aware, structure-aware]
     default = markdownStrategy
```

路由顺序是 **table-aware → ocr-aware → structure-aware → markdown（兜底）**。命中第一个就返回，不再继续匹配。

路由匹配逻辑在 `backend/internal/milvus/chunking/router.go`：

| 匹配函数 | 命中条件 |
|---|---|
| `MatchHasTables` | `len(doc.Tables) > 0` |
| `MatchOCRAware` | PDF 且 quality.warnings 含 `ocr`，或 blocks 含 confidence > 0 |
| `MatchHasStructure` | blocks 非空且文件类型为 docx/pdf/html/htm |

### 4.3 链路 B：切块后的元数据补齐

每个策略切完 chunk 后，都会调用 `finalizeChunks` 补齐父子元数据：

```text
finalizeChunks
-> 遍历每个 chunk
-> 合并 BaseMeta（租户、知识库、文档 ID 等基础信息）
-> 解析 child span（child_start_offset / child_end_offset）
-> 生成 chunk_id / child_id
-> 解析 parent context（章节标题、层级路径、父块 span）
-> 写入 parent_id / parent_start_offset / parent_end_offset
-> 写入 parent_build_strategy / parent_build_version
-> 写入 section_title / hierarchy_path
```

如果策略是 `MarkdownStrategy`，还会先调用 `AnnotateChunksWithProvenance` 补溯源信息（block_ids、page_start/end、ocr_confidence、table_ids）。

### 4.4 链路 C：准备 embedding 内容

切块完成后，`PrepareChunksForIndexing` 会为每个 chunk 准备真正送去 embedding 的文本：

```text
PrepareChunksForIndexing
-> BuildEmbeddingContent
   -> 如果开启 contextual embedding：
        拼接 [Document]: 标题 + [Section]: 章节 + [Chunk]: 正文
   -> 如果未开启：
        直接用原始 chunk 内容
-> 写入 embedding_content / embedding_content_hash
-> 写入 context_prefix / context_prefix_hash
-> 写入 embedding_build_strategy / context_version
```

这一步决定了“向量模型实际看到的是什么文本”。如果不做这步，向量模型只看到孤立的 chunk 正文，不知道它属于哪份文档、哪个章节。

## 5. 本项目核心代码精读

下面开始精读几个最关键的代码点。每段都按同一个节奏讲：它在哪、输入是什么、输出是什么、为什么这样写。

### 5.1 `Strategy` 接口：切块策略的统一契约

文件：`backend/internal/milvus/chunking/strategy.go`

```go
// Request 是所有切块策略的统一输入，包含切分所需的全部上下文。
type Request struct {
	// Document 是归一化文档，包含 ContentMarkdown（正文）、Blocks（结构化块）、Tables（表格）、Quality（解析质量）等。
	// 不管原始文件是 PDF、Word 还是 HTML，解析后都会变成这个统一结构，切块策略只面对这一份稳定正文。
	Document *documentparser.NormalizedDocument

	// BaseMeta 是基础元数据（租户 ID、知识库 ID、文档 ID 等），会透传到每个切出来的 chunk。
	// 这一步保证了权限信息在切块阶段不丢失，后续检索时可以按 tenant_id / kb_id 过滤。
	BaseMeta map[string]interface{}

	// NormalizedPath 是 sidecar 文件路径（*.normalized.json），用于排障时还原解析过程。
	// chunk 里会带上这个路径，出问题时可以追溯到具体的归一化文档。
	NormalizedPath string
}

// Strategy 是所有切块策略的统一接口。
// 不管是 Markdown 按标题切、表格单独切、OCR 按置信度切，还是结构化按 block 窗口切，
// 对外都只暴露这一个方法。路由器（StrategyRouter）拿这个接口调度不同策略。
type Strategy interface {
	// Split 接收归一化文档和基础元数据，返回切好的 chunks 列表。
	// ctx 用于超时和取消控制；req 包含文档、元数据、sidecar 路径。
	// 返回的 []*schema.Document 就是切好的片段，每个片段带自己的 MetaData。
	Split(ctx context.Context, req Request) ([]*schema.Document, error)
}
```

输入是 `Request`，包含三样东西：

1. `Document`：归一化文档（正文、blocks、tables、quality）。
2. `BaseMeta`：基础元数据（租户、知识库、文档 ID 等，会透传到每个 chunk）。
3. `NormalizedPath`：sidecar 文件路径，用于排障时还原解析过程。

输出是 `[]*schema.Document`，也就是切好的 chunks。

为什么定义统一接口？

因为路由器需要把不同策略当成同一个东西来调度。不管是 markdown、table、ocr 还是 structure，对外都是 `Strategy.Split`。

### 5.2 `StrategyRouter`：按文档特征路由

文件：`backend/internal/milvus/chunking/router.go`

```go
// Split 是路由器的核心方法：按顺序匹配 routes，命中第一个就用对应策略切块，全不命中就走兜底策略。
func (r *StrategyRouter) Split(ctx context.Context, req Request) ([]*schema.Document, error) {
	// 防御性检查：路由器本身或兜底策略没初始化，直接报错，避免空指针。
	if r == nil || r.defaultStrategy == nil {
		return nil, fmt.Errorf("chunking strategy router has no default strategy")
	}

	// 按顺序遍历路由表。路由顺序在 init.go 里组装：table-aware → ocr-aware → structure-aware。
	// 越特殊的特征越靠前，确保表格和 OCR 文档不会被通用策略抢先命中。
	for _, route := range r.routes {
		// 跳过未配置策略或匹配函数的路由，以及匹配函数返回 false 的路由。
		// Match 函数（如 MatchHasTables）检查文档特征，决定这条路由是否命中。
		if route.Strategy == nil || route.Match == nil || !route.Match(req.Document) {
			continue
		}
		// 命中后调用对应策略的 Split 方法进行切块。
		chunks, err := route.Strategy.Split(ctx, req)
		if err != nil {
			return nil, err
		}
		// 给每个 chunk 打上 chunking_route 标记，记录"路由器选了哪条路径"。
		// 这个标记由路由器统一写入，策略自己不写，保证一致性。
		tagChunkingRoute(chunks, firstNonEmpty(route.Name, StrategyMarkdown))
		return chunks, nil
	}

	// 所有路由都没命中，走兜底策略（MarkdownStrategy）。
	// 兜底策略按 Markdown 标题切分，如果没标题就回退到递归切分。
	chunks, err := r.defaultStrategy.Split(ctx, req)
	if err != nil {
		return nil, err
	}
	// 兜底路径的 chunking_route 统一标记为 markdown。
	tagChunkingRoute(chunks, StrategyMarkdown)
	return chunks, nil
}
```

这段代码的逻辑是：

1. 按顺序遍历 `routes`（table-aware → ocr-aware → structure-aware）。
2. 第一个 `Match` 返回 `true` 的策略胜出，切完直接返回。
3. 如果都不命中，走 `defaultStrategy`（markdown）。
4. 不管走哪条，最后都调用 `tagChunkingRoute` 给每个 chunk 打上 `chunking_route`。

为什么路由顺序是 table → ocr → structure → markdown？

因为越特殊的特征越优先：

- 表格是最显眼的结构特征，有表格就应该单独处理。
- OCR 文档有置信度问题，需要弱证据标注。
- 结构化文档（docx/pdf/html）有 blocks，可以按 block 窗口聚合。
- Markdown 是最通用的兜底。

如果反过来，把 markdown 放前面，所有文档都会走标题切分，表格和 OCR 特征就被忽略了。

### 5.3 `MarkdownStrategy`：按标题章节切块

文件：`backend/internal/milvus/chunking/markdown_strategy.go`

核心流程：

```go
// Split 是 Markdown 策略的入口方法。它有两条切分路径：优先按标题切，没标题才回退到递归切。
func (s *MarkdownStrategy) Split(ctx context.Context, req Request) ([]*schema.Document, error) {
	// 防御性检查：策略本身或底层 splitter 没初始化就报错。
	if s == nil || s.splitter == nil {
		return nil, fmt.Errorf("markdown chunking strategy is not initialized")
	}
	// 归一化文档不能为空。
	if req.Document == nil {
		return nil, fmt.Errorf("normalized document is nil")
	}
	// 正文 Markdown 不能是空白，否则没法切。
	if strings.TrimSpace(req.Document.ContentMarkdown) == "" {
		return nil, fmt.Errorf("normalized markdown content is empty")
	}

	// 路径 1（优先）：按标题结构切分。
	// splitMarkdownByHeadingStructure 会用 goldmark 解析 AST，提取所有标题节点，
	// 按标题层级构建章节，每个章节如果超过 1000 字节再按字节限制二次切分。
	// 返回 ok=true 表示文档有标题且切分成功，直接返回结果。
	if chunks, ok := splitMarkdownByHeadingStructure(req); ok {
		return chunks, nil
	}

	// 路径 2（回退）：文档没有标题，用旧的递归 splitter 切分（有 overlap）。
	// 先把正文包装成 schema.Document，带上 BaseMeta 的副本。
	doc := &schema.Document{
		Content:  req.Document.ContentMarkdown,
		MetaData: cloneMetadata(req.BaseMeta),
	}
	// 调用底层递归切分器，按分隔符和 ChunkSize/OverlapSize 切分。
	chunks, err := s.splitter.SplitMarkdownDocument(ctx, doc)
	if err != nil {
		return nil, err
	}
	// 为每个 chunk 补溯源信息：block_ids、page_start/end、ocr_confidence、table_ids。
	// 这些信息让检索侧知道 chunk 来自哪些 block、哪些页、哪些表格。
	documentparser.AnnotateChunksWithProvenance(chunks, req.Document, req.NormalizedPath)
	// 给每个 chunk 打上策略标记：chunking_strategy=markdown，chunking_unit=markdown_recursive。
	// markdown_recursive 表示走了递归切分路径（区别于 markdown_heading_section）。
	for _, chunk := range chunks {
		if chunk == nil {
			continue
		}
		if chunk.MetaData == nil {
			chunk.MetaData = map[string]interface{}{}
		}
		chunk.MetaData["chunking_strategy"] = StrategyMarkdown
		chunk.MetaData["chunking_unit"] = "markdown_recursive"
	}
	// 统一补齐父子元数据（parent_id、child_start_offset、parent_build_version 等）。
	// 所有策略切完后都要调这一步，保证元数据格式一致。
	finalizeChunks(req, chunks)
	return chunks, nil
}
```

这段代码有两条路径：

**路径 1：按标题切分（优先）**

如果文档有 Markdown 标题（`#`、`##` 等），调用 `splitMarkdownByHeadingStructure`：

- 用 goldmark 解析 AST，提取所有标题节点。
- 按标题层级构建章节（`markdownHeadingSection`），每个章节带 `start`、`end`、`level`、`title`、`hierarchy`。
- 每个章节如果超过 `defaultStructuredChunkBytes`（1000 字节），再按字节限制切分段。
- 每个 chunk 带上 `section_title`、`hierarchy_path`、`heading_level`。

**路径 2：回退到递归切分**

如果文档没有标题，回退到 `s.splitter.SplitMarkdownDocument`，也就是旧的 `splitter` 路径（递归 splitter，有 overlap）。

为什么要两条路径？

因为标题切分能保留章节语义，但只对有标题的文档有效。无标题文档只能按递归分隔符切分。

注意一个特殊规则：

```go
// markdownChunkingUnit 根据章节标题决定 chunking_unit 的值。
// 这是一个业务特化规则：如果标题包含"计费公式"，标记为 formula，
// 检索侧可以对计费公式类 chunk 做特殊处理（比如精确匹配优先、偏好计费证据）。
// 其他标题统一标记为 markdown_heading_section。
func markdownChunkingUnit(title string) string {
	if strings.Contains(title, "计费公式") {
		return "formula"
	}
	return "markdown_heading_section"
}
```

如果章节标题包含"计费公式"，`chunking_unit` 会标记为 `formula`。这是一个业务特化规则，让检索侧可以对计费公式类 chunk 做特殊处理。

### 5.4 `TableAwareStrategy`：表格单独切块

文件：`backend/internal/milvus/chunking/table_strategy.go`

这个策略是"委托 + 增强"模式：先委托 `StructureAwareStrategy` 生成基础 chunk（正文部分），再遍历 `doc.Tables` 为每张表生成专门的 chunk。

```go
// Split 是表格感知策略的入口。它先委托底层策略切出正文 chunk，再为每张表生成专门 chunk。
func (s *TableAwareStrategy) Split(ctx context.Context, req Request) ([]*schema.Document, error) {
	// 防御性检查：策略本身或委托策略没初始化就报错。
	if s == nil || s.delegate == nil {
		return nil, fmt.Errorf("table-aware strategy delegate is not initialized")
	}
	if req.Document == nil {
		return nil, fmt.Errorf("normalized document is nil")
	}

	// 第一步：委托底层策略（通常是 StructureAwareStrategy）切出正文 chunk。
	// 这些 chunk 的 chunking_strategy 是 structure-aware，不是 table-aware。
	chunks, err := s.delegate.Split(ctx, req)
	if err != nil {
		return nil, err
	}

	// 第二步：遍历归一化文档里的每张表格，为每张表生成一个专门的 chunk。
	// 这样表格不会被按字数硬切断裂，检索时能整张召回。
	for _, table := range req.Document.Tables {
		// 跳过无效 span 且没有行数据的表格（脏数据保护）。
		if !validSpan(req.Document.ContentMarkdown, table.MarkdownStart, table.MarkdownEnd) && len(table.Rows) == 0 {
			continue
		}
		// buildTableRetrievalContent 构建表格 chunk 的检索内容：
		// "Table {ID}" + 表格 Markdown + 行数据渲染（列名: 值 格式）。
		// 行数据渲染保证即使 Markdown 被截断，列名和值的对应关系仍然保留。
		content := buildTableRetrievalContent(req.Document.ContentMarkdown, table)
		if strings.TrimSpace(content) == "" {
			continue
		}

		// 构建表格 chunk 的元数据。
		meta := cloneMetadata(req.BaseMeta)
		meta["chunking_strategy"] = StrategyTableAware // 标记为 table-aware 策略
		meta["chunking_unit"] = "table"                // 切分单元是整张表
		meta["normalized_path"] = req.NormalizedPath   // sidecar 文件路径，用于排障
		meta["table_ids"] = []string{table.ID}         // 表格 ID，检索侧可以按表过滤
		meta["child_start_offset"] = table.MarkdownStart // 子块（表格）在正文里的起始偏移
		meta["child_end_offset"] = table.MarkdownEnd     // 子块（表格）在正文里的结束偏移
		meta["table_row_count"] = len(table.Rows)        // 表格行数，用于质量评估
		if table.Page > 0 {
			meta["page_start"] = table.Page // 表格所在页码
			meta["page_end"] = table.Page
		}
		// 表格质量字段：状态、合并单元格、嵌套表格等。
		if table.Quality.Status != "" {
			meta["table_quality_status"] = table.Quality.Status
		}
		if table.MergedCells {
			meta["table_merged_cells"] = true
		}
		if table.Nested {
			meta["table_nested"] = true
		}

		// 如果表格内容超过 4096 字节（defaultMaxChunkContentBytes），按字节限制切成多段。
		// 每段带上 table_segment_index 和 table_segment_count，让检索侧知道这是表格的第几段。
		segments := splitContentByByteLimit(content, defaultMaxChunkContentBytes)
		for index, segment := range segments {
			segmentMeta := cloneMetadata(meta)
			if len(segments) > 1 {
				segmentMeta["table_segment_index"] = index
				segmentMeta["table_segment_count"] = len(segments)
			}
			chunks = append(chunks, &schema.Document{
				Content:  segment,
				MetaData: segmentMeta,
			})
		}
	}

	// 如果文档同时是 OCR 文档，补一轮 OCR 质量标注（但不覆盖 chunking_strategy）。
	if MatchOCRAware(req.Document) {
		annotateOCRQuality(chunks, req.Document, defaultOCRConfidenceThreshold, false)
	}

	// 统一补齐父子元数据（parent_id、child_start_offset、parent_build_version 等）。
	finalizeChunks(req, chunks)
	return chunks, nil
}
```

为什么表格要单独切块？

因为表格被按字数硬切会断裂。一张 10 行的计费表，如果按 1000 字节切，可能切成两半，每一半都没有完整的列对应关系。单独切块后，表格 chunk 保留完整结构，检索时能整张召回。

`buildTableRetrievalContent` 还做了一个优化：把表格行渲染成 `列名: 值` 的格式：

```text
Table t-001

| 项目 | 单价 |
|---|---|
| CPU | 0.5 |

Rows:
CPU: 0.5 | 内存: 0.3
```

这样即使表格 Markdown 被截断，行数据渲染部分仍然保留了列名和值的对应关系，向量模型能更好地理解语义。

### 5.5 `OCRAwareStrategy`：标注弱证据

文件：`backend/internal/milvus/chunking/ocr_strategy.go`

这个策略也是"委托 + 增强"模式：委托 `StructureAwareStrategy` 切出基础 chunk，再对每个 chunk 计算 OCR 置信度，低于阈值的标记为弱证据。

```go
// Split 是 OCR 感知策略的入口。委托底层策略切出 chunk，再补一轮 OCR 质量标注。
func (s *OCRAwareStrategy) Split(ctx context.Context, req Request) ([]*schema.Document, error) {
	if s == nil || s.delegate == nil {
		return nil, fmt.Errorf("ocr-aware strategy delegate is not initialized")
	}

	// 委托底层策略（通常是 StructureAwareStrategy）切出基础 chunk。
	chunks, err := s.delegate.Split(ctx, req)
	if err != nil {
		return nil, err
	}

	// 对每个 chunk 补 OCR 质量标注：计算平均置信度，低于阈值的标记 weak_evidence。
	// markStrategy=true 表示要把 chunking_strategy 改写成 ocr-aware。
	annotateOCRQuality(chunks, req.Document, s.confidenceThreshold, true)

	// 统一补齐父子元数据。
	finalizeChunks(req, chunks)
	return chunks, nil
}
```

`annotateOCRQuality` 的核心逻辑：

```go
// annotateOCRQuality 遍历每个 chunk，计算它覆盖的 blocks 的平均 OCR 置信度。
// 如果置信度低于阈值，打上 weak_evidence 标记，让检索侧可以降权或过滤。
func annotateOCRQuality(chunks []*schema.Document, doc *documentparser.NormalizedDocument, confidenceThreshold float64, markStrategy bool) {
	if doc == nil {
		return
	}
	for _, chunk := range chunks {
		if chunk == nil {
			continue
		}
		if chunk.MetaData == nil {
			chunk.MetaData = map[string]interface{}{}
		}

		// markStrategy=true 时，把原始策略名保存到 chunking_base_strategy，
		// 然后把 chunking_strategy 改写成 ocr-aware。
		// 这样既知道这个 chunk 经过了 OCR 增强，又知道它底层用什么策略切的。
		if markStrategy {
			if previous := fmt.Sprint(chunk.MetaData["chunking_strategy"]); previous != "" && previous != "<nil>" {
				chunk.MetaData["chunking_base_strategy"] = previous
			}
			chunk.MetaData["chunking_strategy"] = StrategyOCRAware
		}

		// chunkSpan 从 MetaData 里读 child_start_offset / child_end_offset，得到 chunk 的字节范围。
		span := chunkSpan(chunk)
		// averageBlockConfidence 计算这个 chunk 覆盖的所有 blocks 的平均 OCR 置信度。
		confidence := averageBlockConfidence(doc.Blocks, span.start, span.end)
		if confidence <= 0 {
			continue // 非 OCR 文档的 block 没有 confidence，跳过
		}

		// 写入 ocr_confidence，让检索侧可以按置信度排序。
		chunk.MetaData["ocr_confidence"] = confidence
		// 低于阈值（默认 0.8）的 chunk 标记为弱证据。
		if confidence < confidenceThreshold {
			chunk.MetaData["weak_evidence"] = true
			chunk.MetaData["weak_evidence_reason"] = "low_ocr_confidence"
		}
	}
}
```

注意 `chunking_base_strategy` 这个字段：它保存了原始策略名（比如 `structure-aware`），而 `chunking_strategy` 被改写成 `ocr-aware`。这样既知道这个 chunk 经过了 OCR 增强，又知道它底层是用什么策略切的。

### 5.6 `StructureAwareStrategy`：按 block 窗口聚合

文件：`backend/internal/milvus/chunking/structure_strategy.go`

这个策略的核心是"滑动窗口"：把 blocks 按正文偏移排序，从第一个 block 开始往后聚合，窗口超过 `maxChunkBytes`（1000 字节）就 flush 成一个 chunk。

```go
// Split 是结构化策略的入口。按 block 窗口聚合切分，保证不会把一个段落从中间切断。
func (s *StructureAwareStrategy) Split(ctx context.Context, req Request) ([]*schema.Document, error) {
	if req.Document == nil {
		return nil, fmt.Errorf("normalized document is nil")
	}

	// sortedValidBlocks 过滤掉无效 span 的 block，按 MarkdownStart 排序。
	// 排序保证窗口按正文顺序聚合，不会乱序。
	blocks := sortedValidBlocks(req.Document)
	// 如果没有 blocks（比如纯 Markdown），回退到 fallback 策略（通常是 MarkdownStrategy）。
	if len(blocks) == 0 {
		if s == nil || s.fallback == nil {
			return nil, fmt.Errorf("structure-aware strategy has no valid blocks and no fallback")
		}
		return s.fallback.Split(ctx, req)
	}

	// maxChunkBytes 是窗口的最大字节限制，默认 1000（defaultStructuredChunkBytes）。
	maxChunkBytes := defaultStructuredChunkBytes
	if s != nil && s.maxChunkBytes > 0 {
		maxChunkBytes = s.maxChunkBytes
	}

	chunks := make([]*schema.Document, 0)
	// windowBlocks 是当前窗口里积累的 blocks。
	windowBlocks := make([]documentparser.NormalizedBlock, 0)
	// windowStart / windowEnd 是当前窗口在正文里的字节范围。
	windowStart := 0
	windowEnd := 0

	// flush 是一个闭包：把当前窗口里的 blocks 合成一个 chunk，然后重置窗口。
	flush := func() {
		if len(windowBlocks) == 0 || windowEnd <= windowStart {
			return
		}
		// sliceBySpan 从正文里按字节偏移截取窗口内容（带 UTF-8 边界保护）。
		content := sliceBySpan(req.Document.ContentMarkdown, windowStart, windowEnd)
		if strings.TrimSpace(content) != "" {
			chunks = append(chunks, &schema.Document{
				Content:  content,
				// metadataForBlockWindow 生成带 block_ids、block_types、page_start/end、ocr_confidence 的元数据。
				MetaData: metadataForBlockWindow(req, windowBlocks, windowStart, windowEnd, StrategyStructureAware, "block_window"),
			})
		}
		// 重置窗口，准备下一轮聚合。
		windowBlocks = windowBlocks[:0]
		windowStart = 0
		windowEnd = 0
	}

	// 遍历所有 blocks，按窗口大小聚合。
	for _, block := range blocks {
		if len(windowBlocks) == 0 {
			// 窗口为空时，用当前 block 初始化窗口。
			windowStart = block.MarkdownStart
			windowEnd = block.MarkdownEnd
			windowBlocks = append(windowBlocks, block)
			continue
		}

		candidateEnd := block.MarkdownEnd
		// 如果加入这个 block 会让窗口超过 maxChunkBytes，先 flush 当前窗口，再用这个 block 开新窗口。
		if candidateEnd-windowStart > maxChunkBytes {
			flush()
			windowStart = block.MarkdownStart
			windowEnd = block.MarkdownEnd
			windowBlocks = append(windowBlocks, block)
			continue
		}
		// 窗口还没满，把 block 加进去，扩展窗口的 end。
		if block.MarkdownEnd > windowEnd {
			windowEnd = block.MarkdownEnd
		}
		windowBlocks = append(windowBlocks, block)
	}
	// 别忘了最后一个窗口。
	flush()

	// 如果聚合后一个 chunk 都没生成，回退到 fallback。
	if len(chunks) == 0 {
		if s == nil || s.fallback == nil {
			return nil, fmt.Errorf("structure-aware strategy produced no chunks and has no fallback")
		}
		return s.fallback.Split(ctx, req)
	}

	// 统一补齐父子元数据。
	finalizeChunks(req, chunks)
	return chunks, nil
}
```

为什么按 block 聚合而不是按字数硬切？

因为 block 是文档的天然语义边界。按 block 聚合能保证不会把一个段落从中间切断，也不会把标题和正文分到不同 chunk。

### 5.7 `finalizeChunks`：补齐父子元数据

文件：`backend/internal/milvus/chunking/helpers.go`

这是整个切块链路里最复杂的函数之一。它的工作是：**策略切完 chunk 后，再补一轮父子关系元数据**。

```go
// finalizeChunks 是所有策略切完 chunk 后的统一后处理步骤。
// 它补齐父子元数据（parent_id、child_start_offset、parent_build_version 等），
// 保证所有策略输出的 chunk 元数据格式一致，检索侧可以统一解析。
func finalizeChunks(req Request, chunks []*schema.Document) {
	if len(chunks) == 0 {
		return
	}
	content := ""
	if req.Document != nil {
		content = req.Document.ContentMarkdown
	}
	// 预先解析正文的标题章节，后面给每个 chunk 找父块时要用。
	sections := markdownHeadingSections(content)

	for i, chunk := range chunks {
		if chunk == nil {
			continue
		}
		if chunk.MetaData == nil {
			chunk.MetaData = map[string]interface{}{}
		}

		// 第一步：合并 BaseMeta（租户、知识库、文档 ID 等基础信息）。
		// 用"不覆盖"策略：chunk 已有的字段不会被 BaseMeta 覆盖。
		for key, value := range cloneMetadata(req.BaseMeta) {
			if _, exists := chunk.MetaData[key]; !exists {
				chunk.MetaData[key] = value
			}
		}
		if req.NormalizedPath != "" {
			chunk.MetaData["normalized_path"] = req.NormalizedPath
		}

		// 第二步：解析子块 span（child_start_offset / child_end_offset）。
		// 如果策略已经写了这两个字段，直接用；否则在正文里搜索 chunk 内容来定位。
		child := resolveChunkChildSpan(content, chunk)
		chunk.MetaData["chunk_index"] = i
		chunk.MetaData["total_chunks"] = len(chunks)
		chunk.MetaData["child_start_offset"] = child.start
		chunk.MetaData["child_end_offset"] = child.end

		// 第三步：生成 chunk_id / child_id。
		// documentKey 优先用 document_id，其次用 file_name/title。
		documentKey := resolveChunkDocumentKey(chunk.MetaData, content)
		chunkID := strings.TrimSpace(fmt.Sprint(chunk.MetaData["chunk_id"]))
		if chunkID == "" || chunkID == "<nil>" {
			// 格式：{documentKey}-child-{序号:03d}，如 doc-42-child-003
			chunkID = fmt.Sprintf("%s-child-%03d", documentKey, i)
			chunk.MetaData["chunk_id"] = chunkID
		}
		if strings.TrimSpace(fmt.Sprint(chunk.MetaData["child_id"])) == "" || strings.TrimSpace(fmt.Sprint(chunk.MetaData["child_id"])) == "<nil>" {
			chunk.MetaData["child_id"] = chunkID
		}
		if strings.TrimSpace(chunk.ID) == "" {
			chunk.ID = chunkID
		}

		// 第四步：解析父块上下文（章节标题、层级路径、父块 span）。
		// resolveChunkParentContext 优先按标题章节确定父块，
		// 如果子块属于表格，父块就是表格本身，
		// 如果都找不到，父块就是整个文档。
		parent := resolveChunkParentContext(content, chunk.MetaData, child, sections, documentKey)
		if parent.id == "" {
			// 找不到父块，标记 parent_child_available=false，检索侧知道无法回填。
			chunk.MetaData["parent_child_available"] = false
			continue
		}

		// 写入父子关系字段。
		chunk.MetaData["parent_id"] = parent.id
		chunk.MetaData["parent_start_offset"] = parent.start
		chunk.MetaData["parent_end_offset"] = parent.end
		chunk.MetaData["parent_child_available"] = true
		// parent_build_version 固定是 phase3-parent-child-v1，是父子协议的版本号。
		// 如果未来协议升级，检索侧按这个版本号知道该按哪套规则解析父子关系。
		chunk.MetaData["parent_build_version"] = chunkingParentChildMetadataVersion
		// parent_build_strategy 有三种值：heading_section / table / paragraph_window。
		chunk.MetaData["parent_build_strategy"] = parent.strategy
		chunk.MetaData["parent_token_count"] = parent.tokenCount
		chunk.MetaData["parent_truncated"] = parent.truncated
		if parent.sectionTitle != "" {
			chunk.MetaData["section_title"] = parent.sectionTitle
		}
		if parent.hierarchyPath != "" {
			chunk.MetaData["hierarchy_path"] = parent.hierarchyPath
		}
	}
}
```

父块解析逻辑在 `resolveChunkParentContext`：

- 优先按标题章节确定父块（`parentStrategyHeading`）。
- 如果子块属于表格（`chunking_unit == "table"`），父块就是表格本身（`parentStrategyTable`）。
- 如果都找不到，父块就是整个文档（`parentStrategyDocument`）。

`parent_build_version` 固定是 `phase3-parent-child-v1`，这是父子协议的版本号。如果未来协议升级，这个版本号会让检索侧知道该按哪套规则解析父子关系。

### 5.8 `chunkmeta.ApplyDefaults`：切块策略版本与默认值

文件：`backend/internal/milvus/chunkmeta/chunkmeta.go`

这个函数的作用是：**给 chunk 元数据补上策略版本相关的默认字段**。

```go
// ApplyDefaults 给 chunk 元数据补上策略版本相关的默认字段。
// 为什么要版本化？因为切块策略会迭代，今天用 recursive_v1，明天可能换成 markdown_structure_v1。
// 如果不知道一个 chunk 是用哪套策略切的，检索侧无法正确解析它的父子关系。
func ApplyDefaults(metadata map[string]interface{}, defaultSplitStrategy string) map[string]interface{} {
	if metadata == nil {
		metadata = make(map[string]interface{})
	}

	// 1. 确定切分策略名：优先用已有值，其次用传入的默认值，最后回退到 legacy_recursive。
	splitStrategy := readString(metadata, KeySplitStrategy)
	if splitStrategy == "" {
		splitStrategy = strings.TrimSpace(defaultSplitStrategy)
	}
	if splitStrategy == "" {
		splitStrategy = SplitStrategyLegacyRecursive
	}
	metadata[KeySplitStrategy] = splitStrategy

	// 2. 根据策略名推导版本号。比如 recursive_v1 -> v1，legacy_recursive -> legacy。
	if readString(metadata, KeySplitVersion) == "" {
		metadata[KeySplitVersion] = VersionForStrategy(splitStrategy)
	}
	// 3. 切分阶段默认是 primary（主切分）。
	if readString(metadata, KeySplitStage) == "" {
		metadata[KeySplitStage] = SplitStagePrimary
	}
	// 4. 语义切分默认关闭。
	if _, exists := metadata[KeySemanticSplitEnabled]; !exists {
		metadata[KeySemanticSplitEnabled] = false
	}
	// 5. embedding 构建策略默认是 raw_content_embedding（用原始内容做 embedding）。
	if readString(metadata, KeyEmbeddingBuildStrategy) == "" {
		metadata[KeyEmbeddingBuildStrategy] = EmbeddingBuildStrategyRaw
	}
	// 6. 上下文版本默认是 raw_content_v1。
	if readString(metadata, KeyContextVersion) == "" {
		metadata[KeyContextVersion] = ContextVersionRawContent
	}

	return metadata
}
```

本项目定义的策略常量：

| 常量 | 值 | 含义 |
|---|---|---|
| `SplitStrategyRecursiveV1` | `recursive_v1` | 递归切分 v1 |
| `SplitStrategyMarkdownV1` | `markdown_structure_v1` | Markdown 结构切分 v1 |
| `SplitStrategyLegacyRecursive` | `legacy_recursive` | 旧版递归切分（兼容） |
| `EmbeddingBuildStrategyRaw` | `raw_content_embedding` | 用原始内容做 embedding |
| `EmbeddingBuildStrategyTitleSection` | `title_section_v1` | 用标题+章节+内容做 embedding |
| `ContextVersionRawContent` | `raw_content_v1` | 原始内容版本 |
| `ContextVersionChunkContextV1` | `chunk_context_v1` | chunk 上下文版本 |

### 5.9 `PrepareChunksForIndexing`：准备 embedding 内容

文件：`backend/internal/milvus/chunkmeta/contextual.go`

这个函数决定了"向量模型实际看到什么文本"。

```go
// PrepareChunksForIndexing 为每个 chunk 准备真正送去 embedding 的文本。
// 如果开启 contextual embedding，向量模型看到的不只是 chunk 正文，
// 还有 [Document]: 标题 + [Section]: 章节 的上下文前缀。
func PrepareChunksForIndexing(docs []*schema.Document, opts ContextOptions) {
	for _, doc := range docs {
		if doc == nil {
			continue
		}
		if doc.MetaData == nil {
			doc.MetaData = make(map[string]interface{})
		}

		// BuildEmbeddingContent 根据是否开启 contextual embedding 决定输出：
		// 开启时拼接 [Document]+[Section]+[Chunk]: 前缀 + 正文；
		// 未开启时直接用原始 chunk 内容。
		embeddingContent, prefix := BuildEmbeddingContent(doc.Content, doc.MetaData, opts)
		// embedding_content 是最终送去向量模型的文本。
		doc.MetaData[KeyEmbeddingContent] = embeddingContent
		// embedding_content_hash 用于去重和缓存。
		doc.MetaData[KeyEmbeddingContentHash] = shortHash(embeddingContent)
		if prefix != "" {
			// context_prefix 是上下文前缀（[Document]+[Section] 部分）。
			doc.MetaData[KeyContextPrefix] = prefix
			doc.MetaData[KeyContextPrefixHash] = shortHash(prefix)
		}

		// 写入 embedding 构建策略和上下文版本，让检索侧知道这个向量是用什么方式生成的。
		if opts.Enabled {
			doc.MetaData[KeyEmbeddingBuildStrategy] = firstNonEmpty(opts.Strategy, EmbeddingBuildStrategyTitleSection)
			doc.MetaData[KeyContextVersion] = ContextVersionChunkContextV1
		} else {
			doc.MetaData[KeyEmbeddingBuildStrategy] = EmbeddingBuildStrategyRaw
			doc.MetaData[KeyContextVersion] = ContextVersionRawContent
		}
	}
}
```

`BuildEmbeddingContent` 的拼接逻辑：

```go
// BuildEmbeddingContent 根据 opts.Enabled 决定是否拼接上下文前缀。
// 开启时向量模型看到：[Document]: 标题\n[Section]: 章节\n[Chunk]:\n正文
// 未开启时直接返回原始 chunk 内容。
func BuildEmbeddingContent(raw string, metadata map[string]interface{}, opts ContextOptions) (string, string) {
	if !opts.Enabled {
		return raw, ""
	}

	// title 优先取 metadata["title"]，其次取 metadata["file_name"]。
	title := firstNonEmpty(readString(metadata, "title"), readString(metadata, "file_name"))
	// section 优先取 hierarchy_path（如"计费说明 > 计费公式"），其次取 section_title。
	section := firstNonEmpty(readString(metadata, "hierarchy_path"), readString(metadata, "section_title"))

	lines := make([]string, 0, 3)
	if title != "" {
		lines = append(lines, "[Document]: "+title)
	}
	if section != "" {
		lines = append(lines, "[Section]: "+section)
	}
	if len(lines) > 0 {
		lines = append(lines, "[Chunk]:")
	}

	// prefix 是上下文前缀部分，会被截断到 MaxPrefixChars 个字符。
	prefix := strings.Join(lines, "\n")
	prefix = truncateRunes(prefix, opts.MaxPrefixChars)
	// content 是 chunk 正文，会被截断到 MaxContentChars 个字符。
	content := truncateRunes(raw, opts.MaxContentChars)
	if prefix == "" {
		return content, ""
	}
	// 最终返回：prefix + "\n" + content
	return strings.TrimSpace(prefix + "\n" + content), prefix
}
```

如果 `opts.Enabled=true`（开启 contextual embedding），向量模型看到的不是孤立的 chunk 正文，而是：

```text
[Document]: 云服务计费说明
[Section]: 计费公式 > 单价说明
[Chunk]:
单价 × 时长 × 折扣 = 总费用
```

这样生成的向量能更好地理解 chunk 的上下文。

`ResolveEmbeddingText` 会在入库时被调用，优先取 `embedding_content` 字段：

```go
// ResolveEmbeddingText 在入库时被调用，决定最终送去 embedding 的文本。
// 优先取 metadata["embedding_content"]（由 PrepareChunksForIndexing 预先准备），
// 如果没有就回退到 chunk 原始内容。
func ResolveEmbeddingText(doc *schema.Document) string {
	if doc == nil {
		return ""
	}
	if doc.MetaData != nil {
		if value, ok := doc.MetaData[KeyEmbeddingContent].(string); ok && strings.TrimSpace(value) != "" {
			return value
		}
	}
	return doc.Content
}
```

### 5.10 `DocumentMetadata`：元数据结构

文件：`backend/internal/milvus/document_metadata.go`

这个结构贯穿切块、入库、检索全链路，是权限隔离和父子回填的基础。`ToMap()` 方法会把它转成 `map[string]interface{}`，写入 chunk 的 `MetaData`。

```go
// DocumentMetadata 是文档元数据的完整结构，最终会写入 Milvus 的 metadata 字段。
// 这个结构贯穿切块、入库、检索全链路，是权限隔离和父子回填的基础。
type DocumentMetadata struct {
	// === 基本信息 ===
	Language DocumentLanguage `json:"language"`   // 文档语言（golang/java/middleware 等），用于检索时按语言过滤
	Category DocumentCategory `json:"category"`   // 文档分类（specialized/comprehensive/basic），用于检索路由
	FilePath string           `json:"file_path"`  // 文件在存储中的路径
	FileName string           `json:"file_name"`  // 文件名（含扩展名），也用于生成 chunk_id
	Title    string           `json:"title"`      // 文档标题（默认取文件名去扩展名），embedding 前缀会用到
	Source   string           `json:"source,omitempty"` // 来源标记

	// === 权限隔离字段（检索时必须按 tenant_id + kb_id 过滤，否则越权）===
	OperatorAdminID uint   `json:"operator_admin_id"` // 谁操作上传的
	KBScope         string `json:"kb_scope"`          // 知识库范围，目前固定 "global"
	TenantID        uint64 `json:"tenant_id"`         // 租户 ID（哪家公司/哪个业务空间）
	KBID            uint64 `json:"kb_id"`             // 知识库 ID
	DocumentID      uint64 `json:"document_id"`       // 文档 ID

	// === 父子关系字段（Phase3 引入，检索时用子块匹配、用父块回填上下文）===
	ChunkIndex          int    `json:"chunk_index,omitempty"`          // 当前 chunk 在文档中的序号
	TotalChunks         int    `json:"total_chunks,omitempty"`         // 文档总共切了多少个 chunk
	ChunkID             string `json:"chunk_id,omitempty"`             // chunk 唯一标识
	ParentID            string `json:"parent_id,omitempty"`            // 父块 ID（子块所属的更大语义单元）
	ChildID             string `json:"child_id,omitempty"`             // 子块 ID（实际送去向量化的片段）
	ChildStartOffset    int    `json:"child_start_offset,omitempty"`   // 子块在正文 Markdown 里的起始字节偏移
	ChildEndOffset      int    `json:"child_end_offset,omitempty"`     // 子块在正文 Markdown 里的结束字节偏移
	ParentStartOffset   int    `json:"parent_start_offset,omitempty"`  // 父块在正文 Markdown 里的起始字节偏移
	ParentEndOffset     int    `json:"parent_end_offset,omitempty"`    // 父块在正文 Markdown 里的结束字节偏移
	SectionTitle        string `json:"section_title,omitempty"`        // 当前 chunk 所属的章节标题
	HierarchyPath       string `json:"hierarchy_path,omitempty"`       // 标题层级路径（如"计费说明 > 计费公式"）
	ParentTokenCount    int    `json:"parent_token_count,omitempty"`   // 父块的近似 token 数（用于回填时控制长度）
	ParentBuildStrategy string `json:"parent_build_strategy,omitempty"` // 父块构建策略：heading_section/table/paragraph_window
	ParentBuildVersion  string `json:"parent_build_version,omitempty"`  // 父子协议版本号，目前固定 phase3-parent-child-v1
	ParentTruncated     bool   `json:"parent_truncated,omitempty"`     // 父块是否超过 1000 字节被截断
	ParentChildAvailable bool   `json:"parent_child_available,omitempty"` // 父子关系是否可用（false 表示无法回填父块）

	// === 策略版本字段（记录 chunk 是用哪条路径、哪个版本切的）===
	SplitStrategy string `json:"split_strategy,omitempty"`  // 旧 splitter 路径的策略名（recursive_v1/markdown_structure_v1）
	SplitVersion  string `json:"split_version,omitempty"`   // 旧 splitter 路径的版本号
	SplitStage    string `json:"split_stage,omitempty"`     // 切分阶段（primary/secondary）
	SourceFileType string `json:"source_file_type,omitempty"` // 源文件类型（markdown/txt/pdf）

	// === 语义切分、embedding 策略字段 ===
	SemanticSplitEnabled     bool    `json:"semantic_split_enabled,omitempty"`       // 是否启用了语义切分
	SemanticSplitScore       float64 `json:"semantic_split_score,omitempty"`         // 语义切分分数
	SemanticParentSectionID  string  `json:"semantic_parent_section_id,omitempty"`   // 语义父段落 ID
	EmbeddingBuildStrategy   string  `json:"embedding_build_strategy,omitempty"`     // embedding 构建策略（raw_content_embedding/title_section_v1）
	ContextVersion           string  `json:"context_version,omitempty"`              // 上下文版本（raw_content_v1/chunk_context_v1）

	CreatedAt string                 `json:"created_at"`           // 创建时间（RFC3339 格式）
	Extra     map[string]interface{} `json:"extra,omitempty"`      // 扩展字段，存放策略自己写的非标准元数据
}
```

这个结构可以分成五组字段：

| 字段组 | 用途 |
|---|---|
| 基本信息 | `language`、`category`、`file_path`、`file_name`、`title`、`source` |
| 权限隔离 | `operator_admin_id`、`kb_scope`、`tenant_id`、`kb_id`、`document_id` |
| 父子关系 | `chunk_id`、`child_id`、`parent_id`、`child_*_offset`、`parent_*_offset`、`parent_*` |
| 章节结构 | `section_title`、`hierarchy_path`、`chunk_index`、`total_chunks` |
| 策略版本 | `split_strategy`、`split_version`、`split_stage`、`source_file_type`、`embedding_build_strategy`、`context_version` |

`ToMap()` 方法把这个结构转成 `map[string]interface{}`，写入 chunk 的 `MetaData`。`EnrichDocumentsWithMetadata` 则把基础元数据透传到每个 chunk：

```go
// EnrichDocumentsWithMetadata 把基础元数据（租户、知识库、文档 ID 等）透传到每个 chunk。
// 这是旧 splitter 路径用的方法；新 chunking 路径在 finalizeChunks 里做类似的事。
func EnrichDocumentsWithMetadata(chunks []*schema.Document, baseMetadata *DocumentMetadata) []*schema.Document {
	// 记录总 chunk 数，后面给每个 chunk 写 total_chunks 字段。
	totalChunks := len(chunks)

	// 遍历每个 chunk，把基础元数据合并进去。
	for i, chunk := range chunks {
		if chunk == nil {
			continue
		}
		// 复制一份基础元数据，避免多个 chunk 共享同一个指针导致互相污染。
		chunkMetadata := *baseMetadata
		// 给当前 chunk 设置序号和总数，让检索侧知道这是第几个 chunk、一共多少个。
		chunkMetadata.ChunkIndex = i
		chunkMetadata.TotalChunks = totalChunks

		// 如果 chunk 还没有 MetaData，先初始化一个空 map。
		if chunk.MetaData == nil {
			chunk.MetaData = make(map[string]interface{})
		}

		// 把基础元数据转成 map，然后逐字段合并到 chunk 的 MetaData 里。
		baseMap := chunkMetadata.ToMap()
		for k, v := range baseMap {
			// 关键：用"不覆盖"策略。如果 chunk 自己已经有这个字段（比如策略写的 chunking_strategy），
			// 就跳过，不会被基础元数据覆盖。这保证了策略自己写的字段优先级更高。
			if _, exists := chunk.MetaData[k]; !exists {
				chunk.MetaData[k] = v
			}
		}
	}
	return chunks
}
```

注意这里用的是“不覆盖”策略：如果 chunk 已经有某个字段（比如策略自己写的 `chunking_strategy`），不会被 `BaseMeta` 覆盖。

## 6. 专业字段和设计细节拆解

这一节专门拆那些看代码时容易卡住的点。

### 6.1 `chunking_route` vs `chunking_strategy` vs `chunking_unit`

这三个字段容易混淆。

```text
chunking_route = 路由器选了哪条路径（table-aware / ocr-aware / structure-aware / markdown）
chunking_strategy = 这个 chunk 实际用什么策略切的（可能和 route 不同，因为有委托）
chunking_unit = 更细的切分单元（markdown_heading_section / table / block_window / formula）
```

举个例子：一份带表格的 PDF 走 `table-aware` 路由。

- 正文 chunk：`chunking_route=table-aware`，`chunking_strategy=structure-aware`（委托切的），`chunking_unit=block_window`
- 表格 chunk：`chunking_route=table-aware`，`chunking_strategy=table-aware`，`chunking_unit=table`

### 6.2 `child_start_offset` / `child_end_offset` 是什么

这是子块在正文 Markdown 里的字节偏移。

```text
正文：goroutine 泄漏通常和 channel 阻塞有关
      ^child_start_offset=0                ^child_end_offset=40
```

为什么要记录偏移？

因为检索命中 chunk 后，可能需要用偏移去正文里截取上下文。比如父子回填时，用 `parent_start_offset` 和 `parent_end_offset` 去正文里截取父块内容。

注意本项目用的是**字节偏移**，不是字符偏移。所以 `sliceBySpan` 里有 UTF-8 边界保护，避免把多字节字符从中间切断。

### 6.3 `parent_build_strategy` 的三种值

```text
heading_section   = 父块是一个标题章节
table             = 父块是一张表格
paragraph_window  = 父块是一段连续段落（无标题时的兜底）
```

检索侧用这个字段知道“父块是什么类型的语义单元”，从而决定回填策略。

### 6.4 `parent_truncated` 是什么

```text
parent_truncated = true 表示父块被截断了
```

什么意思？

父块可能很大（比如一个很长的章节）。`finalizeChunks` 里判断：

```go
// 判断父块是否被截断：如果父块的字节跨度超过 1000 字节（defaultStructuredChunkBytes），标记为 truncated。
// 检索侧看到 parent_truncated=true 时，知道父块可能不完整，回填上下文时需要考虑是否进一步截取。
parent.truncated = (parent.end - parent.start) > defaultStructuredChunkBytes
```

如果父块超过 1000 字节，标记为 `truncated=true`。检索侧看到这个标记，知道父块可能不完整，回填时需要考虑是否进一步截取。

### 6.5 `normalized_path` 是什么

`normalized_path` 是 sidecar 文件的路径。

本项目在解析文档时，会在源文件旁写一个 `*.normalized.json`（解析成功）或 `*.normalized.error.json`（解析失败）。这个文件包含 raw 和 canonical 全量内容。

chunk 里的 `normalized_path` 指向这个 sidecar 文件。排障时，可以通过这个路径还原解析过程，看到 chunk 是从哪份归一化文档切出来的。

### 6.6 `ocr_confidence` vs `weak_evidence`

```text
ocr_confidence = 这个 chunk 覆盖的 blocks 的平均 OCR 置信度（0-1）
weak_evidence = ocr_confidence < 0.8 时为 true
```

`ocr_confidence` 是量化指标，`weak_evidence` 是定性标记。检索侧可以按 `weak_evidence` 过滤，也可以按 `ocr_confidence` 排序。

### 6.7 `split_strategy` vs `chunking_strategy`

这两个字段来自不同的切块路径：

| 字段 | 来源 | 示例值 |
|---|---|---|
| `split_strategy` | 旧 `splitter` 路径（`chunkmeta.ApplyDefaults`） | `recursive_v1`、`markdown_structure_v1` |
| `chunking_strategy` | 新 `chunking` 路径（策略自己写） | `markdown`、`table-aware`、`structure-aware`、`ocr-aware` |

旧的 `splitter` 路径用 `split_strategy` 标记策略版本，新的 `chunking` 路径用 `chunking_strategy` 标记策略类型。两条路径的字段不完全重叠，但都写入 `MetaData`。

## 7. 当时 AI 为什么可能会这样设计

这一节不是给 AI 背书，而是帮你从工程角度复盘这些代码为什么会长这样。

### 7.1 为什么用路由器 + 多策略，而不是一个万能切分函数

如果只有一个万能函数，它需要同时处理表格、OCR、结构化文档、Markdown，逻辑会非常复杂，而且很难单独测试。

拆成路由器 + 多策略后：

1. 每个策略只关心一种文档特征，逻辑简单。
2. 策略之间可以委托（`TableAwareStrategy` 委托 `StructureAwareStrategy`）。
3. 新增策略只需要加一个 `RoutedStrategy`，不改路由器。
4. 路由顺序明确，优先级可控。

这是典型的“开闭原则”：对扩展开放，对修改关闭。

### 7.2 为什么策略之间用委托而不是继承

Go 没有继承，但有组合。`TableAwareStrategy` 和 `OCRAwareStrategy` 都持有 `delegate Strategy`：

```go
type TableAwareStrategy struct {
	delegate Strategy
}
```

这样设计的好处是：

1. 委托对象可以是任何 `Strategy` 实现，不限于 `StructureAwareStrategy`。
2. 测试时可以注入 mock 策略，只测增强逻辑。
3. 策略链可以灵活组合（比如 `OCR(Table(Structure(Markdown)))`）。

### 7.3 为什么 `finalizeChunks` 要在策略之外补元数据

如果让每个策略自己补父子元数据，会有两个问题：

1. 代码重复：四个策略都要写一遍 `parent_id`、`parent_start_offset` 等逻辑。
2. 不一致：不同策略可能用不同方式算父块，导致检索侧无法统一处理。

把父子元数据补齐抽到 `finalizeChunks`，所有策略切完 chunk 后统一处理，保证元数据格式一致。

### 7.4 为什么元数据要带权限字段

因为 chunk 写进 Milvus 后，检索时必须能按 `tenant_id` 和 `kb_id` 过滤。

如果切块时不带这些字段，就要在入库时再补。但入库链路可能经过多个服务（解析、归一化、切块、embedding、Milvus 写入），在任何一个环节丢失权限字段都会导致越权风险。

所以本项目在 `BaseMeta` 里就带好 `tenant_id`、`kb_id`、`document_id`，切块时透传到每个 chunk，保证权限信息不丢失。

### 7.5 为什么要有 `chunking_base_strategy`

`OCRAwareStrategy` 会把 `chunking_strategy` 改写成 `ocr-aware`，但原始策略名（比如 `structure-aware`）保存在 `chunking_base_strategy`。

为什么？

因为排障时需要知道“这个 chunk 底层是怎么切的”。如果一个 OCR 文档的 chunk 检索质量差，你需要知道它是按 block 窗口聚合的，还是按标题章节切的。`chunking_base_strategy` 保留了这层信息。

### 7.6 为什么 `markdownChunkingUnit` 要特化“计费公式”

```go
func markdownChunkingUnit(title string) string {
	if strings.Contains(title, "计费公式") {
		return "formula"
	}
	return "markdown_heading_section"
}
```

这是一个业务特化规则。

本项目的知识库里有大量计费类文档，计费公式的检索质量和普通文档不一样。把 `chunking_unit` 标记为 `formula`，检索侧可以对这类 chunk 做特殊处理（比如精确匹配优先、偏好计费证据）。

这种特化看起来“不够通用”，但在企业项目里很常见：通用框架 + 业务特化点。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

这里的提示词不是让 AI 从零写一个玩具项目，而是让 AI 在当前项目里读代码、理解链路、做扩展。

### 8.1 让 AI 先读懂当前实现

```text
请你先阅读当前项目里的文档切块（chunking）相关代码。

重点文件包括但不限于：
1. backend/internal/milvus/chunking/strategy.go
2. backend/internal/milvus/chunking/router.go
3. backend/internal/milvus/chunking/markdown_strategy.go
4. backend/internal/milvus/chunking/table_strategy.go
5. backend/internal/milvus/chunking/ocr_strategy.go
6. backend/internal/milvus/chunking/structure_strategy.go
7. backend/internal/milvus/chunking/helpers.go
8. backend/internal/milvus/chunkmeta/chunkmeta.go
9. backend/internal/milvus/chunkmeta/contextual.go
10. backend/internal/milvus/document_metadata.go
11. backend/internal/milvus/init.go（newDefaultChunkingStrategy）
12. backend/internal/documentparser/provenance.go

请先不要改代码。
请输出：
1. 切块策略路由的优先级和命中条件。
2. 每种策略的输入、输出、委托关系。
3. finalizeChunks 补齐了哪些父子元数据字段。
4. chunkmeta.ApplyDefaults 补齐了哪些策略版本字段。
5. PrepareChunksForIndexing 如何决定 embedding 内容。
6. DocumentMetadata 里哪些字段用于权限隔离。
7. 你认为最容易改错的地方。
```

### 8.2 让 AI 为新文档类型增加切块策略

```text
我想在当前项目中为某类文档（比如：LaTeX 公式文档 / 代码仓库文档 / PPT 大纲）增加一种切块策略。

请先基于现有 chunking 包设计改动方案，不要直接写代码。

要求：
1. 新策略必须实现 chunking.Strategy 接口。
2. 必须说明路由命中条件（Match 函数）。
3. 必须说明路由优先级应该插在哪个位置（table/ocr/structure/markdown 之间）。
4. 必须说明是否委托其他策略（delegate）。
5. 必须说明 chunking_strategy 和 chunking_unit 取什么值。
6. 必须说明 finalizeChunks 是否需要改动。
7. 必须说明是否需要新增 chunkmeta 常量。
8. 输出需要修改的文件、关键函数、测试点、回滚方案。
```

### 8.3 让 AI 审查切块元数据是否完整

```text
请审查当前项目的切块元数据是否满足以下企业级要求：

1. 每个 chunk 是否都带 tenant_id、kb_id、document_id。
2. 每个 chunk 是否都带 chunking_route、chunking_strategy、chunking_unit。
3. 每个 chunk 是否都带 chunk_id、child_id、parent_id、parent_child_available。
4. 每个 chunk 是否都带 child_start_offset、child_end_offset。
5. 父子关系可用时是否带 parent_start_offset、parent_end_offset、parent_build_version。
6. OCR 文档的 chunk 是否带 ocr_confidence 和 weak_evidence。
7. 表格 chunk 是否带 table_ids、table_row_count。
8. 是否有 chunk 缺少 normalized_path（溯源信息）。

请按“字段、是否必填、当前是否已覆盖、建议补充方式”四列输出。
```

### 8.4 让 AI 补测试

```text
请为当前项目的 chunking 包补充测试。

要求覆盖：
1. StrategyRouter 在有表格时命中 table-aware。
2. StrategyRouter 在 PDF 且 OCR 时命中 ocr-aware。
3. StrategyRouter 在 docx 有 blocks 时命中 structure-aware。
4. StrategyRouter 在纯 Markdown 时回退到 markdown。
5. TableAwareStrategy 会为每张表生成专门 chunk。
6. OCRAwareStrategy 会对低置信度 chunk 标记 weak_evidence。
7. finalizeChunks 会给所有 chunk 补齐 parent_id 和 parent_build_version。
8. UTF-8 边界安全（sliceBySpan 不会切坏多字节字符）。

请先列测试清单，再说明每个测试应该放在哪个 package。
```

## 9. 如何检查 AI 写得对不对

以后让 AI 改这块功能，可以按下面清单审查。

| 检查项 | 为什么重要 |
|---|---|
| 新策略是否实现 `chunking.Strategy` 接口 | 路由器只能调度统一接口 |
| 路由优先级是否合理（特殊特征优先） | 防止通用策略抢先命中，忽略特殊特征 |
| 是否调用 `finalizeChunks` 补齐父子元数据 | 检索侧依赖父子元数据做回填 |
| `chunking_route` 是否由 `tagChunkingRoute` 写入 | 路由标记必须由路由器统一写，不能策略自己写 |
| `chunking_strategy` 是否由策略自己写 | 策略最清楚自己用什么方法切 |
| 是否透传 `BaseMeta` 的 `tenant_id`、`kb_id` | 防止权限信息丢失导致越权 |
| 是否保留 `normalized_path` | 排障时需要还原解析过程 |
| OCR 策略是否保留 `chunking_base_strategy` | 排障时需要知道底层切法 |
| UTF-8 边界是否安全 | 防止切坏中文等多字节字符 |
| `parent_build_version` 是否为 `phase3-parent-child-v1` | 检索侧按版本号解析父子关系 |
| 是否调用 `PrepareChunksForIndexing` | embedding 内容需要提前准备 |
| 是否有对应的策略测试 | 四种策略都需要单测覆盖 |

如果 AI 改完以后没有测试这些点，代码大概率还不能算企业级可用。

## 10. 常见问题和排障方法

### 10.1 表格检索结果断裂

症状：用户问表格里的数据，检索回来的 chunk 只有表头或只有数据行。

可能原因：

1. 文档没有走 `table-aware` 路由（`MatchHasTables` 没命中）。
2. 归一化时 `Tables` 字段为空（解析器没有提取出表格）。
3. 表格 chunk 被字节限制切成了多段，但没有 `table_segment_index`。

排查方法：

1. 检查 chunk 的 `chunking_route` 是否为 `table-aware`。
2. 检查 chunk 的 `chunking_unit` 是否为 `table`。
3. 检查 `chunk_ids` 是否包含表格 ID。
4. 查看 sidecar 文件（`normalized_path`）确认 `Tables` 字段是否有内容。

### 10.2 OCR 文档检索结果质量差

症状：扫描件 PDF 检索结果乱码或不准确。

可能原因：

1. OCR 置信度低但没标记 `weak_evidence`。
2. 检索侧没有按 `weak_evidence` 过滤或降权。
3. `ocr_confidence` 阈值设置不合理。

排查方法：

1. 检查 chunk 的 `ocr_confidence` 值。
2. 检查 `weak_evidence` 是否为 `true`。
3. 检查 `chunking_strategy` 是否为 `ocr-aware`。
4. 确认 `defaultOCRConfidenceThreshold`（0.8）是否适合当前文档质量。

### 10.3 父子回填失败

症状：检索命中 chunk 后，父块回填为空或不完整。

可能原因：

1. `parent_child_available` 为 `false`。
2. `parent_start_offset` / `parent_end_offset` 超出正文范围。
3. `parent_build_version` 不是 `phase3-parent-child-v1`。
4. 正文内容在切块后被修改，偏移失效。

排查方法：

1. 检查 chunk 的 `parent_child_available`。
2. 检查 `parent_id` 是否非空。
3. 用 `parent_start_offset` 和 `parent_end_offset` 去 sidecar 文件的 `content_markdown` 里截取，看内容是否合理。
4. 确认 `parent_build_strategy` 是 `heading_section`、`table` 还是 `paragraph_window`。

### 10.4 多租户越权

症状：A 租户检索到 B 租户的文档 chunk。

可能原因：

1. chunk 的 `MetaData` 里缺少 `tenant_id` 或 `kb_id`。
2. `BaseMeta` 没有透传到每个 chunk。
3. 检索时没有按 `tenant_id` 过滤。

排查方法：

1. 检查 chunk 的 `MetaData["tenant_id"]` 是否非空。
2. 检查 `MetaData["kb_id"]` 是否正确。
3. 确认 `EnrichDocumentsWithMetadata` 或 `finalizeChunks` 是否合并了 `BaseMeta`。
4. 确认检索侧的 `expr` 是否包含 `tenant_id` 过滤条件。

### 10.5 切块数量异常

症状：一份文档切出了几百个 chunk，或只有一个 chunk。

可能原因：

1. `defaultStructuredChunkBytes`（1000）太小，导致过度切分。
2. 文档没有标题，回退到递归切分，`ChunkSize` 配置过大。
3. 表格行数很多，每张表切出很多段。
4. blocks 为空，策略回退到 fallback。

排查方法：

1. 检查 `chunking_strategy` 和 `chunking_unit`，确认走了哪条路径。
2. 检查 `total_chunks` 字段。
3. 查看 sidecar 文件确认文档结构（是否有标题、表格、blocks）。
4. 调整 `DocumentSplitter.ChunkSize` 或 `defaultStructuredChunkBytes`。

### 10.6 UTF-8 字符被切断

症状：chunk 内容开头或结尾出现乱码字符。

可能原因：

1. 切分时没有检查 UTF-8 边界。
2. 字节偏移落在多字节字符中间。

排查方法：

1. 确认策略是否调用了 `sliceBySpan`（带 UTF-8 边界保护）。
2. 检查 `child_start_offset` 和 `child_end_offset` 是否落在字符边界。
3. 如果是新策略，确认是否用了 `utf8Boundary` 检查。

## 11. 本节总结和练习

这一节真正要记住的是三句话：

1. 切块决定检索质量上限。本项目用路由器 + 多策略（table/ocr/structure/markdown）按文档特征选择最合适的切法，而不是一刀切。
2. 元数据是检索侧的命脉。父子关系、章节结构、权限隔离、溯源信息、策略版本，每一个字段都有明确的下游用途。
3. 本项目的切块链路有两条：旧的 `splitter` 路径（有 Overlap，按递归分隔符切）和新的 `chunking` 路径（按结构切，不依赖 Overlap）。两条路径最终都经过 `PrepareChunksForIndexing` 准备 embedding 内容。

练习题：

1. 用自己的话解释 `chunking_route`、`chunking_strategy`、`chunking_unit` 三个字段的区别，并给出一个 table-aware 路由下正文 chunk 和表格 chunk 的字段示例。
2. 画出本项目从 `NormalizedDocument` 到写入 Milvus 的完整切块链路（包含路由、策略、finalizeChunks、PrepareChunksForIndexing）。
3. 找到 `backend/internal/milvus/chunking/helpers.go` 里的 `resolveChunkParentContext`，解释 `parentStrategyHeading`、`parentStrategyTable`、`parentStrategyDocument` 三种父块策略分别在什么情况下命中。
4. 找到 `backend/internal/milvus/chunking/router.go` 里的三个 `Match` 函数，解释为什么路由顺序是 table → ocr → structure → markdown，如果调换顺序会发生什么。
5. 找到 `backend/internal/milvus/chunkmeta/contextual.go` 里的 `BuildEmbeddingContent`，解释开启 contextual embedding 后向量模型看到的文本和未开启时有什么区别。
6. 让 AI 根据第 8.2 节提示词为本项目增加一种切块策略（比如 PPT 大纲策略），然后你自己检查 AI 是否正确实现了 `Strategy` 接口、是否调用了 `finalizeChunks`、是否透传了权限字段。
