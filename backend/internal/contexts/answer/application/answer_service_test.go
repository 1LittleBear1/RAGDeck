package application

import (
	"context"
	"errors"
	"io"
	"reflect"
	"testing"
)

type fakeAuthorizer struct {
	err   error
	calls int
	kbIDs []uint64
}

func (f *fakeAuthorizer) Authorize(_ context.Context, kbIDs []uint64) error {
	f.calls++
	f.kbIDs = append([]uint64(nil), kbIDs...)
	return f.err
}

type fakeRetriever struct {
	evidence Evidence
	err      error
	calls    int
	request  Request
}

func (f *fakeRetriever) Retrieve(_ context.Context, request Request) (Evidence, error) {
	f.calls++
	f.request = request
	return f.evidence, f.err
}

type streamStep struct {
	text string
	err  error
}

type fakeStreamReader struct {
	steps      []streamStep
	index      int
	closeErr   error
	closeCalls int
}

func (f *fakeStreamReader) Next() (string, error) {
	if f.index >= len(f.steps) {
		return "", io.EOF
	}
	step := f.steps[f.index]
	f.index++
	return step.text, step.err
}

func (f *fakeStreamReader) Close() error {
	f.closeCalls++
	return f.closeErr
}

type fakeGenerator struct {
	reader  StreamReader
	err     error
	calls   int
	request GenerationRequest
}

func (f *fakeGenerator) Stream(_ context.Context, request GenerationRequest) (StreamReader, error) {
	f.calls++
	f.request = request
	return f.reader, f.err
}

type sequenceIDGenerator struct {
	ids   []string
	index int
}

func (s *sequenceIDGenerator) NewID() string {
	if s.index >= len(s.ids) {
		return ""
	}
	id := s.ids[s.index]
	s.index++
	return id
}

type recordedEvent struct {
	kind      string
	requestID string
	messageID string
	text      string
	status    AnswerStatus
	errorCode ErrorCode
	retryable bool
	citations []Citation
}

type recordingSink struct {
	events []recordedEvent
}

func (s *recordingSink) Started(_ context.Context, event StartedEvent) error {
	s.events = append(s.events, recordedEvent{
		kind: "started", requestID: event.RequestID, messageID: event.MessageID,
	})
	return nil
}

func (s *recordingSink) Delta(_ context.Context, event DeltaEvent) error {
	s.events = append(s.events, recordedEvent{
		kind: "delta", requestID: event.RequestID, messageID: event.MessageID, text: event.Text,
	})
	return nil
}

func (s *recordingSink) Citations(_ context.Context, event CitationsEvent) error {
	s.events = append(s.events, recordedEvent{
		kind: "citations", requestID: event.RequestID, messageID: event.MessageID,
		citations: append([]Citation(nil), event.Citations...),
	})
	return nil
}

func (s *recordingSink) Completed(_ context.Context, event CompletedEvent) error {
	s.events = append(s.events, recordedEvent{
		kind: "completed", requestID: event.RequestID, messageID: event.MessageID,
		status: event.AnswerStatus,
	})
	return nil
}

func (s *recordingSink) Error(_ context.Context, event ErrorEvent) error {
	s.events = append(s.events, recordedEvent{
		kind: "error", requestID: event.RequestID, messageID: event.MessageID,
		errorCode: event.ErrorCode,
		retryable: event.Retryable,
	})
	return nil
}

func TestAnswerServiceGroundedEventOrder(t *testing.T) {
	authorizer := &fakeAuthorizer{}
	citations := []Citation{{
		KBID: 7, DocumentID: 11, ChunkID: "chunk-1", ChunkIndex: 2,
		FileName: "gmp.md", Content: "GMP 由 G、M、P 组成。",
	}}
	retriever := &fakeRetriever{evidence: Evidence{
		RequestID: "retrieve-request", Citations: citations,
	}}
	reader := &fakeStreamReader{steps: []streamStep{{text: "GMP "}, {text: "调度模型"}}}
	generator := &fakeGenerator{reader: reader}
	sink := &recordingSink{}
	service := NewAnswerService(
		authorizer,
		retriever,
		generator,
		&sequenceIDGenerator{ids: []string{"retrieve-request", "message-1"}},
	)

	err := service.Answer(context.Background(), Request{
		ConversationID: " conversation-1 ", Query: "  什么是 GMP？ ", KBIDs: []uint64{7, 7},
	}, sink)
	if err != nil {
		t.Fatalf("Answer() error = %v", err)
	}

	assertEventKinds(t, sink.events, "started", "delta", "delta", "citations", "completed")
	for _, event := range sink.events {
		if event.requestID != "retrieve-request" || event.messageID != "message-1" {
			t.Fatalf("事件标识不一致: %+v", event)
		}
	}
	if sink.events[1].text != "GMP " || sink.events[2].text != "调度模型" {
		t.Fatalf("delta 顺序不正确: %+v", sink.events)
	}
	if !reflect.DeepEqual(sink.events[3].citations, citations) {
		t.Fatalf("citations = %+v, want %+v", sink.events[3].citations, citations)
	}
	if sink.events[4].status != AnswerStatusGrounded {
		t.Fatalf("answer_status = %q", sink.events[4].status)
	}
	if authorizer.calls != 1 || !reflect.DeepEqual(authorizer.kbIDs, []uint64{7}) {
		t.Fatalf("授权调用 = %d, kb_ids = %v", authorizer.calls, authorizer.kbIDs)
	}
	if retriever.request.Query != "什么是 GMP？" || retriever.request.ConversationID != "conversation-1" || retriever.request.RequestID != "retrieve-request" {
		t.Fatalf("规范化请求 = %+v", retriever.request)
	}
	if generator.request.RequestID != "retrieve-request" || !reflect.DeepEqual(generator.request.Citations, citations) {
		t.Fatalf("生成请求 = %+v", generator.request)
	}
	if reader.closeCalls != 1 {
		t.Fatalf("Close() calls = %d, want 1", reader.closeCalls)
	}
}

func TestAnswerServiceInsufficientEvidenceSkipsGenerator(t *testing.T) {
	generator := &fakeGenerator{err: errors.New("不应调用")}
	sink := &recordingSink{}
	service := NewAnswerService(
		&fakeAuthorizer{},
		&fakeRetriever{evidence: Evidence{Insufficient: true}},
		generator,
		&sequenceIDGenerator{ids: []string{"request-1", "message-1"}},
	)

	err := service.Answer(context.Background(), Request{Query: "未知问题", KBIDs: []uint64{7}}, sink)
	if err != nil {
		t.Fatalf("Answer() error = %v", err)
	}

	assertEventKinds(t, sink.events, "started", "completed")
	if generator.calls != 0 {
		t.Fatalf("Generator calls = %d, want 0", generator.calls)
	}
	if sink.events[1].status != AnswerStatusInsufficientEvidence {
		t.Fatalf("answer_status = %q", sink.events[1].status)
	}
	if sink.events[0].requestID != "request-1" || sink.events[0].messageID != "message-1" {
		t.Fatalf("fallback 标识 = %+v", sink.events[0])
	}
}

func TestAnswerServiceForbiddenBeforeStream(t *testing.T) {
	authorizer := &fakeAuthorizer{err: NewAnswerError(ErrorCodeForbidden, "无权访问知识库", nil)}
	retriever := &fakeRetriever{}
	generator := &fakeGenerator{}
	sink := &recordingSink{}
	service := NewAnswerService(
		authorizer,
		retriever,
		generator,
		&sequenceIDGenerator{ids: []string{"request-1", "message-1"}},
	)

	err := service.Answer(context.Background(), Request{Query: "问题", KBIDs: []uint64{9}}, sink)
	if ErrorCodeOf(err) != ErrorCodeForbidden {
		t.Fatalf("error code = %q, want %q", ErrorCodeOf(err), ErrorCodeForbidden)
	}
	if len(sink.events) != 0 {
		t.Fatalf("授权失败不应发送事件: %+v", sink.events)
	}
	if retriever.calls != 0 || generator.calls != 0 {
		t.Fatalf("授权失败后仍调用下游: retriever=%d generator=%d", retriever.calls, generator.calls)
	}
}

func TestAnswerServiceRetrievalTimeoutBeforeStream(t *testing.T) {
	sink := &recordingSink{}
	service := NewAnswerService(
		&fakeAuthorizer{},
		&fakeRetriever{err: context.DeadlineExceeded},
		&fakeGenerator{},
		&sequenceIDGenerator{ids: []string{"request-1", "message-1"}},
	)

	err := service.Answer(context.Background(), Request{Query: "问题", KBIDs: []uint64{7}}, sink)
	if ErrorCodeOf(err) != ErrorCodeTimeout {
		t.Fatalf("error code = %q, want %q", ErrorCodeOf(err), ErrorCodeTimeout)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("错误链未保留 DeadlineExceeded: %v", err)
	}
	if RequestIDOf(err) != "request-1" {
		t.Fatalf("request id = %q, want request-1", RequestIDOf(err))
	}
	if len(sink.events) != 0 {
		t.Fatalf("检索超时不应发送事件: %+v", sink.events)
	}
}

func TestAnswerServiceMidStreamErrorHasNoCompleted(t *testing.T) {
	cause := errors.New("上游流中断")
	reader := &fakeStreamReader{steps: []streamStep{{text: "已生成正文"}, {err: cause}}}
	sink := &recordingSink{}
	service := NewAnswerService(
		&fakeAuthorizer{},
		&fakeRetriever{evidence: Evidence{RequestID: "request-1"}},
		&fakeGenerator{reader: reader},
		&sequenceIDGenerator{ids: []string{"request-1", "message-1"}},
	)

	err := service.Answer(context.Background(), Request{Query: "问题", KBIDs: []uint64{7}}, sink)
	if ErrorCodeOf(err) != ErrorCodeGenerationFailed {
		t.Fatalf("error code = %q, want %q", ErrorCodeOf(err), ErrorCodeGenerationFailed)
	}
	if !errors.Is(err, cause) {
		t.Fatalf("错误链未保留生成错误: %v", err)
	}
	assertEventKinds(t, sink.events, "started", "delta", "error")
	if sink.events[2].errorCode != ErrorCodeGenerationFailed {
		t.Fatalf("answer.error code = %q", sink.events[2].errorCode)
	}
	if sink.events[2].retryable {
		t.Fatal("generation_failed 不应标记为可重试")
	}
	if reader.closeCalls != 1 {
		t.Fatalf("Close() calls = %d, want 1", reader.closeCalls)
	}
}

func TestAnswerServiceMidStreamCancelMapsToTimeout(t *testing.T) {
	reader := &fakeStreamReader{steps: []streamStep{{text: "部分正文"}, {err: context.Canceled}}}
	sink := &recordingSink{}
	service := NewAnswerService(
		&fakeAuthorizer{},
		&fakeRetriever{evidence: Evidence{RequestID: "request-1"}},
		&fakeGenerator{reader: reader},
		&sequenceIDGenerator{ids: []string{"request-1", "message-1"}},
	)

	err := service.Answer(context.Background(), Request{Query: "问题", KBIDs: []uint64{7}}, sink)
	if ErrorCodeOf(err) != ErrorCodeTimeout {
		t.Fatalf("error code = %q, want %q", ErrorCodeOf(err), ErrorCodeTimeout)
	}
	assertEventKinds(t, sink.events, "started", "delta", "error")
	if sink.events[2].errorCode != ErrorCodeTimeout {
		t.Fatalf("answer.error code = %q", sink.events[2].errorCode)
	}
	if !sink.events[2].retryable {
		t.Fatal("timeout 应标记为可重试")
	}
}

func TestAnswerServiceInvalidRequestHasNoSideEffects(t *testing.T) {
	authorizer := &fakeAuthorizer{}
	retriever := &fakeRetriever{}
	generator := &fakeGenerator{}
	sink := &recordingSink{}
	service := NewAnswerService(
		authorizer,
		retriever,
		generator,
		&sequenceIDGenerator{ids: []string{"request-1", "message-1"}},
	)

	err := service.Answer(context.Background(), Request{Query: " ", KBIDs: []uint64{7}}, sink)
	if ErrorCodeOf(err) != ErrorCodeInvalidRequest {
		t.Fatalf("error code = %q, want %q", ErrorCodeOf(err), ErrorCodeInvalidRequest)
	}
	if authorizer.calls != 0 || retriever.calls != 0 || generator.calls != 0 || len(sink.events) != 0 {
		t.Fatalf("非法请求产生了副作用")
	}
}

func TestAnswerServiceRejectsRequestLimitsBeforeDependencies(t *testing.T) {
	tests := []struct {
		name    string
		request Request
	}{
		{
			name:    "conversation_id 过长",
			request: Request{ConversationID: string(make([]rune, maxConversationIDLength+1)), Query: "问题", KBIDs: []uint64{1}},
		},
		{
			name:    "query 过长",
			request: Request{Query: string(make([]rune, maxQueryLength+1)), KBIDs: []uint64{1}},
		},
		{
			name:    "去重后知识库过多",
			request: Request{Query: "问题", KBIDs: []uint64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 1}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			authorizer := &fakeAuthorizer{}
			retriever := &fakeRetriever{}
			generator := &fakeGenerator{}
			sink := &recordingSink{}
			service := NewAnswerService(
				authorizer,
				retriever,
				generator,
				&sequenceIDGenerator{ids: []string{"request-1", "message-1"}},
			)

			err := service.Answer(context.Background(), tt.request, sink)
			if ErrorCodeOf(err) != ErrorCodeInvalidRequest {
				t.Fatalf("error code = %q, want %q", ErrorCodeOf(err), ErrorCodeInvalidRequest)
			}
			if authorizer.calls != 0 || retriever.calls != 0 || generator.calls != 0 || len(sink.events) != 0 {
				t.Fatal("超限请求产生了副作用")
			}
		})
	}
}

func TestAnswerServiceRejectsRetrieverRequestIDMismatchBeforeStream(t *testing.T) {
	retriever := &fakeRetriever{evidence: Evidence{RequestID: "changed-request"}}
	generator := &fakeGenerator{}
	sink := &recordingSink{}
	service := NewAnswerService(
		&fakeAuthorizer{},
		retriever,
		generator,
		&sequenceIDGenerator{ids: []string{"owned-request", "message-1"}},
	)

	err := service.Answer(context.Background(), Request{Query: "问题", KBIDs: []uint64{7}}, sink)
	if ErrorCodeOf(err) != ErrorCodeServiceUnavailable {
		t.Fatalf("error code = %q, want %q", ErrorCodeOf(err), ErrorCodeServiceUnavailable)
	}
	if retriever.request.RequestID != "owned-request" {
		t.Fatalf("retriever request_id = %q", retriever.request.RequestID)
	}
	if generator.calls != 0 || len(sink.events) != 0 {
		t.Fatal("request_id 不一致时不应开始流")
	}
}

func assertEventKinds(t *testing.T, events []recordedEvent, want ...string) {
	t.Helper()
	got := make([]string, len(events))
	for index, event := range events {
		got[index] = event.kind
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("事件顺序 = %v, want %v", got, want)
	}
}

func TestAnswerPassesCompiledSearchPolicyToRetriever(t *testing.T) {
	retriever := &fakeRetriever{evidence: Evidence{Insufficient: true}}
	service := NewAnswerService(&fakeAuthorizer{}, retriever, nil, &sequenceIDGenerator{ids: []string{"request", "message"}})
	sink := &recordingSink{}
	err := service.Answer(context.Background(), Request{Query: "refund", KBIDs: []uint64{2}, StrategyProfile: " STRICT_POLICY ", MetadataFilter: map[string]any{"language": "zh"}}, sink)
	if err != nil {
		t.Fatal(err)
	}
	req := retriever.request
	if req.Profile.Name != "strict_policy" || req.Profile.DefaultTopK != 4 || !req.CompiledFilter.Applied || req.CompiledFilter.Digest == "" {
		t.Fatal(req)
	}
	if len(sink.events) != 2 || sink.events[1].status != AnswerStatusInsufficientEvidence {
		t.Fatal(sink.events)
	}
}
