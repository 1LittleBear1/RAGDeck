package application

import (
	"reflect"
	"testing"

	"interview-agents/internal/contexts/retrieval/domain"
	"interview-agents/internal/milvus/retrieval"

	"github.com/cloudwego/eino/schema"
)

func TestTargetProfileOptionsAndTrace(t *testing.T) {
	p, f, err := domain.ResolveSearchPolicy("strict_policy", map[string]any{"title": "policy"})
	if err != nil {
		t.Fatal(err)
	}
	params := ExecuteSearchParams{Query: "refund", TenantID: 9, TopK: 20, Profile: p, MetadataFilter: f}
	target := RetrieveTargetSpec{KBIDs: []uint64{3, 4}, Collection: "chunks"}
	base := DynamicTopKConfig{Enabled: true, StrategicEnabled: true, StrategicBudgetRatio: .8}
	opts := RetrieveOptionsFromApp(targetRetrieveOptions(params, target, base))
	if opts.TenantID != 9 || !reflect.DeepEqual(opts.AllowedKBIDs, target.KBIDs) || opts.TopK != 8 || opts.CandidateTopK != 30 || opts.MetadataFilterExpr != f.Expr || opts.EvidenceGateOverride.MinRerankScore != .45 || opts.DynamicTopKOverride.TokenBudget != 2600 || opts.DynamicTopKOverride.StrategicBudgetRatio != .8 {
		t.Fatalf("%+v", opts)
	}
	params.ExperimentDecision.Matched = true
	params.ExperimentDecision.Override.CandidateTopK = 36
	if opts := targetRetrieveOptions(params, target, base); opts.CandidateTopK != 36 {
		t.Fatal(opts)
	}
	raw := retrieval.SearchMetrics{StrategyProfile: p.Name, StrategyProfileSource: p.Source, EffectiveDenseWeight: p.DenseWeight, EffectiveSparseWeight: p.SparseWeight, MetadataFilterApplied: true, MetadataFilterDigest: f.Digest, MetadataFilterFields: f.FieldNames}
	item := SearchResultToApp(&retrieval.SearchResult{Metrics: raw})
	if !reflect.DeepEqual(SearchMetricsFromApp(item.Metrics), raw) {
		t.Fatal(item.Metrics)
	}
	merged := MergeSearchResults([]*SearchResult{item, item}, "chunks", 6, true)
	trace := BuildDebugTraceResponse(DebugTraceLogInput{}, merged.Metrics, nil, nil, DebugTraceThresholds{})
	if trace.StrategyProfile != p.Name || trace.StrategyProfileSource != p.Source || trace.EffectiveDenseWeight != p.DenseWeight || trace.EffectiveSparseWeight != p.SparseWeight || !trace.MetadataFilterApplied || trace.MetadataFilterDigest != f.Digest || !reflect.DeepEqual(trace.MetadataFilterFields, f.FieldNames) {
		t.Fatal(trace)
	}
}

func TestMergedProfileEvaluatesFinalEvidence(t *testing.T) {
	p, err := domain.ResolveStrategyProfile("strict_policy")
	if err != nil {
		t.Fatal(err)
	}
	params := ExecuteSearchParams{Query: "refund", Profile: p}
	result := SearchResult{Metrics: SearchMetrics{EvidenceGateResult: "refused", RefusalReason: "no_retrieval_hit"}, Documents: []*schema.Document{{ID: "a", Content: "refund", MetaData: map[string]any{"document_id": 7, "rerank_score": 0.9}}}}
	applyMergedProfile(params, &result, nil)
	if result.Metrics.EvidenceGateResult != "pass" || result.Metrics.RefusalReason != "" || result.Metrics.TokenBudget != p.TokenBudget {
		t.Fatal(result.Metrics)
	}
	result.Documents[0].MetaData["rerank_score"] = 0.25
	applyMergedProfile(params, &result, nil)
	if result.Metrics.EvidenceGateResult != "refused" {
		t.Fatal(result.Metrics)
	}
}
