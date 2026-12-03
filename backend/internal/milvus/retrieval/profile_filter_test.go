package retrieval

import (
	"context"
	"interview-agents/internal/config"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	milvusconfig "github.com/cloudwego/eino-ext/components/retriever/milvus"
	"github.com/cloudwego/eino/components/embedding"
	"github.com/cloudwego/eino/schema"
	"github.com/milvus-io/milvus-sdk-go/v2/client"
	"github.com/milvus-io/milvus-sdk-go/v2/entity"
	"interview-agents/internal/contexts/retrieval/domain"
)

// 在 SDK 调用边界捕获两路实际表达式，并返回同一份中等置信度的证据。
type profileSearchClient struct {
	client.Client
	dense, sparse chan string
}

func (c *profileSearchClient) Search(_ context.Context, _ string, _ []string, expr string, _ []string, _ []entity.Vector, _ string, _ entity.MetricType, _ int, _ entity.SearchParam, _ ...client.SearchQueryOptionFunc) ([]client.SearchResult, error) {
	c.dense <- expr
	return []client.SearchResult{{IDs: entity.NewColumnVarChar("id", []string{"doc"}), Fields: client.ResultSet{
		entity.NewColumnVarChar("content", []string{"refund policy"}), entity.NewColumnVarChar("metadata", []string{`{"document_id":4}`}),
	}, Scores: []float32{0.4}}}, nil
}

func (c *profileSearchClient) Query(_ context.Context, _ string, _ []string, expr string, _ []string, _ ...client.SearchQueryOptionFunc) (client.ResultSet, error) {
	c.sparse <- expr
	return nil, nil
}

type fixedEmbedding struct{}

func (fixedEmbedding) EmbedStrings(context.Context, []string, ...embedding.Option) ([][]float64, error) {
	return [][]float64{{1}}, nil
}

type fixedProfileReranker struct{}

func (fixedProfileReranker) Rerank(_ context.Context, _ string, docs []*schema.Document) (*RerankResult, error) {
	for _, doc := range docs {
		doc.MetaData["rerank_score"] = 0.4
	}
	return &RerankResult{Documents: docs}, nil
}

func TestConcurrentProfileSearchAndPushdown(t *testing.T) {
	const n = 12
	sdk := &profileSearchClient{dense: make(chan string, n), sparse: make(chan string, n*8)}
	r := &RetrieverService{client: sdk, config: &milvusconfig.RetrieverConfig{Collection: "chunks", Embedding: fixedEmbedding{}}}
	h, err := NewHybridRetriever(r, &HybridRetrieverConfig{FusionStrategy: "rrf_v1", RerankerImpl: fixedProfileReranker{}})
	if err != nil {
		t.Fatal(err)
	}
	before := *h.config
	filter, err := domain.CompileMetadataFilter(map[string]any{"category": "policy"})
	if err != nil {
		t.Fatal(err)
	}
	opts := RetrieveOptions{TenantID: 8, AllowedKBIDs: []uint64{3, 5}, Expr: "a || b", MetadataFilterExpr: filter.Expr, MetadataFilterFields: filter.FieldNames, MetadataFilterDigest: filter.Digest}
	expected := `((metadata['tenant_id'] == 8 && metadata['kb_id'] in [3, 5]) && (a || b)) && (metadata["category"] == "policy")`
	if BuildFilterExpr(&opts) != expected {
		t.Fatal(BuildFilterExpr(&opts))
	}
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			name, want := "strict_policy", EvidenceGateResultRefused
			if i%2 == 1 {
				name, want = "deep_study", EvidenceGateResultPass
			}
			p, err := domain.ResolveStrategyProfile(name)
			if err != nil {
				t.Error(err)
				return
			}
			local := opts
			local.StrategyProfile, local.StrategyProfileSource = p.Name, p.Source
			local.CandidateTopK, local.TopK = p.CandidateTopK, p.DefaultTopK
			local.DenseWeightOverride, local.SparseWeightOverride = p.DenseWeight, p.SparseWeight
			local.EvidenceGateOverride = &EvidenceGateConfig{Enabled: true, MinRerankScore: p.EvidenceMinRerankScore, MinEvidenceDensity: p.EvidenceMinDensity, MinCitationCoverage: p.EvidenceMinCitationCoverage}
			local.DynamicTopKOverride = &DynamicTopKConfig{MinTopK: p.MinTopK, MaxTopK: p.MaxTopK, TokenBudget: p.TokenBudget}
			res, err := h.SearchWithMetrics(context.Background(), "refund", &local)
			if err != nil {
				t.Error(err)
				return
			}
			m := res.Metrics
			if m.StrategyProfile != name || m.StrategyProfileSource != "request" || m.EffectiveDenseWeight != p.DenseWeight || m.EffectiveSparseWeight != p.SparseWeight || m.TokenBudget != p.TokenBudget || m.CandidateTopK != p.CandidateTopK || m.EvidenceGateResult != want || !m.MetadataFilterApplied || m.MetadataFilterDigest != filter.Digest || !reflect.DeepEqual(m.MetadataFilterFields, filter.FieldNames) {
				t.Errorf("%s: gate=%s reason=%s budget=%d weights=%v/%v", name, m.EvidenceGateResult, m.RefusalReason, m.TokenBudget, m.EffectiveDenseWeight, m.EffectiveSparseWeight)
			}
		}()
	}
	wg.Wait()
	if !reflect.DeepEqual(before, *h.config) {
		t.Fatal("共享配置被请求改写")
	}
	if len(sdk.dense) != n || len(sdk.sparse) != n {
		t.Fatalf("dense=%d sparse=%d", len(sdk.dense), len(sdk.sparse))
	}
	for range n {
		if expr := <-sdk.dense; expr != expected {
			t.Fatal(expr)
		}
		if expr := <-sdk.sparse; expr != "("+expected+`) && (content like "%refund%")` {
			t.Fatal(expr)
		}
	}
	if _, err := r.RetrieveWithOptionsAndMetrics(context.Background(), "refund", &opts); err != nil {
		t.Fatal(err)
	}
	if expr := <-sdk.dense; expr != expected {
		t.Fatalf("纯向量路径的过滤条件为 %s", expr)
	}

}

func TestParentFillRetainsScopedFilter(t *testing.T) {
	p := parentChildPostProcessor{scopeExpr: "allowed", config: ParentChildConfig{FillStrategy: parentFillStrategySectionWindow}}
	calls := 0
	p.query = func(_ context.Context, _ string, expr string, _ int) ([]*schema.Document, error) {
		calls++
		if !strings.HasPrefix(expr, "(allowed) && (") {
			t.Fatal(expr)
		}
		return nil, nil
	}
	_, err := p.fetchCandidates(context.Background(), makeParentChildDoc("child", 1, "context"), "chunks")
	if calls != 2 || err != nil {
		t.Fatal(calls, err)
	}
}

func TestHybridTreeNavigationEndToEnd(t *testing.T) {
	for _, mode := range []string{"ok", "timeout", "invalid_json", "skipped_no_ready_tree"} {
		t.Run(mode, func(t *testing.T) {
			sdk := &profileSearchClient{dense: make(chan string, 1), sparse: make(chan string, 16)}
			r := &RetrieverService{client: sdk, config: &milvusconfig.RetrieverConfig{Collection: "chunks", Embedding: fixedEmbedding{}}}
			page := config.DefaultPageIndexConfig()
			page.NavTimeoutMS = 50
			nav := navFunc(func(ctx context.Context, req domain.TreeNavigateRequest) (domain.TreeNavigateResult, error) {
				if req.TenantID != 1 || len(req.AllowedKBIDs) != 1 || req.AllowedKBIDs[0] != 3 {
					return domain.TreeNavigateResult{}, context.Canceled
				}
				// 只有向量查询已进入 SDK，树查询才继续，串行实现将无法产生附录证据。
				select {
				case <-sdk.dense:
				case <-ctx.Done():
					return domain.TreeNavigateResult{}, ctx.Err()
				}
				switch mode {
				case "timeout":
					select {
					case <-time.After(3 * time.Second):
					case <-ctx.Done():
					}
					return domain.TreeNavigateResult{}, ctx.Err()
				case "invalid_json":
					return domain.TreeNavigateResult{DegradeReason: mode}, context.Canceled
				case "skipped_no_ready_tree":
					return domain.TreeNavigateResult{Status: mode}, nil
				}
				return domain.TreeNavigateResult{Status: "ok", CandidateDocCount: 1, SelectedNodes: []domain.TreeSelectedNode{{DocID: 4, NodeKey: "B", Reason: "附录"}}, Candidates: []domain.CandidateDoc{{ID: "annex", Content: "refund appendix", Metadata: map[string]any{"document_id": 4, "chunk_index": 14, "kb_id": 3, "tree_node_key": "B"}}}}, nil
			})
			h, err := NewHybridRetriever(r, &HybridRetrieverConfig{TreeNavigator: nav, PageIndex: page, DynamicTopK: DynamicTopKConfig{MinTopK: 1, MaxTopK: 6}, RerankerImpl: fixedProfileReranker{}})
			if err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			result, err := h.SearchWithMetrics(context.Background(), "refund", &RetrieveOptions{TenantID: 1, AllowedKBIDs: []uint64{3}, StrategyProfile: "strict_policy", TopK: 5})
			if err != nil || result == nil || time.Since(start) > time.Second {
				t.Fatal(err, time.Since(start))
			}
			if mode == "ok" {
				if len(result.Documents) != 2 || result.Metrics.TreeNavHits != 1 || result.Metrics.TreeNavSelectedNodes[0].NodeKey != "B" {
					t.Fatalf("最终证据 %v，树指标 %+v", result.Documents, result.Metrics.TreeNavMetrics)
				}
				for _, doc := range result.Documents {
					if doc.MetaData["rerank_score"] != 0.4 {
						t.Fatal(doc)
					}
				}
			} else {
				if len(result.Documents) != 1 || result.Metrics.TreeNavHits != 0 || result.Metrics.TreeNavStatus == "ok" {
					t.Fatal(mode, result)
				}
				if mode == "timeout" && result.Metrics.TreeNavStatus != "timeout" || mode == "invalid_json" && result.Metrics.TreeNavDegradeReason != mode {
					t.Fatal(mode, result.Metrics)
				}
			}
		})
	}
}
