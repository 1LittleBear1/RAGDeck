package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"interview-agents/internal/config"
	a "interview-agents/internal/contexts/modelgateway/application"
	d "interview-agents/internal/contexts/modelgateway/domain"
	"interview-agents/internal/service"
	"strconv"
	"strings"
)

type RuntimeLookup func(context.Context, uint64, uint64, string) (*service.AgentRuntimeConfig, error)
type Routes struct {
	Config *config.Config
	Lookup RuntimeLookup
}

func (r Routes) Resolve(ctx context.Context, s a.Scope, cap d.Capability) (d.RoutePlan, error) {
	switch s.Scene {
	case "knowledge_answer", "query_rewrite", "pi_agent_diagnosis":
		if cap != d.CapabilityChat {
			return d.RoutePlan{}, d.HTTPFailure(400, 0)
		}
	case "knowledge_embedding":
		if cap != d.CapabilityEmbedding {
			return d.RoutePlan{}, d.HTTPFailure(400, 0)
		}
	case "knowledge_rerank":
		if cap != d.CapabilityRerank {
			return d.RoutePlan{}, d.HTTPFailure(400, 0)
		}
	}
	cfg := r.Config
	var e d.Endpoint
	var t config.GatewayTimeouts
	switch cap {
	case d.CapabilityChat:
		e = d.Endpoint{Provider: cfg.LLM.ProviderName, ModelID: cfg.LLM.ModelName, BaseURL: cfg.LLM.BaseURL, APIKey: cfg.LLM.APIKey}
		if e.BaseURL == "" {
			e.BaseURL = "https://api.openai.com/v1"
		}
		t = cfg.ModelGateway.Chat
	case d.CapabilityEmbedding:
		e = d.Endpoint{Provider: cfg.Embedding.Provider, ModelID: cfg.Embedding.Model, BaseURL: cfg.Embedding.BaseURL, APIKey: cfg.Embedding.APIKey, Dimension: cfg.Embedding.Dimensions}
		t = cfg.ModelGateway.Embedding
	case d.CapabilityRerank:
		e = d.Endpoint{Provider: "system", ExactURL: true, ModelID: cfg.RAG.Phase2.RerankModel, BaseURL: cfg.RAG.Phase2.RerankAPIURL, APIKey: cfg.RAG.Phase2.RerankAPIKey}
		t = cfg.ModelGateway.Rerank
	default:
		return d.RoutePlan{}, d.HTTPFailure(400, 0)
	}
	policy := d.DefaultPolicy(cap)
	if t.Total > 0 {
		policy.TotalTimeout = t.Total
	}
	if t.TTFT > 0 {
		policy.TTFTTimeout = t.TTFT
	}
	if t.Idle > 0 {
		policy.IdleChunkTimeout = t.Idle
	}
	if t.Retries != nil {
		policy.MaxRetries = max(0, min(*t.Retries, 1))
	}
	if cfg.ModelGateway.Backoff > 0 {
		policy.BaseRetryBackoff = cfg.ModelGateway.Backoff
	}
	plan := d.RoutePlan{Primary: e, Scene: s.Scene, Capability: cap, TimeoutPolicy: policy}
	if r.Lookup != nil && s.TenantID != 0 && s.UserID != 0 {
		lookupCtx, cancel := context.WithTimeout(ctx, policy.TotalTimeout)
		defer cancel()
		binding, err := r.Lookup(lookupCtx, s.TenantID, s.UserID, s.Scene)
		switch {
		case err == nil:
			plan.Primary = endpoint(binding.Primary)
			if binding.Fallback != nil {
				f := endpoint(*binding.Fallback)
				plan.Fallback = &f
			}
		case !errors.Is(err, service.ErrModelCenterNotFound):
			return plan, err
		}
	}
	if strings.TrimSpace(plan.Primary.ModelID) == "" || strings.TrimSpace(plan.Primary.BaseURL) == "" {
		return plan, &d.Failure{Class: d.ErrorClassClientBadRequest, Code: "model_unconfigured"}
	}
	return plan, nil
}
func endpoint(m service.AgentRuntimeModel) d.Endpoint {
	e := d.Endpoint{ProviderID: m.ProviderID, Provider: m.Provider, BaseURL: m.BaseURL, APIKey: m.APIKey, ModelID: m.ModelID, DisplayName: m.Name, Parameters: m.Parameters}
	for _, k := range []string{"dimensions", "dimension"} {
		if n, err := strconv.Atoi(fmt.Sprint(m.Parameters[k])); err == nil && n > 0 {
			e.Dimension = n
			break
		}
	}
	return e
}
func NewProductionGateway(cfg *config.Config, lookup RuntimeLookup, repo a.UsageWriter) *a.ModelGateway {
	c := cfg.ModelGateway.Breaker
	b := d.NewSlidingWindowBreaker(d.BreakerConfig{Window: c.Window, Buckets: c.Buckets, MinSamples: c.MinSamples, FailureRateThreshold: c.FailureRate, ConsecutiveFailures: c.Consecutive, Cooldown: c.Cooldown, HalfOpenMaxProbes: c.Probes})
	var recorder *a.AsyncUsageRecorder
	u := cfg.ModelGateway.Usage
	if repo != nil && (u.Enabled == nil || *u.Enabled) {
		recorder = a.NewAsyncUsageRecorder(repo, u.QueueSize, u.BatchSize, u.FlushInterval, u.WriteTimeout)
	}
	return a.NewGateway(Routes{Config: cfg, Lookup: lookup}, OpenAITransport{}, b, recorder)
}
