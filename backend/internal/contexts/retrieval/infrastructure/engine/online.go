package engine

import (
	retrievalapp "interview-agents/internal/contexts/retrieval/application"
	"interview-agents/internal/milvus"
)

// OnlineExecutor 检查真实检索引擎是否就绪，保留两个初始化失败的诊断原因。
func OnlineExecutor() (*retrievalapp.RetrieveExecutor, bool, string) {
	manager, err := milvus.GetMilvusManager()
	if err != nil {
		return nil, false, "milvus_not_initialized"
	}
	retriever := manager.GetRetrieverService()
	if retriever == nil {
		return nil, false, "retriever_not_initialized"
	}
	return retrievalapp.NewRetrieveExecutor(manager, retriever), manager.GetHybridRetriever() != nil, ""
}
