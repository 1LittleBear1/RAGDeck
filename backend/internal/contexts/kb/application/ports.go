package application

import (
	"context"
	"time"

	"interview-agents/internal/contexts/kb/domain"
)

// === 应用层命令和结果类型 ===
// 这些类型由 handler 构建并传递给应用服务，应用服务返回结果给 handler。
// application 层不直接处理 Hertz 请求对象。

// CreateKBCommand 创建知识库命令。
type CreateKBCommand struct {
	Name        string
	Description string
	Scope       domain.ActorScope
}

// UploadDocumentCommand 上传文档命令。
// Content 是文件内容字节，FileName 是原始文件名，FileType 是文件类型。
type UploadDocumentCommand struct {
	SourceType    string
	SourceURL     string
	SourceURLHash string

	DocumentID  uint64
	ContentType string
	KBID        uint64
	FileName    string
	FileType    string
	Content     []byte
	Hash        string
	Scope       domain.ActorScope
	Reason      string
}

// UploadDocumentResult 上传文档结果。
type UploadDocumentResult struct {
	Version    uint32
	Updated    bool
	DocumentID uint64
	JobID      uint64
	Status     string
	Reused     bool
}

// DeleteKBResult 删除知识库结果。
type DeleteKBResult struct {
	KBID             uint64
	VectorCollection string
}

// RetryJobResult 重试任务结果。
type RetryJobResult struct {
	JobID  uint64
	Status string
	Job    *domain.IngestJob
}

// CancelJobResult 取消任务结果。
type CancelJobResult struct {
	JobID  uint64
	Status string
	Job    *domain.IngestJob
}

// ListJobsQuery 列出任务查询参数。
type ListJobsQuery struct {
	Scope    domain.ActorScope
	KBID     *uint64
	Status   *domain.JobStatus
	Page     int
	PageSize int
}

// ListDocumentsQuery 列出文档查询参数。
type ListDocumentsQuery struct {
	Scope    domain.ActorScope
	KBID     uint64
	Page     int
	PageSize int
}

// FileValidationResult 文件校验结果。
type FileValidationResult struct {
	FileType string
	Hash     string
	Content  []byte
}

// FileValidator 文件校验端口，封装文件类型识别和哈希计算。
// handler 负责从 multipart 表单提取文件头，传递给校验器。
type FileValidator interface {
	// Validate 校验文件大小、类型，返回文件类型、内容和哈希。
	Validate(fileName string, fileSize int64, content []byte) (FileValidationResult, error)
}

// Pagination 分页参数。
type Pagination struct {
	Page     int
	PageSize int
}

// ApplyDefaults 应用默认分页值。
func (p *Pagination) ApplyDefaults(defaultSize int) {
	if p.Page <= 0 {
		p.Page = 1
	}
	if p.PageSize <= 0 {
		p.PageSize = defaultSize
	}
}

// Range 时间范围（用于审计等查询）。
type Range struct {
	StartTime *time.Time
	EndTime   *time.Time
}

// ctxKey 上下文键类型，用于在 context 中传递事务句柄。
type ctxKey struct{}

// WithTx 在 context 中携带事务标识，供仓储实现识别事务上下文。
// 具体事务句柄由 infrastructure 层的 TransactionManager 注入和解析。
func WithTx(ctx context.Context, txKey interface{}) context.Context {
	return context.WithValue(ctx, ctxKey{}, txKey)
}

// TxFromContext 从 context 提取事务标识。
func TxFromContext(ctx context.Context) interface{} {
	return ctx.Value(ctxKey{})
}
