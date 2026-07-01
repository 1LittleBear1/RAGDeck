package splitter

import (
	"math"
	"testing"
)

// TestSplitSemanticSentences 验证语义切分的句子边界识别。
// 该函数是语义二次切分的入口，错误的句子切分会导致嵌入相似度计算失真。
func TestSplitSemanticSentences(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    int
	}{
		{
			name:    "chinese_period_boundaries",
			content: "第一句话。第二句话。第三句话。",
			want:    3,
		},
		{
			name:    "english_period_boundaries",
			content: "First sentence. Second sentence. Third sentence.",
			want:    3,
		},
		{
			name:    "mixed_punctuation",
			content: "What is this? That is something! And this too.",
			want:    3,
		},
		{
			name:    "chinese_exclamation",
			content: "注意！这是警告！",
			want:    2,
		},
		{
			name:    "newline_boundaries",
			content: "Line one\nLine two\nLine three",
			want:    3,
		},
		{
			name:    "empty_content",
			content: "",
			want:    0,
		},
		{
			name:    "whitespace_only",
			content: "   \n\t  ",
			want:    0,
		},
		{
			name:    "no_boundary_returns_single",
			content: "这是一段没有句号的长文本",
			want:    1,
		},
		{
			name:    "trailing_content_after_boundary",
			content: "First. trailing without period",
			want:    2,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := splitSemanticSentences(tc.content)
			if len(got) != tc.want {
				t.Fatalf("splitSemanticSentences(%q) returned %d sentences, want %d: %+v", tc.content, len(got), tc.want, got)
			}
		})
	}
}

// TestIsSentenceBoundary 验证句子边界字符识别。
func TestIsSentenceBoundary(t *testing.T) {
	boundaries := []rune{'.', '!', '?', '。', '！', '？', '\n'}
	for _, r := range boundaries {
		if !isSentenceBoundary(r) {
			t.Fatalf("expected %q to be a sentence boundary", r)
		}
	}
	nonBoundaries := []rune{',', ';', ':', ' ', 'a', '中', '1'}
	for _, r := range nonBoundaries {
		if isSentenceBoundary(r) {
			t.Fatalf("expected %q not to be a sentence boundary", r)
		}
	}
}

// TestCosineSimilarity 验证余弦相似度计算的准确性。
// 该函数用于语义切分的相邻句子相似度计算，计算错误会导致断点位置偏移。
func TestCosineSimilarity(t *testing.T) {
	cases := []struct {
		name  string
		left  []float64
		right []float64
		want  float64
	}{
		{
			name:  "identical_vectors",
			left:  []float64{1, 0, 0},
			right: []float64{1, 0, 0},
			want:  1.0,
		},
		{
			name:  "orthogonal_vectors",
			left:  []float64{1, 0},
			right: []float64{0, 1},
			want:  0.0,
		},
		{
			name:  "opposite_vectors",
			left:  []float64{1, 0},
			right: []float64{-1, 0},
			want:  -1.0,
		},
		{
			name:  "empty_left",
			left:  []float64{},
			right: []float64{1, 0},
			want:  0.0,
		},
		{
			name:  "empty_right",
			left:  []float64{1, 0},
			right: []float64{},
			want:  0.0,
		},
		{
			name:  "length_mismatch",
			left:  []float64{1, 0, 0},
			right: []float64{1, 0},
			want:  0.0,
		},
		{
			name:  "zero_norm",
			left:  []float64{0, 0},
			right: []float64{0, 0},
			want:  0.0,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := cosineSimilarity(tc.left, tc.right)
			if math.Abs(got-tc.want) > 1e-9 {
				t.Fatalf("cosineSimilarity(%v, %v) = %.6f, want %.6f", tc.left, tc.right, got, tc.want)
			}
		})
	}
}

// TestAdjacentSimilarities 验证相邻向量相似度序列计算。
func TestAdjacentSimilarities(t *testing.T) {
	t.Run("empty_vectors", func(t *testing.T) {
		if got := adjacentSimilarities(nil); got != nil {
			t.Fatalf("expected nil for empty input, got %v", got)
		}
	})
	t.Run("single_vector", func(t *testing.T) {
		if got := adjacentSimilarities([][]float64{{1, 0}}); got != nil {
			t.Fatalf("expected nil for single vector, got %v", got)
		}
	})
	t.Run("two_vectors", func(t *testing.T) {
		got := adjacentSimilarities([][]float64{{1, 0}, {1, 0}})
		if len(got) != 1 {
			t.Fatalf("expected 1 similarity score, got %d", len(got))
		}
		if math.Abs(got[0]-1.0) > 1e-9 {
			t.Fatalf("expected similarity 1.0, got %.6f", got[0])
		}
	})
	t.Run("three_vectors", func(t *testing.T) {
		got := adjacentSimilarities([][]float64{{1, 0}, {1, 0}, {0, 1}})
		if len(got) != 2 {
			t.Fatalf("expected 2 similarity scores, got %d", len(got))
		}
	})
}

// TestPercentileFloat64 验证百分位数计算的边界情况。
// 该函数决定语义切分的断点阈值，计算错误会导致切分过细或过粗。
func TestPercentileFloat64(t *testing.T) {
	t.Run("empty_input", func(t *testing.T) {
		if got := percentileFloat64(nil, 50); got != 0 {
			t.Fatalf("expected 0 for empty input, got %f", got)
		}
	})
	t.Run("single_value", func(t *testing.T) {
		got := percentileFloat64([]float64{0.5}, 50)
		if got != 0.5 {
			t.Fatalf("expected 0.5, got %f", got)
		}
	})
	t.Run("percentile_zero", func(t *testing.T) {
		got := percentileFloat64([]float64{0.1, 0.2, 0.3, 0.4, 0.5}, 0)
		// percentile=0 时 rank = ceil(0) - 1 = -1，被 clamp 到 0
		if got != 0.1 {
			t.Fatalf("expected smallest value 0.1, got %f", got)
		}
	})
	t.Run("percentile_hundred", func(t *testing.T) {
		got := percentileFloat64([]float64{0.1, 0.2, 0.3, 0.4, 0.5}, 100)
		if got != 0.5 {
			t.Fatalf("expected largest value 0.5, got %f", got)
		}
	})
	t.Run("percentile_above_hundred_clamps", func(t *testing.T) {
		got := percentileFloat64([]float64{0.1, 0.2, 0.3}, 150)
		if got != 0.3 {
			t.Fatalf("expected largest value 0.3 for percentile>100, got %f", got)
		}
	})
}

// TestRebuildSemanticChunksMergesTinyTail 验证末尾过小的分片会被合并到前一个分片。
// 该逻辑防止语义切分产生过小的尾部碎片，影响检索质量。
func TestRebuildSemanticChunksMergesTinyTail(t *testing.T) {
	cfg := SemanticSplitConfig{
		Enabled:              true,
		MinBlockSize:         80,
		TargetChunkSize:      60,
		MaxChunkSize:         90,
		BreakpointPercentile: 50,
		MinSentencesPerChunk: 2,
	}
	// 构造 4 个句子，前 3 个较长，最后 1 个很短（< MinBlockSize/4 = 20）
	sentences := []semanticSentence{
		{Text: "Alpha topic introduces the incident and the first mitigation detail."},
		{Text: "Alpha topic continues with more operational detail for context."},
		{Text: "Beta topic switches to cost controls and exception handling."},
		{Text: "短"}, // 短于 MinBlockSize/4
	}
	similarities := []float64{0.9, 0.3, 0.9}
	threshold := 0.5

	parts := rebuildSemanticChunks(sentences, similarities, threshold, cfg)
	if len(parts) < 2 {
		t.Fatalf("expected at least 2 parts, got %d: %+v", len(parts), parts)
	}
	// 最后一个短句应被合并到前一个分片，不应单独出现
	for _, part := range parts {
		if part == "短" {
			t.Fatalf("expected tiny tail to be merged, but found standalone: %+v", parts)
		}
	}
}

// TestRebuildSemanticChunksRespectsMinSentencesPerChunk 验证最小句子数约束。
func TestRebuildSemanticChunksRespectsMinSentencesPerChunk(t *testing.T) {
	cfg := SemanticSplitConfig{
		Enabled:              true,
		MinBlockSize:         10,
		TargetChunkSize:      5,
		MaxChunkSize:         100,
		BreakpointPercentile: 50,
		MinSentencesPerChunk: 3,
	}
	sentences := []semanticSentence{
		{Text: "A"},
		{Text: "B"},
		{Text: "C"},
		{Text: "D"},
	}
	similarities := []float64{0.1, 0.1, 0.1}
	threshold := 0.5

	parts := rebuildSemanticChunks(sentences, similarities, threshold, cfg)
	// MinSentencesPerChunk=3 且句子数=4，应至少累积 3 句才可能切分
	for _, part := range parts {
		// 每个分片应包含至少 2 个句子（通过空格连接的句子数）
		// 最后一个分片可能少于 MinSentencesPerChunk，但不应是单句（除非是 flush(true)）
		if part == "A" || part == "B" {
			t.Fatalf("expected min sentences per chunk to be respected, found single-sentence part %q", part)
		}
	}
}
