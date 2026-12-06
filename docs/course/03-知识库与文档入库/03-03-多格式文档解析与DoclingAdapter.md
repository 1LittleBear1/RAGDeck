# 03-03 多格式文档解析与 Docling Adapter

这一节讲“解析”。上传后的文件还不能直接切块，因为 PDF、DOCX、HTML、Markdown、TXT 的结构差异很大。解析层的任务，是把不同格式尽量转换成统一的 `NormalizedDocument`，再交给规范化、切块、向量化和检索链路。

注意：这一节不是泛讲 RAG，而是精读本项目里“源文件如何变成可切块的统一文档”的真实代码。

## 1. 学完这一节你应该能看懂什么

| 能力 | 对应项目文件 |
|---|---|
| 看懂本地解析和远程 provider 解析的边界 | `backend/internal/ragqueue/consumer.go`、`backend/internal/documentparser/types.go`、`backend/internal/documentparser/local.go` |
| 看懂 HTTP Provider 如何调用独立解析服务 | `backend/internal/documentparser/provider.go`、`backend/internal/documentparser/http_provider.go` |
| 看懂 parser-provider 服务如何暴露 `/parse` | `backend/internal/parserprovider/server.go`、`backend/cmd/parser-provider/main.go` |
| 看懂 Docling Adapter 如何把 Docling 输出转成统一结构 | `backend/internal/parserprovider/docling.go` |
| 看懂统一解析结果的数据结构 | `backend/internal/documentparser/types.go` |
| 看懂解析结果被谁继续读取 | `backend/internal/documentparser/canonical/normalizer.go`、`backend/internal/milvus/chunking/router.go`、`backend/internal/milvus/chunking/table_strategy.go`、`backend/internal/milvus/chunking/structure_strategy.go` |

## 2. 先用业务场景讲清楚它为什么存在

同样是一份“产品计费说明”，它可能以几种形式出现：

1. Markdown 文档，标题和表格已经比较清楚。
2. PDF 文档，分页、表格、页眉页脚都需要识别。
3. DOCX 文档，段落、标题、表格来自 Office 结构。
4. HTML 页面，正文前可能有导航、面包屑、摘要和广告块。

如果用同一套简单字符串读取逻辑处理它们，检索质量会很差：

| 文件类型 | 简单读取的问题 | 在本项目里的后果 |
|---|---|---|
| PDF | 可能丢表格、页码、扫描页置信度 | `MatchHasTables`、`MatchOCRAware` 无法正确路由，切块变成普通 Markdown |
| DOCX | 可能丢标题层级和表格结构 | `StructureAwareStrategy` 没有 `Blocks` 可用，只能 fallback |
| HTML | 可能丢第一段正文或把导航混入正文 | `ContentMarkdown` 证据正文不完整，引用和向量召回都受影响 |
| Markdown | 表格格式可能不规范 | `Tables` 缺失，表格专用切块不会生成 |

所以项目把解析层抽象出来：本地能处理的轻量格式直接归一化，复杂格式交给 provider，比如 parser-provider 里的 Docling Adapter。解析完成后还会进入 canonical normalizer，保存 sidecar，再被切块策略读取。

## 3. 先补齐必须懂的基础概念

### 3.1 解析

解析就是把原始文件变成程序能理解的结构。不是简单读文本，而是尽量保留标题、段落、表格、页码、置信度和来源位置。

在本项目里，解析结果必须能通过 `NormalizedDocument.Validate()`。如果 `ContentMarkdown` 为空、`Source.FileName` 为空、文件类型不支持、`Extractor.Provider` 或 `Extractor.Version` 为空，后续入库会直接失败。

### 3.2 Adapter

Adapter 可以理解成“适配器”。Docling 有自己的返回格式，本项目不希望后续切块、检索都直接依赖 Docling 格式，所以用 Docling Adapter 把它转换成项目统一的 `NormalizedDocument`。

这个边界很重要：切块层只读 `ContentMarkdown`、`Blocks`、`Tables`、`Quality` 这些项目字段，不应该知道 Docling 的 `md_content`、`json_content` 或 `errors`。

### 3.3 统一解析结果

统一解析结果就是 `NormalizedDocument`：

```go
// NormalizedDocument 是解析链路交给 canonical、sidecar、chunking 的统一契约。
// ContentMarkdown 是下游切块和向量化的主要正文；如果这里为空或混入噪声，后面所有召回都会被污染。
// Blocks/Tables/Quality 不是装饰字段，它们会被结构切块、表格切块、OCR 路由和排障读取。
type NormalizedDocument struct {
	ContentMarkdown    string               `json:"content_markdown"`
	ContentMarkdownRaw string               `json:"content_markdown_raw,omitempty"`
	Source             NormalizedSource     `json:"source"`
	Blocks             []NormalizedBlock    `json:"blocks,omitempty"`
	Tables             []NormalizedTable    `json:"tables,omitempty"`
	OmittedImages      []OmittedImage       `json:"omitted_images,omitempty"`
	Quality            ParseQuality         `json:"quality"`
	Extractor          ExtractorInfo        `json:"extractor"`
	Canonicalization   CanonicalizationInfo `json:"canonicalization,omitempty"`
}
```

`ContentMarkdown` 给后续切块使用，`Blocks` 给结构化切块和来源追踪使用，`Tables` 给表格专用切块使用，`Quality` 给 OCR/弱证据判断和排障使用。

### 3.4 Provider Error

解析失败不能只返回“失败”。本项目定义了 `ProviderError`，里面有 `Code`、`Stage`、`Page`、`Retryable` 等信息，方便后台判断是格式不支持、服务异常、某页解析失败，还是可以重试。

```go
// ProviderError 是跨进程解析失败的错误契约。
// parser-provider 会把它编码成 JSON；HTTPProvider 会再解码回来。
// Retryable 会影响 HTTP 状态和队列是否值得重试，改错会造成坏文件反复重试或临时故障被提前放弃。
type ProviderError struct {
	Code      string `json:"error_code"`
	Message   string `json:"message"`
	Stage     string `json:"stage,omitempty"`
	Page      int    `json:"page,omitempty"`
	Retryable bool   `json:"retryable"`
}
```

## 4. 本项目真实功能链路总览

### 4.0 DDD 重构后的解析链路

解析实现仍位于 `documentparser` 与 `parserprovider`，DDD 重构没有把这些成熟基础设施复制进领域层，而是通过 Document 上下文的端口和适配器调用它们。

| 层次 | 当前代码 | 作用 |
|---|---|---|
| 队列入口 | `backend/internal/ragqueue/consumer.go` | `HandleKnowledgeIngest` 认领任务并调用 `ingestKnowledgeDocumentViaService` |
| Document 应用层 | `backend/internal/contexts/document/application/ingest_service.go` | `IngestDocumentService.Ingest` 编排加载、归一化、切块、向量写入 |
| Document 领域端口 | `backend/internal/contexts/document/domain/ports.go` | 用 `DocumentNormalizer` 隔离具体解析器 |
| Document 基础设施适配 | `backend/internal/contexts/document/infrastructure/normalizer_adapter.go` | 把领域端口桥接到现有解析能力 |
| 解析基础设施 | `backend/internal/documentparser/*`、`backend/internal/parserprovider/*` | 本地解析、HTTP Provider、Docling sidecar 与规范化数据结构 |

```mermaid
flowchart LR
  A[ragqueue Consumer] --> B[IngestDocumentService.Ingest]
  B --> C[DocumentNormalizer 端口]
  C --> D[NormalizerAdapter]
  D --> E[documentparser]
  E --> F[本地解析或 Docling Provider]
  F --> G[规范化文档返回应用层]
```

阅读顺序应调整为：`ragqueue/consumer.go` 的 `ingestKnowledgeDocumentViaService` → `contexts/document/application/ingest_service.go` → `contexts/document/infrastructure/normalizer_adapter.go` → `documentparser/provider.go` → `parserprovider/docling.go`。AI 提示词中要强调：`documentparser` 是仍在使用的基础设施，不要仅因它不在 `contexts` 下就标记为遗留废弃代码。

### 4.1 入库解析总架构

```mermaid
flowchart TD
  A[ragqueue consumer 读取源文件] --> B[NormalizeFileType 统一扩展名]
  B --> C{文件类型路由}
  C -->|txt md markdown| D[NormalizeLocal 本地归一化]
  C -->|pdf docx html htm| E[NewProvider 创建 HTTPProvider]
  C -->|其他类型| X[返回 unsupported file type]
  E --> F[HTTPProvider multipart 调 /parse]
  F --> G[parser-provider NewParseHandler]
  G --> H[DoclingClient 调 Docling Serve]
  H --> I[normalizeDoclingResponse]
  D --> J[canonical.Normalize]
  I --> J
  J --> K[SaveNormalizedSidecar]
  K --> L[chunking router 读取 NormalizedDocument]
```

这条链路从 `backend/internal/ragqueue/consumer.go` 的 `extractNormalizedKnowledgeDocument` 开始。它读文件、判断类型、选择本地解析或 provider 解析。输出不是直接入向量库，而是先经过 `canonical.Normalize`，再保存 normalized sidecar，最后被切块模块读取。

### 4.2 文件类型路由

```mermaid
flowchart LR
  A[源文件 fileType] --> B[NormalizeFileType]
  B --> C{IsLocalType}
  C -->|txt md markdown| D[NormalizeLocal]
  C -->|否| E{IsProviderType}
  E -->|pdf docx html htm| F[HTTPProvider]
  E -->|否| G[unsupported file type]
  D --> H[ContentMarkdown + 可选 Tables]
  F --> I[Docling Adapter 输出 NormalizedDocument]
```

这里的“本地”和“provider”不是部署偏好，而是能力边界。`txt/md/markdown` 不需要外部 Docling 服务；`pdf/docx/html/htm` 需要更强的结构抽取能力，所以走 provider。

### 4.3 Docling Adapter 归一化流程

```mermaid
flowchart TD
  A[Docling convert 返回 md/json/errors] --> B{MDContent 是否为空}
  B -->|有 markdown| C[使用 MDContent]
  B -->|无 markdown 但有 text| D[使用 TextContent fallback]
  B -->|都为空| E[ProviderError empty_docling_result]
  C --> F[RestoreHTMLLeadInBeforeFirstHeading]
  D --> F
  F --> G[NormalizeMarkdownPipeTables]
  G --> H{PDF 且有表格}
  H -->|是| I[extendDoclingFragmentedPDFTableSpans]
  H -->|否| J{Markdown 表格为空}
  J -->|是| K[extractDoclingStructuredTables]
  K --> L[appendStructuredTablesToMarkdown]
  J -->|否| M[构造 NormalizedDocument]
  I --> M
  L --> M
  M --> N[Validate 后返回]
```

这个流程说明了几个关键 fallback：Docling 没给 `md_content` 时会尝试 `text_content`；Markdown 表格没有抽出来时会尝试从 `json_content` 抽结构化表格；PDF 表格可能被 Docling 切碎，所以有表格 span 扩展逻辑。

### 4.4 Provider 错误映射与 retry/fallback

```mermaid
flowchart TD
  A[HTTPProvider 调 parser-provider] --> B{HTTP 状态}
  B -->|2xx| C[解码 NormalizedDocument]
  C --> D[Restore HTML lead-in]
  D --> E[Validate]
  B -->|非 2xx 且 JSON 是 ProviderError| F[返回 ProviderError]
  B -->|非 2xx 但不是 ProviderError| G[普通错误 status + body]
  H[parser-provider /parse] --> I{错误类型}
  I -->|multipart/options/file 错误| J[ProviderError Retryable=false 400]
  I -->|parser nil| K[parser_unavailable Retryable=true 500]
  I -->|Docling 5xx| L[docling_http_error Retryable=true 502]
  I -->|Docling 4xx 或空结果| M[Retryable=false 422]
  F --> N[consumer SaveErrorSidecar]
  G --> N
```

`Retryable` 是这张图的重点。parser-provider 看到 `Retryable=true` 会返回 `502 Bad Gateway`，看到不可重试错误会返回 `422 Unprocessable Entity` 或 `400 Bad Request`。consumer 捕获错误后会写 error sidecar，里面保留 `error_code`、`message`、`stage`、`page`。

## 5. 本项目核心代码精读

### 5.1 文件类型路由

文件：`backend/internal/documentparser/types.go`

```go
func NormalizeFileType(fileType string) string {
	// 解析链路入口会收到 ".PDF"、"pdf"、" Pdf " 等不同写法。
	// 下游 IsLocalType/IsProviderType 和 Validate 都依赖统一后的类型；如果这里不收敛，会把支持格式误判成 unsupported。
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(fileType)), ".")
}

func IsLocalType(fileType string) bool {
	// 本地分支只处理轻量文本格式，位于入库解析链路的第一道分流。
	// 这些格式不需要 Docling，走本地可以避免重服务调用，也减少 provider 故障对 Markdown/TXT 入库的影响。
	switch NormalizeFileType(fileType) {
	case "txt", "md", "markdown":
		return true
	default:
		return false
	}
}

func IsProviderType(fileType string) bool {
	// provider 分支代表需要外部解析能力的格式。
	// HTTPProvider 会再次检查这个函数；如果错误放开 txt/md，会让轻量文件绕远路并受 parser-provider 可用性影响。
	switch NormalizeFileType(fileType) {
	case "pdf", "docx", "html", "htm":
		return true
	default:
		return false
	}
}
```

这段代码决定了哪些文件可以本地处理，哪些文件需要走 provider。它不是前端上传限制，而是入库解析链路的能力边界。后续 `consumer.go`、`HTTPProvider.Parse()` 和 `NormalizedDocument.Validate()` 都依赖这个判断。

### 5.2 consumer 中的解析分支

文件：`backend/internal/ragqueue/consumer.go`

```go
if documentparser.IsLocalType(normalizedType) {
	// 入库链路的本地解析分支：md/txt 在主进程内完成归一化。
	// 下游 canonical.Normalize 会继续接管 ContentMarkdownRaw 和表格 span，所以这里必须先产出合法 NormalizedDocument。
	doc, err = documentparser.NormalizeLocal(ctx, documentparser.LocalRequest{
		FileName:   fileName,
		FileType:   normalizedType,
		SourcePath: filePath,
		Content:    content,
	})
} else if documentparser.IsProviderType(normalizedType) {
	// 入库链路的 provider 解析分支：pdf/docx/html 交给远程 parser-provider。
	// ProviderError 会被 buildParseErrorSidecar 读取；如果这里吞掉错误类型，排障 sidecar 就只剩泛化 parse_error。
	timeout := time.Duration(config.Global.RAG.DocumentParser.TimeoutMS) * time.Millisecond
	provider, providerErr := documentparser.NewProvider(documentparser.ProviderConfig{
		Provider: config.Global.RAG.DocumentParser.Provider,
		Endpoint: config.Global.RAG.DocumentParser.Endpoint,
		Timeout:  timeout,
	})
	if providerErr != nil {
		// provider 创建失败也写 error sidecar，保证入库失败后有可追溯文件。
		// 如果删除这段，线上只看到任务失败，看不到 endpoint/provider 配置错误落在哪里。
		_, _ = documentparser.SaveErrorSidecar(ctx, filePath, buildParseErrorSidecar(providerErr))
		return nil, "", providerErr
	}
	options := map[string]interface{}{
		"engine":      config.Global.RAG.DocumentParser.Engine,
		"strict_mode": config.Global.RAG.DocumentParser.StrictMode,
		"ocr": map[string]interface{}{
			"provider":   config.Global.RAG.DocumentParser.OCR.Provider,
			"endpoint":   config.Global.RAG.DocumentParser.OCR.Endpoint,
			"timeout_ms": config.Global.RAG.DocumentParser.OCR.TimeoutMS,
		},
	}
	if normalizedType == "pdf" {
		// PDF 默认指定 pypdfium2 backend，意图是让 Docling 服务端走稳定的 PDF 解析后端。
		// 如果改成所有格式都带这个选项，DOCX/HTML 可能收到无意义参数；如果删掉，PDF 表格和页面抽取质量可能波动。
		options["pdf_backend"] = "pypdfium2"
	}
	doc, err = provider.Parse(ctx, documentparser.ProviderRequest{
		FileName: fileName,
		FileType: normalizedType,
		Content:  content,
		Options:  options,
	})
} else {
	return nil, "", fmt.Errorf("unsupported file type: %s", normalizedType)
}
```

这段是本节的入口代码。它把“文件类型路由”落到真实入库链路中。改错的典型后果是：PDF 被当成普通文本、Markdown 被迫依赖 parser-provider、或者 provider 配置错误没有 sidecar 可查。

### 5.3 Provider 工厂

文件：`backend/internal/documentparser/provider.go`

```go
type Provider interface {
	// Parse 是主后端和解析服务之间的最小契约。
	// consumer 只依赖这个接口，不关心后面是 Docling、HTTP 还是未来别的 provider。
	Parse(ctx context.Context, req ProviderRequest) (*NormalizedDocument, error)
}

func NewProvider(cfg ProviderConfig) (Provider, error) {
	// Provider 名称在配置里可能为空；默认走 http，保持现有部署的兼容性。
	// 注意当前真实 alias 是 http、http-parser、docling-http，不是裸 "docling"。
	name := strings.ToLower(strings.TrimSpace(cfg.Provider))
	if name == "" {
		name = "http"
	}

	switch name {
	case "http", "http-parser", "docling-http":
		// Endpoint 是跨进程调用的硬依赖；包含 "$" 通常说明环境变量没有展开。
		// 如果这里不提前失败，任务会等到 HTTP 调用时才报更难定位的网络错误。
		if isUnsetEndpoint(cfg.Endpoint) {
			return nil, fmt.Errorf("parser provider endpoint is empty")
		}
		return NewHTTPProvider(HTTPProviderConfig{
			Endpoint: strings.TrimSpace(cfg.Endpoint),
			Timeout:  cfg.Timeout,
			Client:   cfg.Client,
		}), nil
	default:
		return nil, fmt.Errorf("unsupported parser provider: %s", cfg.Provider)
	}
}
```

这个工厂让业务链路只知道“我要解析”，不用知道背后是 Docling Serve 还是 HTTP 服务。新增 provider 时，最容易犯的错是只加配置名，却没有保持 `Provider.Parse()` 返回 `NormalizedDocument` 和 `ProviderError` 的契约。

### 5.4 HTTPProvider 调 parser-provider

文件：`backend/internal/documentparser/http_provider.go`

```go
func (p *HTTPProvider) Parse(ctx context.Context, req ProviderRequest) (*NormalizedDocument, error) {
	if p == nil || p.endpoint == "" {
		return nil, fmt.Errorf("parser provider endpoint is empty")
	}
	if !IsProviderType(req.FileType) {
		// 这是 provider 分支的第二道保护。
		// consumer 已经路由过一次，这里再次保护是为了防止未来调用方绕过 consumer，导致 txt/md 被发到重解析服务。
		return nil, fmt.Errorf("http parser provider does not support file type: %s", req.FileType)
	}
	if len(req.Content) == 0 {
		return nil, fmt.Errorf("provider request content is empty")
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	fileWriter, err := writer.CreateFormFile("file", req.FileName)
	if err != nil {
		return nil, fmt.Errorf("create provider file field: %w", err)
	}
	if _, err := fileWriter.Write(req.Content); err != nil {
		return nil, fmt.Errorf("write provider file field: %w", err)
	}
	// parser-provider 的 /parse 读取 file_type 字段；如果字段名改错，会退回按文件名扩展名猜测。
	if err := writer.WriteField("file_type", NormalizeFileType(req.FileType)); err != nil {
		return nil, fmt.Errorf("write provider file_type field: %w", err)
	}
	if req.Options != nil {
		options, err := json.Marshal(req.Options)
		if err != nil {
			return nil, fmt.Errorf("marshal provider options: %w", err)
		}
		// options 会继续传给 Docling Adapter 的 writeDoclingOptions。
		// 改坏这里会让 pdf_backend、ocr_lang、table_mode 等调优参数失效。
		if err := writer.WriteField("options", string(options)); err != nil {
			return nil, fmt.Errorf("write provider options field: %w", err)
		}
	}
	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("close provider multipart body: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint, &body)
	if err != nil {
		return nil, fmt.Errorf("create provider request: %w", err)
	}
	httpReq.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("call parser provider: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read parser provider response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var providerErr ProviderError
		if err := json.Unmarshal(respBody, &providerErr); err == nil && providerErr.Code != "" {
			// 保留 ProviderError 类型，consumer 才能写出具体 error_code/stage/page。
			// 如果包一层普通 fmt.Errorf，下游只能得到泛化 parse_error。
			return nil, &providerErr
		}
		return nil, fmt.Errorf("parser provider returned status %d: %s", resp.StatusCode, string(respBody))
	}

	var doc NormalizedDocument
	if err := json.Unmarshal(respBody, &doc); err != nil {
		return nil, fmt.Errorf("decode parser provider response: %w", err)
	}
	// HTML lead-in 在 HTTPProvider 和 Docling Adapter 两边都有保护。
	// 这里的意图是主后端最终拿到的 ContentMarkdown 不能丢掉首个标题前的重要正文。
	doc.ContentMarkdown = RestoreHTMLLeadInBeforeFirstHeading(req.FileType, req.Content, doc.ContentMarkdown)
	if err := doc.Validate(); err != nil {
		return nil, fmt.Errorf("invalid parser provider response: %w", err)
	}
	return &doc, nil
}
```

这段代码连接主后端和 parser-provider。它同时承担三件事：组织 multipart 请求、保留 provider 错误类型、验证返回的 `NormalizedDocument`。其中 `ContentMarkdown` 的 HTML lead-in 恢复是下游契约的一部分，改错会让 HTML 首页正文开头丢失。

### 5.5 parser-provider 的 `/parse`

文件：`backend/internal/parserprovider/server.go`

```go
func NewParseHandler(parser Parser) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if parser == nil {
			// parser-provider 自身没有配置 parser，属于服务端临时不可用。
			// Retryable=true 会让调用方知道这类错误值得重试，而不是把文件标记成永久坏文件。
			writeProviderError(w, http.StatusInternalServerError, &documentparser.ProviderError{
				Code:      "parser_unavailable",
				Message:   "parser is not configured",
				Stage:     "parse",
				Retryable: true,
			})
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, defaultMaxUploadBytes)
		if err := r.ParseMultipartForm(defaultMaxUploadBytes); err != nil {
			// multipart 无法解析通常是请求格式或文件过大，不是 Docling 瞬时故障。
			// Retryable=false 可以避免队列对同一个坏请求重复打 parser-provider。
			writeProviderError(w, http.StatusBadRequest, &documentparser.ProviderError{
				Code:      "invalid_multipart",
				Message:   fmt.Sprintf("parse multipart form: %v", err),
				Stage:     "parse",
				Retryable: false,
			})
			return
		}

		file, header, err := r.FormFile("file")
		if err != nil {
			// HTTPProvider 必须上传名为 file 的字段；字段名改错会在这里暴露。
			writeProviderError(w, http.StatusBadRequest, &documentparser.ProviderError{
				Code:      "missing_file",
				Message:   "multipart field file is required",
				Stage:     "parse",
				Retryable: false,
			})
			return
		}
		defer func() {
			_ = file.Close()
		}()

		content, err := io.ReadAll(file)
		if err != nil {
			writeProviderError(w, http.StatusBadRequest, &documentparser.ProviderError{
				Code:      "read_file_failed",
				Message:   fmt.Sprintf("read uploaded file: %v", err),
				Stage:     "parse",
				Retryable: false,
			})
			return
		}
		fileName := header.Filename
		fileType := documentparser.NormalizeFileType(r.FormValue("file_type"))
		if fileType == "" {
			// fallback：如果调用方没传 file_type，就从文件名扩展名推断。
			// 这提高兼容性，但不能依赖它兜底所有场景，因为无扩展名文件会失去路由信息。
			fileType = documentparser.NormalizeFileType(filepath.Ext(fileName))
		}
		options := map[string]interface{}(nil)
		if rawOptions := r.FormValue("options"); rawOptions != "" {
			if err := json.Unmarshal([]byte(rawOptions), &options); err != nil {
				// options 是给 Docling 的 provider 参数，JSON 错误表示调用方请求坏了，不应重试。
				writeProviderError(w, http.StatusBadRequest, &documentparser.ProviderError{
					Code:      "invalid_options",
					Message:   fmt.Sprintf("decode options: %v", err),
					Stage:     "parse",
					Retryable: false,
				})
				return
			}
		}

		doc, err := parser.Parse(r.Context(), ParseRequest{
			FileName: fileName,
			FileType: fileType,
			Content:  content,
			Options:  options,
		})
		if err != nil {
			if providerErr, ok := err.(*documentparser.ProviderError); ok {
				// 这里把 ProviderError.Retryable 映射成 HTTP 状态。
				// HTTPProvider 再把 JSON 错误解码回 ProviderError，形成跨进程错误契约。
				status := http.StatusUnprocessableEntity
				if providerErr.Retryable {
					status = http.StatusBadGateway
				}
				writeProviderError(w, status, providerErr)
				return
			}
			writeProviderError(w, http.StatusBadGateway, &documentparser.ProviderError{
				Code:      "parse_failed",
				Message:   err.Error(),
				Stage:     "parse",
				Retryable: true,
			})
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(doc)
	})
}
```

这段说明 parser-provider 是一个独立 HTTP 服务。主后端可以通过 HTTP 调它，避免把重量级解析逻辑和主 API 进程强耦合在一起。它最关键的契约是：成功返回 `NormalizedDocument`，失败返回结构化 `ProviderError`。

### 5.6 Docling Adapter 的归一化输出

文件：`backend/internal/parserprovider/docling.go`

```go
func normalizeDoclingResponse(resp doclingConvertResponse, req ParseRequest) (*documentparser.NormalizedDocument, error) {
	doc := resp.Document
	if strings.TrimSpace(doc.MDContent) == "" && strings.TrimSpace(doc.TextContent) == "" && len(resp.Documents) > 0 {
		// Docling 有时把结果放在 documents[0]，这里是 provider 返回结构的兼容 fallback。
		// 如果删掉这个分支，批量/新版响应格式可能被误判为空结果。
		doc = resp.Documents[0]
	}

	content := strings.TrimSpace(doc.MDContent)
	if content == "" {
		// Markdown 是首选，因为后续 canonical、MarkdownStrategy、TableAwareStrategy 都围绕 Markdown 工作。
		// TextContent 只是兜底；如果把 text 优先级放到 markdown 前面，会丢表格和标题结构。
		content = strings.TrimSpace(doc.TextContent)
	}
	if content == "" {
		return nil, &documentparser.ProviderError{
			Code:      "empty_docling_result",
			Message:   "docling returned empty markdown content",
			Stage:     "parse",
			Retryable: false,
		}
	}

	fileName := strings.TrimSpace(req.FileName)
	if fileName == "" {
		fileName = strings.TrimSpace(doc.FileName)
	}
	fileType := documentparser.NormalizeFileType(req.FileType)
	if fileType == "" {
		fileType = documentparser.NormalizeFileType(filepath.Ext(fileName))
	}

	// HTML lead-in 恢复保护首个标题前的摘要/说明。
	// 下游只看 ContentMarkdown；如果这里漏掉正文开头，引用和向量检索都无法再恢复这部分证据。
	content = documentparser.RestoreHTMLLeadInBeforeFirstHeading(fileType, req.Content, content)
	content, tables := documentparser.NormalizeMarkdownPipeTables(content)
	if fileType == "pdf" && len(tables) > 0 {
		// PDF 表格可能被 Docling 拆成片段；扩展 span 是为了让 table-aware chunk 带上完整上下文。
		// 改错会导致 table.MarkdownStart/MarkdownEnd 指向过短或越界，后续 buildTableRetrievalContent 会失真。
		tables = extendDoclingFragmentedPDFTableSpans(content, tables)
	}
	if len(tables) == 0 {
		// Markdown 里没有 pipe table 时，尝试从 Docling JSONContent 取结构化表格。
		// 这是表格召回的 fallback；如果删掉，扫描 PDF 或复杂表格可能只剩纯文本。
		jsonTables := extractDoclingStructuredTables(doc.JSONContent)
		if len(jsonTables) > 0 {
			content, tables = appendStructuredTablesToMarkdown(content, jsonTables)
		}
	}

	normalized := &documentparser.NormalizedDocument{
		// ContentMarkdown 是 canonical.Normalize、切块和向量化的主输入。
		// 它必须包含最终可检索正文，不能只保存原始 Docling 字段。
		ContentMarkdown: content,
		Source: documentparser.NormalizedSource{
			FileName: fileName,
			FileType: fileType,
		},
		// Quality.Warnings 会被 OCR-aware 路由和排障读取。
		// doclingWarnings(resp.Errors) 把 provider 的非致命错误留给下游，而不是悄悄丢掉。
		Quality: documentparser.ParseQuality{
			Status:   "ok",
			Score:    1,
			Warnings: doclingWarnings(resp.Errors),
		},
		// Extractor 是复盘字段：同一文件用不同 provider/version 解析，结果差异需要靠它定位。
		Extractor: documentparser.ExtractorInfo{
			Provider: "docling",
			Version:  DoclingAdapterVersion,
		},
		// Tables 是 table-aware chunking 的入口。
		// 如果 MarkdownStart/MarkdownEnd 和 ContentMarkdown 不对齐，表格 chunk 会切错内容。
		Tables: tables,
	}
	if err := normalized.Validate(); err != nil {
		return nil, fmt.Errorf("invalid normalized docling document: %w", err)
	}
	return normalized, nil
}
```

这段代码解决的是“不同解析器输出不同，后续链路只接受统一结构”的问题。特别要记住：`ContentMarkdown`、`Tables`、`Quality`、`Extractor` 是下游契约，不是随便填的展示字段。

### 5.7 canonical normalizer 如何继续接管解析结果

文件：`backend/internal/documentparser/canonical/normalizer.go`

```go
func Normalize(doc *documentparser.NormalizedDocument) (*documentparser.NormalizedDocument, error) {
	if doc == nil {
		return nil, fmt.Errorf("normalized document is nil")
	}
	raw := doc.ContentMarkdownRaw
	if raw == "" {
		// parser-provider 通常只填 ContentMarkdown；canonical 在这里补 ContentMarkdownRaw。
		// 这样 sidecar 既能审计原始解析输出，又能保存清洗后的稳定正文。
		raw = doc.ContentMarkdown
	}
	if strings.TrimSpace(raw) == "" {
		return nil, fmt.Errorf("normalized markdown content is empty")
	}

	applied := make([]string, 0)
	warnings := make([]string, 0)
	content := raw

	// 这些规则把不同 parser 输出收敛成稳定 Markdown。
	// 下游 chunk span、table span 和向量文本都基于 content；如果规则不幂等，重复入库会产生不同切块。
	content = applyRule(content, normalizeUnicodeAndLineEndings, "unicode-whitespace", &applied)
	content = applyRule(content, normalizeLineNoise, "parser-noise", &applied)
	content = applyRule(content, normalizeHeadings, "heading-cleanup", &applied)
	content = applyRule(content, normalizeHeadingContinuations, "heading-continuation-merge", &applied)
	content = strings.TrimSpace(blankLines.ReplaceAllString(content, "\n\n"))
	content, tables := normalizeTablesAndSpans(content, doc.Tables, &applied)

	out := *doc
	out.ContentMarkdownRaw = raw
	out.ContentMarkdown = content
	out.Tables = tables
	out.Canonicalization = documentparser.CanonicalizationInfo{
		Version:       Version,
		AppliedRules:  uniqueStrings(applied),
		Warnings:      warnings,
		RawSHA1:       sha1Hex(raw),
		CanonicalSHA1: sha1Hex(content),
	}
	return &out, nil
}
```

这段说明解析不是终点。Docling Adapter 产出的 `ContentMarkdown` 会被 canonical normalizer 再清洗，并把原始值放进 `ContentMarkdownRaw`。表格 span 也会在规范化后重新对齐。

### 5.8 下游切块如何读取 `Tables`、`Blocks`、`Quality`

文件：`backend/internal/milvus/chunking/router.go`

```go
func MatchHasTables(doc *documentparser.NormalizedDocument) bool {
	// Tables 是表格专用切块的路由信号。
	// 如果 Docling Adapter 没写 Tables，表格文档会退回普通 Markdown 切块，表格召回会明显变差。
	return doc != nil && len(doc.Tables) > 0
}

func MatchOCRAware(doc *documentparser.NormalizedDocument) bool {
	if doc == nil || documentparser.NormalizeFileType(doc.Source.FileType) != "pdf" {
		return false
	}
	// Quality.Warnings 和 block confidence 都是 OCR/低质量解析的信号。
	// 如果 Adapter 把 warnings 清空，扫描 PDF 的弱证据状态就无法传到 chunk metadata。
	if strings.Contains(strings.ToLower(strings.Join(doc.Quality.Warnings, " ")), "ocr") {
		return true
	}
	for _, block := range doc.Blocks {
		if block.Confidence > 0 {
			return true
		}
	}
	return false
}

func MatchHasStructure(doc *documentparser.NormalizedDocument) bool {
	if doc == nil || len(doc.Blocks) == 0 {
		return false
	}
	// Blocks 只有在 docx/pdf/html 这类结构化格式中才触发结构感知切块。
	// Markdown/TXT 即使有正文，也不应该伪造 Blocks 去误导结构路由。
	switch documentparser.NormalizeFileType(doc.Source.FileType) {
	case "docx", "pdf", "html", "htm":
		return true
	default:
		return false
	}
}
```

这段代码把第 5.6 里的字段契约落到了切块策略上。`Tables` 影响表格切块，`Blocks` 影响结构切块，`Quality.Warnings` 和 `Block.Confidence` 影响 OCR-aware 路由。

## 6. 专业字段和设计细节拆解

| 字段 | 人话解释 | 谁写 | 谁读 | 改错后果 |
|---|---|---|---|---|
| `content_markdown` | 统一后的 Markdown 正文，也是主要证据文本 | `NormalizeLocal`、`normalizeDoclingResponse`，随后 `canonical.Normalize` 重写 | Markdown 切块、结构切块、表格切块、向量化、引用展示 | 为空会 `Validate` 失败；内容噪声大或丢正文会直接污染检索结果 |
| `content_markdown_raw` | canonical 规范化前的原始解析正文 | `canonical.Normalize` | sidecar 审计、解析差异复盘 | 无法对比清洗前后，排查 parser 输出变化会很困难 |
| `source.file_name` | 原始文件名 | consumer、本地解析、Docling Adapter | sidecar、引用来源、排障日志 | 为空会 `Validate` 失败；引用来源不可信 |
| `source.file_type` | 统一后的文件类型 | `NormalizeFileType`、解析器 | `Validate`、切块路由、HTML lead-in 恢复 | 类型错会导致错误路由，比如 PDF 不走 OCR/table 逻辑 |
| `source.source_path` | 本地源文件路径 | `NormalizeLocal` | sidecar、排障 | 本地文档难以追溯到原始文件 |
| `blocks` | 标题、段落、图片等结构块及其 Markdown 范围 | 未来/增强版 provider 或结构解析器 | `MatchHasStructure`、`StructureAwareStrategy`、`AnnotateChunksWithProvenance`、`MatchOCRAware` | span 错会切错段落；缺失会 fallback 到普通 Markdown |
| `tables` | 表格结构、行列和对应 Markdown 范围 | `NormalizeMarkdownPipeTables`、`extractDoclingStructuredTables`、`canonical.Normalize` | `MatchHasTables`、`TableAwareStrategy`、`AnnotateChunksWithProvenance` | 表格 chunk 不生成，或生成内容与正文错位 |
| `quality.status` | 解析总体状态 | `NormalizeLocal`、`normalizeDoclingResponse` | 排障、治理指标、测试断言 | 状态混乱会让失败/弱质量文档被误判为正常 |
| `quality.score` | 解析质量分 | 本地解析、Docling Adapter | 排障、后续质量治理 | 分数被乱填会误导质量门禁 |
| `quality.warnings` | 非致命告警，例如 OCR 或 Docling errors | Docling Adapter 的 `doclingWarnings`、未来 OCR parser | `MatchOCRAware`、排障 sidecar、日志 | 弱证据信号丢失，扫描 PDF 无法被特殊标记 |
| `extractor.provider` | 解析器来源，例如 `local`、`docling` | 本地解析、Docling Adapter | `Validate`、版本复盘 | 为空会失败；错误值会误导问题归因 |
| `extractor.version` | 解析器/Adapter 版本 | 本地解析、Docling Adapter | `Validate`、回归对比 | 解析效果变化无法定位到 adapter 版本 |
| `canonicalization` | canonical 做了哪些规范化规则及哈希 | `canonical.Normalize` | sidecar 审计、幂等性检查、回归测试 | 重复入库是否稳定无法判断 |
| `ProviderError.code` | 机器可读错误码 | parser-provider、Docling Adapter | HTTPProvider、consumer error sidecar、排障 | 错误都变成 parse_error，无法按原因处理 |
| `ProviderError.retryable` | 是否值得重试 | parser-provider、Docling Adapter | HTTP 状态映射、队列策略、人工排障 | 临时故障不重试或坏文件无限重试 |

最容易误解的是 `content_markdown`。它不是“随便拼出来的文本”，而是后续检索系统的主要证据正文。它质量不好，向量检索和引用都会被拖累。

第二个容易误解的是 `Tables.MarkdownStart/MarkdownEnd`。它们不是可选美化信息，而是表格 chunk 从 `ContentMarkdown` 切出原文的坐标。canonical 修改正文后必须重算或合并表格 span，否则 `TableAwareStrategy` 会拿错内容。

第三个容易误解的是 `ProviderError.Retryable`。它不是给前端展示的文字，而是跨进程错误语义。`docling_http_error` 遇到 5xx 可以重试；`empty_docling_result`、`invalid_options`、`missing_file` 通常不该重试。

## 7. 当时 AI 为什么可能会这样设计

1. 用统一 `NormalizedDocument` 隔离解析器差异，避免切块层依赖 Docling 私有字段。
2. 把 Docling 放在独立 provider 服务里，避免主 API 被重解析任务拖慢，也方便单独扩缩容。
3. 在 consumer、HTTPProvider、parser-provider 多处保留类型和错误校验，减少跨进程调用时的“静默坏数据”。
4. 保留 `Blocks` 和 `Tables`，给后续结构化切块、表格检索、Provenance 留接口。
5. 保留 `Quality`、`Extractor`、`Canonicalization`，方便判断一次入库质量为什么变差。
6. 用 `ProviderError.Retryable` 为队列重试、HTTP 状态映射和 error sidecar 提供依据。
7. 在 Docling Adapter 里做 HTML lead-in、Markdown 表格规范化、JSON 表格 fallback，是为了让后续链路只面对项目自己的统一格式。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

### 8.1 阅读类 Prompt

```text
请先阅读当前项目的多格式文档解析链路，不要改代码。
重点文件：
`backend/internal/ragqueue/consumer.go`
`backend/internal/documentparser/types.go`
`backend/internal/documentparser/local.go`
`backend/internal/documentparser/provider.go`
`backend/internal/documentparser/http_provider.go`
`backend/internal/parserprovider/server.go`
`backend/internal/parserprovider/docling.go`
`backend/internal/documentparser/canonical/normalizer.go`
`backend/internal/milvus/chunking/router.go`

请输出：
1. 从源文件到 `NormalizedDocument` 的完整调用链；
2. `txt/md/markdown` 和 `pdf/docx/html/htm` 的路由边界；
3. `ContentMarkdown`、`Blocks`、`Tables`、`Quality`、`ProviderError` 的下游读取者；
4. 当前有哪些 fallback/retry 设计；
5. 不能破坏的接口契约。
```

### 8.2 设计类 Prompt

```text
请为本项目设计一个新的 `llamaparse-http` 解析 provider 接入方案，先不要实现。
必须兼容 `documentparser.Provider` 接口，并保持返回 `NormalizedDocument`。

请说明：
1. `ProviderConfig.Provider` 需要新增哪些 alias；
2. 新 provider 如何发送文件、file_type、options；
3. 第三方错误如何映射成 `ProviderError.Code/Stage/Page/Retryable`；
4. `ContentMarkdown`、`Tables`、`Blocks`、`Quality`、`Extractor` 如何填充；
5. 如何不影响现有 `docling-http`；
6. 回滚方案和配置开关。
```

### 8.3 实现类 Prompt

```text
请在本项目中实现一个最小的 parser provider 扩展，但只改与文档解析相关的文件。
实现前先列出将修改的文件和原因，确认不会改动向量库、检索和前端。

实现要求：
1. 保持 `Provider.Parse(ctx, ProviderRequest) (*NormalizedDocument, error)` 契约；
2. 成功结果必须通过 `NormalizedDocument.Validate()`；
3. `ContentMarkdown` 必须是下游切块使用的最终正文；
4. 表格必须写入 `Tables`，并保证 span 与 `ContentMarkdown` 对齐；
5. provider 错误必须保留为 `ProviderError`，不要用普通 error 吞掉 `Retryable`；
6. 添加针对 HTTP 错误、空结果、表格 fallback、HTML lead-in 的测试。
```

### 8.4 Review 类 Prompt

```text
请以代码审查方式检查这次文档解析改动。
优先找 bug、兼容性风险、错误处理缺口和测试缺口，不要只总结优点。

重点检查：
1. 文件类型路由是否仍只让 `txt/md/markdown` 走本地，`pdf/docx/html/htm` 走 provider；
2. `ProviderError` 是否跨 HTTP 保留 `Code/Stage/Page/Retryable`；
3. `ContentMarkdown` 是否不会为空，且不会丢 HTML lead-in；
4. `Tables`、`Blocks`、`Quality.Warnings` 是否仍能被 chunking router 读取；
5. canonical 后表格 span 是否仍与正文对齐；
6. 是否有单测覆盖成功、不可重试错误、可重试错误和 fallback。
```

### 8.5 测试类 Prompt

```text
请为本项目的 Docling Adapter 和 HTTPProvider 补测试计划，并指出应放在哪些测试文件中。

要求覆盖：
1. `HTTPProvider.Parse` 遇到 provider JSON 错误时返回 `*ProviderError`；
2. parser-provider `/parse` 对 invalid multipart、missing file、invalid options 的错误码和 `Retryable=false`；
3. Docling 5xx 映射为 `docling_http_error` 且 `Retryable=true`；
4. Docling 返回空 markdown/text 时映射为 `empty_docling_result`；
5. HTML lead-in 被恢复到首个 heading 前；
6. Markdown pipe table 和 Docling JSON table 都能进入 `Tables`；
7. canonical 后 `ContentMarkdownRaw`、`ContentMarkdown`、`Tables.MarkdownStart/MarkdownEnd` 一致。
```

## 9. 如何检查 AI 写得对不对

| 检查项 | 具体检查方式 | 为什么重要 |
|---|---|---|
| 是否仍返回 `NormalizedDocument` | 看 provider 成功路径是否调用或满足 `Validate()` | 后续 canonical、sidecar、chunking 都依赖统一结构 |
| `ContentMarkdown` 是否是最终正文 | 用 HTML/PDF 样例检查正文开头、标题、表格是否保留 | 它是切块和向量化主输入，丢内容会直接影响召回 |
| 是否保留 `ContentMarkdownRaw` 审计能力 | 看 `canonical.Normalize` 后 sidecar 是否有 raw 和 canonical 哈希 | 解析效果变差时需要对比清洗前后 |
| 是否区分本地类型和 provider 类型 | 检查 `IsLocalType`、`IsProviderType`、consumer 分支、HTTPProvider 防线 | 防止轻量文件走重服务，或复杂文件被当普通文本 |
| Provider alias 是否符合真实代码 | 检查 `NewProvider` 的 case 是否包含 `http`、`http-parser`、`docling-http` | 配置名写错会导致入库前直接失败 |
| provider endpoint 是否提前校验 | 检查 `isUnsetEndpoint` 和配置错误 sidecar | 环境变量未展开时需要快速暴露 |
| `ProviderError` 是否被保留 | 检查 HTTPProvider 非 2xx 分支是否解码 JSON 并返回 `&providerErr` | error sidecar 需要具体 `error_code/stage/page` |
| `Retryable` 映射是否正确 | 检查 parser-provider 中 `Retryable=true` 对应 502，不可重试对应 400/422 | 队列和人工排障依赖是否值得重试 |
| HTML lead-in 是否覆盖 | 跑 `TestDoclingClientParseRestoresHTMLLeadInBeforeFirstHeading` 或构造 HTML 样例 | 很多产品页正文摘要在第一个 heading 前 |
| 表格 fallback 是否覆盖 | 检查 `NormalizeMarkdownPipeTables`、`extractDoclingStructuredTables`、`appendStructuredTablesToMarkdown` 测试 | 表格专用切块依赖 `Tables` |
| PDF 表格 span 是否安全 | 检查 fragmented PDF table 相关测试和 `validMarkdownSpan` | span 错会导致 table chunk 切错或越界 |
| `Blocks` 相关改动是否谨慎 | 如果新增 block 抽取，检查 `MarkdownStart/MarkdownEnd` 与正文对齐 | 结构切块和 Provenance 依赖这些坐标 |
| `Quality.Warnings` 是否没有被吞 | 用含 Docling errors 或 OCR warning 的响应检查输出 | OCR-aware 路由和质量排障需要这些信号 |
| 是否有 sidecar 验证 | 检查 `SaveNormalizedSidecar` 和 `SaveErrorSidecar` 相关测试或手工样例 | 入库失败后不能只留下队列错误 |
| 是否有兼容性测试 | 至少覆盖本地 md、provider pdf/html、provider 错误、canonical 后表格 | 防止新增 provider 破坏现有 Docling 链路 |

一个实用检查顺序是：先看 `types.go` 契约，再看 consumer 路由，再看 HTTPProvider 错误保留，再看 Docling Adapter 字段填充，最后看 chunking router 是否还能读到 `Tables`、`Blocks`、`Quality`。

## 10. 常见问题和排障方法

| 现象 | 可能原因 | 查看位置 | 排障信号 | 修复成功的样子 |
|---|---|---|---|---|
| PDF 解析失败 | Docling 服务不可用、返回 5xx、provider endpoint 配错 | `backend/internal/documentparser/provider.go`、`http_provider.go`、parser-provider 日志 | `ProviderError.Code=docling_http_error` 且 `Retryable=true`，或 `parser provider endpoint is empty` | endpoint 正确，Docling 健康；失败时 error sidecar 有明确 code/stage |
| PDF 解析空结果 | Docling 返回的 `md_content` 和 `text_content` 都为空 | `normalizeDoclingResponse` | `ProviderError.Code=empty_docling_result`、`Retryable=false` | 换解析参数或输入文件后 `ContentMarkdown` 非空并通过 `Validate()` |
| HTML 开头正文丢失 | lead-in 恢复逻辑未命中，或只信任 Docling markdown | `RestoreHTMLLeadInBeforeFirstHeading`、`HTTPProvider.Parse`、`docling.go` | `ContentMarkdown` 不包含首个 heading 前的摘要/说明 | normalized sidecar 中摘要出现在第一个标题前 |
| 表格检索效果差 | `Tables` 为空，或 table span 与 `ContentMarkdown` 不对齐 | `NormalizeMarkdownPipeTables`、`extractDoclingStructuredTables`、`TableAwareStrategy` | `MatchHasTables=false`，chunk metadata 没有 `table_ids` | `Tables` 非空，`table.MarkdownStart/End` 可切出表格正文，生成 table chunk |
| 表格 chunk 内容错乱 | canonical 改写正文后没有重算 span，或 PDF fragmented table span 扩展过头 | `canonical.Normalize`、`extendDoclingFragmentedPDFTableSpans` | `table.MarkdownStart` 越界，或切出来的内容包含无关章节 | canonical 后表格 span 仍合法，只包含对应表格上下文 |
| DOCX/PDF 没有走结构切块 | `Blocks` 缺失或 file type 错误 | `MatchHasStructure`、`StructureAwareStrategy` | `chunking_route=markdown`，没有 `block_ids` | 有合法 `Blocks` 时路由到 `structure-aware`，无 blocks 时明确 fallback |
| 扫描 PDF 没有低质量标记 | `Quality.Warnings` 没有保留 OCR 提示，或 block confidence 丢失 | `MatchOCRAware`、`annotateOCRQuality` | chunk metadata 没有 `ocr_confidence` 或 OCR 相关标记 | warnings/confidence 进入 `NormalizedDocument`，chunk metadata 可见 |
| Consumer 报泛化 `parse_error` | provider 错误被普通 error 包掉，或 parser-provider 没返回 ProviderError JSON | `HTTPProvider.Parse` 非 2xx 分支、`buildParseErrorSidecar` | sidecar 只有 `parse_error`，没有 provider 具体 code | sidecar 中出现 `docling_http_error`、`empty_docling_result` 等具体错误码 |
| `invalid_options` | `options` 不是合法 JSON 或调用方字段类型不符合预期 | `server.go` 的 options 解码 | HTTP 400，`Retryable=false` | options 可被 JSON 解码，Docling 参数继续传递 |
| 本地 Markdown 入库也依赖 Docling | 文件类型路由被改错，或 `IsLocalType` 被删改 | `IsLocalType`、consumer 分支 | md/txt 任务调用 parser-provider | md/txt 走 `NormalizeLocal`，provider 不参与 |

排障时优先看 normalized sidecar 和 error sidecar。前者告诉你解析成功后下游到底读到了什么，后者告诉你失败发生在哪个 stage、是否值得重试。

## 11. 本节总结和练习

三个要点：

1. 多格式解析的核心不是读出文本，而是输出统一、可验证、可追踪的 `NormalizedDocument`。
2. Docling Adapter 隔离了外部解析服务和项目内部数据结构，同时负责 Markdown、表格、HTML lead-in、错误映射等契约。
3. `ContentMarkdown`、`Blocks`、`Tables`、`quality`、`ProviderError` 会直接影响后续切块、引用、重试和排障。

练习：

1. 阅读 `backend/internal/documentparser/types.go`，解释 `NormalizedBlock` 和 `NormalizedTable` 分别解决什么问题，并指出它们的下游读取者。
2. 阅读 `backend/internal/parserprovider/docling.go`，找出它在哪里处理 `MDContent` fallback、HTML lead-in、Markdown 表格、JSON 表格和空结果错误。
3. 阅读 `backend/internal/ragqueue/consumer.go` 的 `extractNormalizedKnowledgeDocument`，画出本地解析、provider 解析、canonical、sidecar 的调用顺序。
4. 阅读 `backend/internal/milvus/chunking/router.go`，说明 `Tables`、`Blocks`、`Quality.Warnings` 分别如何影响切块路由。
5. 让 AI 为 Docling Adapter 生成测试清单，再对照 `backend/internal/parserprovider/docling_test.go` 和 `backend/internal/documentparser/http_provider_test.go` 检查覆盖缺口。
