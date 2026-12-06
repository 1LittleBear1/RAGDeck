package kb

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"interview-agents/internal/auth"
	"interview-agents/internal/model"
	"interview-agents/internal/repository"
	"interview-agents/internal/testutil"
)

func TestDocumentReadHTTP(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.RAGTenant{}, &model.RAGTenantKBPermission{}, &model.KBKnowledgeBase{}, &model.KBDocument{}, &testutil.SQLiteOutlineNode{}, &model.KBDocumentChunkSnapshot{}); err != nil {
		t.Fatal(err)
	}
	oldRepo, oldModel := repository.DB, model.GetDB()
	repository.DB = db
	model.SetDBGetter(repository.GetDB)
	t.Cleanup(func() { repository.DB = oldRepo; model.SetDBGetter(func() *gorm.DB { return oldModel }) })
	for _, r := range []any{
		&model.RAGTenant{ID: 2, Slug: "t"},
		&model.RAGTenantKBPermission{TenantID: 2, KBID: 1, Permission: "read"},
		&model.KBKnowledgeBase{ID: 1, UserID: 4, TenantID: 2, Name: "指南"},
		&[]model.KBDocument{{ID: 1, TenantID: 2, KbID: 1, ActiveVersion: 2, FileName: "指南.md"}, {ID: 2, KbID: 1}},
		&[]model.KBDocumentOutlineNode{{TenantID: 2, KbID: 1, DocumentID: 1, Version: 2, Title: "新版", NodeKey: "根", Level: 1}, {TenantID: 2, KbID: 1, DocumentID: 1, Version: 1, Title: "旧版", NodeKey: "根", Level: 1}},
		&[]model.KBDocumentChunkSnapshot{{TenantID: 2, KbID: 1, DocumentID: 1, Version: 2, Content: "中文🙂"}, {TenantID: 2, KbID: 1, DocumentID: 1, Version: 1, Content: "旧内容"}},
	} {
		if err := db.Create(r).Error; err != nil {
			t.Fatal(err)
		}
	}
	h := server.Default()
	user, tenant := uint(4), uint64(2)
	h.Use(func(ctx context.Context, c *app.RequestContext) {
		c.Set("user_id", user)
		c.Set("tenant_id", tenant)
		if user != 0 {
			ctx = auth.WithIdentity(ctx, &auth.Identity{AuthType: auth.AuthTypeJWT, UserID: user, TenantID: tenant, Role: string(c.GetHeader("Role"))})
		}
		c.Next(ctx)
	})
	h.POST("/docs/:doc_id/outline/summarize", SummarizeDocumentOutline)
	for _, tc := range []struct {
		user   uint
		tenant uint64
		role   string
		want   int
	}{{0, 0, "", 401}, {4, 2, "viewer", 403}, {4, 3, "admin", 403}, {4, 2, "member", 403}} {
		user, tenant = tc.user, tc.tenant
		res := ut.PerformRequest(h.Engine, "POST", "/docs/1/outline/summarize", nil, ut.Header{Key: "Role", Value: tc.role}).Result()
		if res.StatusCode() != tc.want {
			t.Fatal(tc, res.StatusCode(), string(res.Body()))
		}
	}
	user, tenant = 4, 2
	h.GET("/docs/:doc_id/outline", GetDocumentOutline)
	h.GET("/docs/:doc_id/chunks/window", GetDocumentChunkWindow)
	get := func(path string, status int) string {
		t.Helper()
		res := ut.PerformRequest(h.Engine, "GET", "/docs/"+path, nil).Result()
		if res.StatusCode() != status {
			t.Fatalf("%s 得到 %d，期望 %d：%s", path, res.StatusCode(), status, res.Body())
		}
		return string(res.Body())
	}
	for _, tc := range []struct{ suffix, title string }{{"", "新版"}, {"?version=1", "旧版"}} {
		body := get("1/outline"+tc.suffix, 200)
		for _, want := range []string{`"summary_status":"pending"`, `"summary":""`, `"pending_count":1`, `"ready_count":0`, `"failed_count":0`, `"skipped_count":0`} {
			if !strings.Contains(body, want) {
				t.Fatal(body)
			}
		}
		var envelope struct {
			Data struct {
				Nodes         []struct{ Title string }
				Sections      []outlineSection
				ActiveVersion int `json:"active_version"`
			}
		}
		if err := json.Unmarshal([]byte(body), &envelope); err != nil {
			t.Fatal(err)
		}
		d := envelope.Data
		if d.ActiveVersion != 2 || len(d.Nodes) != 1 || len(d.Sections) != 1 || d.Nodes[0].Title != tc.title || d.Sections[0].ID != "根" {
			t.Fatal(body)
		}
	}
	body := get("1/chunks/window?chunk_index=0&max_chars=2", 200)
	for _, field := range []string{`"content":"中文"`, `"is_target":true`, `"truncated":true`, `"center_chunk_index":0`} {
		if !strings.Contains(body, field) {
			t.Fatal(body)
		}
	}
	if body := get("1/chunks/window?chunk_start=0&chunk_end=0&version=1", 200); !strings.Contains(body, "旧内容") {
		t.Fatal(body)
	}
	for _, path := range []string{"bad/outline", "0/outline", "1/outline?version=-1", "1/outline?version=4294967296", "1/chunks/window", "1/chunks/window?before=&chunk_index=0", "1/chunks/window?chunk_index=x", "1/chunks/window?chunk_start=0", "1/chunks/window?chunk_index=9"} {
		get(path, 400)
	}
	for _, path := range []string{"2/outline", "2/chunks/window?chunk_index=0", "1/outline?version=9"} {
		if body := get(path, 409); !strings.Contains(body, "快照") {
			t.Fatal(body)
		}
	}
	tenant = 3
	for _, suffix := range []string{"/outline", "/chunks/window?chunk_index=0"} {
		if denied, missing := get("1"+suffix, 404), get("99"+suffix, 404); denied != missing {
			t.Fatal(denied, missing)
		}
	}
	user = 0
	get("1/outline", 401)
	get("1/chunks/window?chunk_index=0", 401)
}
