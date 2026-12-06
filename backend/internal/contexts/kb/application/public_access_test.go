package application

import (
	"context"
	"errors"
	"interview-agents/internal/contexts/kb/domain"
	"testing"
)

func TestPublicReadChecksKBBeforeSnapshot(t *testing.T) {
	repo := &readFixture{doc: domain.Document{ID: 1, KbID: 2, TenantID: 8, ActiveVersion: 1}, total: 3}
	kb := &readKBFixture{kb: domain.KnowledgeBase{ID: 2, TenantID: 8, UserID: 9, Status: domain.KnowledgeBaseStatusActive}}
	svc := NewDocumentReadService(repo, kb)
	cmd := QueryDocumentOutlineCommand{DocumentID: 1, Scope: domain.ActorScope{APIKey: true, TenantID: 8, UserID: 9}}
	for _, ids := range [][]uint64{nil, {}, {1}} {
		cmd.AllowedKBIDs = ids
		_, err := svc.GetOutline(context.Background(), cmd)
		if !errors.Is(err, ErrKBAccessDenied) || repo.readVersion != 0 {
			t.Fatal(err, repo.readVersion)
		}
		_, err = svc.ReadChunkWindow(context.Background(), ReadChunkWindowCommand{QueryDocumentOutlineCommand: cmd})
		if !errors.Is(err, ErrKBAccessDenied) || repo.readVersion != 0 {
			t.Fatal(err, repo.readVersion)
		}
	}
	cmd.AllowedKBIDs = []uint64{2}
	kb.kb.TenantID = 0
	if _, err := svc.GetOutline(context.Background(), cmd); !errors.Is(err, domain.ErrDocumentNotFound) {
		t.Fatal(err)
	}
}
