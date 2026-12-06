package domain

import (
	"context"
	"errors"
	"time"
)

// === 仓储端口 ===
// 以下接口由 infrastructure 层实现，包装现有 model DAO。
// application 层通过这些接口访问数据，不直接依赖 GORM。

// KnowledgeBaseRepository 知识库仓储接口。
type KnowledgeBaseRepository interface {
	// GetByID 根据 ID 获取知识库。
	GetByID(ctx context.Context, id uint64) (*KnowledgeBase, error)
	// GetByNameAndActor 在操作者作用域内按名称查找知识库（用于重名检查）。
	// tenant legacy fallback：当 tenantID > 0 时匹配 tenant_id 或 (tenant_id=0 AND user_id=?)。
	GetByNameAndActor(ctx context.Context, name string, scope ActorScope) (*KnowledgeBase, error)
	// Create 创建知识库。
	Create(ctx context.Context, kb *KnowledgeBase) error
	// ListByActor 按操作者作用域分页列出知识库。
	ListByActor(ctx context.Context, scope ActorScope, page, pageSize int) ([]*KnowledgeBase, int64, error)
	// ListByIDs 按 ID 列表批量获取知识库。
	ListByIDs(ctx context.Context, ids []uint64) ([]*KnowledgeBase, error)
	// UpdateCollection 更新知识库的 vector_collection（lazy assign 持久化）。
	UpdateCollection(ctx context.Context, id uint64, collection string) error
	// DeleteByID 删除知识库（物理删除，与现有行为一致）。
	DeleteByID(ctx context.Context, id uint64) error
	// CountActiveJobsByKB 统计知识库下的活跃任务数（用于 delete KB 前检查）。
	CountActiveJobsByKB(ctx context.Context, kbID uint64) (int64, error)
}

var ErrDocumentNotFound = errors.New("document not found")

// DocumentRepository 文档仓储接口。
type DocumentRepository interface {
	FailEnqueue(ctx context.Context, job *IngestJob, expected JobStatus, detail string) error
	StageUpload(ctx context.Context, targetID uint64, doc *Document, job *IngestJob) (UploadReservation, error)
	SetUploadState(ctx context.Context, id uint64, version uint32, status DocumentStatus, detail string) error
	// GetByID 根据 ID 获取文档（仅未软删）。
	GetByID(ctx context.Context, id uint64) (*Document, error)
	// GetByFileHash 按 KB 和文件哈希查找文档（用于上传去重）。
	GetByFileHash(ctx context.Context, kbID uint64, fileHash string) (*Document, error)
	// ListByKbID 分页列出知识库下的文档。
	ListByKbID(ctx context.Context, kbID uint64, page, pageSize int) ([]*Document, int64, error)
	// CreateInTx 在事务内创建文档。
	CreateInTx(ctx context.Context, doc *Document) error
	// UpdateStatus 更新文档状态和错误信息。
	UpdateStatus(ctx context.Context, id uint64, status DocumentStatus, errorMsg string) error
	// UpdateChunkCount 更新文档 chunk 数量。
	UpdateChunkCount(ctx context.Context, id uint64, chunkCount int) error
	// SoftDelete 软删文档。
	SoftDelete(ctx context.Context, id uint64) error
	// SoftDeleteByKBID 按 KB 批量软删文档（delete KB 时使用，设置 deleted=1, status=failed, error_msg）。
	SoftDeleteByKBID(ctx context.Context, kbID uint64) error
	// ListByKbIDForDelete 列出知识库下所有文档（含已软删），用于 delete KB 时清理源文件。
	ListByKbIDForDelete(ctx context.Context, kbID uint64) ([]*Document, error)
}

// IngestJobRepository 入库任务仓储接口。
type IngestJobRepository interface {
	// GetByID 根据 ID 获取任务。
	GetByID(ctx context.Context, id uint64) (*IngestJob, error)
	// GetLatestByDocumentID 获取文档最新任务。
	GetLatestByDocumentID(ctx context.Context, documentID uint64) (*IngestJob, error)
	// ListByKbID 分页列出知识库下的任务（可按状态过滤）。
	ListByKbID(ctx context.Context, kbID uint64, status *JobStatus, page, pageSize int) ([]*IngestJob, int64, error)
	// ListByActor 按操作者作用域分页列出任务。
	ListByActor(ctx context.Context, scope ActorScope, status *JobStatus, page, pageSize int) ([]*IngestJob, int64, error)
	// CreateInTx 在事务内创建任务。
	CreateInTx(ctx context.Context, job *IngestJob) error
	// MarkRetrying 标记任务为 retrying，仅 failed/dead 允许。
	// 返回是否转移成功和错误。
	MarkRetrying(ctx context.Context, id uint64, operatorID uint, reason string) (bool, error)
	// MarkCanceled 标记任务为 canceled。
	// 返回是否转移成功和错误。
	MarkCanceled(ctx context.Context, id uint64, operatorID uint, reason string) (bool, error)
	// UpdateStatusFrom 从指定状态更新任务状态（条件转移）。
	// 返回是否转移成功和错误。
	UpdateStatusFrom(ctx context.Context, id uint64, status JobStatus, errorMsg string, fromStatuses ...JobStatus) (bool, error)
	// UpdateFailureState 更新任务失败状态（failed/dead/retrying）。
	UpdateFailureState(ctx context.Context, id uint64, status JobStatus, errorMsg, errorCode, errorDetail string, nextRetryAt *time.Time, incrementRetry bool) error
	// ListJobIDsByKb 列出知识库下所有任务 ID（用于 delete KB 时清理操作日志）。
	ListJobIDsByKb(ctx context.Context, kbID uint64) ([]uint64, error)
	// DeleteByKBID 按 KB 删除所有任务（delete KB 事务内使用）。
	DeleteByKBID(ctx context.Context, kbID uint64) error
	// DeleteOperationLogsByJobIDs 按 job ID 列表删除任务操作日志（delete KB 事务内使用）。
	DeleteOperationLogsByJobIDs(ctx context.Context, jobIDs []uint64) error
}

// AuditEventRecorder 审计事件记录端口。
type AuditEventRecorder interface {
	// Record 记录审计事件。
	Record(ctx context.Context, event *AuditEvent) error
}

// JobOperationLogger 任务操作日志端口。
type JobOperationLogger interface {
	// Log 记录任务操作日志。
	Log(ctx context.Context, log *JobOperationLog) error
}

// TenantPermissionGrant 租户权限授予端口。
type TenantPermissionGrant interface {
	// GrantAdmin 为租户授予知识库 admin 权限。
	GrantAdmin(ctx context.Context, tenantID, kbID uint64) error
}

// === 外部服务端口 ===

// IngestPayload 入库消息载荷，与 ragqueue.KnowledgeIngestPayload 对应的 domain 镜像。
type UploadReservation struct {
	DocumentID, JobID uint64
	Version           uint32
	Updated, Reused   bool
	Status            string
}
type IngestPayload struct {
	SnapshotVersion uint32
	UserID          uint
	OperatorAdminID uint
	KBID            uint64
	DocumentID      uint64
	JobID           uint64
	FilePath        string
	FileType        string
	Collection      string
}

// IngestPublisher 入库消息发布端口。
type IngestPublisher interface {
	// Publish 发布入库消息。
	Publish(ctx context.Context, payload IngestPayload) error
}

// StoredFile 存储文件信息。
type StoredFile struct {
	StoragePath string
	ContentType string
}

// StoragePort 文件存储端口。
type StoragePort interface {
	// PutObject 上传文件，返回存储路径。
	PutObject(ctx context.Context, objectKey string, content []byte, contentType string) (StoredFile, error)
}

// MilvusPort Milvus 操作端口，封装 collection 和向量操作。
type MilvusPort interface {
	// DropCollectionIfExists 若 collection 存在则删除（用于 delete KB）。
	DropCollectionIfExists(ctx context.Context, collection string) error
	// DeleteDocumentVectors 删除指定文档的向量（用于 delete document）。
	DeleteDocumentVectors(ctx context.Context, collection string, documentID uint64) error
	// IsEnabled 判断 Milvus/RAG 是否启用。
	IsEnabled() bool
}

// TransactionManager 事务管理端口，封装 GORM 事务。
type TransactionManager interface {
	// ExecuteInTx 在事务内执行 fn，fn 返回 error 时回滚。
	ExecuteInTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// SourceFileRemover 源文件删除端口，用于 delete KB/document 时清理本地文件。
type SourceFileRemover interface {
	// Remove 删除文件，文件不存在时不报错（与 os.Remove + os.ErrNotExist 检查一致）。
	Remove(path string) error
}
