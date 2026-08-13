package persistence

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"interview-agents/internal/contexts/evaluation/domain"
	"interview-agents/internal/model"
)

func TestJudgeResultRepositoryTenantIsolation(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:judge-repo-%d?mode=memory&cache=shared", time.Now().UnixNano())), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&JudgeResultPO{}); err != nil {
		t.Fatal(err)
	}
	model.SetDBGetter(func() *gorm.DB { return db })
	repo := NewJudgeResultRepository()
	result := &domain.JudgeResult{TenantID: 7, RunID: "run", CaseID: "case", JudgeVersion: "judge-v1", GoldenDatasetID: 2, GoldenDatasetVersion: 3, Status: domain.JudgeStatusSucceeded}
	if err := repo.Create(context.Background(), result); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Get(context.Background(), 8, result.ID); err == nil {
		t.Fatal("expected cross-tenant lookup to fail")
	}
	got, err := repo.Get(context.Background(), 7, result.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.JudgeVersion != "judge-v1" || got.GoldenDatasetVersion != 3 {
		t.Fatalf("got=%+v", got)
	}
}
