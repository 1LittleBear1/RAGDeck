package infrastructure

import (
	"context"
	"github.com/milvus-io/milvus-sdk-go/v2/client"
	"interview-agents/internal/config"
	"interview-agents/internal/contexts/retrieval/domain"
	"interview-agents/internal/milvus/native"
	"interview-agents/internal/milvus/retrieval"
	"strings"
	"testing"
)

type sparseAdapterMock struct {
	client.Client
	filter string
}

func (m *sparseAdapterMock) Capability(context.Context, string) (native.CollectionCapability, error) {
	return native.CollectionCapability{HasNativeBM25: true}, nil
}
func (m *sparseAdapterMock) BM25(_ context.Context, _ string, _ string, filter string, _ int) ([]native.Hit, error) {
	m.filter = filter
	return []native.Hit{{ID: "条款", Score: 0.001}}, nil
}
func TestSparseAdapterMetricsAndScope(t *testing.T) {
	m := new(sparseAdapterMock)
	s, err := retrieval.NewSparseRetriever(m, "docs", &retrieval.SparseRetrieverConfig{Native: m, BM25: config.DefaultBM25Config()})
	if err != nil {
		t.Fatal(err)
	}
	a := SparseRetrieverAdapter{Retriever: s}
	docs, stats, err := a.RetrieveSparseWithMetrics(context.Background(), "退款", domain.RetrieveIntent{KBIDs: []uint64{9}, Expr: "tenant_scope"})
	if err != nil || len(docs) != 1 || docs[0].ID != "条款" || docs[0].Score <= 0 || !stats.NativeBM25Used || !strings.Contains(m.filter, "tenant_scope") || !strings.Contains(m.filter, "[9]") {
		t.Fatal(docs, stats, m.filter, err)
	}
}
