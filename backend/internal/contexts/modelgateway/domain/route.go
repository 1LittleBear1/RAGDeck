package domain

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"
)

type Capability string

const (
	CapabilityChat      Capability = "chat"
	CapabilityEmbedding Capability = "embedding"
	CapabilityRerank    Capability = "rerank"
)

type Endpoint struct {
	ProviderID                              uint64
	Provider, BaseURL, ModelID, DisplayName string
	APIKey                                  string         `json:"-"`
	Parameters                              map[string]any `json:"-"`
	ExactURL                                bool
	Dimension                               int
}

func (e Endpoint) String() string   { return e.Provider + "|" + e.ModelID }
func (e Endpoint) GoString() string { return e.String() }
func (e Endpoint) NodeKey() string {
	return fmt.Sprintf("%s|%s|%s", e.Provider, strings.TrimRight(e.BaseURL, "/"), e.ModelID)
}

type TimeoutPolicy struct {
	TTFTTimeout, IdleChunkTimeout, TotalTimeout, BaseRetryBackoff time.Duration
	MaxRetries                                                    int
}

func DefaultPolicy(c Capability) TimeoutPolicy {
	// 对话默认首字超时放宽至 25s，避免长上下文未命中上游前缀缓存时误触发首字超时。
	p := TimeoutPolicy{TotalTimeout: 90 * time.Second, TTFTTimeout: 25 * time.Second, IdleChunkTimeout: 15 * time.Second, MaxRetries: 1, BaseRetryBackoff: 250 * time.Millisecond}
	switch c {
	case CapabilityEmbedding:
		p.TotalTimeout = 4 * time.Second
	case CapabilityRerank:
		p.TotalTimeout = 2 * time.Second
		p.MaxRetries = 0
	}
	return p
}

type RoutePlan struct {
	Scene         string
	Capability    Capability
	Primary       Endpoint
	Fallback      *Endpoint
	TimeoutPolicy TimeoutPolicy
}

func CanFallbackEmbedding(p, f Endpoint) (bool, string) {
	if strings.TrimSpace(p.ModelID) == "" || !strings.EqualFold(strings.TrimSpace(p.ModelID), strings.TrimSpace(f.ModelID)) || (p.Dimension > 0 && f.Dimension > 0 && p.Dimension != f.Dimension) || strings.TrimRight(strings.TrimSpace(p.BaseURL), "/") == strings.TrimRight(strings.TrimSpace(f.BaseURL), "/") {
		return false, "embedding_model_mismatch"
	}
	return true, ""
}

type ErrorClass string

const (
	ErrorClassCanceled          ErrorClass = "canceled"
	ErrorClassClientBadRequest  ErrorClass = "bad_request"
	ErrorClassAuthOrQuota       ErrorClass = "auth_error"
	ErrorClassRateLimit         ErrorClass = "http_429"
	ErrorClassUpstreamTransient ErrorClass = "upstream_transient"
)

type Failure struct {
	Class      ErrorClass
	Code       string
	RetryAfter time.Duration
	Cause      error
}

func (f *Failure) Error() string { return f.Code }
func (f *Failure) Unwrap() error { return f.Cause }
func ErrorClassifier(err error) *Failure {
	var f *Failure
	if errors.As(err, &f) {
		return f
	}
	if errors.Is(err, context.Canceled) {
		return &Failure{Class: ErrorClassCanceled, Code: "canceled", Cause: err}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return &Failure{Class: ErrorClassUpstreamTransient, Code: "timeout", Cause: err}
	}
	return &Failure{Class: ErrorClassUpstreamTransient, Code: "upstream_error"}
}
func HTTPFailure(status int, retryAfter time.Duration) *Failure {
	f := &Failure{Class: ErrorClassClientBadRequest, Code: fmt.Sprintf("http_%d", status)}
	switch {
	case status == 401 || status == 403:
		f.Class = ErrorClassAuthOrQuota
		f.Code = "auth_error"
	case status == 429:
		f.Class = ErrorClassRateLimit
		f.RetryAfter = retryAfter
	case status >= 500:
		f.Class = ErrorClassUpstreamTransient
		f.Code = "http_5xx"
	}
	return f
}

type Tokens struct {
	PromptTokens     int `json:"prompt_tokens"`
	CachedTokens     int `json:"cached_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}
type PriceRule struct{ InputPer1MUSD, CachedInputPer1MUSD, OutputPer1MUSD float64 }
type PricingCalculator struct{}

// 内置单价只用于内部估算，供应商协议价可按模型逐项覆盖。
func (PricingCalculator) Rule(e Endpoint) PriceRule {
	var r PriceRule
	for _, entry := range []struct {
		prefix string
		rule   PriceRule
	}{
		{"deepseek", PriceRule{0.28, 0.028, 0.42}}, {"qwen", PriceRule{0.4, 0.1, 1.2}}, {"gpt-4o-mini", PriceRule{0.15, 0.075, 0.6}}, {"text-embedding-3-large", PriceRule{0.13, 0.13, 0}}, {"text-embedding-3", PriceRule{0.02, 0.02, 0}}, {"bge-m3", PriceRule{0.1, 0.1, 0}},
	} {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(e.ModelID)), entry.prefix) {
			r = entry.rule
			break
		}
	}
	get := func(k string) (float64, bool) {
		v, ok := e.Parameters[k]
		if !ok {
			return 0, false
		}
		n, err := strconv.ParseFloat(fmt.Sprint(v), 64)
		return n, err == nil && n >= 0 && !math.IsInf(n, 0) && !math.IsNaN(n)
	}
	if n, ok := get("input_price_per_1m"); ok {
		r.InputPer1MUSD = n
		r.CachedInputPer1MUSD = n
	}
	if n, ok := get("cached_input_price_per_1m"); ok {
		r.CachedInputPer1MUSD = n
	}
	if n, ok := get("output_price_per_1m"); ok {
		r.OutputPer1MUSD = n
	}
	return r
}
func (p PricingCalculator) Cost(e Endpoint, t Tokens) int64 {
	r := p.Rule(e)
	// 单价恢复为十进制分数，只在三项合计后四舍五入一次。
	total := new(big.Rat)
	for _, item := range []struct {
		tokens int
		price  float64
	}{{max(t.PromptTokens-t.CachedTokens, 0), r.InputPer1MUSD}, {t.CachedTokens, r.CachedInputPer1MUSD}, {t.CompletionTokens, r.OutputPer1MUSD}} {
		if item.tokens <= 0 || item.price == 0 {
			continue
		}
		price, ok := new(big.Rat).SetString(strconv.FormatFloat(item.price, 'g', -1, 64))
		if ok {
			total.Add(total, price.Mul(price, big.NewRat(int64(item.tokens), 1)))
		}
	}
	total.Add(total, big.NewRat(1, 2))
	rounded := new(big.Int).Quo(total.Num(), total.Denom())
	if !rounded.IsInt64() {
		return math.MaxInt64
	}
	return rounded.Int64()
}
