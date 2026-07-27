package infrastructure

import (
	"context"
	"log"

	"interview-agents/internal/config"
	"interview-agents/internal/milvus"
)

// MilvusAdapter Milvus 操作适配器，实现 domain.MilvusPort 接口。
// 封装现有 milvus.MilvusManager 的 collection 和向量操作。
type MilvusAdapter struct{}

// NewMilvusAdapter 创建 Milvus 适配器。
func NewMilvusAdapter() *MilvusAdapter {
	return &MilvusAdapter{}
}

// DropCollectionIfExists 若 collection 存在则删除。
// 与 handler.DeleteKnowledgeBase 中的 drop collection 逻辑保持一致：
//   - 检查 RAG 是否启用。
//   - 获取 MilvusManager 和 client。
//   - 检查 collection 是否存在。
//   - 存在则删除，失败仅记录日志。
func (a *MilvusAdapter) DropCollectionIfExists(ctx context.Context, collection string) error {
	if !config.Global.RAG.Enabled {
		return nil
	}
	manager, err := milvus.GetMilvusManager()
	if err != nil {
		return err
	}
	client := manager.GetClient()
	if client == nil || collection == "" {
		return nil
	}
	exists, err := client.HasCollection(ctx, collection)
	if err != nil {
		log.Printf("[KB Delete] failed to inspect collection: collection=%s err=%v", collection, err)
		return err
	}
	if !exists {
		return nil
	}
	if err := client.DropCollection(ctx, collection); err != nil {
		log.Printf("[KB Delete] failed to drop collection: collection=%s err=%v", collection, err)
		return err
	}
	return nil
}

// DeleteDocumentVectors 删除指定文档的向量。
// 与 handler.DeleteDocument 中的向量删除逻辑保持一致。
func (a *MilvusAdapter) DeleteDocumentVectors(ctx context.Context, collection string, documentID uint64) error {
	if !config.Global.RAG.Enabled {
		return nil
	}
	manager, err := milvus.GetMilvusManager()
	if err != nil {
		return err
	}
	return manager.DeleteDocumentVectors(ctx, collection, documentID)
}

// IsEnabled 判断 Milvus/RAG 是否启用。
// 与 handler 中 config.Global.RAG.Enabled 检查保持一致。
func (a *MilvusAdapter) IsEnabled() bool {
	return config.Global.RAG.Enabled
}
