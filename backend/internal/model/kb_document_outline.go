package model

import "time"

// KBDocumentOutlineNode 保存一个文档版本中可单独定位的章节。
type KBDocumentOutlineNode struct {
	ID               uint64     `gorm:"primaryKey;autoIncrement"`
	TenantID         uint64     `gorm:"not null;default:0"`
	KbID             uint64     `gorm:"not null;index:idx_kb_doc_ver,priority:1;index:idx_kb_ver_summary_status,priority:1"`
	DocumentID       uint64     `gorm:"not null;uniqueIndex:uk_doc_ver_node_key;index:idx_doc_ver_order;index:idx_kb_doc_ver,priority:2;index:idx_kb_ver_summary_status,priority:2"`
	Version          uint32     `gorm:"not null;uniqueIndex:uk_doc_ver_node_key;index:idx_doc_ver_order;index:idx_kb_doc_ver,priority:3;index:idx_kb_ver_summary_status,priority:3"`
	NodeKey          string     `gorm:"size:64;not null;uniqueIndex:uk_doc_ver_node_key"`
	ParentNodeKey    string     `gorm:"size:64;not null;default:''"`
	SortOrder        uint32     `gorm:"not null;index:idx_doc_ver_order"`
	Level            uint8      `gorm:"not null"`
	Title            string     `gorm:"size:512;not null"`
	SectionPath      string     `gorm:"type:text"`
	OutlineMode      string     `gorm:"size:32;not null;default:heading"`
	PageStart        int        `gorm:"type:int;not null;default:0"`
	PageEnd          int        `gorm:"type:int;not null;default:0"`
	ChunkStart       int        `gorm:"type:int;not null;default:0"`
	ChunkEnd         int        `gorm:"type:int;not null;default:0"`
	ChunkCount       int        `gorm:"type:int;not null;default:0"`
	Summary          *string    `gorm:"type:text"`
	SummaryStatus    string     `gorm:"size:16;not null;default:pending;index:idx_kb_ver_summary_status,priority:4"`
	SectionHash      string     `gorm:"size:64;not null;default:''"`
	SummaryError     string     `gorm:"size:255;not null;default:''"`
	SummaryUpdatedAt *time.Time `gorm:"precision:3"`
	CreatedAt        time.Time  `gorm:"precision:3;not null;default:CURRENT_TIMESTAMP(3)"`
}

func (KBDocumentOutlineNode) TableName() string { return "kb_document_outline_node" }

const (
	OutlineSummaryStatusPending  = "pending"
	OutlineSummaryStatusReady    = "ready"
	OutlineSummaryStatusFailed   = "failed"
	OutlineSummaryStatusSkipped  = "skipped"
	OutlineFieldSummaryStatus    = "summary_status"
	OutlineFieldSectionHash      = "section_hash"
	OutlineFieldSummaryError     = "summary_error"
	OutlineFieldSummaryUpdatedAt = "summary_updated_at"
)
