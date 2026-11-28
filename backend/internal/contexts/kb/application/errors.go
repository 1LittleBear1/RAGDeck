package application

import (
	"errors"
	"interview-agents/internal/contexts/kb/domain"
)

// 应用层错误定义。
// 与 handler 中使用的 myerrors.NewNotFoundError 等保持语义一致，
// 但 application 层不依赖 myerrors 包，由 handler 负责将应用错误转为 HTTP 响应。

var (
	// ErrKBNameAlreadyExists 知识库名称已存在。
	ErrKBNameAlreadyExists = errors.New("knowledge base name already exists")
	// ErrKBNotFound 知识库不存在或不可访问。
	ErrKBNotFound = errors.New("knowledge base not found")
	// ErrKBHasActiveJobs 知识库有活跃任务，无法删除。
	ErrKBHasActiveJobs = errors.New("knowledge base has active ingest jobs, cancel or wait for them first")
	// ErrDocumentNotFound 文档不存在或不可访问。
	ErrDocumentNotFound = domain.ErrDocumentNotFound
	// ErrJobNotFound 任务不存在或不可访问。
	ErrJobNotFound = errors.New("job not found")
	// ErrJobRetryNotAllowed 仅 failed/dead 任务允许手动重试。
	ErrJobRetryNotAllowed = errors.New("manual retry only allowed for failed/dead jobs")
	// ErrJobCancelNotAllowed completed/canceled 任务不允许取消。
	ErrJobCancelNotAllowed = errors.New("job cannot be canceled in current status")
	// ErrJobTransitionInvalid 任务状态转移非法。
	ErrJobTransitionInvalid = errors.New("job status transition is invalid")
	// ErrPublishIngestFailed 发布入库消息失败。
	ErrPublishIngestFailed = errors.New("failed to enqueue ingest task")
)
