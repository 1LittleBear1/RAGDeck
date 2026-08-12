package auth

import (
	"context"
	"testing"
)

// TestGetIdentityOk_ReturnsFalseWhenMissing 验证 context 无 Identity 时 GetIdentityOk 返回 (nil, false)（ISO-04）
// 这是 ISO-04 核心验收点：缺失时不得返回零值 Identity，避免下游误用 TenantID=0。
func TestGetIdentityOk_ReturnsFalseWhenMissing(t *testing.T) {
	ctx := context.Background()

	identity, ok := GetIdentityOk(ctx)
	if ok {
		t.Error("expected ok=false when context has no identity, got true")
	}
	if identity != nil {
		t.Errorf("expected identity=nil when context has no identity, got %+v", identity)
	}
}

// TestGetIdentityOk_ReturnsIdentityWhenPresent 验证 context 有 Identity 时 GetIdentityOk 返回 (identity, true)
func TestGetIdentityOk_ReturnsIdentityWhenPresent(t *testing.T) {
	ctx := context.Background()
	expected := &Identity{
		AuthType: AuthTypeJWT,
		TenantID: 99,
		UserID:   42,
		Role:     "admin",
	}
	ctx = WithIdentity(ctx, expected)

	identity, ok := GetIdentityOk(ctx)
	if !ok {
		t.Fatal("expected ok=true when context has identity")
	}
	// 应返回同一指针，非拷贝
	if identity != expected {
		t.Errorf("expected identity pointer equality, got different pointer: %+v", identity)
	}
	if identity.TenantID != 99 {
		t.Errorf("expected tenant_id=99, got %d", identity.TenantID)
	}
	if identity.UserID != 42 {
		t.Errorf("expected user_id=42, got %d", identity.UserID)
	}
	if identity.Role != "admin" {
		t.Errorf("expected role=admin, got %s", identity.Role)
	}
}

// TestGetIdentityOk_ReturnsFalseForNilIdentity 验证 context 注入 nil Identity 时返回 (nil, false)
// 防御性测试：即使上游错误地注入了 nil，GetIdentityOk 也不应误报 ok=true
func TestGetIdentityOk_ReturnsFalseForNilIdentity(t *testing.T) {
	ctx := context.Background()
	ctx = WithIdentity(ctx, nil)

	identity, ok := GetIdentityOk(ctx)
	if ok {
		t.Error("expected ok=false when context has nil identity, got true")
	}
	if identity != nil {
		t.Errorf("expected identity=nil, got %+v", identity)
	}
}

// TestGetIdentityOk_PreservesAllFields 验证 GetIdentityOk 完整返回 Identity 所有字段
func TestGetIdentityOk_PreservesAllFields(t *testing.T) {
	ctx := context.Background()
	expected := &Identity{
		AuthType:    AuthTypeAPIKey,
		TenantID:    7,
		UserID:      3,
		Role:        "member",
		AppID:       "test-app",
		APIKeyID:    123,
		Permissions: []string{"kb:read", "kb:write"},
		IsLegacy:    true,
	}
	ctx = WithIdentity(ctx, expected)

	identity, ok := GetIdentityOk(ctx)
	if !ok {
		t.Fatal("expected ok=true")
	}
	if identity.AuthType != AuthTypeAPIKey {
		t.Errorf("expected auth_type=api_key, got %s", identity.AuthType)
	}
	if identity.AppID != "test-app" {
		t.Errorf("expected app_id=test-app, got %s", identity.AppID)
	}
	if identity.APIKeyID != 123 {
		t.Errorf("expected api_key_id=123, got %d", identity.APIKeyID)
	}
	if len(identity.Permissions) != 2 {
		t.Errorf("expected 2 permissions, got %d", len(identity.Permissions))
	}
	if !identity.IsLegacy {
		t.Error("expected is_legacy=true")
	}
}

// TestGetIdentity_DeprecatedReturnsZeroValueWhenMissing 验证 deprecated GetIdentity 仍返回非 nil 零值（向后兼容）
// 保留旧行为以避免破坏存量调用点，但新代码应使用 GetIdentityOk
func TestGetIdentity_DeprecatedReturnsZeroValueWhenMissing(t *testing.T) {
	ctx := context.Background()

	identity := GetIdentity(ctx)
	if identity == nil {
		t.Fatal("deprecated GetIdentity should return non-nil zero value for backward compat")
	}
	if identity.TenantID != 0 {
		t.Errorf("expected zero tenant_id=0, got %d", identity.TenantID)
	}
	if identity.UserID != 0 {
		t.Errorf("expected zero user_id=0, got %d", identity.UserID)
	}
	if identity.Role != "" {
		t.Errorf("expected empty role, got %s", identity.Role)
	}
}

// TestGetIdentity_DeprecatedReturnsIdentityWhenPresent 验证 deprecated GetIdentity 在有值时正常返回
func TestGetIdentity_DeprecatedReturnsIdentityWhenPresent(t *testing.T) {
	ctx := context.Background()
	expected := &Identity{
		AuthType: AuthTypeJWT,
		TenantID: 5,
		UserID:   8,
		Role:     "owner",
	}
	ctx = WithIdentity(ctx, expected)

	identity := GetIdentity(ctx)
	if identity != expected {
		t.Errorf("expected identity pointer equality, got %+v", identity)
	}
	if identity.TenantID != 5 {
		t.Errorf("expected tenant_id=5, got %d", identity.TenantID)
	}
}
