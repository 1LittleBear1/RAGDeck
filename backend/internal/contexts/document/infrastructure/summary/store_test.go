package summary

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"interview-agents/internal/contexts/document/domain"
	"interview-agents/internal/model"
	"interview-agents/internal/testutil"
	"testing"
)

func TestSummaryStoreChecksVersionAndWriteGrant(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.RAGTenant{}, &model.RAGTenantKBPermission{}, &model.KBKnowledgeBase{}, &model.KBDocument{}, &testutil.SQLiteOutlineNode{}, &model.KBDocumentChunkSnapshot{}); err != nil {
		t.Fatal(err)
	}
	summary := "原摘要"
	for _, row := range []any{&model.RAGTenant{ID: 2, Slug: "t"}, &model.KBKnowledgeBase{ID: 3, TenantID: 2}, &model.RAGTenantKBPermission{TenantID: 2, KBID: 3, Permission: "write"}, &model.KBDocument{ID: 4, TenantID: 2, KbID: 3, ActiveVersion: 3}, &[]model.KBDocumentOutlineNode{{DocumentID: 4, TenantID: 2, KbID: 3, Version: 1, NodeKey: "a", Summary: &summary, SummaryStatus: "ready", SectionHash: "hash"}, {DocumentID: 4, TenantID: 2, KbID: 3, Version: 3, NodeKey: "a"}}, &model.KBDocumentChunkSnapshot{TenantID: 2, KbID: 3, DocumentID: 4, Version: 3, Content: "正文"}} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	s := Store{db}
	v := domain.SummaryVersion{TenantID: 2, KBID: 3, DocumentID: 4, Version: 3}
	snap, err := s.Load(ctx, v)
	if err != nil || len(snap.Nodes) != 1 || len(snap.Chunks) != 1 || snap.Previous["hash"] != summary {
		t.Fatal(snap, err)
	}
	n := snap.Nodes[0]
	u := domain.SummaryUpdate{Status: "ready", Summary: "新摘要", Hash: "新哈希"}
	if err := s.Save(ctx, v, n, u); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(ctx, v, n, u); err == nil {
		t.Fatal("过时任务覆盖状态")
	}
	if err := s.Skip(ctx, v); err != nil {
		t.Fatal(err)
	}
	snap, err = s.Load(ctx, v)
	if err != nil || snap.Nodes[0].SummaryStatus != "skipped" {
		t.Fatal(snap, err)
	}
	bad := v
	bad.TenantID++
	snap, err = s.Load(ctx, bad)
	if err != nil || len(snap.Nodes)+len(snap.Chunks)+len(snap.Previous) != 0 {
		t.Fatal(snap, err)
	}
	if err := db.Model(&model.RAGTenantKBPermission{}).Where("kb_id=?", v.KBID).Update("permission", "read").Error; err != nil {
		t.Fatal(err)
	}
	if err := s.Save(ctx, v, n, u); err == nil {
		t.Fatal("只读权限写入摘要")
	}
}
