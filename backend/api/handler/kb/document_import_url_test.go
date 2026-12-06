package kb

import (
	"context"
	"errors"
	"fmt"
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"interview-agents/internal/contexts/kb/application"
	"interview-agents/internal/contexts/kb/domain"
	"interview-agents/internal/contexts/kb/infrastructure"
	"interview-agents/internal/model"
	"strings"
	"testing"
)

func TestURLImportHTTPValidation(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.KBKnowledgeBase{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.KBKnowledgeBase{ID: 2, UserID: 4, TenantID: 7, Name: "店铺"}).Error; err != nil {
		t.Fatal(err)
	}
	previousFactory := getKBFactory()
	factory, err := infrastructure.NewFactory()
	if err != nil {
		t.Fatal(err)
	}
	kbFactory = factory
	t.Cleanup(func() { kbFactory = previousFactory })
	old := model.GetDB()
	model.SetDBGetter(func() *gorm.DB { return db })
	t.Cleanup(func() { model.SetDBGetter(func() *gorm.DB { return old }) })
	h := server.Default()
	scope := domain.ActorScope{}
	h.Use(func(ctx context.Context, c *app.RequestContext) {
		c.Set("user_id", scope.UserID)
		c.Set("tenant_id", scope.TenantID)
		c.Next(ctx)
	})
	h.POST("/:kb_id/docs/import-url", ImportURLDocument)
	request := func(id, body string, want int) {
		t.Helper()
		res := ut.PerformRequest(h.Engine, "POST", "/"+id+"/docs/import-url", &ut.Body{Body: strings.NewReader(body), Len: len(body)}).Result()
		if res.StatusCode() != want {
			t.Fatalf("期望 %d，得到 %d %s", want, res.StatusCode(), res.Body())
		}
	}
	body := `{"url":"http://127.0.0.1"}`
	request("2", body, 401)
	scope = domain.ActorScope{UserID: 4, TenantID: 99}
	request("2", body, 404)
	scope.TenantID = 7
	for _, id := range []string{"0", "-1", "bad"} {
		request(id, body, 400)
	}
	for _, raw := range []string{"{", `{"url": " "}`, `{"url":12}`} {
		request("2", raw, 400)
	}
	for range 5 {
		request("2", body, 400)
	}
	request("2", body, 429)
}

func TestURLImportHTTPErrors(t *testing.T) {
	for err, status := range map[error]int{application.ErrKBNotFound: 404, domain.ErrSSRFBlocked: 400, domain.ErrInvalidImportURL: 400,
		domain.ErrURLContentTypeUnsupported: 400, domain.ErrURLBodyTooLarge: 413, domain.ErrURLContentInsufficient: 422, domain.ErrURLFetchRateLimited: 429,
		domain.ErrURLFetchFailed: 502, errors.New("内部连接详情"): 500} {
		c := app.NewContext(0)
		writeURLImportError(context.Background(), c, fmt.Errorf("内部连接详情：%w", err))
		body := string(c.Response.Body())
		if c.Response.StatusCode() != status || strings.Contains(body, "内部连接详情") {
			t.Fatal(err, status, body)
		}
		if (err == domain.ErrSSRFBlocked || err == domain.ErrURLContentInsufficient) && !strings.Contains(body, err.Error()) {
			t.Fatal(body)
		}
	}
}
