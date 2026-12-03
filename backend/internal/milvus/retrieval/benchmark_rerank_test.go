package retrieval

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestBenchRerankerHonorsDeadline(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := BenchmarkReranker(time.Hour).Rerank(ctx, "测试", nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	start := time.Now()
	r, err := BenchmarkReranker(time.Millisecond).Rerank(context.Background(), "测试", nil)
	if err != nil || r.Model != "bench_stub" || r.Latency < time.Millisecond || time.Since(start) < time.Millisecond {
		t.Fatal(r, err)
	}
}
