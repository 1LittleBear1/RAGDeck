package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCompactTrajectoryPreservesReferences(t *testing.T) {
	steps, err := json.Marshal([]TrajectoryStep{{Phase: "stop", Summary: strings.Repeat("长", 4000)}})
	if err != nil {
		t.Fatal(err)
	}
	refs := json.RawMessage(`[{"kb_id":2,"document_id":3,"chunk_id":"abc","chunk_index":0}]`)
	s, c, err := CompactTrajectory(AnswerTrajectory{Steps: steps, Citations: refs}, 200)
	if err != nil || len(s)+len(c) > 200 || !strings.Contains(c, "abc") || !strings.Contains(s, "stop") || strings.Contains(s, "长") {
		t.Fatal(s, c, err)
	}
	s, c, err = CompactTrajectory(AnswerTrajectory{Steps: steps, Citations: refs}, 4)
	if err != nil || s+c != "[][]" {
		t.Fatal(s, c, err)
	}
	if (TokenUsage{}).CacheHitRatio() != 0 || (TokenUsage{PromptTokens: 10, CachedTokens: 4}).CacheHitRatio() != 0.4 {
		t.Fatal("缓存比例错误")
	}
}
