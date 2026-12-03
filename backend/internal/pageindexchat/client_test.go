package pageindexchat

import (
	"context"
	"encoding/json"
	"interview-agents/internal/config"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCompatibleChat(t *testing.T) {
	cfg := &config.Config{}
	if New(cfg) != nil {
		t.Fatal("无配置应跳过")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer test" {
			t.Error("模型请求契约不符")
		}
		var body struct {
			Model    string
			Messages []struct{ Content string }
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Model != "test" || len(body.Messages) != 2 {
			t.Error(body, err)
		}
		if err := json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": "摘要"}}}}); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	cfg.LLM = config.LLMConfig{ModelName: "test", APIKey: "test", BaseURL: server.URL + "/v1"}
	s, err := New(cfg).Summarize(context.Background(), "退换货", "售后", "正文")
	if s != "摘要" || err != nil {
		t.Fatal(s, err)
	}
}
