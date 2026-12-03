package application

import (
	"context"
	d "interview-agents/internal/contexts/modelgateway/domain"
	"time"
)

type Scope struct {
	TenantID, UserID uint64
	Scene, RequestID string
}
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
type ChatRequest struct {
	Scope
	Messages            []Message
	Temperature         *float64
	MaxCompletionTokens int
}
type EmbeddingRequest struct {
	Scope
	Input []string
}
type RerankRequest struct {
	Scope
	Query     string
	Documents []string
	TopN      int
}
type ChatResponse struct {
	Content string
	Usage   d.Tokens
}
type EmbeddingResponse struct {
	Vectors [][]float32
	Usage   d.Tokens
}
type Rank struct {
	Index          int     `json:"index"`
	RelevanceScore float64 `json:"relevance_score"`
}
type RerankResponse struct {
	Results  []Rank
	Usage    d.Tokens
	Model    string
	Degraded bool
}
type ChatStream interface {
	Next() (string, error)
	Usage() d.Tokens
	Close() error
}
type Gateway interface {
	Chat(context.Context, ChatRequest) (*ChatResponse, error)
	ChatStream(context.Context, ChatRequest) (ChatStream, error)
	Embed(context.Context, EmbeddingRequest) (*EmbeddingResponse, error)
	Rerank(context.Context, RerankRequest) (*RerankResponse, error)
	BreakerSnapshots() []d.BreakerSnapshot
	Close(context.Context) error
}
type RouteResolver interface {
	Resolve(context.Context, Scope, d.Capability) (d.RoutePlan, error)
}
type Transport interface {
	Chat(context.Context, d.Endpoint, ChatRequest) (*ChatResponse, error)
	ChatStream(context.Context, d.Endpoint, ChatRequest) (ChatStream, error)
	Embed(context.Context, d.Endpoint, EmbeddingRequest) (*EmbeddingResponse, error)
	Rerank(context.Context, d.Endpoint, RerankRequest) (*RerankResponse, error)
}
type UsageRecord struct {
	ID                    uint64       `json:"id"`
	RequestID             string       `json:"request_id"`
	TenantID              uint64       `json:"tenant_id"`
	UserID                uint64       `json:"user_id"`
	Scene                 string       `json:"scene"`
	Capability            d.Capability `json:"capability"`
	PrimaryProvider       string       `json:"primary_provider"`
	PrimaryModel          string       `json:"primary_model"`
	ActualProvider        string       `json:"actual_provider"`
	ActualModel           string       `json:"actual_model"`
	FallbackUsed          bool         `json:"fallback_used"`
	FallbackReason        string       `json:"fallback_reason"`
	Status                string       `json:"status"`
	ErrorCode             string       `json:"error_code"`
	PromptTokens          int          `json:"prompt_tokens"`
	CachedTokens          int          `json:"cached_tokens"`
	CompletionTokens      int          `json:"completion_tokens"`
	TotalTokens           int          `json:"total_tokens"`
	EstimatedCostMicroUSD int64        `json:"estimated_cost_micro_usd"`
	TTFTMs                int          `json:"ttft_ms"`
	LatencyMs             int          `json:"latency_ms"`
	RetryCount            int          `json:"retry_count"`
	CreatedAt             time.Time    `json:"created_at"`
}
type UsageWriter interface {
	WriteBatch(context.Context, []UsageRecord) error
}
type UsageRepository interface {
	UsageWriter
	Summary(context.Context, UsageFilter) (UsageSummary, error)
	Logs(context.Context, UsageFilter) ([]UsageRecord, int64, error)
}
type UsageFilter struct {
	TenantID, UserID uint64
	Scene, Status    string
	From, To         time.Time
	Page, PageSize   int
}
type Totals struct {
	Calls                 int64   `json:"calls"`
	Successes             int64   `json:"successes"`
	Fallbacks             int64   `json:"fallbacks"`
	FallbackRate          float64 `json:"fallback_rate"`
	PromptTokens          int64   `json:"prompt_tokens"`
	CachedTokens          int64   `json:"cached_tokens"`
	CompletionTokens      int64   `json:"completion_tokens"`
	EstimatedCostMicroUSD int64   `json:"estimated_cost_micro_usd"`
	AverageTTFTMs         float64 `json:"average_ttft_ms"`
}
type UsageGroup struct {
	Name string `json:"name"`
	Totals
}
type UsageSummary struct {
	Totals
	ByScene []UsageGroup `json:"by_scene"`
	ByModel []UsageGroup `json:"by_model"`
}
