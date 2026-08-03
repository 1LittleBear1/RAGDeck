package auth

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	authpkg "interview-agents/internal/auth"
	"interview-agents/internal/model"
	"interview-agents/internal/repository"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// setupRefreshHandlerTestDB 构造内存 SQLite 数据库并预置一个 active 用户，
// 用于 Refresh handler 的端到端测试。
func setupRefreshHandlerTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	// 按测试名隔离内存数据库，避免与其他测试共享 cache 冲突
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open test database: %v", err)
	}
	if err := db.AutoMigrate(&model.RAGTenant{}, &model.RAGUser{}); err != nil {
		t.Fatalf("failed to migrate test database: %v", err)
	}

	tenant := &model.RAGTenant{ID: 1, Name: "Tenant One", Slug: "tenant-one", Plan: "pro", Status: "active"}
	if err := db.Create(tenant).Error; err != nil {
		t.Fatalf("failed to seed tenant: %v", err)
	}

	user := &model.RAGUser{
		ID:           7,
		TenantID:     1,
		Email:        "owner@example.com",
		PasswordHash: "hash",
		Name:         "Owner",
		Role:         "owner",
		Status:       "active",
	}
	if err := db.Create(user).Error; err != nil {
		t.Fatalf("failed to seed user: %v", err)
	}

	return db
}

// newRefreshHandlerTestServer 创建挂载 Refresh 路由的测试服务器。
func newRefreshHandlerTestServer() *server.Hertz {
	h := server.Default()
	h.POST("/v1/auth/refresh", Refresh)
	return h
}

// performRefresh 发起一次 /v1/auth/refresh 请求，返回 HTTP 状态码与响应体。
func performRefresh(t *testing.T, h *server.Hertz, body string) (int, []byte) {
	t.Helper()
	resp := ut.PerformRequest(h.Engine, http.MethodPost, "/v1/auth/refresh",
		&ut.Body{Body: bytes.NewReader([]byte(body)), Len: len(body)},
		ut.Header{Key: "Content-Type", Value: "application/json"},
	).Result()
	return resp.StatusCode(), resp.Body()
}

// newRefreshTestJWTManager 创建标准测试用 JWTManager（有效 TTL）。
func newRefreshTestJWTManager() *authpkg.JWTManager {
	return authpkg.NewJWTManager(authpkg.JWTConfig{
		Secret:     "test-secret-key-for-testing",
		AccessTTL:  time.Hour,
		RefreshTTL: 24 * time.Hour,
		Issuer:     "test",
	})
}

// newRefreshExpiredJWTManager 创建生成已过期 token 的 JWTManager（负 TTL -> 生成时即过期）。
func newRefreshExpiredJWTManager() *authpkg.JWTManager {
	return authpkg.NewJWTManager(authpkg.JWTConfig{
		Secret:     "test-secret-key-for-testing",
		AccessTTL:  -time.Hour,
		RefreshTTL: -time.Hour,
		Issuer:     "test",
	})
}

// TestRefreshRejectsExpiredRefreshToken 验证过期 refresh token 调用刷新接口返回 401（SEC-02 核心回归用例）。
// 修复前 Refresh handler 使用 ParseTokenClaims 跳过 exp 校验，过期 refresh token 仍能换新 token；
// 改用 ValidateToken 后，过期 token 必须被拒绝。
func TestRefreshRejectsExpiredRefreshToken(t *testing.T) {
	db := setupRefreshHandlerTestDB(t)
	userRepo = repository.NewRAGUserRepository(db)
	// jwtManager 用于校验传入 token，使用正常 TTL（ValidateToken 会拒绝过期 token）
	jwtManager = newRefreshTestJWTManager()

	// 用同 secret、负 TTL 生成已过期的 refresh token
	expiredMgr := newRefreshExpiredJWTManager()
	expiredRefresh, err := expiredMgr.GenerateRefreshToken(7, 1, "owner")
	if err != nil {
		t.Fatalf("GenerateRefreshToken failed: %v", err)
	}

	body := fmt.Sprintf(`{"refresh_token":"%s"}`, expiredRefresh)
	h := newRefreshHandlerTestServer()
	status, respBody := performRefresh(t, h, body)

	if status != http.StatusUnauthorized {
		t.Fatalf("expected 401 for expired refresh token (SEC-02), got %d body=%s", status, string(respBody))
	}
}

// TestRefreshSuccessWithValidRefreshToken 验证有效 refresh token 刷新成功并返回新 token pair。
func TestRefreshSuccessWithValidRefreshToken(t *testing.T) {
	db := setupRefreshHandlerTestDB(t)
	userRepo = repository.NewRAGUserRepository(db)
	jwtManager = newRefreshTestJWTManager()

	// 生成有效 refresh token（对应预置的 user ID=7）
	validRefresh, err := jwtManager.GenerateRefreshToken(7, 1, "owner")
	if err != nil {
		t.Fatalf("GenerateRefreshToken failed: %v", err)
	}

	body := fmt.Sprintf(`{"refresh_token":"%s"}`, validRefresh)
	h := newRefreshHandlerTestServer()
	status, respBody := performRefresh(t, h, body)

	if status != http.StatusOK {
		t.Fatalf("expected 200 for valid refresh token, got %d body=%s", status, string(respBody))
	}

	var payload struct {
		Code int                    `json:"code"`
		Data authpkg.LoginResponse `json:"data"`
	}
	if err := json.Unmarshal(respBody, &payload); err != nil {
		t.Fatalf("failed to decode response: %v body=%s", err, string(respBody))
	}
	if payload.Code != 200 {
		t.Fatalf("unexpected payload code: %d", payload.Code)
	}
	if payload.Data.AccessToken == "" {
		t.Fatal("expected non-empty access token")
	}
	if payload.Data.RefreshToken == "" {
		t.Fatal("expected non-empty refresh token")
	}
	// 验证新签发的 access token 有效且为 access 类型（不比较 token 字符串，
	// 因同一秒内相同 claims 会生成相同字符串，依赖时间精度不稳定）
	newClaims, err := jwtManager.ValidateToken(payload.Data.AccessToken)
	if err != nil {
		t.Fatalf("new access token should be valid: %v", err)
	}
	if newClaims.TokenType != "access" {
		t.Fatalf("expected new access token type=access, got %s", newClaims.TokenType)
	}
	if newClaims.UserID != 7 {
		t.Fatalf("expected new access token user_id=7, got %d", newClaims.UserID)
	}
}

// TestRefreshRejectsAccessToken 验证用 access token 而非 refresh token 调用刷新接口返回 401。
// 防御 token 类型混淆：即使 token 有效且未过期，类型不匹配也应拒绝。
func TestRefreshRejectsAccessToken(t *testing.T) {
	db := setupRefreshHandlerTestDB(t)
	userRepo = repository.NewRAGUserRepository(db)
	jwtManager = newRefreshTestJWTManager()

	// 生成 access token 而非 refresh token
	accessToken, err := jwtManager.GenerateAccessToken(7, 1, "owner")
	if err != nil {
		t.Fatalf("GenerateAccessToken failed: %v", err)
	}

	body := fmt.Sprintf(`{"refresh_token":"%s"}`, accessToken)
	h := newRefreshHandlerTestServer()
	status, respBody := performRefresh(t, h, body)

	if status != http.StatusUnauthorized {
		t.Fatalf("expected 401 for access token used as refresh token, got %d body=%s", status, string(respBody))
	}
}
