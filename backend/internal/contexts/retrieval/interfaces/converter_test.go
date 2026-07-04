package interfaces

import (
	"testing"

	"interview-agents/internal/contexts/retrieval/domain"
)

func TestCandidateToItemDTO(t *testing.T) {
	candidate := domain.CandidateDoc{
		ID:      "chunk-1",
		Content: "test content",
		Score:   0.95,
		Citation: domain.CitationInfo{
			KBID:       7,
			DocumentID: 42,
			ChunkID:    "chunk-1",
			FileName:   "test.pdf",
			ChunkIndex: 3,
		},
		Source: domain.SourceInfo{
			Route:            "dense",
			Collection:       "kb_collection_1",
			RetrieverVersion: "phase2-hybrid-v1",
		},
	}

	dto := CandidateToItemDTO(candidate)
	if dto.Content != "test content" {
		t.Errorf("expected Content=test content, got %s", dto.Content)
	}
	if dto.Score != 0.95 {
		t.Errorf("expected Score=0.95, got %f", dto.Score)
	}
	if dto.Citation.KBID != 7 {
		t.Errorf("expected KBID=7, got %d", dto.Citation.KBID)
	}
	if dto.Citation.DocumentID != 42 {
		t.Errorf("expected DocumentID=42, got %d", dto.Citation.DocumentID)
	}
	if dto.Source.Route != "dense" {
		t.Errorf("expected Route=dense, got %s", dto.Source.Route)
	}
}

func TestCandidatesToItemDTOs_Empty(t *testing.T) {
	items := CandidatesToItemDTOs(nil)
	if len(items) != 0 {
		t.Errorf("expected 0 items, got %d", len(items))
	}
}

func TestCandidatesToItemDTOs_NonEmpty(t *testing.T) {
	candidates := []domain.CandidateDoc{
		{ID: "d1", Content: "doc 1", Score: 0.9},
		{ID: "d2", Content: "doc 2", Score: 0.8},
	}
	items := CandidatesToItemDTOs(candidates)
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items))
	}
	if items[0].Content != "doc 1" {
		t.Errorf("expected Content=doc 1, got %s", items[0].Content)
	}
}

func TestOutcomeToResultDTO(t *testing.T) {
	outcome := domain.RetrieveOutcome{
		Candidates: []domain.CandidateDoc{
			{ID: "d1", Content: "doc 1", Score: 0.9},
		},
		EvidenceGate: domain.EvidenceGateResult{
			Result:        domain.EvidenceGateResultRefused,
			RefusalReason: domain.RefusalReasonNoRetrievalHit,
		},
		EmptyReason: domain.EmptyReasonAfterRetrieve,
	}

	dto := OutcomeToResultDTO(outcome, "req-123")
	if dto.RequestID != "req-123" {
		t.Errorf("expected RequestID=req-123, got %s", dto.RequestID)
	}
	if len(dto.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(dto.Items))
	}
	if dto.EvidenceGateResult != domain.EvidenceGateResultRefused {
		t.Errorf("expected EvidenceGateResult=%s, got %s", domain.EvidenceGateResultRefused, dto.EvidenceGateResult)
	}
	if dto.Refusal == nil {
		t.Fatal("expected Refusal to be set")
	}
	if dto.Refusal.Reason != domain.RefusalReasonNoRetrievalHit {
		t.Errorf("expected Refusal.Reason=%s, got %s", domain.RefusalReasonNoRetrievalHit, dto.Refusal.Reason)
	}
}

func TestOutcomeToResultDTO_NoRefusal(t *testing.T) {
	outcome := domain.RetrieveOutcome{
		Candidates: []domain.CandidateDoc{
			{ID: "d1", Content: "doc 1", Score: 0.9},
		},
		EvidenceGate: domain.EvidenceGateResult{
			Result: domain.EvidenceGateResultPass,
		},
	}

	dto := OutcomeToResultDTO(outcome, "req-456")
	if dto.Refusal != nil {
		t.Error("expected Refusal to be nil for pass result")
	}
}

func TestRequestDTOToIntent(t *testing.T) {
	dto := RetrieveRequestDTO{
		Query:    "test query",
		KBIDs:    []uint64{1, 2},
		TopK:     5,
		RequestID: "req-789",
	}

	intent := RequestDTOToIntent(dto)
	if intent.Query != "test query" {
		t.Errorf("expected Query=test query, got %s", intent.Query)
	}
	if intent.TopK != 5 {
		t.Errorf("expected TopK=5, got %d", intent.TopK)
	}
	if len(intent.KBIDs) != 2 {
		t.Fatalf("expected 2 KBIDs, got %d", len(intent.KBIDs))
	}
	if intent.RequestID != "req-789" {
		t.Errorf("expected RequestID=req-789, got %s", intent.RequestID)
	}
}
