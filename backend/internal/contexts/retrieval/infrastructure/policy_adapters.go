package infrastructure

import (
	"context"
	"strings"

	"github.com/cloudwego/eino/schema"

	"interview-agents/internal/contexts/retrieval/domain"
	retrieval "interview-agents/internal/milvus/retrieval"
)

// FusionPolicyAdapter 包装现有 retrieval.FuseRouteCandidates 函数，实现 domain.FusionPolicy。
// 将 domain.CandidateDoc 转换为 schema.Document，调用现有融合逻辑，再转换回 domain 类型。
type FusionPolicyAdapter struct {
	config retrieval.FusionConfig
}

// NewFusionPolicyAdapter 创建融合策略适配器。
func NewFusionPolicyAdapter(config retrieval.FusionConfig) *FusionPolicyAdapter {
	return &FusionPolicyAdapter{config: config}
}

// Fuse 对 dense 和 sparse 候选做归一化并生成统一主分，实现 domain.FusionPolicy。
func (a *FusionPolicyAdapter) Fuse(dense, sparse []domain.CandidateDoc) []domain.FusedCandidate {
	denseDocs := candidatesToFusedSchemaDocs(dense, domain.RouteDense)
	sparseDocs := candidatesToFusedSchemaDocs(sparse, domain.RouteSparse)

	fused := retrieval.FuseRouteCandidates(denseDocs, sparseDocs, a.config)
	result := make([]domain.FusedCandidate, 0, len(fused))
	for _, f := range fused {
		result = append(result, FusedDocToDomain(f))
	}
	return result
}

// candidatesToFusedSchemaDocs 将 CandidateDoc 列表转换为带路由标注的 schema.Document 列表。
func candidatesToFusedSchemaDocs(candidates []domain.CandidateDoc, route string) []*schema.Document {
	docs := make([]*schema.Document, 0, len(candidates))
	for _, c := range candidates {
		doc := CandidateToSchemaDoc(c)
		if doc.MetaData == nil {
			doc.MetaData = make(map[string]interface{})
		}
		if route != "" {
			doc.MetaData["route"] = route
		}
		if c.Score > 0 {
			switch route {
			case domain.RouteDense:
				doc.MetaData["dense_score"] = c.Score
			case domain.RouteSparse:
				doc.MetaData["sparse_score"] = c.Score
			}
		}
		docs = append(docs, doc)
	}
	return docs
}

// TopKPolicyAdapter 包装现有 retrieval.DecideDynamicTopK 函数，实现 domain.TopKPolicy。
type TopKPolicyAdapter struct {
	config retrieval.DynamicTopKConfig
}

// NewTopKPolicyAdapter 创建 TopK 策略适配器。
func NewTopKPolicyAdapter(config retrieval.DynamicTopKConfig) *TopKPolicyAdapter {
	return &TopKPolicyAdapter{config: config}
}

// Decide 根据查询和候选数量决定最终 TopK，实现 domain.TopKPolicy。
func (a *TopKPolicyAdapter) Decide(query string, candidateTopK, requestedTopK int) domain.RetrieveDecision {
	decision := retrieval.DecideDynamicTopK(query, candidateTopK, requestedTopK, a.config)
	return TopKDecisionToDomain(decision)
}

// EvidencePolicyAdapter 包装现有 retrieval.EvaluateEvidenceGate 函数，实现 domain.EvidencePolicy。
type EvidencePolicyAdapter struct {
	config retrieval.EvidenceGateConfig
}

// NewEvidencePolicyAdapter 创建证据门控策略适配器。
func NewEvidencePolicyAdapter(config retrieval.EvidenceGateConfig) *EvidencePolicyAdapter {
	return &EvidencePolicyAdapter{config: config}
}

// Evaluate 评估检索结果的证据质量，实现 domain.EvidencePolicy。
func (a *EvidencePolicyAdapter) Evaluate(query string, candidates []domain.CandidateDoc, decision domain.RetrieveDecision) domain.EvidenceGateResult {
	docs := CandidatesToSchemaDocs(candidates)
	metrics := retrieval.SearchMetrics{
		EvidenceDensity: decision.EvidenceDensity,
	}
	outcome := retrieval.EvaluateEvidenceGate(query, docs, metrics, a.config)
	return EvidenceOutcomeToDomain(outcome)
}

// QueryRewriterAdapter 包装现有 retrieval.QueryRewriter 接口，实现 domain.QueryRewriterPort。
type QueryRewriterAdapter struct {
	rewriter retrieval.QueryRewriter
}

// NewQueryRewriterAdapter 创建查询改写器适配器。
func NewQueryRewriterAdapter(rewriter retrieval.QueryRewriter) *QueryRewriterAdapter {
	return &QueryRewriterAdapter{rewriter: rewriter}
}

// Rewrite 改写查询，实现 domain.QueryRewriterPort。
func (a *QueryRewriterAdapter) Rewrite(ctx context.Context, query string, intent domain.RetrieveIntent) (domain.RewriteResult, error) {
	if a.rewriter == nil {
		return domain.RewriteResult{
			RewriteQuery: query,
			FinalQuery:   query,
			DenseQuery:   query,
			SparseQuery:  query,
			Applied:      false,
			Strategy:     "none",
		}, nil
	}

	result := a.rewriter.Rewrite(ctx, retrieval.QueryRewriteRequest{
		Query:         query,
		KBID:          intent.ActiveGlobalKBID,
		KBScope:       intent.KBScope,
		Language:      retrieval.DocumentLanguage(intent.Language),
		Category:      retrieval.DocumentCategory(intent.Category),
		Collection:    intent.Collection,
		RequestID:     intent.RequestID,
		CandidateTopK: intent.CandidateTopK,
	})

	return domain.RewriteResult{
		RewriteQuery: result.RewriteQuery,
		FinalQuery:   result.FinalQuery,
		DenseQuery:   result.DenseQuery,
		SparseQuery:  result.SparseQuery,
		Applied:      result.Applied,
		Strategy:     strings.TrimSpace(result.Strategy),
	}, nil
}
