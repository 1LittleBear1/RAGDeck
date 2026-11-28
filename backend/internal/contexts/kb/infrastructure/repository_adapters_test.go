package infrastructure

import (
	"context"
	"testing"

	"interview-agents/internal/contexts/kb/domain"
	"interview-agents/internal/model"
	"interview-agents/internal/repository"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestKBRepositoryAdapterCreateBackfillsGeneratedFields(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开测试数据库失败: %v", err)
	}
	if err := db.AutoMigrate(&model.KBKnowledgeBase{}); err != nil {
		t.Fatalf("迁移测试表失败: %v", err)
	}

	previousDB := repository.DB
	repository.DB = db
	model.SetDBGetter(repository.GetDB)
	t.Cleanup(func() {
		repository.DB = previousDB
		model.SetDBGetter(repository.GetDB)
	})

	kb := &domain.KnowledgeBase{
		TenantID:    10,
		UserID:      9,
		Name:        "创建响应回填测试",
		Description: "验证数据库生成字段会同步回领域实体",
		Status:      domain.KnowledgeBaseStatusActive,
	}
	adapter := NewKBRepositoryAdapter()
	if err := adapter.Create(context.Background(), kb); err != nil {
		t.Fatalf("创建知识库失败: %v", err)
	}

	if kb.ID == 0 {
		t.Fatal("创建后知识库 ID 不应为 0")
	}
	if kb.CreatedAt.IsZero() || kb.UpdatedAt.IsZero() {
		t.Fatalf("创建后时间字段未回填: created_at=%v updated_at=%v", kb.CreatedAt, kb.UpdatedAt)
	}
}

func TestStageSameNameAndExplicitUpload(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	old := repository.DB
	repository.DB = db
	t.Cleanup(func() { repository.DB = old })
	if err := db.AutoMigrate(&model.KBKnowledgeBase{}, &model.KBDocument{}, &model.KBIngestJob{}, &model.KBDocumentVersion{}); err != nil {
		t.Fatal(err)
	}
	kb := model.KBKnowledgeBase{ID: 8, UserID: 2, Name: "手册"}
	if err := db.Create(&kb).Error; err != nil {
		t.Fatal(err)
	}
	repo := NewDocumentRepositoryAdapter()
	stage := func(target uint64, name, hash string) (domain.UploadReservation, error) {
		var r domain.UploadReservation
		err := NewGormTransactionManager().ExecuteInTx(context.Background(), func(ctx context.Context) error {
			doc := &domain.Document{KbID: 8, FileName: name, FileHash: hash, Status: domain.DocumentStatusPending, StoragePath: "file-" + hash}
			job := &domain.IngestJob{KbID: 8, Status: domain.JobStatusPending}
			var err error
			r, err = repo.StageUpload(ctx, target, doc, job)
			return err
		})
		return r, err
	}
	first, err := stage(0, "手册", "A")
	if err != nil || first.Version != 1 || first.JobID == 0 || first.DocumentID == 0 || first.Updated {
		t.Fatal(first, err)
	}
	if err := db.Model(&model.KBDocument{}).Where("id=?", first.DocumentID).Updates(map[string]any{"active_version": 1, "status": "completed"}).Error; err != nil {
		t.Fatal(err)
	}
	v2, err := stage(0, "手册", "B")
	if err != nil || v2.Version != 2 || !v2.Updated || v2.DocumentID != first.DocumentID {
		t.Fatal(v2, err)
	}
	dup, err := stage(0, "手册", "B")
	if err != nil || !dup.Reused || dup.JobID != v2.JobID {
		t.Fatal(dup, err)
	}
	v3, err := stage(first.DocumentID, "改名", "C")
	if err != nil || v3.Version != 3 || !v3.Updated {
		t.Fatal(v3, err)
	}
	if err := repo.SetUploadState(context.Background(), first.DocumentID, 3, domain.DocumentStatusFailed, "错误"); err != nil {
		t.Fatal(err)
	}
	var doc model.KBDocument
	if err := db.First(&doc, first.DocumentID).Error; err != nil || doc.Status != "completed" || doc.FileHash != "A" || doc.ActiveVersion != 1 || doc.LatestVersion != 3 {
		t.Fatal(doc, err)
	}
	if _, err := stage(first.DocumentID+99, "不存在", "D"); err == nil {
		t.Fatal("显式目标缺失应拒绝")
	}
	var count int64
	if err := db.Model(&model.KBIngestJob{}).Count(&count).Error; err != nil || count != 3 {
		t.Fatal(count, err)
	}
}
