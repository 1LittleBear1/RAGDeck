package infrastructure

import (
	"context"
	"testing"

	"github.com/cloudwego/eino/schema"

	"interview-agents/internal/contexts/retrieval/domain"
	retrieval "interview-agents/internal/milvus/retrieval"
)

func TestSchemaDocToCandidate(t *testing.T) {
	doc := &schema.Document{
		ID:      "chunk-1",
		Content: "test content",
		MetaData: map[string]interface{}{
			"score":       0.95,
			"route":       "dense",
			"document_id": uint64(42),
			"chunk_id":    "chunk-1",
			"file_name":   "test.pdf",
			"chunk_index": 3,
			"kb_id":       uint64(7),
			"collection":  "kb_collection_1",
		},
	}

	candidate := SchemaDocToCandidate(doc)
	if candidate.ID != "chunk-1" {
		t.Errorf("expected ID=chunk-1, got %s", candidate.ID)
	}
	if candidate.Content != "test content" {
		t.Errorf("expected Content=test content, got %s", candidate.Content)
	}
	if candidate.Score != 0.95 {
		t.Errorf("expected Score=0.95, got %f", candidate.Score)
	}
	if candidate.Route != "dense" {
		t.Errorf("expected Route=dense, got %s", candidate.Route)
	}
	if candidate.Citation.DocumentID != 42 {
		t.Errorf("expected DocumentID=42, got %d", candidate.Citation.DocumentID)
	}
	if candidate.Citation.KBID != 7 {
		t.Errorf("expected KBID=7, got %d", candidate.Citation.KBID)
	}
	if candidate.Citation.FileName != "test.pdf" {
		t.Errorf("expected FileName=test.pdf, got %s", candidate.Citation.FileName)
	}
	if candidate.Citation.ChunkIndex != 3 {
		t.Errorf("expected ChunkIndex=3, got %d", candidate.Citation.ChunkIndex)
	}
	if candidate.Source.Collection != "kb_collection_1" {
		t.Errorf("expected Collection=kb_collection_1, got %s", candidate.Source.Collection)
	}
}

func TestSchemaDocToCandidate_NilDoc(t *testing.T) {
	candidate := SchemaDocToCandidate(nil)
	if candidate.ID != "" {
		t.Errorf("expected empty ID for nil doc, got %s", candidate.ID)
	}
}

func TestCandidateToSchemaDoc(t *testing.T) {
	candidate := domain.CandidateDoc{
		ID:      "chunk-1",
		Content: "test content",
		Score:   0.9,
		Route:   "dense",
		Metadata: map[string]interface{}{
			"custom_field": "value",
		},
	}

	doc := CandidateToSchemaDoc(candidate)
	if doc.ID != "chunk-1" {
		t.Errorf("expected ID=chunk-1, got %s", doc.ID)
	}
	if doc.Content != "test content" {
		t.Errorf("expected Content=test content, got %s", doc.Content)
	}
	if doc.MetaData["score"] != 0.9 {
		t.Errorf("expected Metadata[score]=0.9, got %v", doc.MetaData["score"])
	}
	if doc.MetaData["route"] != "dense" {
		t.Errorf("expected Metadata[route]=dense, got %v", doc.MetaData["route"])
	}
	if doc.MetaData["custom_field"] != "value" {
		t.Errorf("expected Metadata[custom_field]=value, got %v", doc.MetaData["custom_field"])
	}
}

func TestSchemaDocsToCandidates_RoundTrip(t *testing.T) {
	docs := []*schema.Document{
		{ID: "d1", Content: "doc 1", MetaData: map[string]interface{}{"score": 0.9}},
		{ID: "d2", Content: "doc 2", MetaData: map[string]interface{}{"score": 0.8}},
	}
	candidates := SchemaDocsToCandidates(docs)
	if len(candidates) != 2 {
		t.Fatalf("expected 2 candidates, got %d", len(candidates))
	}
	// 转换回去
	back := CandidatesToSchemaDocs(candidates)
	if len(back) != 2 {
		t.Fatalf("expected 2 docs, got %d", len(back))
	}
	if back[0].ID != "d1" {
		t.Errorf("expected ID=d1, got %s", back[0].ID)
	}
}

func TestTopKDecisionToDomain(t *testing.T) {
	decision := retrieval.TopKDecision{
		CandidateTopK:  20,
		RequestedTopK:  5,
		FinalTopK:      5,
		TokenBudget:    4096,
		TruncateReason: "final_topk",
		PolicyVersion:  "phase2-rule-v1",
	}

	result := TopKDecisionToDomain(decision)
	if result.CandidateTopK != 20 {
		t.Errorf("expected CandidateTopK=20, got %d", result.CandidateTopK)
	}
	if result.FinalTopK != 5 {
		t.Errorf("expected FinalTopK=5, got %d", result.FinalTopK)
	}
	if result.PolicyVersion != "phase2-rule-v1" {
		t.Errorf("expected PolicyVersion=phase2-rule-v1, got %s", result.PolicyVersion)
	}
}

func TestEvidenceOutcomeToDomain(t *testing.T) {
	outcome := retrieval.EvidenceGateOutcome{
		Result:               retrieval.EvidenceGateResultRefused,
		RefusalReason:        retrieval.RefusalReasonNoRetrievalHit,
		CitationSupportScore: 0.5,
	}

	result := EvidenceOutcomeToDomain(outcome)
	if result.Result != domain.EvidenceGateResultRefused {
		t.Errorf("expected Result=%s, got %s", domain.EvidenceGateResultRefused, result.Result)
	}
	if result.RefusalReason != retrieval.RefusalReasonNoRetrievalHit {
		t.Errorf("expected RefusalReason=%s, got %s", retrieval.RefusalReasonNoRetrievalHit, result.RefusalReason)
	}
}

func TestTopKPolicyAdapter_Decide(t *testing.T) {
	adapter := NewTopKPolicyAdapter(retrieval.DynamicTopKConfig{
		Enabled: true,
		MinTopK: 3,
		MaxTopK: 10,
	})

	decision := adapter.Decide("test query", 20, 5)
	if decision.CandidateTopK != 20 {
		t.Errorf("expected CandidateTopK=20, got %d", decision.CandidateTopK)
	}
	if decision.FinalTopK < 1 {
		t.Errorf("expected FinalTopK >= 1, got %d", decision.FinalTopK)
	}
}

func TestFusionPolicyAdapter_Fuse(t *testing.T) {
	adapter := NewFusionPolicyAdapter(retrieval.FusionConfig{
		FusionStrategy: "minmax_v1",
		DenseWeight:    0.7,
		SparseWeight:   0.3,
	})

	dense := []domain.CandidateDoc{
		{ID: "d1", Content: "dense 1", Score: 0.9},
	}
	sparse := []domain.CandidateDoc{
		{ID: "s1", Content: "sparse 1", Score: 0.7},
	}

	fused := adapter.Fuse(dense, sparse)
	if len(fused) != 2 {
		t.Fatalf("expected 2 fused candidates, got %d", len(fused))
	}
}

func TestEvidencePolicyAdapter_Evaluate(t *testing.T) {
	adapter := NewEvidencePolicyAdapter(retrieval.EvidenceGateConfig{
		Enabled:             true,
		MinRerankScore:      0.3,
		MinEvidenceDensity:  0.2,
		MinCitationCoverage: 0.3,
	})

	candidates := []domain.CandidateDoc{
		{ID: "d1", Content: "test", Score: 0.9, Metadata: map[string]interface{}{"rerank_score": 0.9}},
	}
	decision := domain.RetrieveDecision{EvidenceDensity: 0.8}

	result := adapter.Evaluate("test query", candidates, decision)
	if result.Result == "" {
		t.Error("expected non-empty result")
	}
}

func TestRerankerAdapter_NilReranker(t *testing.T) {
	adapter := NewRerankerAdapter(nil)
	candidates := []domain.CandidateDoc{{ID: "d1", Content: "test"}}

	result, meta, err := adapter.Rerank(context.Background(), "query", candidates)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 1 {
		t.Errorf("expected 1 candidate, got %d", len(result))
	}
	if meta.Model != "" {
		t.Errorf("expected empty model, got %s", meta.Model)
	}
}

func TestRerankerAdapter_JaccardReranker(t *testing.T) {
	reranker := retrieval.NewJaccardReranker(&retrieval.JaccardRerankerConfig{
		TopK:      5,
		ModelName: "jaccard-v1",
		Version:   "jaccard-v1",
	})
	adapter := NewRerankerAdapter(reranker)

	candidates := []domain.CandidateDoc{
		{ID: "d1", Content: "hello world go", Score: 0.9, Metadata: map[string]interface{}{}},
		{ID: "d2", Content: "rust programming", Score: 0.7, Metadata: map[string]interface{}{}},
	}

	result, meta, err := adapter.Rerank(context.Background(), "go programming", candidates)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) == 0 {
		t.Fatal("expected non-empty result")
	}
	if meta.Model != "jaccard-v1" {
		t.Errorf("expected model=jaccard-v1, got %s", meta.Model)
	}
}

func TestDenseRetrieverAdapter_NilRetriever(t *testing.T) {
	adapter := NewDenseRetrieverAdapter(nil)
	_, err := adapter.Retrieve(context.Background(), "query", domain.RetrieveIntent{})
	if err == nil {
		t.Fatal("expected error when retriever is nil")
	}
}

func TestDenseRetrieverAdapter_EmptyQuery(t *testing.T) {
	adapter := NewDenseRetrieverAdapter(nil)
	_, err := adapter.Retrieve(context.Background(), "", domain.RetrieveIntent{})
	if err == nil {
		t.Fatal("expected error when query is empty")
	}
}
