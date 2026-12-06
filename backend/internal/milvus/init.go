package milvus

import (
	"context"
	"fmt"
	"interview-agents/internal/contexts/retrieval/infrastructure/pageindex"
	"log"
	"sync"
	"time"

	"github.com/cloudwego/eino-ext/components/document/transformer/splitter/recursive"
	milvusIndexer "github.com/cloudwego/eino-ext/components/indexer/milvus"
	milvusRetriever "github.com/cloudwego/eino-ext/components/retriever/milvus"
	"github.com/milvus-io/milvus-sdk-go/v2/client"
	"github.com/milvus-io/milvus-sdk-go/v2/entity"

	"interview-agents/internal/config"
	"interview-agents/internal/milvus/chunking"
	"interview-agents/internal/milvus/native"
	"interview-agents/internal/milvus/retrieval"
	"interview-agents/internal/milvus/splitter"
	"interview-agents/internal/milvus/storage"
)

// MilvusManager Milvus服务管理器，负责初始化和管理所有Milvus相关服务
type MilvusManager struct {
	gateway retrieval.GatewayReranker
	// Milvus客户端
	Client client.Client
	Native *native.Client

	// 各个服务实例
	EmbeddingService *storage.EmbeddingService
	SplitterService  *splitter.DocumentSplitterService
	ChunkingStrategy chunking.Strategy
	IndexerService   *storage.IndexerService
	RetrieverService *retrieval.RetrieverService

	// 混合检索服务 (Vector + Reranker)
	HybridRetriever *retrieval.HybridRetriever

	// 配置信息
	Config *config.Config
}

// 全局单例管理器
// globalMu 保护 globalManager 的并发读写：读走 RLock（GetMilvusManager），写走 Lock（set/swap/reconfigure）
var (
	globalManager *MilvusManager
	globalMu      sync.RWMutex
)

// setGlobalManager 加写锁设置全局 manager，供测试与初始化路径使用
func setGlobalManager(m *MilvusManager) {
	globalMu.Lock()
	defer globalMu.Unlock()
	globalManager = m
}

// getGlobalManager 加读锁获取全局 manager，返回可能为 nil
func getGlobalManager() *MilvusManager {
	globalMu.RLock()
	defer globalMu.RUnlock()
	return globalManager
}

// swapGlobalManager 加写锁原子替换全局 manager，返回旧值，供并发测试验证交换语义
func swapGlobalManager(newMgr *MilvusManager) *MilvusManager {
	globalMu.Lock()
	defer globalMu.Unlock()
	old := globalManager
	globalManager = newMgr
	return old
}

// reconfigureGlobalManagerCore 重新配置全局管理器的核心逻辑，支持注入 factory 便于测试。
// 全程持有写锁：factory 执行期间也阻塞并发 Get，避免读到中间状态或关闭中的 manager。
// factory 失败时保持原 manager 不变；成功时原子替换并关闭旧 manager。
func reconfigureGlobalManagerCore(ctx context.Context, cfg *config.Config, factory func(context.Context, *config.Config) (*MilvusManager, error)) error {
	if cfg == nil {
		return fmt.Errorf("config is nil")
	}
	if factory == nil {
		return fmt.Errorf("factory is nil")
	}
	globalMu.Lock()
	defer globalMu.Unlock()
	// 全局 manager 未初始化时直接返回，不调用 factory
	if globalManager == nil {
		return nil
	}
	previous := globalManager
	newMgr, err := factory(ctx, cfg)
	if err != nil {
		// factory 失败时保持原 manager 不变
		return fmt.Errorf("reconfigure global manager failed: %w", err)
	}
	if newMgr == nil {
		return fmt.Errorf("reconfigure global manager failed: factory returned nil manager")
	}
	globalManager = newMgr
	if previous != nil {
		_ = previous.Close()
	}
	return nil
}

// InitMilvusManager 初始化Milvus管理器（从配置文件）
func InitMilvusManager(ctx context.Context, cfg *config.Config) (*MilvusManager, error) {
	return InitMilvusManagerWithGateway(ctx, cfg, nil)
}
func InitMilvusManagerWithGateway(ctx context.Context, cfg *config.Config, gateway retrieval.GatewayReranker) (*MilvusManager, error) {
	if cfg == nil {
		return nil, fmt.Errorf("config is nil")
	}
	if err := cfg.ValidateDiagnostics(); err != nil {
		return nil, err
	}
	// 展开环境变量
	cfg.ExpandEnv()
	log.Println("Initializing Milvus Manager...")
	manager := &MilvusManager{gateway: gateway,
		Config: cfg,
	}
	// 1. 初始化 Milvus 客户端
	log.Println("Connecting to Milvus...")
	// 设置连接超时 Context
	connectCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	milvusClient, err := client.NewClient(connectCtx, client.Config{
		Address:  cfg.Milvus.Address,
		Username: cfg.Milvus.Username,
		Password: cfg.Milvus.Password,
		DBName:   cfg.Milvus.DatabaseName,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to Milvus: %w", err)
	}
	manager.Client = milvusClient
	initialized := false
	defer func() {
		if !initialized {
			if err := manager.Close(); err != nil {
				log.Printf("初始化失败后释放资源: %v", err)
			}
		}
	}()
	manager.Native, err = native.Connect(connectCtx, cfg.Milvus)
	if err != nil {
		return nil, fmt.Errorf("连接原生 Milvus 客户端: %w", err)
	}
	log.Printf("Milvus connected successfully: %s", cfg.Milvus.Address)

	// 2. 初始化 Embedding 服务
	log.Println("Initializing Embedding Service...")
	embeddingService, err := storage.NewEmbeddingService(ctx, &cfg.Embedding)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize embedding service: %w", err)
	}
	if cfg.Benchmark.StubMode {
		embeddingService.UseBenchmarkQueryEmbedder(cfg.Embedding.Dimensions, time.Duration(cfg.Benchmark.EmbedMS)*time.Millisecond)
	}
	manager.EmbeddingService = embeddingService
	log.Printf("Embedding Service initialized: Model=%s", cfg.Embedding.Model)

	knowledgeCollection, resolvedDim, err := resolveKnowledgeCollection(ctx, cfg, milvusClient, embeddingService)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve knowledge collection: %w", err)
	}
	log.Printf("Milvus knowledge collection resolved: Collection=%s, Dimension=%d", knowledgeCollection, resolvedDim)

	// 3. 初始化文档分割器
	log.Println("Initializing Document Splitter...")
	splitterConfig := &recursive.Config{
		ChunkSize:   cfg.DocumentSplitter.ChunkSize,
		OverlapSize: cfg.DocumentSplitter.OverlapSize,
		Separators:  cfg.DocumentSplitter.Separators,
		KeepType:    recursive.KeepType(cfg.DocumentSplitter.KeepType),
	}
	splitterService, err := splitter.NewDocumentSplitterService(ctx, splitterConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize document splitter: %w", err)
	}
	manager.SplitterService = splitterService
	manager.SplitterService.ConfigureSemanticSplit(splitter.SemanticSplitConfig{
		Enabled:              cfg.DocumentSplitter.SemanticSecondarySplitEnabled,
		MinBlockSize:         cfg.DocumentSplitter.SemanticMinBlockSize,
		TargetChunkSize:      cfg.DocumentSplitter.SemanticTargetChunkSize,
		MaxChunkSize:         cfg.DocumentSplitter.SemanticMaxChunkSize,
		BreakpointPercentile: cfg.DocumentSplitter.SemanticBreakpointPercentile,
		MinSentencesPerChunk: cfg.DocumentSplitter.SemanticMinSentencesPerChunk,
		Embedder:             embeddingService.GetEmbedder(),
	})
	manager.SplitterService.ConfigureAgenticShadow(
		cfg.DocumentSplitter.AgenticChunkingEnabled,
		cfg.DocumentSplitter.AgenticChunkingMode,
		cfg.DocumentSplitter.AgenticChunkingMaxDocumentChars,
		cfg.DocumentSplitter.AgenticChunkingAllowedKBIDs,
	)
	manager.ChunkingStrategy = newDefaultChunkingStrategy(splitterService)
	log.Printf("Document Splitter initialized: ChunkSize=%d, OverlapSize=%d",
		cfg.DocumentSplitter.ChunkSize, cfg.DocumentSplitter.OverlapSize)

	// 4. 初始化索引器服务
	log.Println("Initializing Indexer Service...")
	indexerConfig := &milvusIndexer.IndexerConfig{
		Client:     milvusClient,
		Collection: knowledgeCollection,
		Embedding:  embeddingService.GetEmbedder(),
	}
	indexerService, err := storage.NewNativeIndexerService(ctx, manager.Native, indexerConfig, resolvedDim, &cfg.DocumentSplitter)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize indexer service: %w", err)
	}
	manager.IndexerService = indexerService
	log.Printf("Indexer Service initialized: Collection=%s, Dimension=%d",
		knowledgeCollection, resolvedDim)

	// 5. 初始化检索器服务
	log.Println("Initializing Retriever Service...")
	retrieverConfig := &milvusRetriever.RetrieverConfig{
		Client:       milvusClient,
		Collection:   knowledgeCollection,
		VectorField:  "vector",
		OutputFields: []string{"id", "content", "metadata"},
		MetricType:   entity.MetricType(cfg.Milvus.MetricType),
		TopK:         cfg.Milvus.TopK,
		Embedding:    embeddingService.GetQueryEmbedder(),
	}
	retrieverService, err := retrieval.NewNativeRetrieverService(retrieverConfig, manager.Native)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize retriever service: %w", err)
	}
	manager.RetrieverService = retrieverService
	log.Printf("Retriever Service initialized: TopK=%d, MetricType=%s",
		cfg.Milvus.TopK, cfg.Milvus.MetricType)

	// 6. 初始化混合检索服务
	log.Println("Initializing Hybrid Retriever Service...")
	// 如果配置文件中没有专门的 Rerank 配置，使用默认值
	// 后续可以在 config.Config 中添加 Rerank 配置字段
	candidateTopK := cfg.Milvus.TopK * 2
	if cfg.RAG.Phase2.CandidateTopK > 0 {
		candidateTopK = cfg.RAG.Phase2.CandidateTopK
	}
	sparseTimeout := cfg.Milvus.SearchTimeout
	if sparseTimeout <= 0 {
		sparseTimeout = 30 * time.Second
	}
	hybridConfig := &retrieval.HybridRetrieverConfig{
		CandidateTopK:   candidateTopK,
		SparseTimeoutMS: int(sparseTimeout.Milliseconds()),
		FusionStrategy:  cfg.RAG.Phase2.FusionStrategy,
		RRFK:            cfg.RAG.Phase2.RRFK,
		RRFDenseWeight:  cfg.RAG.Phase2.RRFDenseWeight,
		RRFSparseWeight: cfg.RAG.Phase2.RRFSparseWeight,
		DenseWeight:     cfg.RAG.Phase2.HybridDenseWeight,
		SparseWeight:    cfg.RAG.Phase2.HybridSparseWeight,
		SparseConfig: &retrieval.SparseRetrieverConfig{
			DefaultTopK: candidateTopK,
			Native:      manager.Native, BM25: cfg.Milvus.BM25,
		},
		DynamicTopK: retrieval.DynamicTopKConfig{
			Enabled:              cfg.RAG.FeatureFlags.EnableDynamicTopK,
			MinTopK:              cfg.RAG.Phase2.MinTopK,
			MaxTopK:              cfg.RAG.Phase2.MaxTopK,
			TokenBudget:          cfg.RAG.Phase2.TokenBudget,
			MinAnswerChunks:      cfg.RAG.Phase2.MinAnswerChunks,
			StrategicEnabled:     cfg.RAG.FeatureFlags.EnableStrategicTopK,
			StrategicMinTopK:     cfg.RAG.Phase3.StrategicTopKMinK,
			StrategicMaxTopK:     cfg.RAG.Phase3.StrategicTopKMaxK,
			StrategicBudgetRatio: cfg.RAG.Phase3.StrategicTopKBudgetRatio,
		},
		ParentChild: retrieval.ParentChildConfig{
			Enabled:      cfg.RAG.FeatureFlags.EnableParentChildRetrieval,
			FillStrategy: cfg.RAG.Phase3.ParentChildFillStrategy,
			WindowSize:   cfg.RAG.Phase3.ParentChildWindowSize,
			MaxTokens:    cfg.RAG.Phase3.ParentChildMaxTokens,
		},
		EvidenceGate: retrieval.EvidenceGateConfig{
			Enabled:             cfg.RAG.FeatureFlags.EnableEvidenceRefusal,
			MinRerankScore:      cfg.RAG.Phase3.EvidenceMinRerankScore,
			MinEvidenceDensity:  cfg.RAG.Phase3.EvidenceMinDensity,
			MinCitationCoverage: cfg.RAG.Phase3.EvidenceMinCitationCoverage,
		},
		CitationCheck: retrieval.CitationConsistencyConfig{
			Enabled:   cfg.RAG.FeatureFlags.EnableCitationConsistency,
			Threshold: cfg.RAG.Phase3.CitationCheckThreshold,
			Version:   cfg.RAG.Phase3.CitationCheckVersion,
		},
	}
	fallbackReranker := retrieval.NewJaccardReranker(&retrieval.JaccardRerankerConfig{
		TopK:      candidateTopK,
		ModelName: retrieval.DefaultRerankModelJaccardV1,
		Version:   retrieval.DefaultRerankVersion,
	})
	if cfg.Benchmark.StubMode {
		hybridConfig.RerankerImpl = retrieval.BenchmarkReranker(time.Duration(cfg.Benchmark.RerankMS) * time.Millisecond)
	} else if cfg.RAG.FeatureFlags.EnableAdvancedRerank && gateway != nil {
		hybridConfig.RerankerImpl = retrieval.NewGatewayReranker(gateway, candidateTopK)
	} else if cfg.RAG.FeatureFlags.EnableAdvancedRerank {
		timeout := time.Duration(cfg.RAG.Phase2.RerankTimeoutMS) * time.Millisecond
		primary, err := retrieval.NewOnlineReranker(
			cfg.RAG.Phase2.RerankAPIURL,
			cfg.RAG.Phase2.RerankAPIKey,
			cfg.RAG.Phase2.RerankModel,
			candidateTopK,
			timeout,
		)
		if err != nil {
			log.Printf("Failed to initialize online reranker: %v, will use Jaccard instead", err)
			hybridConfig.RerankerImpl = fallbackReranker
		} else {
			hybridConfig.RerankerImpl = primary
		}
	} else {
		hybridConfig.RerankerImpl = fallbackReranker
	}
	if cfg.RAG.FeatureFlags.EnableQueryRewrite {
		hybridConfig.QueryRewriter = retrieval.NewControlledQueryRewriter(&retrieval.QueryRewriterConfig{
			MaxExpansions:              cfg.RAG.Phase2.RewriteMaxExpansions,
			EnableDomainTerms:          cfg.RAG.FeatureFlags.EnableDomainTerms,
			EnableRouteSpecificRewrite: cfg.RAG.FeatureFlags.EnableRouteSpecificRewrite,
			EnableModelAssistedRewrite: cfg.RAG.FeatureFlags.EnableModelAssistedRewrite,
			DomainTermTimeout:          time.Duration(cfg.RAG.Phase3.DomainTermTimeoutMS) * time.Millisecond,
			ModelRewriteTimeout:        time.Duration(cfg.RAG.Phase3.ModelRewriteTimeoutMS) * time.Millisecond,
			ModelRewriteShadowRatio:    cfg.RAG.Phase3.ModelRewriteShadowRatio,
		})
	}
	hybridConfig.PageIndex = cfg.RAG.PageIndex
	hybridConfig.TreeNavigator = pageindex.New(cfg)
	hybridRetriever, err := retrieval.NewHybridRetriever(retrieverService, hybridConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize hybrid retriever: %w", err)
	}
	manager.HybridRetriever = hybridRetriever
	log.Println("Hybrid Retriever Service initialized")

	// 保存到全局变量
	globalManager = manager

	log.Println("Milvus Manager initialized successfully!")
	initialized = true
	return manager, nil
}

// GetMilvusManager 获取全局Milvus管理器实例
// 加读锁保证并发安全：与 setGlobalManager/swapGlobalManager/reconfigure 互斥
func GetMilvusManager() (*MilvusManager, error) {
	globalMu.RLock()
	defer globalMu.RUnlock()
	if globalManager == nil {
		return nil, fmt.Errorf("milvus manager.go not initialized, call InitMilvusManager first")
	}
	return globalManager, nil
}

// ReconfigureGlobalManager 重新配置全局管理器（策略回滚场景）。
// 全程持有写锁：InitMilvusManager 执行期间阻塞并发 Get，避免读到中间状态。
// 失败时保持原 manager 不变；成功时替换并关闭旧 manager。
func ReconfigureGlobalManager(ctx context.Context, cfg *config.Config) error {
	if cfg == nil {
		return fmt.Errorf("config is nil")
	}
	globalMu.Lock()
	defer globalMu.Unlock()
	if globalManager == nil {
		return nil
	}
	previous := globalManager
	manager, err := InitMilvusManagerWithGateway(ctx, cfg, previous.gateway)
	if err != nil {
		// InitMilvusManager 失败时 globalManager 未被修改，显式恢复以防万一
		globalManager = previous
		return err
	}
	if previous != nil {
		_ = previous.Close()
	}
	globalManager = manager
	return nil
}

// Close 关闭所有服务和连接
func (m *MilvusManager) Close() error {
	log.Println("Closing Milvus Manager...")
	var errs []error
	// 关闭 Embedding 服务
	if m.EmbeddingService != nil {
		if err := m.EmbeddingService.Close(); err != nil {
			errs = append(errs, fmt.Errorf("failed to close embedding service: %w", err))
		}
	}
	if m.Native != nil {
		if err := m.Native.Close(context.Background()); err != nil {
			errs = append(errs, err)
		}
	}
	// 关闭 Milvus 客户端
	if m.Client != nil {
		if err := m.Client.Close(); err != nil {
			errs = append(errs, fmt.Errorf("failed to close milvus client: %w", err))
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("errors during closing: %v", errs)
	}

	log.Println("Milvus Manager closed successfully")
	return nil
}

// GetEmbeddingService 获取Embedding服务
func (m *MilvusManager) GetEmbeddingService() *storage.EmbeddingService {
	return m.EmbeddingService
}

// GetSplitterService 获取文档分割器服务
func (m *MilvusManager) GetSplitterService() *splitter.DocumentSplitterService {
	return m.SplitterService
}

// GetChunkingStrategy 获取文档切块策略。
func (m *MilvusManager) GetChunkingStrategy() chunking.Strategy {
	return m.ChunkingStrategy
}

func newDefaultChunkingStrategy(splitterService *splitter.DocumentSplitterService) chunking.Strategy {
	markdownStrategy := chunking.NewMarkdownStrategy(splitterService)
	structureStrategy := chunking.NewStructureAwareStrategy(markdownStrategy)
	ocrStrategy := chunking.NewOCRAwareStrategy(structureStrategy, 0)
	tableStrategy := chunking.NewTableAwareStrategy(structureStrategy)

	return chunking.NewStrategyRouter(markdownStrategy, []chunking.RoutedStrategy{
		{
			Name:     chunking.StrategyTableAware,
			Match:    chunking.MatchHasTables,
			Strategy: tableStrategy,
		},
		{
			Name:     chunking.StrategyOCRAware,
			Match:    chunking.MatchOCRAware,
			Strategy: ocrStrategy,
		},
		{
			Name:     chunking.StrategyStructureAware,
			Match:    chunking.MatchHasStructure,
			Strategy: structureStrategy,
		},
	})
}

// GetIndexerService 获取索引器服务
func (m *MilvusManager) GetIndexerService() *storage.IndexerService {
	return m.IndexerService
}

// GetRetrieverService 获取检索器服务
func (m *MilvusManager) GetRetrieverService() *retrieval.RetrieverService {
	return m.RetrieverService
}

// GetHybridRetriever 获取混合检索器服务
func (m *MilvusManager) GetHybridRetriever() *retrieval.HybridRetriever {
	return m.HybridRetriever
}

// GetClient 获取Milvus客户端
func (m *MilvusManager) GetClient() client.Client {
	return m.Client
}

// HealthCheck 健康检查
func (m *MilvusManager) HealthCheck(ctx context.Context) error {
	if m.Client == nil {
		return fmt.Errorf("milvus client is nil")
	}
	// 创建一个带超时的上下文
	checkCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	// 检查连接是否正常（可以通过列出集合来验证）
	collections, err := m.Client.ListCollections(checkCtx)
	if err != nil {
		return fmt.Errorf("milvus health check failed: %w", err)
	}
	log.Printf("Milvus health check passed, collections count: %d", len(collections))
	return nil
}

func (m *MilvusManager) DeleteDocumentVectors(ctx context.Context, collection string, documentID uint64) error {
	if m.IndexerService == nil {
		return fmt.Errorf("indexer service is nil")
	}
	expr := fmt.Sprintf("metadata[\"document_id\"] == %d", documentID)
	return m.IndexerService.DeleteByExpr(ctx, collection, expr)
}
