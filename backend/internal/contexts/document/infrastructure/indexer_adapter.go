package infrastructure

import (
	"context"
	"fmt"

	"interview-agents/internal/contexts/document/domain"
	"interview-agents/internal/milvus"
	"interview-agents/internal/milvus/storage"
)

// IndexerAdapter 包装现有 storage.IndexerService 的 IndexerPort 适配器。
type IndexerAdapter struct {
	manager *milvus.MilvusManager
}

// NewIndexerAdapter 创建索引器适配器
func NewIndexerAdapter(manager *milvus.MilvusManager) *IndexerAdapter {
	return &IndexerAdapter{manager: manager}
}

// Store 将切片写入默认 collection
func (a *IndexerAdapter) Store(ctx context.Context, chunks []domain.DocumentChunk) (int, error) {
	if a.manager == nil || a.manager.GetIndexerService() == nil {
		return 0, fmt.Errorf("indexer service is not initialized")
	}
	docs := chunksToSchemaDocs(chunks)
	if _, err := a.manager.GetIndexerService().Store(ctx, docs); err != nil {
		return 0, err
	}
	return len(chunks), nil
}

// StoreForCollection 将切片写入指定 collection
func (a *IndexerAdapter) StoreForCollection(ctx context.Context, collection string, chunks []domain.DocumentChunk) (int, error) {
	if a.manager == nil {
		return 0, fmt.Errorf("milvus manager is not initialized")
	}

	var indexer *storage.IndexerService
	if collection != "" {
		var err error
		indexer, err = a.manager.NewIndexerServiceForCollection(ctx, collection)
		if err != nil {
			return 0, fmt.Errorf("failed to create collection-specific indexer: %w", err)
		}
	} else {
		indexer = a.manager.GetIndexerService()
	}
	if indexer == nil {
		return 0, fmt.Errorf("indexer service is not initialized")
	}

	docs := chunksToSchemaDocs(chunks)
	if _, err := indexer.Store(ctx, docs); err != nil {
		return 0, err
	}
	return len(chunks), nil
}

func (a *IndexerAdapter) DeleteByIDs(ctx context.Context, collection string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	if a.manager == nil || a.manager.GetIndexerService() == nil {
		return fmt.Errorf("索引器未初始化")
	}
	return a.manager.GetIndexerService().DeleteByIDs(ctx, collection, ids)
}
