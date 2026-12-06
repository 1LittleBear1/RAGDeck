package rag

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	retrievalapp "interview-agents/internal/contexts/retrieval/application"
	"net/http"
	"strings"
	"testing"
	"time"

	kbhandler "interview-agents/api/handler/kb"
	authpkg "interview-agents/internal/auth"
	"interview-agents/internal/model"
	"interview-agents/internal/repository"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/cloudwego/hertz/pkg/protocol"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestRetrieveRejectsAPIKeyAuthenticationAndScopeFailures(t *testing.T) {
	db := setupRetrieveTestDB(t)
	validKey := seedRetrieveAPIKey(t, db, 1, "active", nil, []string{"retrieve"}, []uint64{1})
	missingPermissionKey := seedRetrieveAPIKey(t, db, 2, "active", nil, []string{"audit"}, []uint64{1})
	legacyUnscopedKey := seedRetrieveAPIKey(t, db, 3, "active", nil, []string{"retrieve"}, nil)
	revokedKey := seedRetrieveAPIKey(t, db, 4, "revoked", nil, []string{"retrieve"}, []uint64{1})
	past := time.Now().Add(-time.Hour)
	expiredKey := seedRetrieveAPIKey(t, db, 5, "active", &past, []string{"retrieve"}, []uint64{1})
	inactiveKey := seedRetrieveAPIKey(t, db, 6, "inactive", nil, []string{"retrieve"}, []uint64{1})

	tests := []struct {
		name       string
		key        string
		kbID       uint64
		wantStatus int
		wantCode   string
	}{
		{name: "invalid", key: "rag_invalid_but_long_enough", kbID: 1, wantStatus: 401, wantCode: authpkg.ErrCodeInvalidAPIKey},
		{name: "revoked", key: revokedKey, kbID: 1, wantStatus: 401, wantCode: authpkg.ErrCodeAPIKeyRevoked},
		{name: "expired", key: expiredKey, kbID: 1, wantStatus: 401, wantCode: authpkg.ErrCodeAPIKeyExpired},
		{name: "inactive", key: inactiveKey, kbID: 1, wantStatus: 401, wantCode: authpkg.ErrCodeAPIKeyInactive},
		{name: "missing retrieve", key: missingPermissionKey, kbID: 1, wantStatus: 403, wantCode: authpkg.ErrCodePermissionDenied},
		{name: "legacy unscoped", key: legacyUnscopedKey, kbID: 1, wantStatus: 403, wantCode: authpkg.ErrCodePermissionDenied},
		{name: "outside key scope", key: validKey, kbID: 2, wantStatus: 403, wantCode: authpkg.ErrCodePermissionDenied},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := performRetrieveRequest(t, tt.key, tt.kbID)
			if resp.StatusCode() != tt.wantStatus {
				t.Fatalf("status=%d want=%d body=%s", resp.StatusCode(), tt.wantStatus, resp.Body())
			}
			if got := retrieveErrorCode(t, resp.Body()); got != tt.wantCode {
				t.Fatalf("error_code=%q want=%q body=%s", got, tt.wantCode, resp.Body())
			}
		})
	}
}

func TestRetrieveChecksQuotaAfterAPIKeyPermission(t *testing.T) {
	db := setupRetrieveTestDB(t)
	key := seedRetrieveAPIKey(t, db, 9, "active", nil, []string{"retrieve"}, []uint64{1})
	originalConsume := consumeDailyAPICallQuota
	t.Cleanup(func() {
		consumeDailyAPICallQuota = originalConsume
	})
	consumeCalls := 0
	consumeDailyAPICallQuota = func(tenantID uint64) error {
		consumeCalls++
		if tenantID != 1 {
			t.Fatalf("tenant_id=%d", tenantID)
		}
		return errors.New("quota exceeded")
	}

	resp := performRetrieveRequest(t, key, 1)
	if resp.StatusCode() != 429 || retrieveErrorCode(t, resp.Body()) != authpkg.ErrCodeQuotaExceeded {
		t.Fatalf("quota response status=%d body=%s", resp.StatusCode(), resp.Body())
	}
	if consumeCalls != 1 {
		t.Fatalf("quota consume calls=%d, want 1", consumeCalls)
	}
}

func setupRetrieveTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&model.RAGTenant{}, &model.RAGUser{}, &model.RAGAPIKey{}, &model.KBKnowledgeBase{}, &model.RAGTenantKBPermission{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := db.Create(&model.RAGTenant{ID: 1, Name: "Tenant", Slug: "tenant", Status: "active", MaxAPICallsPerDay: 10}).Error; err != nil {
		t.Fatalf("seed tenant: %v", err)
	}
	if err := db.Create(&model.RAGUser{ID: 7, TenantID: 1, Email: "owner@example.com", PasswordHash: "hash", Name: "Owner", Role: "owner", Status: "active"}).Error; err != nil {
		t.Fatalf("seed user: %v", err)
	}
	for _, record := range []*model.KBKnowledgeBase{
		{ID: 1, TenantID: 1, UserID: 7, Name: "KB One", Status: model.KBKnowledgeBaseStatusActive},
		{ID: 2, TenantID: 1, UserID: 7, Name: "KB Two", Status: model.KBKnowledgeBaseStatusActive},
	} {
		if err := db.Create(record).Error; err != nil {
			t.Fatalf("seed kb: %v", err)
		}
	}
	if err := db.Create(&model.RAGTenantKBPermission{TenantID: 1, KBID: 1, Permission: "read"}).Error; err != nil {
		t.Fatal(err)
	}
	repository.DB = db
	model.SetDBGetter(func() *gorm.DB { return db })
	t.Cleanup(func() {
		repository.DB = nil
		model.SetDBGetter(nil)
	})
	return db
}

func seedRetrieveAPIKey(t *testing.T, db *gorm.DB, id uint64, status string, expiresAt *time.Time, permissions []string, kbIDs []uint64) string {
	t.Helper()
	key, hash, prefix, err := authpkg.GenerateAPIKey()
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	encoded := authpkg.FormatPermissions(permissions)
	if kbIDs != nil {
		encoded = authpkg.EncodeAPIKeyPermissions(permissions, kbIDs)
	}
	record := &model.RAGAPIKey{ID: id, TenantID: 1, UserID: 7, AppID: "app", KeyHash: hash, KeyPrefix: prefix, Name: "key", Permissions: encoded, Status: status, ExpiresAt: expiresAt}
	if err := db.Create(record).Error; err != nil {
		t.Fatalf("seed key: %v", err)
	}
	return key
}

func TestPublicRetrieveModeContract(t *testing.T) {
	db := setupRetrieveTestDB(t)
	key := seedRetrieveAPIKey(t, db, 10, "active", nil, []string{"retrieve"}, []uint64{1})
	old := consumeDailyAPICallQuota
	consumeDailyAPICallQuota = func(uint64) error { return nil }
	t.Cleanup(func() { consumeDailyAPICallQuota = old })
	h := server.Default()
	calls := 0
	h.POST("/v1/retrieve", func(ctx context.Context, c *app.RequestContext) {
		retrieveWith(ctx, c, func(ctx context.Context, c *app.RequestContext, scope retrievalapp.AuthorizedRetrieveScope) {
			var input RAGRetrieveRequest
			if err := c.BindAndValidate(&input); err != nil {
				t.Fatal(err)
			}
			if input.RetrievalMode != "auto" || scope.TenantID != 1 {
				t.Fatal(input, scope)
			}
			calls++
			c.Status(200)
		})
	})
	for _, mode := range []string{"auto", "bad"} {
		body := []byte(fmt.Sprintf(`{"query":"条款","kb_ids":[1],"retrieval_mode":%q}`, mode))
		res := ut.PerformRequest(h.Engine, http.MethodPost, "/v1/retrieve", &ut.Body{Body: bytes.NewReader(body), Len: len(body)}, ut.Header{Key: "Content-Type", Value: "application/json"}, ut.Header{Key: "Authorization", Value: "Bearer " + key}).Result()
		if mode == "bad" {
			if res.StatusCode() != 400 || retrieveErrorCode(t, res.Body()) != "invalid_request" {
				t.Fatal(res.StatusCode(), string(res.Body()))
			}
		} else if res.StatusCode() != 200 {
			t.Fatal(res.StatusCode(), string(res.Body()))
		}
	}
	if calls != 1 {
		t.Fatal(calls)
	}
}
func performRetrieveRequest(t *testing.T, key string, kbID uint64) *protocol.Response {
	t.Helper()
	h := server.Default()
	h.POST("/v1/retrieve", func(ctx context.Context, c *app.RequestContext) { Retrieve(ctx, c) })
	body, err := json.Marshal(map[string]interface{}{"query": "hello", "kb_ids": []uint64{kbID}})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return ut.PerformRequest(h.Engine, http.MethodPost, "/v1/retrieve", &ut.Body{Body: bytes.NewReader(body), Len: len(body)}, ut.Header{Key: "Content-Type", Value: "application/json"}, ut.Header{Key: "Authorization", Value: "Bearer " + key}).Result()
}

func retrieveErrorCode(t *testing.T, body []byte) string {
	t.Helper()
	var payload struct {
		Data struct {
			ErrorCode string `json:"error_code"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode response: %v body=%s", err, body)
	}
	return payload.Data.ErrorCode
}

func TestRetrieveScopeIntersection(t *testing.T) {
	db := setupRetrieveTestDB(t)
	for _, kb := range []model.KBKnowledgeBase{{ID: 3, TenantID: 2, UserID: 7, Name: "其他租户", Status: model.KBKnowledgeBaseStatusActive}, {ID: 4, TenantID: 1, UserID: 7, Name: "已禁用", Status: model.KBKnowledgeBaseStatusDisabled}} {
		if err := db.Create(&kb).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&model.RAGTenantKBPermission{TenantID: 1, KBID: kb.ID, Permission: "read"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	key := seedRetrieveAPIKey(t, db, 10, "active", nil, []string{"retrieve"}, []uint64{1, 2, 3, 4})
	for _, kb := range []uint64{2, 3, 4} {
		if resp := performRetrieveRequest(t, key, kb); resp.StatusCode() != 403 {
			t.Fatalf("知识库 %d 状态码 %d", kb, resp.StatusCode())
		}
	}
	if err := db.Model(&model.RAGTenant{}).Where("id = ?", 1).Update("status", "disabled").Error; err != nil {
		t.Fatal(err)
	}
	if resp := performRetrieveRequest(t, key, 1); resp.StatusCode() != 403 {
		t.Fatalf("已禁用租户状态码 %d", resp.StatusCode())
	}
}

func TestInternalRetrieveRoutesTrustOnlyContextIdentity(t *testing.T) {
	setupRetrieveTestDB(t)
	for _, path := range []string{"/api/kb/retrieve", "/api/admin/kb/retrieve"} {
		for _, tc := range []struct {
			name     string
			identity *authpkg.Identity
			status   int
		}{
			{"无身份", nil, 401},
			{"同租户无授权", &authpkg.Identity{TenantID: 1, UserID: 7, Role: "admin", AuthType: authpkg.AuthTypeJWT}, 403},
			{"跨租户", &authpkg.Identity{TenantID: 9, UserID: 7, Role: "admin", AuthType: authpkg.AuthTypeJWT}, 403},
			{"受限代理", &authpkg.Identity{TenantID: 1, UserID: 7, AuthType: authpkg.AuthTypeInternalAgent, Permissions: []string{"retrieve"}, KBIDs: []uint64{1}}, 403},
		} {
			t.Run(path+"/"+tc.name, func(t *testing.T) {
				h := server.Default()
				h.POST(path, func(ctx context.Context, c *app.RequestContext) {
					c.Set("tenant_id", uint64(1))
					c.Set("user_id", uint(7))
					c.Set("role", "admin")
					if tc.identity != nil {
						ctx = authpkg.WithIdentity(ctx, tc.identity)
					}
					kbhandler.Retrieve(ctx, c)
				})
				body := []byte(`{"query":"检索测试","kb_ids":[2],"tenant_id":1}`)
				res := ut.PerformRequest(h.Engine, http.MethodPost, path, &ut.Body{Body: bytes.NewReader(body), Len: len(body)}, ut.Header{Key: "Content-Type", Value: "application/json"}).Result()
				if res.StatusCode() != tc.status {
					t.Fatalf("状态码 %d，期望 %d", res.StatusCode(), tc.status)
				}
			})
		}
	}
}

func TestKnowledgeBaseBindingAndStatusTriggerInvalidation(t *testing.T) {
	setupRetrieveTestDB(t)
	calls := 0
	model.SetKnowledgeBaseInvalidator(func(_ context.Context, tenant, kb uint64) error {
		if tenant != 1 || kb != 1 {
			t.Fatalf("错误的失效目标 %d/%d", tenant, kb)
		}
		calls++
		return nil
	})
	t.Cleanup(func() { model.SetKnowledgeBaseInvalidator(nil) })
	for _, updates := range []map[string]any{{"name": "改名"}, {"status": "disabled"}, {"vector_collection": "kb_v2"}} {
		if err := model.KBKnowledgeBaseDao.UpdateByID(1, updates); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 2 {
		t.Fatalf("启停与绑定变更应各触发一次失效，实际 %d 次", calls)
	}
}

func TestPublicRetrieveRejectsInvalidPolicyBeforeSearch(t *testing.T) {
	h := server.Default()
	h.POST("/v1/retrieve", Retrieve)
	for _, tc := range []struct{ body, want string }{
		{`{"query":"q","kb_id":7,"strategy_profile":"strict_polcy"}`, "standard, strict_policy, deep_study"},
		{`{"query":"q","kb_id":7,"metadata_filter":{"tenant_id":3}}`, "forbidden metadata_filter"},
		{`{"query":"q","kb_id":7,"metadata_filter":{"document_id":1.00000000000000001}}`, "positive uint64"},
	} {
		res := ut.PerformRequest(h.Engine, "POST", "/v1/retrieve", &ut.Body{Body: strings.NewReader(tc.body), Len: len(tc.body)}, ut.Header{Key: "Content-Type", Value: "application/json"}).Result()
		if res.StatusCode() != 400 || !strings.Contains(string(res.Body()), tc.want) {
			t.Fatalf("%d %s", res.StatusCode(), res.Body())
		}
	}
}
