package domain

import (
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strings"
)

// === 元数据键名常量 ===
// 与 chunkmeta 包保持一致但为 domain 自有，避免 domain 依赖 milvus/chunkmeta
const (
	KeySplitStrategy            = "split_strategy"
	KeySplitVersion             = "split_version"
	KeySplitStage               = "split_stage"
	KeySourceFileType           = "source_file_type"
	KeySemanticSplitEnabled     = "semantic_split_enabled"
	KeySemanticSplitScore       = "semantic_split_score"
	KeySemanticParentSection    = "semantic_parent_section_id"
	KeySemanticBreakpointMethod = "semantic_breakpoint_method"
	KeyAgenticChunkingMode      = "agentic_chunking_mode"
	KeyEmbeddingBuildStrategy   = "embedding_build_strategy"
	KeyContextVersion           = "context_version"
	KeyEmbeddingContent         = "embedding_content"
	KeyEmbeddingContentHash     = "embedding_content_hash"
	KeyContextPrefix            = "context_prefix"
	KeyContextPrefixHash        = "context_prefix_hash"
	KeyCollection               = "collection"
	KeyNormalizedPath           = "normalized_path"
)

// === 源文件类型常量 ===
const (
	SourceFileTypeMarkdown = "markdown"
	SourceFileTypeTXT      = "txt"
	SourceFileTypePDF      = "pdf"
	SourceFileTypeUnknown  = "unknown"
)

// === 切分策略常量 ===
const (
	SplitStrategyRecursiveV1     = "recursive_v1"
	SplitStrategyMarkdownV1      = "markdown_structure_v1"
	SplitStrategyLegacyRecursive = "legacy_recursive"
	SplitStagePrimary            = "primary"
	EmbeddingBuildStrategyRaw    = "raw_content_embedding"
	ContextVersionRawContent     = "raw_content_v1"
)

// === Job 和 Document 状态类型 ===
// 与 model 包保持一致但为 domain 自有，避免 domain 依赖 GORM model
const (
	JobStatusPending    = "pending"
	JobStatusProcessing = "processing"
	JobStatusCompleted  = "completed"
	JobStatusFailed     = "failed"
	JobStatusRetrying   = "retrying"
	JobStatusDead       = "dead"
	JobStatusCanceled   = "canceled"
)

const (
	DocumentStatusPending    = "pending"
	DocumentStatusProcessing = "processing"
	DocumentStatusCompleted  = "completed"
	DocumentStatusFailed     = "failed"
)

// === 错误类型常量 ===
const (
	ErrorTypePayload   = "invalid_payload"
	ErrorTypeParse     = "parse_error"
	ErrorTypeEmbedding = "embedding_error"
	ErrorTypeMilvus    = "milvus_write_error"
	ErrorTypeUnknown   = "unknown_error"
)

// NormalizeSourceFileType 规范化源文件类型（纯函数，不依赖外部包）
func NormalizeSourceFileType(fileType, fileName string) string {
	normalized := strings.ToLower(strings.TrimSpace(fileType))
	if normalized == "" && strings.TrimSpace(fileName) != "" {
		normalized = strings.TrimPrefix(strings.ToLower(filepath.Ext(fileName)), ".")
	}
	switch normalized {
	case "md", "markdown":
		return SourceFileTypeMarkdown
	case "txt", "text":
		return SourceFileTypeTXT
	case "pdf":
		return SourceFileTypePDF
	case "":
		return SourceFileTypeUnknown
	default:
		return normalized
	}
}

// DefaultSplitStrategyForSourceType 根据源文件类型返回默认切分策略
func DefaultSplitStrategyForSourceType(fileType string) string {
	switch NormalizeSourceFileType(fileType, "") {
	case SourceFileTypeMarkdown:
		return SplitStrategyMarkdownV1
	default:
		return SplitStrategyRecursiveV1
	}
}

// VersionForStrategy 根据策略名推断版本号
func VersionForStrategy(strategy string) string {
	normalized := strings.TrimSpace(strategy)
	if normalized == "" {
		return ""
	}
	if normalized == SplitStrategyLegacyRecursive {
		return "legacy"
	}
	parts := strings.Split(normalized, "_")
	last := parts[len(parts)-1]
	if strings.HasPrefix(last, "v") {
		return last
	}
	return "v1"
}

// ChunkMetadata 切片基础元数据，由 application 层构建后传递给 ChunkingPolicy
type ChunkMetadata struct {
	TenantID        uint64
	OperatorAdminID uint64
	KBID            uint64
	DocumentID      uint64
	FileName        string
	SourceFileType  string
	SplitStrategy   string
	SplitVersion    string
	Collection      string
	NormalizedPath  string
	Extra           map[string]any
}

// ToMap 将 ChunkMetadata 转换为 map[string]any，供 infrastructure 适配器使用
func (m *ChunkMetadata) ToMap() map[string]any {
	if m == nil {
		return map[string]any{}
	}
	result := map[string]any{
		"tenant_id":               m.TenantID,
		"operator_admin_id":       m.OperatorAdminID,
		"kb_id":                   m.KBID,
		"document_id":             m.DocumentID,
		"file_name":               m.FileName,
		KeySourceFileType:         m.SourceFileType,
		KeySplitStrategy:          m.SplitStrategy,
		KeySplitVersion:           m.SplitVersion,
		KeySplitStage:             SplitStagePrimary,
		KeyEmbeddingBuildStrategy: EmbeddingBuildStrategyRaw,
		KeyContextVersion:         ContextVersionRawContent,
	}
	if m.Collection != "" {
		result[KeyCollection] = m.Collection
	}
	if m.NormalizedPath != "" {
		result[KeyNormalizedPath] = m.NormalizedPath
	}
	for k, v := range m.Extra {
		if _, exists := result[k]; !exists {
			result[k] = v
		}
	}
	return result
}

// ContextOptions 上下文嵌入选项，对应 chunkmeta.ContextOptions
type ContextOptions struct {
	Enabled               bool
	Strategy              string
	MaxPrefixChars        int
	MaxContentChars       int
	SaveContentForDebug   bool
	StoredContentMaxChars int
}

// === 纯辅助函数 ===

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func percentileIntValues(values []int, percentile int) int {
	if len(values) == 0 {
		return 0
	}
	sorted := make([]int, len(values))
	copy(sorted, values)
	sort.Ints(sorted)
	rank := int(math.Ceil((float64(percentile)/100.0)*float64(len(sorted)))) - 1
	if rank < 0 {
		rank = 0
	}
	if rank >= len(sorted) {
		rank = len(sorted) - 1
	}
	return sorted[rank]
}

// readStringMeta 从 metadata map 中安全读取字符串值
func readStringMeta(metadata map[string]any, key string) string {
	if metadata == nil {
		return ""
	}
	value, ok := metadata[key]
	if !ok || value == nil {
		return ""
	}
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	default:
		return strings.TrimSpace(fmt.Sprint(typed))
	}
}

const (
	KeyContentHash     = "content_hash"
	KeyEmbeddingHash   = "embedding_hash"
	KeySnapshotVersion = "snapshot_version"
)
