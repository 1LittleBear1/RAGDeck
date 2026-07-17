package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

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

func TestRotateAPIKeySuccess(t *testing.T) {
	db := setupAPIKeyHandlerTestDB(t)
	oldKey, oldHash, oldPrefix := seedAPIKeyFixture(t, db, 1, 11)
	_ = oldKey

	InitAPIKeyHandler(db)
	h := newAPIKeyHandlerTestServer(1, 7)

	resp := ut.PerformRequest(h.Engine, http.MethodPost, "/v1/api-keys/11/rotate", nil).Result()
	if resp.StatusCode() != http.StatusOK {
		t.Fatalf("expected status 200, got %d body=%s", resp.StatusCode(), string(resp.Body()))
	}

	var payload struct {
		Code int                          `json:"code"`
		Data authpkg.RotateAPIKeyResponse `json:"data"`
	}
	decodeAPIKeyJSONResponse(t, resp.Body(), &payload)
	if payload.Code != 200 {
		t.Fatalf("unexpected payload: %+v", payload)
	}
	if payload.Data.ID != 11 {
		t.Fatalf("rotated id = %d, want 11", payload.Data.ID)
	}
	if !authpkg.ValidateAPIKeyFormat(payload.Data.Key) {
		t.Fatalf("returned key has invalid format: %q", payload.Data.Key)
	}

	repo := repository.NewRAGAPIKeyRepository(db)
	stored, err := repo.GetByIDForTenant(1, 11)
	if err != nil {
		t.Fatalf("failed to reload API key: %v", err)
	}

	if stored.KeyHash == oldHash {
		t.Fatal("expected key_hash to change after rotate")
	}
	if stored.KeyPrefix == oldPrefix {
		t.Fatal("expected key_prefix to change after rotate")
	}
	if stored.KeyHash != authpkg.HashAPIKey(payload.Data.Key) {
		t.Fatal("stored key_hash does not match returned plaintext key")
	}
	if stored.KeyPrefix != payload.Data.KeyPrefix {
		t.Fatalf("stored key_prefix = %q, want %q", stored.KeyPrefix, payload.Data.KeyPrefix)
	}
}

func TestRotateAPIKeyRejectsCrossTenantAccess(t *testing.T) {
	db := setupAPIKeyHandlerTestDB(t)
	_, oldHash, oldPrefix := seedAPIKeyFixture(t, db, 2, 22)

	InitAPIKeyHandler(db)
	h := newAPIKeyHandlerTestServer(1, 7)

	resp := ut.PerformRequest(h.Engine, http.MethodPost, "/v1/api-keys/22/rotate", nil).Result()
	if resp.StatusCode() != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d body=%s", resp.StatusCode(), string(resp.Body()))
	}

	var payload struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	decodeAPIKeyJSONResponse(t, resp.Body(), &payload)
	if payload.Code != 404 {
		t.Fatalf("unexpected payload: %+v", payload)
	}

	repo := repository.NewRAGAPIKeyRepository(db)
	stored, err := repo.GetByID(22)
	if err != nil {
		t.Fatalf("failed to reload API key: %v", err)
	}
	if stored.KeyHash != oldHash || stored.KeyPrefix != oldPrefix {
		t.Fatal("cross-tenant rotate attempt should not modify key material")
	}
}

func TestAPIKeyCRUDKeepsKnowledgeBaseScopePrivate(t *testing.T) {
	db := setupAPIKeyHandlerTestDB(t)
	InitAPIKeyHandler(db)
	h := newAPIKeyHandlerTestServer(1, 7)

	createResp := performAPIKeyJSONRequest(t, h, http.MethodPost, "/v1/api-keys", map[string]interface{}{
		"name": "Agent Key", "app_id": "support-agent", "permissions": []string{"retrieve"}, "kb_ids": []uint64{1, 1},
	})
	if createResp.StatusCode() != http.StatusOK {
		t.Fatalf("create status=%d body=%s", createResp.StatusCode(), createResp.Body())
	}
	var created struct {
		Data authpkg.CreateAPIKeyResponse `json:"data"`
	}
	decodeAPIKeyJSONResponse(t, createResp.Body(), &created)
	if !reflect.DeepEqual(created.Data.KBIDs, []uint64{1}) || !reflect.DeepEqual(created.Data.Permissions, []string{"retrieve"}) {
		t.Fatalf("created scope=%+v", created.Data)
	}

	updateResp := performAPIKeyJSONRequest(t, h, http.MethodPut, fmt.Sprintf("/v1/api-keys/%d", created.Data.ID), map[string]interface{}{
		"name": "Updated Key", "permissions": []string{"retrieve"}, "kb_ids": []uint64{2},
	})
	if updateResp.StatusCode() != http.StatusOK {
		t.Fatalf("update status=%d body=%s", updateResp.StatusCode(), updateResp.Body())
	}
	var updated struct {
		Data authpkg.APIKeyItem `json:"data"`
	}
	decodeAPIKeyJSONResponse(t, updateResp.Body(), &updated)
	if updated.Data.Name != "Updated Key" || !reflect.DeepEqual(updated.Data.KBIDs, []uint64{2}) {
		t.Fatalf("updated item=%+v", updated.Data)
	}

	listResp := ut.PerformRequest(h.Engine, http.MethodGet, "/v1/api-keys", nil).Result()
	var listed struct {
		Data struct {
			Items []authpkg.APIKeyItem `json:"items"`
		} `json:"data"`
	}
	decodeAPIKeyJSONResponse(t, listResp.Body(), &listed)
	if len(listed.Data.Items) != 1 || !reflect.DeepEqual(listed.Data.Items[0].KBIDs, []uint64{2}) {
		t.Fatalf("listed items=%+v", listed.Data.Items)
	}
	if strings.Contains(string(listResp.Body()), "kb:2:read") {
		t.Fatal("list response leaked internal scope token")
	}

	rotateResp := ut.PerformRequest(h.Engine, http.MethodPost, fmt.Sprintf("/v1/api-keys/%d/rotate", created.Data.ID), nil).Result()
	var rotated struct {
		Data authpkg.RotateAPIKeyResponse `json:"data"`
	}
	decodeAPIKeyJSONResponse(t, rotateResp.Body(), &rotated)
	if !reflect.DeepEqual(rotated.Data.KBIDs, []uint64{2}) || !reflect.DeepEqual(rotated.Data.Permissions, []string{"retrieve"}) {
		t.Fatalf("rotated scope=%+v", rotated.Data)
	}
}

func TestCreateAPIKeyRejectsInvalidAndCrossTenantScope(t *testing.T) {
	db := setupAPIKeyHandlerTestDB(t)
	InitAPIKeyHandler(db)
	h := newAPIKeyHandlerTestServer(1, 7)

	tests := []struct {
		name        string
		permissions []string
		kbIDs       []uint64
		wantStatus  int
	}{
		{name: "missing retrieve", permissions: []string{"audit"}, kbIDs: []uint64{1}, wantStatus: 400},
		{name: "unknown permission", permissions: []string{"retrieve", "audit"}, kbIDs: []uint64{1}, wantStatus: 400},
		{name: "zero kb", permissions: []string{"retrieve"}, kbIDs: []uint64{0}, wantStatus: 400},
		{name: "foreign tenant kb", permissions: []string{"retrieve"}, kbIDs: []uint64{3}, wantStatus: 404},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := performAPIKeyJSONRequest(t, h, http.MethodPost, "/v1/api-keys", map[string]interface{}{
				"name": "bad", "app_id": "bad", "permissions": tt.permissions, "kb_ids": tt.kbIDs,
			})
			if resp.StatusCode() != tt.wantStatus {
				t.Fatalf("status=%d want=%d body=%s", resp.StatusCode(), tt.wantStatus, resp.Body())
			}
		})
	}
}

func setupAPIKeyHandlerTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open test database: %v", err)
	}
	if err := db.AutoMigrate(&model.RAGTenant{}, &model.RAGUser{}, &model.RAGAPIKey{}, &model.KBKnowledgeBase{}, &model.RAGTenantKBPermission{}); err != nil {
		t.Fatalf("failed to migrate test database: %v", err)
	}

	tenants := []*model.RAGTenant{
		{ID: 1, Name: "Tenant One", Slug: "tenant-one", Plan: "pro", Status: "active"},
		{ID: 2, Name: "Tenant Two", Slug: "tenant-two", Plan: "pro", Status: "active"},
	}
	for _, tenant := range tenants {
		if err := db.Create(tenant).Error; err != nil {
			t.Fatalf("failed to seed tenant %d: %v", tenant.ID, err)
		}
	}

	users := []*model.RAGUser{
		{ID: 7, TenantID: 1, Email: "owner1@example.com", PasswordHash: "hash", Name: "Owner One", Role: "owner", Status: "active"},
		{ID: 8, TenantID: 2, Email: "owner2@example.com", PasswordHash: "hash", Name: "Owner Two", Role: "owner", Status: "active"},
	}
	for _, user := range users {
		if err := db.Create(user).Error; err != nil {
			t.Fatalf("failed to seed user %d: %v", user.ID, err)
		}
	}

	for _, kb := range []*model.KBKnowledgeBase{
		{ID: 1, TenantID: 1, UserID: 7, Name: "Tenant One KB", Status: model.KBKnowledgeBaseStatusActive},
		{ID: 2, TenantID: 1, UserID: 7, Name: "Tenant One KB Two", Status: model.KBKnowledgeBaseStatusActive},
		{ID: 3, TenantID: 2, UserID: 8, Name: "Tenant Two KB", Status: model.KBKnowledgeBaseStatusActive},
	} {
		if err := db.Create(kb).Error; err != nil {
			t.Fatalf("failed to seed knowledge base %d: %v", kb.ID, err)
		}
	}
	for _, permission := range []*model.RAGTenantKBPermission{
		{TenantID: 1, KBID: 1, Permission: model.RAGTenantKBPermissionRead},
		{TenantID: 1, KBID: 2, Permission: model.RAGTenantKBPermissionRead},
		{TenantID: 2, KBID: 3, Permission: model.RAGTenantKBPermissionRead},
	} {
		if err := db.Create(permission).Error; err != nil {
			t.Fatalf("failed to seed KB permission: %v", err)
		}
	}

	return db
}

func seedAPIKeyFixture(t *testing.T, db *gorm.DB, tenantID, keyID uint64) (string, string, string) {
	t.Helper()

	key, keyHash, keyPrefix, err := authpkg.GenerateAPIKey()
	if err != nil {
		t.Fatalf("failed to generate seed API key: %v", err)
	}

	userID := uint64(7)
	if tenantID == 2 {
		userID = 8
	}

	record := &model.RAGAPIKey{
		ID:        keyID,
		TenantID:  tenantID,
		UserID:    userID,
		AppID:     fmt.Sprintf("app-%d", tenantID),
		KeyHash:   keyHash,
		KeyPrefix: keyPrefix,
		Name:      fmt.Sprintf("Key %d", keyID),
		Permissions: authpkg.EncodeAPIKeyPermissions([]string{"retrieve"}, []uint64{func() uint64 {
			if tenantID == 2 {
				return 3
			}
			return 1
		}()}),
		Status: "active",
	}
	if err := db.Create(record).Error; err != nil {
		t.Fatalf("failed to seed API key %d: %v", keyID, err)
	}

	return key, keyHash, keyPrefix
}

func newAPIKeyHandlerTestServer(tenantID uint64, userID uint) *server.Hertz {
	h := server.Default()
	h.Use(func(ctx context.Context, c *app.RequestContext) {
		identity := &authpkg.Identity{
			AuthType: authpkg.AuthTypeJWT,
			TenantID: tenantID,
			UserID:   userID,
			Role:     "owner",
		}
		c.Next(authpkg.WithIdentity(ctx, identity))
	})
	h.POST("/v1/api-keys/:id/rotate", RotateAPIKey)
	h.GET("/v1/api-keys", ListAPIKeys)
	h.POST("/v1/api-keys", CreateAPIKey)
	h.PUT("/v1/api-keys/:id", UpdateAPIKey)
	return h
}

func decodeAPIKeyJSONResponse(t *testing.T, body []byte, target interface{}) {
	t.Helper()
	if err := json.Unmarshal(body, target); err != nil {
		t.Fatalf("failed to decode response: %v body=%s", err, string(body))
	}
}

func performAPIKeyJSONRequest(t *testing.T, h *server.Hertz, method, path string, payload interface{}) *protocol.Response {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("failed to encode request: %v", err)
	}
	return ut.PerformRequest(h.Engine, method, path, &ut.Body{Body: bytes.NewReader(body), Len: len(body)}, ut.Header{Key: "Content-Type", Value: "application/json"}).Result()
}
