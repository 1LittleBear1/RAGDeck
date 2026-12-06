package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestConcurrentPhases(t *testing.T) {
	var count atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer local" || r.Header.Get("X-RAG-Timing") != "1" || r.URL.Path != "/v1/retrieve" {
			t.Error("请求契约错误")
		}
		if count.Add(1)%2 == 0 {
			w.WriteHeader(429)
			return
		}
		time.Sleep(2 * time.Millisecond)
		if _, err := io.WriteString(w, `{"code":200,"data":{"meta":{"stage_latencies_ms":{"auth_ms":2,"embed_ms":1,"dense_ms":1,"sparse_ms":1,"rerank_ms":2,"total_ms":10}}}}`); err != nil {
			t.Error(err)
		}
	}))
	defer srv.Close()
	p := probe{srv.Client(), srv.URL + "/v1/retrieve", "local", []byte("{}")}
	report := runStage(context.Background(), p, stage{4, 120 * time.Millisecond}, 0)
	if report.Requests < 2 || int(count.Load()) != report.Requests || report.Errors != report.Requests/2 || report.QPS <= 0 || report.P50 > report.P95 || report.P95 > report.P99 || report.StageMean["auth_ms"] != 2 || report.StageSamples["auth_ms"] != report.Requests-report.Errors {
		t.Fatal(report)
	}
}
func TestQuantilesAndLoopback(t *testing.T) {
	s := stats{result: result{StageMean: map[string]float64{}, StageSamples: map[string]int{}}, hist: map[int64]int{}}
	for i := 1; i <= 100; i++ {
		s.add(sample{ms: int64(i), ok: i%10 != 0})
	}
	r := s.finish(2 * time.Second)
	if r.P50 != 50 || r.P95 != 95 || r.P99 != 99 || r.QPS != 50 || r.ErrorRate != .1 {
		t.Fatal(r)
	}
	for _, u := range []string{"http://example.com:6060", "http://localhost:6060@remote:6060", "http://0.0.0.0:6060"} {
		if _, err := profileURL(u); err == nil {
			t.Fatal(fmt.Sprint(u))
		}
	}
}
