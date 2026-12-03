package infrastructure

import (
	"context"
	"fmt"
	"gorm.io/gorm"
	"interview-agents/internal/contexts/evaluation/domain"
	kb "interview-agents/internal/contexts/kb/domain"
	"slices"
	"strings"
)

type SnapshotChunk struct {
	DocumentID, TenantID   uint64
	KBID                   uint64 `gorm:"column:kb_id"`
	FileName, MilvusID     string
	kb.ChunkSnapshotRecord `gorm:"embedded"`
}
type Snapshot struct {
	documents map[uint64][]SnapshotChunk
	byID      map[string]SnapshotChunk
}

func NewSnapshot(rows []SnapshotChunk) (*Snapshot, error) {
	s := &Snapshot{documents: map[uint64][]SnapshotChunk{}, byID: map[string]SnapshotChunk{}}
	for _, r := range rows {
		if r.ChunkID == "" || r.ChunkIndex != len(s.documents[r.DocumentID]) {
			return nil, fmt.Errorf("文档 %d 的快照编号为空或顺序不连续", r.DocumentID)
		}
		s.documents[r.DocumentID] = append(s.documents[r.DocumentID], r)
		for _, id := range []string{r.ChunkID, r.MilvusID} {
			if id != "" {
				if old, ok := s.byID[id]; ok && old.ChunkID != r.ChunkID {
					return nil, fmt.Errorf("快照编号冲突: %s", id)
				}
				s.byID[id] = r
			}
		}
	}
	return s, nil
}
func NeedsSnapshot(cases []domain.DatasetCase) bool {
	return slices.ContainsFunc(cases, func(c domain.DatasetCase) bool { return len(c.AnchorQuotes)+len(c.CrossChunkAnchors) > 0 })
}

// LoadActiveSnapshot 用一条只读查询固定活动版本，并记录复用向量的物理编号。
func LoadActiveSnapshot(ctx context.Context, db *gorm.DB, cases []domain.DatasetCase) (*Snapshot, error) {
	if db == nil {
		return nil, fmt.Errorf("缺少快照数据库")
	}
	scope := db.Session(&gorm.Session{NewDB: true})
	used := false
	for _, c := range cases {
		if len(c.AnchorQuotes)+len(c.CrossChunkAnchors) == 0 {
			continue
		}
		if c.TenantID == 0 || len(c.KBIDs) == 0 || slices.Contains(c.KBIDs, uint64(0)) {
			return nil, fmt.Errorf("%s: 快照需要 tenant_id 和 kb_ids", c.ID)
		}
		scope = scope.Or("(s.tenant_id = ? AND s.kb_id IN ?)", c.TenantID, c.KBIDs)
		used = true
	}
	if !used {
		return nil, fmt.Errorf("没有待解析的锚点")
	}
	var rows []SnapshotChunk
	err := db.WithContext(ctx).Table("kb_document_chunk_snapshot AS s").
		Select("s.document_id, s.tenant_id, s.kb_id, d.file_name, s.milvus_id, s.chunk_index, s.chunk_id, s.content, s.section_path").
		Joins("JOIN kb_document AS d ON d.id = s.document_id AND d.active_version = s.version AND d.kb_id = s.kb_id AND d.tenant_id = s.tenant_id AND d.deleted = 0").
		Where(scope).Order("s.document_id,s.chunk_index").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return NewSnapshot(rows)
}
func (s *Snapshot) Match(c domain.DatasetCase, a domain.AnchorTarget) ([]string, error) {
	quote := domain.NormalizeQuote(a.Quote)
	if a.FileName == "" || quote == "" {
		return nil, fmt.Errorf("锚点缺少文档名或原文")
	}
	var ids []string
	for _, doc := range s.documents {
		head := doc[0]
		if head.FileName != a.FileName || head.TenantID != c.TenantID || !slices.Contains(c.KBIDs, head.KBID) {
			continue
		}
		var matches []string
		for _, row := range doc {
			if strings.Contains(domain.NormalizeQuote(row.SectionPath), domain.NormalizeQuote(a.SectionHint)) && strings.Contains(domain.NormalizeQuote(row.Content), quote) {
				matches = append(matches, row.ChunkID)
			}
		}
		if len(matches) > 0 && len(ids) > 0 {
			return nil, fmt.Errorf("命中多个同名文档，请缩小范围")
		}
		ids = append(ids, matches...)
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("当前范围内未找到原文")
	}
	return ids, nil
}
func (s *Snapshot) CurrentID(id string) string {
	if r, ok := s.byID[id]; ok {
		return r.ChunkID
	}
	return id
}
func (s *Snapshot) Text(id string) (string, error) {
	r, ok := s.byID[id]
	if !ok {
		return "", fmt.Errorf("返回编号 %q 不在固定快照内", id)
	}
	return r.Content, nil
}
func (s *Snapshot) Window(id string) ([]domain.EvidenceText, error) {
	r, ok := s.byID[id]
	if !ok {
		return nil, fmt.Errorf("缺少窗口中心 %q", id)
	}
	doc := s.documents[r.DocumentID]
	radius := 1
	bounds, err := kb.ResolveChunkWindowBounds(len(doc), kb.ChunkWindowParams{ChunkIndex: &r.ChunkIndex, Before: &radius, After: &radius})
	if err != nil {
		return nil, err
	}
	var rows []kb.ChunkSnapshotRecord
	for _, v := range doc[bounds.RangeStart : bounds.RangeEnd+1] {
		rows = append(rows, v.ChunkSnapshotRecord)
	}
	window, _ := bounds.ApplyCharBudget(rows, &r.ChunkIndex, len(doc))
	var out []domain.EvidenceText
	for _, v := range window {
		out = append(out, domain.EvidenceText{ID: v.ChunkID, Content: v.Content})
	}
	return out, nil
}
