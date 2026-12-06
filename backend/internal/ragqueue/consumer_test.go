package ragqueue

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"interview-agents/internal/model"
	"testing"

	"interview-agents/internal/milvus/chunkmeta"

	"github.com/cloudwego/eino/schema"
)

type fakeKnowledgeSplitter struct {
	splitCalls         int
	splitMarkdownCalls int
}

func (f *fakeKnowledgeSplitter) Split(_ context.Context, docs []*schema.Document) ([]*schema.Document, error) {
	f.splitCalls++
	return docs, nil
}

func (f *fakeKnowledgeSplitter) SplitMarkdownDocument(_ context.Context, doc *schema.Document) ([]*schema.Document, error) {
	f.splitMarkdownCalls++
	return []*schema.Document{doc}, nil
}

func TestSplitKnowledgeDocumentRoutesMarkdownToMarkdownSplitter(t *testing.T) {
	splitter := &fakeKnowledgeSplitter{}
	doc := &schema.Document{Content: "# Guide"}

	_, err := splitKnowledgeDocument(context.Background(), splitter, doc, "markdown")
	if err != nil {
		t.Fatalf("splitKnowledgeDocument failed: %v", err)
	}
	if splitter.splitMarkdownCalls != 1 {
		t.Fatalf("expected markdown splitter to be called once, got %d", splitter.splitMarkdownCalls)
	}
	if splitter.splitCalls != 0 {
		t.Fatalf("expected generic splitter not to be called, got %d", splitter.splitCalls)
	}
}

func TestSplitKnowledgeDocumentRoutesTXTAndPDFToGenericSplitter(t *testing.T) {
	for _, fileType := range []string{"txt", "pdf"} {
		splitter := &fakeKnowledgeSplitter{}
		doc := &schema.Document{Content: "plain text"}

		_, err := splitKnowledgeDocument(context.Background(), splitter, doc, fileType)
		if err != nil {
			t.Fatalf("splitKnowledgeDocument(%s) failed: %v", fileType, err)
		}
		if splitter.splitCalls != 1 {
			t.Fatalf("expected generic splitter for %s, got %d calls", fileType, splitter.splitCalls)
		}
		if splitter.splitMarkdownCalls != 0 {
			t.Fatalf("expected markdown splitter to remain unused for %s, got %d", fileType, splitter.splitMarkdownCalls)
		}
	}
}

func TestSummarizeKnowledgeChunksCapturesChunkingStats(t *testing.T) {
	stats := summarizeKnowledgeChunks([]*schema.Document{
		{
			Content: "alpha chunk",
			MetaData: map[string]interface{}{
				chunkmeta.KeyEmbeddingContent:     "prefix alpha chunk",
				chunkmeta.KeySemanticSplitEnabled: true,
				chunkmeta.KeySplitStrategy:        chunkmeta.SplitStrategyMarkdownV1,
			},
		},
		{
			Content: "beta chunk with more text",
			MetaData: map[string]interface{}{
				chunkmeta.KeyEmbeddingContent: "prefix beta chunk with more text",
				chunkmeta.KeySplitStrategy:    chunkmeta.SplitStrategyRecursiveV1,
			},
		},
	})

	if stats.P95ChunkChars == 0 {
		t.Fatalf("expected p95 chunk chars to be populated")
	}
	if stats.AvgEmbeddingChars == 0 {
		t.Fatalf("expected average embedding chars to be populated")
	}
	if stats.SemanticResplitCount != 1 {
		t.Fatalf("expected semantic resplit count 1, got %d", stats.SemanticResplitCount)
	}
	if stats.MarkdownStructureChunkCount != 1 {
		t.Fatalf("expected markdown structure chunk count 1, got %d", stats.MarkdownStructureChunkCount)
	}
}

func TestIngestRedeliveryInvalidatesOnlyCompletedJob(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := sqlDB.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := db.AutoMigrate(&model.KBIngestJob{}); err != nil {
		t.Fatal(err)
	}
	model.SetDBGetter(func() *gorm.DB { return db })
	t.Cleanup(func() { model.SetDBGetter(nil) })
	job := model.KBIngestJob{ID: 1, TenantID: 4, KbID: 2, DocumentID: 3, Status: model.KBIngestJobStatusCompleted}
	if err := db.Create(&job).Error; err != nil {
		t.Fatal(err)
	}
	message := &Message{Payload: map[string]any{"user_id": 5, "job_id": 1, "kb_id": 2, "document_id": 3, "file_path": "test"}}
	count := 0
	invalidate := func(_ context.Context, tenant, kb uint64) error {
		if tenant != 4 || kb != 2 {
			t.Fatalf("失效目标 %d/%d", tenant, kb)
		}
		count++
		return nil
	}
	for _, status := range []model.KBIngestJobStatus{model.KBIngestJobStatusCompleted, model.KBIngestJobStatusCanceled} {
		if err := db.Model(&job).Update("status", status).Error; err != nil {
			t.Fatal(err)
		}
		if err := HandleKnowledgeIngest(context.Background(), message, invalidate); err != nil {
			t.Fatal(err)
		}
	}
	if count != 1 {
		t.Fatalf("失效次数 %d", count)
	}
	if err := db.Model(&job).Update("status", model.KBIngestJobStatusCompleted).Error; err != nil {
		t.Fatal(err)
	}
	if err := HandleKnowledgeIngest(context.Background(), message, nil); err != nil {
		t.Fatalf("空失效回调应安全跳过: %v", err)
	}
}

func TestCompletedDeliverySkipsIndexing(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.KBIngestJob{}); err != nil {
		t.Fatal(err)
	}
	model.SetDBGetter(func() *gorm.DB { return db })
	t.Cleanup(func() { model.SetDBGetter(nil) })
	j := model.KBIngestJob{KbID: 2, DocumentID: 3, TenantID: 1, SnapshotVersion: 3, Status: model.KBIngestJobStatusCompleted}
	if err := db.Create(&j).Error; err != nil {
		t.Fatal(err)
	}
	msg := &Message{Payload: map[string]any{"kb_id": 2, "document_id": 3, "user_id": 9, "job_id": j.ID, "file_path": "旧消息"}}
	for i := 0; i < 2; i++ {
		err := handleKnowledgeIngest(context.Background(), msg, nil, func(context.Context, KnowledgeIngestPayload) (int, knowledgeIngestStats, error) {
			t.Fatal("已完成任务不应进入解析、Embedding 或向量写入")
			return 0, knowledgeIngestStats{}, nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestPayloadPreservesUint64IDs(t *testing.T) {
	var fields map[string]any
	if err := decodePayload([]byte(`{"kb_id":18446744073709551615,"document_id":3,"job_id":4,"user_id":5,"file_path":"文件","snapshot_version":7}`), &fields); err != nil {
		t.Fatal(err)
	}
	got, err := parseKnowledgeIngestPayload(fields)
	if err != nil || got.KBID != ^uint64(0) || got.SnapshotVersion != 7 {
		t.Fatal(got, err)
	}
}
