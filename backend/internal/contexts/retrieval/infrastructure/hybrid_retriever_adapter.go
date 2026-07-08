package infrastructure

import (
	"context"
	"fmt"
	"strings"

	"interview-agents/internal/contexts/retrieval/domain"
	retrieval "interview-agents/internal/milvus/retrieval"
)

// HybridRetrieverAdapter 包装现有 retrieval.HybridRetriever，实现 domain.RetrieverPort。
//
// 注意：HybridRetriever 内部已经包含 dense + sparse + fusion + rerank + evidence gate 完整链路。
// 第一轮迁移不拆分 HybridRetriever，此适配器仅作为接口边界存在。
// 当使用此适配器时，application 层的 sparse retriever 可设为 nil，
// 因为 HybridRetriever 内部已处理双路检索。
type HybridRetrieverAdapter struct {
	retriever *retrieval.HybridRetriever
}

// NewHybridRetrieverAdapter 创建混合检索器适配器。
func NewHybridRetrieverAdapter(retriever *retrieval.HybridRetriever) *HybridRetrieverAdapter {
	return &HybridRetrieverAdapter{retriever: retriever}
}

// Retrieve 执行混合检索，实现 domain.RetrieverPort。
// 委托给 HybridRetriever.SearchWithMetrics，内部包含 dense+sparse 并发、融合、重排、证据门控。
func (a *HybridRetrieverAdapter) Retrieve(ctx context.Context, query string, intent domain.RetrieveIntent) ([]domain.CandidateDoc, error) {
	if a.retriever == nil {
		return nil, fmt.Errorf("hybrid retriever is not initialized")
	}
	if strings.TrimSpace(query) == "" {
		return nil, fmt.Errorf("query is empty")
	}

	opts := IntentToOptions(intent)
	result, err := a.retriever.SearchWithMetrics(ctx, query, opts)
	if err != nil {
		return nil, err
	}
	return SchemaDocsToCandidates(result.Documents), nil
}

// RetrieveWithMetrics 执行混合检索并返回完整指标。
// 供需要平台级指标的调用方使用（如日志、成本、审计）。
func (a *HybridRetrieverAdapter) RetrieveWithMetrics(ctx context.Context, query string, intent domain.RetrieveIntent) ([]domain.CandidateDoc, retrieval.SearchMetrics, error) {
	if a.retriever == nil {
		return nil, retrieval.SearchMetrics{}, fmt.Errorf("hybrid retriever is not initialized")
	}
	if strings.TrimSpace(query) == "" {
		return nil, retrieval.SearchMetrics{}, fmt.Errorf("query is empty")
	}

	opts := IntentToOptions(intent)
	result, err := a.retriever.SearchWithMetrics(ctx, query, opts)
	if err != nil {
		return nil, retrieval.SearchMetrics{}, err
	}
	return SchemaDocsToCandidates(result.Documents), result.Metrics, nil
}

// SearchRaw 执行混合检索并返回原始 SearchResult（含 Documents、Metrics、Debug）。
// 供 application 层 RetrieveExecutor 使用，当需要完整检索结果（而非仅 CandidateDoc）时调用。
func (a *HybridRetrieverAdapter) SearchRaw(ctx context.Context, query string, opts *retrieval.RetrieveOptions) (*retrieval.SearchResult, error) {
	if a.retriever == nil {
		return nil, fmt.Errorf("hybrid retriever is not initialized")
	}
	if strings.TrimSpace(query) == "" {
		return nil, fmt.Errorf("query is empty")
	}
	return a.retriever.SearchWithMetrics(ctx, query, opts)
}
