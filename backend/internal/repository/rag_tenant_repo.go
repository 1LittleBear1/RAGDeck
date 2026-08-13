package repository

import (
	"interview-agents/internal/model"

	"gorm.io/gorm"
)

// RAGTenantRepository 租户仓储，封装 rag_tenant 表的数据访问。
type RAGTenantRepository struct {
	db *gorm.DB
}

// NewRAGTenantRepository 构造 RAGTenantRepository 实例，注入数据库句柄 db。
func NewRAGTenantRepository(db *gorm.DB) *RAGTenantRepository {
	return &RAGTenantRepository{db: db}
}

// Create 写入一条租户记录。
func (r *RAGTenantRepository) Create(tenant *model.RAGTenant) error {
	return r.db.Create(tenant).Error
}

// GetByID 按主键 ID 查询单条租户记录。
func (r *RAGTenantRepository) GetByID(id uint64) (*model.RAGTenant, error) {
	var tenant model.RAGTenant
	err := r.db.Where("id = ?", id).First(&tenant).Error
	return &tenant, err
}

// GetBySlug 按 slug 查询单条租户记录。
func (r *RAGTenantRepository) GetBySlug(slug string) (*model.RAGTenant, error) {
	var tenant model.RAGTenant
	err := r.db.Where("slug = ?", slug).First(&tenant).Error
	return &tenant, err
}

// Update 保存租户记录（存在则更新全部字段）。
func (r *RAGTenantRepository) Update(tenant *model.RAGTenant) error {
	return r.db.Save(tenant).Error
}
