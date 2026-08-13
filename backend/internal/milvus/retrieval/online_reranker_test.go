package retrieval

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOnlineRerankerRerank(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		assert.Equal(t, "Bearer test-key", request.Header.Get("Authorization"))
		var payload onlineRerankRequest
		require.NoError(t, json.NewDecoder(request.Body).Decode(&payload))
		assert.Equal(t, "test-model", payload.Model)
		assert.Equal(t, "RAG", payload.Query)
		assert.Equal(t, []string{"文档一", "文档二"}, payload.Documents)
		writer.Header().Set("Content-Type", "application/json")
		_, err := writer.Write([]byte(`{"results":[{"index":1,"relevance_score":0.9},{"index":0,"relevance_score":0.2}]}`))
		require.NoError(t, err)
	}))
	defer server.Close()

	reranker, err := NewOnlineReranker(server.URL, "test-key", "test-model", 2, time.Second)
	require.NoError(t, err)
	docs := []*schema.Document{{ID: "1", Content: "文档一"}, {ID: "2", Content: "文档二"}}
	result, err := reranker.Rerank(context.Background(), "RAG", docs)
	require.NoError(t, err)
	require.Len(t, result.Documents, 2)
	assert.Equal(t, "2", result.Documents[0].ID)
	assert.Equal(t, 0.9, result.Documents[0].MetaData["rerank_score"])
	assert.False(t, result.Fallback)
}

func TestOnlineRerankerFallsBackOnAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		http.Error(writer, "服务不可用", http.StatusServiceUnavailable)
	}))
	defer server.Close()

	reranker, err := NewOnlineReranker(server.URL, "test-key", "test-model", 2, time.Second)
	require.NoError(t, err)
	docs := []*schema.Document{{ID: "1", Content: "无关内容"}, {ID: "2", Content: "RAG 检索增强生成"}}
	result, err := reranker.Rerank(context.Background(), "RAG", docs)
	require.NoError(t, err)
	assert.True(t, result.Fallback)
	assert.Equal(t, "error", result.Reason)
	assert.Equal(t, "2", result.Documents[0].ID)
}

func TestNewOnlineRerankerRejectsMissingCredentials(t *testing.T) {
	_, err := NewOnlineReranker("https://api.example.com/v1/rerank", "", "test-model", 2, time.Second)
	require.Error(t, err)
}
