package infrastructure

import (
	"context"
	"errors"
	"interview-agents/internal/config"
	a "interview-agents/internal/contexts/modelgateway/application"
	d "interview-agents/internal/contexts/modelgateway/domain"
	"interview-agents/internal/service"
	"testing"
	"time"
)

func TestModelCenterAndSystemRoutes(t *testing.T) {
	cfg := &config.Config{}
	cfg.LLM.ModelName = "default"
	cfg.Embedding.Model = "vector"
	cfg.Embedding.BaseURL = "http://local"
	cfg.RAG.Phase2.RerankAPIURL = "http://local/rerank"
	cfg.RAG.Phase2.RerankModel = "rank"
	cfg.ModelGateway.Chat.TTFT = time.Second
	scope := a.Scope{TenantID: 3, UserID: 9, Scene: "knowledge_answer"}
	lookup := func(ctx context.Context, tenant, user uint64, scene string) (*service.AgentRuntimeConfig, error) {
		if tenant != 3 || user != 9 || scene != scope.Scene {
			t.Fatal("路由身份错误")
		}
		return &service.AgentRuntimeConfig{Primary: service.AgentRuntimeModel{ProviderID: 1, ModelID: "p", BaseURL: "http://p", Parameters: map[string]any{"dimensions": 1024}}, Fallback: &service.AgentRuntimeModel{ProviderID: 2, ModelID: "f", BaseURL: "http://f"}}, nil
	}
	routes := Routes{Config: cfg, Lookup: lookup}
	plan, err := routes.Resolve(context.Background(), scope, d.CapabilityChat)
	if err != nil || plan.Fallback.ModelID != "f" || plan.Primary.Dimension != 1024 || plan.TimeoutPolicy.TTFTTimeout != time.Second {
		t.Fatal(plan, err)
	}
	routes.Lookup = func(context.Context, uint64, uint64, string) (*service.AgentRuntimeConfig, error) {
		return nil, service.ErrModelCenterNotFound
	}
	for c, model := range map[d.Capability]string{d.CapabilityChat: "default", d.CapabilityEmbedding: "vector", d.CapabilityRerank: "rank"} {
		p, err := routes.Resolve(context.Background(), a.Scope{TenantID: 3, UserID: 9, Scene: map[d.Capability]string{d.CapabilityChat: "knowledge_answer", d.CapabilityEmbedding: "knowledge_embedding", d.CapabilityRerank: "knowledge_rerank"}[c]}, c)
		if err != nil || p.Primary.ModelID != model || p.Fallback != nil {
			t.Fatal(p, err)
		}
	}
	routes.Lookup = func(context.Context, uint64, uint64, string) (*service.AgentRuntimeConfig, error) {
		return nil, errors.New("数据库不可用")
	}
	if _, err := routes.Resolve(context.Background(), scope, d.CapabilityChat); err == nil {
		t.Fatal("路由解析故障被忽略")
	}
}
