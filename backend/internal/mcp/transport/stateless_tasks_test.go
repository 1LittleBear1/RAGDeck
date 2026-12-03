package transport

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	app "interview-agents/internal/mcp"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type taskRPC struct {
	t        *testing.T
	client   *http.Client
	replicas []string
	sequence int
}
type taskRPCResult struct {
	Result json.RawMessage
	Error  *struct {
		Code    int
		Message string
	}
}

func (s *taskRPC) request(method string, params any, token string) taskRPCResult {
	t := s.t
	t.Helper()
	address := s.replicas[s.sequence%len(s.replicas)]
	s.sequence++
	data, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": s.sequence, "method": method, "params": params})
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), "POST", address+"/mcp", strings.NewReader(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("MCP-Protocol-Version", "2025-06-18")
	resp, err := s.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/json" || resp.Header.Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(resp.Header.Get("Cache-Control"), "no-store") || resp.Header.Get("Mcp-Session-Id") != "" {
		t.Fatalf("%s HTTP %d %v", method, resp.StatusCode, resp.Header)
	}
	var result taskRPCResult
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatal(method, err)
	}
	return result
}
func (s *taskRPC) success(method string, params any, target any) {
	s.t.Helper()
	r := s.request(method, params, "writer")
	if r.Error != nil {
		s.t.Fatal(method, r.Error)
	}
	if err := json.Unmarshal(r.Result, target); err != nil {
		s.t.Fatal(method, err)
	}
}

func TestStatelessReplicasShareOnlyUpstreamTaskState(t *testing.T) {
	const id = "18446744073709551615"
	const uri = "rag://tasks/" + id
	var created, cancelled, completed atomic.Bool
	var lookups atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lookups.Add(1)
		token := r.Header.Get("Authorization")
		if token != "Bearer writer" && token != "Bearer reader" && token != "Bearer invalid" {
			t.Error("上游凭据透传失败")
		}
		var data any
		task := func(jobID uint64) map[string]any {
			status, raw, poll := "working", "pending", 2000
			if jobID == 512 && completed.Load() {
				status, raw, poll = "completed", "completed", 0
			}
			if jobID == math.MaxUint64 && cancelled.Load() {
				status, raw, poll = "cancelled", "canceled", 0
			}
			return map[string]any{"job_id": jobID, "task_id": strconv.FormatUint(jobID, 10), "status": status, "raw_status": raw, "poll_interval_ms": poll}
		}
		switch {
		case token == "Bearer invalid":
			w.WriteHeader(401)
		case r.URL.Path == "/v1/ingest-jobs/404":
			w.WriteHeader(404)
		case r.URL.Path == "/v1/ingest-jobs/403":
			w.WriteHeader(403)
		case r.Method == "GET" && r.URL.Path == "/v1/knowledge-bases":
			data = map[string]any{"total": 2}
		case r.Method == "GET" && r.URL.Path == "/v1/docs/"+id+"/outline":
			if r.URL.Query().Get("max_nodes") != "300" {
				t.Error(r.URL.RawQuery)
			}
			data = map[string]any{"document_id": uint64(math.MaxUint64), "node_count": 3}
		case r.Method == "GET" && r.URL.Path == "/v1/docs/"+id+"/chunks/window":
			if r.URL.RawQuery != "after=1&before=1&chunk_index=0&max_chars=8000" {
				t.Error(r.URL.RawQuery)
			}
			data = map[string]any{"document_id": uint64(math.MaxUint64), "total_chars": 12}
		case r.Method == "POST" && r.URL.Path == "/v1/knowledge-bases/1/ingest":
			created.Store(true)
			data = map[string]any{"job_id": uint64(math.MaxUint64), "task_id": id, "task_status": "working", "poll_interval_ms": 2000}
		case created.Load() && r.Method == "GET" && r.URL.Path == "/v1/ingest-jobs/"+id:
			data = task(math.MaxUint64)
		case r.Method == "GET" && r.URL.Path == "/v1/ingest-jobs/512":
			data = task(512)
		case created.Load() && r.Method == "POST" && r.URL.Path == "/v1/ingest-jobs/"+id+"/cancel":
			if token == "Bearer reader" {
				w.WriteHeader(403)
				break
			}
			if cancelled.Load() {
				w.WriteHeader(409)
				data = map[string]any{"error_code": "JOB_CANCEL_NOT_ALLOWED"}
				break
			}
			var body struct{ Reason string }
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Reason != "撤回" {
				t.Error("取消原因错误", err)
			}
			cancelled.Store(true)
			data = task(math.MaxUint64)
		default:
			t.Errorf("意外的上游调用 %s %s", r.Method, r.URL.Path)
		}
		if err := json.NewEncoder(w).Encode(map[string]any{"code": 0, "message": "fixture", "data": data}); err != nil {
			t.Error(err)
		}
	}))
	defer upstream.Close()
	rpc := taskRPC{t: t, client: &http.Client{Timeout: 5 * time.Second}}
	for range 2 {
		cfg := app.Config{Enabled: true, Transport: "http", Port: 8898, Endpoint: "/mcp", RAGBaseURL: upstream.URL, Timeout: time.Second, SessionTimeout: time.Minute, HTTPJSONResponse: true}
		srv, err := app.NewServerFromConfig(cfg)
		if err != nil {
			t.Fatal(err)
		}
		replica := httptest.NewServer(NewHTTPHandler(cfg, srv, nil))
		defer replica.Close()
		rpc.replicas = append(rpc.replicas, replica.URL)
	}
	var init sdk.InitializeResult
	rpc.success("initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]string{"name": "replica-test", "version": "1"}}, &init)
	if init.Capabilities.Resources == nil || init.ServerInfo.Version != "0.4.0" {
		t.Fatal(init)
	}
	var list sdk.ListToolsResult
	rpc.success("tools/list", map[string]any{}, &list)
	names := []string{}
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"get_document_outline", "ingest_note_or_url", "list_knowledge_bases", "manage_ingest_task", "read_chunk_context", "retrieve_knowledge"}) {
		t.Fatal(names)
	}
	var catalog sdk.ListResourcesResult
	rpc.success("resources/list", map[string]any{}, &catalog)
	if len(catalog.Resources) != 1 || catalog.Resources[0].URI != "rag://knowledge-bases" {
		t.Fatal(catalog)
	}
	var receipt struct {
		StructuredContent struct {
			TaskURI string `json:"task_uri"`
		}
	}
	rpc.success("tools/call", map[string]any{"name": "ingest_note_or_url", "arguments": map[string]any{"kb_id": 1, "title": "测试", "content": "正文"}}, &receipt)
	if receipt.StructuredContent.TaskURI != uri {
		t.Fatal(receipt)
	}
	read := func(address, field, want string) {
		t.Helper()
		var res sdk.ReadResourceResult
		rpc.success("resources/read", map[string]string{"uri": address}, &res)
		if len(res.Contents) != 1 || res.Contents[0].URI != address || res.Contents[0].MIMEType != "application/json" {
			t.Fatal(address, res)
		}
		var value map[string]json.RawMessage
		if err := json.Unmarshal([]byte(res.Contents[0].Text), &value); err != nil || string(value[field]) != want {
			t.Fatal(address, value, err)
		}
	}
	read(uri, "job_id", id)
	manage := func(jobID uint64, action, token, code, status string) {
		t.Helper()
		args := map[string]any{"action": action, "job_id": jobID}
		if action == "cancel" {
			args["reason"] = "撤回"
		}
		res := rpc.request("tools/call", map[string]any{"name": "manage_ingest_task", "arguments": args}, token)
		if res.Error != nil {
			t.Fatal(res.Error)
		}
		var tool struct {
			IsError           bool
			Content           []struct{ Type, URI, Text string }
			StructuredContent struct {
				Status, Code string
				Retryable    *bool
				Business     string `json:"error_code"`
			}
		}
		if err := json.Unmarshal(res.Result, &tool); err != nil {
			t.Fatal(err)
		}
		if code != "" {
			if !tool.IsError || tool.StructuredContent.Code != code || tool.StructuredContent.Retryable == nil || *tool.StructuredContent.Retryable {
				t.Fatal(tool)
			}
			if code == "conflict" && tool.StructuredContent.Business != "JOB_CANCEL_NOT_ALLOWED" {
				t.Fatal(tool)
			}
		} else if tool.IsError || tool.StructuredContent.Status != status || len(tool.Content) != 2 || tool.Content[0].Type != "text" || tool.Content[0].Text == "" || tool.Content[1].Type != "resource_link" || tool.Content[1].URI != "rag://tasks/"+strconv.FormatUint(jobID, 10) {
			t.Fatal(tool)
		}
	}
	manage(math.MaxUint64, "get", "reader", "", "working")
	manage(math.MaxUint64, "cancel", "reader", "forbidden", "")
	manage(math.MaxUint64, "cancel", "writer", "", "cancelled")
	manage(math.MaxUint64, "cancel", "writer", "conflict", "")
	// 第二个独立任务自然完成，连续查询读取上游最新快照。
	manage(512, "get", "writer", "", "working")
	completed.Store(true)
	manage(512, "get", "writer", "", "completed")
	var templates sdk.ListResourceTemplatesResult
	rpc.success("resources/templates/list", map[string]any{}, &templates)
	var patterns []string
	for _, v := range templates.ResourceTemplates {
		if v.MIMEType != "application/json" {
			t.Fatal(v)
		}
		patterns = append(patterns, v.URITemplate)
	}
	slices.Sort(patterns)
	if !slices.Equal(patterns, []string{"rag://docs/{doc_id}/chunks/{chunk_index}", "rag://docs/{doc_id}/outline", "rag://tasks/{job_id}"}) {
		t.Fatal(patterns)
	}
	read("rag://knowledge-bases", "total", "2")
	read("rag://docs/"+id+"/outline", "document_id", id)
	read("rag://docs/"+id+"/chunks/0", "total_chars", "12")
	before := lookups.Load()
	for _, bad := range []string{"rag://unknown", "rag://tasks/0", "rag://tasks/18446744073709551616", "rag://docs/a/outline", "rag://docs/1/chunks/-1", "rag://docs/1/chunks/9223372036854775808", "rag://docs/1/chunks/1?version=1"} {
		r := rpc.request("resources/read", map[string]string{"uri": bad}, "reader")
		if r.Error == nil || r.Error.Code != sdk.CodeResourceNotFound {
			t.Fatal(bad, r.Error)
		}
	}
	for _, args := range []map[string]any{
		{"job_id": 0, "action": "get"}, {"job_id": 1, "action": "retry"}, {"job_id": 1, "action": "get", "reason": "撤回"}, {"job_id": 1, "action": "cancel", "reason": strings.Repeat("长", 201)}, {"job_id": 1, "action": "get", "tenant_id": 7},
	} {
		var tool struct {
			IsError           bool
			StructuredContent struct{ Code string }
		}
		rpc.success("tools/call", map[string]any{"name": "manage_ingest_task", "arguments": args}, &tool)
		if !tool.IsError || tool.StructuredContent.Code != "invalid_request" {
			t.Fatal(tool)
		}
	}
	if lookups.Load() != before {
		t.Fatal("非法 URI 到达上游")
	}
	for _, tc := range []struct{ uri, token, want string }{{"rag://tasks/404", "reader", "Resource not found"}, {"rag://tasks/403", "reader", "forbidden"}, {uri, "invalid", "unauthorized"}} {
		r := rpc.request("resources/read", map[string]string{"uri": tc.uri}, tc.token)
		if r.Error == nil || !strings.Contains(r.Error.Message, tc.want) || (tc.want == "Resource not found" && r.Error.Code != sdk.CodeResourceNotFound) {
			t.Fatal(tc, r.Error)
		}
	}
	resp, err := rpc.client.Get(rpc.replicas[0] + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Fatal(err)
	}
	for _, labels := range []string{`error_code="none",resource="document_outline",status="success"`, `error_code="forbidden",resource="ingest_task_status",status="error"`} {
		if !strings.Contains(string(raw), "mcp_resource_read_duration_ms_count{"+labels+"}") {
			t.Fatal("资源指标缺失", labels)
		}
	}

}

func TestHTTPBodyLimitKnownAndChunked(t *testing.T) {
	for _, limit := range []int64{0, 1024} {
		cfg := app.Config{Endpoint: "/mcp", HTTPJSONResponse: true, HTTPMaxBodyBytes: limit}
		server := sdk.NewServer(&sdk.Implementation{Name: "test", Version: "1"}, nil)
		h := httptest.NewServer(NewHTTPHandler(cfg, server, nil))
		defer h.Close()
		maxBytes := limit
		if maxBytes == 0 {
			maxBytes = 1 << 20
		}
		for _, chunked := range []bool{false, true} {
			for _, extra := range []int64{0, 1} {
				payload := strings.NewReader(strings.Repeat(" ", int(maxBytes+extra)))
				var body io.Reader = payload
				if chunked {
					body = struct{ io.Reader }{payload}
				}
				req, err := http.NewRequestWithContext(t.Context(), "POST", h.URL+"/mcp", body)
				if err != nil {
					t.Fatal(err)
				}
				req.Header.Set("Authorization", "Bearer fixture")
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Accept", "application/json, text/event-stream")
				resp, err := h.Client().Do(req)
				if err != nil {
					t.Fatal(err)
				}
				data, err := io.ReadAll(resp.Body)
				if err != nil {
					t.Fatal(err)
				}
				if err := resp.Body.Close(); err != nil {
					t.Fatal(err)
				}
				if extra == 1 && (resp.StatusCode != 413 || resp.Header.Get("Content-Type") != "application/json" || !json.Valid(data)) {
					t.Fatal(chunked, resp.StatusCode, string(data))
				}
				if extra == 0 && resp.StatusCode == 413 {
					t.Fatalf("边界内请求被拒绝：%d", maxBytes)
				}
			}
		}
	}
}
