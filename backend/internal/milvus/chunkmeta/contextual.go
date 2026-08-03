package chunkmeta

import (
	"crypto/sha1"
	"encoding/hex"
	"strings"

	"github.com/cloudwego/eino/schema"
)

const (
	KeyEmbeddingContent     = "embedding_content"      // 嵌入内容元数据键
	KeyEmbeddingContentHash = "embedding_content_hash"  // 嵌入内容哈希元数据键
	KeyContextPrefix        = "context_prefix"          // 上下文前缀元数据键
	KeyContextPrefixHash    = "context_prefix_hash"     // 上下文前缀哈希元数据键

	EmbeddingBuildStrategyTitleSection = "title_section_v1"  // 标题+章节嵌入构建策略
	ContextVersionChunkContextV1       = "chunk_context_v1"  // 块上下文版本 v1
)

// ContextOptions 上下文构建选项，控制嵌入内容的上下文前缀和调试信息保存。
type ContextOptions struct {
	Enabled               bool
	Strategy              string
	MaxPrefixChars        int
	MaxContentChars       int
	SaveContentForDebug   bool
	StoredContentMaxChars int
}

// PrepareChunksForIndexing 为索引准备文档块，构建带上下文前缀的嵌入内容并写入元数据。
func PrepareChunksForIndexing(docs []*schema.Document, opts ContextOptions) {
	for _, doc := range docs {
		if doc == nil {
			continue
		}
		if doc.MetaData == nil {
			doc.MetaData = make(map[string]interface{})
		}

		embeddingContent, prefix := BuildEmbeddingContent(doc.Content, doc.MetaData, opts)
		doc.MetaData[KeyEmbeddingContent] = embeddingContent
		doc.MetaData[KeyEmbeddingContentHash] = shortHash(embeddingContent)
		if prefix != "" {
			doc.MetaData[KeyContextPrefix] = prefix
			doc.MetaData[KeyContextPrefixHash] = shortHash(prefix)
		}

		if opts.Enabled {
			doc.MetaData[KeyEmbeddingBuildStrategy] = firstNonEmpty(opts.Strategy, EmbeddingBuildStrategyTitleSection)
			doc.MetaData[KeyContextVersion] = ContextVersionChunkContextV1
		} else {
			doc.MetaData[KeyEmbeddingBuildStrategy] = EmbeddingBuildStrategyRaw
			doc.MetaData[KeyContextVersion] = ContextVersionRawContent
		}
	}
}

// StripIndexOnlyMetadata 移除仅用于索引的元数据（嵌入内容和上下文前缀），节省存储空间。
func StripIndexOnlyMetadata(docs []*schema.Document, opts ContextOptions) {
	for _, doc := range docs {
		if doc == nil || doc.MetaData == nil {
			continue
		}
		if !opts.SaveContentForDebug {
			delete(doc.MetaData, KeyEmbeddingContent)
			delete(doc.MetaData, KeyContextPrefix)
			continue
		}

		if value, ok := doc.MetaData[KeyEmbeddingContent].(string); ok {
			doc.MetaData[KeyEmbeddingContent] = truncateRunes(value, opts.StoredContentMaxChars)
		}
		if value, ok := doc.MetaData[KeyContextPrefix].(string); ok {
			doc.MetaData[KeyContextPrefix] = truncateRunes(value, opts.StoredContentMaxChars)
		}
	}
}

// BuildEmbeddingContent 构建带上下文前缀的嵌入内容，将标题和章节路径作为前缀拼接到原始内容前。
// 返回（完整嵌入内容，上下文前缀）。
func BuildEmbeddingContent(raw string, metadata map[string]interface{}, opts ContextOptions) (string, string) {
	if !opts.Enabled {
		return raw, ""
	}

	title := firstNonEmpty(readString(metadata, "title"), readString(metadata, "file_name"))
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

	prefix := strings.Join(lines, "\n")
	prefix = truncateRunes(prefix, opts.MaxPrefixChars)
	content := truncateRunes(raw, opts.MaxContentChars)
	if prefix == "" {
		return content, ""
	}
	return strings.TrimSpace(prefix + "\n" + content), prefix
}

// ResolveEmbeddingText 获取文档的嵌入文本，优先使用元数据中的 embedding_content，否则返回原始内容。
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

func shortHash(value string) string {
	sum := sha1.Sum([]byte(strings.TrimSpace(value)))
	return hex.EncodeToString(sum[:8])
}

func truncateRunes(value string, limit int) string {
	if limit <= 0 {
		return strings.TrimSpace(value)
	}
	runes := []rune(strings.TrimSpace(value))
	if len(runes) <= limit {
		return string(runes)
	}
	return string(runes[:limit])
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
