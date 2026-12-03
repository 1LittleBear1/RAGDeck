package infrastructure

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	authpkg "interview-agents/internal/auth"
	"interview-agents/internal/config"
	answerapp "interview-agents/internal/contexts/answer/application"
	kbinfra "interview-agents/internal/contexts/kb/infrastructure"
	"interview-agents/internal/model"
	"interview-agents/internal/repository"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestAnswerProductionStreamCancelDuringRecv(t *testing.T) {
	disconnected := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(disconnected)
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			t.Error(err)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		if _, err := io.WriteString(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"一\"}}]}\n\n"); err != nil {
			t.Error(err)
			return
		}
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	gen := answerOpenAIGenerator{config: config.LLMConfig{APIKey: "fixture", BaseURL: srv.URL, ModelName: "fixture"}}
	reader, err := gen.Stream(ctx, answerapp.GenerationRequest{Query: "售后"})
	if err != nil {
		t.Fatal(err)
	}
	if v, err := reader.Next(); err != nil || v != "一" {
		t.Fatal(v, err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, nextErr := reader.Next()
		if nextErr == nil {
			t.Error("取消后返回了新正文")
		}
	}()
	cancel()
	select {
	case <-done:
	case <-time.After(150 * time.Millisecond):
		t.Fatal("模型流仍在读取")
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-disconnected:
	case <-time.After(time.Second):
		t.Fatal("上游连接未关闭")
	}
}
func TestAnswerKBAuthorizerEnforcesTenantOwnership(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:answer_infrastructure_authorizer?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开 SQLite 失败: %v", err)
	}
	if err := db.AutoMigrate(&model.KBKnowledgeBase{}, &model.RAGTenantKBPermission{}, &model.RAGTenant{}); err != nil {
		t.Fatalf("迁移知识库表失败: %v", err)
	}
	if err := db.Create(&model.RAGTenant{ID: 3, Name: "测试租户", Slug: "test", Status: "active"}).Error; err != nil {
		t.Fatal(err)
	}
	owned := &model.KBKnowledgeBase{TenantID: 3, UserID: 7, Name: "owned", Status: model.KBKnowledgeBaseStatusActive}
	foreign := &model.KBKnowledgeBase{TenantID: 4, UserID: 8, Name: "foreign", Status: model.KBKnowledgeBaseStatusActive}
	if err := db.Create(owned).Error; err != nil {
		t.Fatalf("创建本人知识库失败: %v", err)
	}
	if err := db.Create(foreign).Error; err != nil {
		t.Fatalf("创建其他租户知识库失败: %v", err)
	}
	if err := db.Create(&model.RAGTenantKBPermission{TenantID: 3, KBID: owned.ID, Permission: "read"}).Error; err != nil {
		t.Fatal(err)
	}
	previous := repository.DB
	repository.DB = db
	t.Cleanup(func() { repository.DB = previous })
	model.SetDBGetter(func() *gorm.DB { return db })
	t.Cleanup(func() {
		model.SetDBGetter(nil)
		sqlDB, sqlErr := db.DB()
		if sqlErr != nil {
			t.Errorf("获取底层数据库失败: %v", sqlErr)
			return
		}
		if closeErr := sqlDB.Close(); closeErr != nil {
			t.Errorf("关闭 SQLite 失败: %v", closeErr)
		}
	})

	ctx := authpkg.WithIdentity(context.Background(), &authpkg.Identity{
		AuthType: authpkg.AuthTypeJWT, TenantID: 3, UserID: 7, Role: "owner",
	})
	authorizer := newKBAuthorizer(kbinfra.NewKBRepositoryAdapter(), false, 0)
	if err := authorizer.Authorize(ctx, []uint64{owned.ID}); err != nil {
		t.Fatalf("本人知识库应允许访问: %v", err)
	}
	if err := db.Where("tenant_id = ? AND kb_id = ?", 3, owned.ID).Delete(&model.RAGTenantKBPermission{}).Error; err != nil {
		t.Fatal(err)
	}
	if err := authorizer.Authorize(ctx, []uint64{owned.ID}); answerapp.ErrorCodeOf(err) != answerapp.ErrorCodeForbidden {
		t.Fatalf("撤销授权后仍可问答: %v", err)
	}
	if err := authorizer.Authorize(ctx, []uint64{foreign.ID}); answerapp.ErrorCodeOf(err) != answerapp.ErrorCodeForbidden {
		t.Fatalf("其他租户错误码 = %q，期望 forbidden", answerapp.ErrorCodeOf(err))
	}
	if err := authorizer.Authorize(ctx, []uint64{99999}); answerapp.ErrorCodeOf(err) != answerapp.ErrorCodeKnowledgeBaseNotFound {
		t.Fatalf("不存在知识库错误码 = %q，期望 knowledge_base_not_found", answerapp.ErrorCodeOf(err))
	}
}

func TestAnswerGeneratorResolvesRuntimeModelPerRequest(t *testing.T) {
	called := false
	generator := &answerOpenAIGenerator{
		resolve: func(_ context.Context, tenantID, userID uint64) (config.LLMConfig, error) {
			called = true
			if tenantID != 3 || userID != 7 {
				t.Fatalf("身份 = (%d, %d)，期望 (3, 7)", tenantID, userID)
			}
			return config.LLMConfig{}, nil
		},
	}
	ctx := authpkg.WithIdentity(context.Background(), &authpkg.Identity{
		AuthType: authpkg.AuthTypeJWT, TenantID: 3, UserID: 7,
	})
	_, err := generator.Stream(ctx, answerapp.GenerationRequest{Query: "测试"})
	if !called {
		t.Fatal("应在每次回答请求中解析模型中心绑定")
	}
	if answerapp.ErrorCodeOf(err) != answerapp.ErrorCodeServiceUnavailable {
		t.Fatalf("错误码 = %q，期望 service_unavailable", answerapp.ErrorCodeOf(err))
	}
}

func TestAnswerKBAuthorizerDevBypassPolicy(t *testing.T) {
	authorizer := newKBAuthorizer(kbinfra.NewKBRepositoryAdapter(), false, 0)
	ctx := authpkg.WithIdentity(context.Background(), &authpkg.Identity{
		AuthType: authpkg.AuthTypeDevAdminBypass, UserID: 1,
	})
	if err := authorizer.Authorize(ctx, []uint64{1}); answerapp.ErrorCodeOf(err) != answerapp.ErrorCodeUnauthorized {
		t.Fatalf("关闭 bypass 时错误码 = %q，期望 unauthorized", answerapp.ErrorCodeOf(err))
	}
}
