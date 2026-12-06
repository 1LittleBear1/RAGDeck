package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"interview-agents/internal/auth"
	a "interview-agents/internal/contexts/answer/application"
	d "interview-agents/internal/contexts/answer/domain"
	"path/filepath"
	"testing"
)

func TestSessionRepositoryLifecycle(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "session.db")+"?_pragma=busy_timeout(5000)"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := pool.Close(); err != nil {
			t.Error(err)
		}
	}()
	if err := db.AutoMigrate(&sessionRow{}, &messageRow{}); err != nil {
		t.Fatal(err)
	}
	svc := a.NewChatSessionService(NewSessionRepository(db))
	identity := func(tenant uint64, user uint) context.Context {
		return auth.WithIdentity(context.Background(), &auth.Identity{TenantID: tenant, UserID: user})
	}
	ctx := identity(1, 10)
	if _, err := svc.CreateSession(context.Background(), a.SessionPatch{}); !errors.Is(err, a.ErrSessionIdentity) {
		t.Fatal(err)
	}
	old, err := svc.CreateSession(ctx, a.SessionPatch{})
	if err != nil {
		t.Fatal(err)
	}
	v, err := svc.CreateSession(ctx, a.SessionPatch{})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Append(ctx, v.ID, d.ChatMessage{Role: "user", Content: "退货 条件"}); err != nil {
		t.Fatal(err)
	}
	title := "售后"
	for _, other := range []context.Context{identity(1, 11), identity(2, 10)} {
		if _, err := svc.GetSessionWithMessages(other, v.ID); !errors.Is(err, a.ErrSessionNotFound) {
			t.Fatal(err)
		}
		for _, err := range []error{svc.CheckOwner(other, v.ID), svc.RenameSession(other, v.ID, a.SessionPatch{Title: &title}), svc.DeleteSession(other, v.ID), svc.Append(other, v.ID, d.ChatMessage{})} {
			if !errors.Is(err, a.ErrSessionNotFound) {
				t.Fatal(err)
			}
		}
		rows, total, err := svc.ListSessions(other, 1, 100)
		if err != nil || len(rows) != 0 || total != 0 {
			t.Fatal(rows, err)
		}
	}
	ch := make(chan error, 8)
	for i := range 8 {
		go func() {
			ch <- svc.Append(ctx, v.ID, d.ChatMessage{Role: "assistant", Content: fmt.Sprint(i), Citations: []d.CitationSnapshot{{FileName: "条款", Content: "片段"}}})
		}()
	}
	for range 8 {
		if err := <-ch; err != nil {
			t.Fatal(err)
		}
	}
	detail, err := svc.GetSessionWithMessages(ctx, v.ID)
	if err != nil || detail.MessageCount != 9 || len(detail.Messages) != 9 || detail.Title != "退货 条件" || detail.LastMessageAt == nil {
		t.Fatal(detail, err)
	}
	for i, m := range detail.Messages {
		if m.Seq != i+1 || i > 0 && m.Citations[0].FileName != "条款" {
			t.Fatal(m)
		}
	}
	if err := svc.RenameSession(ctx, v.ID, a.SessionPatch{Title: &title}); err != nil {
		t.Fatal(err)
	}
	rows, total, err := svc.ListSessions(ctx, 1, 1)
	if err != nil || len(rows) != 1 || rows[0].Title != title || total != 2 {
		t.Fatal(rows, total, err)
	}
	rows, _, err = svc.ListSessions(ctx, 2, 1)
	if err != nil || rows[0].ID != old.ID {
		t.Fatal(rows, err)
	}
	if err := svc.DeleteSession(ctx, v.ID); err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.Model(&messageRow{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatal(count, err)
	}
}
