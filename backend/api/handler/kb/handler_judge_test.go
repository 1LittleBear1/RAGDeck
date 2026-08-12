package kb

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"interview-agents/internal/contexts/evaluation/domain"
	"interview-agents/internal/contexts/evaluation/infrastructure/persistence"
	"interview-agents/internal/model"
)

func TestShadowJudgeHandlerPersistsControlledDegradation(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:judge-handler-%d?mode=memory&cache=shared", time.Now().UnixNano())), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&persistence.EvalDatasetPO{}, &persistence.JudgeResultPO{}); err != nil {
		t.Fatal(err)
	}
	model.SetDBGetter(func() *gorm.DB { return db })
	if err := db.Create(&persistence.EvalDatasetPO{ID: 3, TenantID: 7, Version: 2, Name: "golden", Purpose: domain.EvalDatasetPurposeGroundTruth, Status: domain.EvalDatasetStatusReady, CreatedBy: 9}).Error; err != nil {
		t.Fatal(err)
	}
	h := server.Default()
	h.Use(func(ctx context.Context, c *app.RequestContext) {
		c.Set("user_id", uint(9))
		c.Set("tenant_id", uint64(7))
		c.Set("role", "admin")
		c.Next(ctx)
	})
	h.POST("/judge", CalibrateShadowJudge)
	h.GET("/judge/:result_id", GetShadowJudgeResult)
	resp := performJSONRequest(t, h, http.MethodPost, "/judge", map[string]interface{}{"run_id": "run-1", "case_id": "case-1", "golden_dataset_id": 3, "golden_dataset_version": 2, "query": "q", "answer": "a", "ground_truth": "g", "deterministic_metrics": map[string]float64{"recall": 0.8}})
	if resp.StatusCode() != http.StatusOK {
		t.Fatalf("status=%d body=%s", resp.StatusCode(), resp.Body())
	}
	var saved persistence.JudgeResultPO
	if err := db.First(&saved).Error; err != nil {
		t.Fatal(err)
	}
	if saved.Status != domain.JudgeStatusDegraded || !saved.ManualReviewRequired || saved.JudgeVersion != "shadow-unconfigured-v1" {
		t.Fatalf("saved=%+v", saved)
	}
}
