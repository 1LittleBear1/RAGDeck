# 03-05 Chunking 策略：普通、Markdown、表格、OCR、结构化

这一节讲切块。切块不是把文本按固定长度切开那么简单。这个项目已经把切块升级成策略路由：普通 Markdown、表格、OCR、结构块会走不同的处理路径。

更重要的是：本项目里的 chunk 不是孤立文本。每个 chunk 后面都要接 embedding、Milvus 写入、检索召回、父子块回填、引用与排障。所以这一节不只看“怎么切”，还要看 `MetaData`、offset、父子块字段和 embedding 文本之间怎么保持一致。

## 1. 学完这一节你应该能看懂什么

| 能力 | 对应项目文件 |
|---|---|
| 看懂统一切块请求和策略接口 | `backend/internal/milvus/chunking/strategy.go` |
| 看懂策略路由如何选择不同切块方式 | `backend/internal/milvus/chunking/router.go` |
| 看懂默认策略如何组装 | `backend/internal/milvus/init.go` |
| 看懂 Markdown 标题结构切块 | `backend/internal/milvus/chunking/markdown_strategy.go` |
| 看懂表格专用 chunk 如何追加 | `backend/internal/milvus/chunking/table_strategy.go` |
| 看懂 OCR 弱证据如何标注 | `backend/internal/milvus/chunking/ocr_strategy.go` |
| 看懂结构块窗口切块 | `backend/internal/milvus/chunking/structure_strategy.go` |
| 看懂父子块、offset、chunk ID 如何统一补齐 | `backend/internal/milvus/chunking/helpers.go` |
| 看懂 chunk 如何进入 embedding 与 Milvus 写入 | `backend/internal/ragqueue/consumer.go`、`backend/internal/milvus/storage/indexer.go`、`backend/internal/milvus/storage/converter.go` |
| 理解切块升级如何评测 | `docs/document-chunking-upgrade-roadmap.md`、`docs/document-chunking-comparison.md` |

## 2. 先用业务场景讲清楚它为什么存在

用户问：

```text
按量付费和包年包月的计算公式分别是什么？
```

如果计费说明在一个大表格里，普通按字符切块可能会把表头和某一行拆开。检索回来时只看到“购买时长（月）×规格单价”，却不知道是哪种计费方式。

再比如扫描 PDF，OCR 识别置信度很低。如果系统不标记弱证据，后续大模型可能会把识别错误的文字当成可靠依据。

所以本项目采用策略化切块：

1. Markdown 文档优先按标题结构切。
2. 表格文档追加表格专用 chunk。
3. OCR 文档标注置信度和弱证据。
4. 有结构块的文档按 block window 切。
5. 所有 chunk 最终补齐父子块、offset 和 provenance 元数据。
6. 每个 chunk 的正文和 metadata 一起进入后续 embedding 与 Milvus 写入链路。

## 3. 先补齐必须懂的基础概念

### 3.1 文档片段

文档片段就是检索系统最小召回单元，代码里常叫 chunk。它会变成向量写入 Milvus。

一个 chunk 不只是正文，还包括 `MetaData`。元数据里有知识库 ID、文档 ID、页码、切块策略、父子关系、表格 ID、OCR 置信度等。

### 3.2 切块策略

切块策略就是“用什么规则把文档变成 chunk”。不同文档结构适合不同策略。

| 文档特征 | 更适合的策略 | 项目里的策略名 |
|---|---|---|
| 标题清晰的 Markdown | Markdown 标题结构切块 | `StrategyMarkdown` |
| 表格很多 | 表格感知切块 | `StrategyTableAware` |
| 扫描 PDF 或带 OCR 置信度 | OCR 感知切块 | `StrategyOCRAware` |
| block 结构丰富 | 结构块窗口切块 | `StrategyStructureAware` |

### 3.3 父子块

子块是用于召回的小片段，父块是用于回填上下文的大段落。本项目会在 `finalizeChunks` 里为 chunk 补 `parent_id`、`parent_start_offset`、`parent_end_offset`、`parent_child_available` 等字段。

它解决的问题是：检索时用小块提高命中精度，回答时用父块提供更完整上下文。

### 3.4 offset

offset 是 chunk 在规范化 Markdown 里的字节位置。项目里常见字段是 `child_start_offset` 和 `child_end_offset`。

它不是“第几个 chunk”，而是“这段内容在 `NormalizedDocument.ContentMarkdown` 里的起止位置”。后续页码、父块范围、引用定位、OCR 置信度计算都依赖它。offset 写错，表面上可能还能入库，但引用页码、父子块回填、OCR 弱证据标注会一起变得不可信。

### 3.5 chunk 与 embedding 对齐

chunk 与 embedding 对齐的意思是：`docs[i]` 必须对应 `vectors[i]`，并且 `doc.ID`、`doc.Content`、`doc.MetaData` 描述的是同一段文本。

本项目在 `IndexerService.Store` 里先从每个 `schema.Document` 取 embedding 文本，再调用 `EmbedStrings`，随后要求 `len(vectors) == len(docs)`。这一步防止“第 3 个 chunk 的 metadata，却配了第 4 个 chunk 的向量”这种隐蔽错误。

## 4. 本项目真实功能链路总览

### 4.0 DDD 重构后的切块导航

切块算法仍由 `internal/milvus/chunking` 提供；Document 上下文通过 `ChunkingPolicy` 端口和 `ChunkingAdapter` 使用它。领域层只保留稳定的文档片段与向量内容契约，不应复制 Markdown、表格、OCR 等策略实现。

| 层次 | 当前代码 |
|---|---|
| 应用编排 | `backend/internal/contexts/document/application/ingest_service.go` |
| 领域片段/端口 | `backend/internal/contexts/document/domain/chunk.go`、`ports.go` |
| 上下文增强 | `backend/internal/contexts/document/domain/embedding.go` |
| 切块适配器 | `backend/internal/contexts/document/infrastructure/chunking_adapter.go` |
| 真实策略实现 | `backend/internal/milvus/chunking/router.go` 及各 `*_strategy.go` |
| 向量写入适配 | `backend/internal/contexts/document/infrastructure/indexer_adapter.go` |

```mermaid
flowchart LR
  A[IngestDocumentService] --> B[ChunkingPolicy]
  B --> C[ChunkingAdapter]
  C --> D[Milvus Chunking Router]
  D --> E[Markdown / 表格 / OCR / 结构化策略]
  E --> F[DocumentChunk]
  F --> G[PrepareChunks 构建向量文本]
  G --> H[IndexerAdapter]
```

这里最重要的不变量仍是“片段正文、元数据和向量文本一一对应”。阅读顺序：`ingest_service.go` → `domain/chunk.go` → `chunking_adapter.go` → `milvus/chunking/router.go` → 具体策略 → `domain/embedding.go`。让 AI 调整策略时，应要求它同时验证适配器转换、`SplitStrategy/SplitVersion` 元数据和 Milvus 写入前的片段数量，不能只改单个策略文件。

### 4.1 从异步入库到向量写入的主链路

```mermaid
flowchart TD
  A["Consumer 领取入库任务"] --> B["解析得到 NormalizedDocument"]
  B --> C["构造 BaseMeta"]
  C --> D["调用切块策略 Split"]
  D --> E["生成文档片段"]
  E --> F["补齐索引 metadata"]
  F --> G["IndexerService Store"]
  G --> H["生成向量"]
  H --> I["对齐片段和向量"]
  I --> J["写入 Milvus"]
```

这条链路的入口在 `backend/internal/ragqueue/consumer.go`。切块策略输出的是 `[]*schema.Document`，下游不会重新猜测 chunk 来源，而是直接读取 chunk 的 `Content`、`ID` 和 `MetaData`。

### 4.2 策略路由顺序

```mermaid
flowchart TD
  A["newDefaultChunkingStrategy"] --> B["MarkdownStrategy 默认策略"]
  A --> C["StructureAwareStrategy"]
  A --> D["OCRAwareStrategy"]
  A --> E["TableAwareStrategy"]
  E --> F["StrategyRouter routes"]
  D --> F
  C --> F
  F --> G{"是否有表格"}
  G -->|是| H["表格感知策略"]
  G -->|否| I{"是否 OCR 文档"}
  I -->|是| J["OCR 感知策略"]
  I -->|否| K{"是否有结构块"}
  K -->|是| L["结构感知策略"]
  K -->|否| M["Markdown 策略"]
```

这里要特别注意：`TableAwareStrategy` 里面的 delegate 是 `StructureAwareStrategy`。也就是说，有表格的文档不是只生成表格 chunk，它会先让结构策略生成基础 chunk，再追加表格专用 chunk。

### 4.3 各策略子流程

```mermaid
flowchart TD
  A["切块请求"] --> B{"路由命中"}
  B -->|Markdown| C["解析标题"]
  C --> C1["按标题段落切块"]
  C1 --> Z["finalizeChunks"]
  B -->|Structure| D["排序有效结构块"]
  D --> D1["按结构窗口合并"]
  D1 --> Z
  B -->|OCR| E["先生成基础片段"]
  E --> E1["计算平均置信度"]
  E1 --> E2["标记弱证据"]
  E2 --> Z
  B -->|Table| F["先生成基础片段"]
  F --> F1["为每张表构造检索文本"]
  F1 --> F2["写入表格 metadata"]
  F2 --> Z
```

这张图说明一个容易误解的点：表格和 OCR 策略不是从零开始切所有内容。它们都借助 delegate 复用基础切块，然后追加或标注特定 metadata。

### 4.4 父子块层级关系

```mermaid
flowchart TD
  A["规范化 Markdown"] --> B["子片段"]
  B --> C["子片段字符范围"]
  C --> D["查找所属标题区间"]
  D --> E{"是否表格片段"}
  E -->|是| F["父块策略为表格"]
  E -->|否| G["父块策略为标题区间或段落窗口"]
  F --> H["父块 metadata"]
  G --> H
  H --> I["检索命中子块"]
  I --> J["父子回填读取父块信息"]
```

父子块不是一个单独数据库表，而是写在每个 chunk 的 metadata 里。后续检索模块可以根据 `parent_id`、`parent_start_offset`、`parent_end_offset` 判断如何补上下文。

### 4.5 chunk 与 embedding 对齐

```mermaid
flowchart LR
  A["片段一"] --> B["取向量化文本一"]
  B --> C["向量一"]
  C --> D["Milvus 行一"]
  E["片段二"] --> F["取向量化文本二"]
  F --> G["向量二"]
  G --> H["Milvus 行二"]
  D --> I["Milvus"]
  H --> I
```

这条链路要求数组顺序稳定。`Store` 里如果 embedding 返回数量和 docs 数量不同，会直接报 `embedding result length mismatch`，避免错位写库。

## 5. 本项目核心代码精读

### 5.1 策略接口

文件：`backend/internal/milvus/chunking/strategy.go`

```go
// Request 是多格式文档入库进入 chunking 包的统一入口。
// 上游 consumer 已经完成归一化解析，所以下游策略必须围绕同一个 NormalizedDocument 生成 chunk。
type Request struct {
	// Document 是切块的正文来源；chunk offset、OCR 置信度、表格范围、block window 都要回到它身上定位。
	// 如果这里换成原始文件内容，后续 provenance、父子块和引用页码会一起错位。
	Document *documentparser.NormalizedDocument

	// BaseMeta 来自知识库入库链路，包含 tenant、kb、document、collection 等基础信息。
	// 每个策略都要 clone 并保留它；丢掉这些字段会导致跨知识库检索、排障和删除重建都失去依据。
	BaseMeta map[string]interface{}

	// NormalizedPath 指向归一化 sidecar，供排障和来源追踪使用。
	// 下游看到异常 chunk 时，可以靠它回到解析后的 Markdown 文件，而不是重新猜原始文件内容。
	NormalizedPath string
}

// Strategy 是所有切块策略的共同契约。
// 输出必须是可进入 embedding 和 Milvus 写入链路的 schema.Document 列表。
type Strategy interface {
	// Split 位于“归一化文档 -> chunk -> embedding”的中间层。
	// 改错后果：如果返回 nil metadata 或错误 offset，Store 仍可能写库，但检索引用和父子回填会出现隐性错误。
	Split(ctx context.Context, req Request) ([]*schema.Document, error)
}
```

这个接口说明：切块策略拿到的不只是正文，还有基础元数据和 normalized sidecar 路径。输出是可以写入索引的 `schema.Document` 列表。

### 5.2 默认策略如何组装

文件：`backend/internal/milvus/init.go`

```go
func newDefaultChunkingStrategy(splitterService *splitter.DocumentSplitterService) chunking.Strategy {
	// MarkdownStrategy 是默认兜底策略，普通 Markdown 和递归切分都从这里进入。
	// 下游依赖它产出的 chunking_strategy、hierarchy_path 和 offset 来解释召回结果。
	markdownStrategy := chunking.NewMarkdownStrategy(splitterService)

	// StructureAwareStrategy 先尝试使用 parser 给出的 Blocks。
	// fallback 指向 MarkdownStrategy，避免 block 缺失时整篇文档无法入库。
	structureStrategy := chunking.NewStructureAwareStrategy(markdownStrategy)

	// OCRAwareStrategy 不直接切所有文本，而是委托 structureStrategy 先产生 chunk。
	// 它的职责是补充 OCR 置信度和 weak_evidence；删掉这一层会让低置信度扫描件看起来像可靠证据。
	ocrStrategy := chunking.NewOCRAwareStrategy(structureStrategy, 0)

	// TableAwareStrategy 也委托 structureStrategy，先保留基础 chunk，再追加表格语义 chunk。
	// 这样表格问题可召回整表，普通段落问题也不会丢失。
	tableStrategy := chunking.NewTableAwareStrategy(structureStrategy)

	// 路由顺序是业务契约：表格优先，其次 OCR，再结构化，最后默认 Markdown。
	// 改错后果：如果 Markdown 放到最前面，表格和 OCR 分支永远没有机会写入专用 metadata。
	return chunking.NewStrategyRouter(markdownStrategy, []chunking.RoutedStrategy{
		{
			Name:     chunking.StrategyTableAware,
			Match:    chunking.MatchHasTables,
			Strategy: tableStrategy,
		},
		{
			Name:     chunking.StrategyOCRAware,
			Match:    chunking.MatchOCRAware,
			Strategy: ocrStrategy,
		},
		{
			Name:     chunking.StrategyStructureAware,
			Match:    chunking.MatchHasStructure,
			Strategy: structureStrategy,
		},
	})
}
```

这一段是策略优先级的源头。新增策略时，不只要写新文件，还要回答“它应该排在表格、OCR、结构化之前还是之后”。

### 5.3 策略路由

文件：`backend/internal/milvus/chunking/router.go`

```go
func (r *StrategyRouter) Split(ctx context.Context, req Request) ([]*schema.Document, error) {
	// 路由器位于所有具体策略之前，是入库切块的分发层。
	// 没有 defaultStrategy 时直接报错，避免文档被静默跳过。
	if r == nil || r.defaultStrategy == nil {
		return nil, fmt.Errorf("chunking strategy router has no default strategy")
	}

	for _, route := range r.routes {
		// 分支意图：跳过未配置、没有匹配器或不匹配当前文档的路由。
		// 下游依赖“第一个匹配策略胜出”的顺序，所以这里不能改成收集所有匹配策略再随机选择。
		if route.Strategy == nil || route.Match == nil || !route.Match(req.Document) {
			continue
		}

		chunks, err := route.Strategy.Split(ctx, req)
		if err != nil {
			return nil, err
		}

		// chunking_route 记录“路由选中了谁”，不同于 chunking_strategy。
		// 例如 table-aware 路由下，基础 chunk 可能来自 structure-aware，表格 chunk 才是 table-aware。
		// 改错后果：如果不打 route，排障时很难判断是匹配条件错了，还是策略内部生成错了。
		tagChunkingRoute(chunks, firstNonEmpty(route.Name, StrategyMarkdown))
		return chunks, nil
	}

	// 没有特殊结构时走默认 Markdown。
	// 这个兜底保证普通文档仍能入库，但也要求默认策略保留 BaseMeta 和 offset。
	chunks, err := r.defaultStrategy.Split(ctx, req)
	if err != nil {
		return nil, err
	}
	tagChunkingRoute(chunks, StrategyMarkdown)
	return chunks, nil
}
```

这段代码的关键是“第一个匹配策略胜出”。所以路由顺序很重要：表格、OCR、结构化等特殊策略应该在默认 Markdown 之前。

### 5.4 表格感知切块

文件：`backend/internal/milvus/chunking/table_strategy.go`

```go
func (s *TableAwareStrategy) Split(ctx context.Context, req Request) ([]*schema.Document, error) {
	// 表格策略位于入库切块链路中，但它不是替换基础切块，而是在基础 chunk 后追加表格 chunk。
	// delegate 负责保留普通段落、标题、block window 等证据。
	if s == nil || s.delegate == nil {
		return nil, fmt.Errorf("table-aware strategy delegate is not initialized")
	}
	if req.Document == nil {
		return nil, fmt.Errorf("normalized document is nil")
	}

	chunks, err := s.delegate.Split(ctx, req)
	if err != nil {
		return nil, err
	}

	for _, table := range req.Document.Tables {
		// 分支意图：既没有合法 Markdown 范围，也没有结构化行数据的表，不生成检索 chunk。
		// 否则会写入空表证据，影响召回排序和排障判断。
		if !validSpan(req.Document.ContentMarkdown, table.MarkdownStart, table.MarkdownEnd) && len(table.Rows) == 0 {
			continue
		}

		// buildTableRetrievalContent 会优先保留整段表格 Markdown；
		// 如果 Markdown 范围不可用，则退回到“表头: 单元格”的行语义，避免表格语义只剩零散文字。
		content := buildTableRetrievalContent(req.Document.ContentMarkdown, table)
		if strings.TrimSpace(content) == "" {
			continue
		}

		meta := cloneMetadata(req.BaseMeta)
		meta["chunking_strategy"] = StrategyTableAware
		meta["chunking_unit"] = "table"
		meta["normalized_path"] = req.NormalizedPath
		meta["table_ids"] = []string{table.ID}

		// offset 让表格 chunk 和 normalized Markdown 中的原始表格对齐。
		// 下游父子块、引用页码、OCR 置信度和排障都会读取这个范围；改错会导致“召回了表格但引用不到原文”。
		meta["child_start_offset"] = table.MarkdownStart
		meta["child_end_offset"] = table.MarkdownEnd
		meta["table_row_count"] = len(table.Rows)

		if table.Page > 0 {
			meta["page_start"] = table.Page
			meta["page_end"] = table.Page
		}
		if table.Quality.Status != "" {
			meta["table_quality_status"] = table.Quality.Status
		}
		if table.MergedCells {
			meta["table_merged_cells"] = true
		}
		if table.Nested {
			meta["table_nested"] = true
		}

		// Milvus content 字段有长度限制，超长表格要拆成多个 segment。
		// 每个 segment 仍然保留同一张表的 metadata，避免 embedding 文本和表格身份错位。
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

	// 表格文档也可能来自扫描 PDF，所以这里补 OCR 弱证据。
	// markStrategy=false 表示不覆盖 table-aware 身份，只增加 ocr_confidence/weak_evidence。
	if MatchOCRAware(req.Document) {
		annotateOCRQuality(chunks, req.Document, defaultOCRConfidenceThreshold, false)
	}
	finalizeChunks(req, chunks)
	return chunks, nil
}
```

表格策略的重点是“表格语义”。它让整张表、表头、行列关系有机会作为一个检索单元被召回，而不是只靠普通段落切分碰运气。

### 5.5 OCR 弱证据标注

文件：`backend/internal/milvus/chunking/ocr_strategy.go`

```go
func annotateOCRQuality(chunks []*schema.Document, doc *documentparser.NormalizedDocument, confidenceThreshold float64, markStrategy bool) {
	// OCR 标注位于“chunk 已生成、写入 Milvus 之前”。
	// 它不阻止入库，而是把证据可靠性写进 metadata，让后续检索、生成和排障能看见风险。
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

		if markStrategy {
			// OCR 策略会记录原始基础策略，避免“这段是 OCR 标注过的”与“它原本怎么切的”混在一起。
			// 下游评测可以同时看 chunking_strategy 和 chunking_base_strategy。
			if previous := fmt.Sprint(chunk.MetaData["chunking_strategy"]); previous != "" && previous != "<nil>" {
				chunk.MetaData["chunking_base_strategy"] = previous
			}
			chunk.MetaData["chunking_strategy"] = StrategyOCRAware
		}

		// span 来自 child_start_offset/end_offset。
		// 如果前面策略没有正确写 offset，这里会算错平均置信度，弱证据标注也会跟着错。
		span := chunkSpan(chunk)
		confidence := averageBlockConfidence(doc.Blocks, span.start, span.end)
		if confidence <= 0 {
			continue
		}

		chunk.MetaData["ocr_confidence"] = confidence
		if confidence < confidenceThreshold {
			// weak_evidence 是给生成链路和人工排障看的风险标记。
			// 改错后果：如果低置信度 OCR 不标弱证据，模型可能把识别错误的文字当成强证据引用。
			chunk.MetaData["weak_evidence"] = true
			chunk.MetaData["weak_evidence_reason"] = "low_ocr_confidence"
		}
	}
}
```

这段不会阻止入库，但会告诉后续检索和生成链路：这段证据可能不够可靠。

### 5.6 结构块窗口切块

文件：`backend/internal/milvus/chunking/structure_strategy.go`

```go
func (s *StructureAwareStrategy) Split(ctx context.Context, req Request) ([]*schema.Document, error) {
	// 结构化策略处理 parser 提供的 Blocks，适合 PDF、DOCX、HTML 这类有版面块的文档。
	// 它位于表格/OCR delegate 里，因此它的 metadata 会被更多特殊策略复用。
	if req.Document == nil {
		return nil, fmt.Errorf("normalized document is nil")
	}

	blocks := sortedValidBlocks(req.Document)
	if len(blocks) == 0 {
		// 分支意图：没有有效 block 时回退 Markdown。
		// 改错后果：如果直接报错，很多解析器暂时不给 block 的文档会无法入库。
		if s == nil || s.fallback == nil {
			return nil, fmt.Errorf("structure-aware strategy has no valid blocks and no fallback")
		}
		return s.fallback.Split(ctx, req)
	}

	maxChunkBytes := defaultStructuredChunkBytes
	if s != nil && s.maxChunkBytes > 0 {
		maxChunkBytes = s.maxChunkBytes
	}

	chunks := make([]*schema.Document, 0)
	windowBlocks := make([]documentparser.NormalizedBlock, 0)
	windowStart := 0
	windowEnd := 0

	flush := func() {
		if len(windowBlocks) == 0 || windowEnd <= windowStart {
			return
		}
		content := sliceBySpan(req.Document.ContentMarkdown, windowStart, windowEnd)
		if strings.TrimSpace(content) != "" {
			// metadataForBlockWindow 写入 block_ids、block_types、page_start/page_end、ocr_confidence 等字段。
			// 下游靠这些字段解释 chunk 来自哪些版面块；改错会让页码和 OCR 排障信号缺失。
			chunks = append(chunks, &schema.Document{
				Content:  content,
				MetaData: metadataForBlockWindow(req, windowBlocks, windowStart, windowEnd, StrategyStructureAware, "block_window"),
			})
		}
		windowBlocks = windowBlocks[:0]
		windowStart = 0
		windowEnd = 0
	}

	for _, block := range blocks {
		if len(windowBlocks) == 0 {
			windowStart = block.MarkdownStart
			windowEnd = block.MarkdownEnd
			windowBlocks = append(windowBlocks, block)
			continue
		}

		candidateEnd := block.MarkdownEnd
		if candidateEnd-windowStart > maxChunkBytes {
			// 分支意图：窗口超过大小限制就落盘当前窗口，再从新 block 开始。
			// 这既保护 Milvus content 长度，也尽量不从 block 中间切断段落、标题或表格说明。
			flush()
			windowStart = block.MarkdownStart
			windowEnd = block.MarkdownEnd
			windowBlocks = append(windowBlocks, block)
			continue
		}
		if block.MarkdownEnd > windowEnd {
			windowEnd = block.MarkdownEnd
		}
		windowBlocks = append(windowBlocks, block)
	}
	flush()

	if len(chunks) == 0 {
		if s == nil || s.fallback == nil {
			return nil, fmt.Errorf("structure-aware strategy produced no chunks and has no fallback")
		}
		return s.fallback.Split(ctx, req)
	}
	finalizeChunks(req, chunks)
	return chunks, nil
}
```

结构块窗口的价值是尽量不打断解析器已经识别出的块。对 PDF、DOCX、HTML 来说，block 往往比纯字符长度更接近真实文档结构。

### 5.7 父子块与统一 metadata 补齐

文件：`backend/internal/milvus/chunking/helpers.go`

```go
func finalizeChunks(req Request, chunks []*schema.Document) {
	// finalizeChunks 是所有策略的收口层。
	// 它保证不同策略产出的 chunk 在进入 embedding 前拥有一致的 ID、offset、父子块和层级 metadata。
	if len(chunks) == 0 {
		return
	}

	content := ""
	if req.Document != nil {
		content = req.Document.ContentMarkdown
	}
	sections := markdownHeadingSections(content)

	for i, chunk := range chunks {
		if chunk == nil {
			continue
		}
		if chunk.MetaData == nil {
			chunk.MetaData = map[string]interface{}{}
		}

		// BaseMeta 是知识库、租户、文档身份的来源。
		// 只补缺失字段，不覆盖策略已经写好的专用 metadata，避免表格/OCR/结构化字段被冲掉。
		for key, value := range cloneMetadata(req.BaseMeta) {
			if _, exists := chunk.MetaData[key]; !exists {
				chunk.MetaData[key] = value
			}
		}
		if req.NormalizedPath != "" {
			chunk.MetaData["normalized_path"] = req.NormalizedPath
		}

		// resolveChunkChildSpan 会优先使用策略写入的 offset，不可信时再尝试按内容回查。
		// 下游 OCR 置信度、父块范围、引用定位都依赖 child span。
		child := resolveChunkChildSpan(content, chunk)
		chunk.MetaData["chunk_index"] = i
		chunk.MetaData["total_chunks"] = len(chunks)
		chunk.MetaData["child_start_offset"] = child.start
		chunk.MetaData["child_end_offset"] = child.end

		documentKey := resolveChunkDocumentKey(chunk.MetaData, content)
		chunkID := strings.TrimSpace(fmt.Sprint(chunk.MetaData["chunk_id"]))
		if chunkID == "" || chunkID == "<nil>" {
			chunkID = fmt.Sprintf("%s-child-%03d", documentKey, i)
			chunk.MetaData["chunk_id"] = chunkID
		}
		if strings.TrimSpace(fmt.Sprint(chunk.MetaData["child_id"])) == "" || strings.TrimSpace(fmt.Sprint(chunk.MetaData["child_id"])) == "<nil>" {
			chunk.MetaData["child_id"] = chunkID
		}
		if strings.TrimSpace(chunk.ID) == "" {
			// doc.ID 是 Milvus 主键来源之一；metadata 里的 chunk_id/child_id 要和它保持同一段 chunk 的身份。
			// 改错后果：如果 ID 不稳定，重建、删除、排障和去重都会变困难。
			chunk.ID = chunkID
		}

		parent := resolveChunkParentContext(content, chunk.MetaData, child, sections, documentKey)
		if parent.id == "" {
			chunk.MetaData["parent_child_available"] = false
			continue
		}

		// 父块字段是检索命中小块后回填上下文的契约。
		// table chunk 会倾向以表格范围作为父块；普通 chunk 会优先使用标题 section。
		chunk.MetaData["parent_id"] = parent.id
		chunk.MetaData["parent_start_offset"] = parent.start
		chunk.MetaData["parent_end_offset"] = parent.end
		chunk.MetaData["parent_child_available"] = true
		chunk.MetaData["parent_build_version"] = chunkingParentChildMetadataVersion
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

这段是本节最应该重点读的代码。不同策略可以各自生成 chunk，但进入 embedding 和 Milvus 之前，必须统一补齐这些字段。

### 5.8 embedding 与 Milvus 写入对齐

文件：`backend/internal/milvus/storage/indexer.go`

```go
func (s *IndexerService) Store(ctx context.Context, docs []*schema.Document) ([]string, error) {
	// Store 是 chunking 之后的写入入口。
	// 它要求 docs 的顺序保持稳定，因为 docs[i] 后面要和 vectors[i] 合成同一条 Milvus row。
	if s.indexer == nil || s.config == nil {
		return nil, fmt.Errorf("indexer is not initialized")
	}

	texts := make([]string, 0, len(docs))
	for _, doc := range docs {
		// ResolveEmbeddingText 可能使用上下文化 embedding 文本。
		// 注意：embedding 文本可以增强，但 doc.Content 和 MetaData 仍要描述同一个 chunk；否则召回命中后看到的证据会和向量语义不一致。
		texts = append(texts, chunkmeta.ResolveEmbeddingText(doc))
	}

	vectors, err := s.config.Embedding.EmbedStrings(ctx, texts)
	if err != nil {
		return nil, fmt.Errorf("failed to embed documents: %w", err)
	}
	if len(vectors) != len(docs) {
		// 这是 chunk 与 embedding 对齐的硬保护。
		// 改错后果：如果放过长度不一致，Milvus 里可能出现 A chunk 的 metadata 配 B chunk 的向量。
		return nil, fmt.Errorf("embedding result length mismatch: %d != %d", len(vectors), len(docs))
	}

	// StripIndexOnlyMetadata 会在写库前清理只用于构建 embedding 的字段。
	// 下游 Milvus metadata 保留的是检索、引用、排障需要长期读取的字段。
	chunkmeta.StripIndexOnlyMetadata(docs, chunkmeta.ContextOptions{
		SaveContentForDebug:   s.saveEmbeddingContentForDebug,
		StoredContentMaxChars: s.embeddingContentMaxLength,
	})

	rows, err := s.config.DocumentConverter(ctx, docs, vectors)
	if err != nil {
		return nil, fmt.Errorf("failed to convert documents: %w", err)
	}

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

文件：`backend/internal/milvus/storage/converter.go`

```go
func FloatVectorDocumentConverter(ctx context.Context, docs []*schema.Document, vectors [][]float64) ([]interface{}, error) {
	// converter 是写入 Milvus 前的最后一道对齐检查。
	// 它再次确认 docs 与 vectors 数量一致，保护 chunk 文本、向量、metadata 的一一对应关系。
	if len(docs) != len(vectors) {
		return nil, fmt.Errorf("docs and vectors length mismatch: %d != %d", len(docs), len(vectors))
	}

	rows := make([]interface{}, 0, len(docs))
	for idx, doc := range docs {
		// metadata 以 JSON 写入 Milvus 的 metadata 字段。
		// 检索结果、父子回填、表格排障、OCR 弱证据判断都会读这里。
		metadata, err := sonic.Marshal(doc.MetaData)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal metadata: %w", err)
		}

		vector := make([]float32, len(vectors[idx]))
		for i, v := range vectors[idx] {
			vector[i] = float32(v)
		}

		row := &FloatVectorSchema{
			ID:       doc.ID,
			Content:  doc.Content,
			Vector:   vector,
			Metadata: metadata,
		}
		rows = append(rows, row)
	}

	return rows, nil
}
```

这两段解释了为什么 chunk metadata 不是“附带信息”。它会跟 content、vector 一起成为 Milvus row 的组成部分。

## 6. 专业字段和设计细节拆解

| 字段 | 人话解释 | 谁写 | 谁读 | 改错后果 |
|---|---|---|---|---|
| `chunking_route` | 路由选中了哪类策略 | `tagChunkingRoute` | 排障、策略评测 | 看不出文档为什么走表格/OCR/结构化分支 |
| `chunking_strategy` | 具体生成或标注 chunk 的策略 | 各策略、`annotateOCRQuality` | 评测、检索侧去重、排障 | 表格 chunk 和普通 chunk 混在一起，策略效果无法比较 |
| `chunking_base_strategy` | OCR 标注前的基础策略 | `annotateOCRQuality` | OCR 策略评测 | 只知道它是 OCR，不知道原本是结构切还是 Markdown 切 |
| `chunking_unit` | chunk 的单位，如 `table`、`block_window` | 各策略 | 父块构建、检索去重、排障 | table 父块策略失效，表格证据可能被当普通段落处理 |
| `child_start_offset` | 子块在规范化 Markdown 的起点 | 各策略、`finalizeChunks` | OCR 置信度、父子块、引用定位 | 页码、父块范围、弱证据都会错位 |
| `child_end_offset` | 子块在规范化 Markdown 的终点 | 各策略、`finalizeChunks` | OCR 置信度、父子块、引用定位 | 同上，常见信号是引用内容和召回内容对不上 |
| `table_ids` | 覆盖的表格 ID | `TableAwareStrategy` | 表格引用、表格排障、父块标题 | 无法确认召回证据来自哪张表 |
| `table_row_count` | 表格行数 | `TableAwareStrategy` | 表格质量排查 | 大表被截断或空表入库时不容易发现 |
| `table_segment_index` | 超长表格拆分后的段序号 | `TableAwareStrategy` | 表格 chunk 排障 | 多段表格顺序不清，召回解释困难 |
| `table_quality_status` | 表格解析质量状态 | `TableAwareStrategy` | 入库质量排查 | 合并单元格、嵌套表等问题没有信号 |
| `ocr_confidence` | chunk 范围内 OCR 平均置信度 | `metadataForBlockWindow`、`annotateOCRQuality` | 生成链路、排障、质量评测 | 低质量扫描件和普通文本没有区别 |
| `weak_evidence` | 是否弱证据 | `annotateOCRQuality` | 生成链路、证据门禁、人工复核 | 模型可能过度相信 OCR 错字 |
| `weak_evidence_reason` | 弱证据原因 | `annotateOCRQuality` | 排障、Review | 只知道弱，不知道为什么弱 |
| `block_ids` | 覆盖哪些解析块 | `metadataForBlockWindow` | PDF/DOCX/HTML 排障 | 很难回到具体版面块定位问题 |
| `block_types` | 覆盖哪些块类型 | `metadataForBlockWindow` | 质量分析、策略评测 | 表格、标题、段落混合问题不可见 |
| `page_start` / `page_end` | chunk 覆盖页码 | 表格策略、结构策略、provenance 标注 | 引用、Admin 排障 | 用户看到答案但不知道证据在第几页 |
| `chunk_id` | chunk 稳定编号 | `finalizeChunks` | Milvus 主键、排障、去重 | 重建后 ID 不稳定，排查和删除变难 |
| `child_id` | 子块编号 | `finalizeChunks` | 父子块链路 | 子块和父块关系不清 |
| `parent_id` | 父块编号 | `finalizeChunks` | 父子回填 | 命中小块后无法扩展上下文 |
| `parent_start_offset` / `parent_end_offset` | 父块在 Markdown 中的范围 | `finalizeChunks` | 父子回填、引用定位 | 回填上下文过短、过长或错段 |
| `parent_child_available` | 父子块是否可用 | `finalizeChunks` | 检索回填、排障 | 不知道是策略没补，还是文档本身不可回填 |
| `parent_build_version` | 父子块构建版本 | `finalizeChunks` | 兼容性检查、回滚 | 新旧父子块协议混用时难以识别 |
| `parent_build_strategy` | 父块构建策略 | `finalizeChunks` | 父子回填、排障 | 表格父块和标题父块行为不可解释 |
| `section_title` | 所在标题 | Markdown 策略、`finalizeChunks` | 召回展示、父块构建 | 检索结果缺上下文标题 |
| `hierarchy_path` | 标题层级路径 | Markdown 策略、`finalizeChunks` | 召回展示、排障 | 多级文档里不知道 chunk 属于哪一节 |
| `normalized_path` | 归一化 sidecar 路径 | 各策略、`finalizeChunks` | 入库排障 | 出问题时无法回看解析后的 Markdown |

这里要区分两组字段：

1. `split_strategy`、`split_version` 更偏入库全局策略，由 `BaseMeta` 带进来。
2. `chunking_strategy`、`chunking_unit` 更偏本次 chunk 是怎么生成的，由 chunking 包内各策略写入。

如果 Review AI 生成代码时看到它把这两组字段混用，就要高度警惕。

## 7. 当时 AI 为什么可能会这样设计

1. 用 `Strategy` 接口让切块逻辑可插拔，新增策略不用改每一个入库入口。
2. 用 router 根据文档结构选择策略，避免所有文件一刀切。
3. 表格单独生成 chunk，因为表格语义经常依赖行列关系，普通字符切分容易拆散表头和单元格。
4. OCR 不直接丢弃，而是标弱证据，保留可用性和风险提示。
5. `finalizeChunks` 统一补齐 ID、offset、父子块和层级元数据，避免各策略重复实现。
6. 在 `Store` 和 `FloatVectorDocumentConverter` 里做 docs/vectors 长度校验，防止 chunk 和 embedding 错位写库。
7. 保留 `normalized_path`、`block_ids`、`page_start` 等排障字段，是为了让线上问题能回到真实文档结构，而不是只看一段孤立文本。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

### 8.1 阅读类 Prompt

```text
请先阅读本项目切块策略实现，不要改代码。重点看：
`backend/internal/milvus/init.go`、
`backend/internal/ragqueue/consumer.go`、
`backend/internal/milvus/chunking/strategy.go`、
`router.go`、`markdown_strategy.go`、`table_strategy.go`、
`ocr_strategy.go`、`structure_strategy.go`、`helpers.go`、
`backend/internal/milvus/storage/indexer.go`、`converter.go`。

请输出：
1. 从 Consumer 到 Milvus 写入的真实链路；
2. StrategyRouter 的匹配顺序；
3. 每种策略写入哪些 metadata；
4. `finalizeChunks` 补齐了哪些字段；
5. chunk content、metadata、embedding vector 如何保持一一对应；
6. 新增策略时不能破坏的测试和排障信号。
```

### 8.2 设计类 Prompt

```text
请为本项目设计一个“代码块感知切块策略”，先不要实现。

要求：
1. 说明它应该排在 table-aware、ocr-aware、structure-aware、markdown 之间的哪个位置；
2. 说明 Match 条件如何判断，不要误伤普通 Markdown；
3. 说明新增 metadata 字段，包括 `chunking_strategy`、`chunking_unit`、offset、代码语言、代码块序号；
4. 说明如何保留 `BaseMeta`、`normalized_path`、父子块字段；
5. 说明它和 embedding 文本的关系，避免向量语义和展示内容不一致；
6. 给出回滚方案和兼容旧 chunk metadata 的方案。
```

### 8.3 实现类 Prompt

```text
请在本项目中实现一个新的 chunking 策略，要求先列出将修改的文件，确认只改 chunking 相关文件和必要测试。

实现要求：
1. 新策略必须实现 `Strategy.Split`；
2. 必须 clone 并保留 `req.BaseMeta`；
3. 必须写入 `child_start_offset`、`child_end_offset`，并保证 UTF-8 边界；
4. 必须调用或等效执行 `finalizeChunks`；
5. 如果生成特殊 chunk，必须写清 `chunking_strategy` 和 `chunking_unit`；
6. 不得破坏 `IndexerService.Store` 中 docs/vectors 一一对应关系；
7. 新增或更新路由测试、策略单测、metadata 单测。
```

### 8.4 Review 类 Prompt

```text
请以代码审查方式检查这次 chunking 改动。请优先找 bug，不要先总结优点。

重点检查：
1. 路由顺序是否导致 table-aware、ocr-aware、structure-aware 被抢占；
2. `BaseMeta`、`normalized_path`、tenant/kb/document/collection 是否保留；
3. offset 是否基于 `NormalizedDocument.ContentMarkdown`，是否处理 UTF-8；
4. 表格 chunk 是否保留表头、行列语义、`table_ids` 和分页信息；
5. OCR 低置信度是否写入 `weak_evidence` 和原因；
6. `finalizeChunks` 是否仍能补齐父子块；
7. Store/Converter 的 docs/vectors 对齐保护是否被绕过；
8. 测试是否覆盖大表格、扫描 PDF、无 blocks fallback、普通 Markdown。
```

### 8.5 测试类 Prompt

```text
请为本项目 chunking 策略补测试。不要写泛泛 RAG 测试，要贴近现有 Go 测试风格。

请至少覆盖：
1. `router_test.go`：第一个匹配策略胜出，默认 Markdown 兜底；
2. `table_strategy_test.go`：表格 chunk 包含 `table_ids`、offset、row count，超长表格会 segment；
3. `ocr_strategy_test.go`：低于阈值写 `weak_evidence=true` 和 `weak_evidence_reason`；
4. `structure_strategy_test.go`：无 blocks 时 fallback，有 blocks 时写 `block_ids`、`page_start/page_end`；
5. `helpers` 相关测试：`parent_id`、`parent_start_offset`、`hierarchy_path` 可用；
6. embedding 写入相关测试：docs 与 vectors 长度不一致必须报错。
```

## 9. 如何检查 AI 写得对不对

| 检查项 | 具体看什么 | 正确信号 | 错误信号 |
|---|---|---|---|
| 路由顺序 | `newDefaultChunkingStrategy` 的 routes | 表格优先，其次 OCR，再结构化，默认 Markdown 兜底 | Markdown 抢在特殊策略前面，导致表格/OCR metadata 缺失 |
| 策略接口 | 是否实现 `Strategy.Split` | 输入 `Request`，输出 `[]*schema.Document` | 新增函数绕开统一接口 |
| BaseMeta | 是否 clone 并保留 | chunk metadata 仍有 tenant/kb/document/collection | 入库后无法按知识库排查或删除 |
| offset | 是否写 `child_start_offset/end_offset` | offset 落在 `ContentMarkdown` 合法范围内 | OCR 置信度为 0、父块范围异常、引用对不上 |
| UTF-8 | 是否使用现有 span/slice helper | 中文不会被截断成乱码 | 中文 chunk 出现非法字符或测试偶发失败 |
| 表格语义 | `buildTableRetrievalContent` 和表格 metadata | 表头、行列、`table_ids`、`table_row_count` 可见 | 只剩零散单元格，问表格公式召回差 |
| OCR 弱证据 | `annotateOCRQuality` | 低置信度 chunk 有 `weak_evidence=true` | 扫描件错字被当强证据 |
| 父子块 | `finalizeChunks` 是否被调用 | 有 `parent_id`、`parent_child_available`、`parent_build_version` | 命中小块后无法回填上下文 |
| embedding 对齐 | `Store` 和 `FloatVectorDocumentConverter` | docs/vectors 数量不一致时报错 | 允许错位写入 Milvus |
| Milvus 字段长度 | 是否分割超长表格或长行 | 大表格生成多个 segment | content 超长导致写库失败 |
| 测试覆盖 | 对应 `_test.go` 是否新增场景 | 普通、表格、OCR、结构化都有测试 | 只测 happy path，没有异常分支 |
| 回滚兼容 | 新字段是否可选 | 旧 metadata 仍可被读取 | 新代码假设字段必有，旧数据检索 panic 或空结果 |

Review 时不要只看“能不能编译”。这个功能最容易出的问题是：能入库，但引用错、表格召回差、OCR 风险不可见、父子块回填失败。

## 10. 常见问题和排障方法

| 现象 | 可能原因 | 查看位置 | 排障信号 | 修复成功的样子 |
|---|---|---|---|---|
| 表格问题召回差 | 没有生成 table-aware chunk，或表格 chunk 没保留表头 | `table_strategy.go`、Milvus metadata | 找不到 `chunking_unit=table`、`table_ids` 为空、`table_row_count=0` | 表格 chunk 可被召回，content 里能看到表头和行语义 |
| 表格 chunk 写库失败 | 表格 content 超过字段长度，未 segment | `splitContentByByteLimit`、`table_segment_index` | 错误里出现 Milvus VarChar 长度或 insert rows 失败 | 超长表格拆成多个 segment，metadata 有 segment 序号 |
| OCR 内容误导回答 | 低置信度未标注弱证据 | `ocr_strategy.go`、`weak_evidence` | `ocr_confidence < 0.8` 但没有 `weak_evidence=true` | 低置信度 chunk 带 `weak_evidence_reason=low_ocr_confidence` |
| OCR 置信度总是缺失 | chunk offset 不覆盖 block，或 block 没 confidence | `child_start_offset`、`child_end_offset`、`doc.Blocks` | `chunkSpan` 为 0，或 blocks 无重叠范围 | offset 指向真实 Markdown 范围，OCR chunk 能算出平均置信度 |
| 引用页码缺失 | 表格/结构策略没有写页码，或 provenance 没标注 | `page_start`、`page_end`、`normalized_path` | metadata 没有页码字段 | chunk metadata 有页码，Admin 或检索日志能展示来源页 |
| 父子回填失败 | `finalizeChunks` 未调用，或 offset 无效 | `parent_id`、`parent_child_available` | `parent_child_available=false` 或 parent 字段缺失 | chunk 有 parent 字段，命中小块后可回填父块 |
| 新策略抢错路由 | Match 条件过宽或路由顺序错误 | `init.go`、`router_test.go` | 普通 Markdown 被新策略命中，`chunking_route` 异常 | 路由测试能证明特殊策略和默认策略边界清晰 |
| chunk 与 embedding 语义不一致 | 修改了 embedding 文本构造但没保留展示内容关系 | `chunkmeta.ResolveEmbeddingText`、`IndexerService.Store` | 召回命中内容和向量语义明显不一致 | embedding 增强文本仍能追溯到同一个 chunk content 和 metadata |
| Milvus 中 metadata 丢字段 | `StripIndexOnlyMetadata` 或 converter 前被误删 | `chunkmeta.StripIndexOnlyMetadata`、`converter.go` | 检索结果没有 `chunking_strategy`、offset、parent 字段 | 长期需要读的字段保留在 JSON metadata |
| 文档无 block 后入库失败 | 结构化策略没有 fallback | `StructureAwareStrategy.Split` | 报 `no valid blocks and no fallback` | 无 block 文档回退 MarkdownStrategy 仍可入库 |

排障时建议按这个顺序查：

1. 先看 `chunking_route`，确认路由有没有走错。
2. 再看 `chunking_strategy` 和 `chunking_unit`，确认 chunk 是怎么生成的。
3. 再看 offset、页码、表格、OCR、父子块字段，定位是哪一层 metadata 缺失。
4. 最后看 `IndexerService.Store` 的 embedding 错误和 Milvus insert 错误，确认是不是写库层问题。

## 11. 本节总结和练习

三个要点：

1. 切块质量直接决定向量检索能不能召回正确证据，但本项目更进一步，把切块策略、metadata、父子块和 embedding 写入串成了同一条链路。
2. 不同文档结构需要不同切块策略，表格要保留行列语义，OCR 要标弱证据，结构化文档要尽量尊重 block。
3. chunk metadata 是 RetrievalOps 的基础，后续排障、引用、父子回填、策略评测都靠它。

练习：

1. 阅读 `backend/internal/milvus/init.go`，画出当前策略匹配顺序，并解释为什么表格要排在 OCR 和结构化之前。
2. 阅读 `backend/internal/milvus/chunking/table_strategy_test.go`，总结表格切块必须满足的验收标准。
3. 阅读 `backend/internal/milvus/chunking/helpers.go`，找出 `finalizeChunks` 写入的父子块字段，并说明每个字段谁会读。
4. 阅读 `backend/internal/milvus/storage/indexer.go` 和 `converter.go`，说明 docs/vectors 为什么必须一一对应。
5. 让 AI 生成一个切块策略变更方案，并要求它给出评测集、回滚方案、metadata 兼容性检查和排障信号；然后用第 9 章表格逐项 Review。
