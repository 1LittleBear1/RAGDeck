package repository

import (
	"interview-agents/internal/model"

	"gorm.io/gorm"
)

// RAGTenantUsageRepository 租户用量仓储，封装租户维度的知识库/文档/存储用量统计查询。
type RAGTenantUsageRepository struct {
	db *gorm.DB
}

// NewRAGTenantUsageRepository 构造 RAGTenantUsageRepository 实例，注入数据库句柄 db。
func NewRAGTenantUsageRepository(db *gorm.DB) *RAGTenantUsageRepository {
	return &RAGTenantUsageRepository{db: db}
}

// CountKnowledgeBases 统计指定租户下的知识库数量。
func (r *RAGTenantUsageRepository) CountKnowledgeBases(tenantID uint64) (int64, error) {
	var count int64
	err := r.db.Model(&model.KBKnowledgeBase{}).
		Where("tenant_id = ?", tenantID).
		Count(&count).Error
	return count, err
}

// CountDocuments 统计指定租户下未删除文档的数量。
func (r *RAGTenantUsageRepository) CountDocuments(tenantID uint64) (int64, error) {
	var count int64
	err := r.db.Model(&model.KBDocument{}).
		Where("tenant_id = ? AND deleted = 0", tenantID).
		Count(&count).Error
	return count, err
}

// SumStorageBytes 统计指定租户下未删除文档的存储字节数总和（空表返回 0）。
func (r *RAGTenantUsageRepository) SumStorageBytes(tenantID uint64) (int64, error) {
	var totalBytes int64
	err := r.db.Model(&model.KBDocument{}).
		Where("tenant_id = ? AND deleted = 0", tenantID).
		Select("COALESCE(SUM(file_size), 0)").
		Scan(&totalBytes).Error
	return totalBytes, err
}
