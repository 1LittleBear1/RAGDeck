package kb

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"interview-agents/internal/model"
	"interview-agents/internal/repository"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestReleaseWorkflowHandlersNormalAndRollbackLifecycle(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:release-handler-%d?mode=memory&cache=shared", time.Now().UnixNano())), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.KBReleaseRequest{}, &model.KBReleaseOperation{}, &model.KBReleaseObservation{}, &model.KBAuditEvent{}); err != nil {
		t.Fatal(err)
	}
	previousDB := repository.DB
	repository.DB = db
	model.SetDBGetter(repository.GetDB)
	t.Cleanup(func() { repository.DB = previousDB; model.SetDBGetter(repository.GetDB) })

	h := server.Default()
	h.Use(func(ctx context.Context, c *app.RequestContext) {
		c.Set("user_id", uint(9))
		c.Set("tenant_id", uint64(7))
		c.Set("role", "admin")
		c.Next(ctx)
	})
	h.POST("/releases", CreateReleaseRequest)
	h.GET("/releases/:release_id", GetReleaseRequest)
	h.POST("/releases/:release_id/transitions", TransitionReleaseRequest)
	h.POST("/releases/:release_id/observations", ObserveReleaseRequest)
	h.POST("/releases/:release_id/rollback", RollbackReleaseRequest)

	create := performJSONRequest(t, h, http.MethodPost, "/releases", map[string]interface{}{
		"release_key": "release-api-1", "dataset_id": 2, "dataset_version": "v3", "eval_run_id": "run-4",
		"baseline_version": "base-v1", "candidate_version": "cand-v2", "risk_level": "high", "offline_gate_passed": true,
	})
	if create.StatusCode() != http.StatusOK {
		t.Fatalf("create=%d %s", create.StatusCode(), create.Body())
	}
	for _, target := range []string{"internal", "canary"} {
		resp := performJSONRequest(t, h, http.MethodPost, "/releases/1/transitions", map[string]interface{}{"target": target, "reason": "正常放量"})
		if resp.StatusCode() != http.StatusOK {
			t.Fatalf("transition %s=%d %s", target, resp.StatusCode(), resp.Body())
		}
	}
	observe := performJSONRequest(t, h, http.MethodPost, "/releases/1/observations", map[string]interface{}{"sample_size": 100, "quality_delta": 0.1, "healthy": true})
	if observe.StatusCode() != http.StatusOK {
		t.Fatalf("observe=%d %s", observe.StatusCode(), observe.Body())
	}
	full := performJSONRequest(t, h, http.MethodPost, "/releases/1/transitions", map[string]interface{}{"target": "full", "reason": "观测通过"})
	if full.StatusCode() != http.StatusOK {
		t.Fatalf("full=%d %s", full.StatusCode(), full.Body())
	}
	rollback := performJSONRequest(t, h, http.MethodPost, "/releases/1/rollback", map[string]interface{}{"reason": "异常演练"})
	if rollback.StatusCode() != http.StatusOK {
		t.Fatalf("rollback=%d %s", rollback.StatusCode(), rollback.Body())
	}

	var operation model.KBReleaseOperation
	if err := db.Order("id DESC").First(&operation).Error; err != nil {
		t.Fatal(err)
	}
	if operation.ToStatus != "rolled_back" || operation.TargetVersion != "base-v1" {
		t.Fatalf("operation=%+v", operation)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		var count int64
		if err := db.Model(&model.KBAuditEvent{}).Where("resource_type = ?", "release_request").Count(&count).Error; err != nil {
			t.Fatal(err)
		}
		if count >= 6 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("audit count=%d", count)
		}
		time.Sleep(10 * time.Millisecond)
	}

	blockedCreate := performJSONRequest(t, h, http.MethodPost, "/releases", map[string]interface{}{
		"release_key": "release-api-blocked", "dataset_id": 2, "dataset_version": "v3", "eval_run_id": "run-5",
		"baseline_version": "base-v1", "candidate_version": "cand-v3", "risk_level": "high", "offline_gate_passed": false,
	})
	if blockedCreate.StatusCode() != http.StatusOK {
		t.Fatalf("blocked create=%d", blockedCreate.StatusCode())
	}
	if err := db.Model(&model.KBReleaseRequest{}).Where("id = ?", 2).Update("status", "observing").Error; err != nil {
		t.Fatal(err)
	}
	blocked := performJSONRequest(t, h, http.MethodPost, "/releases/2/transitions", map[string]interface{}{"target": "full", "reason": "违规全量"})
	if blocked.StatusCode() != http.StatusUnprocessableEntity {
		t.Fatalf("blocked full=%d %s", blocked.StatusCode(), blocked.Body())
	}
}
