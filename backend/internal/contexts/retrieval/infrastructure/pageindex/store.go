package pageindex

import (
	"cmp"
	"context"
	"interview-agents/internal/contexts/retrieval/infrastructure/snapshot"

	"gorm.io/gorm"
	"interview-agents/internal/config"
	"interview-agents/internal/contexts/retrieval/domain"
	"interview-agents/internal/pageindexchat"
	"interview-agents/internal/repository"
	"slices"
)

type sqlTreeStore struct {
	db        func() *gorm.DB
	minChunks int
}

func New(cfg *config.Config) domain.TreeNavigatorPort {
	if cfg == nil || !cfg.RAG.PageIndex.Enabled {
		return nil
	}
	chat := pageindexchat.New(cfg)
	if chat == nil {
		return nil
	}
	return &PageIndexTreeNavigator{sqlTreeStore{db: repository.GetDB, minChunks: cfg.RAG.PageIndex.MinChunksForSummary}, chat}
}

// 目录、切片两次读取分别重验生效版本和租户归属，避免导航期间切版后读到旧原文。
func (s sqlTreeStore) query(ctx context.Context, r domain.TreeNavigateRequest, table string) (*gorm.DB, error) {
	q, err := snapshot.ScopedQuery(ctx, s.db(), table, r.TenantID, r.AllowedKBIDs, r.MetadataFilter)
	if err != nil {
		return nil, err
	}
	return q.Where("d.chunk_count>=?", s.minChunks), nil
}
func (s sqlTreeStore) Nodes(ctx context.Context, r domain.TreeNavigateRequest, ids []uint64) ([]treeNode, error) {
	q, err := s.query(ctx, r, "kb_document_outline_node")
	if err != nil {
		return nil, err
	}
	q = q.Where("x.summary_status='ready' AND x.summary IS NOT NULL AND x.summary<>''")
	if ids == nil {
		q = q.Distinct("x.document_id,x.tenant_id,x.kb_id,d.file_name,CASE WHEN x.level<=2 THEN x.title ELSE '' END AS title,CASE WHEN x.level<=2 THEN x.summary ELSE '' END AS summary")
	} else {
		q = q.Where("x.document_id IN ?", ids).Select("x.*,d.file_name").Order("x.document_id,x.sort_order")
	}
	var rows []treeNode
	err = q.Scan(&rows).Error
	return rows, err
}
func (s sqlTreeStore) Chunks(ctx context.Context, r domain.TreeNavigateRequest, n treeNode) (selected []treeChunk, err error) {
	q, err := s.query(ctx, r, "kb_document_chunk_snapshot")
	if err != nil {
		return nil, err
	}
	rows, err := q.Select("x.chunk_index,x.content,x.content_type,x.chunk_id,x.milvus_id,x.page_number,x.token_count,x.section_path").Where("x.document_id=? AND x.kb_id=? AND x.version=? AND x.chunk_index BETWEEN ? AND ?", n.DocumentID, n.KbID, n.Version, n.ChunkStart, n.ChunkEnd).Order("x.chunk_index").Rows()
	if err != nil {
		return nil, err
	}
	defer func() {
		if e := rows.Close(); e != nil && err == nil {
			err = e
		}
	}()
	// 顺序读游标，只保留首块与有限个候选。小章节保留原顺序。
	type ranked struct {
		chunk treeChunk
		score int
	}
	query := grams(r.Query)
	var best []ranked
	count := 0
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var chunk treeChunk
		if err := q.ScanRows(rows, &chunk); err != nil {
			return nil, err
		}
		count++
		if count == 1 {
			selected = append(selected, chunk)
			continue
		}
		if r.MaxChunksPerNode == 1 {
			break
		}
		item := ranked{chunk, overlap(query, chunk.Content)}
		index, _ := slices.BinarySearchFunc(best, item, func(l, r ranked) int {
			if n := cmp.Compare(r.score, l.score); n != 0 {
				return n
			}
			return cmp.Compare(l.chunk.ChunkIndex, r.chunk.ChunkIndex)
		})
		if index < r.MaxChunksPerNode-1 {
			best = slices.Insert(best, index, item)
			if len(best) >= r.MaxChunksPerNode {
				best = best[:r.MaxChunksPerNode-1]
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if count <= r.MaxChunksPerNode {
		slices.SortFunc(best, func(l, r ranked) int { return cmp.Compare(l.chunk.ChunkIndex, r.chunk.ChunkIndex) })
	}
	for _, item := range best {
		selected = append(selected, item.chunk)
	}
	return selected, nil
}
