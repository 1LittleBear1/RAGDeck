package auth

import "context"

// AuthType 认证类型
type AuthType string

const (
	AuthTypeJWT            AuthType = "jwt"
	AuthTypeAPIKey         AuthType = "api_key"
	AuthTypeInternalAgent  AuthType = "internal_agent"
	AuthTypeLegacyAppID    AuthType = "legacy_app_id"
	AuthTypeDevAdminBypass AuthType = "dev_admin_bypass"
	AuthTypeBootstrap      AuthType = "bootstrap"
)

// Identity 统一身份上下文
type Identity struct {
	AuthType    AuthType `json:"auth_type"`
	TenantID    uint64   `json:"tenant_id"`
	UserID      uint     `json:"user_id"`
	Role        string   `json:"role"`
	AppID       string   `json:"app_id"`
	APIKeyID    uint64   `json:"api_key_id"`
	Permissions []string `json:"permissions"`
	KBIDs       []uint64 `json:"kb_ids,omitempty"`
	IsLegacy    bool     `json:"is_legacy"`
}

type contextKey struct{}

// WithIdentity 将身份信息注入 context
func WithIdentity(ctx context.Context, identity *Identity) context.Context {
	return context.WithValue(ctx, contextKey{}, identity)
}

// GetIdentity 从 context 获取身份信息
//
// Deprecated: 在 context 无 Identity 时本函数返回 &Identity{}（零值），
// 调用方难以区分"未认证"与"已认证但字段恰好为零值"。新代码请使用 GetIdentityOk，
// 它能显式返回 (identity, ok) 以避免下游误用零值身份（如 TenantID=0 被当作合法租户）。
// 保留本函数仅为向后兼容存量调用点，后续迭代应逐步迁移。
func GetIdentity(ctx context.Context) *Identity {
	if v, ok := ctx.Value(contextKey{}).(*Identity); ok {
		return v
	}
	return &Identity{}
}

// GetIdentityOk 从 context 获取身份信息，并返回是否真实存在
// ISO-04 修复：补齐此前缺失的实现，避免下游误把零值 Identity 当作合法身份（TenantID=0 等）。
//
// 行为约定：
//   - context 无 Identity（key 未注入）时返回 (nil, false)
//   - context 注入 nil Identity（上游错误调用 WithIdentity(ctx, nil)）时返回 (nil, false)，防御性处理
//   - context 注入非 nil Identity 时返回 (identity, true)，返回原指针而非拷贝，完整保留所有字段
//
// 调用方应优先使用本函数以显式区分"未认证"与"已认证"两种状态。
func GetIdentityOk(ctx context.Context) (*Identity, bool) {
	v := ctx.Value(contextKey{})
	if v == nil {
		return nil, false
	}
	identity, ok := v.(*Identity)
	if !ok || identity == nil {
		return nil, false
	}
	return identity, true
}

// GetUserID 从 context 获取 user_id（向后兼容）
func GetUserID(ctx context.Context) uint {
	return GetIdentity(ctx).UserID
}

// GetTenantID 从 context 获取 tenant_id
func GetTenantID(ctx context.Context) uint64 {
	return GetIdentity(ctx).TenantID
}

// GetRole 从 context 获取 role
func GetRole(ctx context.Context) string {
	return GetIdentity(ctx).Role
}

// GetAppID 从 context 获取 app_id
func GetAppID(ctx context.Context) string {
	return GetIdentity(ctx).AppID
}

// IsAdmin 检查是否是管理员
func IsAdmin(ctx context.Context) bool {
	role := GetRole(ctx)
	return role == "admin" || role == "owner"
}

// IsLegacy 检查是否是旧 app_id 认证
func IsLegacy(ctx context.Context) bool {
	return GetIdentity(ctx).IsLegacy
}
