package infrastructure

import (
	"context"
	"errors"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	d "interview-agents/internal/contexts/kb/domain"
	"interview-agents/internal/model"
	"testing"
	"time"
)

func TestShareRepositoryIsolation(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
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
	if err := db.Table("rag_kb_share").AutoMigrate(&d.KBShare{}); err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.KBKnowledgeBase{}, &model.RAGTenant{}, &model.RAGTenantKBPermission{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.KBKnowledgeBase{ID: 7, TenantID: 1, Status: "active", Name: "手册"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.RAGTenant{ID: 1, Name: "租户", Slug: "shop", Status: "active"}).Error; err != nil {
		t.Fatal(err)
	}
	grant := model.RAGTenantKBPermission{TenantID: 1, KBID: 7, Permission: "read"}
	if err := db.Create(&grant).Error; err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	repo := NewShareRepository(db)
	if err := repo.WritableKB(ctx, 1, 7); !errors.Is(err, d.ErrShareNotFound) {
		t.Fatal("只读授权不能创建分享", err)
	}
	if err := db.Model(&grant).Update("permission", "write").Error; err != nil {
		t.Fatal(err)
	}
	if err := repo.WritableKB(ctx, 1, 7); err != nil {
		t.Fatal(err)
	}
	v := d.KBShare{TenantID: 1, KBID: 7, TokenHash: "hash", Status: d.ShareActive}
	if err := repo.Create(ctx, &v); err != nil {
		t.Fatal(err)
	}
	if v.ID == 0 {
		t.Fatal(v)
	}
	if _, err := repo.ActiveKB(ctx, 1, 7); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ActiveKB(ctx, 2, 7); !errors.Is(err, d.ErrShareNotFound) {
		t.Fatal(err)
	}
	if rows, err := repo.List(ctx, 2, 7); len(rows) != 0 || err != nil {
		t.Fatal(rows, err)
	}
	if err := repo.Revoke(ctx, 2, 7, v.ID, time.Now()); !errors.Is(err, d.ErrShareNotFound) {
		t.Fatal(err)
	}
	if err := repo.Revoke(ctx, 1, 8, v.ID, time.Now()); !errors.Is(err, d.ErrShareNotFound) {
		t.Fatal(err)
	}
	if err := repo.Touch(ctx, v.TokenHash, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := repo.Revoke(ctx, 1, 7, v.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	row, err := repo.Find(ctx, v.TokenHash)
	if err != nil || row.Status != "revoked" || row.RevokedAt == nil || row.LastAccessedAt == nil {
		t.Fatal(row, err)
	}
}
