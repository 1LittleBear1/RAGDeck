package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"interview-agents/internal/contexts/document/domain"
	"interview-agents/internal/model"
	"interview-agents/internal/repository"
	"interview-agents/internal/testutil"
	"slices"
	"testing"
)

func TestSnapshotTransaction(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	old := repository.DB
	repository.DB = db
	t.Cleanup(func() { repository.DB = old })
	if err := db.AutoMigrate(&model.KBDocument{}, &model.KBDocumentVersion{}, &model.KBDocumentChunkSnapshot{}, &testutil.SQLiteOutlineNode{}); err != nil {
		t.Fatal(err)
	}
	doc := model.KBDocument{ID: 10, KbID: 8, LatestVersion: 3}
	if err := db.Create(&doc).Error; err != nil {
		t.Fatal(err)
	}
	for v := uint32(1); v <= 3; v++ {
		row := model.KBDocumentVersion{TenantID: 2, KbID: 8, DocumentID: 10, Version: v, JobID: uint64(v), FileHash: "digest", StoragePath: "path", Status: "staging"}
		if err := db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	a := versionSnapshotAdapter{}
	commit := func(v, base uint32, rollback bool) (bool, error) {
		cmd := domain.IngestCommand{KBID: 8, DocumentID: 10, JobID: uint64(v), SnapshotVersion: v}
		active := false
		err := a.WithVersion(context.Background(), cmd, func(ctx context.Context) error {
			_, refs, err := a.LoadActive(ctx, 10)
			if err != nil {
				return err
			}
			chunks := []domain.DocumentChunk{{ID: "first", Content: "原文", Metadata: map[string]any{"section_path": fmt.Sprintf("第%d版", v), "page_number": 2, "estimated_tokens": 3}}}
			domain.PrepareChunks(chunks, domain.ContextOptions{})
			plan := domain.DiffChunkSnapshots(refs, chunks)
			active, err = a.Commit(ctx, cmd, base, plan, domain.BuildDocumentOutline(plan.Ordered))
			if err == nil && rollback {
				return errors.New("模拟提交前中断")
			}
			return err
		})
		return active, err
	}
	if _, err := commit(1, 0, true); err == nil {
		t.Fatal("应回滚")
	}
	if err := db.First(&doc, 10).Error; err != nil || doc.ActiveVersion != 0 {
		t.Fatal(doc, err)
	}
	if ok, err := commit(1, 0, false); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if _, err := commit(3, 0, false); !errors.Is(err, domain.ErrSnapshotBaseChanged) {
		t.Fatal(err)
	}
	if ok, err := commit(2, 1, false); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if ok, err := commit(3, 2, false); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if ok, err := commit(2, 1, false); err != nil || ok {
		t.Fatal(ok, err)
	}
	if err := db.First(&doc, 10).Error; err != nil || doc.ActiveVersion != 3 || doc.ChunkCount != 1 || doc.FileHash != "digest" || doc.StoragePath != "path" {
		t.Fatal(doc, err)
	}
	var rows []model.KBDocumentChunkSnapshot
	if err := db.Order("version").Find(&rows).Error; err != nil || len(rows) != 3 {
		t.Fatal(rows, err)
	}
	if rows[1].Content != "原文" || rows[1].MilvusID != "first" || rows[1].PageNumber != 2 || rows[1].ChunkID == rows[0].ChunkID {
		t.Fatal(rows[1])
	}
	var outlines []model.KBDocumentOutlineNode
	if err := db.Order("version").Find(&outlines).Error; err != nil || len(outlines) != 3 {
		t.Fatal(outlines, err)
	}
	for i, node := range outlines {
		if node.Version != uint32(i+1) || node.Title != fmt.Sprintf("第%d版", i+1) || node.TenantID != 2 || node.KbID != 8 || node.DocumentID != 10 || node.Summary != nil || node.NodeKey != "n_1" {
			t.Fatalf("版本目录不匹配：%+v", node)
		}
	}
	v2, err := model.FindDocumentVersion(db, 10, 2)
	if err != nil || v2.Status != "superseded" {
		t.Fatal(v2, err)
	}
}

func TestInterruptedVectorCleanup(t *testing.T) {
	versions := map[uint32][]string{0: {"旧文件"}, 1: {"沿用", "淘汰"}, 2: {"宕机写入"}, 4: {"并行写入"}}
	ids := interruptedVectorIDs(versions, []string{"沿用"}, 3, 2)
	slices.Sort(ids)
	want := []string{"旧文件", "淘汰", "宕机写入"}
	slices.Sort(want)
	if !slices.Equal(ids, want) {
		t.Fatal(ids)
	}
	if ids := interruptedVectorIDs(versions, nil, 0, 2); !slices.Equal(ids, []string{"宕机写入"}) {
		t.Fatal(ids)
	}
}
