package domain

import "testing"

func TestCanTransition(t *testing.T) {
	tests := []struct {
		name string
		from JobStatus
		to   JobStatus
		want bool
	}{
		{"pending to processing", JobStatusPending, JobStatusProcessing, true},
		{"pending to failed", JobStatusPending, JobStatusFailed, true},
		{"pending to canceled", JobStatusPending, JobStatusCanceled, true},
		{"pending to completed", JobStatusPending, JobStatusCompleted, false},
		{"processing to completed", JobStatusProcessing, JobStatusCompleted, true},
		{"processing to failed", JobStatusProcessing, JobStatusFailed, true},
		{"processing to retrying", JobStatusProcessing, JobStatusRetrying, true},
		{"failed to retrying", JobStatusFailed, JobStatusRetrying, true},
		{"failed to dead", JobStatusFailed, JobStatusDead, true},
		{"failed to canceled", JobStatusFailed, JobStatusCanceled, true},
		{"retrying to processing", JobStatusRetrying, JobStatusProcessing, true},
		{"dead to retrying", JobStatusDead, JobStatusRetrying, true},
		{"dead to canceled", JobStatusDead, JobStatusCanceled, false},
		{"completed to anything", JobStatusCompleted, JobStatusFailed, false},
		{"canceled to anything", JobStatusCanceled, JobStatusFailed, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CanTransition(tt.from, tt.to); got != tt.want {
				t.Fatalf("CanTransition(%s, %s) = %v, want %v", tt.from, tt.to, got, tt.want)
			}
		})
	}
}

func TestRetryAllowedFrom(t *testing.T) {
	if !RetryAllowedFrom(JobStatusFailed) {
		t.Fatal("retry should be allowed from failed")
	}
	if !RetryAllowedFrom(JobStatusDead) {
		t.Fatal("retry should be allowed from dead")
	}
	if RetryAllowedFrom(JobStatusPending) {
		t.Fatal("retry should not be allowed from pending")
	}
	if RetryAllowedFrom(JobStatusCompleted) {
		t.Fatal("retry should not be allowed from completed")
	}
}

func TestCancelAllowedFrom(t *testing.T) {
	if !CancelAllowedFrom(JobStatusPending) {
		t.Fatal("cancel should be allowed from pending")
	}
	if !CancelAllowedFrom(JobStatusFailed) {
		t.Fatal("cancel should be allowed from failed")
	}
	if CancelAllowedFrom(JobStatusCompleted) {
		t.Fatal("cancel should not be allowed from completed")
	}
	if CancelAllowedFrom(JobStatusCanceled) {
		t.Fatal("cancel should not be allowed from canceled")
	}
}

func TestIsKnowledgeBaseAccessibleToActor(t *testing.T) {
	tests := []struct {
		name  string
		kb    *KnowledgeBase
		scope ActorScope
		want  bool
	}{
		{
			name:  "tenant match",
			kb:    &KnowledgeBase{TenantID: 12, UserID: 7},
			scope: ActorScope{TenantID: 12, UserID: 99},
			want:  true,
		},
		{
			name:  "tenant mismatch",
			kb:    &KnowledgeBase{TenantID: 12, UserID: 7},
			scope: ActorScope{TenantID: 18, UserID: 7},
			want:  false,
		},
		{
			name:  "legacy user fallback match",
			kb:    &KnowledgeBase{TenantID: 0, UserID: 23},
			scope: ActorScope{TenantID: 45, UserID: 23},
			want:  true,
		},
		{
			name:  "legacy user fallback mismatch",
			kb:    &KnowledgeBase{TenantID: 0, UserID: 23},
			scope: ActorScope{TenantID: 45, UserID: 24},
			want:  false,
		},
		{
			name:  "nil kb",
			kb:    nil,
			scope: ActorScope{TenantID: 1, UserID: 1},
			want:  false,
		},
		{
			name:  "zero user id",
			kb:    &KnowledgeBase{TenantID: 1, UserID: 1},
			scope: ActorScope{TenantID: 1, UserID: 0},
			want:  false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsKnowledgeBaseAccessibleToActor(tt.kb, tt.scope); got != tt.want {
				t.Fatalf("IsKnowledgeBaseAccessibleToActor() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCollectionAssignmentPolicyFallbackCollection(t *testing.T) {
	t.Run("uses knowledge collection first", func(t *testing.T) {
		p := CollectionAssignmentPolicy{
			ConfigKnowledgeCollection: "kb_docs",
			ConfigDefaultCollection:   "default_collection",
		}
		if got := p.FallbackCollection(); got != "kb_docs" {
			t.Fatalf("FallbackCollection() = %v, want kb_docs", got)
		}
	})
	t.Run("falls back to default when knowledge empty", func(t *testing.T) {
		p := CollectionAssignmentPolicy{
			ConfigKnowledgeCollection: "",
			ConfigDefaultCollection:   "default_collection",
		}
		if got := p.FallbackCollection(); got != "default_collection" {
			t.Fatalf("FallbackCollection() = %v, want default_collection", got)
		}
	})
	t.Run("empty when both unset", func(t *testing.T) {
		p := CollectionAssignmentPolicy{}
		if got := p.FallbackCollection(); got != "" {
			t.Fatalf("FallbackCollection() = %v, want empty", got)
		}
	})
}

func TestResolveCollectionForKB(t *testing.T) {
	p := CollectionAssignmentPolicy{ConfigKnowledgeCollection: "fallback"}
	t.Run("returns existing collection", func(t *testing.T) {
		kb := &KnowledgeBase{VectorCollection: "kb_1_docs"}
		if got := p.ResolveCollectionForKB(kb); got != "kb_1_docs" {
			t.Fatalf("ResolveCollectionForKB() = %v, want kb_1_docs", got)
		}
	})
	t.Run("returns empty when unassigned", func(t *testing.T) {
		kb := &KnowledgeBase{VectorCollection: ""}
		if got := p.ResolveCollectionForKB(kb); got != "" {
			t.Fatalf("ResolveCollectionForKB() = %v, want empty", got)
		}
	})
	t.Run("returns fallback when kb nil", func(t *testing.T) {
		if got := p.ResolveCollectionForKB(nil); got != "fallback" {
			t.Fatalf("ResolveCollectionForKB(nil) = %v, want fallback", got)
		}
	})
}

func TestMergeRetrieveTargets(t *testing.T) {
	t.Run("groups by collection", func(t *testing.T) {
		bindings := []CollectionBinding{
			{KBID: 1, VectorCollection: "kb_1_docs"},
			{KBID: 2, VectorCollection: "kb_2_docs"},
			{KBID: 3, VectorCollection: "kb_1_docs"},
		}
		targets, label := MergeRetrieveTargets(bindings)
		if len(targets) != 2 {
			t.Fatalf("expected 2 targets, got %d", len(targets))
		}
		if label == "" {
			t.Fatal("expected non-empty label for multi-collection")
		}
	})
	t.Run("single collection label", func(t *testing.T) {
		bindings := []CollectionBinding{
			{KBID: 1, VectorCollection: "kb_1_docs"},
			{KBID: 2, VectorCollection: "kb_1_docs"},
		}
		_, label := MergeRetrieveTargets(bindings)
		if label != "kb_1_docs" {
			t.Fatalf("expected single collection label, got %s", label)
		}
	})
	t.Run("empty bindings", func(t *testing.T) {
		targets, label := MergeRetrieveTargets(nil)
		if targets != nil {
			t.Fatal("expected nil targets for empty bindings")
		}
		if label != "" {
			t.Fatalf("expected empty label, got %s", label)
		}
	})
}

func TestParseJobStatus(t *testing.T) {
	valid, ok := ParseJobStatus("failed")
	if !ok || valid != JobStatusFailed {
		t.Fatalf("ParseJobStatus(failed) = %v, %v", valid, ok)
	}
	_, ok = ParseJobStatus("unknown")
	if ok {
		t.Fatal("ParseJobStatus(unknown) should not be ok")
	}
}

func TestJobActiveStatuses(t *testing.T) {
	statuses := JobActiveStatuses()
	if len(statuses) != 3 {
		t.Fatalf("expected 3 active statuses, got %d", len(statuses))
	}
	for _, s := range statuses {
		if s != JobStatusPending && s != JobStatusProcessing && s != JobStatusRetrying {
			t.Fatalf("unexpected active status: %s", s)
		}
	}
}

func TestMarkRetryingFrom(t *testing.T) {
	from := MarkRetryingFrom()
	if len(from) != 2 {
		t.Fatalf("expected 2 retry sources, got %d", len(from))
	}
}

func TestMarkCanceledFrom(t *testing.T) {
	from := MarkCanceledFrom()
	if len(from) != 4 {
		t.Fatalf("expected 4 cancel sources, got %d", len(from))
	}
}

func TestLegacyTenantFallback(t *testing.T) {
	scope := ActorScope{TenantID: 10, UserID: 5}
	fb := NewLegacyTenantFallback(scope, "tenant_id", "user_id")
	if !fb.HasTenant() {
		t.Fatal("should have tenant")
	}
	if !fb.HasUser() {
		t.Fatal("should have user")
	}
	if fb.IsEmpty() {
		t.Fatal("should not be empty")
	}

	empty := NewLegacyTenantFallback(ActorScope{}, "tenant_id", "user_id")
	if !empty.IsEmpty() {
		t.Fatal("should be empty")
	}
}
