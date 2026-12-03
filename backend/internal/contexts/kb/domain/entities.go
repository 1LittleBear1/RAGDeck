package domain

import "time"

// === 知识库状态 ===

// KnowledgeBaseStatus 知识库状态，与 model.KBKnowledgeBaseStatus 保持一致。
type KnowledgeBaseStatus string

const (
	KnowledgeBaseStatusActive   KnowledgeBaseStatus = "active"
	KnowledgeBaseStatusDisabled KnowledgeBaseStatus = "disabled"
)

// === 文档状态 ===

// DocumentStatus 文档状态，与 model.KBDocumentStatus 保持一致。
type DocumentStatus string

const (
	DocumentStatusPending    DocumentStatus = "pending"
	DocumentStatusProcessing DocumentStatus = "processing"
	DocumentStatusCompleted  DocumentStatus = "completed"
	DocumentStatusFailed     DocumentStatus = "failed"
)

// === 领域实体视图 ===
// 以下类型是 model 包对应 GORM 模型的 domain 镜像。
// infrastructure 适配器负责在此视图与 model 包类型之间互转。
// domain 层不导入 model 包，保持依赖纯净。

// KnowledgeBase 知识库领域视图，字段覆盖现有 DTO 和状态机所需。
type KnowledgeBase struct {
	ID               uint64
	TenantID         uint64
	UserID           uint
	Name             string
	Description      string
	VectorCollection string
	Status           KnowledgeBaseStatus
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// Document 文档领域视图，字段覆盖现有 DTO 和状态机所需。
type Document struct {
	SourceType    string
	SourceURL     string
	SourceURLHash string

	ActiveVersion, LatestVersion uint32
	ID                           uint64
	TenantID                     uint64
	KbID                         uint64
	UserID                       uint
	FileName                     string
	FileType                     string
	FileSize                     int64
	FileHash                     string
	StoragePath                  string
	Status                       DocumentStatus
	ChunkCount                   int
	ErrorMsg                     string
	Deleted                      int
	CreatedAt                    time.Time
	UpdatedAt                    time.Time
	LastIngestJobID              *uint64
	IngestDurationMs             *int64
}

// IngestJob 入库任务领域视图，字段覆盖现有 DTO 和状态机所需。
type IngestJob struct {
	SnapshotVersion uint32
	ID              uint64
	TenantID        uint64
	KbID            uint64
	DocumentID      uint64
	UserID          uint
	Status          JobStatus
	RetryCount      int
	ErrorMsg        string
	NextRetryAt     *time.Time
	LastErrorCode   string
	LastErrorDetail string
	OperatorID      uint
	Operation       string
	OperationReason string
	OperatedAt      *time.Time
	StartedAt       *time.Time
	FinishedAt      *time.Time
	CleaningReport  *string
	QualityGrade    *string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// AuditEvent 审计事件领域视图。
type AuditEvent struct {
	ID           uint64
	AuditTraceID string
	RequestID    string
	TenantID     uint64
	OperatorID   uint
	UserID       uint
	KBID         uint64
	DocumentID   uint64
	Action       string
	ResourceType string
	ResourceID   string
	BeforeData   string
	AfterData    string
	Result       string
	Reason       string
	ActorName    string
	IP           string
	UserAgent    string
	CreatedAt    time.Time
}

// JobOperationLog 任务操作日志领域视图。
type JobOperationLog struct {
	ID              uint64
	TenantID        uint64
	JobID           uint64
	OperatorID      uint
	Operation       string
	OperationReason string
	FromStatus      string
	ToStatus        string
	CreatedAt       time.Time
}

// TenantKBPermission 租户知识库权限领域视图。
type TenantKBPermission struct {
	ID         uint64
	TenantID   uint64
	KBID       uint64
	Permission string
	CreatedAt  time.Time
}

// 租户知识库权限级别，与 model.RAGTenantKBPermission* 常量保持一致。
const (
	TenantKBPermissionRead  = "read"
	TenantKBPermissionWrite = "write"
	TenantKBPermissionAdmin = "admin"
)
