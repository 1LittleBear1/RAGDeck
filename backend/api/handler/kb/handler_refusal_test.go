package kb

import (
	"encoding/json"
	"testing"

	retrievalapp "interview-agents/internal/contexts/retrieval/application"
)

func TestBuildStandardRefusalPayload(t *testing.T) {
	payload := retrievalapp.BuildStandardRefusalPayload(retrievalapp.EvidenceGateOutcome{
		Result:               retrievalapp.EvidenceGateResultRefused,
		RefusalReason:        retrievalapp.RefusalReasonOutOfKBScope,
		CitationSupportScore: 0.25,
	})
	if payload == nil {
		t.Fatal("expected refusal payload")
	}
	if payload.Reason != retrievalapp.RefusalReasonOutOfKBScope {
		t.Fatalf("reason = %q, want %q", payload.Reason, retrievalapp.RefusalReasonOutOfKBScope)
	}
	if payload.CitationSupportScore != 0.25 {
		t.Fatalf("citation_support_score = %.2f, want 0.25", payload.CitationSupportScore)
	}
	if len(payload.Suggestions) == 0 {
		t.Fatal("expected suggestions")
	}
}

func TestRetrieveResponseWithRefusalJSON(t *testing.T) {
	resp := retrieveResponse{
		RequestID:          "req-1",
		Items:              []retrieveItem{},
		EvidenceGateResult: retrievalapp.EvidenceGateResultRefused,
		CitationCheck: &retrievalapp.CitationCheckResult{
			Supported:             false,
			SupportScore:          0.3,
			UnsupportedClaims:     []string{"scheduler detail"},
			UnsupportedClaimCount: 1,
			Version:               "phase3-citation-v1",
			LatencyMs:             8,
		},
		Refusal: &retrievalapp.RefusalPayload{
			Reason:               retrievalapp.RefusalReasonLowRerankConfidence,
			Message:              "evidence too weak",
			Suggestions:          []string{"narrow the question"},
			CitationSupportScore: 0.3,
		},
	}

	data, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}

	if parsed["evidence_gate_result"] != retrievalapp.EvidenceGateResultRefused {
		t.Fatalf("evidence_gate_result = %v, want %q", parsed["evidence_gate_result"], retrievalapp.EvidenceGateResultRefused)
	}
	refusal, ok := parsed["refusal"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected refusal object, got %T", parsed["refusal"])
	}
	if refusal["reason"] != retrievalapp.RefusalReasonLowRerankConfidence {
		t.Fatalf("reason = %v, want %q", refusal["reason"], retrievalapp.RefusalReasonLowRerankConfidence)
	}
	citationCheck, ok := parsed["citation_check"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected citation_check object, got %T", parsed["citation_check"])
	}
	if citationCheck["unsupported_claim_count"] != float64(1) {
		t.Fatalf("unsupported_claim_count = %v, want 1", citationCheck["unsupported_claim_count"])
	}
}
