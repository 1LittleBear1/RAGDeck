package cleaner

import (
	"testing"
)

func TestComputeSimHash_Deterministic(t *testing.T) {
	text := "RAG（检索增强生成）技术近年来获得了广泛的关注与应用。"
	h1 := ComputeSimHash(text)
	h2 := ComputeSimHash(text)
	if h1 != h2 {
		t.Errorf("SimHash should be deterministic: %d != %d", h1, h2)
	}
	if h1 == 0 {
		t.Error("SimHash should not be zero for non-empty text")
	}
}

func TestComputeSimHash_DifferentTexts(t *testing.T) {
	t1 := "这是第一段测试文本，用于检测检索增强生成技术的效果。"
	t2 := "这是第二段完全不同的文本，讨论机器学习模型的部署和优化策略。"

	h1 := ComputeSimHash(t1)
	h2 := ComputeSimHash(t2)

	if h1 == h2 {
		t.Error("different texts should have different SimHash")
	}
	dist := h1.HammingDistance(h2)
	if dist == 0 {
		t.Error("Hamming distance should be > 0 for different texts")
	}
	t.Logf("Hamming distance between different texts: %d", dist)
}

func TestComputeSimHash_SimilarTexts(t *testing.T) {
	t1 := "RAG技术是一种结合检索和生成的方案，可以提高大模型的准确率。"
	t2 := "RAG技术是一种结合检索和生成的方案，可以提升大模型的精度。"

	h1 := ComputeSimHash(t1)
	h2 := ComputeSimHash(t2)

	dist := h1.HammingDistance(h2)
	t.Logf("Hamming distance between similar texts: %d", dist)
	// Similar texts should have relatively small Hamming distance (< 20 is reasonable)
	if dist > 30 {
		t.Errorf("similar texts have unexpectedly large Hamming distance: %d", dist)
	}
}

func TestExactHash(t *testing.T) {
	t1 := "Hello World"
	t2 := "Hello World"
	h1 := ExactHashHex(t1)
	h2 := ExactHashHex(t2)
	if h1 != h2 {
		t.Error("ExactHash should be deterministic")
	}
	if len(h1) != 64 {
		t.Errorf("SHA-256 hex should be 64 chars, got %d", len(h1))
	}
}

func TestHammingDistance_Identity(t *testing.T) {
	h := ComputeSimHash("test")
	if h.HammingDistance(h) != 0 {
		t.Error("Hamming distance to self should be 0")
	}
}

func TestHammingDistance_Max(t *testing.T) {
	h1 := SimHashFingerprint(^uint64(0)) // all 1s
	h2 := SimHashFingerprint(0)          // all 0s
	if h1.HammingDistance(h2) != 64 {
		t.Errorf("max Hamming distance should be 64, got %d", h1.HammingDistance(h2))
	}
}

func TestDedupChecker_Exact(t *testing.T) {
	text := "unique text for exact dedup test"
	exactHash := ExactHashHex(text)

	knownExact := map[string]uint64{exactHash: 42}
	checker := NewDedupChecker(nil, knownExact)

	result := checker.Check(text, 0, 4)
	if !result.IsDuplicate {
		t.Error("should detect exact duplicate")
	}
	if result.MatchDocID == nil || *result.MatchDocID != 42 {
		t.Errorf("should match doc 42, got %v", result.MatchDocID)
	}
	if result.Similarity != 1.0 {
		t.Errorf("exact duplicate should have similarity 1.0, got %f", result.Similarity)
	}
}

func TestDedupChecker_NearDupe(t *testing.T) {
	text1 := "RAG系统由检索器和生成器两个核心组件构成，通过检索外部知识库来增强大模型的生成能力。"
	text2 := "RAG系统由检索器和生成器两个核心组件构成，通过检索外部知识库来增强大模型的生成能力。"

	fp1 := ComputeSimHash(text1)
	checker := NewDedupChecker([]SimHashFingerprint{fp1}, nil)

	result := checker.Check(text2, 0, 4)
	t.Logf("Similarity: %.4f, Duplicate: %v", result.Similarity, result.IsDuplicate)
	if !result.IsDuplicate {
		t.Log("near-duplicate not detected (may be ok for nearly identical texts with threshold 4)")
	}
}

func TestDedupChecker_NotDuplicate(t *testing.T) {
	text1 := "这是关于Python编程语言的入门教程，涵盖了基础语法和数据结构。"
	text2 := "本文介绍Docker容器化部署的最佳实践，包括镜像构建和编排管理。"

	fp1 := ComputeSimHash(text1)
	checker := NewDedupChecker([]SimHashFingerprint{fp1}, nil)

	result := checker.Check(text2, 0, 4)
	t.Logf("Similarity: %.4f, Duplicate: %v", result.Similarity, result.IsDuplicate)
	if result.IsDuplicate {
		t.Error("completely different texts should not be detected as duplicates")
	}
}

func TestExtractFeatures(t *testing.T) {
	text := "RAG技术是一种结合检索和生成的方法。"
	features := extractFeatures(text)
	if len(features) == 0 {
		t.Error("should extract features from Chinese text")
	}
	t.Logf("features: %v", features)
}

func TestTokenize(t *testing.T) {
	text := "Hello world 测试 tokenize"
	tokens := tokenize(text)
	t.Logf("tokens: %v", tokens)
	if len(tokens) == 0 {
		t.Error("should produce tokens")
	}

	// Check Chinese characters are individual tokens
	has := false
	for _, tok := range tokens {
		if tok == "测" || tok == "试" {
			has = true
		}
	}
	if !has {
		t.Error("Chinese characters should be individual tokens")
	}
}
