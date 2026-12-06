package application

import (
	"context"
	"errors"
	authpkg "interview-agents/internal/auth"
	d "interview-agents/internal/contexts/answer/domain"
	r "interview-agents/internal/contexts/retrieval/domain"
	"reflect"
	"strings"
	"testing"
	"time"
)

type captureTrajectory struct {
	TrajectoryRepository
	t     *testing.T
	items []d.AnswerTrajectory
	fail  bool
}

func (c *captureTrajectory) Save(ctx context.Context, item d.AnswerTrajectory) error {
	deadline, ok := ctx.Deadline()
	if !ok || ctx.Err() != nil || time.Until(deadline) > time.Second || authpkg.GetIdentity(ctx) == nil {
		c.t.Error("落盘上下文无效")
	}
	c.items = append(c.items, item)
	if c.fail {
		return errors.New("写入失败")
	}
	return nil
}

type usageStream struct{ fakeStreamReader }

func (*usageStream) Usage() d.TokenUsage        { return d.TokenUsage{PromptTokens: 10, CachedTokens: 4} }
func (*usageStream) StaticPrefixEstTokens() int { return 7 }

type liveSteps struct {
	recordingSink
	complete CompletedEvent
	cancel   context.CancelFunc
}

func (s *liveSteps) Meta(_ context.Context, e MetaEvent) error {
	s.events = append(s.events, recordedEvent{kind: "meta"})
	return nil
}
func (s *liveSteps) Step(_ context.Context, e StepEvent) error {
	s.events = append(s.events, recordedEvent{kind: "step", text: e.Summary})
	return nil
}
func (s *liveSteps) ToolStart(_ context.Context, e ToolStartEvent) error {
	s.events = append(s.events, recordedEvent{kind: "tool_start", text: e.Summary})
	return nil
}
func (s *liveSteps) ToolResult(_ context.Context, e ToolResultEvent) error {
	s.events = append(s.events, recordedEvent{kind: "tool_result", text: e.Summary})
	return nil
}
func (s *liveSteps) Completed(ctx context.Context, e CompletedEvent) error {
	s.complete = e
	return s.recordingSink.Completed(ctx, e)
}
func (s *liveSteps) Delta(ctx context.Context, e DeltaEvent) error {
	if s.cancel != nil {
		s.cancel()
	}
	return s.recordingSink.Delta(ctx, e)
}

type observedRetrieval struct {
	sink         *liveSteps
	t            *testing.T
	insufficient bool
	timeout      bool
}

func (rtr observedRetrieval) Retrieve(ctx context.Context, request Request) (Evidence, error) {
	assertEventKinds(rtr.t, rtr.sink.events, "started", "meta")
	for _, phase := range []string{"route", "initial"} {
		request.StepObserver(r.AgenticStepTrace{Phase: phase, Action: "内部过滤表达式", Reason: "原始切片全文", SubQueries: []string{"隐藏文档名"}})
	}
	if rtr.timeout {
		return Evidence{}, context.DeadlineExceeded
	}
	return Evidence{Insufficient: rtr.insufficient, AgenticMetrics: r.AgenticMetrics{EffectiveMode: "fast", StopReason: "fast_single_round"}, Citations: []Citation{{KBID: 1, DocumentID: 2, ChunkID: "c", Content: "原始切片全文"}}}, nil
}
func TestAnswerTrajectoryTerminals(t *testing.T) {
	for _, reason := range []string{"completed", "insufficient_evidence", "error", "client_canceled", "timeout", "fail_open"} {
		t.Run(reason, func(t *testing.T) {
			ctx, cancel := context.WithCancel(authpkg.WithIdentity(context.Background(), &authpkg.Identity{TenantID: 8, UserID: 9}))
			defer cancel()
			repo := &captureTrajectory{t: t, fail: reason == "fail_open"}
			sink := &liveSteps{}
			gen := &fakeGenerator{reader: &usageStream{fakeStreamReader{steps: []streamStep{{text: "答"}}}}}
			if reason == "client_canceled" {
				sink.cancel = cancel
			}
			if reason == "error" {
				gen.err = errors.New("生成器初始化失败")
			}
			service := NewAnswerService(&fakeAuthorizer{}, observedRetrieval{sink, t, reason == "insufficient_evidence", reason == "timeout"}, gen, &sequenceIDGenerator{ids: []string{"req", "msg"}}, StreamOptions{Repository: repo, Enabled: true, PersistTimeout: 500 * time.Millisecond, MaxBytes: 4096})
			err := service.Answer(ctx, Request{KBIDs: []uint64{1}, Query: "联系 test@example.org"}, sink)
			if len(repo.items) != 1 {
				t.Fatal(repo.items)
			}
			item := repo.items[0]
			want := reason
			if reason == "fail_open" {
				want = "completed"
			}
			if item.FinishReason != want || item.TenantID != 8 || item.UserID != 9 || item.RequestID != "req" || strings.Contains(item.QueryPreview, "@") {
				t.Fatal(item)
			}
			for _, leak := range []string{"原始切片全文", "内部过滤表达式", "隐藏文档名"} {
				if strings.Contains(string(item.Steps)+string(item.Citations), leak) {
					t.Fatal(item)
				}
			}
			expected := []string{"started", "meta", "step", "tool_start", "tool_result"}
			switch want {
			case "completed":
				expected = append(expected, "delta", "citations", "completed")
				if err != nil || sink.complete.Usage == nil || sink.complete.Usage.CachedTokens != 4 || sink.complete.StaticPrefixEstTokens != 7 || item.CacheHitRatio != 0.4 {
					t.Fatal(sink.complete, item, err)
				}
			case "client_canceled":
				expected = append(expected, "delta")
				if !errors.Is(err, context.Canceled) || item.Usage.CachedTokens != 4 {
					t.Fatal(item, err)
				}
			case "insufficient_evidence":
				expected = append(expected, "completed")
				if err != nil || item.Usage.CachedTokens != 0 {
					t.Fatal(item, err)
				}
			default:
				expected = append(expected, "error")
				if err == nil || item.ErrorCode == "" || item.Usage.CachedTokens != 0 {
					t.Fatal(item, err)
				}
			}
			var kinds []string
			for _, e := range sink.events {
				kinds = append(kinds, e.kind)
			}
			if !reflect.DeepEqual(kinds, expected) {
				t.Fatal(kinds)
			}
		})
	}
}
