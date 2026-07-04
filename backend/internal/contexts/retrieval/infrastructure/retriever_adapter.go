package infrastructure

import (
	"context"
	"fmt"

	"interview-agents/internal/contexts/retrieval/domain"
	retrieval "interview-agents/internal/milvus/retrieval"
)

// DenseRetrieverAdapter 包装现有 retrieval.RetrieverService，实现 domain.RetrieverPort。
// 该适配器将 domain.RetrieveIntent 转换为 retrieval.RetrieveOptions，
// 调用现有检索逻辑，并将 schema.Document 结果转换为 domain.CandidateDoc。
type DenseRetrieverAdapter struct {
	retriever *retrieval.RetrieverService
}

// NewDenseRetrieverAdapter 创建密集检索器适配器。
func NewDenseRetrieverAdapter(retriever *retrieval.RetrieverService) *DenseRetrieverAdapter {
	return &DenseRetrieverAdapter{retriever: retriever}
}

// Retrieve 执行密集检索，实现 domain.RetrieverPort。
func (a *DenseRetrieverAdapter) Retrieve(ctx context.Context, query string, intent domain.RetrieveIntent) ([]domain.CandidateDoc, error) {
	if a.retriever == nil {
		return nil, fmt.Errorf("dense retriever is not initialized")
	}
	if query == "" {
		return nil, fmt.Errorf("query is empty")
	}

	opts := IntentToOptions(intent)
	result, err := a.retriever.RetrieveWithOptionsAndMetrics(ctx, query, opts)
	if err != nil {
		return nil, err
	}
	return SchemaDocsToCandidates(result.Documents), nil
}
