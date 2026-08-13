package service

import "testing"

func TestBindingModelType(t *testing.T) {
	tests := map[string]string{
		"knowledge_answer":    "llm",
		"query_rewrite":       "llm",
		"pi_agent_diagnosis":  "llm",
		"knowledge_embedding": "embedding",
		"knowledge_rerank":    "rerank",
	}
	for scene, expected := range tests {
		actual, ok := bindingModelType(scene)
		if !ok || actual != expected {
			t.Fatalf("bindingModelType(%q) = %q, %t; want %q, true", scene, actual, ok, expected)
		}
	}
	if _, ok := bindingModelType("unknown"); ok {
		t.Fatal("unknown scene should be rejected")
	}
}
