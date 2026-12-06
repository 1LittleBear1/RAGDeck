package model

import (
	"time"

	"gorm.io/gorm"
)

type KBDocumentVersion struct {
	ID                   uint64 `gorm:"primaryKey"`
	TenantID             uint64
	KbID                 uint64
	DocumentID           uint64 `gorm:"not null;uniqueIndex:uk_doc_version"`
	Version              uint32 `gorm:"not null;uniqueIndex:uk_doc_version"`
	JobID                uint64
	FileName             string `gorm:"size:255"`
	FileType             string `gorm:"size:50"`
	FileHash             string `gorm:"size:64"`
	FileSize             int64
	StoragePath          string `gorm:"size:500"`
	Status               string `gorm:"size:20;not null"`
	ChunkCount           int
	ReusedChunkCount     int
	AddedChunkCount      int
	DeletedChunkCount    int
	ErrorMsg             string `gorm:"type:text"`
	ActivatedAt          *time.Time
	CreatedAt, UpdatedAt time.Time
}

func (KBDocumentVersion) TableName() string { return "kb_document_version" }

type KBDocumentChunkSnapshot struct {
	ID                     uint64 `gorm:"primaryKey"`
	TenantID, KbID         uint64
	DocumentID             uint64 `gorm:"not null;uniqueIndex:uk_doc_ver_chunk_idx;index:idx_doc_ver_emb_hash;index:idx_doc_ver_milvus"`
	Version                uint32 `gorm:"not null;uniqueIndex:uk_doc_ver_chunk_idx;index:idx_doc_ver_emb_hash"`
	ChunkIndex             int    `gorm:"not null;uniqueIndex:uk_doc_ver_chunk_idx"`
	ChunkID                string `gorm:"size:255"`
	MilvusID               string `gorm:"size:255;index:idx_doc_ver_milvus"`
	ContentHash            string `gorm:"size:64"`
	EmbeddingHash          string `gorm:"size:64;index:idx_doc_ver_emb_hash"`
	ContentType            string `gorm:"size:64"`
	SectionPath            string `gorm:"type:text"`
	PageNumber, TokenCount int
	Content                string `gorm:"type:mediumtext"`
	CreatedAt              time.Time
}

func (KBDocumentChunkSnapshot) TableName() string { return "kb_document_chunk_snapshot" }
func FindDocumentVersion(tx *gorm.DB, docID uint64, version uint32) (KBDocumentVersion, error) {
	var v KBDocumentVersion
	err := tx.Where("document_id = ? AND version = ?", docID, version).First(&v).Error
	return v, err
}
func JobSourceVersion(job *KBIngestJob) (KBDocumentVersion, error) {
	return FindDocumentVersion(getDB(), job.DocumentID, job.SnapshotVersion)
}
