package infrastructure

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	a "interview-agents/internal/contexts/modelgateway/application"
	d "interview-agents/internal/contexts/modelgateway/domain"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type fixedRoute struct{ plan d.RoutePlan }

func (r fixedRoute) Resolve(context.Context, a.Scope, d.Capability) (d.RoutePlan, error) {
	return r.plan, nil
}

type memoryLedger struct{ records []a.UsageRecord }

func (m *memoryLedger) WriteBatch(_ context.Context, rows []a.UsageRecord) error {
	m.records = append(m.records, rows...)
	return nil
}

type fixture struct {
	g               *a.ModelGateway
	ledger          *memoryLedger
	primary, backup atomic.Int32
	plan            d.RoutePlan
}
type serve func(http.ResponseWriter, *http.Request)

func setup(t *testing.T, p, f serve, adjust func(*d.RoutePlan)) *fixture {
	t.Helper()
	s := &fixture{ledger: &memoryLedger{}}
	node := func(h serve, n *atomic.Int32, model string) d.Endpoint {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { n.Add(1); h(w, r) }))
		t.Cleanup(server.Close)
		return d.Endpoint{Provider: model, BaseURL: server.URL, ModelID: model, APIKey: "private-fixture-value"}
	}
	backup := node(f, &s.backup, "backup")
	policy := d.DefaultPolicy(d.CapabilityChat)
	policy.BaseRetryBackoff = time.Microsecond
	s.plan = d.RoutePlan{Primary: node(p, &s.primary, "primary"), Fallback: &backup, TimeoutPolicy: policy}
	if adjust != nil {
		adjust(&s.plan)
	}
	s.g = a.NewGateway(fixedRoute{s.plan}, OpenAITransport{}, nil, a.NewAsyncUsageRecorder(s.ledger, 64, 20, time.Hour, time.Second))
	t.Cleanup(func() {
		if err := s.g.Close(context.Background()); err != nil {
			t.Error(err)
		}
	})
	return s
}
func (s *fixture) record(t *testing.T) a.UsageRecord {
	t.Helper()
	if err := s.g.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(s.ledger.records) != 1 {
		t.Fatalf("记账次数 %d", len(s.ledger.records))
	}
	return s.ledger.records[0]
}
func write(t *testing.T, w http.ResponseWriter, text string) {
	t.Helper()
	if _, err := io.WriteString(w, text); err != nil {
		t.Error(err)
	}
}
func complete(t *testing.T) serve {
	return func(w http.ResponseWriter, r *http.Request) {
		write(t, w, "data: {\"choices\":[{\"delta\":{\"content\":\"备用回答\"}}]}\n\ndata: {\"usage\":{\"prompt_tokens\":12,\"prompt_cache_hit_tokens\":4,\"completion_tokens\":3}}\n\ndata: [DONE]\n\n")
	}
}
func noBackup(t *testing.T) serve {
	return func(w http.ResponseWriter, r *http.Request) { t.Error("意外调用备用节点"); w.WriteHeader(500) }
}
func readStream(t *testing.T, s a.ChatStream) string {
	t.Helper()
	var out strings.Builder
	for {
		v, err := s.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		out.WriteString(v)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	return out.String()
}
func TestSwitchBeforeFirstContent(t *testing.T) {
	for _, tc := range []struct {
		status   int
		reason   string
		attempts int32
	}{{429, "http_429", 2}, {500, "http_5xx", 2}, {0, "timeout_ttft", 2}, {403, "auth_error", 1}} {
		t.Run(tc.reason, func(t *testing.T) {
			s := setup(t, func(w http.ResponseWriter, r *http.Request) {
				if tc.status != 0 {
					w.WriteHeader(tc.status)
					return
				}
				write(t, w, "data: {\"choices\":[{\"delta\":{\"role\":\"assistant\"}}]}\n\n")
				w.(http.Flusher).Flush()
				<-r.Context().Done()
			}, complete(t), func(p *d.RoutePlan) { p.TimeoutPolicy.TTFTTimeout = 150 * time.Millisecond })
			stream, err := s.g.ChatStream(context.Background(), a.ChatRequest{Scope: a.Scope{TenantID: 11, UserID: 22, Scene: "knowledge_answer", RequestID: "trace"}})
			if err != nil {
				t.Fatal(err)
			}
			if text := readStream(t, stream); text != "备用回答" {
				t.Fatal(text)
			}
			rec := s.record(t)
			t.Logf("故障=%s 主节点请求=%d 备节点请求=%d 首字=%dms 总耗时=%dms", tc.reason, s.primary.Load(), s.backup.Load(), rec.TTFTMs, rec.LatencyMs)
			if !rec.FallbackUsed || rec.FallbackReason != tc.reason || rec.ActualModel != "backup" || rec.Status != "fallback_succeeded" || rec.TotalTokens != 15 || rec.CachedTokens != 4 || rec.RetryCount != int(tc.attempts)-1 || rec.RequestID != "trace" || s.primary.Load() != tc.attempts || s.backup.Load() != 1 {
				t.Fatal(rec)
			}
		})
	}
}
func TestCommittedStreamInterrupted(t *testing.T) {
	for _, idle := range []bool{false, true} {
		t.Run(fmt.Sprint(idle), func(t *testing.T) {
			s := setup(t, func(w http.ResponseWriter, r *http.Request) {
				write(t, w, "data: {\"choices\":[{\"delta\":{\"content\":\"第一段回答\"}}],\"usage\":{\"completion_tokens\":2}}\n\n")
				if idle {
					w.(http.Flusher).Flush()
					<-r.Context().Done()
				}
			}, noBackup(t), func(p *d.RoutePlan) { p.TimeoutPolicy.IdleChunkTimeout = 100 * time.Millisecond })
			stream, err := s.g.ChatStream(context.Background(), a.ChatRequest{})
			if err != nil {
				t.Fatal(err)
			}
			if v, err := stream.Next(); err != nil || v != "第一段回答" {
				t.Fatal(v, err)
			}
			if _, err := stream.Next(); !errors.Is(err, a.ErrStreamInterrupted) {
				t.Fatal(err)
			}
			if err := stream.Close(); err != nil {
				t.Fatal(err)
			}
			rec := s.record(t)
			if s.backup.Load() != 0 || s.primary.Load() != 1 || rec.Status != "stream_interrupted" || rec.CompletionTokens != 2 || (idle && rec.ErrorCode != "timeout_idle") {
				t.Fatal(rec)
			}
		})
	}
}
func TestCancelAndBadRequestDoNotTrip(t *testing.T) {
	for _, cancelCaller := range []bool{false, true} {
		t.Run(fmt.Sprint(cancelCaller), func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			s := setup(t, func(w http.ResponseWriter, r *http.Request) {
				if cancelCaller {
					if _, err := io.Copy(io.Discard, r.Body); err != nil {
						t.Error(err)
						return
					}
					cancel()
					<-r.Context().Done()
					return
				}
				http.Error(w, "invalid prompt", 400)
			}, noBackup(t), nil)
			if _, err := s.g.ChatStream(ctx, a.ChatRequest{}); err == nil {
				t.Fatal("期望错误")
			}
			rec := s.record(t)
			nodes := s.g.BreakerSnapshots()
			if len(nodes) != 1 || nodes[0].Samples != 0 || s.primary.Load() != 1 || s.backup.Load() != 0 || rec.RetryCount != 0 || (cancelCaller && rec.Status != "canceled") {
				t.Fatal(nodes, rec)
			}
		})
	}
}
func TestEmbeddingRoutes(t *testing.T) {
	for _, compatible := range []bool{false, true} {
		t.Run(fmt.Sprint(compatible), func(t *testing.T) {
			s := setup(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }, func(w http.ResponseWriter, r *http.Request) {
				write(t, w, `{"data":[{"index":0,"embedding":[1,2]}],"usage":{"prompt_tokens":8}}`)
			}, func(p *d.RoutePlan) {
				p.Primary.ModelID = "bge-m3"
				p.Primary.Dimension = 2
				p.Fallback.ModelID = "text-embedding-3-small"
				p.Fallback.Dimension = 2
				if compatible {
					p.Fallback.ModelID = "BGE-M3"
				}
			})
			out, err := s.g.Embed(context.Background(), a.EmbeddingRequest{Input: []string{"政策"}})
			if compatible {
				if err != nil || len(out.Vectors) != 1 || s.backup.Load() != 1 {
					t.Fatal(out, err)
				}
			} else if err == nil || s.backup.Load() != 0 {
				t.Fatal("不兼容备选被调用")
			}
			rec := s.record(t)
			if rec.FallbackUsed != compatible {
				t.Fatal(rec)
			}
		})
	}
}
func TestRerankFailOpenAndCredentialPrivacy(t *testing.T) {
	var logs bytes.Buffer
	old := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(old)
	fail := func(w http.ResponseWriter, r *http.Request) { http.Error(w, "private-fixture-value", 503) }
	s := setup(t, fail, fail, nil)
	out, err := s.g.Rerank(context.Background(), a.RerankRequest{Documents: []string{"x"}})
	if err != nil || !out.Degraded {
		t.Fatal(out, err)
	}
	rec := s.record(t)
	raw, err := json.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Status != "degraded" || rec.FallbackReason != "rerank_fail_open" || strings.Contains(string(raw)+logs.String(), "private-fixture-value") {
		t.Fatal("降级计量或凭据脱敏失败")
	}
}
func TestNonStreamTimeoutLeavesBackupBudget(t *testing.T) {
	s := setup(t, func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			t.Error(err)
			return
		}
		<-r.Context().Done()
	}, func(w http.ResponseWriter, r *http.Request) {
		write(t, w, `{"results":[{"index":0,"relevance_score":0.9}]}`)
	}, func(p *d.RoutePlan) {
		p.TimeoutPolicy.TotalTimeout = 400 * time.Millisecond
		p.TimeoutPolicy.MaxRetries = 0
	})
	out, err := s.g.Rerank(context.Background(), a.RerankRequest{Documents: []string{"退货"}})
	if err != nil || out.Degraded || out.Model != "backup" {
		t.Fatal(out, err)
	}
	rec := s.record(t)
	if rec.FallbackReason != "timeout" || rec.Status != "fallback_succeeded" {
		t.Fatal(rec)
	}
}
func TestCanceledCommittedStreamRecordsOnce(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := setup(t, func(w http.ResponseWriter, r *http.Request) {
		write(t, w, "data: {\"choices\":[{\"delta\":{\"content\":\"回答\"}}]}\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}, noBackup(t), nil)
	stream, err := s.g.ChatStream(ctx, a.ChatRequest{Messages: []a.Message{{Content: "退货"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stream.Next(); err != nil {
		t.Fatal(err)
	}
	cancel()
	if _, err := stream.Next(); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := stream.Close(); err != nil {
		t.Fatal(err)
	}
	rec := s.record(t)
	if rec.Status != "canceled" || rec.TotalTokens <= 0 || s.g.BreakerSnapshots()[0].Samples != 0 {
		t.Fatal(rec)
	}
}
func TestChatRetryAfterExceedsBudget(t *testing.T) {
	s := setup(t, func(w http.ResponseWriter, r *http.Request) { w.Header().Set("Retry-After", "120"); w.WriteHeader(429) }, func(w http.ResponseWriter, r *http.Request) {
		write(t, w, `{"choices":[{"message":{"content":"ok"}}],"usage":{"prompt_tokens":10,"prompt_tokens_details":{"cached_tokens":4}}}`)
	}, nil)
	out, err := s.g.Chat(context.Background(), a.ChatRequest{})
	if err != nil || out.Content != "ok" || s.primary.Load() != 1 {
		t.Fatal(out, err)
	}
	if rec := s.record(t); rec.RetryCount != 0 || rec.CachedTokens != 4 {
		t.Fatal(rec)
	}
}
