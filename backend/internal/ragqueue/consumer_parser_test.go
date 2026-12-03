package ragqueue

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"interview-agents/internal/model"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"interview-agents/internal/config"
	"interview-agents/internal/documentparser"
)

func TestExtractNormalizedKnowledgeDocumentLocalMarkdown(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "api.md")
	if err := os.WriteFile(path, []byte("| 字段 | 含义 |\n|---|---|\n| id | 编号 |\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	doc, sidecarPath, err := extractNormalizedKnowledgeDocument(context.Background(), path, "md", "api.md")
	if err != nil {
		t.Fatalf("extractNormalizedKnowledgeDocument returned error: %v", err)
	}
	if len(doc.Tables) != 1 {
		t.Fatalf("expected markdown table sidecar, got %d", len(doc.Tables))
	}
	if filepath.Base(sidecarPath) != "api.md.normalized.json" {
		t.Fatalf("sidecarPath = %q", sidecarPath)
	}
	if _, err := os.Stat(sidecarPath); err != nil {
		t.Fatalf("sidecar should exist: %v", err)
	}
}

func TestExtractNormalizedKnowledgeDocumentPDFUsesPypdfium2AndCanonicalizes(t *testing.T) {
	oldConfig := config.Global
	t.Cleanup(func() {
		config.Global = oldConfig
	})

	var gotOptions map[string]interface{}
	parser := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatalf("ParseMultipartForm: %v", err)
		}
		if got := r.FormValue("file_type"); got != "pdf" {
			t.Fatalf("file_type = %q, want pdf", got)
		}
		if err := json.Unmarshal([]byte(r.FormValue("options")), &gotOptions); err != nil {
			t.Fatalf("decode options: %v", err)
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(documentparser.NormalizedDocument{
			ContentMarkdown: "## 1.3 TPS\n\n## 消息收发 计算规则\n\n- 消息大小以 4 KB 为最小计量单位，不足 4 KB 按照 4 KB 计算。例如，消息收发 TPS 为（ 16/4 ） × （ 5000+5000 ） =40000 次 / 秒。",
			Source: documentparser.NormalizedSource{
				FileName: "billing.pdf",
				FileType: "pdf",
			},
			Quality: documentparser.ParseQuality{Status: "ok", Score: 1},
			Extractor: documentparser.ExtractorInfo{
				Provider: "docling",
				Version:  "test",
			},
		})
	}))
	defer parser.Close()

	config.Global.RAG.DocumentParser = config.DocumentParserConfig{
		Provider:    "http",
		Engine:      "docling",
		Endpoint:    parser.URL,
		TimeoutMS:   5000,
		StrictMode:  true,
		SaveSidecar: true,
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "billing.pdf")
	if err := os.WriteFile(path, []byte("%PDF"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	doc, sidecarPath, err := extractNormalizedKnowledgeDocument(context.Background(), path, "pdf", "billing.pdf")
	if err != nil {
		t.Fatalf("extractNormalizedKnowledgeDocument returned error: %v", err)
	}
	if gotOptions["pdf_backend"] != "pypdfium2" {
		t.Fatalf("pdf_backend option = %v, want pypdfium2; options=%v", gotOptions["pdf_backend"], gotOptions)
	}
	if !hasHeadingWithAll(doc.ContentMarkdown, "1.3", "消息收发", "TPS", "计算规则") {
		t.Fatalf("canonical markdown did not merge PDF heading:\n%s", doc.ContentMarkdown)
	}
	if strings.Contains(doc.ContentMarkdown, "## 1.3 TPS\n\n## 消息收发") {
		t.Fatalf("canonical markdown should repair split PDF heading boundaries, got:\n%s", doc.ContentMarkdown)
	}
	if doc.ContentMarkdownRaw == "" || doc.Canonicalization.Version == "" {
		t.Fatalf("canonical metadata should be populated: raw=%q canonical=%+v", doc.ContentMarkdownRaw, doc.Canonicalization)
	}
	if filepath.Base(sidecarPath) != "billing.pdf.normalized.json" {
		t.Fatalf("sidecarPath = %q", sidecarPath)
	}
}

func hasHeadingWithAll(markdown string, terms ...string) bool {
	for _, line := range strings.Split(markdown, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		matched := true
		for _, term := range terms {
			if !strings.Contains(line, term) {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}

func TestBuildParseErrorSidecar(t *testing.T) {
	err := &documentparser.ProviderError{
		Code:    "parse_failed",
		Message: "failed to parse page 3",
		Stage:   "ocr",
		Page:    3,
	}
	sidecar := buildParseErrorSidecar(err)
	if sidecar.ErrorCode != "parse_failed" {
		t.Fatalf("ErrorCode = %q", sidecar.ErrorCode)
	}
	if sidecar.Stage != "ocr" || sidecar.Page != 3 {
		t.Fatalf("stage/page = %q/%d", sidecar.Stage, sidecar.Page)
	}
}

// TestExtractNormalizedKnowledgeDocumentRejectsEmptyFilePath 验证空文件路径直接报错，避免后续无谓 IO
func TestExtractNormalizedKnowledgeDocumentRejectsEmptyFilePath(t *testing.T) {
	doc, sidecarPath, err := extractNormalizedKnowledgeDocument(context.Background(), "", "md", "empty.md")
	if err == nil {
		t.Fatalf("expected error for empty file path, got doc=%+v sidecar=%q", doc, sidecarPath)
	}
	if !strings.Contains(err.Error(), "file path is empty") {
		t.Fatalf("error = %v, want file path is empty", err)
	}
}

// TestExtractNormalizedKnowledgeDocumentRejectsMissingFile 验证源文件不存在时报错且错误可被上游分类
func TestExtractNormalizedKnowledgeDocumentRejectsMissingFile(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does_not_exist.md")
	_, _, err := extractNormalizedKnowledgeDocument(context.Background(), missing, "md", "does_not_exist.md")
	if err == nil {
		t.Fatalf("expected error for missing file")
	}
	if !strings.Contains(err.Error(), "failed to read source file") {
		t.Fatalf("error = %v, want failed to read source file", err)
	}
}

// TestExtractNormalizedKnowledgeDocumentRejectsEmptyFileType 验证文件类型为空时报错，避免走入默认分支
func TestExtractNormalizedKnowledgeDocumentRejectsEmptyFileType(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.bin")
	if err := os.WriteFile(path, []byte("payload"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	_, _, err := extractNormalizedKnowledgeDocument(context.Background(), path, "", "data.bin")
	if err == nil {
		t.Fatalf("expected error for empty file type")
	}
	if !strings.Contains(err.Error(), "file type is empty") {
		t.Fatalf("error = %v, want file type is empty", err)
	}
}

// TestExtractNormalizedKnowledgeDocumentRejectsUnsupportedFileType 验证既非本地又非 Provider 支持的文件类型被拒绝
func TestExtractNormalizedKnowledgeDocumentRejectsUnsupportedFileType(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "archive.csv")
	if err := os.WriteFile(path, []byte("a,b,c"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	_, _, err := extractNormalizedKnowledgeDocument(context.Background(), path, "csv", "archive.csv")
	if err == nil {
		t.Fatalf("expected error for unsupported file type")
	}
	if !strings.Contains(err.Error(), "unsupported file type: csv") {
		t.Fatalf("error = %v, want unsupported file type: csv", err)
	}
}

// TestExtractNormalizedKnowledgeDocumentSavesErrorSidecarOnProviderFailure 验证 Provider 解析失败时落地错误 sidecar，便于排障回放
func TestExtractNormalizedKnowledgeDocumentSavesErrorSidecarOnProviderFailure(t *testing.T) {
	oldConfig := config.Global
	t.Cleanup(func() {
		config.Global = oldConfig
	})

	// 上游 Provider 返回 400，并以 ProviderError JSON 体描述失败原因
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error_code":"docling_http_error","message":"invalid pdf","stage":"parse","retryable":false}`))
	}))
	defer upstream.Close()

	config.Global.RAG.DocumentParser = config.DocumentParserConfig{
		Provider:    "http",
		Engine:      "docling",
		Endpoint:    upstream.URL,
		TimeoutMS:   5000,
		SaveSidecar: true,
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "broken.pdf")
	if err := os.WriteFile(path, []byte("%PDF"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	doc, _, err := extractNormalizedKnowledgeDocument(context.Background(), path, "pdf", "broken.pdf")
	if err == nil {
		t.Fatalf("expected provider error, got doc=%+v", doc)
	}
	// buildParseErrorSidecar 通过 errors.As 提取 ProviderError，错误码应透传到 sidecar
	if !strings.Contains(err.Error(), "docling_http_error") {
		t.Fatalf("error = %v, want docling_http_error", err)
	}

	// 错误 sidecar 应落地，且包含原始 Provider 错误码与 stage
	sidecarPath := path + ".normalized.error.json"
	if _, statErr := os.Stat(sidecarPath); statErr != nil {
		t.Fatalf("error sidecar should be persisted: %v", statErr)
	}
	raw, readErr := os.ReadFile(sidecarPath)
	if readErr != nil {
		t.Fatalf("read sidecar: %v", readErr)
	}
	var sidecar documentparser.ErrorSidecar
	if jsonErr := json.Unmarshal(raw, &sidecar); jsonErr != nil {
		t.Fatalf("decode sidecar: %v", jsonErr)
	}
	if sidecar.ErrorCode != "docling_http_error" || sidecar.Stage != "parse" {
		t.Fatalf("sidecar = %+v, want ErrorCode=docling_http_error Stage=parse", sidecar)
	}
}

func TestLiteParserDispatchAndRetry(t *testing.T) {
	original := config.Global.RAG.DocumentParser
	t.Cleanup(func() { config.Global.RAG.DocumentParser = original })
	config.Global.RAG.DocumentParser = config.DocumentParserConfig{Provider: "local"}
	for _, ext := range []string{"md", "markdown", "txt", "pdf"} {
		path := filepath.Join(t.TempDir(), "例子."+ext)
		if err := os.WriteFile(path, []byte("签收后请保留回执。"), 0600); err != nil {
			t.Fatal(err)
		}
		doc, _, err := extractNormalizedKnowledgeDocument(t.Context(), path, ext, filepath.Base(path))
		if ext != "pdf" {
			if err != nil || doc == nil || !strings.Contains(doc.ContentMarkdown, "回执") {
				t.Fatal(ext, err)
			}
			continue
		}
		var pe *documentparser.ProviderError
		if !errors.As(err, &pe) || pe.Code != "PARSER_NOT_CONFIGURED" || isKnowledgeIngestRetryable(knowledgeIngestErrorTypeParse, buildKnowledgeIngestError(knowledgeIngestErrorTypeParse, "解析失败", err)) {
			t.Fatal(err)
		}
		raw, readErr := os.ReadFile(path + ".normalized.error.json")
		if readErr != nil {
			t.Fatal(readErr)
		}
		var side documentparser.ErrorSidecar
		if err := json.Unmarshal(raw, &side); err != nil {
			t.Fatal(err)
		}
		if side.ErrorCode != pe.Code || side.Message != pe.Message {
			t.Fatal(side)
		}
	}
}

func TestLitePDFPersistsFailureWithoutRequeue(t *testing.T) {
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
	if err = db.AutoMigrate(&model.KBIngestJob{}, &model.KBDocument{}); err != nil {
		t.Fatal(err)
	}
	model.SetDBGetter(func() *gorm.DB { return db })
	t.Cleanup(func() { model.SetDBGetter(nil) })
	flag := config.Global.RAG.FeatureFlags.EnableIngestRetry
	config.Global.RAG.FeatureFlags.EnableIngestRetry = true
	t.Cleanup(func() { config.Global.RAG.FeatureFlags.EnableIngestRetry = flag })
	doc := model.KBDocument{ID: 11, KbID: 2, FileName: "说明.pdf", Status: model.KBDocumentStatusProcessing}
	if err = db.Create(&doc).Error; err != nil {
		t.Fatal(err)
	}
	start := time.Now().Truncate(time.Millisecond)
	job := model.KBIngestJob{ID: 21, KbID: 2, DocumentID: doc.ID, StartedAt: &start, Status: model.KBIngestJobStatusProcessing, SnapshotVersion: doc.LatestVersion}
	if err = db.Create(&job).Error; err != nil {
		t.Fatal(err)
	}
	if job.SnapshotVersion > 0 {
		if err = db.AutoMigrate(&model.KBDocumentVersion{}); err != nil {
			t.Fatal(err)
		}
	}
	_, cause := documentparser.NewProvider(documentparser.ProviderConfig{Provider: "local"})
	if cause == nil {
		t.Fatal("缺少解析器应当失败")
	}
	err = handleKnowledgeIngestFailure(&job, KnowledgeIngestPayload{KBID: 2, DocumentID: doc.ID, JobID: job.ID}, start, buildKnowledgeIngestError(knowledgeIngestErrorTypeParse, "解析", cause), start)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.First(&job, job.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.First(&doc, doc.ID).Error; err != nil {
		t.Fatal(err)
	}
	if job.Status != model.KBIngestJobStatusFailed || job.RetryCount != 0 || job.NextRetryAt != nil || doc.Status != model.KBDocumentStatusFailed || !strings.Contains(doc.ErrorMsg, "--profile parser") {
		t.Fatal(job.Status, job.RetryCount, doc.Status, doc.ErrorMsg)
	}
	calls := 0
	msg := &Message{Payload: map[string]any{"user_id": 1, "job_id": int(job.ID), "kb_id": 2, "document_id": int(doc.ID), "file_path": "说明.pdf"}}
	if err := handleKnowledgeIngest(t.Context(), msg, nil, func(context.Context, KnowledgeIngestPayload) (int, knowledgeIngestStats, error) {
		calls++
		return 0, knowledgeIngestStats{}, cause
	}); err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatal("终态任务被重新解析")
	}
}
