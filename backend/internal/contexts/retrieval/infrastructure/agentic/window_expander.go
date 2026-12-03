package agentic

import (
	"context"
	"errors"
	"gorm.io/gorm"
	"interview-agents/internal/contexts/retrieval/domain"
	"interview-agents/internal/contexts/retrieval/infrastructure/snapshot"
	"interview-agents/internal/repository"
	"math"
)

type WindowExpander struct{ DB func() *gorm.DB }

func NewWindowExpander() WindowExpander { return WindowExpander{repository.GetDB} }
func (w WindowExpander) Expand(ctx context.Context, r domain.ChunkWindowExpandRequest) ([]domain.CandidateDoc, error) {
	if r.DocumentID == 0 || min(r.ChunkIndex, r.Before, r.After) < 0 || r.After > math.MaxInt-r.ChunkIndex {
		return nil, errors.New("窗口位置无效")
	}
	q, err := snapshot.ScopedQuery(ctx, w.DB(), "kb_document_chunk_snapshot", r.TenantID, r.AllowedKBIDs, r.MetadataFilter)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		KBID                                    uint64 `gorm:"column:kb_id"`
		ChunkID, Content, FileName, SectionPath string
		ChunkIndex, PageNumber                  int
	}
	err = q.Select("x.kb_id,x.chunk_id,x.content,x.chunk_index,x.page_number,x.section_path,d.file_name").Where("x.document_id=? AND x.chunk_index BETWEEN ? AND ?", r.DocumentID, max(0, r.ChunkIndex-r.Before), r.ChunkIndex+r.After).Order("x.chunk_index").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	var out []domain.CandidateDoc
	for _, v := range rows {
		c := domain.CitationInfo{KBID: v.KBID, DocumentID: r.DocumentID, ChunkIndex: v.ChunkIndex, ChunkID: v.ChunkID, FileName: v.FileName}
		out = append(out, domain.CandidateDoc{ID: v.ChunkID, Content: v.Content, Route: domain.AgenticActionExpandWindow, Citation: c, Metadata: map[string]any{"tenant_id": r.TenantID, "kb_id": v.KBID, "document_id": r.DocumentID, "chunk_index": v.ChunkIndex, "chunk_id": v.ChunkID, "file_name": v.FileName, "page_number": v.PageNumber, "section_path": v.SectionPath}})
	}
	return out, nil
}
