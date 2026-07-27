package application

import (
	"testing"

	"github.com/cloudwego/eino/schema"
)

func TestAnnotateRetrieveDocs(t *testing.T) {
	docs := []*schema.Document{
		{ID: "doc-1", Content: "content-1", MetaData: map[string]interface{}{}},
		{ID: "doc-2", Content: "content-2", MetaData: nil},
	}
	AnnotateRetrieveDocs(docs, "kb-collection", HybridRetrieverVersion, true)

	if got := getStringMetadata(docs[0].MetaData, "collection"); got != "kb-collection" {
		t.Fatalf("collection = %q, want kb-collection", got)
	}
	if got := getStringMetadata(docs[0].MetaData, "retriever_version"); got != HybridRetrieverVersion {
		t.Fatalf("retriever_version = %q, want %q", got, HybridRetrieverVersion)
	}
	if got := getStringMetadata(docs[0].MetaData, "route"); got != "hybrid" {
		t.Fatalf("route = %q, want hybrid", got)
	}
	if docs[1].MetaData == nil {
		t.Fatal("MetaData should be initialized")
	}
	if got := getStringMetadata(docs[1].MetaData, "route"); got != "hybrid" {
		t.Fatalf("route = %q, want hybrid", got)
	}
}

func TestAnnotateRetrieveDocsPreservesExistingRoute(t *testing.T) {
	docs := []*schema.Document{
		{MetaData: map[string]interface{}{"route": "sparse"}},
	}
	AnnotateRetrieveDocs(docs, "col", DenseRetrieverVersion, true)
	if got := getStringMetadata(docs[0].MetaData, "route"); got != "sparse" {
		t.Fatalf("route = %q, want sparse (existing should be preserved)", got)
	}
}

func TestBuildStandardRefusalPayload(t *testing.T) {
	payload := BuildStandardRefusalPayload(EvidenceGateOutcome{
		Result:               EvidenceGateResultRefused,
		RefusalReason:        RefusalReasonOutOfKBScope,
		CitationSupportScore: 0.25,
	})
	if payload == nil {
		t.Fatal("expected refusal payload")
	}
	if payload.Reason != RefusalReasonOutOfKBScope {
		t.Fatalf("reason = %q, want %q", payload.Reason, RefusalReasonOutOfKBScope)
	}
	if payload.CitationSupportScore != 0.25 {
		t.Fatalf("citation_support_score = %.2f, want 0.25", payload.CitationSupportScore)
	}
	if len(payload.Suggestions) == 0 {
		t.Fatal("expected suggestions")
	}
}

func TestBuildStandardRefusalPayloadReturnsNilForPass(t *testing.T) {
	payload := BuildStandardRefusalPayload(EvidenceGateOutcome{
		Result: EvidenceGateResultPass,
	})
	if payload != nil {
		t.Fatal("expected nil for non-refused outcome")
	}
}

func TestBuildCitationCheckResponseReturnsNilWhenEmpty(t *testing.T) {
	result := BuildCitationCheckResponse(SearchMetrics{})
	if result != nil {
		t.Fatal("expected nil for empty metrics")
	}
}

func TestBuildCitationCheckResponseBuildsFromMetrics(t *testing.T) {
	result := BuildCitationCheckResponse(SearchMetrics{
		CitationSupported:      true,
		CitationSupportScore:   0.92,
		UnsupportedClaims:      []string{"claim-a"},
		UnsupportedClaimCount:  1,
		CitationCheckVersion:   "v1",
		CitationCheckLatencyMs: 12,
	})
	if result == nil {
		t.Fatal("expected non-nil result")
	}
	if !result.Supported || result.SupportScore != 0.92 {
		t.Fatalf("unexpected result: %+v", result)
	}
	if result.UnsupportedClaimCount != 1 {
		t.Fatalf("unsupported_claim_count = %d, want 1", result.UnsupportedClaimCount)
	}
}

func TestClassifyRewriteGainBucket(t *testing.T) {
	tests := []struct {
		name         string
		metrics      SearchMetrics
		finalCount   int
		resultStatus string
		want         string
	}{
		{name: "not applied", resultStatus: "success", want: "not_applied"},
		{name: "model rewrite success", metrics: SearchMetrics{RewriteApplied: true, ModelRewriteApplied: true}, finalCount: 2, resultStatus: "success", want: "model_gain_candidate"},
		{name: "refusal risk", metrics: SearchMetrics{RewriteApplied: true, EvidenceGateResult: EvidenceGateResultRefused}, resultStatus: "filtered_out", want: "risk_refusal"},
		{name: "error", metrics: SearchMetrics{RewriteApplied: true}, resultStatus: "error", want: "error"},
		{name: "no result", metrics: SearchMetrics{RewriteApplied: true}, finalCount: 0, resultStatus: "success", want: "risk_no_result"},
		{name: "route gain", metrics: SearchMetrics{RewriteApplied: true, RouteRewriteDense: "rule_based"}, finalCount: 3, resultStatus: "success", want: "route_gain_candidate"},
		{name: "generic gain", metrics: SearchMetrics{RewriteApplied: true}, finalCount: 3, resultStatus: "success", want: "gain_candidate"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ClassifyRewriteGainBucket(tt.metrics, tt.finalCount, tt.resultStatus); got != tt.want {
				t.Fatalf("ClassifyRewriteGainBucket() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestResolveEvidenceGateOutcomeReturnsExistingResult(t *testing.T) {
	metrics := SearchMetrics{
		EvidenceGateResult: EvidenceGateResultPass,
		RefusalReason:      "test-reason",
	}
	outcome := ResolveEvidenceGateOutcome("query", nil, metrics, EvidenceGateConfig{})
	if outcome.Result != EvidenceGateResultPass {
		t.Fatalf("result = %q, want %q", outcome.Result, EvidenceGateResultPass)
	}
	if outcome.RefusalReason != "test-reason" {
		t.Fatalf("refusal_reason = %q, want test-reason", outcome.RefusalReason)
	}
}
