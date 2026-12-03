package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"interview-agents/internal/config"
	a "interview-agents/internal/contexts/answer/application"
	d "interview-agents/internal/contexts/answer/domain"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestOpenAIStreamUsageAndFallback(t *testing.T) {
	for _, tc := range []struct {
		name, fields string
		cached       int
		retry        bool
	}{
		{"openai", `"prompt_tokens_details":{"cached_tokens":0},"prompt_cache_hit_tokens":5`, 0, false},
		{"openai_hit", `"prompt_tokens_details":{"cached_tokens":8}`, 8, false},
		{"deepseek", `"prompt_cache_hit_tokens":5,"cache_read_input_tokens":1`, 5, false},
		{"proxy", `"cache_read_input_tokens":3`, 3, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				count := calls.Add(1)
				var p struct {
					Stream        bool
					StreamOptions *struct {
						Include bool `json:"include_usage"`
					} `json:"stream_options"`
					Messages []d.PromptMessage
				}
				if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
					t.Error(err)
					return
				}
				if r.URL.Path != "/v1/chat/completions" || !p.Stream || len(p.Messages) != 2 || strings.Contains(p.Messages[0].Content, "动态问句") || !strings.Contains(p.Messages[0].Content, "库说明") || !strings.HasSuffix(p.Messages[1].Content, "动态问句") {
					t.Error(p)
				}
				if count == 1 {
					if p.StreamOptions == nil || !p.StreamOptions.Include {
						t.Error("缺少用量请求")
					}
					if tc.retry {
						http.Error(w, "unsupported parameter stream_options", 400)
						return
					}
				} else if p.StreamOptions != nil {
					t.Error("降级仍带参数")
				}
				_, err := fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":\"答\"}}]}\n\ndata: {\"choices\":[],\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":2,\"total_tokens\":12,%s}}\n\ndata: [DONE]\n\n", tc.fields)
				if err != nil {
					t.Error(err)
				}
			}))
			defer server.Close()
			g := answerOpenAIGenerator{summaryLimit: 600, config: config.LLMConfig{APIKey: "fixture", ModelName: "model", BaseURL: server.URL + "/v1/"}}
			reader, err := g.Stream(context.Background(), a.GenerationRequest{Query: "动态问句", KBContextSummaries: []d.KBPrefixSummary{{KBID: 3, Summary: "库说明"}}})
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := reader.Close(); err != nil {
					t.Error(err)
				}
			}()
			if v, err := reader.Next(); v != "答" || err != nil {
				t.Fatal(v, err)
			}
			if _, err := reader.Next(); !errors.Is(err, io.EOF) {
				t.Fatal(err)
			}
			u := reader.(a.UsageReader).Usage()
			if u != (d.TokenUsage{PromptTokens: 10, CompletionTokens: 2, TotalTokens: 12, CachedTokens: tc.cached}) || calls.Load() != 1+int32(boolInt(tc.retry)) {
				t.Fatal(u, calls.Load())
			}
		})
	}
}
func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
func TestStreamRejectsTruncationAndVendorError(t *testing.T) {
	for _, frame := range []string{"", `data: {"error":{"message":"内部错误"}}`, "data: invalid"} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, err := io.WriteString(w, frame+"\n"); err != nil {
				t.Error(err)
			}
		}))
		g := answerOpenAIGenerator{config: config.LLMConfig{APIKey: "fixture", ModelName: "m", BaseURL: server.URL}}
		reader, err := g.Stream(context.Background(), a.GenerationRequest{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := reader.Next(); err == nil || errors.Is(err, io.EOF) {
			t.Fatal(err)
		}
		if err := reader.Close(); err != nil {
			t.Fatal(err)
		}
		server.Close()
	}
}
