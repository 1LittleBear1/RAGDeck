package application

import (
	"context"
	"errors"
	d "interview-agents/internal/contexts/modelgateway/domain"
	"log"
	"math/rand/v2"
	"time"
)

type ModelGateway struct {
	routes    RouteResolver
	transport Transport
	breaker   *d.SlidingWindowBreaker
	recorder  *AsyncUsageRecorder
}

func NewGateway(r RouteResolver, t Transport, b *d.SlidingWindowBreaker, u *AsyncUsageRecorder) *ModelGateway {
	if b == nil {
		b = d.NewSlidingWindowBreaker(d.BreakerConfig{})
	}
	return &ModelGateway{r, t, b, u}
}
func (g *ModelGateway) BreakerSnapshots() []d.BreakerSnapshot { return g.breaker.Snapshots() }
func (g *ModelGateway) Close(ctx context.Context) error {
	if g.recorder == nil {
		return nil
	}
	return g.recorder.Close(ctx)
}

type call struct {
	g             *ModelGateway
	rec           UsageRecord
	start         time.Time
	actual        d.Endpoint
	parent        context.Context
	ctx           context.Context
	cancel        context.CancelFunc
	policy        d.TimeoutPolicy
	reserveBackup bool
	permit        d.Permit
}

func (c *call) finish(status, code string, u d.Tokens) {
	c.cancel()
	if c.g.recorder == nil {
		return
	}
	r := c.rec
	r.Status = status
	r.ErrorCode = code
	r.PromptTokens = u.PromptTokens
	r.CompletionTokens = u.CompletionTokens
	r.CachedTokens = u.CachedTokens
	r.TotalTokens = u.TotalTokens
	r.EstimatedCostMicroUSD = (d.PricingCalculator{}).Cost(c.actual, u)
	r.LatencyMs = int(time.Since(c.start).Milliseconds())
	c.g.recorder.Record(r)
}
func (c *call) success(u d.Tokens) {
	c.g.breaker.Finish(c.permit, true, true)
	status := "succeeded"
	if c.rec.FallbackUsed {
		status = "fallback_succeeded"
	}
	c.finish(status, "", u)
}
func (c *call) failure(err error) *d.Failure {
	if c.parent.Err() != nil {
		return &d.Failure{Class: d.ErrorClassCanceled, Code: "canceled", Cause: c.parent.Err()}
	}
	return d.ErrorClassifier(err)
}
func (c *call) retry(f *d.Failure, retries int) bool {
	if c.permit.Probe || retries >= min(1, c.policy.MaxRetries) || (f.Class != d.ErrorClassRateLimit && f.Class != d.ErrorClassUpstreamTransient) {
		return false
	}
	delay := time.Duration(float64(c.policy.BaseRetryBackoff) * (0.75 + rand.Float64()*0.5))
	if f.RetryAfter > 0 {
		delay = f.RetryAfter
	}
	deadline, _ := c.ctx.Deadline()
	if time.Until(deadline) <= delay {
		return false
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return c.ctx.Err() == nil
	case <-c.ctx.Done():
		return false
	}
}

// 每个节点在重试耗尽后仅提交一个熔断样本，同一调用共用总预算。
func (g *ModelGateway) dispatch(ctx context.Context, s Scope, cap d.Capability, attempt func(*call, d.Endpoint) error) (*call, error) {
	if s.Scene == "" {
		switch cap {
		case d.CapabilityChat:
			s.Scene = "knowledge_answer"
		case d.CapabilityEmbedding:
			s.Scene = "knowledge_embedding"
		case d.CapabilityRerank:
			s.Scene = "knowledge_rerank"
		}
	}
	start := time.Now()
	c := &call{g: g, start: start, parent: ctx, cancel: func() {}, rec: UsageRecord{TenantID: s.TenantID, UserID: s.UserID, RequestID: s.RequestID, Scene: s.Scene, Capability: cap, CreatedAt: start}}
	plan, err := g.routes.Resolve(ctx, s, cap)
	if err != nil {
		f := c.failure(err)
		if cap == d.CapabilityRerank && f.Class == d.ErrorClassUpstreamTransient {
			c.rec.FallbackUsed = true
			c.rec.FallbackReason = "rerank_fail_open"
			c.finish("degraded", f.Code, d.Tokens{})
			return nil, nil
		}
		status := "failed"
		if f.Class == d.ErrorClassCanceled {
			status = "canceled"
		}
		c.finish(status, f.Code, d.Tokens{})
		return nil, f
	}
	c.policy = plan.TimeoutPolicy
	if c.policy.TotalTimeout <= 0 {
		c.policy = d.DefaultPolicy(cap)
	}
	c.ctx, c.cancel = context.WithDeadline(ctx, start.Add(c.policy.TotalTimeout))
	c.rec.PrimaryProvider = plan.Primary.Provider
	c.rec.PrimaryModel = plan.Primary.ModelID
	if cap == d.CapabilityEmbedding && plan.Fallback != nil {
		if ok, reason := d.CanFallbackEmbedding(plan.Primary, *plan.Fallback); !ok {
			log.Print(reason)
			plan.Fallback = nil
		}
	}
	f := &d.Failure{Class: d.ErrorClassUpstreamTransient, Code: "circuit_open"}
	for i, ep := range []*d.Endpoint{&plan.Primary, plan.Fallback} {
		if ep == nil {
			break
		}
		if c.ctx.Err() != nil {
			f = c.failure(c.ctx.Err())
			break
		}
		if i > 0 {
			if f.Class == d.ErrorClassAuthOrQuota && ((ep.ProviderID != 0 && ep.ProviderID == plan.Primary.ProviderID) || (ep.ProviderID == 0 && ep.Provider == plan.Primary.Provider)) {
				break
			}
			c.rec.FallbackUsed = true
			c.rec.FallbackReason = f.Code
		}
		permit, ok := g.breaker.Acquire(ep.NodeKey())
		if !ok {
			f = &d.Failure{Class: d.ErrorClassUpstreamTransient, Code: "circuit_open"}
			continue
		}
		c.permit = permit
		c.reserveBackup = i == 0 && plan.Fallback != nil
		c.actual = *ep
		c.rec.ActualProvider = ep.Provider
		c.rec.ActualModel = ep.ModelID
		for retry := 0; ; retry++ {
			err = attempt(c, *ep)
			if err == nil {
				return c, nil
			}
			f = c.failure(err)
			if !c.retry(f, retry) {
				if c.ctx.Err() != nil {
					f = c.failure(c.ctx.Err())
				}
				break
			}
			c.rec.RetryCount++
		}
		count := f.Class != d.ErrorClassClientBadRequest && f.Class != d.ErrorClassCanceled
		g.breaker.Finish(permit, false, count)
		if !count {
			break
		}
	}
	status := "failed"
	if f.Class == d.ErrorClassCanceled {
		status = "canceled"
	} else if cap == d.CapabilityRerank && f.Class != d.ErrorClassClientBadRequest {
		status = "degraded"
		c.rec.FallbackUsed = true
		c.rec.FallbackReason = "rerank_fail_open"
	}
	c.finish(status, f.Code, d.Tokens{})
	if status == "degraded" {
		return nil, nil
	}
	return nil, f
}

// 为已配置的备节点预留一半剩余时间，避免主节点假死占满整个非流式预算。
func (c *call) unaryContext() (context.Context, context.CancelFunc) {
	if c.reserveBackup {
		deadline, _ := c.ctx.Deadline()
		return context.WithTimeout(c.ctx, time.Until(deadline)/2)
	}
	return context.WithCancel(c.ctx)
}
func (g *ModelGateway) Chat(ctx context.Context, r ChatRequest) (out *ChatResponse, err error) {
	c, err := g.dispatch(ctx, r.Scope, d.CapabilityChat, func(c *call, e d.Endpoint) error {
		attempt, cancel := c.unaryContext()
		defer cancel()
		var failure error
		out, failure = g.transport.Chat(attempt, e, r)
		if failure != nil && attempt.Err() != nil {
			return context.Cause(attempt)
		}
		return failure
	})
	if err != nil {
		return nil, err
	}
	c.success(out.Usage)
	return out, nil
}
func (g *ModelGateway) Embed(ctx context.Context, r EmbeddingRequest) (out *EmbeddingResponse, err error) {
	c, err := g.dispatch(ctx, r.Scope, d.CapabilityEmbedding, func(c *call, e d.Endpoint) error {
		attempt, cancel := c.unaryContext()
		defer cancel()
		var failure error
		out, failure = g.transport.Embed(attempt, e, r)
		if failure != nil && attempt.Err() != nil {
			return context.Cause(attempt)
		}
		return failure
	})
	if err != nil {
		return nil, err
	}
	c.success(out.Usage)
	return out, nil
}
func (g *ModelGateway) Rerank(ctx context.Context, r RerankRequest) (out *RerankResponse, err error) {
	c, err := g.dispatch(ctx, r.Scope, d.CapabilityRerank, func(c *call, e d.Endpoint) error {
		attempt, cancel := c.unaryContext()
		defer cancel()
		var failure error
		out, failure = g.transport.Rerank(attempt, e, r)
		if failure != nil && attempt.Err() != nil {
			return context.Cause(attempt)
		}
		return failure
	})
	if err != nil {
		return nil, err
	}
	if c == nil {
		return &RerankResponse{Degraded: true}, nil
	}
	out.Model = c.actual.ModelID
	c.success(out.Usage)
	return out, nil
}

var ErrStreamInterrupted = errors.New("模型输出中断")
