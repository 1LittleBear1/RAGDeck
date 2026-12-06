package domain

import "strings"

const (
	PublicTaskStatusWorking   = "working"
	PublicTaskStatusCompleted = "completed"
	PublicTaskStatusFailed    = "failed"
	PublicTaskStatusCancelled = "cancelled"
)

// MapJobStatusToPublicTask 将入库状态转为客户端可轮询的四态，未知状态继续轮询。
func MapJobStatusToPublicTask(status JobStatus) (string, int) {
	switch status {
	case JobStatusCompleted:
		return PublicTaskStatusCompleted, 0
	case JobStatusFailed, JobStatusDead:
		return PublicTaskStatusFailed, 0
	case JobStatusCanceled:
		return PublicTaskStatusCancelled, 0
	default:
		return PublicTaskStatusWorking, 2000
	}
}

// PublicTaskErrorCode 只公开稳定的业务分类，避免回显未经约束的上游字段。
func PublicTaskErrorCode(code string) string {
	switch code {
	case "", "invalid_payload", "milvus_write_error", "parse_error", "embedding_error", "storage_error", "system_error", "unknown_error", "timeout", "enqueue_error", "canceled_by_operator", "url_fetch_failed":
		return code
	default:
		return "ingest_error"
	}
}

// SanitizePublicTaskError 仅透出已知业务文案。底层错误和操作员填写的自由文本可能包含凭据。
func SanitizePublicTaskError(errorCode, errorMsg string) string {
	msg := strings.TrimSpace(errorMsg)
	if msg == "" {
		return ""
	}
	// 已知领域错误可能附带内部原因，仅公开业务前缀。
	for _, cause := range []error{ErrInvalidImportURL, ErrSSRFBlocked, ErrURLContentTypeUnsupported, ErrURLBodyTooLarge, ErrURLContentInsufficient, ErrURLFetchRateLimited, ErrURLFetchFailed, ErrNoteTooLarge} {
		summary := cause.Error()
		if msg == summary || strings.HasPrefix(msg, summary+":") {
			runes := []rune(summary)
			return string(runes[:min(200, len(runes))])
		}
	}
	if strings.HasPrefix(strings.ToLower(msg), "unsupported file type:") {
		return "Unsupported file type"
	}
	switch strings.ToLower(msg) {
	case "unsupported file type", "document is empty", "url fetch timed out", "context deadline exceeded", "不支持的文件类型", "文档内容为空", "网页抓取超时":
		return msg
	}
	switch errorCode {
	case "parse_error":
		return "Document parsing failed"
	case "embedding_error":
		return "Document embedding failed"
	case "canceled_by_operator":
		return "Task cancelled by operator"
	default:
		return "Document ingestion failed; check error_code or admin logs for details"
	}
}
