package benchmark

import (
	"context"
	"fmt"

	milvusRetriever "github.com/cloudwego/eino-ext/components/retriever/milvus"
	milvusClient "github.com/milvus-io/milvus-sdk-go/v2/client"
	"github.com/milvus-io/milvus-sdk-go/v2/entity"

	"interview-agents/internal/milvus/retrieval"
)

// MilvusProfileHarness Milvus 索引 profile 测试工具，封装索引创建、加载和检索器构建能力。
type MilvusProfileHarness struct {
	Client        milvusClient.Client
	Collection    string
	VectorField   string
	IndexName     string
	BaseRetriever *milvusRetriever.RetrieverConfig
}

func (h *MilvusProfileHarness) ApplyProfile(ctx context.Context, profile IndexProfile) error {
	if h.Client == nil {
		return fmt.Errorf("milvus client is nil")
	}
	if err := ValidateProfile(profile); err != nil {
		return err
	}
	index, err := buildMilvusIndex(profile)
	if err != nil {
		return err
	}
	_ = h.Client.ReleaseCollection(ctx, h.Collection)
	_ = h.Client.DropIndex(ctx, h.Collection, h.vectorField(), milvusClient.WithIndexName(h.indexName()))
	if err := h.Client.CreateIndex(ctx, h.Collection, h.vectorField(), index, false, milvusClient.WithIndexName(h.indexName())); err != nil {
		return fmt.Errorf("create index for %s: %w", profile.Name, err)
	}
	if err := h.Client.LoadCollection(ctx, h.Collection, false); err != nil {
		return fmt.Errorf("load collection after %s: %w", profile.Name, err)
	}
	return nil
}

// SearcherFactory 返回基于当前 Milvus 连接的 Searcher 工厂函数。
// 工厂函数根据 profile 构建检索参数，克隆 BaseRetriever 配置创建 RetrieverService。
func (h *MilvusProfileHarness) SearcherFactory() SearcherFactory {
	return func(profile IndexProfile) (Searcher, error) {
		if h.BaseRetriever == nil {
			return nil, fmt.Errorf("base retriever config is nil")
		}
		searchParam, err := buildSearchParam(profile)
		if err != nil {
			return nil, err
		}
		cloned := *h.BaseRetriever
		cloned.Collection = h.Collection
		cloned.Sp = searchParam
		cloned.MetricType = entity.MetricType(profile.MetricType)
		service, err := retrieval.NewRetrieverService(context.Background(), &cloned)
		if err != nil {
			return nil, err
		}
		return &denseSearcher{retriever: service, collection: h.Collection}, nil
	}
}

// denseSearcher 基于 RetrieverService 的稠密向量检索器，实现 Searcher 接口。
type denseSearcher struct {
	retriever  *retrieval.RetrieverService
	collection string
}

func (s *denseSearcher) Search(ctx context.Context, query string, topK int) ([]string, error) {
	docs, err := s.retriever.RetrieveWithOptions(ctx, query, &retrieval.RetrieveOptions{
		TopK:       topK,
		Collection: s.collection,
	})
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(docs))
	for _, doc := range docs {
		ids = append(ids, doc.ID)
	}
	return ids, nil
}

// buildMilvusIndex 根据 profile 的索引族类型构建对应的 Milvus 索引对象。
func buildMilvusIndex(profile IndexProfile) (entity.Index, error) {
	metric := entity.MetricType(profile.MetricType)
	switch profile.Family {
	case IndexFamilyHNSW:
		return entity.NewIndexHNSW(metric, profile.HNSW.M, profile.HNSW.EfConstruction)
	case IndexFamilyIVF:
		return entity.NewIndexIvfFlat(metric, profile.IVF.NList)
	default:
		return nil, fmt.Errorf("unsupported profile family %s", profile.Family)
	}
}

func buildSearchParam(profile IndexProfile) (entity.SearchParam, error) {
	switch profile.Family {
	case IndexFamilyHNSW:
		return entity.NewIndexHNSWSearchParam(profile.HNSW.EfSearch)
	case IndexFamilyIVF:
		return entity.NewIndexIvfFlatSearchParam(profile.IVF.NProbe)
	default:
		return nil, fmt.Errorf("unsupported profile family %s", profile.Family)
	}
}

// indexName 返回索引名称，未配置时返回默认值 DefaultIndexName。
func (h *MilvusProfileHarness) indexName() string {
	if h.IndexName != "" {
		return h.IndexName
	}
	return DefaultIndexName
}

// vectorField 返回向量字段名，未配置时返回默认值 DefaultVectorField。
func (h *MilvusProfileHarness) vectorField() string {
	if h.VectorField != "" {
		return h.VectorField
	}
	return DefaultVectorField
}
