package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	authpkg "interview-agents/internal/auth"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
)

// newTestJWTManager 构造测试用 JWT 管理器
func newTestJWTManager() *authpkg.JWTManager {
	return authpkg.NewJWTManager(authpkg.JWTConfig{
		Secret:     "test-secret-for-middleware",
		AccessTTL:  time.Hour,
		RefreshTTL: time.Hour,
		Issuer:     "test",
	})
}

// TestJWTAuth_InjectsTenantID 验证 JWTAuth 注入 tenant_id 与 auth.Identity（SEC-01/SEC-10）
func TestJWTAuth_InjectsTenantID(t *testing.T) {
	mgr := newTestJWTManager()
	// 生成 access token：user_id=100, tenant_id=5, role=admin
	token, err := mgr.GenerateAccessToken(100, 5, "admin")
	if err != nil {
		t.Fatalf("generate access token failed: %v", err)
	}

	h := server.Default()
	h.Use(JWTAuth(mgr))
	h.GET("/protected", func(ctx context.Context, c *app.RequestContext) {
		tenantID, _ := c.Get("tenant_id")
		authType, _ := c.Get("auth_type")
		identity := authpkg.GetIdentity(ctx)
		c.JSON(http.StatusOK, map[string]interface{}{
			"tenant_id":       tenantID,
			"identity_tenant": identity.TenantID,
			"user_id":         identity.UserID,
			"role":            identity.Role,
			"auth_type":       authType,
		})
	})

	resp := ut.PerformRequest(h.Engine, http.MethodGet, "/protected", nil, ut.Header{Key: "Authorization", Value: "Bearer " + token}).Result()
	if resp.StatusCode() != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", resp.StatusCode(), string(resp.Body()))
	}

	var body map[string]interface{}
	if err := json.Unmarshal(resp.Body(), &body); err != nil {
		t.Fatalf("decode response failed: %v body=%s", err, string(resp.Body()))
	}

	// tenant_id 注入到 RequestContext（SEC-10）
	if toUint64(body["tenant_id"]) != 5 {
		t.Errorf("tenant_id = %v, want 5", body["tenant_id"])
	}
	// auth.Identity 注入到 context（SEC-01）
	if toUint64(body["identity_tenant"]) != 5 {
		t.Errorf("identity_tenant = %v, want 5", body["identity_tenant"])
	}
	if toUint64(body["user_id"]) != 100 {
		t.Errorf("user_id = %v, want 100", body["user_id"])
	}
	if body["role"] != "admin" {
		t.Errorf("role = %v, want admin", body["role"])
	}
	if body["auth_type"] != "jwt" {
		t.Errorf("auth_type = %v, want jwt", body["auth_type"])
	}
}

// TestJWTAuth_RejectsMissingToken 验证缺失 Authorization 时返回 401
func TestJWTAuth_RejectsMissingToken(t *testing.T) {
	mgr := newTestJWTManager()
	h := server.Default()
	h.Use(JWTAuth(mgr))
	h.GET("/protected", func(ctx context.Context, c *app.RequestContext) {
		c.JSON(http.StatusOK, map[string]string{"ok": "true"})
	})

	resp := ut.PerformRequest(h.Engine, http.MethodGet, "/protected", nil).Result()
	if resp.StatusCode() != http.StatusUnauthorized {
		t.Fatalf("expected 401 when no token, got %d", resp.StatusCode())
	}
}

// TestJWTAuth_RejectsQueryToken 验证 token 仅能从 Authorization Header 提取（SEC-09）
// 通过 URL Query 传 token 不应被接受
func TestJWTAuth_RejectsQueryToken(t *testing.T) {
	mgr := newTestJWTManager()
	token, err := mgr.GenerateAccessToken(100, 5, "admin")
	if err != nil {
		t.Fatalf("generate access token failed: %v", err)
	}

	h := server.Default()
	h.Use(JWTAuth(mgr))
	h.GET("/protected", func(ctx context.Context, c *app.RequestContext) {
		c.JSON(http.StatusOK, map[string]string{"ok": "true"})
	})

	// 仅通过 query 传 token，不应被接受，必须 401
	resp := ut.PerformRequest(h.Engine, http.MethodGet, "/protected?token="+token, nil).Result()
	if resp.StatusCode() != http.StatusUnauthorized {
		t.Fatalf("expected 401 when token only in query (SEC-09), got %d", resp.StatusCode())
	}
}

// TestJWTAuth_RejectsInvalidToken 验证无效 token 返回 401
func TestJWTAuth_RejectsInvalidToken(t *testing.T) {
	mgr := newTestJWTManager()
	h := server.Default()
	h.Use(JWTAuth(mgr))
	h.GET("/protected", func(ctx context.Context, c *app.RequestContext) {
		c.JSON(http.StatusOK, map[string]string{"ok": "true"})
	})

	resp := ut.PerformRequest(h.Engine, http.MethodGet, "/protected", nil, ut.Header{Key: "Authorization", Value: "Bearer invalid.token.here"}).Result()
	if resp.StatusCode() != http.StatusUnauthorized {
		t.Fatalf("expected 401 for invalid token, got %d", resp.StatusCode())
	}
}

// TestRequireTenantActive_RejectsZeroTenantID 验证 TenantID=0 时返回 401（REL-05）
func TestRequireTenantActive_RejectsZeroTenantID(t *testing.T) {
	h := server.Default()
	// 注入空 Identity（TenantID=0），模拟未认证场景
	h.Use(func(ctx context.Context, c *app.RequestContext) {
		c.Next(authpkg.WithIdentity(ctx, &authpkg.Identity{}))
	})
	// repo 传 nil：TenantID=0 时直接返回 401，不会访问 repo
	h.Use(RequireTenantActive(nil))
	h.GET("/guarded", func(ctx context.Context, c *app.RequestContext) {
		c.JSON(http.StatusOK, map[string]string{"ok": "true"})
	})

	resp := ut.PerformRequest(h.Engine, http.MethodGet, "/guarded", nil).Result()
	if resp.StatusCode() != http.StatusUnauthorized {
		t.Fatalf("expected 401 for TenantID=0 (REL-05), got %d body=%s", resp.StatusCode(), string(resp.Body()))
	}
}

// toUint64 将 JSON 反序列化后的数值转为 uint64
func toUint64(v interface{}) uint64 {
	switch n := v.(type) {
	case float64:
		return uint64(n)
	case uint64:
		return n
	case uint:
		return uint64(n)
	case int:
		return uint64(n)
	default:
		return 0
	}
}
