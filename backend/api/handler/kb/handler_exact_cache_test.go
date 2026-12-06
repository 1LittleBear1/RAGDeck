package kb

import (
	"context"
	"encoding/json"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"interview-agents/internal/model"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"
)

func TestExactCacheQueryFlags(t *testing.T) {
	for _, raw := range []string{"debug=1", "trace=yes", "include_debug=on", "force_refresh=true", "disable_cache=TRUE"} {
		c := app.NewContext(0)
		c.Request.SetRequestURI("/v1/retrieve?" + raw)
		if !queryFlag(c, "debug", "trace", "include_debug", "force_refresh", "disable_cache") {
			t.Fatal(raw)
		}
	}
	c := app.NewContext(0)
	c.Request.SetRequestURI("/v1/retrieve?debug=0")
	if queryFlag(c, "debug") {
		t.Fatal("误触发调试旁路")
	}
}

// TestObservabilityHTTPContracts 通过真实 Handler、应用服务和内存数据库核对协议。
func TestObservabilityHTTPContracts(t *testing.T) {
	db := openRetrieveLogTestDB(t)
	// 共享内存数据库在最后一个连接关闭时才释放，同名测试重复运行必须隔离。
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := pool.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := db.AutoMigrate(&model.KBKnowledgeBase{}, &model.KBDocument{}, &model.KBIngestJob{}, &model.KBCostTrace{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.KBRetrieveLog{RequestID: "s43-contract", UserID: 7, Query: "条款", ResultStatus: model.RetrieveResultStatusSuccess}).Error; err != nil {
		t.Fatal(err)
	}
	h := server.Default()
	h.Use(func(ctx context.Context, c *app.RequestContext) {
		c.Set("user_id", uint(7))
		c.Set("tenant_id", uint64(3))
		c.Set("role", "admin")
		c.Next(ctx)
	})
	h.GET("/metrics", GetMetricsOverview)
	h.GET("/summary", GetReleaseSummary)
	h.GET("/dashboard", GetDashboardStats)
	h.GET("/jobs", ListIngestLogs)
	h.GET("/audit", ListRetrieveAuditLogs)
	h.GET("/view/:request_id", GetRetrieveDebugView)
	for _, tt := range []struct {
		path   string
		code   int
		fields []string
	}{
		{"/metrics?range=1h", 200, []string{"range", "retrieve_request_count", "retrieve_p95_ms", "cost_overview"}},
		{"/summary", 200, []string{"window_minutes", "total_requests", "rollback_recommended"}},
		{"/dashboard", 200, []string{"kb_count", "document_count", "processing_job_count", "failed_job_count"}},
		{"/jobs", 200, []string{"items", "total", "page", "page_size"}}, {"/audit", 200, []string{"items", "total", "page", "page_size"}},
		{"/view/s43-contract", 200, []string{"request_id", "debug_available", "semantic_cache", "embedding_cache"}},
		{"/metrics?range=bad", 400, nil}, {"/view/no-such-request", 404, nil},
	} {
		t.Run(tt.path, func(t *testing.T) {
			res := ut.PerformRequest(h.Engine, "GET", tt.path, nil).Result()
			var envelope struct {
				Code    int
				Message string
				Data    map[string]json.RawMessage
			}
			if err := json.Unmarshal(res.Body(), &envelope); err != nil {
				t.Fatal(err)
			}
			if res.StatusCode() != tt.code || envelope.Code != tt.code || envelope.Message == "" {
				t.Fatalf("%d %s", res.StatusCode(), res.Body())
			}
			for _, f := range tt.fields {
				if _, ok := envelope.Data[f]; !ok {
					t.Errorf("缺少字段 %s，响应 %s", f, res.Body())
				}
			}
		})
	}
}
