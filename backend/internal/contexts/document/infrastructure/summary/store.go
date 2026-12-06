package summary

import (
	"context"
	"errors"
	"gorm.io/gorm"
	"interview-agents/internal/config"
	"interview-agents/internal/contexts/document/application"
	"interview-agents/internal/contexts/document/domain"
	"interview-agents/internal/model"
	"interview-agents/internal/pageindexchat"
	"interview-agents/internal/repository"
	"time"
)

type Store struct{ db *gorm.DB }

func Service() *application.OutlineSummaryService {
	cfg := config.GetGlobal()
	if cfg == nil || !cfg.RAG.PageIndex.Enabled || repository.GetDB() == nil {
		return nil
	}
	p := cfg.RAG.PageIndex
	svc := &application.OutlineSummaryService{Store: Store{repository.GetDB()}, MinChunks: p.MinChunksForSummary, MaxChars: p.MaxSummaryChars, Concurrency: p.SummaryConcurrency, Timeout: time.Duration(p.SummaryTimeoutMS) * time.Millisecond}
	if chat := pageindexchat.New(cfg); chat != nil {
		svc.Model = chat
	}
	return svc
}
func (s Store) scoped(ctx context.Context, v domain.SummaryVersion) *gorm.DB {
	return s.db.WithContext(ctx).Where("tenant_id=? AND kb_id=? AND document_id=?", v.TenantID, v.KBID, v.DocumentID)
}
func (s Store) authorized(ctx context.Context, v domain.SummaryVersion) *gorm.DB {
	return s.scoped(ctx, v).Where(`EXISTS (SELECT 1 FROM kb_document d
 JOIN kb_knowledge_base k ON k.id=d.kb_id AND k.tenant_id=d.tenant_id
 JOIN rag_tenant t ON t.id=k.tenant_id AND t.status='active'
 JOIN rag_tenant_kb_permission p ON p.tenant_id=t.id AND p.kb_id=k.id
 WHERE p.permission IN ('write','admin') AND d.id=? AND d.tenant_id=?
 AND d.kb_id=? AND d.active_version=? AND d.deleted=0 AND k.status='active')`, v.DocumentID, v.TenantID, v.KBID, v.Version)
}
func (s Store) active(ctx context.Context, v domain.SummaryVersion) *gorm.DB {
	return s.authorized(ctx, v).Where("version=?", v.Version)
}
func (s Store) Load(ctx context.Context, v domain.SummaryVersion) (domain.SummarySnapshot, error) {
	var out domain.SummarySnapshot
	if err := s.active(ctx, v).Model(&model.KBDocumentOutlineNode{}).Order("sort_order").Find(&out.Nodes).Error; err != nil {
		return out, err
	}
	if len(out.Nodes) == 0 {
		return out, nil
	}
	if err := s.active(ctx, v).Model(&model.KBDocumentChunkSnapshot{}).Order("chunk_index").Find(&out.Chunks).Error; err != nil {
		return out, err
	}
	last := s.authorized(ctx, v).Model(&model.KBDocumentOutlineNode{}).Select("MAX(version)").Where("version<?", v.Version)
	var prior []domain.SummaryNode
	if err := s.authorized(ctx, v).Model(&model.KBDocumentOutlineNode{}).Select("section_hash,summary").Where("version=(?) AND summary_status='ready' AND summary<>'' AND section_hash<>''", last).Order("sort_order").Find(&prior).Error; err != nil {
		return out, err
	}
	out.Previous = map[string]string{}
	for _, n := range prior {
		out.Previous[n.SectionHash] = n.Summary
	}
	return out, nil
}
func (s Store) Skip(ctx context.Context, v domain.SummaryVersion) error {
	return s.active(ctx, v).Model(&model.KBDocumentOutlineNode{}).Updates(map[string]any{"summary_status": "skipped", "summary_error": "", "summary": nil, "summary_updated_at": time.Now()}).Error
}
func (s Store) Save(ctx context.Context, v domain.SummaryVersion, n domain.SummaryNode, u domain.SummaryUpdate) error {
	q := s.active(ctx, v).Model(&model.KBDocumentOutlineNode{}).Where("node_key=? AND summary_status=?", n.NodeKey, n.SummaryStatus)
	if n.SummaryUpdatedAt == nil {
		q = q.Where("summary_updated_at IS NULL")
	} else {
		q = q.Where("summary_updated_at=?", *n.SummaryUpdatedAt)
	}
	result := q.Updates(map[string]any{"summary_status": u.Status, "summary": u.Summary, "summary_error": u.Error, "section_hash": u.Hash, "summary_updated_at": time.Now().UTC().Truncate(time.Millisecond)})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return errors.New("生效版本或节点状态已变更")
	}
	return nil
}
