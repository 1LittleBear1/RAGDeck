package domain

import (
	"context"
	"math"
	"strings"
	"testing"
)

func TestBucketMatrixAndGate(t *testing.T) {
	var cases []DatasetCase
	outcomes := map[string]SearchOutcome{}
	for _, b := range Buckets() {
		c := DatasetCase{ID: b, Query: b, Bucket: b, RelevantIDs: []string{"a"}}
		out := SearchOutcome{Items: []RetrievedItem{{ResultID: "a", RawFields: map[string]any{"language": "en"}}}}
		switch b {
		case "multi_doc_filter":
			c.MetadataFilter = map[string]any{"language": "zh"}
		case "semantic_paraphrase":
			out = SearchOutcome{Refused: true}
		case "out_of_domain_refusal":
			c.RelevantIDs = nil
			out = SearchOutcome{Refused: true}
		}
		cases = append(cases, c)
		outcomes[b] = out
	}
	r := Runner{Factory: func(StrategyProfile) (Searcher, error) { return &fakeSearcher{results: outcomes}, nil }}
	run, err := r.Run(context.Background(), cases, []StrategyProfile{{Name: "s", Baseline: true, Candidate: true}}, GateThresholds{}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	m := run.Results[0].Metrics
	if m.RefusalAccuracy != 1 || m.FalseRefusalRate != 0.25 || m.RecallAtK != 0.75 || m.MRR != 0.75 || m.NDCG != 0.75 || m.MetadataFilterViolationRate != 1 || run.Gate.Passed {
		t.Fatal(m, run.Gate)
	}
	doc := RenderMarkdownReport(run)
	for _, key := range append(Buckets(), "Bucket Breakdown", "Cross-Chunk Window Expansion") {
		if !strings.Contains(doc, key) {
			t.Fatal(key)
		}
	}
	m = AggregateQueryMetrics([]QueryMetrics{{RefusalExpected: true}}, nil, 0)
	if m.RefusalAccuracy != 0 || m.FalseRefusalRate != 0 {
		t.Fatal(m)
	}
	if m := AggregateQueryMetrics(nil, nil, 0); math.IsNaN(m.RefusalAccuracy) || m.RecallAtK != 0 {
		t.Fatal(m)
	}
}
func TestDuplicateRanks(t *testing.T) {
	ids := []string{"a", "a"}
	if ComputeRecallAtK(ids, ids, 2) != 1 || ComputeNDCG(ids, ids, 2) != 1 || ComputeRecallAtK([]string{" "}, ids, 2) != 0 {
		t.Fatal("重复命中或空答案影响分母")
	}
}
