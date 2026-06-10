package retrieval

import (
	"context"
	"encoding/json"
	"fmt"
	"interview-agents/pkg/cache"
	"log"
	"time"

	milvusRetriever "github.com/cloudwego/eino-ext/components/retriever/milvus"
	"github.com/cloudwego/eino/schema"
	milvusClient "github.com/milvus-io/milvus-sdk-go/v2/client"
	"github.com/milvus-io/milvus-sdk-go/v2/entity"
	"github.com/prometheus/client_golang/prometheus"
)

// CacheHit 缓存命中次数
var CacheHit = prometheus.NewCounter(
	prometheus.CounterOpts{
		Name: "rag_cache_hit_total",
		Help: "Total number of semantic cache hits",
	},
)

// CacheMiss 缓存未命中次数
var CacheMiss = prometheus.NewCounter(
	prometheus.CounterOpts{
		Name: "rag_cache_miss_total",
		Help: "Total number of semantic cache misses",
	},
)

func init() {
	prometheus.MustRegister(CacheHit, CacheMiss)
}

const DenseRetrieverVersion = "phase1-dense-v1"

// SearchMetrics carries retrieve-stage observability fields used across L4-L8.
type SearchMetrics struct {
	ExperimentID           string
	StrategyVersion        string
	IndexVersion           string
	CollectionVersion      string
	CostTraceID            string
	AuditTraceID           string
	ReleaseID              string
	EmbeddingMs            int64
	SearchMs               int64
	PostprocessMs          int64
	HitCount               int
	TruncatedCount         int
	CandidateTopK          int
	FinalTopK              int
	TokenBudget            int
	TruncateReason         string
	Strategy               string
	ReleaseStage           string
	ReleaseReason          string
	RetrieverVersion       string
	RewriteStrategy        string
	RewriteApplied         bool
	EmptyReason            string
	RerankMs               int64
	RerankModel            string
	RerankVersion          string
	RerankFallback         bool
	RerankReason           string
	DenseHits              int
	SparseHits             int
	DenseContribution      int
	SparseContribution     int
	CacheMaxSimilarity     float64 // 最接近的余弦相似度
	CacheBestMatchQuery    string  // 最接近的缓存 query 文本
	TopKPolicyVersion      string
	ScoreDistribution      string
	RerankGap              float64
	EvidenceDensity        float64
	TopKDecisionReason     string
	TokenBudgetRemain      int
	ContextTokens          int
	OriginalQuery          string
	RewriteQuery           string
	FinalQuery             string
	QueryType              string
	DenseQuery             string
	SparseQuery            string
	RouteRewriteDense      string
	RouteRewriteSparse     string
	TermDictScope          string
	TermDictVersion        string
	TermHits               []string
	ModelRewriteApplied    bool
	ModelRewriteShadow     bool
	ModelRewriteRiskLevel  string
	ModelRewriteTerms      []string
	ParentChildEnabled     bool
	ParentFillStrategy     string
	ParentFillCount        int
	ParentFillFallback     int
	ParentFillTokens       int
	EvidenceGateResult     string
	RefusalReason          string
	CitationSupportScore   float64
	CitationSupported      bool
	UnsupportedClaims      []string
	UnsupportedClaimCount  int
	CitationCheckVersion   string
	CitationCheckLatencyMs int64
	EvidenceGateError      string
	CitationCheckError     string
	ExperimentGroup        string
}

// SearchResult bundles documents with observable metrics.
type SearchResult struct {
	Documents []*schema.Document
	Metrics   SearchMetrics
	Debug     *DebugTrace
}

func SearchWithExpr(
	ctx context.Context,
	client milvusClient.Client,
	config *milvusRetriever.RetrieverConfig,
	query string,
	expr string,
	opts *RetrieveOptions,
) ([]*schema.Document, error) {
	result, err := SearchWithExprAndMetrics(ctx, client, config, query, expr, opts, nil, "")
	if err != nil {
		return nil, err
	}
	return result.Documents, nil
}

func SearchWithExprAndMetrics(
	ctx context.Context,
	client milvusClient.Client,
	config *milvusRetriever.RetrieverConfig,
	query string,
	expr string,
	opts *RetrieveOptions,
	semanticCache *cache.SemanticCache,
	kbID string,
) (*SearchResult, error) {
	embedder := config.Embedding
	if embedder == nil {
		return nil, fmt.Errorf("embedding is nil")
	}

	embedStart := time.Now()
	vectors, err := embedder.EmbedStrings(ctx, []string{query})
	embeddingMs := time.Since(embedStart).Milliseconds()
	if err != nil {
		return nil, fmt.Errorf("failed to embed query: %w", err)
	}
	if len(vectors) == 0 {
		return nil, fmt.Errorf("empty embedding result")
	}

	// ★ 语义缓存：查缓存
	var cacheMaxSim float64
	var cacheBestQuery string
	if semanticCache != nil && kbID != "" {
		cached, hit, maxSim, bestQuery, cacheErr := semanticCache.Get(ctx, kbID, vectors[0])
		cacheMaxSim = maxSim
		cacheBestQuery = bestQuery
		if cacheErr == nil && hit {
			// 命中缓存，直接返回
			var documents []*schema.Document
			if jsonErr := json.Unmarshal(cached.Results, &documents); jsonErr == nil {
				CacheHit.Inc()
				return &SearchResult{
					Documents: documents,
					Metrics: SearchMetrics{
						EmbeddingMs:         embeddingMs,
						Strategy:            "cache",
						RetrieverVersion:    DenseRetrieverVersion,
						DenseHits:           len(documents),
						DenseContribution:   len(documents),
						CacheMaxSimilarity:  maxSim,
						CacheBestMatchQuery: bestQuery,
					},
				}, nil
			}
		}
		CacheMiss.Inc()
	}

	queryVector := make([]float32, len(vectors[0]))
	for i, value := range vectors[0] {
		queryVector[i] = float32(value)
	}

	topK := 0
	if opts != nil && opts.TopK > 0 {
		topK = opts.TopK
	}
	if topK <= 0 {
		topK = config.TopK
		if topK <= 0 {
			topK = 10
		}
	}

	collectionName := config.Collection
	if opts != nil && opts.Collection != "" {
		collectionName = opts.Collection
	}

	searchParam := config.Sp
	if searchParam == nil {
		searchParam, err = entity.NewIndexAUTOINDEXSearchParam(1)
		if err != nil {
			return nil, fmt.Errorf("failed to create search param: %w", err)
		}
	}

	searchStart := time.Now()
	searchResults, err := client.Search(
		ctx,
		collectionName,
		[]string{},
		expr,
		[]string{"id", "content", "metadata"},
		[]entity.Vector{entity.FloatVector(queryVector)},
		config.VectorField,
		config.MetricType,
		topK,
		searchParam,
	)
	searchMs := time.Since(searchStart).Milliseconds()
	if err != nil {
		return nil, fmt.Errorf("failed to search: %w", err)
	}

	postprocessStart := time.Now()
	documents := make([]*schema.Document, 0)
	rawHitCount := 0
	if len(searchResults) > 0 {
		result := searchResults[0]
		contentField := result.Fields.GetColumn("content")
		metadataField := result.Fields.GetColumn("metadata")
		idField := result.IDs

		rawHitCount = idField.Len()
		for i := 0; i < rawHitCount; i++ {
			idValue, idErr := idField.GetAsString(i)
			if idErr != nil {
				continue
			}

			doc := &schema.Document{
				ID:       idValue,
				MetaData: make(map[string]interface{}),
			}

			if contentField != nil {
				if content, contentErr := contentField.GetAsString(i); contentErr == nil {
					doc.Content = content
				}
			}
			if metadataField != nil {
				if metadataRaw, metadataErr := metadataField.Get(i); metadataErr == nil {
					doc.MetaData = parseMilvusMetadata(metadataRaw)
				}
			}
			if i < len(result.Scores) {
				doc.MetaData["score"] = result.Scores[i]
			}
			doc.MetaData["retriever_version"] = DenseRetrieverVersion
			if collectionName != "" {
				doc.MetaData["collection"] = collectionName
			}
			source := ensureSourceMetadata(doc)
			source["route"] = routeDense
			source["retriever_version"] = DenseRetrieverVersion
			if collectionName != "" {
				source["collection"] = collectionName
			}
			doc.MetaData["source"] = source
			annotateParentChildSource(doc)

			documents = append(documents, doc)
		}
	}
	postprocessMs := time.Since(postprocessStart).Milliseconds()

	// ★ 语义缓存：写入缓存（异步，不阻塞返回）
	if semanticCache != nil && kbID != "" && len(documents) > 0 {
		go func() {
			if setErr := semanticCache.Set(context.Background(), kbID, query, vectors[0], documents); setErr != nil {
				log.Printf("[SemanticCache] async Set failed: %v", setErr)
			}
		}()
	}

	return &SearchResult{
		Documents: documents,
		Metrics: SearchMetrics{
			EmbeddingMs:         embeddingMs,
			SearchMs:            searchMs,
			PostprocessMs:       postprocessMs,
			HitCount:            rawHitCount,
			TruncatedCount:      rawHitCount - len(documents),
			CandidateTopK:       topK,
			FinalTopK:           len(documents),
			Strategy:            "phase1",
			RetrieverVersion:    DenseRetrieverVersion,
			DenseHits:           len(documents),
			DenseContribution:   len(documents),
			CacheMaxSimilarity:  cacheMaxSim,
			CacheBestMatchQuery: cacheBestQuery,
		},
	}, nil
}
