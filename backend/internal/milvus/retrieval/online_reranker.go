package retrieval

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	authpkg "interview-agents/internal/auth"
	gw "interview-agents/internal/contexts/modelgateway/application"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/cloudwego/eino/schema"

	metrics "interview-agents/internal/observability/metrics"
)

const onlineRerankVersion = "online-rerank-api-v1"

// OnlineReranker 通过第三方 HTTP API 执行重排，并在调用失败时降级到 Jaccard。
type rerankRequestIDKey struct{}

func WithRerankRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, rerankRequestIDKey{}, id)
}

type GatewayReranker interface {
	Rerank(context.Context, gw.RerankRequest) (*gw.RerankResponse, error)
}

func NewGatewayReranker(g GatewayReranker, topN int) *OnlineReranker {
	return &OnlineReranker{gateway: g, topN: max(1, topN), fallback: NewJaccardReranker(nil)}
}

type OnlineReranker struct {
	gateway   GatewayReranker
	endpoint  string
	apiKey    string
	modelName string
	topN      int
	timeout   time.Duration
	client    *http.Client
	fallback  *JaccardReranker
}

type onlineRerankRequest struct {
	Model     string   `json:"model"`
	Query     string   `json:"query"`
	Documents []string `json:"documents"`
	TopN      int      `json:"top_n"`
}

type onlineRerankResponse struct {
	Results []gw.Rank `json:"results"`
}

// NewOnlineReranker 创建第三方在线重排器。
func NewOnlineReranker(endpoint, apiKey, modelName string, topN int, timeout time.Duration) (*OnlineReranker, error) {
	if strings.TrimSpace(endpoint) == "" {
		return nil, fmt.Errorf("在线重排 API 地址不能为空")
	}
	if strings.TrimSpace(apiKey) == "" {
		return nil, fmt.Errorf("在线重排 API Key 不能为空")
	}
	if strings.TrimSpace(modelName) == "" {
		return nil, fmt.Errorf("在线重排模型名称不能为空")
	}
	if topN <= 0 {
		return nil, fmt.Errorf("在线重排 topN 必须大于 0")
	}
	if timeout <= 0 {
		return nil, fmt.Errorf("在线重排超时时间必须大于 0")
	}

	return &OnlineReranker{
		endpoint:  strings.TrimSpace(endpoint),
		apiKey:    strings.TrimSpace(apiKey),
		modelName: strings.TrimSpace(modelName),
		topN:      topN,
		timeout:   timeout,
		client:    &http.Client{},
		fallback:  NewJaccardReranker(nil),
	}, nil
}

// Rerank 调用第三方 API，并将服务返回的分数写入文档元数据。
func (r *OnlineReranker) Rerank(ctx context.Context, query string, chunks []*schema.Document) (*RerankResult, error) {
	start := time.Now()
	if len(chunks) == 0 {
		return &RerankResult{Documents: chunks, Model: r.modelName, Version: onlineRerankVersion, Latency: time.Since(start)}, nil
	}

	candidates := chunks
	if len(candidates) > r.topN {
		candidates = candidates[:r.topN]
	}
	documents := make([]string, len(candidates))
	preRanks := make(map[string]int, len(candidates))
	for i, candidate := range candidates {
		if candidate == nil {
			return r.fallbackResult(ctx, query, chunks, fmt.Errorf("第 %d 个重排候选文档为空", i), start)
		}
		documents[i] = candidate.Content
		preRanks[candidate.ID] = i + 1
	}

	if r.gateway != nil {
		id := authpkg.GetIdentity(ctx)
		requestID, _ := ctx.Value(rerankRequestIDKey{}).(string)
		reply, err := r.gateway.Rerank(ctx, gw.RerankRequest{Scope: gw.Scope{TenantID: id.TenantID, UserID: uint64(id.UserID), Scene: "knowledge_rerank", RequestID: requestID}, Query: query, Documents: documents, TopN: len(documents)})
		if err != nil {
			return nil, err
		}
		if reply.Degraded {
			return r.fallbackResult(ctx, query, chunks, errors.New("rerank_fail_open"), start)
		}
		return r.scored(ctx, query, chunks, candidates, preRanks, reply.Results, reply.Model, start)
	}
	payload, err := json.Marshal(onlineRerankRequest{Model: r.modelName, Query: query, Documents: documents, TopN: len(candidates)})
	if err != nil {
		return nil, fmt.Errorf("序列化在线重排请求失败: %w", err)
	}
	reqCtx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, r.endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("创建在线重排请求失败: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+r.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := r.client.Do(req)
	if err != nil {
		return r.fallbackResult(reqCtx, query, chunks, err, start)
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if readErr != nil {
			return r.fallbackResult(reqCtx, query, chunks, fmt.Errorf("在线重排返回 HTTP %d，且读取响应失败: %w", resp.StatusCode, readErr), start)
		}
		return r.fallbackResult(reqCtx, query, chunks, fmt.Errorf("在线重排返回 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body))), start)
	}

	var apiResponse onlineRerankResponse
	decoder := json.NewDecoder(io.LimitReader(resp.Body, 4<<20))
	if err := decoder.Decode(&apiResponse); err != nil {
		return r.fallbackResult(reqCtx, query, chunks, fmt.Errorf("解析在线重排响应失败: %w", err), start)
	}
	if len(apiResponse.Results) == 0 {
		return r.fallbackResult(reqCtx, query, chunks, fmt.Errorf("在线重排响应结果为空"), start)
	}

	return r.scored(ctx, query, chunks, candidates, preRanks, apiResponse.Results, r.modelName, start)
}
func (r *OnlineReranker) scored(ctx context.Context, query string, chunks, candidates []*schema.Document, preRanks map[string]int, results []gw.Rank, model string, start time.Time) (*RerankResult, error) {
	type scoredCandidate struct {
		doc   *schema.Document
		score float64
	}
	scored := make([]scoredCandidate, 0, len(results))
	seen := make(map[int]struct{}, len(results))
	for _, result := range results {
		if result.Index < 0 || result.Index >= len(candidates) {
			return r.fallbackResult(ctx, query, chunks, fmt.Errorf("在线重排响应包含越界索引 %d", result.Index), start)
		}
		if _, exists := seen[result.Index]; exists {
			return r.fallbackResult(ctx, query, chunks, fmt.Errorf("在线重排响应包含重复索引 %d", result.Index), start)
		}
		seen[result.Index] = struct{}{}
		scored = append(scored, scoredCandidate{doc: candidates[result.Index], score: result.RelevanceScore})
	}
	sort.SliceStable(scored, func(i, j int) bool { return scored[i].score > scored[j].score })

	latency := time.Since(start)
	sortedDocs := make([]*schema.Document, len(scored))
	postRanks := make(map[string]int, len(scored))
	for i, candidate := range scored {
		rank := i + 1
		sortedDocs[i] = candidate.doc
		postRanks[candidate.doc.ID] = rank
		annotateRerankMetadata(candidate.doc, candidate.score, onlineRerankVersion, latency.Milliseconds(), preRanks[candidate.doc.ID], rank)
	}
	metrics.RerankSuccess.Inc()
	metrics.RerankLatency.Observe(latency.Seconds())
	return &RerankResult{Documents: sortedDocs, Model: model, Version: onlineRerankVersion, Latency: latency, CandidateN: len(chunks), PreRanks: preRanks, PostRanks: postRanks}, nil
}

func (r *OnlineReranker) fallbackResult(ctx context.Context, query string, chunks []*schema.Document, cause error, start time.Time) (*RerankResult, error) {
	metrics.RerankFallback.Inc()
	result, err := r.fallback.Rerank(context.WithoutCancel(ctx), query, chunks)
	if err != nil {
		return nil, fmt.Errorf("在线重排失败: %w; Jaccard 降级也失败: %v", cause, err)
	}
	result.Fallback = true
	result.Reason = classifyRerankFallbackReason(ctx, cause)
	result.Latency = time.Since(start)
	return result, nil
}
