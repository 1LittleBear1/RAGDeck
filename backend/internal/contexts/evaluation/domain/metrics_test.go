package domain

import (
	"math"
	"strings"
	"testing"
	"time"
)

// floatEq 比较两个浮点数是否在容差范围内相等。
func floatEq(a, b float64) bool {
	return math.Abs(a-b) < 1e-9
}

func TestComputeRecallAtK(t *testing.T) {
	tests := []struct {
		name     string
		relevant []string
		results  []string
		k        int
		want     float64
	}{
		{"empty_relevant_returns_zero", []string{}, []string{"a"}, 3, 0},
		{"non_positive_k_returns_zero", []string{"a"}, []string{"a"}, 0, 0},
		{"all_hits", []string{"a", "b"}, []string{"a", "b"}, 3, 1.0},
		{"partial_hits", []string{"a", "b", "c"}, []string{"a", "x"}, 3, 1.0 / 3.0},
		{"k_limits_results", []string{"a", "b"}, []string{"x", "a"}, 1, 0},
		{"normalizes_ids_case_and_space", []string{" A "}, []string{"a"}, 1, 1.0},
		{"skips_empty_normalized_relevant", []string{"", "  ", "a"}, []string{"a"}, 1, 1.0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ComputeRecallAtK(tt.relevant, tt.results, tt.k)
			if !floatEq(got, tt.want) {
				t.Fatalf("ComputeRecallAtK = %.6f, want %.6f", got, tt.want)
			}
		})
	}
}

func TestComputeMRR(t *testing.T) {
	tests := []struct {
		name     string
		relevant []string
		results  []string
		k        int
		want     float64
	}{
		{"empty_relevant_returns_zero", []string{}, []string{"a"}, 3, 0},
		{"non_positive_k_returns_zero", []string{"a"}, []string{"a"}, 0, 0},
		{"first_position_hit", []string{"a"}, []string{"a", "b"}, 3, 1.0},
		{"second_position_hit", []string{"b"}, []string{"a", "b"}, 3, 0.5},
		{"third_position_hit", []string{"c"}, []string{"a", "b", "c"}, 3, 1.0 / 3.0},
		{"no_hit_returns_zero", []string{"z"}, []string{"a", "b"}, 3, 0},
		{"k_limits_search", []string{"b"}, []string{"a", "b"}, 1, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ComputeMRR(tt.relevant, tt.results, tt.k)
			if !floatEq(got, tt.want) {
				t.Fatalf("ComputeMRR = %.6f, want %.6f", got, tt.want)
			}
		})
	}
}

func TestComputeNDCG(t *testing.T) {
	tests := []struct {
		name     string
		relevant []string
		results  []string
		k        int
		want     float64
	}{
		{"empty_relevant_returns_zero", []string{}, []string{"a"}, 3, 0},
		{"non_positive_k_returns_zero", []string{"a"}, []string{"a"}, 0, 0},
		{"perfect_ranking", []string{"a", "b"}, []string{"a", "b"}, 3, 1.0},
		{"no_hit_returns_zero", []string{"z"}, []string{"a", "b"}, 3, 0},
		{"suboptimal_ranking", []string{"a", "b"}, []string{"x", "a"}, 3,
			(1.0 / math.Log2(3)) / (1.0 + 1.0/math.Log2(3))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ComputeNDCG(tt.relevant, tt.results, tt.k)
			if !floatEq(got, tt.want) {
				t.Fatalf("ComputeNDCG = %.6f, want %.6f", got, tt.want)
			}
		})
	}
}

func TestCitationMatches(t *testing.T) {
	tests := []struct {
		name   string
		target CitationTarget
		result RetrievedItem
		want   bool
	}{
		{
			"chunk_id_match",
			CitationTarget{ChunkID: "Chunk-1"},
			RetrievedItem{Citation: CitationTarget{ChunkID: "chunk-1"}},
			true,
		},
		{
			"chunk_id_mismatch",
			CitationTarget{ChunkID: "chunk-1"},
			RetrievedItem{Citation: CitationTarget{ChunkID: "chunk-2"}},
			false,
		},
		{
			"document_id_match",
			CitationTarget{DocumentID: 42, ChunkID: "other"},
			RetrievedItem{Citation: CitationTarget{DocumentID: 42}},
			true,
		},
		{
			"file_name_match",
			CitationTarget{FileName: "Guide.MD"},
			RetrievedItem{Citation: CitationTarget{FileName: "guide.md"}},
			true,
		},
		{
			"no_match_when_all_empty",
			CitationTarget{},
			RetrievedItem{Citation: CitationTarget{}},
			false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := citationMatches(tt.target, tt.result); got != tt.want {
				t.Fatalf("citationMatches = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestComputeCitationAccuracy(t *testing.T) {
	t.Run("non_positive_k_returns_zero", func(t *testing.T) {
		if got := ComputeCitationAccuracy(nil, []string{"a"}, nil, 0); got != 0 {
			t.Fatalf("expected 0, got %.4f", got)
		}
	})

	t.Run("matches_by_chunk_id", func(t *testing.T) {
		targets := []CitationTarget{{ChunkID: "c1"}, {ChunkID: "c2"}}
		results := []RetrievedItem{
			{Citation: CitationTarget{ChunkID: "c1"}},
			{Citation: CitationTarget{ChunkID: "c2"}},
		}
		got := ComputeCitationAccuracy(targets, nil, results, 2)
		if !floatEq(got, 1.0) {
			t.Fatalf("expected 1.0, got %.4f", got)
		}
	})

	t.Run("falls_back_to_relevant_ids_when_no_targets", func(t *testing.T) {
		results := []RetrievedItem{{Citation: CitationTarget{ChunkID: "r1"}}}
		got := ComputeCitationAccuracy(nil, []string{"r1", "r2"}, results, 2)
		if !floatEq(got, 0.5) {
			t.Fatalf("expected 0.5 (1 of 2 matched), got %.4f", got)
		}
	})
}

func TestAggregateQueryMetricsParentFillGain(t *testing.T) {
	t.Run("accumulates_when_long_doc_completeness_above_one", func(t *testing.T) {
		metrics := []QueryMetrics{
			{ParentFillCount: 1, LongDocCompleteness: 1.5},
			{ParentFillCount: 1, LongDocCompleteness: 2.0},
		}
		agg := AggregateQueryMetrics(metrics, nil, 0)
		if !floatEq(agg.ParentFillGain, 0.75) {
			t.Fatalf("expected ParentFillGain=0.75, got %.4f", agg.ParentFillGain)
		}
	})

	t.Run("skips_when_long_doc_completeness_le_one", func(t *testing.T) {
		metrics := []QueryMetrics{
			{ParentFillCount: 1, LongDocCompleteness: 1.0},
			{ParentFillCount: 0, LongDocCompleteness: 0.5},
		}
		agg := AggregateQueryMetrics(metrics, nil, 0)
		if agg.ParentFillGain != 0 {
			t.Fatalf("expected ParentFillGain=0, got %.4f", agg.ParentFillGain)
		}
	})
}

func TestAggregateQueryMetricsRouteContribution(t *testing.T) {
	metrics := []QueryMetrics{
		{DenseContribution: 3, SparseContribution: 1},
		{DenseContribution: 0, SparseContribution: 0},
	}
	agg := AggregateQueryMetrics(metrics, nil, 0)
	if !floatEq(agg.DenseRouteContribution, 0.375) {
		t.Fatalf("expected dense contribution 0.375, got %.4f", agg.DenseRouteContribution)
	}
	if !floatEq(agg.SparseRouteContribution, 0.125) {
		t.Fatalf("expected sparse contribution 0.125, got %.4f", agg.SparseRouteContribution)
	}
}

func TestAggregateQueryMetricsUsesOnlyApplicableSamples(t *testing.T) {
	metrics := []QueryMetrics{
		{
			RecallAtK:                  1,
			MRR:                        1,
			NDCG:                       1,
			CitationRecall:             0.5,
			CitationPrecision:          0.25,
			RetrievalMetricsApplicable: true,
			CitationMetricsApplicable:  true,
		},
		{
			RetrievalMetricsApplicable: false,
			CitationMetricsApplicable:  false,
		},
	}
	aggregate := AggregateQueryMetrics(metrics, nil, 0)
	if aggregate.RecallAtK != 1 {
		t.Fatalf("RecallAtK = %.2f, want 1.00", aggregate.RecallAtK)
	}
	if aggregate.CitationAccuracy != 0.5 || aggregate.CitationRecall != 0.5 {
		t.Fatalf("citation compatibility values = %.2f/%.2f, want 0.50/0.50", aggregate.CitationAccuracy, aggregate.CitationRecall)
	}
	info := aggregate.Applicability["recall_at_k"]
	if info.ApplicableCount != 1 || info.TotalCount != 2 {
		t.Fatalf("recall applicability = %+v, want 1/2", info)
	}
}

func TestPercentileLatencyConvertsToMS(t *testing.T) {
	got := percentileLatency([]time.Duration{2 * time.Millisecond, 4 * time.Millisecond}, 95)
	if !floatEq(got, 4.0) {
		t.Fatalf("expected 4.0 ms, got %.4f", got)
	}
}

func TestNormalizeID(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"  Chunk-1  ", "chunk-1"},
		{"ABC", "abc"},
		{"", ""},
		{"   ", ""},
	}
	for _, tt := range tests {
		if got := normalizeID(tt.input); got != tt.want {
			t.Fatalf("normalizeID(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestComputeLongDocCompletenessClamped(t *testing.T) {
	results := []RetrievedItem{
		{RawFields: map[string]interface{}{
			"original_child_content": "0123456789",
			"content":                strings.Repeat("x", 300),
		}},
	}
	got := computeLongDocCompleteness(results, 1)
	if !floatEq(got, 3.0) {
		t.Fatalf("expected clamped to 3.0, got %.4f", got)
	}
}
