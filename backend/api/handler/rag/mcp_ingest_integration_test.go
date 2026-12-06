package rag

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"gorm.io/gorm"
	"interview-agents/internal/contexts/kb/infrastructure"
	"interview-agents/internal/model"
	"interview-agents/internal/ragqueue"
	"interview-agents/internal/repository"
)

type captureIngest struct {
	ragqueue.MessageQueue
	messages []*ragqueue.Message
}

func (q *captureIngest) Publish(_ context.Context, m *ragqueue.Message) error {
	q.messages = append(q.messages, m)
	return nil
}

// 用临时文件、SQLite 和队列发布端口验证真正的上传事务与重复请求。
func TestPublicNoteCreatesOneJob(t *testing.T) {
	f := newPublicFixture(t)
	db := f.db
	if err := db.AutoMigrate(&model.KBKnowledgeBase{}, &model.KBDocument{}, &model.KBIngestJob{}, &model.KBDocumentVersion{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.KBKnowledgeBase{ID: 1, TenantID: 7, UserID: 11, Status: "active", Name: "售后", VectorCollection: "kb_test"}).Error; err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	factory, err := infrastructure.NewFactory()
	if err != nil {
		t.Fatal(err)
	}
	oldModel, oldRepo, oldQueue := model.GetDB(), repository.DB, ragqueue.GetMessageQueue()
	queue := &captureIngest{}
	repository.DB = db
	model.SetDBGetter(repository.GetDB)
	ragqueue.InitMessageQueue(queue)
	t.Cleanup(func() {
		model.SetDBGetter(func() *gorm.DB { return oldModel })
		repository.DB = oldRepo
		ragqueue.InitMessageQueue(oldQueue)
	})
	publicAPI.uploader = factory.DocumentCommandService()
	publicAPI.importer = factory.URLImportService()
	var first, second struct {
		DocumentID uint64 `json:"document_id"`
		JobID      uint64 `json:"job_id"`
		Reused     bool
		Status     string
	}
	const path = "/v1/knowledge-bases/1/ingest"
	f.request(t, path, f.key, `{"url":"http://127.0.0.1"}`, 400)
	const note = `{"title":"退货政策","content":"保留购买凭证。"}`
	for _, out := range []any{&first, &second} {
		res := f.request(t, path, f.key, note, 200)
		if err := json.Unmarshal([]byte(res), out); err != nil {
			t.Fatal(err)
		}
	}
	if first.DocumentID == 0 || first.JobID == 0 || first.Reused || first.Status != "queued" || !second.Reused || second.Status != "reused" || first.JobID != second.JobID || first.DocumentID != second.DocumentID || len(queue.messages) != 1 {
		t.Fatal(first, second, len(queue.messages))
	}
	var doc model.KBDocument
	if err := db.First(&doc, first.DocumentID).Error; err != nil {
		t.Fatal(err)
	}
	var job model.KBIngestJob
	if err := db.First(&job, first.JobID).Error; err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(doc.StoragePath)
	if err != nil || string(content) != "# 退货政策\n\n保留购买凭证。" || job.DocumentID != doc.ID || doc.TenantID != 7 || job.TenantID != 7 {
		t.Fatal(doc.ID, job.ID, err)
	}
}
