package application

import (
	"strings"

	"interview-agents/internal/contexts/document/domain"
)

// DocumentRecord 文档记录的应用层 DTO，由 infrastructure 适配器从 model 包转换而来
type DocumentRecord struct {
	ID          uint64
	TenantID    uint64
	FileName    string
	FileType    string
	StoragePath string
}

// KnowledgeBase 知识库的应用层 DTO
type KnowledgeBase struct {
	ID               uint64
	TenantID         uint64
	VectorCollection string
}

// DocumentRecordPort 文档记录加载端口
type DocumentRecordPort interface {
	GetByID(documentID uint64) (DocumentRecord, error)
}

// KnowledgeBasePort 知识库加载端口
type KnowledgeBasePort interface {
	GetByID(kbID uint64) (KnowledgeBase, error)
}

// IngestResult 入库结果
type IngestResult struct {
	SnapshotVersion                          uint32
	ReusedChunks, AddedChunks, DeletedChunks int
	TotalChunks                              int
	Stats                                    domain.ChunkStats
}

// IngestError 入库错误，携带错误分类码供 consumer 进行重试决策
type IngestError struct {
	Code   string
	Detail string
	Cause  error
}

func (e *IngestError) Error() string {
	if e == nil {
		return ""
	}
	if e.Cause != nil {
		return e.Code + ": " + e.Detail + ": " + e.Cause.Error()
	}
	return e.Code + ": " + e.Detail
}

func (e *IngestError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// NewIngestError 创建入库错误
func NewIngestError(code, detail string, cause error) *IngestError {
	return &IngestError{Code: code, Detail: detail, Cause: cause}
}

// ClassifyError 根据错误推断错误分类码
func ClassifyError(err error) string {
	if err == nil {
		return domain.ErrorTypeUnknown
	}
	// 如果已经是 IngestError，直接返回其 Code
	if ingestErr, ok := err.(*IngestError); ok && ingestErr.Code != "" {
		return ingestErr.Code
	}
	return classifyByMessage(err.Error())
}

// IsRetryable 判断错误是否可重试
func IsRetryable(errorCode string, err error) bool {
	switch errorCode {
	case domain.ErrorTypePayload, domain.ErrorTypeParse:
		return false
	case domain.ErrorTypeEmbedding, domain.ErrorTypeMilvus, domain.ErrorTypeUnknown:
		return hasTransientSignal(err)
	default:
		return false
	}
}

// hasTransientSignal 检查错误是否包含瞬时故障信号
func hasTransientSignal(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	transientKeywords := []string{
		"timeout", "timed out", "deadline exceeded",
		"temporarily unavailable", "temporary failure",
		"connection reset", "connection refused",
		"broken pipe", "eof", "i/o timeout", "network",
	}
	for _, keyword := range transientKeywords {
		if strings.Contains(msg, keyword) {
			return true
		}
	}
	return false
}

// classifyByMessage 根据错误消息关键词分类
func classifyByMessage(msg string) string {
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "embed"),
		strings.Contains(lower, "embedding"),
		strings.Contains(lower, "vector"):
		return domain.ErrorTypeEmbedding
	case strings.Contains(lower, "milvus"),
		strings.Contains(lower, "indexer"),
		strings.Contains(lower, "store"):
		return domain.ErrorTypeMilvus
	case strings.Contains(lower, "parse"),
		strings.Contains(lower, "pdf"),
		strings.Contains(lower, "read"),
		strings.Contains(lower, "extract"),
		strings.Contains(lower, "split"):
		return domain.ErrorTypeParse
	default:
		return domain.ErrorTypeUnknown
	}
}
