package native

import (
	"context"
	"fmt"
	mc "github.com/milvus-io/milvus/client/v2/milvusclient"
	"interview-agents/internal/config"
	"os"
	"testing"
	"time"
)

func TestNativeBM25Integration(t *testing.T) {
	if testing.Short() || os.Getenv("MILVUS_NATIVE_BM25_IT") != "1" {
		t.Skip("需显式启用本地 Milvus 2.6 集成测试")
	}
	address := os.Getenv("MILVUS_NATIVE_BM25_ADDR")
	if address == "" {
		address = "127.0.0.1:19531"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	c, err := Connect(ctx, config.MilvusConfig{Address: address, BM25: config.DefaultBM25Config()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := c.Close(context.Background()); err != nil {
			t.Error(err)
		}
	})
	name := fmt.Sprintf("s42_it_%d", time.Now().UnixNano())
	t.Cleanup(func() {
		clean, stop := context.WithTimeout(context.Background(), 20*time.Second)
		defer stop()
		if err := c.sdk.DropCollection(clean, mc.NewDropCollectionOption(name)); err != nil {
			t.Error(err)
		} else {
			t.Log("已清理临时集合", name)
		}
	})
	if err := c.EnsureCollection(ctx, name, 2); err != nil {
		t.Fatal(err)
	}
	cap, err := c.Capability(ctx, name)
	if err != nil || !cap.HasNativeBM25 || cap.Analyzer != "jieba_lowercase" {
		t.Fatal(cap, err)
	}
	rows := []Row{
		{ID: "pro", Content: "GaN-140W-Pro 支持快速充电", Vector: []float32{1, 0}, MetadataJSON: []byte(`{"tenant_id":1,"kb_id":3}`)},
		{ID: "mini", Content: "GaN-65W-Mini 迷你旅行款", Vector: []float32{0, 1}, MetadataJSON: []byte(`{"tenant_id":1,"kb_id":3}`)},
		{ID: "policy", Content: "售后退款规则 POLICY-AF-2026B 须提供购买凭证", Vector: []float32{1, 0}, MetadataJSON: []byte(`{"tenant_id":1,"kb_id":3}`)},
		{ID: "other", Content: "GaN-140W-Pro 售后退款规则 POLICY-AF-2026B", Vector: []float32{1, 0}, MetadataJSON: []byte(`{"tenant_id":2,"kb_id":3}`)},
	}
	if _, err := c.Write(ctx, name, rows, false); err != nil {
		t.Fatal(err)
	}
	rows[0].Content += "，保修两年"
	if _, err := c.Write(ctx, name, rows[:1], true); err != nil {
		t.Fatal(err)
	}
	const filter = `metadata["tenant_id"] == 1 && metadata["kb_id"] == 3`
	for _, tc := range []struct{ query, id string }{{"gan-140w-pro", "pro"}, {"POLICY-AF-2026B", "policy"}, {"售后退款", "policy"}} {
		hits, err := c.BM25(ctx, name, tc.query, filter, 10)
		if err != nil || len(hits) == 0 || hits[0].ID != tc.id {
			t.Fatalf("%s: %+v %v", tc.query, hits, err)
		}
		if tc.id == "pro" && hits[0].Content != rows[0].Content {
			t.Fatal("未读取到 Upsert 后的正文", hits[0])
		}
		for _, h := range hits {
			if h.Metadata["tenant_id"] != float64(1) {
				t.Fatalf("跨租户命中: %+v", h)
			}
		}
		t.Logf("%s 首位=%s 命中=%d 跨租户=0", tc.query, hits[0].ID, len(hits))
	}
	control, err := c.BM25(ctx, name, "gan-140w-pro", `metadata["tenant_id"] == 2`, 10)
	if err != nil || len(control) != 1 || control[0].ID != "other" {
		t.Fatal(control, err)
	}
	t.Log("租户 B 对照查询可命中同型号干扰文档")
	dense, err := c.Dense(ctx, name, []float32{1, 0}, filter, 10)
	if err != nil || len(dense) != 3 {
		t.Fatal(dense, err)
	}
}
