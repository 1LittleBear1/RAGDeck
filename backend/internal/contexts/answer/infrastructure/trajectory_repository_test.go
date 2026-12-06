package infrastructure

import (
	"context"
	"errors"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	a "interview-agents/internal/contexts/answer/application"
	d "interview-agents/internal/contexts/answer/domain"
	"testing"
	"time"
)

func TestTrajectoryRepositoryIsolation(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := sqlDB.Close(); err != nil {
			t.Error(err)
		}
	}()
	if err := db.AutoMigrate(&trajectoryRow{}); err != nil {
		t.Fatal(err)
	}
	repo := NewTrajectoryRepository(db)
	ctx := context.Background()
	for i, tenant := range []uint64{1, 2, 1} {
		id := "shared"
		if i == 2 {
			id = "private"
		}
		row := d.AnswerTrajectory{TenantID: tenant, RequestID: id, ConversationID: "conversation", KBIDs: []uint64{7}, CreatedAt: time.Now(), StrategyProfile: "standard", FinishReason: "completed", Usage: d.TokenUsage{CachedTokens: 8}, Steps: []byte(`[{"phase":"route"}]`), Citations: []byte("[]")}
		if err := repo.Save(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := repo.GetByRequestID(ctx, 2, "private"); !errors.Is(err, a.ErrTrajectoryNotFound) {
		t.Fatal(err)
	}
	item, err := repo.GetByRequestID(ctx, 1, "shared")
	if err != nil || item.Usage.CachedTokens != 8 || len(item.Steps) == 0 || item.KBIDs[0] != 7 {
		t.Fatal(item, err)
	}
	q := a.TrajectoryListQuery{TenantID: 1, Page: 1, PageSize: 1, StrategyProfile: "standard", FinishReason: "completed", ConversationID: "conversation"}
	rows, total, err := repo.List(ctx, q)
	if err != nil || total != 2 || len(rows) != 1 || rows[0].RequestID != "private" || len(rows[0].Steps) != 0 {
		t.Fatal(rows, total, err)
	}
	q.FinishReason = "error"
	rows, total, err = repo.List(ctx, q)
	if err != nil || total != 0 || len(rows) != 0 {
		t.Fatal(rows, total, err)
	}
}
