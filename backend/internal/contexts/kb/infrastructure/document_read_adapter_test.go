package infrastructure

import (
	"context"
	"errors"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"interview-agents/internal/contexts/kb/application"
	"interview-agents/internal/contexts/kb/domain"
	"interview-agents/internal/model"
	"interview-agents/internal/testutil"
	"testing"
)

func TestDocumentReadAdapterVersionAndOrder(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	ctx := application.WithTx(context.Background(), db)
	if err := db.AutoMigrate(&model.RAGTenant{}, &model.RAGTenantKBPermission{}, &model.KBKnowledgeBase{}, &model.KBDocument{}, &testutil.SQLiteOutlineNode{}, &model.KBDocumentChunkSnapshot{}); err != nil {
		t.Fatal(err)
	}
	for _, row := range []any{
		&model.KBDocument{ID: 1, ActiveVersion: 2}, &model.KBDocument{ID: 2, Deleted: 1},
		&[]model.KBDocumentOutlineNode{{DocumentID: 1, Version: 2, NodeKey: "b", SortOrder: 1}, {DocumentID: 1, Version: 1, NodeKey: "old"}, {DocumentID: 1, Version: 2, NodeKey: "a"}, {DocumentID: 2, Version: 2, NodeKey: "other"}},
		&[]model.KBDocumentChunkSnapshot{{DocumentID: 1, Version: 2, ChunkIndex: 2, Content: "二"}, {DocumentID: 1, Version: 2, ChunkIndex: 1, Content: "一"}, {DocumentID: 1, Version: 2, ChunkIndex: 0}, {DocumentID: 1, Version: 1, ChunkIndex: 1}, {DocumentID: 2, Version: 2, ChunkIndex: 1}},
	} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	a := documentReadAdapter{}
	doc, err := a.GetDocumentByID(ctx, 1, domain.ActorScope{}, nil, false)
	if err != nil || doc.ActiveVersion != 2 {
		t.Fatal(doc, err)
	}
	for _, id := range []uint64{2, 3} {
		if _, err := a.GetDocumentByID(ctx, id, domain.ActorScope{}, nil, false); !errors.Is(err, domain.ErrDocumentNotFound) {
			t.Fatal(id, err)
		}
	}
	nodes, err := a.ListOutlineNodes(ctx, 0, 0, 1, doc.ActiveVersion)
	if err != nil || len(nodes) != 2 || nodes[0].NodeKey != "a" || nodes[1].NodeKey != "b" {
		t.Fatal(nodes, err)
	}
	chunks, err := a.ListChunkSnapshotsByRange(ctx, 0, 0, 1, 2, 1, 2)
	if err != nil || len(chunks) != 2 || chunks[0].Content != "一" || chunks[1].Content != "二" {
		t.Fatal(chunks, err)
	}
	total, err := a.CountChunkSnapshots(ctx, 0, 0, 1, 2)
	if err != nil || total != 3 {
		t.Fatal(total, err)
	}
}
