package infrastructure

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	a "interview-agents/internal/contexts/modelgateway/application"
	d "interview-agents/internal/contexts/modelgateway/domain"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

var pool = &http.Transport{Proxy: http.ProxyFromEnvironment, MaxIdleConns: 128, MaxIdleConnsPerHost: 16, IdleConnTimeout: 90 * time.Second, TLSHandshakeTimeout: 10 * time.Second, ForceAttemptHTTP2: true}

type OpenAITransport struct{}

var client = &http.Client{Transport: pool, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func retryAfter(v string) time.Duration {
	if n, err := strconv.ParseInt(v, 10, 32); err == nil && n >= 0 {
		return time.Duration(n) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		return max(0, time.Until(t))
	}
	return 0
}
func post(ctx context.Context, e d.Endpoint, path string, payload map[string]any) (io.ReadCloser, error) {
	url := strings.TrimRight(e.BaseURL, "/")
	if !e.ExactURL && !strings.HasSuffix(url, path) {
		url += path
	}
	for {
		data, err := json.Marshal(payload)
		if err != nil {
			return nil, d.HTTPFailure(400, 0)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(data))
		if err != nil {
			return nil, d.HTTPFailure(400, 0)
		}
		req.Header.Set("Content-Type", "application/json")
		if payload["stream"] == true {
			req.Header.Set("Accept", "text/event-stream")
		}
		if e.APIKey != "" {
			req.Header.Set("Authorization", "Bearer "+e.APIKey)
		}
		resp, err := client.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, context.Cause(ctx)
			}
			return nil, errors.New("模型网络请求失败")
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return resp.Body, nil
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 8192))
		if err := errors.Join(readErr, resp.Body.Close()); err != nil {
			return nil, errors.New("读取模型错误响应失败")
		}
		if resp.StatusCode == 400 && payload["stream_options"] != nil && unsupportedStreamOptions(string(body)) {
			delete(payload, "stream_options")
			continue
		}
		return nil, d.HTTPFailure(resp.StatusCode, retryAfter(resp.Header.Get("Retry-After")))
	}
}
func unsupportedStreamOptions(msg string) bool {
	msg = strings.ToLower(msg)
	if !strings.Contains(msg, "stream_options") {
		return false
	}
	for _, s := range []string{"unsupported", "not support", "unknown", "unrecognized", "not permitted", "not allowed", "extra_forbidden", "unexpected", "不支持"} {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return false
}

type wireUsage struct {
	d.Tokens
	Details struct {
		Cached *int `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
	Hit  *int `json:"prompt_cache_hit_tokens"`
	Read *int `json:"cache_read_input_tokens"`
}

func (u wireUsage) tokens() d.Tokens {
	t := u.Tokens
	for _, n := range []*int{u.Details.Cached, u.Hit, u.Read} {
		if n != nil {
			t.CachedTokens = *n
			break
		}
	}
	if t.TotalTokens == 0 {
		t.TotalTokens = t.PromptTokens + t.CompletionTokens
	}
	return t
}
func chatPayload(e d.Endpoint, r a.ChatRequest) map[string]any {
	p := map[string]any{"messages": r.Messages, "model": e.ModelID}
	if r.Temperature != nil {
		p["temperature"] = *r.Temperature
	}
	if r.MaxCompletionTokens > 0 {
		p["max_completion_tokens"] = r.MaxCompletionTokens
	}
	return p
}
func decode(ctx context.Context, e d.Endpoint, path string, p map[string]any, v any) error {
	body, err := post(ctx, e, path, p)
	if err != nil {
		return err
	}
	return errors.Join(json.NewDecoder(io.LimitReader(body, 32<<20)).Decode(v), body.Close())
}
func (OpenAITransport) Chat(ctx context.Context, e d.Endpoint, r a.ChatRequest) (*a.ChatResponse, error) {
	var v struct {
		Choices []struct{ Message a.Message }
		Usage   wireUsage
	}
	if err := decode(ctx, e, "/chat/completions", chatPayload(e, r), &v); err != nil {
		return nil, err
	}
	if len(v.Choices) == 0 {
		return nil, errors.New("模型未返回回答")
	}
	return &a.ChatResponse{Content: v.Choices[0].Message.Content, Usage: v.Usage.tokens()}, nil
}
func (OpenAITransport) Embed(ctx context.Context, e d.Endpoint, r a.EmbeddingRequest) (*a.EmbeddingResponse, error) {
	var v struct {
		Data []struct {
			Index     int
			Embedding []float32
		}
		Usage wireUsage
	}
	p := map[string]any{"model": e.ModelID, "input": r.Input}
	if err := decode(ctx, e, "/embeddings", p, &v); err != nil {
		return nil, err
	}
	if len(v.Data) == 0 || len(v.Data) != len(r.Input) {
		return nil, errors.New("向量数量错误")
	}
	out := make([][]float32, len(v.Data))
	dim := e.Dimension
	if dim == 0 {
		dim = len(v.Data[0].Embedding)
	}
	for _, row := range v.Data {
		if row.Index < 0 || row.Index >= len(out) || out[row.Index] != nil || dim <= 0 || len(row.Embedding) != dim {
			return nil, errors.New("向量索引或维度错误")
		}
		out[row.Index] = row.Embedding
	}
	return &a.EmbeddingResponse{Vectors: out, Usage: v.Usage.tokens()}, nil
}
func (OpenAITransport) Rerank(ctx context.Context, e d.Endpoint, r a.RerankRequest) (*a.RerankResponse, error) {
	var v struct {
		Results []a.Rank
		Usage   wireUsage
	}
	if err := decode(ctx, e, "/rerank", map[string]any{"model": e.ModelID, "query": r.Query, "documents": r.Documents, "top_n": r.TopN}, &v); err != nil {
		return nil, err
	}
	if len(v.Results) == 0 {
		return nil, errors.New("重排结果为空")
	}
	seen := make(map[int]bool, len(v.Results))
	for _, row := range v.Results {
		if row.Index < 0 || row.Index >= len(r.Documents) || seen[row.Index] {
			return nil, errors.New("重排索引无效")
		}
		seen[row.Index] = true
	}
	return &a.RerankResponse{Results: v.Results, Usage: v.Usage.tokens()}, nil
}
func (OpenAITransport) ChatStream(ctx context.Context, e d.Endpoint, r a.ChatRequest) (a.ChatStream, error) {
	p := chatPayload(e, r)
	p["stream"] = true
	p["stream_options"] = map[string]bool{"include_usage": true}
	body, err := post(ctx, e, "/chat/completions", p)
	if err != nil {
		return nil, err
	}
	s := bufio.NewScanner(body)
	s.Buffer(make([]byte, 4096), 1<<20)
	return &sseStream{body: body, scanner: s}, nil
}

type sseStream struct {
	body     io.ReadCloser
	scanner  *bufio.Scanner
	usage    d.Tokens
	finished bool
}

func (s *sseStream) Usage() d.Tokens { return s.usage }
func (s *sseStream) Close() error    { return s.body.Close() }
func (s *sseStream) Next() (string, error) {
	for s.scanner.Scan() {
		line := strings.TrimSpace(s.scanner.Text())
		data, ok := strings.CutPrefix(line, "data:")
		if !ok {
			continue
		}
		data = strings.TrimSpace(data)
		if data == "[DONE]" {
			return "", io.EOF
		}
		var v struct {
			Error   json.RawMessage
			Choices []struct {
				Delta        a.Message
				FinishReason string `json:"finish_reason"`
			}
			Usage *wireUsage
		}
		if err := json.Unmarshal([]byte(data), &v); err != nil {
			return "", err
		}
		if len(v.Error) > 0 && string(v.Error) != "null" {
			return "", errors.New("上游返回流错误")
		}
		if v.Usage != nil {
			s.usage = v.Usage.tokens()
		}
		if len(v.Choices) > 0 {
			c := v.Choices[0]
			if c.FinishReason != "" {
				s.finished = true
			}
			return c.Delta.Content, nil
		}
		return "", nil
	}
	if err := s.scanner.Err(); err != nil {
		return "", err
	}
	if s.finished {
		return "", io.EOF
	}
	return "", io.ErrUnexpectedEOF
}
