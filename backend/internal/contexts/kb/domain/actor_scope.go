package domain

// ActorScope 操作者作用域，封装当前请求的 tenant 和 user 标识。
// 用于 tenant 隔离判断和 isolation scope 应用。
type ActorScope struct {
	// APIKey 标记外部作用域，要求明确租户归属且知识库可用。
	APIKey   bool
	TenantID uint64
	UserID   uint
}

// IsKnowledgeBaseAccessibleToActor 判断知识库是否对操作者可见。
// 保留 tenant legacy fallback 语义：
//   - tenant 匹配：当 tenantID > 0 且 kb.TenantID > 0 时，按 tenant 匹配。
//   - legacy user fallback：当 kb.TenantID == 0（遗留数据）时，回退到 user_id 匹配。
//
// 与 handler.isKnowledgeBaseAccessibleToActor 保持完全一致。
func IsKnowledgeBaseAccessibleToActor(kb *KnowledgeBase, scope ActorScope) bool {
	if kb == nil || scope.UserID == 0 {
		return false
	}
	if scope.APIKey {
		return scope.TenantID != 0 && kb.TenantID == scope.TenantID && kb.Status == KnowledgeBaseStatusActive
	}
	if scope.TenantID > 0 && kb.TenantID > 0 {
		return kb.TenantID == scope.TenantID
	}
	return kb.UserID == scope.UserID
}

// LegacyTenantFallback 描述 tenant 隔离的遗留回退语义，用于 isolation scope 应用。
// 当 tenantID > 0 时，匹配 tenant_id = ? OR (tenant_id = 0 AND user_id = ?)。
// 当 tenantID == 0 且 userID > 0 时，仅匹配 user_id = ?。
type LegacyTenantFallback struct {
	TenantID     uint64
	UserID       uint
	TenantColumn string
	UserColumn   string
}

// NewLegacyTenantFallback 创建遗留回退作用域。
// tenantColumn 和 userColumn 对应数据库列名，由 infrastructure 适配器使用。
func NewLegacyTenantFallback(scope ActorScope, tenantColumn, userColumn string) LegacyTenantFallback {
	return LegacyTenantFallback{
		TenantID:     scope.TenantID,
		UserID:       scope.UserID,
		TenantColumn: tenantColumn,
		UserColumn:   userColumn,
	}
}

// HasTenant 判断是否具备 tenant 作用域。
func (f LegacyTenantFallback) HasTenant() bool {
	return f.TenantID > 0
}

// HasUser 判断是否具备 user 作用域。
func (f LegacyTenantFallback) HasUser() bool {
	return f.UserID > 0
}

// IsEmpty 判断作用域是否为空（既无 tenant 也无 user）。
// 空作用域对应 "1 = 0" 查询，不返回任何记录。
func (f LegacyTenantFallback) IsEmpty() bool {
	return f.TenantID == 0 && f.UserID == 0
}
