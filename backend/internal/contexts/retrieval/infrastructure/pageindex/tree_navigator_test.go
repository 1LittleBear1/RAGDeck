package pageindex

import (
	"context"
	"fmt"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"interview-agents/internal/contexts/retrieval/domain"
	"interview-agents/internal/model"
	"interview-agents/internal/testutil"
	"strings"
	"testing"
)

type fakeChat struct {
	calls         int
	prompt, reply string
}

func (c *fakeChat) Complete(ctx context.Context, sys, prompt string) (string, error) {
	c.calls++
	c.prompt = prompt
	return c.reply, nil
}
func TestTreeNavigatorScopesRankingAndBudgets(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.RAGTenant{}, &model.RAGTenantKBPermission{}, &model.KBDocument{}, &model.KBKnowledgeBase{}, &testutil.SQLiteOutlineNode{}, &model.KBDocumentChunkSnapshot{}); err != nil {
		t.Fatal(err)
	}
	chat := &fakeChat{}
	nav := PageIndexTreeNavigator{sqlTreeStore{db: func() *gorm.DB { return db }, minChunks: 12}, chat}
	ctx := context.Background()
	req := domain.TreeNavigateRequest{TenantID: 1, AllowedKBIDs: []uint64{1}, Query: "退货条款", MaxDocs: 3, MaxNodesInPrompt: 4, MaxSelectedNodes: 3, MaxChunksPerNode: 4, MaxTotalChunks: 5}
	out, err := nav.Navigate(ctx, req)
	if err != nil || out.Status != "skipped_no_ready_tree" || chat.calls != 0 {
		t.Fatal(out, err)
	}
	add := func(row any) {
		t.Helper()
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	add(&[]model.RAGTenant{{ID: 1, Slug: "a"}, {ID: 2, Slug: "b"}})
	add(&[]model.RAGTenantKBPermission{{TenantID: 1, KBID: 1}, {TenantID: 1, KBID: 2}, {TenantID: 2, KBID: 3}})
	add(&[]model.KBKnowledgeBase{{ID: 1, TenantID: 1}, {ID: 2, TenantID: 1}, {ID: 3, TenantID: 2}})
	for i := 1; i <= 8; i++ {
		id := uint64(i)
		kb, tenant := uint64(1), uint64(1)
		if i == 7 {
			kb = 2
		}
		if i == 8 {
			kb, tenant = 3, 2
		}
		title := fmt.Sprintf("普通%d", i)
		if i >= 4 {
			title = fmt.Sprintf("退货条款%d", i)
		}
		add(&model.KBDocument{ID: id, TenantID: tenant, KbID: kb, ActiveVersion: 2, FileName: title, ChunkCount: 15})
		for level := 1; level <= 3; level++ {
			sum := "导航摘要"
			add(&model.KBDocumentOutlineNode{DocumentID: id, Version: 2, KbID: kb, TenantID: tenant, NodeKey: fmt.Sprint(level), Level: uint8(level), Title: title, SummaryStatus: "ready", Summary: &sum, ChunkCount: 15, ChunkEnd: 14, SortOrder: uint32(level)})
		}
		for j := 0; j < 15; j++ {
			body := "普通片段"
			if j == 14 {
				body = req.Query
			}
			add(&model.KBDocumentChunkSnapshot{TenantID: tenant, KbID: kb, DocumentID: id, Version: 2, ChunkIndex: j, ChunkID: fmt.Sprintf("%d-%d", id, j), Content: body})
		}
	}
	chat.reply = "\x60\x60\x60json\n" + `{"selections":[{"doc_id":7,"node_key":"1"},{"doc_id":4,"node_key":"3"},{"doc_id":4,"node_key":"999"},{"doc_id":4,"node_key":"1","reason":"退货"},{"doc_id":5,"node_key":"1"}]}` + "\n\x60\x60\x60"
	out, err = nav.Navigate(ctx, req)
	if err != nil || out.CandidateDocCount != 3 || out.PromptNodeCount != 4 || len(out.Candidates) != 5 || len(out.SelectedNodes) != 2 || out.Candidates[0].ID != "4-0" || out.Candidates[1].ID != "4-14" || out.Candidates[4].ID != "5-0" {
		t.Fatal(out, err)
	}
	for _, bad := range []string{"退货条款7", "退货条款8", "普通1", "L3"} {
		if strings.Contains(chat.prompt, bad) {
			t.Fatal(chat.prompt)
		}
	}
	if !strings.Contains(chat.prompt, "截断") || out.Candidates[0].Metadata["tree_reason"] != "退货" {
		t.Fatal(chat.prompt, out)
	}
	req.MetadataFilter, err = domain.CompileMetadataFilter(map[string]any{"doc_id": []uint64{6, 8}, "file_name": "退货条款6"})
	if err != nil {
		t.Fatal(err)
	}
	out, err = nav.Navigate(ctx, req)
	if err != nil || out.CandidateDocCount != 1 || len(out.Candidates) != 0 || strings.Contains(chat.prompt, "退货条款8") {
		t.Fatal(out, err)
	}
	chat.reply = "损坏"
	out, err = nav.Navigate(ctx, req)
	if err == nil || out.DegradeReason != "invalid_json" {
		t.Fatal(out, err)
	}
}
