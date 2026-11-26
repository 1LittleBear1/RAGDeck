package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"sync"

	"strings"
	"testing"
	"time"

	"interview-agents/internal/mcp/tools"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestStdioServerProcessListsAndCallsRetrieveKnowledge(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping stdio process smoke test in short mode")
	}

	capturedAuth := make(chan string, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/retrieve" {
			t.Errorf("path = %q, want /v1/retrieve", r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		capturedAuth <- r.Header.Get("Authorization")
		var req struct {
			Query string   `json:"query"`
			KBIDs []uint64 `json:"kb_ids"`
			TopK  int      `json:"top_k"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if req.Query != "stdio smoke" || len(req.KBIDs) != 1 || req.KBIDs[0] != 42 || req.TopK != 1 {
			t.Errorf("unexpected retrieve request: %+v", req)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write([]byte(`{
			"code": 200,
			"message": "Success",
			"data": {
				"request_id": "req-stdio",
				"items": [{
					"content": "stdio evidence",
					"score": 0.77,
					"citation": {"kb_id": 42, "document_id": 100, "chunk_id": "chunk-stdio", "file_name": "stdio.md", "chunk_index": 5},
					"source": {"route": "dense", "collection": "kb_42", "retriever_version": "phase1-dense-v1"}
				}]
			}
		}`)); err != nil {
			t.Errorf("写入响应: %v", err)
		}
	}))
	defer upstream.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	cmd := stdioCommand(ctx)
	cmd.Env = append(cmd.Env,
		"RAG_BASE_URL="+upstream.URL,
		"RAG_ACCESS_TOKEN=rag_stdio_token",
	)
	stderr := new(lockedBuffer)
	cmd.Stderr = stderr

	client := mcp.NewClient(&mcp.Implementation{Name: "stdio-test-client", Version: "0.1.0"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{
		Command:           cmd,
		TerminateDuration: time.Second,
	}, nil)
	if err != nil {
		t.Fatalf("client.Connect() error = %v stderr=%s", err, stderr.String())
	}
	defer func() {
		if err := session.Close(); err != nil {
			t.Errorf("关闭会话: %v", err)
		}
	}()

	listResult, err := session.ListTools(ctx, &mcp.ListToolsParams{})
	if err != nil {
		t.Fatalf("ListTools() error = %v stderr=%s", err, stderr.String())
	}
	if len(listResult.Tools) != 1 || listResult.Tools[0].Name != tools.RetrieveKnowledgeName {
		t.Fatalf("tools = %+v", listResult.Tools)
	}

	callResult, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: tools.RetrieveKnowledgeName,
		Arguments: map[string]interface{}{
			"query":  "stdio smoke",
			"kb_ids": []uint64{42},
			"top_k":  1,
		},
	})
	if err != nil {
		t.Fatalf("CallTool() error = %v stderr=%s", err, stderr.String())
	}
	if callResult.IsError {
		t.Fatalf("CallTool() returned tool error: %+v", callResult.Content)
	}
	select {
	case got := <-capturedAuth:
		if got != "Bearer rag_stdio_token" {
			t.Fatalf("Authorization = %q", got)
		}
	default:
		t.Fatal("未收到上游检索请求")
	}
	if len(callResult.Content) != 1 {
		t.Fatalf("content length = %d, want 1", len(callResult.Content))
	}
	text := callResult.Content[0].(*mcp.TextContent).Text
	if !strings.Contains(text, "stdio.md") || !strings.Contains(text, "stdio evidence") {
		t.Fatalf("readable text = %q", text)
	}
	if callResult.StructuredContent == nil {
		t.Fatal("StructuredContent = nil")
	}
	if strings.Contains(stderr.String(), "rag_stdio_token") {
		t.Fatalf("stderr leaked access token: %s", stderr.String())
	}
}

func TestStdioServerProcessFailsWithoutRequiredEnv(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping stdio process smoke test in short mode")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cmd := stdioCommand(ctx)

	output, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("command succeeded, want failure; output=%s", string(output))
	}
	if !strings.Contains(string(output), "RAG_BASE_URL is required") {
		t.Fatalf("output = %q, want missing RAG_BASE_URL message", string(output))
	}
}

// 子进程复用测试可执行文件，直接运行真实的服务入口。
func TestMain(m *testing.M) {
	if os.Getenv("RAGDECK_STDIO_TEST_CHILD") == "1" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func stdioCommand(ctx context.Context) *exec.Cmd {
	cmd := exec.CommandContext(ctx, os.Args[0], "--transport", "stdio")
	for _, item := range os.Environ() {
		name, _, _ := strings.Cut(strings.ToUpper(item), "=")
		if strings.HasPrefix(name, "MCP_") || strings.HasPrefix(name, "RAG_") || name == "APP_ENV" || name == "RAGDECK_STDIO_TEST_CHILD" {
			continue
		}
		cmd.Env = append(cmd.Env, item)
	}
	cmd.Env = append(cmd.Env, "RAGDECK_STDIO_TEST_CHILD=1", "MCP_TRANSPORT=stdio")
	return cmd
}

// 标准错误由后台协程写入，读取诊断时需要同步。
type lockedBuffer struct {
	mu   sync.Mutex
	data strings.Builder
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.data.Write(p)
}
func (b *lockedBuffer) String() string { b.mu.Lock(); defer b.mu.Unlock(); return b.data.String() }
