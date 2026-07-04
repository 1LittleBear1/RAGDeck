package application

import (
	"context"
	"errors"
	"testing"

	"interview-agents/internal/contexts/document/domain"
)

// === Mock 实现 ===

type mockNormalizer struct {
	doc  domain.NormalizedDocumentView
	path string
	err  error
}

func (m *mockNormalizer) Normalize(_ context.Context, _, _, _ string) (domain.NormalizedDocumentView, string, error) {
	return m.doc, m.path, m.err
}

type mockChunker struct {
	chunks []domain.DocumentChunk
	err    error
}

func (m *mockChunker) Split(_ context.Context, _ domain.NormalizedDocumentView, _ map[string]any, _ string) ([]domain.DocumentChunk, error) {
	return m.chunks, m.err
}

type mockIndexer struct {
	storedCount int
	err         error
}

func (m *mockIndexer) Store(_ context.Context, _ []domain.DocumentChunk) (int, error) {
	if m.err != nil {
		return 0, m.err
	}
	return m.storedCount, nil
}

func (m *mockIndexer) StoreForCollection(_ context.Context, _ string, _ []domain.DocumentChunk) (int, error) {
	if m.err != nil {
		return 0, m.err
	}
	return m.storedCount, nil
}

type mockCollectionResolver struct {
	collection string
	err        error
}

func (m *mockCollectionResolver) Resolve(_ uint64, _ string) (string, error) {
	return m.collection, m.err
}

type mockDocRepo struct {
	record DocumentRecord
	err    error
}

func (m *mockDocRepo) GetByID(_ uint64) (DocumentRecord, error) {
	return m.record, m.err
}

type mockKBRepo struct {
	kb  KnowledgeBase
	err error
}

func (m *mockKBRepo) GetByID(_ uint64) (KnowledgeBase, error) {
	return m.kb, m.err
}

// === 测试用例 ===

func TestIngestDocumentService_HappyPath(t *testing.T) {
	service := NewIngestDocumentService(
		&mockNormalizer{
			doc:  domain.NormalizedDocumentView{ContentMarkdown: "# Test\n\nHello world"},
			path: "/data/test.md.normalized.json",
		},
		&mockChunker{
			chunks: []domain.DocumentChunk{
				{ID: "", Content: "Hello world", Metadata: map[string]any{}},
				{ID: "chunk_2", Content: "Second chunk", Metadata: map[string]any{}},
			},
		},
		&mockIndexer{storedCount: 2},
		&mockCollectionResolver{collection: "kb_1"},
		&mockDocRepo{record: DocumentRecord{ID: 1, TenantID: 10, FileName: "test.md", FileType: "md"}},
		&mockKBRepo{kb: KnowledgeBase{ID: 1, TenantID: 10, VectorCollection: "kb_1"}},
		domain.ContextOptions{Enabled: false},
	)

	result, err := service.Ingest(context.Background(), domain.IngestCommand{
		UserID:          1,
		OperatorAdminID: 1,
		KBID:            1,
		DocumentID:      1,
		JobID:           1,
		FilePath:        "/data/test.md",
		FileType:        "md",
		Collection:      "kb_1",
	})

	if err != nil {
		t.Fatalf("Ingest returned error: %v", err)
	}
	if result.TotalChunks != 2 {
		t.Errorf("TotalChunks = %d, want 2", result.TotalChunks)
	}
}

func TestIngestDocumentService_DocumentNotFound(t *testing.T) {
	service := NewIngestDocumentService(
		&mockNormalizer{},
		&mockChunker{},
		&mockIndexer{},
		&mockCollectionResolver{},
		&mockDocRepo{err: errors.New("not found")},
		&mockKBRepo{},
		domain.ContextOptions{},
	)

	_, err := service.Ingest(context.Background(), domain.IngestCommand{
		DocumentID: 999,
	})

	if err == nil {
		t.Fatal("expected error for missing document")
	}
	ingestErr, ok := err.(*IngestError)
	if !ok {
		t.Fatalf("expected IngestError, got %T", err)
	}
	if ingestErr.Code != domain.ErrorTypeUnknown {
		t.Errorf("error code = %q, want %q", ingestErr.Code, domain.ErrorTypeUnknown)
	}
}

func TestIngestDocumentService_NormalizeError(t *testing.T) {
	service := NewIngestDocumentService(
		&mockNormalizer{err: errors.New("parse failed")},
		&mockChunker{},
		&mockIndexer{},
		&mockCollectionResolver{},
		&mockDocRepo{record: DocumentRecord{ID: 1, FileName: "test.pdf"}},
		&mockKBRepo{},
		domain.ContextOptions{},
	)

	_, err := service.Ingest(context.Background(), domain.IngestCommand{
		DocumentID: 1,
		FilePath:   "/data/test.pdf",
		FileType:   "pdf",
	})

	if err == nil {
		t.Fatal("expected error for normalize failure")
	}
	ingestErr, ok := err.(*IngestError)
	if !ok {
		t.Fatalf("expected IngestError, got %T", err)
	}
	if ingestErr.Code != domain.ErrorTypeParse {
		t.Errorf("error code = %q, want %q", ingestErr.Code, domain.ErrorTypeParse)
	}
}

func TestIngestDocumentService_EmptyChunks(t *testing.T) {
	service := NewIngestDocumentService(
		&mockNormalizer{doc: domain.NormalizedDocumentView{ContentMarkdown: "test"}},
		&mockChunker{chunks: []domain.DocumentChunk{}},
		&mockIndexer{},
		&mockCollectionResolver{collection: "kb_1"},
		&mockDocRepo{record: DocumentRecord{ID: 1, FileName: "test.md"}},
		&mockKBRepo{kb: KnowledgeBase{ID: 1}},
		domain.ContextOptions{},
	)

	_, err := service.Ingest(context.Background(), domain.IngestCommand{
		DocumentID: 1,
		KBID:       1,
		FilePath:   "/data/test.md",
		FileType:   "md",
	})

	if err == nil {
		t.Fatal("expected error for empty chunks")
	}
	ingestErr, ok := err.(*IngestError)
	if !ok {
		t.Fatalf("expected IngestError, got %T", err)
	}
	if ingestErr.Code != domain.ErrorTypeParse {
		t.Errorf("error code = %q, want %q", ingestErr.Code, domain.ErrorTypeParse)
	}
}

func TestIngestDocumentService_IndexerError(t *testing.T) {
	service := NewIngestDocumentService(
		&mockNormalizer{doc: domain.NormalizedDocumentView{ContentMarkdown: "test"}},
		&mockChunker{chunks: []domain.DocumentChunk{{Content: "chunk", Metadata: map[string]any{}}}},
		&mockIndexer{err: errors.New("milvus connection refused")},
		&mockCollectionResolver{collection: "kb_1"},
		&mockDocRepo{record: DocumentRecord{ID: 1, FileName: "test.md"}},
		&mockKBRepo{kb: KnowledgeBase{ID: 1}},
		domain.ContextOptions{},
	)

	_, err := service.Ingest(context.Background(), domain.IngestCommand{
		DocumentID: 1,
		KBID:       1,
		FilePath:   "/data/test.md",
		FileType:   "md",
		Collection: "kb_1",
	})

	if err == nil {
		t.Fatal("expected error for indexer failure")
	}
	ingestErr, ok := err.(*IngestError)
	if !ok {
		t.Fatalf("expected IngestError, got %T", err)
	}
	if ingestErr.Code != domain.ErrorTypeMilvus {
		t.Errorf("error code = %q, want %q", ingestErr.Code, domain.ErrorTypeMilvus)
	}
}

func TestIngestDocumentService_EnsureChunkIDs(t *testing.T) {
	service := NewIngestDocumentService(
		&mockNormalizer{doc: domain.NormalizedDocumentView{ContentMarkdown: "test"}},
		&mockChunker{chunks: []domain.DocumentChunk{
			{ID: "", Content: "chunk1"},
			{ID: "existing", Content: "chunk2"},
		}},
		&mockIndexer{storedCount: 2},
		&mockCollectionResolver{collection: "kb_1"},
		&mockDocRepo{record: DocumentRecord{ID: 1, FileName: "test.md"}},
		&mockKBRepo{kb: KnowledgeBase{ID: 1}},
		domain.ContextOptions{},
	)

	result, err := service.Ingest(context.Background(), domain.IngestCommand{
		DocumentID: 1,
		KBID:       1,
		FilePath:   "/data/test.md",
		FileType:   "md",
		Collection: "kb_1",
	})

	if err != nil {
		t.Fatalf("Ingest returned error: %v", err)
	}
	if result.TotalChunks != 2 {
		t.Errorf("TotalChunks = %d, want 2", result.TotalChunks)
	}
}

func TestClassifyError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"embedding error", errors.New("embedding service timeout"), domain.ErrorTypeEmbedding},
		{"milvus error", errors.New("milvus write failed"), domain.ErrorTypeMilvus},
		{"parse error", errors.New("failed to parse pdf"), domain.ErrorTypeParse},
		{"unknown error", errors.New("something unexpected"), domain.ErrorTypeUnknown},
		{"nil error", nil, domain.ErrorTypeUnknown},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ClassifyError(tt.err)
			if got != tt.want {
				t.Errorf("ClassifyError() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestIsRetryable(t *testing.T) {
	if IsRetryable(domain.ErrorTypeParse, errors.New("parse error")) {
		t.Error("parse errors should not be retryable")
	}
	if IsRetryable(domain.ErrorTypePayload, errors.New("bad payload")) {
		t.Error("payload errors should not be retryable")
	}
	if !IsRetryable(domain.ErrorTypeMilvus, errors.New("milvus connection timeout")) {
		t.Error("milvus timeout should be retryable")
	}
	if !IsRetryable(domain.ErrorTypeMilvus, errors.New("connection refused")) {
		t.Error("connection refused should be retryable")
	}
	if IsRetryable(domain.ErrorTypeMilvus, errors.New("milvus disk full")) {
		t.Error("non-transient milvus error should not be retryable")
	}
}

func TestIngestError_Error(t *testing.T) {
	err := NewIngestError(domain.ErrorTypeParse, "parse failed", nil)
	if err.Error() != "parse_error: parse failed" {
		t.Errorf("Error() = %q, want %q", err.Error(), "parse_error: parse failed")
	}

	cause := errors.New("root cause")
	err = NewIngestError(domain.ErrorTypeMilvus, "write failed", cause)
	if err.Error() != "milvus_write_error: write failed: root cause" {
		t.Errorf("Error() = %q", err.Error())
	}
	if !errors.Is(err, cause) {
		t.Error("errors.Is should find the cause")
	}
}
