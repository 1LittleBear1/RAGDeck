package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	c "interview-agents/internal/mcp/client"
	"interview-agents/internal/mcp/handler"
	"interview-agents/internal/mcp/tools"
)

// 直接读取 JSON-RPC 响应，以 uint64 解码结构化载荷并传给下一次工具调用。
func TestProgressiveToolChain(t *testing.T) {
	const kbID uint64 = 18446744073709551615
	const docID uint64 = 9007199254740993
	var calls atomic.Int32
	var readOnly atomic.Bool
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer fixture" {
			t.Error("缺少认证头")
		}
		var data any
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/knowledge-bases":
			if r.URL.Query().Get("q") != "售后 & 退款" {
				t.Error("筛选参数错误")
			}
			data = map[string]any{"items": []any{map[string]any{"kb_id": kbID, "name": "售后"}}, "total": 1}
		case "POST /v1/retrieve":
			var in c.RetrieveRequest
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil || !slices.Equal(in.KBIDs, []uint64{kbID}) || in.StrategyProfile != "strict_policy" {
				t.Errorf("检索参数 %+v，错误 %v", in, err)
			}
			data = c.RetrieveResponse{RequestID: "r1", Items: []c.RetrieveItem{{Citation: c.Citation{KBID: kbID, DocumentID: docID, ChunkIndex: 2}}}}
		case fmt.Sprintf("GET /v1/docs/%d/outline", docID):
			if r.URL.Query().Get("max_nodes") != "2" {
				t.Error("目录节点上限缺失")
			}
			data = map[string]any{"document_id": docID, "kb_id": kbID, "version": 7, "node_count": 1, "returned_node_count": 1, "nodes": []any{map[string]any{"title": "附录"}}}
		case fmt.Sprintf("GET /v1/docs/%d/chunks/window", docID):
			q := r.URL.Query()
			if q.Get("chunk_index") != "2" || q.Get("version") != "7" || q.Get("before") != "0" || q.Has("after") {
				t.Error("窗口坐标错误", q)
			}
			data = map[string]any{"document_id": docID, "chunks": []any{map[string]any{"chunk_index": 2, "content": "例外条款"}}}
		case fmt.Sprintf("POST /v1/knowledge-bases/%d/ingest", kbID):
			var in map[string]string
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in["content"] != "测试正文" || len(in) != 2 {
				t.Error("写入请求字段错误", err)
			}
			if readOnly.Load() {
				w.WriteHeader(403)
				data = nil
			} else {
				data = map[string]any{"document_id": docID, "kb_id": kbID, "job_id": kbID, "source_type": "note", "status": "queued"}
			}
		default:
			t.Error("意外的路径", r.URL.Path)
			w.WriteHeader(404)
		}
		if err := json.NewEncoder(w).Encode(map[string]any{"code": 0, "message": "success", "data": data}); err != nil {
			t.Error(err)
		}
	}))
	defer upstream.Close()
	srv, err := NewServer(NewRetrieverFactoryFromConfig(Config{Transport: "stdio", RAGBaseURL: upstream.URL + "/", RAGAccessToken: "fixture", Timeout: time.Second}))
	if err != nil {
		t.Fatal(err)
	}
	wire, peer := net.Pipe()
	if err := wire.SetDeadline(time.Now().Add(15 * time.Second)); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Run(ctx, &sdk.IOTransport{Reader: peer, Writer: peer}) }()
	defer func() {
		if err := wire.Close(); err != nil {
			t.Error(err)
		}
		cancel()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("服务退出超时")
		}
	}()
	enc, dec := json.NewEncoder(wire), json.NewDecoder(wire)
	id := 0
	rpc := func(method string, params any, out any) {
		t.Helper()
		id++
		if err := enc.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}); err != nil {
			t.Fatal(err)
		}
		var resp struct {
			ID     int
			Result json.RawMessage
			Error  json.RawMessage
		}
		if err := dec.Decode(&resp); err != nil {
			t.Fatal(err)
		}
		if resp.ID != id || len(resp.Error) > 0 {
			t.Fatalf("%s 协议错误 %s", method, resp.Error)
		}
		if err := json.Unmarshal(resp.Result, out); err != nil {
			t.Fatal(err)
		}
	}
	var init sdk.InitializeResult
	rpc("initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]string{"name": "test", "version": "1"}}, &init)
	if init.ServerInfo.Version != "0.4.0" {
		t.Fatal(init.ServerInfo)
	}
	if err := enc.Encode(map[string]string{"jsonrpc": "2.0", "method": "notifications/initialized"}); err != nil {
		t.Fatal(err)
	}
	var list sdk.ListToolsResult
	rpc("tools/list", map[string]any{}, &list)
	var names []string
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
		schema, ok := tool.InputSchema.(map[string]any)
		if !ok || schema["additionalProperties"] != false || schema["type"] != "object" || schema["properties"] == nil || tool.Description == "" {
			t.Fatal(tool)
		}
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"get_document_outline", "ingest_note_or_url", "list_knowledge_bases", "manage_ingest_task", "read_chunk_context", "retrieve_knowledge"}) {
		t.Fatal(names)
	}
	call := func(name string, args any, out any, wantCode string) string {
		t.Helper()
		var res struct {
			IsError           bool
			StructuredContent json.RawMessage
			Content           []struct{ Type, Text, URI string }
		}
		rpc("tools/call", map[string]any{"name": name, "arguments": args}, &res)
		var wantURI string
		if wantCode == "" {
			switch name {
			case tools.RetrieveKnowledgeName:
				wantURI = fmt.Sprintf("rag://docs/%d/outline", docID)
			case tools.IngestNoteOrURLName:
				wantURI = fmt.Sprintf("rag://tasks/%d", kbID)
			}
		}
		size := 1
		if wantURI != "" {
			size = 2
		}
		if res.IsError != (wantCode != "") || len(res.Content) != size || res.Content[0].Type != "text" || res.Content[0].Text == "" {
			t.Fatalf("%s 意外的结果 %s", name, res.StructuredContent)
		}
		if wantURI != "" && (res.Content[1].Type != "resource_link" || res.Content[1].URI != wantURI) {
			t.Fatal(res.Content[1])
		}
		if wantCode != "" {
			var failure struct {
				Code      string
				Retryable *bool
			}
			if err := json.Unmarshal(res.StructuredContent, &failure); err != nil || failure.Code != wantCode || failure.Retryable == nil || *failure.Retryable {
				t.Fatalf("%s 错误映射 %s", name, res.StructuredContent)
			}
		} else if err := json.Unmarshal(res.StructuredContent, out); err != nil {
			t.Fatal(err)
		}
		return res.Content[0].Text
	}
	var catalog c.ListKnowledgeBasesResponse
	call(tools.ListKnowledgeBasesName, map[string]any{"query": "售后 & 退款"}, &catalog, "")
	if len(catalog.Items) != 1 || catalog.Items[0].KBID != kbID {
		t.Fatal(catalog)
	}
	var hits handler.RetrieveKnowledgeOutput
	call(tools.RetrieveKnowledgeName, map[string]any{"query": "退款", "kb_id": catalog.Items[0].KBID, "strategy_profile": "strict_policy"}, &hits, "")
	if len(hits.Items) != 1 || hits.Items[0].Citation.DocumentID != docID || !slices.Equal(hits.AccessibleKBIDs, []uint64{kbID}) {
		t.Fatal(hits)
	}
	cite := hits.Items[0].Citation
	var outline c.GetDocumentOutlineResponse
	call(tools.GetDocumentOutlineName, map[string]any{"document_id": cite.DocumentID, "max_nodes": 2}, &outline, "")
	var window c.ReadChunkContextResponse
	summary := call(tools.ReadChunkContextName, map[string]any{"document_id": outline.DocumentID, "chunk_index": cite.ChunkIndex, "version": outline.Version, "before": 0}, &window, "")
	if window.DocumentID != docID || len(window.Chunks) != 1 || !strings.Contains(summary, "例外条款") {
		t.Fatal(window)
	}
	args := map[string]any{"kb_id": kbID, "title": "笔记", "content": "测试正文"}
	var receipt c.IngestNoteOrURLResponse
	call(tools.IngestNoteOrURLName, args, &receipt, "")
	if receipt.JobID != kbID || receipt.Status != "queued" || receipt.TaskStatus != "working" || receipt.PollIntervalMs != 2000 || receipt.TaskID != "18446744073709551615" || receipt.TaskURI != "rag://tasks/18446744073709551615" {
		t.Fatal(receipt)
	}
	readOnly.Store(true)
	call(tools.IngestNoteOrURLName, args, nil, "forbidden")
	baseline := calls.Load()
	call(tools.ReadChunkContextName, map[string]any{"document_id": docID, "chunk_index": 0, "before": 4}, nil, "invalid_request")
	for _, args := range []map[string]any{
		{"kb_id": kbID, "title": "笔记", "content": strings.Repeat("中", 34134)},
		{"kb_id": kbID, "content": "正文", "url": "https://example.com"},
		{"kb_id": kbID, "content": strings.Repeat("a", 102401), "title": "笔记"},
		{"kb_id": kbID},
	} {
		call(tools.IngestNoteOrURLName, args, nil, "invalid_request")
	}
	if baseline != 6 || calls.Load() != baseline {
		t.Fatal("非法请求不应发送到上游", calls.Load())
	}
}
