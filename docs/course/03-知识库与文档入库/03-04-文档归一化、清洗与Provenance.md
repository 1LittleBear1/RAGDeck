# 03-04 文档归一化、清洗与 Provenance

这一节讲解析之后、切块之前的一步：归一化、清洗和来源追踪。它决定了同一份文档每次入库是否稳定，后续引用能不能解释“这段证据来自哪里”。

## 1. 学完这一节你应该能看懂什么

| 能力 | 对应项目文件 |
|---|---|
| 看懂解析结果如何变成稳定 Markdown | `backend/internal/documentparser/canonical/normalizer.go` |
| 看懂归一化前后如何保留审计信息 | `backend/internal/documentparser/types.go`、`backend/internal/documentparser/sidecar.go` |
| 看懂 chunk 如何被标注页码、block、table 来源 | `backend/internal/documentparser/provenance.go` |
| 看懂 Consumer 在哪里调用归一化 | `backend/internal/ragqueue/consumer.go` |
| 看懂切块阶段如何先写入字符偏移 | `backend/internal/milvus/chunking/markdown_strategy.go`、`backend/internal/milvus/chunking/table_strategy.go` |
| 理解清洗对检索质量的影响 | `docs/知识库文件归一化流程讲解稿.md`、`docs/docs_teach/TASK-015-document-cleaning-pipeline.md` |

## 2. 先用业务场景讲清楚它为什么存在

PDF、DOCX、HTML 这类文件进入知识库时，解析器经常会产出“看起来能读，但不适合入库”的 Markdown：

1. 标题被拆成两行，导致按标题切块时边界漂移。
2. 表格的 Markdown 管道符不规范，导致表格 chunk 取不到完整表格。
3. 换行符、空格、全角半角不一致，导致同一内容多次入库产生不同指纹。
4. 页眉、页脚、项目符号噪声混进正文，导致向量表示被无关文本稀释。
5. 解析器能给出 block、table、页码，但如果后续清洗改变了正文位置，来源偏移就可能失真。

如果不处理这些问题，后果不是“文本丑一点”，而是检索、引用和排障都会变差：

| 问题 | 对后续链路的影响 |
|---|---|
| 标题断裂 | Markdown 按标题切块失败，`hierarchy_path` 和 `section_title` 不稳定 |
| 表格 span 不准 | `table_ids`、表格 chunk、表格证据定位都可能错位 |
| 空行和噪声太多 | 向量表示被噪声稀释，召回结果看起来相关但证据弱 |
| 不保存原文 | 无法判断问题来自解析器，还是来自清洗规则 |
| 没有来源偏移 | 引用只能说“来自某文档”，不能说来自哪页、哪块、哪张表 |

所以本项目在解析后增加 `canonical.Normalize`，在切块后补 `AnnotateChunksWithProvenance`。这两个步骤合起来，让“入库正文”稳定，让“证据来源”可追踪。

## 3. 先补齐必须懂的基础概念

### 3.1 归一化

归一化就是把同一种内容稳定地整理成同一种格式。比如把 `\r\n` 和 `\r` 都转成 `\n`，把不规范标题整理成统一标题格式。

本项目里有两个容易混淆的字段：

| 字段 | 含义 | 不能混淆的边界 |
|---|---|---|
| `ContentMarkdownRaw` | 清洗前正文，也就是解析器输出或旧字段中的原始 Markdown | 用来审计、对比、回放，不应该拿它直接切块 |
| `ContentMarkdown` | 清洗后正文，也就是后续切块和向量化真正使用的 Markdown | 下游 chunk 的 `child_start_offset`、`child_end_offset` 都应该对齐它 |

一个简单判断是：排查“清洗有没有误伤”时看 `ContentMarkdownRaw`；排查“检索为什么这样召回”时看 `ContentMarkdown`。

### 3.2 清洗规则

清洗规则是对解析结果做的小步修正。本项目当前规则集中在 `backend/internal/documentparser/canonical/normalizer.go`：

1. `unicode-whitespace`：统一 Unicode 和换行。
2. `parser-noise`：处理解析器带来的行级噪声，例如 `## ·`、`- ·`、`- -`。
3. `heading-cleanup`：规范标题。
4. `heading-continuation-merge`：合并被拆开的标题。
5. `table-span-rebase`：规范 Markdown 表格，并重新计算表格在清洗后正文里的 `MarkdownStart`、`MarkdownEnd`。

这些规则会写进 `CanonicalizationInfo.AppliedRules`。如果线上发现某一批文档召回变差，`AppliedRules` 可以帮助判断是不是某条新规则改变了入库正文。

### 3.3 内容指纹

内容指纹就是把一段文本算成稳定哈希。本项目使用 SHA1 字段做回归判断：

| 字段 | 人话解释 | 项目里的用途 |
|---|---|---|
| `RawSHA1` | 清洗前正文的指纹 | 判断解析器输出有没有变 |
| `CanonicalSHA1` | 清洗后正文的指纹 | 判断真正入库、切块、向量化的输入有没有变 |

如果 `RawSHA1` 没变但 `CanonicalSHA1` 变了，通常说明清洗规则变了。如果两个都变了，通常说明解析器、文件内容或解析配置发生了变化。

### 3.4 Provenance

Provenance 可以理解成“来源追踪”。对一个 chunk 来说，它不只要有正文，还要知道：

1. 来自哪个归一化 sidecar 文件。
2. 对应哪些 block。
3. 覆盖哪些页码。
4. 是否命中表格。
5. OCR 置信度是否偏低。

这些字段最终进入 `chunk.MetaData`，给引用、排障、弱证据判断和后续检索排序使用。注意，Provenance 不负责切块；它依赖切块阶段先写入 `child_start_offset` 和 `child_end_offset`，再用这两个偏移回查 `normalized.Blocks`、`normalized.Tables`。

## 4. 本项目真实功能链路总览

### 4.0 DDD 重构后的归一化边界

Document 上下文负责“何时归一化、归一化结果交给谁”，`documentparser` 负责“如何解析、清洗并保留来源信息”。这是一层应用编排加一层基础设施实现，而不是两套重复链路。

| 责任 | 当前代码 |
|---|---|
| 入库编排 | `backend/internal/contexts/document/application/ingest_service.go` |
| 归一化领域端口 | `backend/internal/contexts/document/domain/ports.go` |
| 适配现有解析器 | `backend/internal/contexts/document/infrastructure/normalizer_adapter.go` |
| Canonical 规范化 | `backend/internal/documentparser/canonical/normalizer.go` |
| Provenance 与 sidecar | `backend/internal/documentparser/provenance.go`、`sidecar.go` |
| Consumer 生命周期 | `backend/internal/ragqueue/consumer.go` |

```mermaid
flowchart TD
  A[Consumer 已认领任务] --> B[IngestDocumentService.Ingest]
  B --> C[DocumentNormalizer.Normalize]
  C --> D[NormalizerAdapter]
  D --> E[documentparser 解析与 Canonical 清洗]
  E --> F[正文 + Provenance + normalizedPath]
  F --> G[应用层继续切块]
```

排障和 AI 代码审查必须同时检查两层：若 `normalizer_adapter.go` 的字段转换丢失，即使 `provenance.go` 正确，来源信息也可能无法进入后续切片；若 Canonical 清洗规则错误，DDD 应用层也无法补救。建议按 `consumer.go` → `ingest_service.go` → `normalizer_adapter.go` → `documentparser/canonical/normalizer.go` → `provenance.go` 阅读。

### 4.1 清洗与来源追踪架构图

```mermaid
flowchart TD
  A[文件入库任务<br/>ragqueue consumer] --> B[解析器输出<br/>NormalizedDocument]
  B --> C[canonical.Normalize<br/>确定性清洗]
  C --> D[SaveNormalizedSidecar<br/>保存 .normalized.json]
  C --> E[chunking strategy<br/>按清洗后 Markdown 切块]
  D --> F[normalized_path<br/>写入 base metadata]
  E --> G[child_start_offset / child_end_offset<br/>切块阶段先写]
  G --> H[AnnotateChunksWithProvenance<br/>补 block/table/page/OCR]
  F --> H
  H --> I[chunk.MetaData<br/>进入向量库和检索结果]
```

这张图要抓住两个顺序：

1. `ContentMarkdown` 先稳定下来，后续偏移才有意义。
2. `normalized_path` 先保存进 metadata，线上结果才能回放到当时的规范化 JSON。

### 4.2 清洗规则流水线

```mermaid
flowchart LR
  A[raw Markdown<br/>ContentMarkdownRaw 或旧 ContentMarkdown] --> B[unicode-whitespace<br/>统一换行和 Unicode]
  B --> C[parser-noise<br/>清理解析器行级噪声]
  C --> D[heading-cleanup<br/>规范标题]
  D --> E[heading-continuation-merge<br/>合并断裂标题]
  E --> F[blankLines.Trim<br/>压缩多余空行]
  F --> G[NormalizeMarkdownPipeTables<br/>规范表格]
  G --> H[table-span-rebase<br/>重算 table offset]
  H --> I[ContentMarkdown<br/>切块和向量化输入]
```

这条流水线不是随意美化文本。每一步都要保证“同一输入多次运行结果一致”，否则 `CanonicalSHA1` 会反复变化，切块结果也会漂移。

### 4.3 Raw -> Canonical -> SHA -> sidecar

```mermaid
sequenceDiagram
  participant Consumer as ragqueue consumer
  participant Parser as parser/provider
  participant Canonical as canonical.Normalize
  participant Sidecar as SaveNormalizedSidecar
  participant Chunking as chunking manager

  Consumer->>Parser: 读取文件并解析为 NormalizedDocument
  Parser-->>Consumer: ContentMarkdown / Blocks / Tables
  Consumer->>Canonical: Normalize(doc)
  Canonical-->>Consumer: ContentMarkdownRaw + ContentMarkdown + RawSHA1 + CanonicalSHA1
  Consumer->>Sidecar: 保存 file.normalized.json
  Sidecar-->>Consumer: normalizedPath
  Consumer->>Chunking: Document + BaseMeta + NormalizedPath
```

这里最关键的是 `CanonicalSHA1` 和 `normalized_path` 的组合：前者说明“这次实际入库的正文是什么版本”，后者说明“这份正文保存在什么地方可以回放”。

### 4.4 从字符偏移到引用来源流程图

```mermaid
flowchart TD
  A[chunking strategy<br/>按 ContentMarkdown 切块] --> B[写入 child_start_offset / child_end_offset]
  B --> C[AnnotateChunksWithProvenance]
  C --> D[overlappingBlocks<br/>匹配 block.MarkdownStart/End]
  C --> E[overlappingTables<br/>匹配 table.MarkdownStart/End]
  D --> F[block_ids<br/>page_start/page_end<br/>ocr_confidence]
  E --> G[table_ids]
  F --> H[检索结果可解释来源]
  G --> H
```

`block.MarkdownStart/End` 和 `table.MarkdownStart/End` 必须对齐清洗后的 `ContentMarkdown`。如果清洗后没有重算表格 span，表格来源就会指向旧位置。

### 4.5 Provenance 偏移失败和降级路径

```mermaid
flowchart TD
  A[进入 AnnotateChunksWithProvenance] --> B{normalized 是否为空}
  B -- 是 --> C[直接返回<br/>不写来源字段]
  B -- 否 --> D[保证 chunk.MetaData 存在]
  D --> E[先写 normalized_path]
  E --> F[读取 child_start_offset / child_end_offset]
  F --> G{end < start?}
  G -- 是 --> H[end 降级为 start<br/>避免负范围继续扩散]
  G -- 否 --> I[保持原范围]
  H --> J[匹配 block/table]
  I --> J
  J --> K{有重叠来源?}
  K -- 是 --> L[写 block_ids/table_ids/page/OCR]
  K -- 否 --> M[只保留 normalized_path 和已有 chunk 元数据]
```

这个降级设计很朴素但重要：来源偏移不完整时，不强行编造页码或表格 ID。下游至少还能靠 `normalized_path` 回放 sidecar，而不会拿错误页码误导用户。

## 5. 本项目核心代码精读

### 5.1 归一化主函数

文件：`backend/internal/documentparser/canonical/normalizer.go`

下面只保留 `Normalize` 主链路，省略的辅助函数会在后面拆开讲。

```go
// Normalize 位于“解析完成 -> 切块入库”之间，是文档入库链路的 canonical 入口。
// 下游 chunking strategy 只应该消费 out.ContentMarkdown；如果这里输出不稳定，
// child_start_offset、table MarkdownStart/End、CanonicalSHA1 都会跟着漂移。
func Normalize(doc *documentparser.NormalizedDocument) (*documentparser.NormalizedDocument, error) {
	// 防御 nil 输入：consumer 会把这个错误转成 parse/normalize 失败，
	// 并尝试写 normalized.error.json；如果这里静默放过，下游会在切块阶段报更难定位的错。
	if doc == nil {
		return nil, fmt.Errorf("normalized document is nil")
	}

	// ContentMarkdownRaw 是审计用原文。旧解析器可能只填 ContentMarkdown，
	// 所以这里用 ContentMarkdown 兜底生成 raw，避免升级链路时丢掉清洗前版本。
	raw := doc.ContentMarkdownRaw
	if raw == "" {
		raw = doc.ContentMarkdown
	}

	// 空正文不能进入后续切块和向量化。否则会产生空 chunk，
	// CanonicalSHA1 虽然能算出来，但对检索没有意义，还会污染入库统计。
	if strings.TrimSpace(raw) == "" {
		return nil, fmt.Errorf("normalized markdown content is empty")
	}

	applied := make([]string, 0)
	warnings := make([]string, 0)
	content := raw

	// 每条规则都是确定性的小变换；AppliedRules 会进入 sidecar，
	// 排查 CanonicalSHA1 变化时可以看到到底是哪类清洗动过正文。
	content = applyRule(content, normalizeUnicodeAndLineEndings, "unicode-whitespace", &applied)
	content = applyRule(content, normalizeLineNoise, "parser-noise", &applied)
	content = applyRule(content, normalizeHeadings, "heading-cleanup", &applied)
	content = applyRule(content, normalizeHeadingContinuations, "heading-continuation-merge", &applied)

	// 空行压缩影响切块边界，但当前实现没有把它单独记为 AppliedRules。
	// 如果以后改成显式规则，需要补回归测试，避免 CanonicalSHA1 无法解释地变化。
	content = strings.TrimSpace(blankLines.ReplaceAllString(content, "\n\n"))

	// 表格清洗必须同时重算 table MarkdownStart/MarkdownEnd。
	// TableAwareStrategy 和 Provenance 都依赖这些 offset；只改正文不改 offset 会让 table_ids 指错位置。
	content, tables := normalizeTablesAndSpans(content, doc.Tables, &applied)

	// out 保留解析器给出的 Source、Blocks、Quality、Extractor 等信息，
	// 只替换 canonical 相关字段，避免破坏 provider 侧已经产出的结构信息。
	out := *doc
	out.ContentMarkdownRaw = raw
	out.ContentMarkdown = content
	out.Tables = tables
	out.Canonicalization = documentparser.CanonicalizationInfo{
		Version:      Version,
		AppliedRules: uniqueStrings(applied),
		Warnings:     warnings,

		// RawSHA1 用来判断解析器输出是否变化；CanonicalSHA1 用来判断真正入库文本是否变化。
		// 改错后果：如果两者混用，回归排障会误判问题来自解析还是清洗。
		RawSHA1:       sha1Hex(raw),
		CanonicalSHA1: sha1Hex(content),
	}
	return &out, nil
}
```

这段代码的输入是解析器输出的 `NormalizedDocument`，输出是更稳定的 `NormalizedDocument`。它不是重新解析文件，而是把已解析 Markdown 做确定性整理，并把“清洗前”和“清洗后”同时保存下来。

### 5.2 表格 offset 重算

文件：`backend/internal/documentparser/canonical/normalizer.go`

```go
// normalizeTablesAndSpans 位于 canonical 流水线末尾。
// 它处理的是“清洗后 Markdown 里的表格位置”，不是原始 PDF 表格坐标。
// 下游 TableAwareStrategy、AnnotateChunksWithProvenance 都会读取 MarkdownStart/MarkdownEnd。
func normalizeTablesAndSpans(content string, existing []documentparser.NormalizedTable, applied *[]string) (string, []documentparser.NormalizedTable) {
	// NormalizeMarkdownPipeTables 会重新解析清洗后的 Markdown 表格。
	// 如果没有解析到表格，函数降级返回原 tables，避免凭空删除 provider 给出的结构信息。
	normalized, parsed := documentparser.NormalizeMarkdownPipeTables(content)
	if len(parsed) == 0 {
		return content, existing
	}

	// 只要正文被规范化，或者新旧 span 不一致，就记录 table-span-rebase。
	// 这个规则名是排查 table_ids、表格 chunk 错位时的第一条线索。
	if normalized != content || tableSpansChanged(existing, parsed) {
		*applied = append(*applied, "table-span-rebase")
	}

	// parsed 提供新的 MarkdownStart/End，existing 保留 ID、页码、质量等解析器元数据。
	// 改错后果：如果直接丢掉 existing，后续 page_start 和 table_quality_status 会变少。
	return normalized, mergeTableMetadata(existing, parsed)
}
```

这里的核心边界是：表格 offset 不是文件坐标，也不是 PDF 页内坐标，而是清洗后 `ContentMarkdown` 里的字符范围。只要 `ContentMarkdown` 改了，表格 span 就必须跟着校准。

### 5.3 记录清洗审计信息

文件：`backend/internal/documentparser/types.go`

```go
// CanonicalizationInfo 是 sidecar 里的清洗审计信息。
// 它不直接参与向量检索，但会支撑回归、排障和线上结果回放。
type CanonicalizationInfo struct {
	// Version 标识清洗规则版本；升级规则时要靠它判断新旧 sidecar 是否可比较。
	Version string `json:"version,omitempty"`

	// AppliedRules 记录本次真正改变过文本或 span 的规则。
	// 如果缺少它，CanonicalSHA1 变化时很难知道是哪条规则造成的。
	AppliedRules []string `json:"applied_rules,omitempty"`

	// Warnings 预留给降级或可疑清洗提示。
	// 当前 normalizer 初始化了 warnings，但还没有写入具体警告。
	Warnings []string `json:"warnings,omitempty"`

	// RawSHA1 对应 ContentMarkdownRaw，CanonicalSHA1 对应 ContentMarkdown。
	// 下游人类排障会用这两个字段区分“解析变了”还是“清洗变了”。
	RawSHA1       string `json:"raw_sha1,omitempty"`
	CanonicalSHA1 string `json:"canonical_sha1,omitempty"`
}
```

`RawSHA1` 和 `CanonicalSHA1` 的价值是：你可以判断“原始解析内容有没有变”和“清洗后的入库内容有没有变”。这对回归测试非常重要。

### 5.4 Consumer 调用归一化和 sidecar

文件：`backend/internal/ragqueue/consumer.go`

`extractNormalizedKnowledgeDocument` 会先根据文件类型走本地解析或 provider 解析，然后执行归一化和 sidecar 保存：

```go
// 这段位于入库 consumer 的解析阶段末尾。
// 只有 canonical.Normalize 成功后，后续 chunking 才能拿到稳定的 ContentMarkdown。
doc, err = canonical.Normalize(doc)
if err != nil {
	// 归一化失败时写 error sidecar，给排障保留错误码、阶段、页码等信息。
	// 改错后果：如果直接返回而不写 sidecar，线上只能看到“入库失败”，很难回放失败输入。
	_, _ = documentparser.SaveErrorSidecar(ctx, filePath, buildParseErrorSidecar(err))
	return nil, "", err
}

// normalized sidecar 是“本次入库实际文本”的落盘版本。
// 返回的 sidecarPath 会继续写入 normalized_path，给 chunk metadata 和线上检索结果回放使用。
sidecarPath, err := documentparser.SaveNormalizedSidecar(ctx, filePath, doc)
if err != nil {
	return nil, "", err
}
return doc, sidecarPath, nil
```

`sidecarPath` 会成为后续 `normalized_path`。这样排障时可以从向量结果反查当时入库使用的规范化文档。

### 5.5 切块阶段写入字符偏移

文件：`backend/internal/milvus/chunking/markdown_strategy.go`

```go
// splitMarkdownByHeadingStructure 是 Markdown 结构切块路径。
// Provenance 不负责产生 offset；它依赖这里先把清洗后 ContentMarkdown 的范围写进 metadata。
meta := cloneMetadata(req.BaseMeta)
meta["chunking_strategy"] = StrategyMarkdown
meta["chunking_unit"] = markdownChunkingUnit(section.title)

// child_start_offset / child_end_offset 对齐 req.Document.ContentMarkdown。
// 下游 AnnotateChunksWithProvenance 会用这两个值匹配 normalized.Blocks 和 normalized.Tables。
// 改错后果：如果这里改成相对 chunk 的位置，block_ids、page_start、table_ids 都会错位。
meta["child_start_offset"] = segment.start
meta["child_end_offset"] = segment.end

// normalized_path 让每个 chunk 都能回到保存下来的 canonical sidecar。
// 即使后续 block/table 匹配失败，排障人员仍然可以用这个路径回放入库文本。
if req.NormalizedPath != "" {
	meta["normalized_path"] = req.NormalizedPath
}
```

这个片段解释了为什么 `ContentMarkdown` 必须稳定：offset 是相对于清洗后正文的，不是相对于原 PDF，也不是相对于 `ContentMarkdownRaw`。

### 5.6 Provenance 标注

文件：`backend/internal/documentparser/provenance.go`

```go
// AnnotateChunksWithProvenance 位于切块之后、向量入库之前。
// 它把 chunk 的 canonical 文本范围翻译成 block/page/table/OCR 元数据。
func AnnotateChunksWithProvenance(chunks []*schema.Document, normalized *NormalizedDocument, normalizedPath string) {
	// normalized 为空时无法匹配来源，只能降级返回。
	// 这里不伪造 page_start 或 table_ids，避免后续引用展示错误来源。
	if normalized == nil {
		return
	}
	for _, chunk := range chunks {
		if chunk == nil {
			continue
		}
		if chunk.MetaData == nil {
			chunk.MetaData = map[string]interface{}{}
		}

		// normalized_path 是最基础的回放线索。
		// 即使 block/table offset 匹配不到，下游仍能靠它找到 .normalized.json。
		chunk.MetaData["normalized_path"] = normalizedPath

		// 这两个 offset 由 chunking strategy 写入，必须对齐 ContentMarkdown。
		// readIntMetadata 兼容 int/int64/float64，是为了适配不同 metadata 序列化路径。
		start := readIntMetadata(chunk.MetaData, "child_start_offset")
		end := readIntMetadata(chunk.MetaData, "child_end_offset")

		// 偏移异常时降级为零长度范围，避免 end < start 继续污染 rangesOverlap 判断。
		// 改错后果：如果不处理，异常 offset 可能误命中不相关 block/table。
		if end < start {
			end = start
		}

		// block 匹配提供 block_ids、页码范围和 OCR 平均置信度。
		// 引用展示、弱证据判断和排障都依赖这些字段。
		blockIDs, pageStart, pageEnd, confidence := overlappingBlocks(normalized.Blocks, start, end)
		if len(blockIDs) > 0 {
			chunk.MetaData["block_ids"] = blockIDs
		}
		if pageStart > 0 {
			chunk.MetaData["page_start"] = pageStart
			chunk.MetaData["page_end"] = pageEnd
		}
		if confidence > 0 {
			chunk.MetaData["ocr_confidence"] = confidence
		}

		// table 匹配依赖 normalizeTablesAndSpans 重算后的 table MarkdownStart/End。
		// 如果 table offset 没更新，table_ids 会指错表，表格证据就会误导回答。
		tableIDs := overlappingTables(normalized.Tables, start, end)
		if len(tableIDs) > 0 {
			chunk.MetaData["table_ids"] = tableIDs
		}
	}
}
```

这段代码把“chunk 的字符范围”和“解析器给出的 block/table 范围”关联起来。输入是 chunk 的偏移，输出是可用于引用和排障的元数据。

## 6. 专业字段和设计细节拆解

| 字段 | 人话解释 | 谁写 | 谁读 | 改错后果 |
|---|---|---|---|---|
| `ContentMarkdownRaw` | 清洗前正文 | `canonical.Normalize`，从 `doc.ContentMarkdownRaw` 或旧 `ContentMarkdown` 兜底 | 人工排障、sidecar 回放、回归对比 | 丢失后无法判断清洗是否误伤，只能看到清洗后结果 |
| `ContentMarkdown` | 清洗后正文 | `canonical.Normalize` | `MarkdownStrategy`、`TableAwareStrategy`、向量化链路 | 如果不稳定，chunk offset、向量内容、`CanonicalSHA1` 都会漂移 |
| `Canonicalization.Version` | 清洗规则版本 | `canonical.Normalize` | 回归检查、sidecar 对比 | 规则升级后无法区分新旧规范化结果 |
| `AppliedRules` | 实际触发过的清洗规则 | `applyRule`、`normalizeTablesAndSpans` | 回归排障、清洗误伤定位 | `CanonicalSHA1` 变了也不知道是哪类规则造成的 |
| `Warnings` | 清洗降级或可疑情况提示 | 目前 normalizer 预留字段 | 未来排障、审计 | 如果未来有降级却不写，线上只能靠现象猜原因 |
| `RawSHA1` | 原始内容指纹 | `canonical.Normalize` | 回归测试、解析器升级对比 | 和 `CanonicalSHA1` 混用会误判问题来自解析还是清洗 |
| `CanonicalSHA1` | 清洗后内容指纹 | `canonical.Normalize` | 入库回归、sidecar 对比、切块稳定性检查 | 算错会让“实际入库内容是否变化”的判断失效 |
| `normalized_path` | 规范化 sidecar 路径 | `consumer` 写入 base metadata，`AnnotateChunksWithProvenance` 再写到 chunk | 检索排障、线上结果回放 | 缺失后无法从向量库结果反查 `.normalized.json` |
| `child_start_offset` / `child_end_offset` | chunk 在 `ContentMarkdown` 里的字符范围 | `MarkdownStrategy`、`TableAwareStrategy` 等切块策略 | `AnnotateChunksWithProvenance`、检索去重和排序逻辑 | 如果写成 raw 或 chunk 内相对位置，block/page/table 全部可能错位 |
| `block_ids` | chunk 覆盖的结构块 ID | `AnnotateChunksWithProvenance` | 引用展示、调试、弱证据分析 | 错误 block 会让“证据来自哪里”的解释失真 |
| `table_ids` | chunk 命中的表格 ID | `AnnotateChunksWithProvenance` 或表格切块策略 | 表格证据展示、表格 chunk 排障 | 表格 offset 错会把 chunk 绑定到错误表格 |
| `page_start` / `page_end` | chunk 覆盖的页码范围 | `AnnotateChunksWithProvenance`，表格策略也可直接写 | 引用展示、用户定位原文 | 页码错比没有页码更危险，会误导用户查错页面 |
| `ocr_confidence` | 命中 block 的平均 OCR 置信度 | `overlappingBlocks` | 弱证据判断、OCR 质量排障 | 缺失或算错会让低质量 OCR 证据被当成强证据 |
| `MarkdownStart` / `MarkdownEnd` | block/table 在清洗后 Markdown 里的范围 | 解析器先写，`normalizeTablesAndSpans` 会重算表格范围 | Provenance、表格切块、表格证据定位 | 清洗后不重算会导致来源匹配偏移 |

这里最容易犯的错，是把 `ContentMarkdownRaw` 和 `ContentMarkdown` 的偏移混在一起。只要下游使用的是清洗后正文，所有 block/table offset 和 chunk offset 都必须对齐清洗后的 `ContentMarkdown`。

## 7. 当时 AI 为什么可能会这样设计

1. 把清洗做成确定性函数，减少同文档多次入库的不稳定。
2. 保留 raw 和 canonical 两份正文与两份指纹，方便判断问题来自解析还是清洗。
3. 把 sidecar 路径写入 metadata，让线上结果可回放，不必只靠向量库里的片段猜原因。
4. 用字符偏移关联 block/table，而不是只靠文本匹配，减少相似段落造成的误配。
5. 让 provenance 失败时降级保守：能写 `normalized_path` 就先写，不编造不存在的页码、表格或 OCR 置信度。
6. 把页码、表格、OCR 质量进入 chunk metadata，为后续 Citation、Evidence Gate、排障界面留基础。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

### 8.1 阅读类 Prompt

```text
请先阅读本项目文档归一化和 Provenance 链路，不要改代码。
重点文件：
`backend/internal/documentparser/canonical/normalizer.go`
`backend/internal/documentparser/provenance.go`
`backend/internal/documentparser/sidecar.go`
`backend/internal/milvus/chunking/markdown_strategy.go`
`backend/internal/milvus/chunking/table_strategy.go`
`backend/internal/ragqueue/consumer.go`

请输出：
1. 解析结果如何进入 `canonical.Normalize`。
2. `ContentMarkdownRaw` 与 `ContentMarkdown` 的边界。
3. `RawSHA1` 与 `CanonicalSHA1` 分别用于判断什么变化。
4. `normalized_path` 从哪里产生、写到哪里、谁读取。
5. `child_start_offset` / `child_end_offset` 如何匹配 block/table/page。
```

### 8.2 设计类 Prompt

```text
请为 canonical normalizer 设计一个“页眉页脚噪声清理”规则，先不要实现。
设计必须贴合当前项目：
1. 说明规则应该放在现有清洗流水线的哪个位置。
2. 说明是否会改变 `ContentMarkdown`，以及是否需要记录新的 `AppliedRules`。
3. 说明如何避免误伤合同编号、章节编号、表格单元格内容。
4. 说明对 `CanonicalSHA1`、`normalized_path`、block/table offset 的影响。
5. 给出回滚方案和最小测试样例。
```

### 8.3 实现类 Prompt

```text
请在当前项目中实现一个新的 canonical 清洗规则，但只修改 normalizer 相关代码和测试。
实现前先列出将修改的函数、字段契约和测试文件。

必须保证：
1. `ContentMarkdownRaw` 保持清洗前正文，不被新规则覆盖。
2. `ContentMarkdown` 是新规则后的唯一切块输入。
3. 如果正文发生变化，要能通过 `AppliedRules` 解释。
4. 如果规则影响表格 Markdown，必须确认 `table-span-rebase` 后的 `MarkdownStart/MarkdownEnd` 仍对齐。
5. 不要破坏 `CanonicalSHA1` 的稳定性和 `Normalize` 的幂等性。
```

### 8.4 Review 类 Prompt

```text
请 review 这次文档归一化/Provenance 改动，按风险排序输出问题。
重点检查：
1. 是否混淆了 `ContentMarkdownRaw` 和 `ContentMarkdown`。
2. `CanonicalSHA1` 是否仍然对应清洗后的正文。
3. `normalized_path` 是否仍能从 consumer 传到 chunk metadata。
4. `child_start_offset` / `child_end_offset` 是否仍对齐 `ContentMarkdown`。
5. block/table offset 匹配失败时是否保守降级，而不是写入错误页码或表格 ID。
6. 是否补了 normalizer、sidecar、provenance、chunking 相关测试。
```

### 8.5 测试类 Prompt

```text
请为本项目的文档归一化与 Provenance 链路补测试方案，并优先使用现有测试风格。
请覆盖：
1. `ContentMarkdownRaw` 为空时从 `ContentMarkdown` 兜底。
2. 同一文档连续 `Normalize` 两次保持幂等，`CanonicalSHA1` 不漂移。
3. 表格 Markdown 被规范化后，`MarkdownStart/MarkdownEnd` 能切出正确表格。
4. chunk 有 `child_start_offset/end` 时，能写入 `block_ids`、`page_start/page_end`、`table_ids`。
5. `end < start` 或没有重叠 block/table 时，Provenance 是否按当前设计降级。
6. consumer 解析或归一化失败时是否写 error sidecar。
```

## 9. 如何检查 AI 写得对不对

| 检查项 | 具体检查方法 | 排障信号 |
|---|---|---|
| 是否保留 `ContentMarkdownRaw` | 看 `Normalize` 是否先取 raw，再写回 `out.ContentMarkdownRaw` | sidecar 里只有清洗后正文，看不出误伤来源 |
| 是否保持 `ContentMarkdown` 是唯一切块输入 | 看 `MarkdownStrategy` 是否读取 `req.Document.ContentMarkdown` | chunk 内容和 sidecar canonical 正文对不上 |
| 是否记录清洗版本和规则 | 看 `Canonicalization.Version`、`AppliedRules` 是否写入 | `CanonicalSHA1` 变化但不知道哪条规则触发 |
| 是否保持归一化幂等 | 连续调用两次 `Normalize`，比较第二次输出和指纹 | 同一文档反复入库产生不同 chunk |
| 是否正确区分 `RawSHA1` 和 `CanonicalSHA1` | 检查 `RawSHA1` 用 raw，`CanonicalSHA1` 用 content | 解析器没变却被误判为解析变化，或清洗变化被漏掉 |
| 是否重新计算表格 span | 看 `normalizeTablesAndSpans` 是否调用 `NormalizeMarkdownPipeTables` 并 merge metadata | `table_ids` 错位，表格 chunk 切不到完整表格 |
| 是否保留表格已有元数据 | 看 `mergeTableMetadata` 是否保留 ID、Page、Quality | 表格有内容但没有页码或质量状态 |
| 是否写入 `normalized_path` | 看 consumer base metadata 和 provenance 都是否写入 | 检索结果无法反查 `.normalized.json` |
| `child_start_offset/end` 是否对齐 canonical 正文 | 用 offset 从 `ContentMarkdown` 截取，检查是否等于 chunk 所属片段 | page/table/block 来源明显漂移 |
| Provenance 是否保守降级 | 检查 `normalized == nil`、`end < start`、无重叠时的行为 | 出现凭空页码、空表格 ID 或错误 OCR 置信度 |
| 是否覆盖 error sidecar | 检查解析或归一化失败路径是否调用 `SaveErrorSidecar` | 失败任务没有 `.normalized.error.json`，无法定位阶段 |
| 是否补测试 | 看 `normalizer_test.go`、`provenance_test.go`、chunking tests 是否覆盖新规则 | 规则改动只能靠人工看，回归容易漏 |

Review 时要特别警惕一种“看起来更简洁”的改动：把 `ContentMarkdownRaw` 删除，只保留 `ContentMarkdown`。这会让代码短一点，但会直接丢掉审计能力。

## 10. 常见问题和排障方法

| 现象 | 可能原因 | 查看位置 | 排障信号 | 修复成功的样子 |
|---|---|---|---|---|
| 切块后标题怪异 | `heading-cleanup` 或 `heading-continuation-merge` 没覆盖新解析形态 | `normalizeHeadings`、`normalizeHeadingContinuations`、对应测试 | `AppliedRules` 没出现标题规则，或标题仍被拆成两个 chunk | 标题稳定、不丢编号，`hierarchy_path` 更连续 |
| 同一文件反复入库 chunk 数量不同 | 清洗规则非幂等，或空行/标题规则每次继续改变正文 | `normalizer_test.go` 的幂等测试、`CanonicalSHA1` | 第一次和第二次 `CanonicalSHA1` 不同 | 连续 Normalize 两次结果一致 |
| 表格 chunk 找不到正文 | 表格 Markdown 规范化后没有重算 span | `normalizeTablesAndSpans`、`table_strategy.go` | `MarkdownStart/End` 截出来不是完整表格 | `MarkdownStart/End` 能从 `ContentMarkdown` 切出表格 |
| `table_ids` 指向错误表格 | `child_start_offset/end` 或 table `MarkdownStart/End` 不在同一文本坐标系 | `markdown_strategy.go`、`table_strategy.go`、`provenance.go` | chunk 正文和 `table_ids` 对应表格内容不一致 | chunk 命中的 `table_ids` 与正文表格一致 |
| 引用没有页码 | 解析器没有 block 页码、chunk offset 没写、或 block 没有重叠 | `normalized.Blocks`、`AnnotateChunksWithProvenance` | 有 `normalized_path`，但没有 `page_start/page_end` | 有 block 重叠时写入正确页码；没有重叠时不伪造页码 |
| `ocr_confidence` 缺失 | block 没有 `Confidence`，或 chunk 没命中 block | `overlappingBlocks`、provider 输出 sidecar | `block_ids` 为空，或 block confidence 都是 0 | 命中有置信度的 block 时写入平均值 |
| 清洗后内容丢失 | 新规则误伤业务术语、编号或表格内容 | 对比 `ContentMarkdownRaw` 和 `ContentMarkdown` | `RawSHA1` 不变但 `CanonicalSHA1` 变了，正文少了业务词 | 只减少噪声，不删除有效正文 |
| 入库失败但没有规范化结果 | 解析或归一化失败，走了 error sidecar | `extractNormalizedKnowledgeDocument`、`.normalized.error.json` | 只有 `.normalized.error.json`，没有 `.normalized.json` | error sidecar 能说明错误阶段，修复后生成 normalized sidecar |
| 检索结果无法回放 | `normalized_path` 没传入 base metadata 或 chunk metadata | `consumer.go`、`AnnotateChunksWithProvenance` | chunk metadata 里没有 `normalized_path` | 每个 chunk 至少带有 `normalized_path` |

排障时建议按这个顺序看：先看 `normalized_path` 找 sidecar，再看 `Canonicalization` 判断清洗是否改变正文，再用 `child_start_offset/end` 从 `ContentMarkdown` 截取片段，最后检查 block/table 的 `MarkdownStart/End` 是否与这个片段重叠。

## 11. 本节总结和练习

三个要点：

1. 清洗不是美化文本，而是让入库输入稳定、可审计。
2. Provenance 让 chunk 能说清楚自己来自哪页、哪个 block、哪个表格。
3. `ContentMarkdownRaw`、`ContentMarkdown`、`CanonicalSHA1`、`normalized_path` 和 offset 坐标系必须一起看，不能拆开理解。

练习：

1. 阅读 `backend/internal/documentparser/canonical/normalizer.go`，列出当前所有 `applied_rules`，并说明每条规则会不会改变 `CanonicalSHA1`。
2. 阅读 `backend/internal/milvus/chunking/markdown_strategy.go`，解释 `child_start_offset` 是如何从清洗后 `ContentMarkdown` 得到的。
3. 阅读 `backend/internal/documentparser/provenance.go`，解释 `child_start_offset`、`block_ids`、`page_start` 和 `table_ids` 的关系。
4. 找一个包含表格的测试样例，验证 `MarkdownStart/End` 能从 `ContentMarkdown` 切出完整表格。
5. 让 AI 设计一个清洗规则，然后要求它给出“不会误伤业务术语、不会破坏 table offset、不会让 Normalize 非幂等”的测试样例。
