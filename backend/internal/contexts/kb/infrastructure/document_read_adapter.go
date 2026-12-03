package infrastructure

import (
	"context"
	"errors"

	"gorm.io/gorm"
	"interview-agents/internal/contexts/kb/domain"
	"interview-agents/internal/model"
)

type documentReadAdapter struct{}

func (documentReadAdapter) GetDocumentByID(ctx context.Context, id uint64, scope domain.ActorScope, allowed []uint64, write bool) (*domain.Document, error) {
	var doc model.KBDocument
	q := dbFromContext(ctx).WithContext(ctx).Model(&model.KBDocument{}).Where("kb_document.id=? AND deleted=0", id)
	if scope.APIKey || allowed != nil {
		q = q.Where("kb_document.kb_id IN ?", allowed)
	}
	if write || scope.APIKey {
		q = q.Where("kb_document.tenant_id=?", scope.TenantID)
	} else {
		q = q.Where("(kb_document.tenant_id=? OR kb_document.tenant_id=0)", scope.TenantID)
	}
	if !write {
		q = q.Where("(kb_document.tenant_id=0 OR EXISTS (SELECT 1 FROM kb_knowledge_base k JOIN rag_tenant t ON t.id=k.tenant_id AND t.status='active' JOIN rag_tenant_kb_permission p ON p.kb_id=k.id AND p.tenant_id=t.id WHERE k.id=kb_document.kb_id AND k.tenant_id=kb_document.tenant_id AND k.status='active' AND p.permission IN ('read','write','admin')))")
	}
	if write {
		q = q.Joins("JOIN kb_knowledge_base k ON k.id=kb_document.kb_id AND k.tenant_id=kb_document.tenant_id AND k.status='active'").
			Joins("JOIN rag_tenant t ON t.id=k.tenant_id AND t.status='active'").
			Joins("JOIN rag_tenant_kb_permission p ON p.kb_id=k.id AND p.tenant_id=t.id AND p.permission IN ?", []string{"write", "admin"})
	}
	err := q.Take(&doc).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrDocumentNotFound
	}
	if err != nil {
		return nil, err
	}
	return ToDomainDocument(&doc), nil
}

func (documentReadAdapter) ListOutlineNodes(ctx context.Context, tenantID, kbID, id uint64, version uint32) ([]domain.OutlineNodeRecord, error) {
	var nodes []domain.OutlineNodeRecord
	err := dbFromContext(ctx).WithContext(ctx).Model(&model.KBDocumentOutlineNode{}).
		Select("node_key, parent_node_key, sort_order, level, title, section_path, outline_mode, page_start, page_end, chunk_start, chunk_end, chunk_count,summary,summary_status").
		Where("tenant_id=? AND kb_id=? AND document_id = ? AND version = ?", tenantID, kbID, id, version).Order("sort_order ASC").Scan(&nodes).Error
	return nodes, err
}

func (documentReadAdapter) ListChunkSnapshotsByRange(ctx context.Context, tenantID, kbID, id uint64, version uint32, start, end int) ([]domain.ChunkSnapshotRecord, error) {
	var chunks []domain.ChunkSnapshotRecord
	err := dbFromContext(ctx).WithContext(ctx).Model(&model.KBDocumentChunkSnapshot{}).
		Select("chunk_index, chunk_id, content, content_type, section_path, page_number, token_count").
		Where("tenant_id=? AND kb_id=? AND document_id = ? AND version = ? AND chunk_index BETWEEN ? AND ?", tenantID, kbID, id, version, start, end).Order("chunk_index ASC").Scan(&chunks).Error
	return chunks, err
}

func (documentReadAdapter) CountChunkSnapshots(ctx context.Context, tenantID, kbID, id uint64, version uint32) (int, error) {
	var count int64
	err := dbFromContext(ctx).WithContext(ctx).Model(&model.KBDocumentChunkSnapshot{}).Where("tenant_id=? AND kb_id=? AND document_id = ? AND version = ?", tenantID, kbID, id, version).Count(&count).Error
	return int(count), err
}
