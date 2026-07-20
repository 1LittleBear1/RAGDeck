package repository

import (
	"interview-agents/internal/model"

	"gorm.io/gorm"
)

// RAGUserRepository 用户仓储，封装 rag_user 表的数据访问。
type RAGUserRepository struct {
	db *gorm.DB
}

// NewRAGUserRepository 构造 RAGUserRepository 实例，注入数据库句柄 db。
func NewRAGUserRepository(db *gorm.DB) *RAGUserRepository {
	return &RAGUserRepository{db: db}
}

// Create 写入一条用户记录。
func (r *RAGUserRepository) Create(user *model.RAGUser) error {
	return r.db.Create(user).Error
}

// GetByID 按主键 ID 查询单条用户记录。
func (r *RAGUserRepository) GetByID(id uint64) (*model.RAGUser, error) {
	var user model.RAGUser
	err := r.db.Where("id = ?", id).First(&user).Error
	return &user, err
}

// GetByEmail 按邮箱查询单条用户记录。
func (r *RAGUserRepository) GetByEmail(email string) (*model.RAGUser, error) {
	var user model.RAGUser
	err := r.db.Where("email = ?", email).First(&user).Error
	return &user, err
}

// Update 保存用户记录（存在则更新全部字段）。
func (r *RAGUserRepository) Update(user *model.RAGUser) error {
	return r.db.Save(user).Error
}

// UpdateLastLogin 更新指定用户的最后登录时间为当前时刻。
func (r *RAGUserRepository) UpdateLastLogin(userID uint64) error {
	return r.db.Model(&model.RAGUser{}).Where("id = ?", userID).Update("last_login_at", gorm.Expr("NOW()")).Error
}

// ListByTenantID 按租户 ID 查询全部用户记录。
func (r *RAGUserRepository) ListByTenantID(tenantID uint64) ([]*model.RAGUser, error) {
	var users []*model.RAGUser
	err := r.db.Where("tenant_id = ?", tenantID).Find(&users).Error
	return users, err
}
