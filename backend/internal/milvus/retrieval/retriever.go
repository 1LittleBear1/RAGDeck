package retrieval

import (
	"context"
	"fmt"
	"interview-agents/internal/milvus/native"

	"github.com/cloudwego/eino-ext/components/retriever/milvus"
	"github.com/cloudwego/eino/schema"
	milvusClient "github.com/milvus-io/milvus-sdk-go/v2/client"
	"github.com/milvus-io/milvus-sdk-go/v2/entity"
)

// DenseExecutor 使用已经编译的过滤表达式和查询向量检索。
type DenseExecutor interface {
	Dense(context.Context, string, []float32, string, int) ([]native.Hit, error)
}

// NewNativeRetrieverService 使用现代 SDK 执行向量检索。
func NewNativeRetrieverService(cfg *milvus.RetrieverConfig, executor DenseExecutor) (*RetrieverService, error) {
	if cfg == nil || cfg.Embedding == nil || executor == nil || cfg.Collection == "" {
		return nil, fmt.Errorf("原生检索器配置不完整")
	}
	return &RetrieverService{config: cfg, client: cfg.Client, native: executor}, nil
}

// RetrieverService 管理检索配置、嵌入和向量查询。
type RetrieverService struct {
	native    DenseExecutor
	retriever *milvus.Retriever
	config    *milvus.RetrieverConfig
	client    milvusClient.Client
}

// NewRetrieverService 创建 RetrieverService 实例，注入 Milvus 检索配置。
// 入参 config 必须包含 Client、Collection、Embedding 等必填字段，否则返回错误。
// 若未指定 VectorField、OutputFields、TopK、Sp 等可选字段，将使用默认值。
// 返回初始化完成的 RetrieverService 或配置/创建过程中的错误。
func NewRetrieverService(ctx context.Context, config *milvus.RetrieverConfig) (*RetrieverService, error) {
	if config == nil {
		return nil, fmt.Errorf("config is nil")
	}
	if config.Client == nil {
		return nil, fmt.Errorf("milvus client is nil")
	}
	if config.Collection == "" {
		return nil, fmt.Errorf("collection name is empty")
	}
	if config.Embedding == nil {
		return nil, fmt.Errorf("embedding is nil")
	}
	if config.VectorField == "" {
		config.VectorField = "vector"
	}
	if len(config.OutputFields) == 0 {
		config.OutputFields = []string{"id", "content", "metadata"}
	}
	if config.TopK <= 0 {
		config.TopK = 10
	}

	retrieverConfig := &milvus.RetrieverConfig{
		Client:            config.Client,
		Collection:        config.Collection,
		Partition:         config.Partition,
		VectorField:       config.VectorField,
		OutputFields:      config.OutputFields,
		DocumentConverter: config.DocumentConverter,
		VectorConverter:   FloatVectorConverter,
		MetricType:        config.MetricType,
		TopK:              config.TopK,
		Embedding:         config.Embedding,
	}
	if config.Sp == nil {
		searchParam, err := entity.NewIndexAUTOINDEXSearchParam(1)
		if err != nil {
			return nil, fmt.Errorf("failed to create search param: %w", err)
		}
		retrieverConfig.Sp = searchParam
	} else {
		retrieverConfig.Sp = config.Sp
	}
	if config.ScoreThreshold > 0 {
		retrieverConfig.ScoreThreshold = config.ScoreThreshold
	}

	retriever, err := milvus.NewRetriever(ctx, retrieverConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create milvus retriever: %w", err)
	}

	return &RetrieverService{
		retriever: retriever,
		config:    config,
		client:    config.Client,
	}, nil
}

// Retrieve 执行向量相似度检索，使用默认配置返回文档列表。
// 入参 query 为检索文本，返回匹配的文档列表或错误。
func (s *RetrieverService) Retrieve(ctx context.Context, query string) ([]*schema.Document, error) {
	result, err := s.RetrieveWithOptionsAndMetrics(ctx, query, nil)
	if err != nil {
		return nil, err
	}
	return result.Documents, nil
}

// RetrieveWithOptions 执行带自定义选项的向量检索，支持 TopK、过滤表达式、知识库范围等参数。
// 入参 opts 为 nil 时使用默认配置，返回匹配的文档列表或错误。
func (s *RetrieverService) RetrieveWithOptions(ctx context.Context, query string, opts *RetrieveOptions) ([]*schema.Document, error) {
	result, err := s.RetrieveWithOptionsAndMetrics(ctx, query, opts)
	if err != nil {
		return nil, err
	}
	return result.Documents, nil
}

// RetrieveWithOptionsAndMetrics 执行带自定义选项的向量检索，返回完整检索结果（含文档和性能指标）。
// 入参 query 为空时返回错误，opts 为 nil 时使用默认 TopK 和 Collection。
// 返回 SearchResult 包含文档列表和 SearchMetrics，或检索过程中的错误。
func (s *RetrieverService) RetrieveWithOptionsAndMetrics(ctx context.Context, query string, opts *RetrieveOptions) (*SearchResult, error) {
	if query == "" {
		return nil, fmt.Errorf("query is empty")
	}

	if opts == nil {
		opts = &RetrieveOptions{
			TopK:       s.config.TopK,
			Collection: s.config.Collection,
		}
	}
	if opts.TopK <= 0 {
		opts.TopK = s.config.TopK
	}
	if opts.Collection == "" {
		opts.Collection = s.config.Collection
	}

	expr := BuildFilterExpr(opts)
	return searchWithExecutor(ctx, s.native, s.client, s.config, query, expr, opts)
}

// RetrieveWithDatabaseAndCollection 在指定数据库和集合上执行向量检索。
// 入参 database 为目标数据库名（当前未使用），collection 为目标集合名（必填）。
// opts 中的过滤条件和知识库范围会被继承到实际检索参数中，返回匹配的文档列表或错误。
func (s *RetrieverService) RetrieveWithDatabaseAndCollection(
	ctx context.Context,
	query string,
	database string,
	collection string,
	opts *RetrieveOptions,
) ([]*schema.Document, error) {
	if query == "" {
		return nil, fmt.Errorf("query is empty")
	}
	if collection == "" {
		return nil, fmt.Errorf("collection name is empty")
	}

	retrieveOpts := &RetrieveOptions{
		Collection: collection,
	}
	if opts != nil {
		retrieveOpts.Language = opts.Language
		retrieveOpts.Category = opts.Category
		retrieveOpts.Expr = opts.Expr
		retrieveOpts.MetadataFilterExpr = opts.MetadataFilterExpr
		retrieveOpts.TenantID = opts.TenantID
		retrieveOpts.AllowedKBIDs = append([]uint64(nil), opts.AllowedKBIDs...)
		retrieveOpts.TopK = opts.TopK
		retrieveOpts.KBScope = opts.KBScope
		retrieveOpts.ActiveGlobalKBID = opts.ActiveGlobalKBID
		if opts.Collection != "" {
			retrieveOpts.Collection = opts.Collection
		}
	}

	result, err := searchWithExecutor(ctx, s.native, s.client, s.config, query, BuildFilterExpr(retrieveOpts), retrieveOpts)
	if err != nil {
		return nil, err
	}
	return result.Documents, nil
}

// GetConfig 返回当前 RetrieverService 使用的 Milvus 检索配置。
func (s *RetrieverService) GetConfig() *milvus.RetrieverConfig {
	return s.config
}

// RetrieveKnowledge 在全局知识库范围内执行向量检索，返回文档列表。
// 入参 activeGlobalKBID 为当前激活的全局知识库 ID（必填），topK 限制返回数量（1~20）。
// 入参 collection 为空时使用默认集合名，返回匹配的文档列表或错误。
func (s *RetrieverService) RetrieveKnowledge(ctx context.Context, query string, activeGlobalKBID uint64, topK int, collection string) ([]*schema.Document, error) {
	result, err := s.RetrieveKnowledgeWithMetrics(ctx, query, activeGlobalKBID, topK, collection)
	if err != nil {
		return nil, err
	}
	return result.Documents, nil
}

// RetrieveKnowledgeWithMetrics 在全局知识库范围内执行向量检索，返回包含文档和性能指标的完整结果。
// 入参 activeGlobalKBID 为必填项，topK 自动钳制到 [1, 20] 范围。
// 返回 SearchResult 或 query 为空、activeGlobalKBID 为 0 时的错误。
func (s *RetrieverService) RetrieveKnowledgeWithMetrics(ctx context.Context, query string, activeGlobalKBID uint64, topK int, collection string) (*SearchResult, error) {
	if query == "" {
		return nil, fmt.Errorf("query is empty")
	}
	if activeGlobalKBID == 0 {
		return nil, fmt.Errorf("active_global_kb_id is required for knowledge retrieval")
	}
	if topK <= 0 {
		topK = 5
	}
	if topK > 20 {
		topK = 20
	}
	if collection == "" {
		collection = s.config.Collection
	}
	opts := &RetrieveOptions{
		KBScope:          "global",
		ActiveGlobalKBID: activeGlobalKBID,
		TopK:             topK,
		Collection:       collection,
	}
	return searchWithExecutor(ctx, s.native, s.client, s.config, query, BuildFilterExpr(opts), opts)
}
