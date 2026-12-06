package domain

import (
	"crypto/sha1"
	"encoding/hex"
	"strings"
)

// embedding 内容构建相关常量
const (
	EmbeddingBuildStrategyTitleSection = "title_section_v1"
	ContextVersionChunkContextV1       = "chunk_context_v1"
)

// PrepareChunks 为切片列表构建 embedding 内容和上下文前缀。
// 此函数是 chunkmeta.PrepareChunksForIndexing 的 domain 等价实现，
// 行为完全一致，确保 golden 测试无差异。
func PrepareChunks(chunks []DocumentChunk, opts ContextOptions) {
	for i := range chunks {
		chunk := &chunks[i]
		if chunk.Metadata == nil {
			chunk.Metadata = make(map[string]any)
		}

		embeddingContent, prefix := BuildEmbeddingContent(chunk.Content, chunk.Metadata, opts)
		chunk.Metadata[KeyEmbeddingContent] = embeddingContent
		chunk.Metadata[KeyContentHash] = ComputeContentHash(chunk.Content)
		chunk.Metadata[KeyEmbeddingHash] = ComputeEmbeddingHash(embeddingContent)
		chunk.Metadata[KeyEmbeddingContentHash] = shortHash(embeddingContent)
		if prefix != "" {
			chunk.Metadata[KeyContextPrefix] = prefix
			chunk.Metadata[KeyContextPrefixHash] = shortHash(prefix)
		}

		if opts.Enabled {
			chunk.Metadata[KeyEmbeddingBuildStrategy] = firstNonEmptyStr(opts.Strategy, EmbeddingBuildStrategyTitleSection)
			chunk.Metadata[KeyContextVersion] = ContextVersionChunkContextV1
		} else {
			chunk.Metadata[KeyEmbeddingBuildStrategy] = EmbeddingBuildStrategyRaw
			chunk.Metadata[KeyContextVersion] = ContextVersionRawContent
		}
	}
}

// BuildEmbeddingContent 根据原始内容和元数据构建 embedding 内容和上下文前缀。
// 当上下文嵌入未启用时，直接返回原始内容。
func BuildEmbeddingContent(raw string, metadata map[string]any, opts ContextOptions) (string, string) {
	if !opts.Enabled {
		return raw, ""
	}

	title := firstNonEmptyStr(readStringMeta(metadata, "title"), readStringMeta(metadata, "file_name"))
	section := firstNonEmptyStr(readStringMeta(metadata, "hierarchy_path"), readStringMeta(metadata, "section_title"))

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
	content := truncateRunes(normalizeNewlines(raw), opts.MaxContentChars)
	if prefix == "" {
		return content, ""
	}
	return strings.TrimSpace(prefix + "\n" + content), prefix
}

// ResolveEmbeddingText 从切片中解析出用于 embedding 的文本内容
func ResolveEmbeddingText(chunk *DocumentChunk) string {
	if chunk == nil {
		return ""
	}
	if chunk.Metadata != nil {
		if value, ok := chunk.Metadata[KeyEmbeddingContent].(string); ok && strings.TrimSpace(value) != "" {
			return value
		}
	}
	return chunk.Content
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

func firstNonEmptyStr(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
