package kb

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"strconv"
	"testing"

	"interview-agents/internal/contexts/kb/infrastructure"
	"interview-agents/internal/model"
	"interview-agents/internal/ragqueue"
	"interview-agents/internal/repository"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

type uploadQueue struct {
	ragqueue.MessageQueue
	messages []*ragqueue.Message
}

func (q *uploadQueue) Publish(ctx context.Context, m *ragqueue.Message) error {
	q.messages = append(q.messages, m)
	return nil
}

func TestUploadDocumentVersionResponse(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.KBKnowledgeBase{}, &model.KBDocument{}, &model.KBIngestJob{}, &model.KBDocumentVersion{}, &model.KBAuditEvent{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.KBKnowledgeBase{ID: 2, TenantID: 1, UserID: 3, Name: "手册", VectorCollection: "kb2"}).Error; err != nil {
		t.Fatal(err)
	}
	oldModelDB, oldRepo, oldFactory, oldQueue := model.GetDB(), repository.DB, getKBFactory(), ragqueue.GetMessageQueue()
	t.Chdir(t.TempDir())
	factory, err := infrastructure.NewFactory()
	if err != nil {
		t.Fatal(err)
	}
	queue := &uploadQueue{}
	repository.DB = db
	model.SetDBGetter(repository.GetDB)
	kbFactory = factory
	ragqueue.InitMessageQueue(queue)
	t.Cleanup(func() {
		repository.DB = oldRepo
		model.SetDBGetter(func() *gorm.DB { return oldModelDB })
		kbFactory = oldFactory
		ragqueue.InitMessageQueue(oldQueue)
	})
	upload := func(name, body, target string) uploadDocumentResponse {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		if err := w.WriteField("kb_id", "2"); err != nil {
			t.Fatal(err)
		}
		if target != "" {
			if err := w.WriteField("document_id", target); err != nil {
				t.Fatal(err)
			}
		}
		part, err := w.CreateFormFile("file", name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(part, body); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		c := app.NewContext(0)
		c.Set("user_id", uint(3))
		c.Set("tenant_id", uint64(1))
		c.Request.Header.SetMethod("POST")
		c.Request.Header.Set("Content-Type", w.FormDataContentType())
		c.Request.SetBody(buf.Bytes())
		UploadDocument(context.Background(), c)
		if c.Response.StatusCode() != 200 {
			t.Fatalf("状态 %d: %s", c.Response.StatusCode(), c.Response.Body())
		}
		var result struct{ Data uploadDocumentResponse }
		if err := json.Unmarshal(c.Response.Body(), &result); err != nil {
			t.Fatal(err)
		}
		return result.Data
	}
	first := upload("手册.txt", "正文", "")
	same := upload("手册.txt", "正文", "")
	second := upload("手册.txt", "修订", "")
	third := upload("新名.txt", "再次修订", strconv.FormatUint(first.DocumentID, 10))
	if first.DocumentID == 0 || first.JobID == 0 || first.Version != 1 || !same.Reused || same.JobID != first.JobID || second.Version != 2 || !second.Updated || third.Version != 3 || third.DocumentID != first.DocumentID || len(queue.messages) != 3 {
		t.Fatal(first, same, second, third, len(queue.messages))
	}
	for i, m := range queue.messages {
		if m.Payload["snapshot_version"] != json.Number(strconv.Itoa(i+1)) {
			t.Fatal(m)
		}
	}
}

// TestValidateKnowledgeFileSizeLimit50MB 验证知识文档校验允许 50MB 内的大 PDF 并拒绝超过 50MB 的文件。
func TestValidateKnowledgeFileSizeLimit50MB(t *testing.T) {
	t.Parallel()

	okHeader := &multipart.FileHeader{
		Filename: "DJI_Mini_4_Pro_User_Manual_chs.pdf",
		Size:     28 * 1024 * 1024,
	}
	ext, err := validateKnowledgeFile(okHeader)
	if err != nil {
		t.Fatalf("28MB PDF 应当通过校验，实际失败: %v", err)
	}
	if ext != "pdf" {
		t.Fatalf("ext = %q, want pdf", ext)
	}

	limitHeader := &multipart.FileHeader{
		Filename: "exact_50mb.pdf",
		Size:     maxKnowledgeFileSize,
	}
	if _, err := validateKnowledgeFile(limitHeader); err != nil {
		t.Fatalf("恰好 50MB 文件应当通过校验，实际失败: %v", err)
	}

	tooLargeHeader := &multipart.FileHeader{
		Filename: "too_large.pdf",
		Size:     maxKnowledgeFileSize + 1,
	}
	if _, err := validateKnowledgeFile(tooLargeHeader); err == nil {
		t.Fatalf("超过 50MB 的文件应当被拒绝")
	}
}
