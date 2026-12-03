package infrastructure

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"interview-agents/internal/contexts/document/domain"
	"interview-agents/internal/milvus"
	"interview-agents/internal/milvus/storage"
	"interview-agents/internal/model"
	"interview-agents/internal/repository"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type versionSnapshotAdapter struct{ indexer *storage.IndexerService }
type versionLockKey struct{}
type versionLock struct {
	db         *gorm.DB
	version    model.KBDocumentVersion
	collection string
}

func (a versionSnapshotAdapter) WithVersion(ctx context.Context, cmd domain.IngestCommand, fn func(context.Context) error) error {
	return repository.GetDB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		v, err := model.FindDocumentVersion(tx.Clauses(clause.Locking{Strength: "UPDATE"}), cmd.DocumentID, cmd.SnapshotVersion)
		if err != nil {
			return err
		}
		if v.KbID != cmd.KBID || v.JobID != cmd.JobID {
			return fmt.Errorf("版本与任务归属不符")
		}
		return fn(context.WithValue(ctx, versionLockKey{}, versionLock{tx, v, cmd.Collection}))
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
}

func (a versionSnapshotAdapter) LoadActive(ctx context.Context, id uint64) (uint32, []domain.ChunkSnapshotRef, error) {
	lock := ctx.Value(versionLockKey{}).(versionLock)
	var doc model.KBDocument
	if err := lock.db.Where("id = ? AND deleted = 0", id).First(&doc).Error; err != nil {
		return 0, nil, err
	}
	if doc.ActiveVersion == 0 {
		if err := lock.db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND deleted=0", id).First(&doc).Error; err != nil {
			return 0, nil, err
		}
	}
	var refs []domain.ChunkSnapshotRef
	if doc.ActiveVersion == 0 && doc.Status == model.KBDocumentStatusCompleted {
		// 升级前的文档没有指纹账本，首次更新时只登记其未版本化主键用于切换后清理。
		ids, err := a.indexer.DocumentVectorIDs(ctx, lock.collection, id)
		if err != nil {
			return 0, nil, err
		}
		for _, key := range ids[0] {
			refs = append(refs, domain.ChunkSnapshotRef{MilvusID: key})
		}
	} else if doc.ActiveVersion > 0 {
		if err := lock.db.Model(&model.KBDocumentChunkSnapshot{}).Select("embedding_hash,milvus_id").Where("document_id = ? AND version = ?", id, doc.ActiveVersion).Order("chunk_index").Scan(&refs).Error; err != nil {
			return 0, nil, err
		}
	}
	return doc.ActiveVersion, refs, nil
}
func (a versionSnapshotAdapter) MarkSuperseded(ctx context.Context, cmd domain.IngestCommand) error {
	lock := ctx.Value(versionLockKey{}).(versionLock)
	return lock.db.Model(&lock.version).Update("status", "superseded").Error
}
func (a versionSnapshotAdapter) Commit(ctx context.Context, cmd domain.IngestCommand, base uint32, plan domain.ChunkDiffPlan, outline []domain.OutlineNode) (bool, error) {
	lock := ctx.Value(versionLockKey{}).(versionLock)
	tx, v := lock.db, lock.version
	if !cmd.ClaimStartedAt.IsZero() {
		var job model.KBIngestJob
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("id=? AND status=? AND started_at=?", cmd.JobID, model.KBIngestJobStatusProcessing, cmd.ClaimStartedAt).First(&job).Error; err != nil {
			return false, fmt.Errorf("校验任务租约: %w", err)
		}
	}
	active, err := model.KBDocumentDao.ActivateVersion(tx, v, base, len(plan.Ordered))
	if err != nil {
		return false, err
	}
	if !active {
		var current model.KBDocument
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND deleted = 0", cmd.DocumentID).First(&current).Error; err != nil {
			return false, err
		}
		if current.ActiveVersion > cmd.SnapshotVersion {
			return false, a.MarkSuperseded(ctx, cmd)
		}
		return false, domain.ErrSnapshotBaseChanged
	}
	rows := make([]model.KBDocumentChunkSnapshot, 0, len(plan.Ordered))
	for i, c := range plan.Ordered {
		h := c.Metadata[domain.KeyEmbeddingHash].(string)
		kind, _ := c.Metadata["content_type"].(string)
		section, _ := c.Metadata["section_path"].(string)
		page, _ := c.Metadata["page_number"].(int)
		tokens, _ := c.Metadata["estimated_tokens"].(int)
		rows = append(rows, model.KBDocumentChunkSnapshot{
			TenantID:      v.TenantID,
			KbID:          v.KbID,
			DocumentID:    v.DocumentID,
			Version:       v.Version,
			ChunkIndex:    i,
			ChunkID:       domain.BuildDeterministicChunkID(v.KbID, v.DocumentID, v.Version, i, h),
			MilvusID:      c.ID,
			Content:       c.Content,
			ContentHash:   c.Metadata[domain.KeyContentHash].(string),
			EmbeddingHash: h,
			ContentType:   kind,
			SectionPath:   section,
			PageNumber:    page,
			TokenCount:    tokens,
		})
	}
	if err := tx.CreateInBatches(rows, 128).Error; err != nil {
		return false, err
	}
	nodes := make([]model.KBDocumentOutlineNode, 0, len(outline))
	for _, n := range outline {
		nodes = append(nodes, model.KBDocumentOutlineNode{
			TenantID: v.TenantID, KbID: v.KbID, DocumentID: v.DocumentID, Version: v.Version,
			NodeKey: n.NodeKey, ParentNodeKey: n.ParentNodeKey, SortOrder: uint32(n.SortOrder),
			Level: uint8(n.Level), Title: n.Title, SectionPath: n.SectionPath, OutlineMode: n.OutlineMode,
			PageStart: n.PageStart, PageEnd: n.PageEnd, ChunkStart: n.ChunkStart, ChunkEnd: n.ChunkEnd, ChunkCount: n.ChunkCount,
		})
	}
	if err := tx.CreateInBatches(nodes, 128).Error; err != nil {
		return false, fmt.Errorf("写入文档目录失败: %w", err)
	}
	if base > 0 {
		if err := tx.Model(&model.KBDocumentVersion{}).Where("document_id = ? AND version = ?", v.DocumentID, base).Update("status", "superseded").Error; err != nil {
			return false, err
		}
	}
	err = tx.Model(&v).Updates(map[string]any{
		"status":              "active",
		"activated_at":        time.Now(),
		"error_msg":           "",
		"chunk_count":         len(rows),
		"added_chunk_count":   len(plan.Added),
		"reused_chunk_count":  len(plan.Reused),
		"deleted_chunk_count": len(plan.RemovedMilvusIDs),
	}).Error
	return err == nil, err
}

func (a versionSnapshotAdapter) MarkFailed(ctx context.Context, cmd domain.IngestCommand, detail string) error {
	tx := repository.GetDB().WithContext(ctx).Model(&model.KBDocumentVersion{}).Where("document_id=? AND version=? AND status IN ?", cmd.DocumentID, cmd.SnapshotVersion, []string{"staging", "failed"})
	if !cmd.ClaimStartedAt.IsZero() {
		tx = tx.Where("EXISTS (SELECT 1 FROM kb_ingest_job WHERE id=? AND started_at=? AND status=?)", cmd.JobID, cmd.ClaimStartedAt, model.KBIngestJobStatusProcessing)
	}
	return tx.Updates(map[string]any{"status": "failed", "error_msg": detail}).Error
}

// 接管宕机任务时对账，覆盖写入后未提交、提交后未删旧这两个中断窗口。
func RecoverInterruptedVersion(ctx context.Context, cmd domain.IngestCommand) error {
	manager, err := milvus.GetMilvusManager()
	if err != nil {
		return err
	}
	idx := manager.GetIndexerService()
	if idx == nil {
		return fmt.Errorf("恢复任务所需索引器尚未初始化")
	}
	collection, err := NewCollectionResolverAdapter().Resolve(cmd.KBID, cmd.Collection)
	if err != nil {
		return err
	}
	cmd.Collection = collection
	a := versionSnapshotAdapter{indexer: idx}
	return a.WithVersion(ctx, cmd, func(locked context.Context) error {
		tx := locked.Value(versionLockKey{}).(versionLock).db
		var doc model.KBDocument
		if err := tx.Select("active_version").Where("id=? AND deleted=0", cmd.DocumentID).First(&doc).Error; err != nil {
			return err
		}
		var liveIDs []string
		if doc.ActiveVersion > 0 {
			if err := tx.Model(&model.KBDocumentChunkSnapshot{}).Where("document_id=? AND version=?", cmd.DocumentID, doc.ActiveVersion).Pluck("milvus_id", &liveIDs).Error; err != nil {
				return err
			}
		}
		ids, err := idx.DocumentVectorIDs(locked, collection, cmd.DocumentID)
		if err != nil {
			return err
		}
		garbage := interruptedVectorIDs(ids, liveIDs, doc.ActiveVersion, cmd.SnapshotVersion)
		return idx.DeleteByIDs(locked, collection, garbage)
	})
}

func interruptedVectorIDs(versions map[uint32][]string, liveIDs []string, active, interrupted uint32) []string {
	live := make(map[string]bool, len(liveIDs))
	for _, id := range liveIDs {
		live[id] = true
	}
	var garbage []string
	for version, ids := range versions {
		if version != interrupted && (version > active || active == 0) {
			continue
		}
		for _, id := range ids {
			if !live[id] {
				garbage = append(garbage, id)
			}
		}
	}
	return garbage
}

func (a versionSnapshotAdapter) WriteLegacy(ctx context.Context, cmd domain.IngestCommand, count int, write func(context.Context) error) error {
	return repository.GetDB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var doc model.KBDocument
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND kb_id=? AND deleted=0", cmd.DocumentID, cmd.KBID).First(&doc).Error; err != nil {
			return err
		}
		if doc.ActiveVersion != 0 {
			return nil
		}
		if err := write(ctx); err != nil {
			return err
		}
		return tx.Model(&doc).Updates(map[string]any{"status": model.KBDocumentStatusCompleted, "error_msg": "", "chunk_count": count}).Error
	})
}
