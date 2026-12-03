package application_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"interview-agents/internal/contexts/kb/application"
	"interview-agents/internal/contexts/kb/domain"
	infra "interview-agents/internal/contexts/kb/infrastructure"
	dto "interview-agents/internal/contexts/kb/interfaces"
	"interview-agents/internal/model"
	"interview-agents/internal/repository"
)

type pageFixture struct {
	calls       int
	final, body string
}

func (f *pageFixture) Fetch(ctx context.Context, url string) (domain.FetchedWebPage, error) {
	f.calls++
	if url != "https://shop.example/start" {
		return domain.FetchedWebPage{}, errors.New("未规范化请求地址")
	}
	return domain.FetchedWebPage{Title: "网页标题", FinalURL: f.final, Markdown: f.body, ContentChars: len([]rune(f.body))}, nil
}

type importQueue struct {
	messages []domain.IngestPayload
	err      error
}

func (q *importQueue) Publish(ctx context.Context, p domain.IngestPayload) error {
	q.messages = append(q.messages, p)
	return q.err
}

func TestImportURLVersionLifecycle(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.KBKnowledgeBase{}, &model.KBDocument{}, &model.KBIngestJob{}, &model.KBDocumentVersion{}, &model.KBAuditEvent{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldModel := repository.DB, model.GetDB()
	repository.DB = db
	model.SetDBGetter(repository.GetDB)
	t.Cleanup(func() { repository.DB = oldDB; model.SetDBGetter(func() *gorm.DB { return oldModel }) })
	if err := db.Create(&model.KBKnowledgeBase{ID: 2, TenantID: 3, UserID: 4, Name: "店铺规则", VectorCollection: "kb2"}).Error; err != nil {
		t.Fatal(err)
	}
	kbs := infra.NewKBRepositoryAdapter()
	docs := infra.NewDocumentRepositoryAdapter()
	queue := &importQueue{}
	storageDir := t.TempDir()
	upload := application.NewDocumentCommandService(docs, nil, kbs, application.NewCollectionBindingService(kbs, domain.CollectionAssignmentPolicy{}), queue, infra.NewStorageAdapter(storageDir), infra.NewAuditEventRecorderAdapter(), nil, infra.NewGormTransactionManager(), infra.NewOSFileRemover())
	f := &pageFixture{final: "https://SHOP.example:443/rules?utm_source=jump#part", body: "# 商家手册\n\n" + strings.Repeat("售后政策", 15)}
	guard := infra.NewURLImportLimiter()
	svc := application.NewURLImportService(kbs, f, guard, upload)
	cmd := application.ImportURLCommand{KBID: 2, URL: "HTTPS://SHOP.example/start?ref=r", Title: " 商家手册 "}
	ctx := context.Background()
	for _, scope := range []domain.ActorScope{{}, {UserID: 4}, {UserID: 4, TenantID: 99}} {
		cmd.Scope = scope
		if _, err := svc.ImportURL(ctx, cmd); !errors.Is(err, application.ErrKBNotFound) || f.calls != 0 {
			t.Fatal(scope, err, f.calls)
		}
	}
	cmd.Scope = domain.ActorScope{UserID: 4, TenantID: 3}
	run := func() application.ImportURLResult {
		t.Helper()
		result, err := svc.ImportURL(ctx, cmd)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	initial := run()
	if initial.Version != 1 || initial.DocumentID == 0 || initial.JobID == 0 || initial.Updated || initial.Reused || initial.Title != "商家手册" || initial.SourceURL != "https://shop.example/rules" {
		t.Fatal(initial)
	}
	duplicate := run()
	if !duplicate.Reused || duplicate.Version != 1 || duplicate.JobID != initial.JobID || len(queue.messages) != 1 {
		t.Fatal(duplicate)
	}
	payload := queue.messages[0]
	body, err := os.ReadFile(payload.FilePath)
	if err != nil || string(body) != f.body || payload.DocumentID != initial.DocumentID || payload.SnapshotVersion != 1 || payload.FileType != "md" {
		t.Fatal(payload, string(body), err)
	}
	listed, _, err := upload.List(ctx, application.ListDocumentsQuery{KBID: 2, Scope: cmd.Scope, Page: 1, PageSize: 10})
	if err != nil || len(listed) != 1 {
		t.Fatal(listed, err)
	}
	first := listed[0]
	if first.SourceType != "url" || first.SourceURL != initial.SourceURL || first.SourceURLHash != fmt.Sprintf("%x", sha256.Sum256([]byte(initial.SourceURL))) || first.FileHash != fmt.Sprintf("%x", sha256.Sum256(body)) {
		t.Fatal(first)
	}
	wire, err := json.Marshal(dto.ToDocumentDTO(first))
	if err != nil || !strings.Contains(string(wire), `"source_type":"url"`) || !strings.Contains(string(wire), first.SourceURL) || strings.Contains(string(wire), first.SourceURLHash) {
		t.Fatal(string(wire), err)
	}
	// 激活首版后再次抓取仍然命中已完成版本。
	for _, step := range []struct {
		table  string
		values map[string]any
	}{
		{"kb_document", map[string]any{"active_version": 1, "status": "completed"}},
		{"kb_document_version", map[string]any{"status": "active"}},
		{"kb_ingest_job", map[string]any{"status": "completed"}},
	} {
		if err := db.Table(step.table).Where("id = ?", 1).Updates(step.values).Error; err != nil {
			t.Fatal(err)
		}
	}
	if active := run(); !active.Reused || active.Status != "completed" {
		t.Fatal(active)
	}
	original := f.body
	f.body = "新的售后政策" + original
	updated := run()
	if updated.DocumentID != initial.DocumentID || !updated.Updated || updated.Version != 2 || len(queue.messages) != 2 {
		t.Fatal(updated)
	}
	content, err := os.ReadFile(queue.messages[1].FilePath)
	if err != nil || string(content) != "# 商家手册\n\n"+f.body {
		t.Fatal(string(content), err)
	}
	// 较早在线内容再次出现时，它是一个新版本。
	f.body = original
	if reverted := run(); !reverted.Updated || reverted.Version != 3 || reverted.DocumentID != initial.DocumentID {
		t.Fatal(reverted)
	}
	if _, err := svc.ImportURL(ctx, cmd); !errors.Is(err, domain.ErrURLFetchRateLimited) || f.calls != 5 {
		t.Fatal(err, f.calls)
	}
	svc = application.NewURLImportService(kbs, f, infra.NewURLImportLimiter(), upload)
	f.final = "https://shop.example/other"
	other := run()
	if other.DocumentID == initial.DocumentID || other.Reused || other.Version != 1 {
		t.Fatal(other)
	}
	ordinary, err := upload.Upload(ctx, application.UploadDocumentCommand{Scope: cmd.Scope, KBID: 2, FileName: initial.FileName, FileType: "md", Hash: first.FileHash, Content: body})
	if err != nil || ordinary.DocumentID == initial.DocumentID || ordinary.DocumentID == other.DocumentID || ordinary.Reused {
		t.Fatal(ordinary, err)
	}
	// 发布失败由已有补偿链路标记，下一次允许重新入队。
	f.body += "修订"
	queue.err = errors.New("测试队列不可用")
	if _, err := svc.ImportURL(ctx, cmd); !errors.Is(err, application.ErrPublishIngestFailed) {
		t.Fatal(err)
	}
	queue.err = nil
	if retry := run(); retry.DocumentID != other.DocumentID || retry.Version != 3 || retry.Reused {
		t.Fatal(retry)
	}
	files, err := os.ReadDir(storageDir)
	if err != nil || len(files) != len(queue.messages) {
		t.Fatal(len(files), len(queue.messages), err)
	}
}
