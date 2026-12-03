package infrastructure

import (
	"context"
	"errors"
	"interview-agents/internal/auth"
	"interview-agents/internal/config"
	a "interview-agents/internal/contexts/answer/application"
	gw "interview-agents/internal/contexts/modelgateway/application"
	gi "interview-agents/internal/contexts/modelgateway/infrastructure"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

type ledger struct{ rows []gw.UsageRecord }

func (l *ledger) WriteBatch(_ context.Context, rows []gw.UsageRecord) error {
	l.rows = append(l.rows, rows...)
	return nil
}
func TestProductionGeneratorMetersSharedAndJWTAnswers(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"答\"}}]}\n\ndata: {\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":2,\"prompt_cache_hit_tokens\":3}}\n\ndata: [DONE]\n\n"); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	cfg := &config.Config{}
	cfg.LLM = config.LLMConfig{ModelName: "test", APIKey: "fixture", BaseURL: server.URL}
	repo := &ledger{}
	gateway := gi.NewProductionGateway(cfg, nil, repo)
	gen := answerOpenAIGenerator{gateway: gateway}
	for _, kind := range []auth.AuthType{auth.AuthTypeJWT, auth.AuthTypeInternalAgent} {
		ctx := auth.WithIdentity(context.Background(), &auth.Identity{AuthType: kind, TenantID: 3, UserID: 7})
		s, err := gen.Stream(ctx, a.GenerationRequest{RequestID: string(kind), Query: "退货"})
		if err != nil {
			t.Fatal(err)
		}
		if v, err := s.Next(); v != "答" || err != nil {
			t.Fatal(v, err)
		}
		if _, err := s.Next(); !errors.Is(err, io.EOF) {
			t.Fatal(err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if err := gateway.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(repo.rows) != 2 {
		t.Fatal(repo.rows)
	}
	for _, r := range repo.rows {
		if r.TenantID != 3 || r.UserID != 7 || r.RequestID == "" || r.CachedTokens != 3 || r.Scene != "knowledge_answer" {
			t.Fatal(r)
		}
	}
}
