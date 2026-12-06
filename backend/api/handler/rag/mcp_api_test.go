package rag

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"gorm.io/gorm"
	"interview-agents/internal/auth"
	kb "interview-agents/internal/contexts/kb/application"
	"interview-agents/internal/contexts/kb/domain"
	apperrors "interview-agents/internal/errors"
	"interview-agents/internal/service"
)

type catalogFixture struct {
	domain.KnowledgeBaseRepository
	ids []uint64
}

func (f *catalogFixture) ListByIDs(_ context.Context, ids []uint64) ([]*domain.KnowledgeBase, error) {
	f.ids = ids
	return []*domain.KnowledgeBase{
		{ID: 1, TenantID: 7, Name: "退货", Description: "Store Rules", Status: "active"},
		{ID: 2, TenantID: 7, Name: "未授权", Status: "active"},
		{ID: 3, TenantID: 99, Name: "其他租户", Status: "active"},
		{ID: 4, TenantID: 7, Name: "停用", Status: "disabled"},
		{ID: 5, TenantID: 7, Name: "账单", Status: "active"},
	}, nil
}

type countFixture struct{ domain.DocumentRepository }

func (countFixture) ListByKbID(context.Context, uint64, int, int) ([]*domain.Document, int64, error) {
	return nil, 12, nil
}

type publicFixture struct {
	db               *gorm.DB
	h                *server.Hertz
	key, readKey     string
	kbID             uint64
	read             kb.QueryDocumentOutlineCommand
	window           kb.ReadChunkWindowCommand
	upload           kb.UploadDocumentCommand
	imported         kb.ImportURLCommand
	uploads, imports int
	importErr        error
	reused           bool
	catalog          *catalogFixture
}

func (f *publicFixture) GetOutline(_ context.Context, cmd kb.QueryDocumentOutlineCommand) (kb.DocumentOutlineResult, error) {
	f.read = cmd
	return kb.DocumentOutlineResult{DocumentVersionInfo: kb.DocumentVersionInfo{KBID: f.kbID}, NodeCount: 3, Nodes: []*domain.OutlineTreeNode{
		{OutlineNodeRecord: domain.OutlineNodeRecord{Title: "根"}, Children: []*domain.OutlineTreeNode{{OutlineNodeRecord: domain.OutlineNodeRecord{Title: "子节点"}}}},
		{OutlineNodeRecord: domain.OutlineNodeRecord{Title: "未返回章节"}},
	}}, nil
}
func (f *publicFixture) ReadChunkWindow(_ context.Context, cmd kb.ReadChunkWindowCommand) (kb.ChunkWindowResult, error) {
	f.window = cmd
	return kb.ChunkWindowResult{DocumentVersionInfo: kb.DocumentVersionInfo{KBID: f.kbID}}, nil
}
func (f *publicFixture) Upload(_ context.Context, cmd kb.UploadDocumentCommand) (kb.UploadDocumentResult, error) {
	f.upload = cmd
	f.uploads++
	return kb.UploadDocumentResult{DocumentID: 108, JobID: 512, Reused: f.reused}, nil
}
func (f *publicFixture) ImportURL(_ context.Context, cmd kb.ImportURLCommand) (kb.ImportURLResult, error) {
	f.imported = cmd
	f.imports++
	return kb.ImportURLResult{DocumentID: 109, JobID: 513, Title: "网页", Reused: f.reused}, f.importErr
}

func newPublicFixture(t *testing.T) *publicFixture {
	t.Helper()
	db := openDiagnosisTestDB(t)
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := pool.Close(); err != nil {
			t.Error(err)
		}
	})
	ids := []uint64{1, 3, 4, 5}
	f := &publicFixture{
		h: server.Default(), db: db, kbID: 1, catalog: &catalogFixture{},
		key:     seedDiagnosisAPIKey(t, db, 1, 7, "active", nil, []string{"retrieve", "ingest"}, ids),
		readKey: seedDiagnosisAPIKey(t, db, 2, 7, "active", nil, []string{"retrieve"}, ids),
	}
	original, quota := publicAPI, consumeDailyAPICallQuota
	InitMCPPublicAPIHandler(service.NewAPIKeyAuthServiceFromDB(db), kb.NewKBService(f.catalog, countFixture{}, nil, nil, nil, nil, nil, nil, nil), f, f, f)
	consumeDailyAPICallQuota = func(id uint64) error {
		if id != 7 {
			t.Fatalf("意外的配额租户 %d", id)
		}
		return nil
	}
	t.Cleanup(func() { publicAPI = original; consumeDailyAPICallQuota = quota })
	f.h.GET("/v1/knowledge-bases", ListKnowledgeBases)
	f.h.GET("/v1/docs/:doc_id/outline", GetDocumentOutline)
	f.h.GET("/v1/docs/:doc_id/chunks/window", GetDocumentChunkWindow)
	f.h.POST("/v1/knowledge-bases/:kb_id/ingest", IngestDocument)
	return f
}
func (f *publicFixture) request(t *testing.T, path, key, body string, status int) string {
	t.Helper()
	method := "GET"
	var input *ut.Body
	if strings.HasSuffix(path, "/ingest") || strings.HasSuffix(path, "/cancel") {
		method = "POST"
		input = &ut.Body{Body: strings.NewReader(body), Len: len(body)}
	}
	res := ut.PerformRequest(f.h.Engine, method, path, input, ut.Header{Key: "Authorization", Value: "Bearer " + key}).Result()
	if res.StatusCode() != status {
		t.Fatalf("%s 状态 %d，期望 %d，响应 %s", path, res.StatusCode(), status, res.Body())
	}
	var envelope struct {
		Code    int             `json:"code"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(res.Body(), &envelope); err != nil {
		t.Fatal(err)
	}
	if status == 200 && (envelope.Code != 0 || envelope.Message != "success") {
		t.Fatal(string(res.Body()))
	}
	if status != 200 {
		return string(res.Body())
	}
	return string(envelope.Data)
}
func TestPublicCatalogAndQuota(t *testing.T) {
	f := newPublicFixture(t)
	result := f.request(t, "/v1/knowledge-bases?q=sToRe", f.key, "", 200)
	var list struct {
		Items []kb.AuthorizedKB
		Total int
	}
	if err := json.Unmarshal([]byte(result), &list); err != nil {
		t.Fatal(err)
	}
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].KBID != 1 || list.Items[0].DocumentCount != 12 || !slices.Equal(f.catalog.ids, []uint64{1, 3, 4, 5}) {
		t.Fatal(list, f.catalog.ids)
	}
	result = f.request(t, "/v1/knowledge-bases", f.key, "", 200)
	if err := json.Unmarshal([]byte(result), &list); err != nil {
		t.Fatal(err)
	}
	if list.Total != 2 || len(list.Items) != 2 || list.Items[1].KBID != 5 {
		t.Fatal(list)
	}
	old := internalAgentJWTManager
	manager := auth.NewJWTManager(auth.JWTConfig{Secret: "public-api-test-secret"})
	SetInternalAgentJWTManager(manager)
	t.Cleanup(func() { SetInternalAgentJWTManager(old) })
	token, err := manager.GenerateInternalAgentToken(11, 7, "member", []uint64{1}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	f.request(t, "/v1/knowledge-bases", token, "", 200)
	if !slices.Equal(f.catalog.ids, []uint64{1}) {
		t.Fatal(f.catalog.ids)
	}
	f.request(t, "/v1/knowledge-bases/1/ingest", token, "{}", 403)
	consumeDailyAPICallQuota = func(uint64) error { return errors.New("storage unavailable") }
	f.request(t, "/v1/knowledge-bases", f.key, "", 503)
	consumeDailyAPICallQuota = func(uint64) error { return apperrors.NewTooManyRequestsError("quota") }
	f.request(t, "/v1/knowledge-bases", f.key, "", 429)
}

func TestPublicDocumentReads(t *testing.T) {
	f := newPublicFixture(t)
	const outline = "/v1/docs/99/outline"
	const window = "/v1/docs/99/chunks/window"
	result := f.request(t, outline+"?version=2&max_nodes=2", f.key, "", 200)
	var tree struct {
		kb.DocumentOutlineResult
		Returned  int `json:"returned_node_count"`
		Truncated bool
	}
	if err := json.Unmarshal([]byte(result), &tree); err != nil {
		t.Fatal(err)
	}
	if tree.NodeCount != 3 || tree.Returned != 2 || !tree.Truncated || len(tree.Nodes) != 1 || len(tree.Nodes[0].Children) != 1 || tree.Nodes[0].Children[0].Title != "子节点" {
		t.Fatal(result)
	}
	if f.read.DocumentID != 99 || f.read.Version != 2 || f.read.Scope != (domain.ActorScope{APIKey: true, UserID: 11, TenantID: 7}) || !slices.Equal(f.read.AllowedKBIDs, []uint64{1, 3, 4, 5}) {
		t.Fatal(f.read)
	}
	f.request(t, window+"?chunk_index=0", f.key, "", 200)
	if *f.window.Before != 1 || *f.window.After != 1 || *f.window.ChunkIndex != 0 || *f.window.MaxChars != 8000 {
		t.Fatal(f.window)
	}
	for _, path := range []string{outline + "?version=-1", outline + "?max_nodes=301", outline + "?max_nodes=0", window, window + "?chunk_index=0&before=4", window + "?chunk_index=0&after=-1", window + "?chunk_index=-1", window + "?chunk_index=0&max_chars=16001"} {
		f.request(t, path, f.key, "", 400)
	}
	f.kbID = 2
	for _, path := range []string{outline, window + "?chunk_index=0"} {
		result = f.request(t, path, f.key, "", 403)
		if !strings.Contains(result, "PERMISSION_DENIED") || strings.Contains(result, "子节点") {
			t.Fatal(result)
		}
	}
}

func TestPublicIngestModesAndAuthorization(t *testing.T) {
	f := newPublicFixture(t)
	const path = "/v1/knowledge-bases/1/ingest"
	if res := f.request(t, path, f.readKey, "{", 403); !strings.Contains(res, "API key does not allow ingest") {
		t.Fatal(res)
	}
	f.request(t, "/v1/knowledge-bases/2/ingest", f.key, "{}", 403)
	for _, body := range []string{`{}`, `{"url":"https://example.com","content":"abc"}`, `{"content":"正文"}`, fmt.Sprintf(`{"title":"%s","content":"abc"}`, strings.Repeat("字", 201))} {
		f.request(t, path, f.key, body, 400)
	}
	f.request(t, path, f.key, fmt.Sprintf(`{"title":"大","content":"%s"}`, strings.Repeat("中", 34134)), 413)
	if f.uploads != 0 || f.imports != 0 {
		t.Fatal("非法请求已触发入库")
	}
	result := f.request(t, path, f.key, `{"tenant_id":8,"user_id":99,"title":"../政策","content":"正文"}`, 200)
	if !strings.Contains(result, `"task_id":"512"`) || !strings.Contains(result, `"poll_interval_ms":2000`) || !strings.Contains(result, `"task_status":"working"`) || !strings.Contains(result, `"job_id":512`) || !strings.Contains(result, `"document_id":108`) || !strings.Contains(result, `"status":"queued"`) || !strings.Contains(result, `"source_type":"note"`) {
		t.Fatal(result)
	}
	if f.upload.Scope != (domain.ActorScope{TenantID: 7, UserID: 11, APIKey: true}) || strings.ContainsAny(f.upload.FileName, `/\`) || strings.Contains(f.upload.FileName, "..") || !strings.HasSuffix(f.upload.FileName, ".md") || string(f.upload.Content) != "# ../政策\n\n正文" || f.upload.Hash != fmt.Sprintf("%x", sha256.Sum256(f.upload.Content)) {
		t.Fatal(f.upload)
	}
	f.reused = true
	result = f.request(t, path, f.key, `{"title":"政策","content":"# 现有标题\n\n正文"}`, 200)
	if !strings.Contains(result, `"task_status":"completed"`) || !strings.Contains(result, `"poll_interval_ms":0`) || !strings.Contains(result, `"status":"reused"`) || !strings.Contains(result, `"reused":true`) || string(f.upload.Content) != "# 现有标题\n\n正文" {
		t.Fatal(result)
	}
	f.reused = false
	result = f.request(t, path, f.key, `{"url":"https://example.com/p"}`, 200)
	if f.imported.KBID != 1 || f.imported.URL != "https://example.com/p" || !strings.Contains(result, `"source_type":"url"`) || !strings.Contains(result, `"job_id":513`) {
		t.Fatal(result)
	}
	for cause, status := range map[error]int{domain.ErrSSRFBlocked: 400, domain.ErrURLBodyTooLarge: 413, domain.ErrURLContentInsufficient: 422, domain.ErrURLFetchRateLimited: 429, domain.ErrURLFetchFailed: 502} {
		f.importErr = cause
		f.request(t, path, f.key, `{"url":"https://example.com/p"}`, status)
	}
	publicAPI.uploader = nil
	f.request(t, path, f.key, "{}", 503)
}
