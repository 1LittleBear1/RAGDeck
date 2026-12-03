package kb

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	authpkg "interview-agents/internal/auth"
	answerapp "interview-agents/internal/contexts/answer/application"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/cloudwego/hertz/pkg/protocol"
)

type answerUseCaseFunc func(context.Context, answerapp.Request, answerapp.Sink) error

func (f answerUseCaseFunc) Answer(ctx context.Context, req answerapp.Request, sink answerapp.Sink) error {
	return f(ctx, req, sink)
}

func TestAnswerStreamModeContract(t *testing.T) {
	calls := 0
	installAnswerUseCase(t, answerUseCaseFunc(func(ctx context.Context, r answerapp.Request, s answerapp.Sink) error {
		calls++
		if r.RetrievalMode != "agentic" {
			t.Fatal(r.RetrievalMode)
		}
		return s.Started(ctx, answerapp.StartedEvent{MessageID: "m"})
	}))
	for _, mode := range []string{"agentic", "bad"} {
		res := performAnswerRequest(t, newAnswerTestServer(), map[string]any{"query": "问题", "kb_ids": []uint64{1}, "retrieval_mode": mode})
		if mode == "bad" {
			if res.StatusCode() != 400 {
				t.Fatal(res.StatusCode())
			}
			assertAnswerJSONError(t, res.Body(), "invalid_request", "")
		} else if res.StatusCode() != 200 {
			t.Fatal(res.StatusCode())
		}
	}
	if calls != 1 {
		t.Fatal(calls)
	}
}
func TestAnswerStreamGroundedContract(t *testing.T) {
	installAnswerUseCase(t, answerUseCaseFunc(func(ctx context.Context, req answerapp.Request, sink answerapp.Sink) error {
		if req.Query != "什么是 GMP？" || len(req.KBIDs) != 1 || req.KBIDs[0] != 7 {
			t.Fatalf("unexpected request: %+v", req)
		}
		if err := sink.Started(ctx, answerapp.StartedEvent{RequestID: "req-1", MessageID: "msg-1"}); err != nil {
			return err
		}
		if err := sink.Delta(ctx, answerapp.DeltaEvent{RequestID: "req-1", MessageID: "msg-1", Text: "GMP 是"}); err != nil {
			return err
		}
		if err := sink.Citations(ctx, answerapp.CitationsEvent{
			RequestID: "req-1",
			MessageID: "msg-1",
			Citations: []answerapp.Citation{{
				KBID: 7, DocumentID: 11, ChunkID: "chunk-1", ChunkIndex: 2, FileName: "go.md", Content: "证据",
			}},
		}); err != nil {
			return err
		}
		return sink.Completed(ctx, answerapp.CompletedEvent{
			RequestID: "req-1", MessageID: "msg-1", AnswerStatus: answerapp.AnswerStatusGrounded,
		})
	}))

	resp := performAnswerRequest(t, newAnswerTestServer(), map[string]any{
		"query":  "什么是 GMP？",
		"kb_ids": []uint64{7},
	})
	if resp.StatusCode() != 200 {
		t.Fatalf("status = %d body=%s", resp.StatusCode(), resp.Body())
	}
	if contentType := string(resp.Header.ContentType()); !strings.HasPrefix(contentType, "text/event-stream") {
		t.Fatalf("content-type = %q", contentType)
	}
	if got := string(resp.Header.Peek("Cache-Control")); got != "no-cache" {
		t.Fatalf("cache-control = %q", got)
	}
	if got := string(resp.Header.Peek("X-Accel-Buffering")); got != "no" {
		t.Fatalf("x-accel-buffering = %q", got)
	}

	body := string(resp.Body())
	assertSSEEventOrder(t, body, "answer.started", "answer.delta", "answer.citations", "answer.completed")
	for _, expected := range []string{`"request_id":"req-1"`, `"message_id":"msg-1"`, `"answer_status":"grounded"`, `"chunk_id":"chunk-1"`} {
		if !strings.Contains(body, expected) {
			t.Fatalf("SSE body missing %s: %s", expected, body)
		}
	}
}

func TestAnswerStreamInsufficientEvidenceContract(t *testing.T) {
	installAnswerUseCase(t, answerUseCaseFunc(func(ctx context.Context, _ answerapp.Request, sink answerapp.Sink) error {
		if err := sink.Started(ctx, answerapp.StartedEvent{RequestID: "req-empty", MessageID: "msg-empty"}); err != nil {
			return err
		}
		return sink.Completed(ctx, answerapp.CompletedEvent{
			RequestID: "req-empty", MessageID: "msg-empty", AnswerStatus: answerapp.AnswerStatusInsufficientEvidence,
		})
	}))

	resp := performAnswerRequest(t, newAnswerTestServer(), map[string]any{"query": "未知问题", "kb_ids": []uint64{7}})
	body := string(resp.Body())
	assertSSEEventOrder(t, body, "answer.started", "answer.completed")
	if strings.Contains(body, "answer.delta") || strings.Contains(body, "answer.citations") {
		t.Fatalf("证据不足不应包含正文或引用事件: %s", body)
	}
	if !strings.Contains(body, `"answer_status":"insufficient_evidence"`) {
		t.Fatalf("missing insufficient status: %s", body)
	}
}

func TestAnswerStreamForbiddenBeforeSSE(t *testing.T) {
	installAnswerUseCase(t, answerUseCaseFunc(func(context.Context, answerapp.Request, answerapp.Sink) error {
		return answerapp.NewAnswerError(answerapp.ErrorCodeForbidden, "没有该知识库的读取权限", nil)
	}))

	resp := performAnswerRequest(t, newAnswerTestServer(), map[string]any{"query": "问题", "kb_ids": []uint64{99}})
	if resp.StatusCode() != 403 {
		t.Fatalf("status = %d body=%s", resp.StatusCode(), resp.Body())
	}
	if strings.Contains(string(resp.Body()), "answer.started") {
		t.Fatalf("forbidden 不应建立 SSE: %s", resp.Body())
	}
	assertAnswerJSONError(t, resp.Body(), "forbidden", "")
}

func TestAnswerStreamTimeoutBeforeSSEIncludesRequestID(t *testing.T) {
	installAnswerUseCase(t, answerUseCaseFunc(func(context.Context, answerapp.Request, answerapp.Sink) error {
		return &answerapp.AnswerError{
			Code: answerapp.ErrorCodeTimeout, Message: "证据检索超时", RequestID: "req-timeout", Cause: context.DeadlineExceeded,
		}
	}))

	resp := performAnswerRequest(t, newAnswerTestServer(), map[string]any{"query": "问题", "kb_ids": []uint64{7}})
	if resp.StatusCode() != 504 {
		t.Fatalf("status = %d body=%s", resp.StatusCode(), resp.Body())
	}
	assertAnswerJSONError(t, resp.Body(), "timeout", "req-timeout")
}

func TestAnswerStreamMidStreamErrorHasNoCompleted(t *testing.T) {
	installAnswerUseCase(t, answerUseCaseFunc(func(ctx context.Context, _ answerapp.Request, sink answerapp.Sink) error {
		if err := sink.Started(ctx, answerapp.StartedEvent{RequestID: "req-error", MessageID: "msg-error"}); err != nil {
			return err
		}
		if err := sink.Delta(ctx, answerapp.DeltaEvent{RequestID: "req-error", MessageID: "msg-error", Text: "半截"}); err != nil {
			return err
		}
		if err := sink.Error(ctx, answerapp.ErrorEvent{
			RequestID: "req-error", MessageID: "msg-error", ErrorCode: answerapp.ErrorCodeGenerationFailed, Message: "回答生成失败",
		}); err != nil {
			return err
		}
		return answerapp.NewAnswerError(answerapp.ErrorCodeGenerationFailed, "回答生成失败", errors.New("upstream closed"))
	}))

	resp := performAnswerRequest(t, newAnswerTestServer(), map[string]any{"query": "问题", "kb_ids": []uint64{7}})
	body := string(resp.Body())
	assertSSEEventOrder(t, body, "answer.started", "answer.delta", "answer.error")
	if strings.Contains(body, "answer.completed") {
		t.Fatalf("mid-stream error 不应 completed: %s", body)
	}
}

func TestAnswerStreamRequiresIdentity(t *testing.T) {
	installAnswerUseCase(t, answerUseCaseFunc(func(context.Context, answerapp.Request, answerapp.Sink) error {
		t.Fatal("未认证请求不应调用 use case")
		return nil
	}))
	h := server.Default()
	h.POST("/api/admin/kb/answers/stream", AnswerStream)

	resp := performAnswerRequest(t, h, map[string]any{"query": "问题", "kb_ids": []uint64{7}})
	if resp.StatusCode() != 401 {
		t.Fatalf("status = %d body=%s", resp.StatusCode(), resp.Body())
	}
	assertAnswerJSONError(t, resp.Body(), "unauthorized", "")
}

func installAnswerUseCase(t *testing.T, useCase answerUseCase) {
	t.Helper()
	previous := answerUseCaseInstance
	previousAllowDevBypass := answerAllowDevBypass
	InitAnswerHandler(useCase, false)
	t.Cleanup(func() { InitAnswerHandler(previous, previousAllowDevBypass) })
}

func newAnswerTestServer() *server.Hertz {
	h := server.Default()
	h.Use(func(ctx context.Context, c *app.RequestContext) {
		identity := &authpkg.Identity{AuthType: authpkg.AuthTypeJWT, TenantID: 3, UserID: 7, Role: "owner"}
		c.Next(authpkg.WithIdentity(ctx, identity))
	})
	h.POST("/api/admin/kb/answers/stream", AnswerStream)
	return h
}

func performAnswerRequest(t *testing.T, h *server.Hertz, payload any) *protocol.Response {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	return ut.PerformRequest(
		h.Engine,
		"POST",
		"/api/admin/kb/answers/stream",
		&ut.Body{Body: bytes.NewReader(body), Len: len(body)},
		ut.Header{Key: "Content-Type", Value: "application/json"},
	).Result()
}

func assertSSEEventOrder(t *testing.T, body string, events ...string) {
	t.Helper()
	last := -1
	for _, event := range events {
		index := strings.Index(body, "event: "+event)
		if index < 0 {
			t.Fatalf("missing event %s: %s", event, body)
		}
		if index <= last {
			t.Fatalf("event order invalid at %s: %s", event, body)
		}
		last = index
	}
}

func assertAnswerJSONError(t *testing.T, body []byte, errorCode string, requestID string) {
	t.Helper()
	var payload struct {
		Data struct {
			ErrorCode string `json:"error_code"`
			RequestID string `json:"request_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode JSON error: %v body=%s", err, body)
	}
	if payload.Data.ErrorCode != errorCode || payload.Data.RequestID != requestID {
		t.Fatalf("error payload = %+v, want code=%s request_id=%s", payload.Data, errorCode, requestID)
	}
}

func TestAnswerRejectsInvalidSearchPolicyBeforeSSE(t *testing.T) {
	installAnswerUseCase(t, answerapp.NewAnswerService(nil, nil, nil, nil))
	h := newAnswerTestServer()
	for _, payload := range []map[string]any{
		{"query": "q", "kb_ids": []int{7}, "strategy_profile": "fast"},
		{"query": "q", "kb_ids": []int{7}, "metadata_filter": map[string]any{"tenant_id": 3}},
	} {
		resp := performAnswerRequest(t, h, payload)
		if resp.StatusCode() != 400 || strings.Contains(string(resp.Header.ContentType()), "event-stream") || strings.Contains(string(resp.Body()), "answer.started") {
			t.Fatalf("status=%d body=%s", resp.StatusCode(), resp.Body())
		}
		assertAnswerJSONError(t, resp.Body(), "invalid_request", "")
	}
}

func TestKBRetrieveRejectsInvalidPolicy(t *testing.T) {
	h := newAnswerTestServer()
	for _, path := range []string{"/api/kb/retrieve", "/api/admin/kb/retrieve"} {
		h.POST(path, Retrieve)
		for _, body := range []string{`{"query":"q","strategy_profile":"fast"}`, `{"query":"q","metadata_filter":{"kb_scope":"global"}}`} {
			resp := ut.PerformRequest(h.Engine, "POST", path, &ut.Body{Body: strings.NewReader(body), Len: len(body)}, ut.Header{Key: "Content-Type", Value: "application/json"}).Result()
			if resp.StatusCode() != 400 || !(strings.Contains(string(resp.Body()), "strict_policy") || strings.Contains(string(resp.Body()), "kb_scope")) {
				t.Fatal(path, resp.StatusCode(), string(resp.Body()))
			}
		}
	}
}
