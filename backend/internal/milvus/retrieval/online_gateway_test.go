package retrieval

import (
	"context"
	"interview-agents/internal/auth"
	g "interview-agents/internal/contexts/modelgateway/application"
	"testing"
)

type rankFunc func(context.Context, g.RerankRequest) (*g.RerankResponse, error)

func (f rankFunc) Rerank(ctx context.Context, r g.RerankRequest) (*g.RerankResponse, error) {
	return f(ctx, r)
}
func TestOnlineGatewayRankingAndJaccardFallback(t *testing.T) {
	ctx := auth.WithIdentity(context.Background(), &auth.Identity{TenantID: 5, UserID: 7})
	ctx = WithRerankRequestID(ctx, "trace")
	docs := testSparseCandidates()[:2]
	docs[0].ID = "a"
	docs[0].Content = "退款规则"
	docs[1].ID = "b"
	docs[1].Content = "物流状态"
	for _, degraded := range []bool{false, true} {
		r := NewGatewayReranker(rankFunc(func(_ context.Context, req g.RerankRequest) (*g.RerankResponse, error) {
			if req.TenantID != 5 || req.UserID != 7 || req.RequestID != "trace" || req.Scene != "knowledge_rerank" || req.TopN != 2 {
				t.Fatal(req)
			}
			return &g.RerankResponse{Model: "backup", Degraded: degraded, Results: []g.Rank{{Index: 1, RelevanceScore: .9}, {Index: 0, RelevanceScore: .5}}}, nil
		}), 2)
		out, err := r.Rerank(ctx, "退款", docs)
		if err != nil || out.Fallback != degraded || len(out.Documents) != 2 {
			t.Fatal(out, err)
		}
		if !degraded && (out.Model != "backup" || out.Documents[0].ID != "b") {
			t.Fatal(out)
		}
	}
}
