package evaluation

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

// TestComputeRecallAtK 验证召回率计算的边界与命中逻辑。
func TestComputeRecallAtK(t *testing.T) {
	tests := []struct {
		name       string
		relevant   []string
		results    []string
		k          int
		want       float64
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
			got := computeRecallAtK(tt.relevant, tt.results, tt.k)
			if !floatEq(got, tt.want) {
				t.Fatalf("computeRecallAtK = %.6f, want %.6f", got, tt.want)
			}
		})
	}
}

// TestComputeMRR 验证 MRR 的倒数排名计算。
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
			got := computeMRR(tt.relevant, tt.results, tt.k)
			if !floatEq(got, tt.want) {
				t.Fatalf("computeMRR = %.6f, want %.6f", got, tt.want)
			}
		})
	}
}

// TestComputeNDCG 验证 NDCG 归一化折损累积增益。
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
			got := computeNDCG(tt.relevant, tt.results, tt.k)
			if !floatEq(got, tt.want) {
				t.Fatalf("computeNDCG = %.6f, want %.6f", got, tt.want)
			}
		})
	}
}

// TestCitationMatches 验证引用匹配的三种维度（chunkID/documentID/fileName）。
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

// TestComputeCitationAccuracy 验证引用准确率计算与目标回退逻辑。
func TestComputeCitationAccuracy(t *testing.T) {
	t.Run("non_positive_k_returns_zero", func(t *testing.T) {
		if got := computeCitationAccuracy(nil, []string{"a"}, nil, 0); got != 0 {
			t.Fatalf("expected 0, got %.4f", got)
		}
	})

	t.Run("matches_by_chunk_id", func(t *testing.T) {
		targets := []CitationTarget{{ChunkID: "c1"}, {ChunkID: "c2"}}
		results := []RetrievedItem{
			{Citation: CitationTarget{ChunkID: "c1"}},
			{Citation: CitationTarget{ChunkID: "c2"}},
		}
		got := computeCitationAccuracy(targets, nil, results, 2)
		if !floatEq(got, 1.0) {
			t.Fatalf("expected 1.0, got %.4f", got)
		}
	})

	t.Run("partial_match", func(t *testing.T) {
		targets := []CitationTarget{{ChunkID: "c1"}, {ChunkID: "c2"}}
		results := []RetrievedItem{{Citation: CitationTarget{ChunkID: "c1"}}}
		got := computeCitationAccuracy(targets, nil, results, 2)
		if !floatEq(got, 0.5) {
			t.Fatalf("expected 0.5, got %.4f", got)
		}
	})

	t.Run("falls_back_to_relevant_ids_when_no_targets", func(t *testing.T) {
		results := []RetrievedItem{{Citation: CitationTarget{ChunkID: "r1"}}}
		got := computeCitationAccuracy(nil, []string{"r1", "r2"}, results, 2)
		if !floatEq(got, 0.5) {
			t.Fatalf("expected 0.5 (1 of 2 matched), got %.4f", got)
		}
	})

	t.Run("empty_targets_and_relevant_returns_zero", func(t *testing.T) {
		got := computeCitationAccuracy(nil, nil, []RetrievedItem{{}}, 2)
		if got != 0 {
			t.Fatalf("expected 0, got %.4f", got)
		}
	})
}

// TestComputeCitationPrecision 验证引用精确率（命中数/检索数）与准确率（命中数/目标数）的差异。
func TestComputeCitationPrecision(t *testing.T) {
	t.Run("precision_divides_by_result_count", func(t *testing.T) {
		targets := []CitationTarget{{ChunkID: "c1"}}
		// 2 个结果中 1 个命中，精确率 = 1/2 = 0.5
		results := []RetrievedItem{
			{Citation: CitationTarget{ChunkID: "c1"}},
			{Citation: CitationTarget{ChunkID: "noise"}},
		}
		got := computeCitationPrecision(targets, nil, results, 2)
		if !floatEq(got, 0.5) {
			t.Fatalf("expected 0.5, got %.4f", got)
		}
	})

	t.Run("empty_results_returns_zero", func(t *testing.T) {
		got := computeCitationPrecision([]CitationTarget{{ChunkID: "c1"}}, nil, nil, 2)
		if got != 0 {
			t.Fatalf("expected 0, got %.4f", got)
		}
	})
}

// TestComputeLongDocCompleteness 验证长文档完整性的比率钳制（1-3 区间）与空内容处理。
func TestComputeLongDocCompleteness(t *testing.T) {
	t.Run("non_positive_k_returns_zero", func(t *testing.T) {
		if got := computeLongDocCompleteness(nil, 0); got != 0 {
			t.Fatalf("expected 0, got %.4f", got)
		}
	})

	t.Run("empty_after_returns_zero", func(t *testing.T) {
		results := []RetrievedItem{{RawFields: map[string]interface{}{}}}
		got := computeLongDocCompleteness(results, 1)
		if got != 0 {
			t.Fatalf("expected 0 when before/after both empty, got %.4f", got)
		}
	})

	t.Run("before_empty_after_present_scores_one", func(t *testing.T) {
		results := []RetrievedItem{
			{RawFields: map[string]interface{}{"content": "abc"}},
		}
		got := computeLongDocCompleteness(results, 1)
		if !floatEq(got, 1.0) {
			t.Fatalf("expected 1.0 when before empty, got %.4f", got)
		}
	})

	t.Run("ratio_clamped_to_max_3", func(t *testing.T) {
		// after=300, before=10 → ratio=30，应被钳制为 3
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
	})

	t.Run("ratio_below_1_clamped_to_1", func(t *testing.T) {
		// after=5, before=10 → ratio=0.5，应被钳制为 1
		results := []RetrievedItem{
			{RawFields: map[string]interface{}{
				"original_child_content": "0123456789",
				"content":                "01234",
			}},
		}
		got := computeLongDocCompleteness(results, 1)
		if !floatEq(got, 1.0) {
			t.Fatalf("expected clamped to 1.0, got %.4f", got)
		}
	})
}

// TestPercentileFunctions 验证百分位计算在空、单值、索引钳制场景下的行为。
func TestPercentileFunctions(t *testing.T) {
	t.Run("percentileFloat64_empty_returns_zero", func(t *testing.T) {
		if got := percentileFloat64(nil, 95); got != 0 {
			t.Fatalf("expected 0, got %.4f", got)
		}
	})

	t.Run("percentileFloat64_single_value", func(t *testing.T) {
		if got := percentileFloat64([]float64{7.5}, 95); !floatEq(got, 7.5) {
			t.Fatalf("expected 7.5, got %.4f", got)
		}
	})

	t.Run("percentileFloat64_picks_correct_index", func(t *testing.T) {
		// 4 个值，p95：ceil(0.95*4)-1 = ceil(3.8)-1 = 4-1 = 3 → 排序后第 4 个（索引 3）
		got := percentileFloat64([]float64{0.1, 0.5, 0.3, 0.9}, 95)
		if !floatEq(got, 0.9) {
			t.Fatalf("expected 0.9 (max after sort), got %.4f", got)
		}
	})

	t.Run("percentileInt_empty_returns_zero", func(t *testing.T) {
		if got := percentileInt(nil, 95); got != 0 {
			t.Fatalf("expected 0, got %.4f", got)
		}
	})

	t.Run("averageInt_empty_returns_zero", func(t *testing.T) {
		if got := averageInt(nil); got != 0 {
			t.Fatalf("expected 0, got %.4f", got)
		}
	})

	t.Run("averageInt_computes_mean", func(t *testing.T) {
		if got := averageInt([]int{2, 4, 6}); !floatEq(got, 4.0) {
			t.Fatalf("expected 4.0, got %.4f", got)
		}
	})

	t.Run("percentileLatency_empty_returns_zero", func(t *testing.T) {
		if got := percentileLatency(nil, 95); got != 0 {
			t.Fatalf("expected 0, got %.4f", got)
		}
	})

	t.Run("percentileLatency_converts_to_ms", func(t *testing.T) {
		// 2ms + 4ms，p95：ceil(0.95*2)-1 = 2-1 = 1 → 索引 1 = 4ms
		got := percentileLatency([]time.Duration{2 * time.Millisecond, 4 * time.Millisecond}, 95)
		if !floatEq(got, 4.0) {
			t.Fatalf("expected 4.0 ms, got %.4f", got)
		}
	})

	t.Run("averageLatency_empty_returns_zero", func(t *testing.T) {
		if got := averageLatency(nil); got != 0 {
			t.Fatalf("expected 0, got %.4f", got)
		}
	})
}

// TestNormalizeID 验证 ID 规范化（去空白 + 转小写）。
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

// TestReadRawString 验证从 map 读取字符串的回退与类型处理。
func TestReadRawString(t *testing.T) {
	t.Run("nil_map_returns_empty", func(t *testing.T) {
		if got := readRawString(nil, "key"); got != "" {
			t.Fatalf("expected empty, got %q", got)
		}
	})

	t.Run("missing_key_returns_empty", func(t *testing.T) {
		if got := readRawString(map[string]interface{}{}, "key"); got != "" {
			t.Fatalf("expected empty, got %q", got)
		}
	})

	t.Run("string_value_trimmed", func(t *testing.T) {
		got := readRawString(map[string]interface{}{"key": "  value  "}, "key")
		if got != "value" {
			t.Fatalf("expected 'value', got %q", got)
		}
	})

	t.Run("nil_value_returns_empty", func(t *testing.T) {
		got := readRawString(map[string]interface{}{"key": nil}, "key")
		if got != "" {
			t.Fatalf("expected empty for nil value, got %q", got)
		}
	})

	t.Run("non_string_value_formatted", func(t *testing.T) {
		got := readRawString(map[string]interface{}{"key": 42}, "key")
		if got != "42" {
			t.Fatalf("expected '42', got %q", got)
		}
	})
}

// TestAggregateQueryMetricsParentFillGain 验证 parent fill gain 仅在 LongDocCompleteness > 1 时累计。
func TestAggregateQueryMetricsParentFillGain(t *testing.T) {
	t.Run("accumulates_when_long_doc_completeness_above_one", func(t *testing.T) {
		metrics := []QueryMetrics{
			{ParentFillCount: 1, LongDocCompleteness: 1.5}, // gain = 0.5
			{ParentFillCount: 1, LongDocCompleteness: 2.0}, // gain = 1.0
		}
		agg := aggregateQueryMetrics(metrics, nil, 0)
		// (0.5 + 1.0) / 2 = 0.75
		if !floatEq(agg.ParentFillGain, 0.75) {
			t.Fatalf("expected ParentFillGain=0.75, got %.4f", agg.ParentFillGain)
		}
	})

	t.Run("skips_when_long_doc_completeness_le_one", func(t *testing.T) {
		metrics := []QueryMetrics{
			{ParentFillCount: 1, LongDocCompleteness: 1.0}, // 不累计
			{ParentFillCount: 0, LongDocCompleteness: 0.5}, // 不累计
		}
		agg := aggregateQueryMetrics(metrics, nil, 0)
		if agg.ParentFillGain != 0 {
			t.Fatalf("expected ParentFillGain=0, got %.4f", agg.ParentFillGain)
		}
	})
}

// TestAggregateQueryMetricsEmptyInput 验证空输入不会除零。
func TestAggregateQueryMetricsEmptyInput(t *testing.T) {
	agg := aggregateQueryMetrics(nil, nil, 0)
	// count=0 时回退为 1，所有比率字段应为 0
	if agg.RecallAtK != 0 {
		t.Fatalf("expected 0 recall, got %.4f", agg.RecallAtK)
	}
	if agg.EmptyRate != 0 {
		t.Fatalf("expected 0 empty rate, got %.4f", agg.EmptyRate)
	}
}

// TestAggregateQueryMetricsRouteContribution 验证路由贡献度归一化计算。
func TestAggregateQueryMetricsRouteContribution(t *testing.T) {
	metrics := []QueryMetrics{
		{DenseContribution: 3, SparseContribution: 1}, // dense=0.75, sparse=0.25
		{DenseContribution: 0, SparseContribution: 0}, // 不累计
	}
	agg := aggregateQueryMetrics(metrics, nil, 0)
	// 只有 1 条有贡献，dense=0.75/2=0.375，sparse=0.25/2=0.125
	if !floatEq(agg.DenseRouteContribution, 0.375) {
		t.Fatalf("expected dense contribution 0.375, got %.4f", agg.DenseRouteContribution)
	}
	if !floatEq(agg.SparseRouteContribution, 0.125) {
		t.Fatalf("expected sparse contribution 0.125, got %.4f", agg.SparseRouteContribution)
	}
}
