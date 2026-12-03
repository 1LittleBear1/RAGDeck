package interfaces

import "time"

// === 响应 DTO ===
// 以下 DTO 与 model 包对应 GORM 模型的 JSON 结构保持完全一致。
// handler 通过 converter 将 domain 类型转换为 DTO 后返回，确保 HTTP API 响应结构不变。

// KnowledgeBaseDTO 知识库响应 DTO，与 model.KBKnowledgeBase 的 JSON 结构一致。
type KnowledgeBaseDTO struct {
	ID               uint64 `json:"id"`
	TenantID         uint64 `json:"tenant_id"`
	UserID           uint   `json:"user_id"`
	Name             string `json:"name"`
	Description      string `json:"description"`
	VectorCollection string `json:"vector_collection"`
	Status           string `json:"status"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// KnowledgeBaseListResponse 知识库列表响应。
type KnowledgeBaseListResponse struct {
	Items    []*KnowledgeBaseDTO `json:"items"`
	Total    int64               `json:"total"`
	Page     int                 `json:"page"`
	PageSize int                 `json:"page_size"`
}

// DocumentDTO 文档响应 DTO，与 model.KBDocument 的 JSON 结构一致。
type DocumentDTO struct {
	SourceType       string    `json:"source_type"`
	SourceURL        string    `json:"source_url"`
	ID               uint64    `json:"id"`
	TenantID         uint64    `json:"tenant_id"`
	KbID             uint64    `json:"kb_id"`
	UserID           uint      `json:"user_id"`
	FileName         string    `json:"file_name"`
	FileType         string    `json:"file_type"`
	FileSize         int64     `json:"file_size"`
	FileHash         string    `json:"file_hash"`
	StoragePath      string    `json:"storage_path"`
	Status           string    `json:"status"`
	ChunkCount       int       `json:"chunk_count"`
	ErrorMsg         string    `json:"error_msg"`
	Deleted          int       `json:"deleted"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
	LastIngestJobID  *uint64   `json:"last_ingest_job_id,omitempty"`
	IngestDurationMs *int64    `json:"ingest_duration_ms,omitempty"`
}

// DocumentListResponse 文档列表响应。
type DocumentListResponse struct {
	Items    []*DocumentDTO `json:"items"`
	Total    int64          `json:"total"`
	Page     int            `json:"page"`
	PageSize int            `json:"page_size"`
}

// IngestJobDTO 入库任务响应 DTO，与 model.KBIngestJob 的 JSON 结构一致。
type IngestJobDTO struct {
	ID              uint64     `json:"id"`
	TenantID        uint64     `json:"tenant_id"`
	KbID            uint64     `json:"kb_id"`
	DocumentID      uint64     `json:"document_id"`
	UserID          uint       `json:"user_id"`
	Status          string     `json:"status"`
	RetryCount      int        `json:"retry_count"`
	ErrorMsg        string     `json:"error_msg"`
	NextRetryAt     *time.Time `json:"next_retry_at"`
	LastErrorCode   string     `json:"last_error_code"`
	LastErrorDetail string     `json:"last_error_detail"`
	OperatorID      uint       `json:"operator_id"`
	Operation       string     `json:"operation"`
	OperationReason string     `json:"operation_reason"`
	OperatedAt      *time.Time `json:"operated_at"`
	StartedAt       *time.Time `json:"started_at"`
	FinishedAt      *time.Time `json:"finished_at"`
	CleaningReport  *string    `json:"cleaning_report"`
	QualityGrade    *string    `json:"quality_grade"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// IngestJobListResponse 任务列表响应。
type IngestJobListResponse struct {
	Items    []*IngestJobDTO `json:"items"`
	Total    int64           `json:"total"`
	Page     int             `json:"page"`
	PageSize int             `json:"page_size"`
}

// UploadDocumentResponse 上传文档响应。
type UploadDocumentResponse struct {
	DocumentID uint64 `json:"document_id"`
	JobID      uint64 `json:"job_id"`
	Status     string `json:"status"`
	Reused     bool   `json:"reused,omitempty"`
}

// DeleteKBResponse 删除知识库响应。
type DeleteKBResponse struct {
	KBID             uint64 `json:"kb_id"`
	Deleted          bool   `json:"deleted"`
	VectorCollection string `json:"vector_collection"`
}
