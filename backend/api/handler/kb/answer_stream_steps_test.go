package kb

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/common/test/mock"
	a "interview-agents/internal/contexts/answer/application"
	d "interview-agents/internal/contexts/answer/domain"
	r "interview-agents/internal/contexts/retrieval/domain"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
)

type streamFixture struct{ ids, reads int }

func (f *streamFixture) NewID() string                           { f.ids++; return fmt.Sprint(f.ids) }
func (*streamFixture) Authorize(context.Context, []uint64) error { return nil }
func (*streamFixture) Retrieve(ctx context.Context, req a.Request) (a.Evidence, error) {
	for _, phase := range []string{"route", "initial"} {
		req.StepObserver(r.AgenticStepTrace{Phase: phase, Action: "SELECT secret", SubQueries: []string{"未公开文档"}, Reason: "系统提示全文", DegradeReason: "原始切片"})
	}
	return a.Evidence{}, nil
}
func (f *streamFixture) Stream(context.Context, a.GenerationRequest) (a.StreamReader, error) {
	return f, nil
}
func (f *streamFixture) Next() (string, error) {
	f.reads++
	if f.reads == 1 {
		return "回答", nil
	}
	return "", io.EOF
}
func (*streamFixture) Close() error        { return nil }
func (*streamFixture) Usage() d.TokenUsage { return d.TokenUsage{PromptTokens: 10, CachedTokens: 5} }

func TestStepStreamWireContract(t *testing.T) {
	f := &streamFixture{}
	installAnswerUseCase(t, a.NewAnswerService(f, f, f, f))
	res := performAnswerRequest(t, newAnswerTestServer(), map[string]any{"query": "问题", "kb_ids": []uint64{3}})
	body := string(res.Body())
	var names []string
	seq := 0
	for _, line := range strings.Split(body, "\n") {
		if event, ok := strings.CutPrefix(line, "event: "); ok {
			names = append(names, event)
		}
		if data, ok := strings.CutPrefix(line, "data: "); ok {
			seq++
			var event struct {
				Seq   int
				Usage d.TokenUsage
			}
			if err := json.Unmarshal([]byte(data), &event); err != nil {
				t.Fatal(err)
			}
			if event.Seq != seq {
				t.Fatal(event, seq)
			}
			if names[len(names)-1] == "answer.completed" && event.Usage.CachedTokens != 5 {
				t.Fatal(event)
			}
		}
	}
	if seq != 8 || !slices.Equal(names, []string{"answer.started", "meta", "step", "tool_start", "tool_result", "answer.delta", "answer.citations", "answer.completed"}) {
		t.Fatal(body)
	}
	for _, bad := range []string{"SELECT", "未公开文档", "系统提示全文", "原始切片"} {
		if strings.Contains(body, bad) {
			t.Fatal(body)
		}
	}
}

type heartbeatWriter struct {
	bytes.Buffer
	ping chan struct{}
	fail bool
}

func (w *heartbeatWriter) Write(p []byte) (int, error) {
	if string(p) == ": ping\n\n" {
		select {
		case w.ping <- struct{}{}:
		default:
		}
		if w.fail {
			return 0, errors.New("连接已关闭")
		}
	}
	return w.Buffer.Write(p)
}
func (*heartbeatWriter) Flush() error    { return nil }
func (*heartbeatWriter) Finalize() error { return nil }
func TestHeartbeatShutdown(t *testing.T) {
	for i := 0; i < 10; i++ {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			c := app.NewContext(0)
			c.SetConn(mock.NewConn(""))
			w := &heartbeatWriter{ping: make(chan struct{}, 1), fail: i%3 == 2}
			c.Response.HijackWriter(w)
			sink := newAnswerSSESink(c)
			sink.cancel = cancel
			sink.interval = 20 * time.Millisecond
			if err := sink.Started(ctx, a.StartedEvent{MessageID: "m"}); err != nil {
				t.Fatal(err)
			}
			select {
			case <-w.ping:
			case <-time.After(time.Second):
				t.Fatal("无心跳")
			}
			if i%3 == 1 {
				cancel()
			}
			if w.fail {
				select {
				case <-ctx.Done():
				case <-time.After(time.Second):
					t.Fatal("心跳失败未触发取消")
				}
			}
			if i%3 != 0 {
				select {
				case <-sink.heartbeatDone:
				case <-time.After(time.Second):
					t.Fatal("心跳未随请求退出")
				}
			}
			if err := sink.Close(); err != nil {
				t.Fatal(err)
			}
			select {
			case <-sink.heartbeatDone:
			default:
				t.Fatal("流结束后心跳仍运行")
			}
			if !w.fail && !strings.Contains(w.String(), ": ping\n\n") {
				t.Fatal(w.String())
			}
		})
	}
}

func TestAnswerStreamLegacyProfileNames(t *testing.T) {
	for _, tc := range []struct{ alias, name string }{{"deep", "deep_study"}, {"strict", "strict_policy"}} {
		installAnswerUseCase(t, answerUseCaseFunc(func(ctx context.Context, req a.Request, s a.Sink) error {
			if req.StrategyProfile != tc.name {
				t.Fatal(req.StrategyProfile)
			}
			return s.Started(ctx, a.StartedEvent{MessageID: "m"})
		}))
		res := performAnswerRequest(t, newAnswerTestServer(), map[string]any{"query": "问题", "kb_ids": []uint64{3}, "strategy_profile": tc.alias})
		if res.StatusCode() != 200 {
			t.Fatal(res.StatusCode())
		}
	}
}
