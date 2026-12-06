package auth

import (
	"context"
	"encoding/json"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	id "interview-agents/internal/auth"
	a "interview-agents/internal/contexts/modelgateway/application"
	i "interview-agents/internal/contexts/modelgateway/infrastructure"
	"interview-agents/internal/middleware"
	"testing"
	"time"
)

func TestUsageJWTIsolation(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	defer func() {
		if err := sqlDB.Close(); err != nil {
			t.Error(err)
		}
	}()
	if err := db.Table("rag_model_usage_logs").AutoMigrate(&a.UsageRecord{}); err != nil {
		t.Fatal(err)
	}
	repo := i.UsageRepository{DB: db}
	previous := usageQuery
	InitModelUsageHandler(&a.UsageQueryService{Repo: repo})
	defer InitModelUsageHandler(previous)
	now := time.Now().Add(-time.Minute)
	rows := []a.UsageRecord{{TenantID: 1, UserID: 2, Scene: "answer", Capability: "chat", ActualModel: "a", Status: "fallback_succeeded", FallbackUsed: true, PromptTokens: 5, CachedTokens: 2, CompletionTokens: 3, EstimatedCostMicroUSD: 7, TTFTMs: 123, CreatedAt: now}, {TenantID: 1, UserID: 3, Scene: "answer", ActualModel: "b", Status: "failed", CreatedAt: now}, {TenantID: 2, UserID: 2, Scene: "answer", ActualModel: "other", CreatedAt: now}}
	if err := repo.WriteBatch(context.Background(), rows); err != nil {
		t.Fatal(err)
	}
	manager := id.NewJWTManager(id.JWTConfig{Secret: t.Name(), AccessTTL: time.Hour})
	h := server.New()
	group := h.Group("/api/auth/model-center/usage", middleware.JWTAuth(manager))
	group.GET("/summary", ModelUsageSummary)
	group.GET("/logs", ModelUsageLogs)
	for _, path := range []string{"logs", "summary"} {
		if res := ut.PerformRequest(h.Engine, "GET", "/api/auth/model-center/usage/"+path, nil).Result(); res.StatusCode() != 401 {
			t.Fatal(path, res.StatusCode())
		}
	}
	for _, tc := range []struct {
		role  string
		count int
	}{{"member", 1}, {"admin", 2}} {
		token, err := manager.GenerateAccessToken(2, 1, tc.role)
		if err != nil {
			t.Fatal(err)
		}
		get := func(path string, dst any) {
			t.Helper()
			res := ut.PerformRequest(h.Engine, "GET", "/api/auth/model-center/usage/"+path, nil, ut.Header{Key: "Authorization", Value: "Bearer " + token}).Result()
			if res.StatusCode() != 200 {
				t.Fatal(string(res.Body()))
			}
			if err := json.Unmarshal(res.Body(), dst); err != nil {
				t.Fatal(err)
			}
		}
		var logs struct {
			Data struct {
				Total int
				Items []a.UsageRecord
			}
		}
		get("logs?tenant_id=2&user_id=3&scene=answer", &logs)
		if logs.Data.Total != tc.count || len(logs.Data.Items) != tc.count {
			t.Fatal(logs)
		}
		for _, r := range logs.Data.Items {
			if r.TenantID != 1 || tc.role == "member" && r.UserID != 2 {
				t.Fatal(r)
			}
		}
		var summary struct{ Data a.UsageSummary }
		get("summary?days=2&scene=answer&tenant_id=2&user_id=3", &summary)
		v := summary.Data
		if v.Calls != int64(tc.count) || v.Successes != 1 || v.Fallbacks != 1 || v.FallbackRate != 1/float64(tc.count) || v.CachedTokens != 2 || v.EstimatedCostMicroUSD != 7 || v.AverageTTFTMs != 123 || len(v.ByModel) != tc.count || len(v.ByScene) != 1 {
			t.Fatal(v)
		}
		get("logs?status=failed&page_size=1", &logs)
		if logs.Data.Total != tc.count-1 {
			t.Fatal(logs)
		}
	}
}
