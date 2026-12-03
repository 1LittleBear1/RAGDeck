package model

import (
	"fmt"
	"time"

	"gorm.io/gorm"
)

// KBDocumentStatus 文档状态类型。
type KBDocumentStatus string

// 文档状态常量：pending（待处理）、processing（处理中）、completed（已完成）、failed（失败）。
const (
	KBDocumentStatusPending    KBDocumentStatus = "pending"
	KBDocumentStatusProcessing KBDocumentStatus = "processing"
	KBDocumentStatusCompleted  KBDocumentStatus = "completed"
	KBDocumentStatusFailed     KBDocumentStatus = "failed"
)

// KBDocumentDao 文档的全局 DAO 实例。
var KBDocumentDao _KBDocument

type (
	// _KBDocument 文档的 DAO 类型，封装 kb_document 表的读写。
	_KBDocument struct{}
	// KBDocument 文档模型，记录文件信息、存储路径、处理状态与切片数量，软删除通过 deleted 字段实现。
	KBDocument struct {
		ID            uint64           `json:"id" gorm:"primaryKey;autoIncrement"`
		ActiveVersion uint32           `gorm:"not null;default:0" json:"active_version"`
		LatestVersion uint32           `gorm:"not null;default:0" json:"latest_version"`
		TenantID      uint64           `json:"tenant_id" gorm:"index"`
		KbID          uint64           `json:"kb_id" gorm:"index:idx_kb_document_kb_source_hash,priority:1;index:idx_kb_document_kb_filename,priority:1;index;not null"`
		UserID        uint             `json:"user_id" gorm:"index;not null"`
		SourceType    string           `json:"source_type" gorm:"size:32;not null;default:upload"`
		SourceURL     string           `json:"source_url" gorm:"size:2048;not null;default:''"`
		SourceURLHash string           `json:"-" gorm:"type:char(64);not null;default:'';index:idx_kb_document_kb_source_hash,priority:2"`
		FileName      string           `json:"file_name" gorm:"index:idx_kb_document_kb_filename,priority:2;size:255;not null"`
		FileType      string           `json:"file_type" gorm:"size:50;not null"`
		FileSize      int64            `json:"file_size" gorm:"not null"`
		FileHash      string           `json:"file_hash" gorm:"index;size:64;not null"`
		StoragePath   string           `json:"storage_path" gorm:"size:500;not null"`
		Status        KBDocumentStatus `json:"status" gorm:"size:20;not null;default:'pending';index"`
		ChunkCount    int              `json:"chunk_count" gorm:"default:0"`
		ErrorMsg      string           `json:"error_msg" gorm:"size:500"`
		Deleted       int              `json:"deleted" gorm:"index:idx_kb_document_kb_source_hash,priority:3;index:idx_kb_document_kb_filename,priority:3;default:0;index"`
		CreatedAt     time.Time        `json:"created_at" gorm:"autoCreateTime:milli"`
		UpdatedAt     time.Time        `json:"updated_at" gorm:"autoUpdateTime:milli"`
		// 以下字段由关联查询填充，不存储在 kb_document 表中
		LastIngestJobID  *uint64 `json:"last_ingest_job_id,omitempty" gorm:"-"`
		IngestDurationMs *int64  `json:"ingest_duration_ms,omitempty" gorm:"-"`
	}
)

// TableName 指定 KBDocument 对应的数据库表名。
func (KBDocument) TableName() string {
	return "kb_document"
}

// Create 写入一条文档记录。
func (d *_KBDocument) Create(doc *KBDocument) error {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	return getDB().Create(doc).Error
}

// GetByID 按主键 ID 查询单条未删除的文档记录。
func (d *_KBDocument) GetByID(id uint64) (*KBDocument, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	var doc KBDocument
	err := getDB().Where("id = ? AND deleted = 0", id).First(&doc).Error
	if err != nil {
		return nil, err
	}
	return &doc, nil
}

// ListByKbID 按知识库 ID 分页查询未删除文档，并填充最近摄入任务信息，返回列表与总数。
func (d *_KBDocument) ListByKbID(kbID uint64, page, pageSize int) ([]*KBDocument, int64, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	var list []*KBDocument
	var total int64

	query := getDB().Model(&KBDocument{}).Where("kb_id = ? AND deleted = 0", kbID)
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	err := query.Offset((page - 1) * pageSize).
		Limit(pageSize).
		Order("created_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, 0, err
	}

	if err := enrichDocumentsWithIngestInfo(list); err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// ListByUserID 按用户 ID 分页查询未删除文档，并填充最近摄入任务信息，返回列表与总数。
func (d *_KBDocument) ListByUserID(userID uint, page, pageSize int) ([]*KBDocument, int64, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	var list []*KBDocument
	var total int64

	query := getDB().Model(&KBDocument{}).Where("user_id = ? AND deleted = 0", userID)
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	err := query.Offset((page - 1) * pageSize).
		Limit(pageSize).
		Order("created_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, 0, err
	}

	if err := enrichDocumentsWithIngestInfo(list); err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// GetByFileHash 按知识库 ID 与文件哈希查询单条未删除文档（用于去重校验）。
func (d *_KBDocument) GetByFileHash(kbID uint64, fileHash string) (*KBDocument, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	var doc KBDocument
	err := getDB().Where("kb_id = ? AND file_hash = ? AND deleted = 0", kbID, fileHash).First(&doc).Error
	if err != nil {
		return nil, err
	}
	return &doc, nil
}

// UpdateStatus 更新文档状态与错误信息，无行受影响时返回错误（文档不存在或已删除）。
func (d *_KBDocument) UpdateStatus(id uint64, status KBDocumentStatus, errorMsg string) error {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	updates := map[string]interface{}{
		"status": status,
	}
	if errorMsg != "" {
		updates["error_msg"] = errorMsg
	}
	tx := getDB().Model(&KBDocument{}).Where("id = ? AND deleted = 0", id).Updates(updates)
	if tx.Error != nil {
		return tx.Error
	}
	if tx.RowsAffected == 0 {
		return fmt.Errorf("kb_document not found or not updated: id=%d", id)
	}
	return nil
}

// UpdateChunkCount 更新指定文档的切片数量。
func (d *_KBDocument) UpdateChunkCount(id uint64, chunkCount int) error {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	return getDB().Model(&KBDocument{}).Where("id = ? AND deleted = 0", id).
		Update("chunk_count", chunkCount).Error
}

// SoftDelete 软删除指定文档（置 deleted=1）。
func (d *_KBDocument) SoftDelete(id uint64) error {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	return getDB().Model(&KBDocument{}).Where("id = ?", id).
		Update("deleted", 1).Error
}

// CountNonDeleted 统计未删除文档总数。
func (d *_KBDocument) CountNonDeleted() (int64, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	var count int64
	err := getDB().Model(&KBDocument{}).Where("deleted = 0").Count(&count).Error
	return count, err
}

// enrichDocumentsWithIngestInfo 批量查询每个文档的最新 ingest job，
// 填充 LastIngestJobID 和 IngestDurationMs（finished_at - started_at，单位毫秒）。
func enrichDocumentsWithIngestInfo(docs []*KBDocument) error {
	if len(docs) == 0 {
		return nil
	}

	ids := make([]uint64, len(docs))
	for i, doc := range docs {
		ids[i] = doc.ID
	}

	type jobRow struct {
		DocumentID uint64
		JobID      uint64
		StartedAt  *time.Time
		FinishedAt *time.Time
	}

	// 每个 document_id 取 created_at 最新的一条 job
	var rows []jobRow
	err := getDB().
		Raw(`SELECT j.document_id, j.id AS job_id, j.started_at, j.finished_at
		     FROM kb_ingest_job j
		     INNER JOIN (
		         SELECT document_id, MAX(created_at) AS max_created_at
		         FROM kb_ingest_job
		         WHERE document_id IN ?
		         GROUP BY document_id
		     ) latest ON j.document_id = latest.document_id AND j.created_at = latest.max_created_at`, ids).
		Scan(&rows).Error
	if err != nil {
		return err
	}

	jobMap := make(map[uint64]*jobRow, len(rows))
	for i := range rows {
		jobMap[rows[i].DocumentID] = &rows[i]
	}

	for _, doc := range docs {
		row, ok := jobMap[doc.ID]
		if !ok {
			continue
		}
		doc.LastIngestJobID = &row.JobID
		if row.StartedAt != nil && row.FinishedAt != nil {
			ms := row.FinishedAt.Sub(*row.StartedAt).Milliseconds()
			doc.IngestDurationMs = &ms
		}
	}
	return nil
}

// GetBySourceURLHash 在给定事务中定位同知识库内未删除的来源文档。
func (d *_KBDocument) GetBySourceURLHash(tx *gorm.DB, kbID uint64, sourceURLHash string) (*KBDocument, error) {
	var doc KBDocument
	if err := tx.Where("kb_id = ? AND source_url_hash = ? AND deleted = 0", kbID, sourceURLHash).First(&doc).Error; err != nil {
		return nil, err
	}
	return &doc, nil
}

func (d *_KBDocument) GetByFileName(tx *gorm.DB, kbID uint64, name string) (*KBDocument, error) {
	var doc KBDocument
	err := tx.Where("kb_id = ? AND file_name = ? AND deleted = 0", kbID, name).First(&doc).Error
	return &doc, err
}

// 同时校验差异基线，防止引用已被中间版本删除的向量。
func (d *_KBDocument) ActivateVersion(tx *gorm.DB, v KBDocumentVersion, base uint32, count int) (bool, error) {
	result := tx.Model(&KBDocument{}).Where("id = ? AND deleted = 0 AND active_version = ? AND active_version < ?", v.DocumentID, base, v.Version).Updates(map[string]any{
		"active_version": v.Version, "file_hash": v.FileHash, "file_size": v.FileSize, "storage_path": v.StoragePath, "file_type": v.FileType, "file_name": v.FileName, "chunk_count": count, "status": KBDocumentStatusCompleted, "error_msg": "",
	})
	return result.RowsAffected == 1, result.Error
}

// 仅首版任务可改变尚无线上内容的文档状态。
func (d *_KBDocument) UpdateStagingStatus(tx *gorm.DB, id uint64, version uint32, status KBDocumentStatus, detail string) error {
	return tx.Model(&KBDocument{}).Where("id = ? AND deleted = 0 AND latest_version = ? AND active_version = 0 AND status <> ?", id, version, KBDocumentStatusCompleted).Updates(map[string]any{
		"status":    status,
		"error_msg": detail,
	}).Error
}
