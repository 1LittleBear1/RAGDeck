package domain

import "strings"

// DocumentChunk 文档切片领域类型，表示解析切分后的一个可索引文本块。
// 不依赖 Eino schema.Document，由 infrastructure 适配器负责互转。
type DocumentChunk struct {
	// ID 切片唯一标识
	ID string
	// Content 切片文本内容
	Content string
	// Metadata 切片元数据，键名参考 metadata.go 中的常量
	Metadata map[string]any
}

// ChunkStats 切片统计信息，用于日志和 metrics 上报
type ChunkStats struct {
	AvgChunkChars               float64
	P95ChunkChars               int
	AvgEmbeddingChars           float64
	SemanticResplitCount        int
	MarkdownStructureChunkCount int
}

// SummarizeChunks 对切片列表进行纯统计计算，不依赖外部包
func SummarizeChunks(chunks []DocumentChunk) ChunkStats {
	if len(chunks) == 0 {
		return ChunkStats{}
	}

	chunkLens := make([]int, 0, len(chunks))
	embeddingLens := make([]int, 0, len(chunks))
	totalChunkChars := 0
	totalEmbeddingChars := 0
	semanticResplitCount := 0
	markdownStructureCount := 0

	for i := range chunks {
		chunk := &chunks[i]
		chunkLen := len([]rune(strings.TrimSpace(chunk.Content)))
		chunkLens = append(chunkLens, chunkLen)
		totalChunkChars += chunkLen

		if chunk.Metadata != nil {
			if value, ok := chunk.Metadata[KeyEmbeddingContent].(string); ok {
				embeddingLen := len([]rune(strings.TrimSpace(value)))
				embeddingLens = append(embeddingLens, embeddingLen)
				totalEmbeddingChars += embeddingLen
			}
			if enabled, ok := chunk.Metadata[KeySemanticSplitEnabled].(bool); ok && enabled {
				semanticResplitCount++
			}
			if strategy, ok := chunk.Metadata[KeySplitStrategy].(string); ok && strategy == SplitStrategyMarkdownV1 {
				markdownStructureCount++
			}
		}
	}

	return ChunkStats{
		AvgChunkChars:               float64(totalChunkChars) / float64(maxInt(len(chunkLens), 1)),
		P95ChunkChars:               percentileIntValues(chunkLens, 95),
		AvgEmbeddingChars:           float64(totalEmbeddingChars) / float64(maxInt(len(embeddingLens), 1)),
		SemanticResplitCount:        semanticResplitCount,
		MarkdownStructureChunkCount: markdownStructureCount,
	}
}
