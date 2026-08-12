package repository

import (
	"interview-agents/internal/model"

	"gorm.io/gorm"
)

// RAGTenantKBPermissionRepository 租户-知识库权限仓储，封装 rag_tenant_kb_permission 表的数据访问。
type RAGTenantKBPermissionRepository struct {
	db *gorm.DB
}

// NewRAGTenantKBPermissionRepository 构造 RAGTenantKBPermissionRepository 实例，注入数据库句柄 db。
func NewRAGTenantKBPermissionRepository(db *gorm.DB) *RAGTenantKBPermissionRepository {
	return &RAGTenantKBPermissionRepository{db: db}
}

// Create 写入一条租户-知识库权限记录。
func (r *RAGTenantKBPermissionRepository) Create(permission *model.RAGTenantKBPermission) error {
	return r.db.Create(permission).Error
}

// GetByTenantAndKB 按租户 ID 与知识库 ID 查询单条权限记录。
func (r *RAGTenantKBPermissionRepository) GetByTenantAndKB(tenantID, kbID uint64) (*model.RAGTenantKBPermission, error) {
	var permission model.RAGTenantKBPermission
	err := r.db.Where("tenant_id = ? AND kb_id = ?", tenantID, kbID).First(&permission).Error
	return &permission, err
}

// ListByTenantID 按租户 ID 查询全部权限记录，按创建时间倒序返回。
func (r *RAGTenantKBPermissionRepository) ListByTenantID(tenantID uint64) ([]*model.RAGTenantKBPermission, error) {
	var permissions []*model.RAGTenantKBPermission
	err := r.db.Where("tenant_id = ?", tenantID).Order("created_at DESC").Find(&permissions).Error
	return permissions, err
}

// ListByKBID 按租户 ID 与知识库 ID 查询权限记录，按创建时间倒序返回。
func (r *RAGTenantKBPermissionRepository) ListByKBID(tenantID, kbID uint64) ([]*model.RAGTenantKBPermission, error) {
	var permissions []*model.RAGTenantKBPermission
	err := r.db.Where("tenant_id = ? AND kb_id = ?", tenantID, kbID).Order("created_at DESC").Find(&permissions).Error
	return permissions, err
}

// Update 按租户 ID 与知识库 ID 更新权限级别。
func (r *RAGTenantKBPermissionRepository) Update(permission *model.RAGTenantKBPermission) error {
	return r.db.Model(&model.RAGTenantKBPermission{}).
		Where("tenant_id = ? AND kb_id = ?", permission.TenantID, permission.KBID).
		Update("permission", permission.Permission).Error
}

// Delete 按租户 ID 与知识库 ID 删除权限记录。
func (r *RAGTenantKBPermissionRepository) Delete(tenantID, kbID uint64) error {
	return r.db.Where("tenant_id = ? AND kb_id = ?", tenantID, kbID).Delete(&model.RAGTenantKBPermission{}).Error
}
