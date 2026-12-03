package agentic

import (
	"context"
	"fmt"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	d "interview-agents/internal/contexts/retrieval/domain"
	"interview-agents/internal/model"
	"testing"
)

func TestWindowExpanderActiveAuthorizedSnapshot(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.RAGTenant{}, &model.RAGTenantKBPermission{}, &model.KBKnowledgeBase{}, &model.KBDocument{}, &model.KBDocumentChunkSnapshot{}); err != nil {
		t.Fatal(err)
	}
	add := func(v any) {
		t.Helper()
		if err := db.Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}
	for tenant := uint64(1); tenant <= 2; tenant++ {
		add(&model.RAGTenant{ID: tenant, Slug: fmt.Sprint(tenant)})
		add(&model.KBKnowledgeBase{ID: tenant, TenantID: tenant})
		add(&model.RAGTenantKBPermission{TenantID: tenant, KBID: tenant})
		add(&model.KBDocument{ID: tenant, KbID: tenant, TenantID: tenant, ActiveVersion: 2, FileName: "政策"})
		for version := 1; version <= 2; version++ {
			for idx := range 4 {
				add(&model.KBDocumentChunkSnapshot{TenantID: tenant, KbID: tenant, DocumentID: tenant, Version: uint32(version), ChunkIndex: idx, Content: fmt.Sprint(version), ChunkID: fmt.Sprintf("%d-%d-%d", tenant, version, idx)})
			}
		}
	}
	w := WindowExpander{func() *gorm.DB { return db }}
	r := d.ChunkWindowExpandRequest{TenantID: 1, AllowedKBIDs: []uint64{1}, DocumentID: 1, ChunkIndex: 1, Before: 1, After: 1}
	read := func(r d.ChunkWindowExpandRequest, want int) {
		t.Helper()
		docs, err := w.Expand(context.Background(), r)
		if err != nil || len(docs) != want {
			t.Fatal(docs, err)
		}
		for i, v := range docs {
			if v.Content != "2" || v.Citation.ChunkIndex != i || v.Citation.KBID != 1 {
				t.Fatal(v)
			}
		}
	}
	read(r, 3)
	r.DocumentID = 2
	read(r, 0)
	r.AllowedKBIDs = []uint64{1, 2}
	read(r, 0)
	r.DocumentID = 1
	r.MetadataFilter, err = d.CompileMetadataFilter(map[string]any{"file_name": "另一文件"})
	if err != nil {
		t.Fatal(err)
	}
	read(r, 0)
}
