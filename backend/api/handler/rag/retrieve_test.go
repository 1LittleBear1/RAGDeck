package rag

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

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
	repository.DB = db
	model.SetDBGetter(func() *gorm.DB { return db })
	kbTenantRepo = nil
	kbPermService = nil
	t.Cleanup(func() {
		repository.DB = nil
		model.SetDBGetter(nil)
		kbTenantRepo = nil
		kbPermService = nil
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
