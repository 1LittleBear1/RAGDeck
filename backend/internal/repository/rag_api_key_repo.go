package repository

import (
	"interview-agents/internal/model"

	"gorm.io/gorm"
)

// RAGAPIKeyRepository API Key 仓储，封装 rag_api_key 表的数据访问。
type RAGAPIKeyRepository struct {
	db *gorm.DB
}

// NewRAGAPIKeyRepository 构造 RAGAPIKeyRepository 实例，注入数据库句柄 db。
func NewRAGAPIKeyRepository(db *gorm.DB) *RAGAPIKeyRepository {
	return &RAGAPIKeyRepository{db: db}
}

// Create 写入一条 API Key 记录。
func (r *RAGAPIKeyRepository) Create(key *model.RAGAPIKey) error {
	return r.db.Create(key).Error
}

// GetByID 按主键 ID 查询单条 API Key 记录。
func (r *RAGAPIKeyRepository) GetByID(id uint64) (*model.RAGAPIKey, error) {
	var key model.RAGAPIKey
	err := r.db.Where("id = ?", id).First(&key).Error
	return &key, err
}

// GetByIDForTenant 按租户 ID 与主键 ID 查询单条 API Key 记录（租户隔离）。
func (r *RAGAPIKeyRepository) GetByIDForTenant(tenantID, id uint64) (*model.RAGAPIKey, error) {
	var key model.RAGAPIKey
	err := r.db.Where("tenant_id = ? AND id = ?", tenantID, id).First(&key).Error
	return &key, err
}

// GetByKeyHash 按 Key 哈希查询单条 API Key 记录（用于鉴权时反查）。
func (r *RAGAPIKeyRepository) GetByKeyHash(keyHash string) (*model.RAGAPIKey, error) {
	var key model.RAGAPIKey
	err := r.db.Where("key_hash = ?", keyHash).First(&key).Error
	return &key, err
}

// ListByTenantID 按租户 ID 查询全部 API Key 记录，按创建时间倒序返回。
func (r *RAGAPIKeyRepository) ListByTenantID(tenantID uint64) ([]*model.RAGAPIKey, error) {
	var keys []*model.RAGAPIKey
	err := r.db.Where("tenant_id = ?", tenantID).Order("created_at DESC").Find(&keys).Error
	return keys, err
}

// ListByUserID 按用户 ID 查询全部 API Key 记录，按创建时间倒序返回。
func (r *RAGAPIKeyRepository) ListByUserID(userID uint64) ([]*model.RAGAPIKey, error) {
	var keys []*model.RAGAPIKey
	err := r.db.Where("user_id = ?", userID).Order("created_at DESC").Find(&keys).Error
	return keys, err
}

// Update 保存 API Key 记录（存在则更新全部字段）。
func (r *RAGAPIKeyRepository) Update(key *model.RAGAPIKey) error {
	return r.db.Save(key).Error
}

// UpdateLastUsed 更新指定 API Key 的最后使用时间为当前时刻。
func (r *RAGAPIKeyRepository) UpdateLastUsed(id uint64) error {
	return r.db.Model(&model.RAGAPIKey{}).Where("id = ?", id).Update("last_used_at", gorm.Expr("NOW()")).Error
}

// Delete 软删除指定 API Key（将状态置为 revoked）。
func (r *RAGAPIKeyRepository) Delete(id uint64) error {
	return r.db.Model(&model.RAGAPIKey{}).Where("id = ?", id).Update("status", "revoked").Error
}
