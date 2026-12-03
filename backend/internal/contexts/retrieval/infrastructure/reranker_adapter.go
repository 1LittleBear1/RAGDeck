package infrastructure

import (
	"context"

	"interview-agents/internal/contexts/retrieval/domain"
	retrieval "interview-agents/internal/milvus/retrieval"
)

// RerankerAdapter 包装现有 retrieval.Reranker 接口，实现 domain.RerankerPort。
//
// 该适配器适用于所有 Reranker 实现，包括 JaccardReranker、ConfigurableReranker、CrossEncoderReranker。
// Cross-Encoder gRPC 连接在构造 Reranker 时创建，不 per request 创建，满足连接复用约束。
type RerankerAdapter struct {
	reranker retrieval.Reranker
}

// NewRerankerAdapter 创建重排器适配器。
// reranker 参数应为已初始化的 Reranker 实现（含已建立的 gRPC 连接）。
func NewRerankerAdapter(reranker retrieval.Reranker) *RerankerAdapter {
	return &RerankerAdapter{reranker: reranker}
}

// Rerank 对候选文档进行重排，实现 domain.RerankerPort。
// 将 domain.CandidateDoc 转换为 schema.Document，调用现有 Reranker，再转换回 domain 类型。
func (a *RerankerAdapter) Rerank(ctx context.Context, query string, candidates []domain.CandidateDoc) ([]domain.CandidateDoc, domain.RerankMeta, error) {
	if a.reranker == nil || len(candidates) == 0 {
		return candidates, domain.RerankMeta{}, nil
	}

	docs := CandidatesToSchemaDocs(candidates)
	result, err := a.reranker.Rerank(ctx, query, docs)
	if err != nil {
		return candidates, domain.RerankMeta{}, err
	}

	reranked, meta := RerankResultToDomain(result)
	for idx, c := range reranked {
		if _, ok := c.Metadata["rerank_score"]; ok {
			reranked[idx].Score = readFloatMetadata(c.Metadata, "rerank_score")
		}
	}
	return reranked, meta, nil
}
