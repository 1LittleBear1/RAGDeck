package native_test

import (
	"context"
	"encoding/json"
	einomilvus "github.com/cloudwego/eino-ext/components/indexer/milvus"
	"github.com/cloudwego/eino/components/embedding"
	"github.com/cloudwego/eino/schema"
	"github.com/milvus-io/milvus-sdk-go/v2/client"
	"interview-agents/internal/milvus/native"
	"interview-agents/internal/milvus/storage"
	"slices"
	"testing"
)

type recordingIndexer struct {
	client.Client
	created string
	modes   []bool
	rows    []native.Row
}

func (r *recordingIndexer) EnsureCollection(_ context.Context, name string, _ int) error {
	r.created = name
	return nil
}
func (r *recordingIndexer) Write(_ context.Context, _ string, rows []native.Row, upsert bool) ([]string, error) {
	r.modes = append(r.modes, upsert)
	r.rows = append(r.rows, rows...)
	ids := make([]string, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	return ids, nil
}

type testEmbedding struct{}

func (testEmbedding) EmbedStrings(_ context.Context, texts []string, _ ...embedding.Option) ([][]float64, error) {
	out := make([][]float64, len(texts))
	for i := range texts {
		out[i] = []float64{0, 1}
	}
	return out, nil
}
func TestNativeIndexerSnapshotWrites(t *testing.T) {
	ctx := context.Background()
	backend := new(recordingIndexer)
	s, err := storage.NewNativeIndexerService(ctx, backend, &einomilvus.IndexerConfig{Client: backend, Embedding: testEmbedding{}, Collection: "docs"}, 2, nil)
	if err != nil {
		t.Fatal(err)
	}
	docs := []*schema.Document{{ID: "a", Content: "普通"}, {ID: "b", Content: "快照", MetaData: map[string]any{"snapshot_version": 2, "tenant_id": 1}}, {ID: "c", Content: "普通"}}
	ids, err := s.Store(ctx, docs)
	if err != nil {
		t.Fatal(err)
	}
	if backend.created != "docs" || !slices.Equal(ids, []string{"a", "b", "c"}) || !slices.Equal(backend.modes, []bool{false, true, false}) {
		t.Fatal(ids, backend)
	}
	var meta map[string]any
	if err := json.Unmarshal(backend.rows[1].MetadataJSON, &meta); err != nil {
		t.Fatal(err)
	}
	if meta["snapshot_version"] != float64(2) || meta["tenant_id"] != float64(1) {
		t.Fatal(meta)
	}
}
