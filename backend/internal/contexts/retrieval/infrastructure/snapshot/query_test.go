package snapshot

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"interview-agents/internal/contexts/retrieval/domain"
	"testing"
)

func TestScopedQueryRejectsIncompleteScope(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		table  string
		tenant uint64
		kbs    []uint64
		filter domain.CompiledMetadataFilter
	}{
		{"unknown", 1, []uint64{1}, domain.CompiledMetadataFilter{}}, {"kb_document_chunk_snapshot", 0, []uint64{1}, domain.CompiledMetadataFilter{}}, {"kb_document_chunk_snapshot", 1, nil, domain.CompiledMetadataFilter{}}, {"kb_document_chunk_snapshot", 1, []uint64{1}, domain.CompiledMetadataFilter{Applied: true, CanonicalJSON: "null"}}, {"kb_document_chunk_snapshot", 1, []uint64{1}, domain.CompiledMetadataFilter{Applied: true, CanonicalJSON: `{"document_id":{}}`}},
	} {
		if _, err := ScopedQuery(context.Background(), db, tc.table, tc.tenant, tc.kbs, tc.filter); err == nil {
			t.Fatal(tc)
		}
	}
}
