package storage

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestBenchEmbeddingIsQueryOnly(t *testing.T) {
	s := &EmbeddingService{embedder: &mockEmbedder{dimensions: 4}}
	s.UseBenchmarkQueryEmbedder(4, time.Hour)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.EmbedBatch(ctx, []string{"测试"}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	v, err := s.GetEmbedder().EmbedStrings(context.Background(), []string{"原入库模型"})
	if err != nil || len(v[0]) != 4 {
		t.Fatal(v, err)
	}
}
