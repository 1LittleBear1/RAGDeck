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
