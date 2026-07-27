package domain

import "testing"

func TestNewCandidateDoc(t *testing.T) {
	doc := NewCandidateDoc("chunk-1", "hello world", 0.95)
	if doc.ID != "chunk-1" {
		t.Errorf("expected ID=chunk-1, got %s", doc.ID)
	}
	if doc.Content != "hello world" {
		t.Errorf("expected Content=hello world, got %s", doc.Content)
	}
	if doc.Score != 0.95 {
		t.Errorf("expected Score=0.95, got %f", doc.Score)
	}
	if doc.Metadata == nil {
		t.Error("expected Metadata to be initialized")
	}
}

func TestCandidateDoc_WithRoute(t *testing.T) {
	doc := NewCandidateDoc("id-1", "content", 0.5).WithRoute(RouteDense)
	if doc.Route != RouteDense {
		t.Errorf("expected Route=%s, got %s", RouteDense, doc.Route)
	}
	if doc.Metadata["route"] != RouteDense {
		t.Errorf("expected Metadata[route]=%s, got %v", RouteDense, doc.Metadata["route"])
	}
}

func TestCandidateDoc_WithCollection(t *testing.T) {
	doc := NewCandidateDoc("id-1", "content", 0.5).WithCollection("kb_collection_1")
	if doc.Source.Collection != "kb_collection_1" {
		t.Errorf("expected Collection=kb_collection_1, got %s", doc.Source.Collection)
	}
	if doc.Metadata["collection"] != "kb_collection_1" {
		t.Errorf("expected Metadata[collection]=kb_collection_1, got %v", doc.Metadata["collection"])
	}
}

func TestRetrieveIntent_ResolveOriginalQuery(t *testing.T) {
	tests := []struct {
		name     string
		intent   RetrieveIntent
		expected string
	}{
		{
			name:     "uses OriginalQuery when set",
			intent:   RetrieveIntent{Query: "q", OriginalQuery: "orig"},
			expected: "orig",
		},
		{
			name:     "falls back to Query when OriginalQuery empty",
			intent:   RetrieveIntent{Query: "q"},
			expected: "q",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.intent.ResolveOriginalQuery(); got != tt.expected {
				t.Errorf("ResolveOriginalQuery() = %s, want %s", got, tt.expected)
			}
		})
	}
}

func TestRetrieveIntent_ResolveFinalQuery(t *testing.T) {
	tests := []struct {
		name     string
		intent   RetrieveIntent
		expected string
	}{
		{
			name:     "uses FinalQuery when set",
			intent:   RetrieveIntent{Query: "q", OriginalQuery: "orig", FinalQuery: "final"},
			expected: "final",
		},
		{
			name:     "falls back to OriginalQuery when FinalQuery empty",
			intent:   RetrieveIntent{Query: "q", OriginalQuery: "orig"},
			expected: "orig",
		},
		{
			name:     "falls back to Query when both empty",
			intent:   RetrieveIntent{Query: "q"},
			expected: "q",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.intent.ResolveFinalQuery(); got != tt.expected {
				t.Errorf("ResolveFinalQuery() = %s, want %s", got, tt.expected)
			}
		})
	}
}

func TestRetrieveOutcome_IsEmpty(t *testing.T) {
	tests := []struct {
		name     string
		outcome  RetrieveOutcome
		expected bool
	}{
		{name: "empty candidates", outcome: RetrieveOutcome{}, expected: true},
		{name: "non-empty candidates", outcome: RetrieveOutcome{Candidates: []CandidateDoc{{ID: "1"}}}, expected: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.outcome.IsEmpty(); got != tt.expected {
				t.Errorf("IsEmpty() = %v, want %v", got, tt.expected)
			}
		})
	}
}
