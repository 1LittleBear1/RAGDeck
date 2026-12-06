package infrastructure

import (
	"fmt"

	"interview-agents/internal/contexts/document/application"
	"interview-agents/internal/contexts/document/domain"
	"interview-agents/internal/milvus"
)

// NewIngestServiceFromGlobals 从全局单例创建 IngestDocumentService。
// 需要 milvus manager 已初始化。
func NewIngestServiceFromGlobals(ctxOptions domain.ContextOptions) (*application.IngestDocumentService, error) {
	manager, err := milvus.GetMilvusManager()
	if err != nil {
		return nil, fmt.Errorf("failed to get milvus manager: %w", err)
	}
	if manager.GetChunkingStrategy() == nil || manager.GetIndexerService() == nil {
		return nil, fmt.Errorf("milvus services are not initialized")
	}

	return application.NewIngestDocumentService(
		NewNormalizerAdapter(),
		NewChunkingAdapter(manager.GetChunkingStrategy()),
		NewIndexerAdapter(manager),
		NewCollectionResolverAdapter(),
		NewDocumentRecordAdapter(),
		NewKnowledgeBaseAdapter(),
		ctxOptions, versionSnapshotAdapter{indexer: manager.GetIndexerService()},
	), nil
}
