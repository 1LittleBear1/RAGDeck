package infrastructure

import (
	"context"
	"fmt"
	"interview-agents/internal/contexts/retrieval/domain"
	"interview-agents/internal/milvus/retrieval"
)

type SparseRetrieverAdapter struct{ Retriever *retrieval.SparseRetriever }

var _ domain.SparseRetrieverPort = (*SparseRetrieverAdapter)(nil)

func (a *SparseRetrieverAdapter) RetrieveSparse(ctx context.Context, query string, intent domain.RetrieveIntent) ([]domain.CandidateDoc, error) {
	docs, _, err := a.RetrieveSparseWithMetrics(ctx, query, intent)
	return docs, err
}

func (a *SparseRetrieverAdapter) RetrieveSparseWithMetrics(ctx context.Context, query string, intent domain.RetrieveIntent) ([]domain.CandidateDoc, retrieval.SparseSearchStats, error) {
	if a == nil || a.Retriever == nil {
		return nil, retrieval.SparseSearchStats{}, fmt.Errorf("稀疏检索器未初始化")
	}
	opts := IntentToOptions(intent)
	k := opts.CandidateTopK
	if k <= 0 {
		k = opts.TopK
	}
	req := &retrieval.HybridSearchRequest{Query: query, SparseQuery: intent.SparseQuery, Collection: opts.Collection, CandidateTopK: k, Expr: retrieval.BuildFilterExpr(opts)}
	docs, stats, err := a.Retriever.Search(ctx, req)
	return SchemaDocsToCandidates(docs), stats, err
}
