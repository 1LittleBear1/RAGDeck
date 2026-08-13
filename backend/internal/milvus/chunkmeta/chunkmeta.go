package chunkmeta

import (
	"fmt"
	"path/filepath"
	"strings"
)

const (
	KeySplitStrategy            = "split_strategy"                // 切分策略元数据键
	KeySplitVersion             = "split_version"                 // 切分版本元数据键
	KeySplitStage               = "split_stage"                   // 切分阶段元数据键
	KeySourceFileType           = "source_file_type"              // 源文件类型元数据键
	KeySemanticSplitEnabled     = "semantic_split_enabled"        // 语义切分开关元数据键
	KeySemanticSplitScore       = "semantic_split_score"          // 语义切分分数元数据键
	KeySemanticParentSection    = "semantic_parent_section_id"    // 语义父章节 ID 元数据键
	KeySemanticBreakpointMethod = "semantic_breakpoint_method"    // 语义断点方法元数据键
	KeyAgenticChunkingMode      = "agentic_chunking_mode"         // Agentic 切分模式元数据键
	KeyAgenticShadowGenerated   = "agentic_shadow_generated"      // Agentic 影子生成标记元数据键
	KeyAgenticShadowCandidates  = "agentic_shadow_candidate_count" // Agentic 影子候选数元数据键
	KeyEmbeddingBuildStrategy   = "embedding_build_strategy"      // 嵌入构建策略元数据键
	KeyContextVersion           = "context_version"               // 上下文版本元数据键

	SplitStrategyRecursiveV1      = "recursive_v1"              // 递归切分策略 v1
	SplitStrategyMarkdownV1       = "markdown_structure_v1"     // Markdown 结构切分策略 v1
	SplitStrategyLegacyRecursive  = "legacy_recursive"          // 旧版递归切分策略
	SplitStagePrimary             = "primary"                   // 主切分阶段
	EmbeddingBuildStrategyRaw     = "raw_content_embedding"     // 原始内容嵌入构建策略
	ContextVersionRawContent      = "raw_content_v1"            // 原始内容上下文版本 v1
	SemanticBreakpointEmbeddingV1 = "embedding_similarity_v1"   // 嵌入相似度语义断点方法 v1
	AgenticChunkingModeShadow     = "shadow"                    // Agentic 切分影子模式
	SourceFileTypeMarkdown        = "markdown"                  // Markdown 文件类型
	SourceFileTypeTXT             = "txt"                       // 纯文本文件类型
	SourceFileTypePDF             = "pdf"                       // PDF 文件类型
	SourceFileTypeUnknownFallback = "unknown"                   // 未知文件类型（回退值）
)

// NormalizeSourceFileType 标准化源文件类型，支持从文件类型或文件名推断。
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
		return SourceFileTypeUnknownFallback
	default:
		return normalized
	}
}

// DefaultSplitStrategyForSourceType 根据源文件类型返回默认切分策略。
func DefaultSplitStrategyForSourceType(fileType string) string {
	switch NormalizeSourceFileType(fileType, "") {
	case SourceFileTypeMarkdown:
		return SplitStrategyMarkdownV1
	default:
		return SplitStrategyRecursiveV1
	}
}

// VersionForStrategy 从切分策略名称中提取版本号，如 "recursive_v1" 返回 "v1"。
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

// ApplyDefaults 为文档元数据填充默认值，确保切分策略、版本、阶段等字段不为空。
func ApplyDefaults(metadata map[string]interface{}, defaultSplitStrategy string) map[string]interface{} {
	if metadata == nil {
		metadata = make(map[string]interface{})
	}

	splitStrategy := readString(metadata, KeySplitStrategy)
	if splitStrategy == "" {
		splitStrategy = strings.TrimSpace(defaultSplitStrategy)
	}
	if splitStrategy == "" {
		splitStrategy = SplitStrategyLegacyRecursive
	}
	metadata[KeySplitStrategy] = splitStrategy

	if readString(metadata, KeySplitVersion) == "" {
		metadata[KeySplitVersion] = VersionForStrategy(splitStrategy)
	}
	if readString(metadata, KeySplitStage) == "" {
		metadata[KeySplitStage] = SplitStagePrimary
	}
	if _, exists := metadata[KeySemanticSplitEnabled]; !exists {
		metadata[KeySemanticSplitEnabled] = false
	}
	if readString(metadata, KeyEmbeddingBuildStrategy) == "" {
		metadata[KeyEmbeddingBuildStrategy] = EmbeddingBuildStrategyRaw
	}
	if readString(metadata, KeyContextVersion) == "" {
		metadata[KeyContextVersion] = ContextVersionRawContent
	}

	return metadata
}

func readString(metadata map[string]interface{}, key string) string {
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
