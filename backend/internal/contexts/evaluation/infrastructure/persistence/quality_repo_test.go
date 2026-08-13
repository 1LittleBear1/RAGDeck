package persistence

import (
	"context"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"interview-agents/internal/model"
	"interview-agents/internal/repository"
)

func TestQualityRepositoryTenantIsolation(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:quality_repo?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开测试数据库失败：%v", err)
	}
	if err := db.AutoMigrate(&model.KBQualityFeedback{}, &model.KBQualityIssue{}, &model.KBQualityStatusHistory{}); err != nil {
		t.Fatalf("迁移失败：%v", err)
	}
	repository.DB = db
	repo := NewQualityRepository()
	item := &model.KBQualityFeedback{TenantID: 1, SourceType: "trace", SourceID: "req-1", Title: "答案错误", Status: "received", CreatedBy: 1}
	if err := repo.CreateFeedback(context.Background(), item); err != nil {
		t.Fatalf("创建反馈失败：%v", err)
	}
	if _, err := repo.GetFeedback(context.Background(), 2, item.ID); err == nil {
		t.Fatal("跨租户读取应被拒绝")
	}
	items, err := repo.ListFeedback(context.Background(), 1)
	if err != nil || len(items) != 1 {
		t.Fatalf("租户内读取失败：items=%d err=%v", len(items), err)
	}
}
