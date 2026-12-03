package application

import (
	"context"
	"errors"
	"reflect"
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

func (m *mockIndexer) DeleteByIDs(context.Context, string, []string) error { return nil }

type snapshotStub struct {
	version         uint32
	refs            []domain.ChunkSnapshotRef
	fail, supersede bool
	plan            domain.ChunkDiffPlan
	outline         []domain.OutlineNode
}

func (s *snapshotStub) WithVersion(ctx context.Context, cmd domain.IngestCommand, fn func(context.Context) error) error {
	return fn(ctx)
}
func (s *snapshotStub) LoadActive(context.Context, uint64) (uint32, []domain.ChunkSnapshotRef, error) {
	return s.version, s.refs, nil
}
func (s *snapshotStub) MarkSuperseded(context.Context, domain.IngestCommand) error { return nil }
func (s *snapshotStub) Commit(ctx context.Context, cmd domain.IngestCommand, base uint32, p domain.ChunkDiffPlan, outline []domain.OutlineNode) (bool, error) {
	s.plan = p
	s.outline = outline
	if s.fail {
		return false, errors.New("事务回滚")
	}
	if s.supersede {
		s.version = 3
		return false, nil
	}
	s.version = cmd.SnapshotVersion
	return true, nil
}

type recordingIndexer struct {
	mockIndexer
	calls   int
	written []domain.DocumentChunk
	deleted []string
}

func (m *recordingIndexer) Store(context.Context, []domain.DocumentChunk) (int, error) {
	panic("版本化写入必须携带集合")
}
func (m *recordingIndexer) StoreForCollection(ctx context.Context, collection string, c []domain.DocumentChunk) (int, error) {
	m.calls++
	m.written = append(m.written, c...)
	return len(c), m.err
}
func (m *recordingIndexer) DeleteByIDs(ctx context.Context, collection string, ids []string) error {
	m.deleted = append(m.deleted, ids...)
	return nil
}
func TestVersionedIngest(t *testing.T) {
	for _, name := range []string{"全部复用", "局部修改", "写入失败", "提交失败", "乱序完成"} {
		t.Run(name, func(t *testing.T) {
			idx := &recordingIndexer{}
			ss := &snapshotStub{version: 1, refs: []domain.ChunkSnapshotRef{{EmbeddingHash: domain.ComputeEmbeddingHash("甲"), MilvusID: "旧甲"}, {EmbeddingHash: domain.ComputeEmbeddingHash("乙"), MilvusID: "旧乙"}}}
			second := "丙"
			if name == "全部复用" {
				second = "乙"
			}
			if name == "写入失败" {
				idx.err = errors.New("部分写入")
			}
			ss.fail = name == "提交失败"
			ss.supersede = name == "乱序完成"
			svc := NewIngestDocumentService(&mockNormalizer{}, &mockChunker{chunks: []domain.DocumentChunk{{Content: "甲"}, {Content: second}}}, idx, &mockCollectionResolver{collection: "kb"}, &mockDocRepo{}, &mockKBRepo{}, domain.ContextOptions{}, ss)
			result, err := svc.Ingest(context.Background(), domain.IngestCommand{KBID: 1, DocumentID: 2, SnapshotVersion: 2})
			if (err != nil) != (ss.fail || idx.err != nil) {
				t.Fatal(err)
			}
			if name == "全部复用" {
				if idx.calls != 0 || len(idx.deleted) != 0 || result.ReusedChunks != 2 || ss.version != 2 {
					t.Fatal(result, idx)
				}
				if len(ss.outline) != 1 || ss.outline[0].ChunkCount != 2 {
					t.Fatalf("目录须覆盖全部复用切片：%+v", ss.outline)
				}
				return
			}
			if idx.calls != 1 || len(idx.written) != 1 || idx.written[0].Content != "丙" {
				t.Fatal(idx)
			}
			m := idx.written[0].Metadata
			if m[domain.KeySnapshotVersion] != uint32(2) || m[domain.KeyContentHash] != domain.ComputeContentHash("丙") || m[domain.KeyEmbeddingHash] != domain.ComputeEmbeddingHash("丙") {
				t.Fatal(m)
			}
			if name == "局部修改" {
				if result.AddedChunks != 1 || result.ReusedChunks != 1 || result.DeletedChunks != 1 || ss.plan.Ordered[0].ID != "旧甲" || !reflect.DeepEqual(idx.deleted, []string{"旧乙"}) {
					t.Fatal(result, idx.deleted)
				}
			} else {
				want := uint32(1)
				if ss.supersede {
					want = 3
				}
				if ss.version != want || !reflect.DeepEqual(idx.deleted, []string{idx.written[0].ID}) {
					t.Fatal(ss.version, idx.deleted)
				}
			}
		})
	}
}

func (s *snapshotStub) MarkFailed(context.Context, domain.IngestCommand, string) error { return nil }

func (s *snapshotStub) WriteLegacy(ctx context.Context, cmd domain.IngestCommand, count int, write func(context.Context) error) error {
	return write(ctx)
}
