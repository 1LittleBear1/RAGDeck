package agentic

import (
	"context"
	"errors"
	"interview-agents/internal/config"
	d "interview-agents/internal/contexts/retrieval/domain"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

type stubChat string

func (s stubChat) Complete(context.Context, string, string) (string, error) { return string(s), nil }
func TestPlannerJSON(t *testing.T) {
	r := d.AgenticPlanRequest{AllowedActions: d.AgenticActions()}
	for _, bad := range []string{"{", "{}", "{\"action\":\"delete\"}", "{\"action\":\"stop\"}{}", "{\"action\":\"rewrite_search\"}", "{\"action\":\"expand_window\",\"target_doc_id\":-2}"} {
		p := Planner{stubChat(bad), time.Second, 2}
		if _, err := p.Plan(context.Background(), r); err == nil {
			t.Fatal(bad)
		}
	}
	p := Planner{stubChat("\x60\x60\x60json\n" + `{"action":"sub_query_search","sub_queries":[" A ","a","","B","C"]}` + "\n\x60\x60\x60"), time.Second, 2}
	v, e := p.Plan(context.Background(), r)
	if e != nil || !slices.Equal(v.SubQueries, []string{"A", "B"}) {
		t.Fatal(v, e)
	}
}
func TestPlannerHTTPBodyCancellation(t *testing.T) {
	arrived := make(chan struct{})
	stopped := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(stopped)
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			t.Error(err)
			return
		}
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		close(arrived)
		<-r.Context().Done()
	}))
	defer srv.Close()
	cfg := config.Config{}
	cfg.OpenAI = config.OpenAIConfig{BaseURL: srv.URL, APIKey: "测试", ModelName: "测试"}
	cfg.RAG.Agentic = config.DefaultAgenticRetrievalConfig()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := NewPlanner(&cfg).Plan(ctx, d.AgenticPlanRequest{}); done <- err }()
	select {
	case <-arrived:
	case <-time.After(time.Second):
		t.Fatal("模型未收到请求")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(150 * time.Millisecond):
		t.Fatal("响应体仍阻塞")
	}
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("模型连接仍存活")
	}
}
