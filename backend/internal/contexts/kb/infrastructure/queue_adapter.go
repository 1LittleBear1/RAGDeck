package infrastructure

import (
	"context"

	"interview-agents/internal/contexts/kb/domain"
	"interview-agents/internal/ragqueue"
)

// IngestPublisherAdapter 入库消息发布适配器，实现 domain.IngestPublisher 接口。
// 封装现有 ragqueue.PublishKnowledgeIngest。
type IngestPublisherAdapter struct{}

// NewIngestPublisherAdapter 创建入库消息发布适配器。
func NewIngestPublisherAdapter() *IngestPublisherAdapter {
	return &IngestPublisherAdapter{}
}

// Publish 发布入库消息。
// 与 handler.UploadDocument 和 RetryJob 中的 ragqueue.PublishKnowledgeIngest 调用保持一致。
func (a *IngestPublisherAdapter) Publish(ctx context.Context, payload domain.IngestPayload) error {
	return ragqueue.PublishKnowledgeIngest(ctx, ragqueue.KnowledgeIngestPayload{
		SnapshotVersion: payload.SnapshotVersion,
		UserID:          payload.UserID,
		OperatorAdminID: payload.OperatorAdminID,
		KBID:            payload.KBID,
		DocumentID:      payload.DocumentID,
		JobID:           payload.JobID,
		FilePath:        payload.FilePath,
		FileType:        payload.FileType,
		Collection:      payload.Collection,
	})
}
