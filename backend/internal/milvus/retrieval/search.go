package retrieval

import (
	"context"
	"fmt"
	"interview-agents/internal/contexts/retrieval/domain"
	"time"

	milvusRetriever "github.com/cloudwego/eino-ext/components/retriever/milvus"
	"github.com/cloudwego/eino/schema"
	milvusClient "github.com/milvus-io/milvus-sdk-go/v2/client"
	"github.com/milvus-io/milvus-sdk-go/v2/entity"

	"interview-agents/internal/milvus/storage"
)

const DenseRetrieverVersion = "phase1-dense-v1"

// SearchMetrics carries retrieve-stage observability fields used across L4-L8.
type SearchMetrics struct {
	domain.AgenticMetrics
	RetrievalMode string `json:"retrieval_mode,omitempty"`
	domain.TreeNavMetrics
	SparseMs                       int64
	StrategyProfile                string
	StrategyProfileSource          string
	MetadataFilterDigest           string
	MetadataFilterFields           []string
	EffectiveDenseWeight           float64
	EffectiveSparseWeight          float64
	MetadataFilterApplied          bool
	ExperimentID                   string
	StrategyVersion                string
	FusionStrategy                 string
	RRFK                           int
	IndexVersion                   string
	CollectionVersion              string
	CostTraceID                    string
	AuditTraceID                   string
	ReleaseID                      string
	EmbeddingMs                    int64
	SearchMs                       int64
	PostprocessMs                  int64
	HitCount                       int
	TruncatedCount                 int
	CandidateTopK                  int
	FinalTopK                      int
	TokenBudget                    int
	TruncateReason                 string
	Strategy                       string
	ReleaseStage                   string
	ReleaseReason                  string
	RetrieverVersion               string
	RewriteStrategy                string
	RewriteApplied                 bool
	EmptyReason                    string
	RerankMs                       int64
	RerankModel                    string
	RerankVersion                  string
	RerankFallback                 bool
	RerankReason                   string
	DenseHits                      int
	SparseHits                     int
	DenseParticipation             int
	SparseParticipation            int
	PrimaryDenseCount              int
	PrimarySparseCount             int
	DualRouteFinalCount            int
	DenseContribution              int
	SparseContribution             int
	SparseTerms                    []string
	SparseEngine                   string `json:"sparse_engine,omitempty"`
	SparseNativeBM25Used           bool   `json:"sparse_native_bm25_used"`
	SparseAnalyzer                 string `json:"sparse_analyzer,omitempty"`
	SparseFallbackReason           string
	TermSources                    map[string]string
	DroppedTerms                   map[string]string
	SparseCandidateBefore          int
	SparseCandidateAfter           int
	TopKPolicyVersion              string
	ScoreDistribution              string
	RerankGap                      float64
	EvidenceDensity                float64
	TopKDecisionReason             string
	TokenBudgetRemain              int
	ContextTokens                  int
	OriginalQuery                  string
	RewriteQuery                   string
	FinalQuery                     string
	QueryType                      string
	DenseQuery                     string
	SparseQuery                    string
	RouteRewriteDense              string
	RouteRewriteSparse             string
	TermDictScope                  string
	TermDictVersion                string
	TermHits                       []string
	ModelRewriteApplied            bool
	ModelRewriteShadow             bool
	ModelRewriteRiskLevel          string
	ModelRewriteTerms              []string
	ParentChildEnabled             bool
	ParentFillStrategy             string
	ParentFillCount                int
	ParentFillFallback             int
	ParentFillTokens               int
	ParentFillReason               string
	EvidenceGateResult             string
	RefusalReason                  string
	CitationSupportScore           float64
	CitationSupported              bool
	UnsupportedClaims              []string
	UnsupportedClaimCount          int
	CitationCheckVersion           string
	CitationCheckLatencyMs         int64
	EvidenceGateError              string
	CitationCheckError             string
	ExperimentGroup                string
	SemanticCacheEnabled           bool
	SemanticCacheHit               bool
	SemanticCacheLookupMs          int64
	SemanticCacheSimilarity        float64
	SemanticCacheEntryID           string
	SemanticCacheReason            string
	SemanticCacheCandidateCount    int
	SemanticCacheThreshold         float64
	SemanticCacheHighestSimilarity float64
	EmbeddingCacheEnabled          bool
	EmbeddingCacheHit              bool
	EmbeddingCacheLookupMs         int64
	EmbeddingCacheReason           string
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
	result, err := SearchWithExprAndMetrics(ctx, client, config, query, expr, opts)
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
) (*SearchResult, error) {
	return searchWithExecutor(ctx, nil, client, config, query, expr, opts)
}

func searchWithExecutor(ctx context.Context, executor DenseExecutor, client milvusClient.Client, config *milvusRetriever.RetrieverConfig, query, expr string, opts *RetrieveOptions) (*SearchResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	embedder := config.Embedding
	if embedder == nil {
		return nil, fmt.Errorf("embedding is nil")
	}

	traceCtx := storage.WithEmbeddingCacheTrace(ctx)
	embedStart := time.Now()
	vectors, err := embedder.EmbedStrings(traceCtx, []string{query})
	embeddingMs := time.Since(embedStart).Milliseconds()
	embeddingCacheTrace := storage.ConsumeEmbeddingCacheTrace(traceCtx)
	if err != nil {
		return &SearchResult{
			Metrics: SearchMetrics{
				EmbeddingMs:            embeddingMs,
				EmbeddingCacheEnabled:  embeddingCacheTrace.Enabled,
				EmbeddingCacheHit:      embeddingCacheTrace.Hit,
				EmbeddingCacheLookupMs: embeddingCacheTrace.LookupMs,
				EmbeddingCacheReason:   embeddingCacheTrace.Reason,
			},
		}, fmt.Errorf("failed to embed query: %w", err)
	}
	if len(vectors) == 0 {
		return &SearchResult{
			Metrics: SearchMetrics{
				EmbeddingMs:            embeddingMs,
				EmbeddingCacheEnabled:  embeddingCacheTrace.Enabled,
				EmbeddingCacheHit:      embeddingCacheTrace.Hit,
				EmbeddingCacheLookupMs: embeddingCacheTrace.LookupMs,
				EmbeddingCacheReason:   firstNonEmptyString(embeddingCacheTrace.Reason, "embed_empty"),
			},
		}, fmt.Errorf("empty embedding result")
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

	var documents []*schema.Document
	var searchMs int64
	var rawHitCount int
	if executor != nil {
		start := time.Now()
		hits, e := executor.Dense(ctx, collectionName, queryVector, expr, topK)
		searchMs = time.Since(start).Milliseconds()
		if e != nil {
			return nil, e
		}
		rawHitCount = len(hits)
		for _, h := range hits {
			d := &schema.Document{ID: h.ID, Content: h.Content, MetaData: h.Metadata}
			if d.MetaData == nil {
				d.MetaData = map[string]any{}
			}
			d.MetaData["score"] = h.Score
			documents = append(documents, d)
		}
	} else {
		documents, rawHitCount, searchMs, err = legacyDenseSearch(ctx, client, config, collectionName, queryVector, expr, topK)
		if err != nil {
			return nil, err
		}
	}
	postprocessStart := time.Now()
	for _, doc := range documents {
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
	}
	documents = applyTitleMatchBoost(query, documents)
	postprocessMs := time.Since(postprocessStart).Milliseconds()

	return &SearchResult{
		Documents: documents,
		Metrics: SearchMetrics{
			EmbeddingMs:            embeddingMs,
			SearchMs:               searchMs,
			PostprocessMs:          postprocessMs,
			HitCount:               rawHitCount,
			TruncatedCount:         rawHitCount - len(documents),
			CandidateTopK:          topK,
			FinalTopK:              len(documents),
			Strategy:               "phase1",
			RetrieverVersion:       DenseRetrieverVersion,
			DenseHits:              len(documents),
			DenseParticipation:     len(documents),
			PrimaryDenseCount:      len(documents),
			DenseContribution:      len(documents),
			EmbeddingCacheEnabled:  embeddingCacheTrace.Enabled,
			EmbeddingCacheHit:      embeddingCacheTrace.Hit,
			EmbeddingCacheLookupMs: embeddingCacheTrace.LookupMs,
			EmbeddingCacheReason:   embeddingCacheTrace.Reason,
		},
	}, nil
}

func legacyDenseSearch(ctx context.Context, client milvusClient.Client, config *milvusRetriever.RetrieverConfig, collectionName string, queryVector []float32, expr string, topK int) ([]*schema.Document, int, int64, error) {
	var err error
	searchParam := config.Sp
	if searchParam == nil {
		searchParam, err = entity.NewIndexAUTOINDEXSearchParam(1)
		if err != nil {
			return nil, 0, 0, fmt.Errorf("failed to create search param: %w", err)
		}
	}

	if err := ctx.Err(); err != nil {
		return nil, 0, 0, err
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
		return nil, 0, 0, fmt.Errorf("failed to search: %w", err)
	}

	documents := make([]*schema.Document, 0)

	var rawHitCount int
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
			documents = append(documents, doc)
		}
	}
	return documents, rawHitCount, searchMs, nil
}
