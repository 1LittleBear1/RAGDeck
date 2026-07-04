package infrastructure

import (
	"strings"

	"interview-agents/internal/contexts/document/application"
	"interview-agents/internal/milvus"
	"interview-agents/internal/model"
)

// DocumentRecordAdapter 包装 model.KBDocumentDao 的 DocumentRecordPort 适配器
type DocumentRecordAdapter struct{}

// NewDocumentRecordAdapter 创建文档记录适配器
func NewDocumentRecordAdapter() *DocumentRecordAdapter {
	return &DocumentRecordAdapter{}
}

// GetByID 加载文档记录
func (a *DocumentRecordAdapter) GetByID(documentID uint64) (application.DocumentRecord, error) {
	doc, err := model.KBDocumentDao.GetByID(documentID)
	if err != nil {
		return application.DocumentRecord{}, err
	}
	return application.DocumentRecord{
		ID:          doc.ID,
		TenantID:    doc.TenantID,
		FileName:    doc.FileName,
		FileType:    doc.FileType,
		StoragePath: doc.StoragePath,
	}, nil
}

// KnowledgeBaseAdapter 包装 model.KBKnowledgeBaseDao 的 KnowledgeBasePort 适配器
type KnowledgeBaseAdapter struct{}

// NewKnowledgeBaseAdapter 创建知识库适配器
func NewKnowledgeBaseAdapter() *KnowledgeBaseAdapter {
	return &KnowledgeBaseAdapter{}
}

// GetByID 加载知识库信息
func (a *KnowledgeBaseAdapter) GetByID(kbID uint64) (application.KnowledgeBase, error) {
	kb, err := model.KBKnowledgeBaseDao.GetByID(kbID)
	if err != nil {
		return application.KnowledgeBase{}, err
	}
	return application.KnowledgeBase{
		ID:               kb.ID,
		TenantID:         kb.TenantID,
		VectorCollection: kb.VectorCollection,
	}, nil
}

// CollectionResolverAdapter 包装 collection 解析逻辑的 CollectionResolverPort 适配器
type CollectionResolverAdapter struct{}

// NewCollectionResolverAdapter 创建 collection 解析适配器
func NewCollectionResolverAdapter() *CollectionResolverAdapter {
	return &CollectionResolverAdapter{}
}

// Resolve 解析知识库对应的 collection 名称
func (a *CollectionResolverAdapter) Resolve(kbID uint64, preferred string) (string, error) {
	collection := strings.TrimSpace(preferred)
	if collection != "" {
		return collection, nil
	}

	kb, err := model.KBKnowledgeBaseDao.GetByID(kbID)
	if err != nil {
		return "", err
	}

	collection = strings.TrimSpace(kb.VectorCollection)
	if collection != "" {
		return collection, nil
	}

	collection = milvus.DefaultKnowledgeBaseCollectionName(kbID)
	if err := model.KBKnowledgeBaseDao.UpdateByID(kbID, map[string]interface{}{
		"vector_collection": collection,
	}); err != nil {
		return "", err
	}
	return collection, nil
}
