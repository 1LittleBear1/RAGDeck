package auth

import (
	"testing"
	"time"
)

// newTestJWTManager 创建标准测试用 JWTManager（有效 TTL）
func newTestJWTManager() *JWTManager {
	return NewJWTManager(JWTConfig{
		Secret:     "test-secret-key-for-testing",
		AccessTTL:  time.Hour,
		RefreshTTL: 24 * time.Hour,
		Issuer:     "test",
	})
}

// newExpiredJWTManager 创建生成已过期 token 的 JWTManager（负 TTL -> 生成时即过期）
func newExpiredJWTManager() *JWTManager {
	return NewJWTManager(JWTConfig{
		Secret:     "test-secret-key-for-testing",
		AccessTTL:  -time.Hour,
		RefreshTTL: -time.Hour,
		Issuer:     "test",
	})
}

// TestValidateToken_RejectsExpiredAccessToken 验证 ValidateToken 拒绝过期的 access token（SEC-02）
// 修复前 Refresh handler 使用 ParseTokenClaims 跳过 exp 校验，过期 refresh token 仍能换新 token。
func TestValidateToken_RejectsExpiredAccessToken(t *testing.T) {
	mgr := newExpiredJWTManager()

	expiredToken, err := mgr.GenerateAccessToken(1, 1, "owner")
	if err != nil {
		t.Fatalf("GenerateAccessToken failed: %v", err)
	}

	// ValidateToken 必须拒绝过期 token
	claims, err := mgr.ValidateToken(expiredToken)
	if err == nil {
		t.Fatalf("ValidateToken should reject expired access token, got claims: %+v", claims)
	}
}

// TestValidateToken_RejectsExpiredRefreshToken 验证 ValidateToken 拒绝过期的 refresh token（SEC-02）
// 这是 SEC-02 的核心验收点：过期 refresh token 不得通过 ValidateToken 解析。
func TestValidateToken_RejectsExpiredRefreshToken(t *testing.T) {
	mgr := newExpiredJWTManager()

	expiredRefresh, err := mgr.GenerateRefreshToken(1, 1, "owner")
	if err != nil {
		t.Fatalf("GenerateRefreshToken failed: %v", err)
	}

	if _, err := mgr.ValidateToken(expiredRefresh); err == nil {
		t.Fatal("ValidateToken should reject expired refresh token (SEC-02)")
	}
}

// TestValidateToken_AcceptsValidToken 验证 ValidateToken 接受有效 token 并返回正确 claims
func TestValidateToken_AcceptsValidToken(t *testing.T) {
	mgr := newTestJWTManager()

	token, err := mgr.GenerateRefreshToken(10, 20, "admin")
	if err != nil {
		t.Fatalf("GenerateRefreshToken failed: %v", err)
	}

	claims, err := mgr.ValidateToken(token)
	if err != nil {
		t.Fatalf("ValidateToken failed on valid token: %v", err)
	}
	if claims.UserID != 10 {
		t.Errorf("expected user_id=10, got %d", claims.UserID)
	}
	if claims.TenantID != 20 {
		t.Errorf("expected tenant_id=20, got %d", claims.TenantID)
	}
	if claims.Role != "admin" {
		t.Errorf("expected role=admin, got %s", claims.Role)
	}
	if claims.TokenType != "refresh" {
		t.Errorf("expected token_type=refresh, got %s", claims.TokenType)
	}
}

// TestValidateToken_RejectsWrongSecret 验证 ValidateToken 拒绝用错误密钥签发的 token
func TestValidateToken_RejectsWrongSecret(t *testing.T) {
	mgrSign := NewJWTManager(JWTConfig{
		Secret:     "secret-a",
		AccessTTL:  time.Hour,
		RefreshTTL: time.Hour,
		Issuer:     "test",
	})
	mgrVerify := NewJWTManager(JWTConfig{
		Secret:     "secret-b",
		AccessTTL:  time.Hour,
		RefreshTTL: time.Hour,
		Issuer:     "test",
	})

	token, err := mgrSign.GenerateAccessToken(1, 1, "owner")
	if err != nil {
		t.Fatalf("GenerateAccessToken failed: %v", err)
	}

	if _, err := mgrVerify.ValidateToken(token); err == nil {
		t.Fatal("ValidateToken should reject token signed with wrong secret")
	}
}

// TestValidateToken_RejectsMalformedToken 验证 ValidateToken 拒绝格式非法的 token
func TestValidateToken_RejectsMalformedToken(t *testing.T) {
	mgr := newTestJWTManager()

	if _, err := mgr.ValidateToken("not-a-valid-token"); err == nil {
		t.Fatal("ValidateToken should reject malformed token")
	}
	if _, err := mgr.ValidateToken(""); err == nil {
		t.Fatal("ValidateToken should reject empty token")
	}
}

// TestParseTokenClaims_ParsesExpiredToken 验证 ParseTokenClaims 仍能解析过期 token
// 这是 deprecated 行为的回归测试：确认 ParseTokenClaims 跳过 exp 校验，
// 正是其被标记 Deprecated 的原因（SEC-02）。新代码不得在 Refresh 等流程使用本方法。
func TestParseTokenClaims_ParsesExpiredToken(t *testing.T) {
	mgr := newExpiredJWTManager()

	expiredToken, err := mgr.GenerateAccessToken(1, 1, "owner")
	if err != nil {
		t.Fatalf("GenerateAccessToken failed: %v", err)
	}

	// ParseTokenClaims 跳过 exp 校验，能解析过期 token（deprecated 行为）
	claims, err := mgr.ParseTokenClaims(expiredToken)
	if err != nil {
		t.Fatalf("ParseTokenClaims should parse expired token without error (deprecated): %v", err)
	}
	if claims.UserID != 1 {
		t.Errorf("expected user_id=1, got %d", claims.UserID)
	}
}

// TestParseTokenClaims_StillWorksForValidToken 验证 ParseTokenClaims 对有效 token 也能正常解析
func TestParseTokenClaims_StillWorksForValidToken(t *testing.T) {
	mgr := newTestJWTManager()

	token, err := mgr.GenerateAccessToken(5, 7, "member")
	if err != nil {
		t.Fatalf("GenerateAccessToken failed: %v", err)
	}

	claims, err := mgr.ParseTokenClaims(token)
	if err != nil {
		t.Fatalf("ParseTokenClaims failed on valid token: %v", err)
	}
	if claims.UserID != 5 {
		t.Errorf("expected user_id=5, got %d", claims.UserID)
	}
}
