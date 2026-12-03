package retrieval

import (
	"context"
	"errors"
	mcfg "github.com/cloudwego/eino-ext/components/retriever/milvus"
	"interview-agents/internal/config"
	"interview-agents/internal/contexts/retrieval/domain"
	"interview-agents/internal/milvus/native"
	"strings"
	"testing"
	"time"
)

type nativeRouteMock struct {
	mode                        string
	denseEntered, sparseEntered chan string
}

func (m *nativeRouteMock) Capability(context.Context, string) (native.CollectionCapability, error) {
	if m.mode == "describe" {
		return native.CollectionCapability{}, errors.New("描述失败")
	}
	return native.CollectionCapability{Analyzer: "jieba_lowercase", HasNativeBM25: m.mode != "legacy" && m.mode != "dense"}, nil
}
func (m *nativeRouteMock) Dense(ctx context.Context, _ string, _ []float32, filter string, _ int) ([]native.Hit, error) {
	m.denseEntered <- filter
	if m.mode == "cancel" {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return []native.Hit{{ID: "dense", Content: "密集条款", Score: 0.8}}, nil
}
func (m *nativeRouteMock) BM25(ctx context.Context, _ string, _ string, filter string, _ int) ([]native.Hit, error) {
	m.sparseEntered <- filter
	switch m.mode {
	case "cancel", "timeout":
		<-ctx.Done()
		return nil, ctx.Err()
	case "error":
		return nil, errors.New("连接失败")
	}
	return []native.Hit{{ID: "sparse", Content: "型号证据", Score: 0.000001}}, nil
}

func TestNativeHybridRoutes(t *testing.T) {
	for _, mode := range []string{"native", "legacy", "dense", "describe", "error", "timeout", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			m := &nativeRouteMock{mode: mode, denseEntered: make(chan string, 1), sparseEntered: make(chan string, 1)}
			legacy := &profileSearchClient{dense: make(chan string, 1), sparse: make(chan string, 10)}
			r := &RetrieverService{native: m, client: legacy, config: &mcfg.RetrieverConfig{Collection: "docs", Embedding: fixedEmbedding{}}}
			bm := config.DefaultBM25Config()
			bm.FallbackToLegacyLike = mode != "dense"
			hc := &HybridRetrieverConfig{SkipRerank: true, FusionStrategy: "rrf_v1", SparseConfig: &SparseRetrieverConfig{Native: m, BM25: bm}}
			if mode == "timeout" {
				hc.SparseTimeoutMS = 25
			}
			if mode == "native" {
				hc.PageIndex = config.DefaultPageIndexConfig()
				hc.PageIndex.NavTimeoutMS = 1000
				hc.TreeNavigator = navFunc(func(ctx context.Context, req domain.TreeNavigateRequest) (domain.TreeNavigateResult, error) {
					// 必须在等待树路之前同时发出两个原生请求。
					for _, ch := range []chan string{m.denseEntered, m.sparseEntered} {
						select {
						case f := <-ch:
							if !strings.Contains(f, "tenant_id") || !strings.Contains(f, "kb_id") || !strings.Contains(f, "category") {
								return domain.TreeNavigateResult{}, errors.New("缺少过滤条件")
							}
						case <-ctx.Done():
							return domain.TreeNavigateResult{}, ctx.Err()
						}
					}
					return domain.TreeNavigateResult{Status: "ok", Candidates: []domain.CandidateDoc{{ID: "tree", Content: "目录条款", Citation: domain.CitationInfo{KBID: 3}}}}, nil
				})
			}
			h, err := NewHybridRetriever(r, hc)
			if err != nil {
				t.Fatal(err)
			}
			opts := &RetrieveOptions{TenantID: 2, AllowedKBIDs: []uint64{3}, TopK: 5, CandidateTopK: 10, DenseWeightOverride: 0.4, SparseWeightOverride: 0.6, StrategyProfile: "strict_policy"}
			if mode == "native" {
				compiled, e := domain.CompileMetadataFilter(map[string]any{"category": "政策"})
				if e != nil {
					t.Fatal(e)
				}
				opts.MetadataFilterExpr = compiled.Expr
				opts.TreeFilter = compiled
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if mode == "cancel" {
				done := make(chan error, 1)
				go func() { _, err := h.SearchWithMetrics(ctx, "refund", opts); done <- err }()
				for _, ch := range []chan string{m.denseEntered, m.sparseEntered} {
					select {
					case <-ch:
					case <-ctx.Done():
						t.Fatal("双路未启动")
					}
				}
				cancel()
				select {
				case err := <-done:
					if !errors.Is(err, context.Canceled) {
						t.Fatal(err)
					}
				case <-time.After(300 * time.Millisecond):
					t.Fatal("取消未及时传递")
				}
				if len(legacy.sparse) != 0 {
					t.Fatal("取消后触发兼容检索")
				}
				return
			}
			res, err := h.SearchWithMetrics(ctx, "refund", opts)
			if err != nil || len(res.Documents) == 0 {
				t.Fatal(res, err)
			}
			metrics := res.Metrics
			switch mode {
			case "native":
				if !metrics.SparseNativeBM25Used || metrics.SparseEngine != "milvus_native_bm25" || metrics.SparseAnalyzer != "jieba_lowercase" || metrics.SparseHits != 1 || metrics.TreeNavHits != 1 || metrics.EffectiveSparseWeight != 0.6 || res.Debug.RouteHits[1].Hits[0].Metadata["sparse_engine"] != metrics.SparseEngine {
					t.Fatal(metrics, res.Debug)
				}
			case "legacy", "dense":
				want := "legacy_like_bm25"
				if mode == "dense" {
					want = "disabled_fallback_dense"
				}
				if metrics.SparseFallbackReason != "collection_bm25_unsupported" || metrics.SparseEngine != want || (len(legacy.sparse) > 0) != (mode == "legacy") {
					t.Fatal(metrics)
				}
			default:
				reason := map[string]string{"error": "native_bm25_error", "timeout": "native_bm25_timeout", "describe": "collection_describe_error"}[mode]
				if metrics.SparseFallbackReason != reason || res.Debug.RouteHits[1].FallbackReason != reason || len(legacy.sparse) != 0 || res.Documents[0].ID != "dense" {
					t.Fatal(metrics)
				}
			}
		})
	}
}
