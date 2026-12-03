package retrieval

import (
	"context"
	"encoding/json"
	"fmt"
	legacy "github.com/milvus-io/milvus-sdk-go/v2/client"
	"interview-agents/internal/config"
	"interview-agents/internal/milvus/native"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

type comparisonCase struct {
	ID, Query, Bucket string
	Tenant            int      `json:"tenant_id"`
	KBs               []uint64 `json:"kb_ids"`
	TopK              int      `json:"top_k"`
	Anchors           []struct {
		File  string `json:"file_name"`
		Quote string
	} `json:"anchor_quotes"`
}

// 两条稀疏路使用同一批原文段落、授权范围和题库锚点，距离计算不参与评测。
func TestNativeBM25S24Comparison(t *testing.T) {
	if testing.Short() || os.Getenv("MILVUS_NATIVE_BM25_IT") != "1" {
		t.Skip("需要本地 Milvus 2.6")
	}
	addr := os.Getenv("MILVUS_NATIVE_BM25_ADDR")
	if addr == "" {
		addr = "127.0.0.1:19531"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	sdk, err := legacy.NewClient(ctx, legacy.Config{Address: addr})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := sdk.Close(); err != nil {
			t.Error(err)
		}
	})
	root := filepath.Join("..", "..", "..", "scripts", "evaluation", "s24_demo_corpus")
	raw, err := os.ReadFile(filepath.Join(root, "dataset_s24_demo_25.json"))
	if err != nil {
		t.Fatal(err)
	}
	var dataset struct{ Cases []comparisonCase }
	if err := json.Unmarshal(raw, &dataset); err != nil {
		t.Fatal(err)
	}
	paths, err := filepath.Glob(filepath.Join(root, "0*", "*.md"))
	if err != nil || len(paths) != 6 {
		t.Fatal(paths, err)
	}
	var rows []native.Row
	for _, path := range paths {
		tenant, err := strconv.Atoi(filepath.Base(filepath.Dir(path))[:2])
		if err != nil {
			t.Fatal(err)
		}
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		meta, err := json.Marshal(map[string]any{"tenant_id": tenant, "kb_id": tenant, "file_name": filepath.Base(path)})
		if err != nil {
			t.Fatal(err)
		}
		for _, paragraph := range strings.Split(strings.ReplaceAll(string(body), "\r\n", "\n"), "\n\n") {
			if strings.TrimSpace(paragraph) != "" {
				rows = append(rows, native.Row{ID: strconv.Itoa(len(rows) + 1), Vector: []float32{1, 0}, Content: paragraph, MetadataJSON: meta})
			}
		}
	}
	for _, enabled := range []bool{false, true} {
		bm := config.DefaultBM25Config()
		bm.Enabled = enabled
		c, err := native.Connect(ctx, config.MilvusConfig{Address: addr, BM25: bm})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := c.Close(context.Background()); err != nil {
				t.Error(err)
			}
		})
		name := fmt.Sprintf("s42_compare_%d", time.Now().UnixNano())
		t.Cleanup(func() {
			clean, stop := context.WithTimeout(context.Background(), 20*time.Second)
			defer stop()
			if err := sdk.DropCollection(clean, name); err != nil {
				t.Error(err)
			}
		})
		if err := c.EnsureCollection(ctx, name, 2); err != nil {
			t.Fatal(err)
		}
		if _, err := c.Write(ctx, name, rows, false); err != nil {
			t.Fatal(err)
		}
		routeCfg := config.DefaultBM25Config()
		s, err := NewSparseRetriever(sdk, name, &SparseRetrieverConfig{Native: c, BM25: routeCfg})
		if err != nil {
			t.Fatal(err)
		}
		var elapsed []time.Duration
		hits, total := 0, 0
		var engine string
		for round := 0; round < 4; round++ {
			for _, q := range dataset.Cases {
				if q.Bucket != "exact_term" {
					continue
				}
				req := &HybridSearchRequest{Query: q.Query, CandidateTopK: q.TopK, Expr: BuildFilterExpr(&RetrieveOptions{TenantID: uint64(q.Tenant), AllowedKBIDs: q.KBs})}
				start := time.Now()
				docs, stats, err := s.Search(ctx, req)
				duration := time.Since(start)
				if err != nil || stats.FallbackReason != "" && stats.FallbackReason != "collection_bm25_unsupported" {
					t.Fatal(q.ID, stats, err)
				}
				engine = stats.Engine
				if (engine == "milvus_native_bm25") != enabled {
					t.Fatal(engine)
				}
				if round > 0 {
					elapsed = append(elapsed, duration)
				}
				found := false
				for _, d := range docs {
					if d.MetaData["tenant_id"] != float64(q.Tenant) || d.MetaData["kb_id"] != float64(q.KBs[0]) {
						t.Fatalf("%s 越权或缺少租户元数据: %v", q.ID, d.MetaData)
					}
					for _, a := range q.Anchors {
						if d.MetaData["file_name"] == a.File && strings.Contains(d.Content, a.Quote) {
							found = true
						}
					}
				}
				if round == 1 {
					total++
					if found {
						hits++
					}
				}
			}
		}
		if total == 0 {
			t.Fatal("缺少精确词分桶")
		}
		slices.Sort(elapsed)
		t.Logf("%s 段落=%d Recall@5=%d/%d 热查询=%d P50=%s P95=%s", engine, len(rows), hits, total, len(elapsed), elapsed[(len(elapsed)-1)/2], elapsed[int(math.Ceil(float64(len(elapsed))*0.95))-1])
	}
}
