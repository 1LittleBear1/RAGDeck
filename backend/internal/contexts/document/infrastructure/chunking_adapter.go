package infrastructure

import (
	"context"
	"time"

	"interview-agents/internal/contexts/document/domain"
	"interview-agents/internal/milvus/chunking"
)

// ChunkingAdapter 包装现有 chunking.Strategy 的 ChunkingPolicy 适配器。
// 不改变切分算法，只做类型转换和元数据补全。
type ChunkingAdapter struct {
	strategy chunking.Strategy
}

// NewChunkingAdapter 创建切分适配器
func NewChunkingAdapter(strategy chunking.Strategy) *ChunkingAdapter {
	return &ChunkingAdapter{strategy: strategy}
}

// Split 将领域视图转换为 NormalizedDocument 后调用现有切分策略
func (a *ChunkingAdapter) Split(ctx context.Context, doc domain.NormalizedDocumentView, baseMeta map[string]any, normalizedPath string) ([]domain.DocumentChunk, error) {
	if a.strategy == nil {
		return nil, nil
	}

	// 补全 baseMeta 中与 milvus.NewKBDocumentMetadata().ToMap() 一致的字段，
	// 确保 chunk 元数据与旧路径完全一致
	enrichBaseMeta(baseMeta)

	normalizedDoc := viewToNormalizedDocument(doc)
	chunks, err := a.strategy.Split(ctx, chunking.Request{
		Document:       normalizedDoc,
		BaseMeta:       baseMeta,
		NormalizedPath: normalizedPath,
	})
	if err != nil {
		return nil, err
	}

	return schemaDocsToChunks(chunks), nil
}

// enrichBaseMeta 补全 baseMeta 中缺失的字段，使其与 milvus.NewKBDocumentMetadata().ToMap() 输出一致。
// 这些字段在 domain.ChunkMetadata.ToMap() 中不包含，因为它们是基础设施层的元数据。
func enrichBaseMeta(meta map[string]any) {
	if meta == nil {
		return
	}
	// milvus.DocumentMetadata.ToMap() 始终包含这些字段（即使为空）
	stringDefaults := map[string]string{
		"language":  "",
		"category":  "",
		"file_path": "",
		"title":     "",
	}
	for k, v := range stringDefaults {
		if _, exists := meta[k]; !exists {
			meta[k] = v
		}
	}
	// kb_scope 默认 "global"
	if _, exists := meta["kb_scope"]; !exists {
		meta["kb_scope"] = "global"
	}
	// created_at 使用当前时间，与 milvus.NewKBDocumentMetadata 行为一致
	if _, exists := meta["created_at"]; !exists {
		meta["created_at"] = time.Now().UTC().Format(time.RFC3339)
	}
	// chunk_index 和 total_chunks 初始为 0，后续由 finalizeChunks 覆盖
	if _, exists := meta["chunk_index"]; !exists {
		meta["chunk_index"] = 0
	}
	if _, exists := meta["total_chunks"]; !exists {
		meta["total_chunks"] = 0
	}
}
