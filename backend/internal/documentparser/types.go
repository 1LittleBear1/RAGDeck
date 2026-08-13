// Package documentparser 实现文档解析与归一化：将不同来源（本地文本、HTTP 解析服务）的文档
// 转换为统一的 NormalizedDocument，支持类型识别、质量标注、溯源标注与 sidecar 持久化。
package documentparser

import (
	"errors"
	"fmt"
	"strings"
)

// NormalizerVersion 本地归一化器版本号，用于标记解析输出与 sidecar 的归一化版本。
const NormalizerVersion = "document-normalizer-v1"

// NormalizedDocument 归一化文档，承载 Markdown 正文、原始正文、结构块、表格、质量与溯源信息。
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

// NormalizedSource 文档来源信息，记录文件名、类型、路径与页数。
type NormalizedSource struct {
	FileName   string `json:"file_name"`
	FileType   string `json:"file_type"`
	SourcePath string `json:"source_path,omitempty"`
	PageCount  int    `json:"page_count,omitempty"`
}

// NormalizedBlock 结构块，记录块 ID、类型、页码、在 Markdown 中的起止偏移、边界框与 OCR 置信度。
type NormalizedBlock struct {
	ID            string    `json:"id"`
	Type          string    `json:"type"`
	Page          int       `json:"page,omitempty"`
	Text          string    `json:"text,omitempty"`
	MarkdownStart int       `json:"markdown_start,omitempty"`
	MarkdownEnd   int       `json:"markdown_end,omitempty"`
	BBox          []float64 `json:"bbox,omitempty"`
	Confidence    float64   `json:"confidence,omitempty"`
	TableID       string    `json:"table_id,omitempty"`
}

// NormalizedTable 归一化表格，记录表格 ID、页码、在 Markdown 中的起止偏移、合并/嵌套标记、行数据与质量信息。
type NormalizedTable struct {
	ID            string       `json:"id"`
	Page          int          `json:"page,omitempty"`
	MarkdownStart int          `json:"markdown_start,omitempty"`
	MarkdownEnd   int          `json:"markdown_end,omitempty"`
	MergedCells   bool         `json:"merged_cells,omitempty"`
	Nested        bool         `json:"nested,omitempty"`
	ParentTableID string       `json:"parent_table_id,omitempty"`
	Rows          []TableRow   `json:"rows"`
	Quality       TableQuality `json:"quality"`
}

// TableRow 表格行，由一组单元格组成。
type TableRow struct {
	Cells []TableCell `json:"cells"`
}

// TableCell 表格单元格，记录文本内容、行列跨度与是否为表头。
type TableCell struct {
	Text     string `json:"text"`
	Rowspan  int    `json:"rowspan,omitempty"`
	Colspan  int    `json:"colspan,omitempty"`
	IsHeader bool   `json:"is_header,omitempty"`
}

// OmittedImage 被省略的图片，记录页码、省略原因与边界框。
type OmittedImage struct {
	Page   int       `json:"page,omitempty"`
	Reason string    `json:"reason"`
	BBox   []float64 `json:"bbox,omitempty"`
}

// ParseQuality 解析质量信息，记录状态、评分与警告列表。
type ParseQuality struct {
	Status   string   `json:"status"`
	Score    float64  `json:"score,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}

// TableQuality 表格质量信息，记录状态与警告列表。
type TableQuality struct {
	Status   string   `json:"status"`
	Warnings []string `json:"warnings,omitempty"`
}

// ExtractorInfo 解析器信息，记录提供方与版本。
type ExtractorInfo struct {
	Provider string `json:"provider"`
	Version  string `json:"version"`
}

// CanonicalizationInfo 规范化信息，记录版本、应用的规则、警告与原始/规范化内容的 SHA1 摘要。
type CanonicalizationInfo struct {
	Version       string   `json:"version,omitempty"`
	AppliedRules  []string `json:"applied_rules,omitempty"`
	Warnings      []string `json:"warnings,omitempty"`
	RawSHA1       string   `json:"raw_sha1,omitempty"`
	CanonicalSHA1 string   `json:"canonical_sha1,omitempty"`
}

// ProviderError 解析服务提供方返回的错误，记录错误码、消息、阶段、页码与是否可重试。
type ProviderError struct {
	Code      string `json:"error_code"`
	Message   string `json:"message"`
	Stage     string `json:"stage,omitempty"`
	Page      int    `json:"page,omitempty"`
	Retryable bool   `json:"retryable"`
}

// Error 实现 error 接口，格式化输出错误码、消息、阶段与页码。
func (e *ProviderError) Error() string {
	if e == nil {
		return ""
	}
	if e.Stage != "" && e.Page > 0 {
		return fmt.Sprintf("%s: %s at %s page %d", e.Code, e.Message, e.Stage, e.Page)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// Validate 校验归一化文档的完整性：正文非空、来源文件名非空、文件类型受支持、解析器信息完整。
func (d *NormalizedDocument) Validate() error {
	if d == nil {
		return errors.New("normalized document is nil")
	}
	if strings.TrimSpace(d.ContentMarkdown) == "" {
		return errors.New("normalized markdown content is empty")
	}
	if strings.TrimSpace(d.Source.FileName) == "" {
		return errors.New("source file name is empty")
	}
	if !IsSupportedType(d.Source.FileType) {
		return fmt.Errorf("unsupported normalized file type: %s", d.Source.FileType)
	}
	if strings.TrimSpace(d.Extractor.Provider) == "" {
		return errors.New("extractor provider is empty")
	}
	if strings.TrimSpace(d.Extractor.Version) == "" {
		return errors.New("extractor version is empty")
	}
	return nil
}

// NormalizeFileType 规范化文件类型：去前后空白、转小写、去前导点号。
func NormalizeFileType(fileType string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(fileType)), ".")
}

// IsLocalType 判断文件类型是否为本地可解析类型（txt/md/markdown）。
func IsLocalType(fileType string) bool {
	switch NormalizeFileType(fileType) {
	case "txt", "md", "markdown":
		return true
	default:
		return false
	}
}

// IsProviderType 判断文件类型是否需要通过解析服务提供方处理（pdf/docx/html/htm）。
func IsProviderType(fileType string) bool {
	switch NormalizeFileType(fileType) {
	case "pdf", "docx", "html", "htm":
		return true
	default:
		return false
	}
}

// IsSupportedType 判断文件类型是否受支持（本地类型或提供方类型）。
func IsSupportedType(fileType string) bool {
	return IsLocalType(fileType) || IsProviderType(fileType)
}
