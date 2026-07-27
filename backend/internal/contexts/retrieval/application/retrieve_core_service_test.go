package application

import (
	"context"
	"errors"
	"testing"

	"interview-agents/internal/contexts/retrieval/domain"
)

// mockRetrieverPort 实现 domain.RetrieverPort 用于测试。
type mockRetrieverPort struct {
	docs []domain.CandidateDoc
	err  error
}

func (m *mockRetrieverPort) Retrieve(_ context.Context, _ string, _ domain.RetrieveIntent) ([]domain.CandidateDoc, error) {
	return m.docs, m.err
}

// mockSparseRetrieverPort 实现 domain.SparseRetrieverPort 用于测试。
type mockSparseRetrieverPort struct {
	docs []domain.CandidateDoc
	err  error
}

func (m *mockSparseRetrieverPort) RetrieveSparse(_ context.Context, _ string, _ domain.RetrieveIntent) ([]domain.CandidateDoc, error) {
	return m.docs, m.err
}

// mockRerankerPort 实现 domain.RerankerPort 用于测试。
type mockRerankerPort struct {
	candidates []domain.CandidateDoc
	meta       domain.RerankMeta
	err        error
}

func (m *mockRerankerPort) Rerank(_ context.Context, _ string, candidates []domain.CandidateDoc) ([]domain.CandidateDoc, domain.RerankMeta, error) {
	if m.err != nil {
		return nil, domain.RerankMeta{}, m.err
	}
	if m.candidates != nil {
		return m.candidates, m.meta, nil
	}
	return candidates, m.meta, nil
}

// mockFusionPolicy 实现 domain.FusionPolicy 用于测试。
type mockFusionPolicy struct{}

func (m *mockFusionPolicy) Fuse(dense, sparse []domain.CandidateDoc) []domain.FusedCandidate {
	result := make([]domain.FusedCandidate, 0, len(dense)+len(sparse))
	for _, d := range dense {
		result = append(result, domain.FusedCandidate{
			Doc:          d,
			Key:          d.ID,
			Score:        d.Score,
			PrimaryRoute: domain.RouteDense,
		})
	}
	for _, s := range sparse {
		result = append(result, domain.FusedCandidate{
			Doc:          s,
			Key:          s.ID,
			Score:        s.Score,
			PrimaryRoute: domain.RouteSparse,
		})
	}
	return result
}

// mockTopKPolicy 实现 domain.TopKPolicy 用于测试。
type mockTopKPolicy struct {
	decision domain.RetrieveDecision
}

func (m *mockTopKPolicy) Decide(_ string, candidateTopK, requestedTopK int) domain.RetrieveDecision {
	if m.decision.FinalTopK > 0 {
		return m.decision
	}
	return domain.RetrieveDecision{
		CandidateTopK: candidateTopK,
		RequestedTopK: requestedTopK,
		FinalTopK:     requestedTopK,
	}
}

// mockEvidencePolicy 实现 domain.EvidencePolicy 用于测试。
type mockEvidencePolicy struct {
	result domain.EvidenceGateResult
}

func (m *mockEvidencePolicy) Evaluate(_ string, _ []domain.CandidateDoc, _ domain.RetrieveDecision) domain.EvidenceGateResult {
	return m.result
}

func TestRetrieveCoreService_RetrieveSuccess(t *testing.T) {
	service := NewRetrieveCoreService(RetrieveCoreDeps{
		DenseRetriever: &mockRetrieverPort{
			docs: []domain.CandidateDoc{
				{ID: "d1", Content: "dense doc 1", Score: 0.9},
				{ID: "d2", Content: "dense doc 2", Score: 0.8},
			},
		},
		SparseRetriever: &mockSparseRetrieverPort{
			docs: []domain.CandidateDoc{
				{ID: "s1", Content: "sparse doc 1", Score: 0.7},
			},
		},
		FusionPolicy:   &mockFusionPolicy{},
		TopKPolicy:     &mockTopKPolicy{},
		EvidencePolicy: &mockEvidencePolicy{result: domain.EvidenceGateResult{Result: domain.EvidenceGateResultPass}},
	})

	outcome, err := service.Retrieve(context.Background(), domain.RetrieveIntent{
		Query:         "test query",
		TopK:          5,
		CandidateTopK: 10,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if outcome.IsEmpty() {
		t.Error("expected non-empty outcome")
	}
	if len(outcome.Candidates) != 3 {
		t.Errorf("expected 3 candidates, got %d", len(outcome.Candidates))
	}
	if outcome.EmptyReason != domain.EmptyReasonNone {
		t.Errorf("expected EmptyReason=%s, got %s", domain.EmptyReasonNone, outcome.EmptyReason)
	}
}

func TestRetrieveCoreService_EmptyAfterRetrieve(t *testing.T) {
	service := NewRetrieveCoreService(RetrieveCoreDeps{
		DenseRetriever:  &mockRetrieverPort{docs: nil},
		SparseRetriever: &mockSparseRetrieverPort{docs: nil},
		FusionPolicy:    &mockFusionPolicy{},
		TopKPolicy:      &mockTopKPolicy{},
		EvidencePolicy:  &mockEvidencePolicy{result: domain.EvidenceGateResult{Result: domain.EvidenceGateResultRefused, RefusalReason: domain.RefusalReasonNoRetrievalHit}},
	})

	outcome, err := service.Retrieve(context.Background(), domain.RetrieveIntent{
		Query:         "test query",
		TopK:          5,
		CandidateTopK: 10,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !outcome.IsEmpty() {
		t.Error("expected empty outcome")
	}
	if outcome.EmptyReason != domain.EmptyReasonAfterFusion {
		t.Errorf("expected EmptyReason=%s, got %s", domain.EmptyReasonAfterFusion, outcome.EmptyReason)
	}
}

func TestRetrieveCoreService_BothRetrieversFail(t *testing.T) {
	service := NewRetrieveCoreService(RetrieveCoreDeps{
		DenseRetriever:  &mockRetrieverPort{err: errors.New("dense failed")},
		SparseRetriever: &mockSparseRetrieverPort{err: errors.New("sparse failed")},
		FusionPolicy:    &mockFusionPolicy{},
		TopKPolicy:      &mockTopKPolicy{},
	})

	_, err := service.Retrieve(context.Background(), domain.RetrieveIntent{
		Query:         "test query",
		TopK:          5,
		CandidateTopK: 10,
	})
	if err == nil {
		t.Fatal("expected error when both retrievers fail")
	}
}

func TestRetrieveCoreService_NilPortsSafe(t *testing.T) {
	service := NewRetrieveCoreService(RetrieveCoreDeps{})

	_, err := service.Retrieve(context.Background(), domain.RetrieveIntent{
		Query: "test query",
	})
	if err == nil {
		t.Fatal("expected error when dense retriever is nil")
	}
}

func TestDeduplicate(t *testing.T) {
	fused := []domain.FusedCandidate{
		{Doc: domain.CandidateDoc{ID: "dup1", Score: 0.9}, Key: "key1", Score: 0.9},
		{Doc: domain.CandidateDoc{ID: "dup2", Score: 0.7}, Key: "key1", Score: 0.7},
		{Doc: domain.CandidateDoc{ID: "uniq1", Score: 0.8}, Key: "key2", Score: 0.8},
	}
	result := deduplicate(fused)
	if len(result) != 2 {
		t.Fatalf("expected 2 docs after dedup, got %d", len(result))
	}
	if result[0].ID != "dup1" {
		t.Errorf("expected first doc to be dup1 (higher score), got %s", result[0].ID)
	}
}

func TestDeduplicate_Empty(t *testing.T) {
	result := deduplicate(nil)
	if len(result) != 0 {
		t.Errorf("expected 0 docs, got %d", len(result))
	}
}

func TestDeduplicate_NoKey(t *testing.T) {
	fused := []domain.FusedCandidate{
		{Doc: domain.CandidateDoc{ID: "nok1", Score: 0.5}, Key: "", Score: 0.5},
	}
	result := deduplicate(fused)
	if len(result) != 1 {
		t.Fatalf("expected 1 doc, got %d", len(result))
	}
}
