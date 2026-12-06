package application

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"interview-agents/internal/contexts/retrieval/domain"
)

// RetrieveCoreDeps 封装 RetrieveCoreService 的所有依赖。
// 所有依赖均为 domain 层定义的端口接口，不依赖具体基础设施实现。
type RetrieveCoreDeps struct {
	DenseRetriever  domain.RetrieverPort
	SparseRetriever domain.SparseRetrieverPort
	Reranker        domain.RerankerPort
	QueryRewriter   domain.QueryRewriterPort
	FusionPolicy    domain.FusionPolicy
	TopKPolicy      domain.TopKPolicy
	EvidencePolicy  domain.EvidencePolicy

	ParentChild     domain.ParentChildPort
	CitationChecker domain.CitationCheckerPort
}

// RetrieveCoreService 是检索用例编排服务，编排 domain 策略和端口。
//
// 第一轮迁移中，此服务作为 façade 骨架存在，不替换现有 kb.Retrieve 链路。
// 现有 kb.Retrieve 继续作为 compatibility adapter 运行，
// 后续迭代逐步将 kb.Retrieve 内部逻辑委托到此服务。
type RetrieveCoreService struct {
	denseRetriever  domain.RetrieverPort
	sparseRetriever domain.SparseRetrieverPort
	reranker        domain.RerankerPort
	queryRewriter   domain.QueryRewriterPort
	fusionPolicy    domain.FusionPolicy
	topKPolicy      domain.TopKPolicy
	evidencePolicy  domain.EvidencePolicy

	parentChild     domain.ParentChildPort
	citationChecker domain.CitationCheckerPort
}

// NewRetrieveCoreService 创建检索核心服务。
func NewRetrieveCoreService(deps RetrieveCoreDeps) *RetrieveCoreService {
	return &RetrieveCoreService{
		denseRetriever:  deps.DenseRetriever,
		sparseRetriever: deps.SparseRetriever,
		reranker:        deps.Reranker,
		queryRewriter:   deps.QueryRewriter,
		fusionPolicy:    deps.FusionPolicy,
		topKPolicy:      deps.TopKPolicy,
		evidencePolicy:  deps.EvidencePolicy,

		parentChild:     deps.ParentChild,
		citationChecker: deps.CitationChecker,
	}
}

// Retrieve 执行检索用例编排，按以下顺序：
//  1. 查询改写（若配置了 QueryRewriter）
//  2. dense + sparse 并行检索
//  3. 融合 + 去重
//  4. 重排
//  5. TopK 策略决策
//  6. 父子补全
//  7. 引用一致性检查
//  8. 证据门控评估
//
// 注意：semantic cache 的短路和回填由 CacheDecorator 负责，不在此方法内。
func (s *RetrieveCoreService) Retrieve(ctx context.Context, intent domain.RetrieveIntent) (domain.RetrieveOutcome, error) {
	if err := ctx.Err(); err != nil {
		return domain.RetrieveOutcome{}, err
	}
	intent = s.applyRewrite(ctx, intent)

	if err := ctx.Err(); err != nil {
		return domain.RetrieveOutcome{}, err
	}
	decision := s.decideTopK(intent)
	dense, sparse, denseErr, sparseErr := s.retrieveParallel(ctx, intent)

	if err := ctx.Err(); err != nil {
		return domain.RetrieveOutcome{}, err
	}
	if errors.Is(denseErr, context.Canceled) || errors.Is(sparseErr, context.Canceled) {
		return domain.RetrieveOutcome{}, context.Canceled
	}
	if denseErr != nil && sparseErr != nil {
		return domain.RetrieveOutcome{
			Decision:    decision,
			EmptyReason: domain.EmptyReasonAfterRetrieve,
			Metrics:     domain.RetrieveMetrics{},
		}, fmt.Errorf("hybrid retrieval failed: dense=%v sparse=%v", denseErr, sparseErr)
	}

	fused := s.fuse(dense, sparse)
	candidates := deduplicate(fused)

	if len(candidates) == 0 {
		evidence := s.evaluateEvidence(intent, candidates, decision)
		return domain.RetrieveOutcome{
			Decision:     decision,
			EvidenceGate: evidence,
			EmptyReason:  domain.EmptyReasonAfterFusion,
			Metrics: domain.RetrieveMetrics{
				DenseHits:  len(dense),
				SparseHits: len(sparse),
			},
		}, nil
	}

	if err := ctx.Err(); err != nil {
		return domain.RetrieveOutcome{}, err
	}
	candidates, rerankMeta := s.rerank(ctx, intent, candidates)
	if err := ctx.Err(); err != nil {
		return domain.RetrieveOutcome{}, err
	}
	candidates = s.fillParentChild(ctx, candidates)
	if err := ctx.Err(); err != nil {
		return domain.RetrieveOutcome{}, err
	}
	candidates = s.checkCitations(ctx, intent, candidates)
	if err := ctx.Err(); err != nil {
		return domain.RetrieveOutcome{}, err
	}
	evidence := s.evaluateEvidence(intent, candidates, decision)

	emptyReason := domain.EmptyReasonNone
	if len(candidates) == 0 {
		emptyReason = domain.EmptyReasonAfterFilter
	}

	return domain.RetrieveOutcome{
		Candidates:   candidates,
		Decision:     decision,
		EvidenceGate: evidence,
		EmptyReason:  emptyReason,
		Metrics: domain.RetrieveMetrics{
			DenseHits:  len(dense),
			SparseHits: len(sparse),
			HitCount:   len(dense) + len(sparse),
			FinalTopK:  len(candidates),
			RerankMs:   0,
			Strategy:   rerankMeta.Model,
		},
	}, nil
}

// applyRewrite 应用查询改写，返回更新后的 intent。
func (s *RetrieveCoreService) applyRewrite(ctx context.Context, intent domain.RetrieveIntent) domain.RetrieveIntent {
	if s.queryRewriter == nil {
		return intent
	}

	result, err := s.queryRewriter.Rewrite(ctx, intent.ResolveOriginalQuery(), intent)
	if err != nil || !result.Applied {
		return intent
	}

	intent.RewriteQuery = result.RewriteQuery
	intent.FinalQuery = result.FinalQuery
	intent.DenseQuery = result.DenseQuery
	intent.SparseQuery = result.SparseQuery
	intent.RewriteStrategy = result.Strategy
	intent.RewriteApplied = result.Applied
	return intent
}

// decideTopK 执行 TopK 策略决策。
func (s *RetrieveCoreService) decideTopK(intent domain.RetrieveIntent) domain.RetrieveDecision {
	if s.topKPolicy == nil {
		return domain.RetrieveDecision{
			CandidateTopK: intent.CandidateTopK,
			RequestedTopK: intent.TopK,
			FinalTopK:     intent.TopK,
		}
	}
	return s.topKPolicy.Decide(intent.ResolveFinalQuery(), intent.CandidateTopK, intent.TopK)
}

// retrieveParallel 并行执行 dense 和 sparse 检索。
func (s *RetrieveCoreService) retrieveParallel(ctx context.Context, intent domain.RetrieveIntent) (dense, sparse []domain.CandidateDoc, denseErr, sparseErr error) {
	if ctx.Err() != nil {
		return nil, nil, ctx.Err(), ctx.Err()
	}
	var wg sync.WaitGroup
	done := make(chan struct{}, 2)
	defer wg.Wait()
	wg.Add(2)

	go func() {
		defer wg.Done()
		defer func() { done <- struct{}{} }()
		if ctx.Err() != nil {
			denseErr = ctx.Err()
			return
		}
		if s.denseRetriever == nil {
			denseErr = fmt.Errorf("dense retriever is nil")
			return
		}
		dense, denseErr = s.denseRetriever.Retrieve(ctx, intent.DenseQuery, intent)
	}()

	go func() {
		defer wg.Done()
		defer func() { done <- struct{}{} }()
		if ctx.Err() != nil {
			sparseErr = ctx.Err()
			return
		}
		if s.sparseRetriever == nil {
			sparseErr = fmt.Errorf("sparse retriever is nil")
			return
		}
		sparse, sparseErr = s.sparseRetriever.RetrieveSparse(ctx, intent.SparseQuery, intent)
	}()

	for range 2 {
		select {
		case <-ctx.Done():
			wg.Wait()
			return nil, nil, ctx.Err(), ctx.Err()
		case <-done:
		}
	}
	return
}

// fuse 执行多路融合。
func (s *RetrieveCoreService) fuse(dense, sparse []domain.CandidateDoc) []domain.FusedCandidate {
	if s.fusionPolicy == nil {
		return nil
	}
	return s.fusionPolicy.Fuse(dense, sparse)
}

// rerank 执行重排。
func (s *RetrieveCoreService) rerank(ctx context.Context, intent domain.RetrieveIntent, candidates []domain.CandidateDoc) ([]domain.CandidateDoc, domain.RerankMeta) {
	if s.reranker == nil || len(candidates) == 0 {
		return candidates, domain.RerankMeta{}
	}
	reranked, meta, err := s.reranker.Rerank(ctx, intent.ResolveOriginalQuery(), candidates)
	if err != nil || len(reranked) == 0 {
		return candidates, domain.RerankMeta{}
	}
	return reranked, meta
}

// fillParentChild 执行父子补全。
func (s *RetrieveCoreService) fillParentChild(ctx context.Context, candidates []domain.CandidateDoc) []domain.CandidateDoc {
	if s.parentChild == nil || len(candidates) == 0 {
		return candidates
	}
	filled, _, err := s.parentChild.Fill(ctx, candidates)
	if err != nil || len(filled) == 0 {
		return candidates
	}
	return filled
}

// checkCitations 执行引用一致性检查并过滤。
func (s *RetrieveCoreService) checkCitations(ctx context.Context, intent domain.RetrieveIntent, candidates []domain.CandidateDoc) []domain.CandidateDoc {
	if s.citationChecker == nil || len(candidates) == 0 {
		return candidates
	}
	result := s.citationChecker.Check(ctx, intent.ResolveFinalQuery(), candidates)
	if result.Supported || len(candidates) <= 1 {
		return candidates
	}
	// 保留 citation_supported 的候选
	filtered := make([]domain.CandidateDoc, 0, len(candidates))
	for _, c := range candidates {
		if v, ok := c.Metadata["citation_supported"]; ok {
			if b, ok := v.(bool); ok && b {
				filtered = append(filtered, c)
			}
		} else {
			filtered = append(filtered, c)
		}
	}
	if len(filtered) == 0 {
		return candidates
	}
	return filtered
}

// evaluateEvidence 执行证据门控评估。
func (s *RetrieveCoreService) evaluateEvidence(intent domain.RetrieveIntent, candidates []domain.CandidateDoc, decision domain.RetrieveDecision) domain.EvidenceGateResult {
	if s.evidencePolicy == nil {
		return domain.EvidenceGateResult{Result: domain.EvidenceGateResultDisabled}
	}
	return s.evidencePolicy.Evaluate(intent.ResolveFinalQuery(), candidates, decision)
}

// deduplicate 对融合后的候选项去重，保留分数最高的。
func deduplicate(fused []domain.FusedCandidate) []domain.CandidateDoc {
	if len(fused) == 0 {
		return nil
	}
	seen := make(map[string]int, len(fused))
	result := make([]domain.CandidateDoc, 0, len(fused))
	for _, f := range fused {
		if f.Key == "" {
			result = append(result, f.Doc)
			continue
		}
		if idx, exists := seen[f.Key]; exists {
			if f.Score > result[idx].Score {
				result[idx] = f.Doc
			}
			continue
		}
		seen[f.Key] = len(result)
		result = append(result, f.Doc)
	}
	return result
}
