package model

import "time"

// 租户-知识库权限级别常量：read（只读）、write（读写）、admin（管理）。
const (
	RAGTenantKBPermissionRead  = "read"
	RAGTenantKBPermissionWrite = "write"
	RAGTenantKBPermissionAdmin = "admin"
)

// RAGTenantKBPermission 租户-知识库权限模型，记录租户对某知识库的授权关系与权限级别。
type RAGTenantKBPermission struct {
	ID         uint64    `json:"id" gorm:"primaryKey;autoIncrement"`
	TenantID   uint64    `json:"tenant_id" gorm:"index;uniqueIndex:uk_tenant_kb_permission,priority:1;not null"`
	KBID       uint64    `json:"kb_id" gorm:"index;uniqueIndex:uk_tenant_kb_permission,priority:2;not null"`
	Permission string    `json:"permission" gorm:"size:16;not null;default:'read'"`
	CreatedAt  time.Time `json:"created_at" gorm:"autoCreateTime"`
}

// TableName 指定 RAGTenantKBPermission 对应的数据库表名。
func (RAGTenantKBPermission) TableName() string {
	return "rag_tenant_kb_permission"
}
