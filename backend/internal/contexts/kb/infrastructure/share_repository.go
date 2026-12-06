package infrastructure

import (
	"context"
	"errors"
	"gorm.io/gorm"
	d "interview-agents/internal/contexts/kb/domain"
	"interview-agents/internal/model"
	"time"
)

type ShareRepository struct{ db *gorm.DB }

func NewShareRepository(db *gorm.DB) *ShareRepository { return &ShareRepository{db} }
func shareLookupError(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return d.ErrShareNotFound
	}
	return err
}
func (r *ShareRepository) ActiveKB(ctx context.Context, tenant, kb uint64) (*d.KnowledgeBase, error) {
	return r.authorizedKB(ctx, tenant, kb, []string{model.RAGTenantKBPermissionRead, model.RAGTenantKBPermissionWrite, model.RAGTenantKBPermissionAdmin})
}
func (r *ShareRepository) WritableKB(ctx context.Context, tenant, kb uint64) error {
	_, err := r.authorizedKB(ctx, tenant, kb, []string{model.RAGTenantKBPermissionWrite, model.RAGTenantKBPermissionAdmin})
	return err
}
func (r *ShareRepository) authorizedKB(ctx context.Context, tenant, kb uint64, permissions []string) (*d.KnowledgeBase, error) {
	var row model.KBKnowledgeBase
	err := r.db.WithContext(ctx).Model(&model.KBKnowledgeBase{}).
		Joins("JOIN rag_tenant AS t ON t.id = kb_knowledge_base.tenant_id AND t.status = ?", "active").
		Joins("JOIN rag_tenant_kb_permission AS p ON p.tenant_id = t.id AND p.kb_id = kb_knowledge_base.id").
		Where("kb_knowledge_base.id = ? AND kb_knowledge_base.tenant_id = ? AND kb_knowledge_base.status = ? AND p.permission IN ?", kb, tenant, d.KnowledgeBaseStatusActive, permissions).Take(&row).Error
	if err != nil {
		return nil, shareLookupError(err)
	}
	return ToDomainKnowledgeBase(&row), nil
}
func (r *ShareRepository) Create(ctx context.Context, v *d.KBShare) error {
	return r.db.WithContext(ctx).Table("rag_kb_share").Omit("HasPassword").Create(v).Error
}
func (r *ShareRepository) List(ctx context.Context, t, k uint64) ([]d.KBShare, error) {
	rows := []d.KBShare{}
	err := r.db.WithContext(ctx).Table("rag_kb_share").Where("tenant_id = ? AND kb_id = ?", t, k).Order("created_at DESC, id DESC").Find(&rows).Error
	return rows, err
}
func (r *ShareRepository) Revoke(ctx context.Context, t, k, id uint64, now time.Time) error {
	q := r.db.WithContext(ctx).Table("rag_kb_share").Where("tenant_id = ? AND kb_id = ? AND id = ?", t, k, id).Updates(map[string]any{"status": d.ShareRevoked, "revoked_at": now})
	if q.Error != nil {
		return q.Error
	}
	if q.RowsAffected == 0 {
		return d.ErrShareNotFound
	}
	return nil
}
func (r *ShareRepository) Find(ctx context.Context, hash string) (d.KBShare, error) {
	var v d.KBShare
	err := r.db.WithContext(ctx).Table("rag_kb_share").Where("token_hash = ?", hash).Take(&v).Error
	return v, shareLookupError(err)
}
func (r *ShareRepository) Touch(ctx context.Context, hash string, now time.Time) error {
	return r.db.WithContext(ctx).Table("rag_kb_share").Where("token_hash = ?", hash).UpdateColumn("last_accessed_at", now).Error
}
