package repository

import (
	"context"
	"fmt"
	"interview-agents/internal/cache/semantic"
	"interview-agents/internal/model"

	"gorm.io/gorm"
)

// KBTenantRepository 知识库租户仓储，封装 kb_knowledge_base 表按租户维度的数据访问。
type KBTenantRepository struct {
	db *gorm.DB
}

// NewKBTenantRepository 构造 KBTenantRepository 实例，注入数据库句柄 db。
func NewKBTenantRepository(db *gorm.DB) *KBTenantRepository {
	return &KBTenantRepository{db: db}
}

// ListByTenant 按租户 ID 分页查询知识库，按创建时间倒序返回；page/pageSize 非正时不分页。
func (r *KBTenantRepository) ListByTenant(tenantID uint64, page, pageSize int) ([]*model.KBKnowledgeBase, error) {
	var knowledgeBases []*model.KBKnowledgeBase

	query := r.db.Where("tenant_id = ?", tenantID).Order("created_at DESC")
	if page > 0 && pageSize > 0 {
		query = query.Offset((page - 1) * pageSize).Limit(pageSize)
	}

	err := query.Find(&knowledgeBases).Error
	return knowledgeBases, err
}

// GetByIDForTenant 按租户 ID 与知识库 ID 查询单条知识库记录（租户隔离）。
func (r *KBTenantRepository) GetByIDForTenant(tenantID, kbID uint64) (*model.KBKnowledgeBase, error) {
	var knowledgeBase model.KBKnowledgeBase
	err := r.db.Where("tenant_id = ? AND id = ?", tenantID, kbID).First(&knowledgeBase).Error
	return &knowledgeBase, err
}

// CreateForTenant 为指定租户创建知识库（自动写入 tenantID）。
func (r *KBTenantRepository) CreateForTenant(tenantID uint64, kb *model.KBKnowledgeBase) error {
	kb.TenantID = tenantID
	return r.db.Create(kb).Error
}

// UpdateByIDForTenant 按租户 ID 与知识库 ID 更新指定字段，过滤 tenant_id 防止越权改租户，updates 为空时不执行更新。
func (r *KBTenantRepository) UpdateByIDForTenant(tenantID, kbID uint64, updates map[string]interface{}) error {
	if len(updates) == 0 {
		return nil
	}

	safeUpdates := make(map[string]interface{}, len(updates)+1)
	for key, value := range updates {
		if key == "tenant_id" {
			continue
		}
		safeUpdates[key] = value
	}

	result := r.db.Model(&model.KBKnowledgeBase{}).Where("tenant_id = ? AND id = ?", tenantID, kbID).Updates(safeUpdates)
	if result.Error != nil {
		return result.Error
	}
	_, statusChanged := safeUpdates["status"]
	_, bindingChanged := safeUpdates["vector_collection"]
	if result.RowsAffected > 0 && (statusChanged || bindingChanged) {
		return semantic.InvalidateKnowledgeBase(context.Background(), tenantID, kbID)
	}
	return nil
}

// DeleteByIDForTenant 按租户 ID 与知识库 ID 删除知识库记录（租户隔离）。
func (r *KBTenantRepository) DeleteByIDForTenant(tenantID, kbID uint64) error {
	if err := r.db.Where("tenant_id = ? AND id = ?", tenantID, kbID).Delete(&model.KBKnowledgeBase{}).Error; err != nil {
		return err
	}
	return semantic.InvalidateKnowledgeBase(context.Background(), tenantID, kbID)
}

// CountByTenant 统计指定租户下的知识库数量。
func (r *KBTenantRepository) CountByTenant(tenantID uint64) (int64, error) {
	var count int64
	err := r.db.Model(&model.KBKnowledgeBase{}).Where("tenant_id = ?", tenantID).Count(&count).Error
	return count, err
}

// ActiveReadableKBIDs 在同一条查询内验证租户归属、显式授权与启用状态。
func (r *KBTenantRepository) ActiveReadableKBIDs(ctx context.Context, tenant uint64, requested []uint64) ([]uint64, error) {
	if r.db == nil {
		return nil, fmt.Errorf("知识库权限存储未初始化")
	}
	q := r.db.WithContext(ctx).Model(&model.KBKnowledgeBase{}).
		Joins("JOIN rag_tenant ON rag_tenant.id = kb_knowledge_base.tenant_id AND rag_tenant.status = ?", "active").
		Joins("JOIN rag_tenant_kb_permission p ON p.kb_id = kb_knowledge_base.id AND p.tenant_id = kb_knowledge_base.tenant_id").
		Where("kb_knowledge_base.tenant_id = ? AND kb_knowledge_base.status = ? AND p.permission IN ?", tenant, model.KBKnowledgeBaseStatusActive, []string{"read", "write", "admin"})
	if len(requested) > 0 {
		q = q.Where("kb_knowledge_base.id IN ?", requested)
	}
	var ids []uint64
	err := q.Order("kb_knowledge_base.id").Pluck("kb_knowledge_base.id", &ids).Error
	return ids, err
}
