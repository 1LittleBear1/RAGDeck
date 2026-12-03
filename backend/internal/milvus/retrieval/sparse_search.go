package retrieval

import (
	"context"
	"errors"
	"fmt"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"interview-agents/internal/config"
	"interview-agents/internal/contexts/retrieval/domain"
	"interview-agents/internal/milvus/native"
	"strings"
	"time"
	"unicode"

	"github.com/cloudwego/eino/schema"
	milvusClient "github.com/milvus-io/milvus-sdk-go/v2/client"
)

// NativeSparseExecutor 提供集合能力探测和全文检索。
type NativeSparseExecutor interface {
	Capability(context.Context, string) (native.CollectionCapability, error)
	BM25(context.Context, string, string, string, int) ([]native.Hit, error)
}

// SparseRetrieverConfig 控制原生全文检索和兼容路由。
type SparseRetrieverConfig struct {
	Native        NativeSparseExecutor
	BM25          config.BM25Config
	DefaultTopK   int
	MaxTerms      int
	PerTermFactor int
	MinPerTermK   int
	ProviderName  string
	TimeoutMS     int
	BM25K1        float64
	BM25B         float64
	BM25TopK      int
	BM25MinScore  float64
}

// SparseRetriever 稀疏检索器，基于关键词召回和 BM25 倒排索引提供稀疏路检索能力。
type SparseRetriever struct {
	client            milvusClient.Client
	collection        string
	config            SparseRetrieverConfig
	candidateProvider SparseCandidateProvider
	ranker            SparseRanker
}

// SparseSearchStats 稀疏检索统计信息，记录检索过程中的术语、候选数和回退原因。
type SparseSearchStats struct {
	Engine, Analyzer      string
	NativeBM25Used        bool
	ProviderName          string
	FallbackReason        string
	TermSources           map[string]string
	DroppedTerms          map[string]string
	Terms                 []string
	PerTermCandidateCount map[string]int
	CandidateCountBefore  int
	CandidateCountAfter   int
}

// SparseTerm 稀疏检索术语，包含术语值、类型（word/acronym）和来源。
type SparseTerm struct {
	Value  string
	Kind   string
	Source string
}

// SparseCandidateProviderStats 稀疏候选提供者统计信息，记录候选召回的详细指标。
type SparseCandidateProviderStats struct {
	ProviderName          string
	ProviderVersion       string
	TermCount             int
	PerTermLimit          int
	RawCandidateCount     int
	DedupCandidateCount   int
	LatencyMS             int64
	FallbackReason        string
	PerTermCandidateCount map[string]int
}

// SparseCandidateProvider 稀疏候选提供者接口，负责基于术语召回候选文档。
type SparseCandidateProvider interface {
	SearchCandidates(ctx context.Context, req *HybridSearchRequest, terms []string) ([]*schema.Document, SparseCandidateProviderStats, error)
}

// SparseRankStats 稀疏排序统计信息，记录排序前后的候选数量。
type SparseRankStats struct {
	RankerName           string
	CandidateCountBefore int
	CandidateCountAfter  int
}

// SparseRanker 稀疏排序器接口，负责对候选文档进行 BM25 排序。
type SparseRanker interface {
	Rank(ctx context.Context, query string, terms []string, candidates []*schema.Document, topK int) ([]SparseSearchHit, SparseRankStats, error)
}

// MilvusLikeCandidateProvider 基于 Milvus LIKE 表达式的候选提供者，通过内容模糊匹配召回候选文档。
type MilvusLikeCandidateProvider struct {
	client     milvusClient.Client
	collection string
	config     SparseRetrieverConfig
}

// CandidateBM25Ranker 基于 BM25 倒排索引的候选排序器，对召回的候选文档进行相关性排序。
type CandidateBM25Ranker struct {
	config SparseIndexConfig
}

// NewSparseRetriever 创建稀疏检索器实例，注入 Milvus 客户端和配置。
// 入参 client 为 Milvus SDK 客户端（必填），collection 为默认集合名，cfg 为可选配置。
// 返回初始化完成的 SparseRetriever 或创建过程中的错误。
func NewSparseRetriever(client milvusClient.Client, collection string, cfg *SparseRetrieverConfig) (*SparseRetriever, error) {
	if client == nil {
		return nil, fmt.Errorf("milvus client is nil")
	}
	if strings.TrimSpace(collection) == "" {
		return nil, fmt.Errorf("collection is empty")
	}

	out := SparseRetrieverConfig{
		DefaultTopK:   10,
		MaxTerms:      6,
		PerTermFactor: 4,
		MinPerTermK:   20,
		TimeoutMS:     0,
		BM25K1:        1.2,
		BM25B:         0.75,
		BM25TopK:      0,
		BM25MinScore:  0,
	}
	if cfg != nil {
		out.Native, out.BM25 = cfg.Native, cfg.BM25
		if cfg.DefaultTopK > 0 {
			out.DefaultTopK = cfg.DefaultTopK
		}
		if cfg.MaxTerms > 0 {
			out.MaxTerms = cfg.MaxTerms
		}
		if cfg.PerTermFactor > 0 {
			out.PerTermFactor = cfg.PerTermFactor
		}
		if cfg.MinPerTermK > 0 {
			out.MinPerTermK = cfg.MinPerTermK
		}
		if cfg.TimeoutMS > 0 {
			out.TimeoutMS = cfg.TimeoutMS
		}
		if cfg.BM25K1 > 0 {
			out.BM25K1 = cfg.BM25K1
		}
		if cfg.BM25B >= 0 && cfg.BM25B <= 1 {
			out.BM25B = cfg.BM25B
		}
		if cfg.BM25TopK > 0 {
			out.BM25TopK = cfg.BM25TopK
		}
		if cfg.BM25MinScore > 0 {
			out.BM25MinScore = cfg.BM25MinScore
		}
	}

	return &SparseRetriever{
		client:            client,
		collection:        collection,
		config:            out,
		candidateProvider: &MilvusLikeCandidateProvider{client: client, collection: collection, config: out},
		ranker: &CandidateBM25Ranker{
			config: SparseIndexConfig{
				K1:       out.BM25K1,
				B:        out.BM25B,
				TopK:     out.BM25TopK,
				MinScore: out.BM25MinScore,
			},
		},
	}, nil
}

// Search 执行稀疏检索，提取查询术语后通过候选提供者召回文档，再用 BM25 排序。
// 返回排序后的文档列表、检索统计信息或错误。
func (s *SparseRetriever) Search(ctx context.Context, req *HybridSearchRequest) ([]*schema.Document, SparseSearchStats, error) {
	if req == nil {
		return nil, SparseSearchStats{}, fmt.Errorf("hybrid search request is nil")
	}
	copyReq := *req
	copyReq.Expr = BuildFilterExpr(&RetrieveOptions{KBScope: req.KBScope, ActiveGlobalKBID: req.KBID, Language: req.Language, Category: req.Category, Expr: req.Expr, MetadataFilterExpr: req.MetadataFilterExpr})
	return s.searchCompiled(ctx, &copyReq)
}

func (s *SparseRetriever) searchCompiled(ctx context.Context, req *HybridSearchRequest) ([]*schema.Document, SparseSearchStats, error) {
	query := strings.TrimSpace(req.SparseQuery)
	if query == "" {
		query = strings.TrimSpace(req.FinalQuery)
	}
	if query == "" {
		query = strings.TrimSpace(req.Query)
	}
	if query == "" {
		return nil, SparseSearchStats{}, fmt.Errorf("query is empty")
	}

	topK := req.CandidateTopK
	if topK <= 0 {
		topK = s.config.DefaultTopK
	}
	if err := ctx.Err(); err != nil {
		return nil, SparseSearchStats{}, err
	}
	collection := firstNonEmptyString(req.Collection, s.collection)
	if s.config.Native == nil {
		return s.legacySearch(ctx, req, query, topK)
	}
	cfg := s.config.BM25
	stats := SparseSearchStats{Engine: "disabled_fallback_dense", FallbackReason: "native_bm25_disabled"}
	if cfg.Enabled {
		capability, err := s.config.Native.Capability(ctx, collection)
		if err != nil {
			stats.FallbackReason = "collection_describe_error"
			return nil, stats, err
		}
		if capability.HasNativeBM25 {
			stats = SparseSearchStats{Engine: "milvus_native_bm25", Analyzer: capability.Analyzer}
			hits, err := s.config.Native.BM25(ctx, collection, query, req.Expr, topK)
			if err != nil {
				stats.FallbackReason = "native_bm25_error"
				if errors.Is(err, context.DeadlineExceeded) || status.Code(err) == codes.DeadlineExceeded {
					stats.FallbackReason = "native_bm25_timeout"
				}
				return nil, stats, err
			}
			stats.NativeBM25Used = true
			stats.CandidateCountBefore, stats.CandidateCountAfter = len(hits), len(hits)
			ranked := make([]SparseSearchHit, 0, len(hits))
			for _, h := range hits {
				ranked = append(ranked, SparseSearchHit{Document: &schema.Document{ID: h.ID, Content: h.Content, MetaData: h.Metadata}, Score: float64(h.Score)})
			}
			return sparseDocuments(req, collection, ranked), stats, nil
		}
		stats.FallbackReason = "collection_bm25_unsupported"
	}
	if err := ctx.Err(); err != nil {
		return nil, stats, err
	}
	if !cfg.FallbackToLegacyLike {
		return nil, stats, nil
	}
	docs, legacy, err := s.legacySearch(ctx, req, query, topK)
	legacy.Engine = "legacy_like_bm25"
	if legacy.FallbackReason == "" {
		legacy.FallbackReason = stats.FallbackReason
	}
	return docs, legacy, err
}

func (s *SparseRetriever) legacySearch(ctx context.Context, req *HybridSearchRequest, query string, topK int) ([]*schema.Document, SparseSearchStats, error) {
	termLimit := s.config.MaxTerms
	if strings.TrimSpace(req.SparseQuery) != "" && !strings.EqualFold(strings.TrimSpace(req.SparseQuery), strings.TrimSpace(req.OriginalQuery)) && termLimit < 10 {
		termLimit = 10
	}
	extractedTerms, droppedTerms := extractSparseTermsDetailed(query, termLimit)
	terms := flattenSparseTerms(extractedTerms)
	if len(terms) == 0 {
		return []*schema.Document{}, SparseSearchStats{}, nil
	}
	stats := SparseSearchStats{
		Terms:                 append([]string(nil), terms...),
		TermSources:           make(map[string]string, len(extractedTerms)),
		DroppedTerms:          droppedTerms,
		PerTermCandidateCount: make(map[string]int, len(terms)),
	}
	for _, term := range extractedTerms {
		stats.TermSources[term.Value] = term.Source
	}

	if s.config.TimeoutMS > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(s.config.TimeoutMS)*time.Millisecond)
		defer cancel()
	}
	candidates, providerStats, err := s.candidateProvider.SearchCandidates(ctx, req, terms)
	if err != nil {
		if ctx.Err() != nil {
			return nil, stats, ctx.Err()
		}
		stats.ProviderName = providerStats.ProviderName
		stats.FallbackReason = "provider_error"
		if req.MetadataFilterExpr != "" {
			return nil, stats, err
		}
		return []*schema.Document{}, stats, nil
	}
	stats.ProviderName = providerStats.ProviderName
	for key, value := range providerStats.PerTermCandidateCount {
		stats.PerTermCandidateCount[key] = value
	}
	if len(candidates) == 0 {
		return []*schema.Document{}, stats, nil
	}
	stats.CandidateCountBefore = providerStats.DedupCandidateCount

	hits, rankStats, err := s.ranker.Rank(ctx, query, terms, candidates, topK)
	if err != nil {
		if ctx.Err() != nil {
			return nil, stats, ctx.Err()
		}
		stats.FallbackReason = "ranker_error"
		return []*schema.Document{}, stats, nil
	}
	if len(hits) == 0 {
		return []*schema.Document{}, stats, nil
	}
	stats.CandidateCountAfter = rankStats.CandidateCountAfter

	return sparseDocuments(req, firstNonEmptyString(req.Collection, s.collection), hits), stats, nil
}

func sparseDocuments(req *HybridSearchRequest, collection string, hits []SparseSearchHit) []*schema.Document {
	results := make([]*schema.Document, 0, len(hits))
	for _, hit := range hits {
		doc := hit.Document
		if doc == nil {
			continue
		}
		if doc.MetaData == nil {
			doc.MetaData = make(map[string]interface{})
		}
		doc.MetaData["route"] = routeSparse
		doc.MetaData["sparse_score"] = hit.Score
		doc.MetaData["score"] = hit.Score
		doc.MetaData["retriever_version"] = hybridRetrieverVersion
		if collection != "" {
			doc.MetaData["collection"] = collection
		}
		source := ensureSourceMetadata(doc)
		source["route"] = routeSparse
		source["retriever_version"] = hybridRetrieverVersion
		if collection != "" {
			source["collection"] = collection
		}
		doc.MetaData["source"] = source
		annotateParentChildSource(doc)
		attachRewriteMetadata(doc, req, routeSparse)
		results = append(results, doc)
	}

	return results
}

func (p *MilvusLikeCandidateProvider) SearchCandidates(ctx context.Context, req *HybridSearchRequest, terms []string) ([]*schema.Document, SparseCandidateProviderStats, error) {
	stats := SparseCandidateProviderStats{
		ProviderName:          "milvus_like",
		ProviderVersion:       "v1",
		TermCount:             len(terms),
		PerTermCandidateCount: make(map[string]int, len(terms)),
	}
	baseExpr := strings.TrimSpace(req.Expr)
	if baseExpr == "" && (strings.TrimSpace(req.KBScope) != "" || req.KBID > 0) {
		baseExpr = BuildFilterExpr(&RetrieveOptions{
			KBScope:          req.KBScope,
			ActiveGlobalKBID: req.KBID,
		})
	}
	collection := strings.TrimSpace(req.Collection)
	if collection == "" {
		collection = p.collection
	}
	perTermLimit := req.CandidateTopK * p.config.PerTermFactor
	if perTermLimit < p.config.MinPerTermK {
		perTermLimit = p.config.MinPerTermK
	}
	stats.PerTermLimit = perTermLimit
	start := time.Now()
	merged := make(map[string]*schema.Document, perTermLimit)
	for _, term := range terms {
		likeExpr := fmt.Sprintf("content like \"%%%s%%\"", escapeLikeValue(term))
		expr := domain.CombineAuthAndBusinessFilterExpr(baseExpr, likeExpr)
		resultSet, err := p.client.Query(
			ctx,
			collection,
			nil,
			expr,
			[]string{"id", "content", "metadata"},
			milvusClient.WithLimit(int64(perTermLimit)),
		)
		if err != nil {
			return nil, stats, fmt.Errorf("sparse query failed, term=%q expr=%q: %w", term, expr, err)
		}
		stats.PerTermCandidateCount[term] = resultSet.Len()
		stats.RawCandidateCount += resultSet.Len()
		for _, doc := range parseQueryResultSet(resultSet) {
			docID := strings.TrimSpace(doc.ID)
			if docID == "" {
				docID = buildPseudoDocID(doc)
			}
			if docID == "" {
				continue
			}
			if _, exists := merged[docID]; exists {
				continue
			}
			if doc.MetaData == nil {
				doc.MetaData = make(map[string]interface{})
			}
			doc.MetaData["route"] = routeSparse
			doc.MetaData["retriever_version"] = hybridRetrieverVersion
			if collection != "" {
				doc.MetaData["collection"] = collection
			}
			source := ensureSourceMetadata(doc)
			source["route"] = routeSparse
			source["retriever_version"] = hybridRetrieverVersion
			if collection != "" {
				source["collection"] = collection
			}
			doc.MetaData["source"] = source
			annotateParentChildSource(doc)
			merged[docID] = doc
		}
	}
	stats.LatencyMS = time.Since(start).Milliseconds()
	stats.DedupCandidateCount = len(merged)
	out := make([]*schema.Document, 0, len(merged))
	for _, doc := range merged {
		out = append(out, doc)
	}
	return out, stats, nil
}

func (r *CandidateBM25Ranker) Rank(ctx context.Context, query string, terms []string, candidates []*schema.Document, topK int) ([]SparseSearchHit, SparseRankStats, error) {
	index := BuildSparseInvertedIndex(candidates, &r.config)
	hits := index.Search(terms, topK)
	return hits, SparseRankStats{
		RankerName:           "candidate_bm25",
		CandidateCountBefore: len(candidates),
		CandidateCountAfter:  len(hits),
	}, nil
}

func parseQueryResultSet(rs milvusClient.ResultSet) []*schema.Document {
	out := make([]*schema.Document, 0)
	if rs.Len() == 0 {
		return out
	}

	idCol := rs.GetColumn("id")
	contentCol := rs.GetColumn("content")
	metaCol := rs.GetColumn("metadata")
	if idCol == nil || contentCol == nil {
		return out
	}

	count := idCol.Len()
	for i := 0; i < count; i++ {
		id, err := idCol.GetAsString(i)
		if err != nil {
			continue
		}
		content, err := contentCol.GetAsString(i)
		if err != nil {
			continue
		}

		doc := &schema.Document{
			ID:       id,
			Content:  content,
			MetaData: map[string]interface{}{},
		}

		if metaCol != nil {
			if metaRaw, err := metaCol.Get(i); err == nil {
				doc.MetaData = parseMilvusMetadata(metaRaw)
			}
		}

		out = append(out, doc)
	}

	return out
}

func buildPseudoDocID(doc *schema.Document) string {
	if doc == nil {
		return ""
	}
	if doc.MetaData != nil {
		documentID := strings.TrimSpace(fmt.Sprint(doc.MetaData["document_id"]))
		chunkID := strings.TrimSpace(fmt.Sprint(doc.MetaData["chunk_id"]))
		if documentID != "" && chunkID != "" {
			return documentID + ":" + chunkID
		}
		if documentID != "" {
			return documentID
		}
	}
	return strings.TrimSpace(doc.Content)
}

func extractSparseTerms(query string, maxTerms int) []string {
	terms, _ := extractSparseTermsDetailed(query, maxTerms)
	return flattenSparseTerms(terms)
}

func extractSparseTermsDetailed(query string, maxTerms int) ([]SparseTerm, map[string]string) {
	if maxTerms <= 0 {
		maxTerms = 6
	}
	parts := strings.FieldsFunc(strings.ToLower(query), func(r rune) bool {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return false
		}
		return true
	})

	stopWords := map[string]struct{}{
		"the": {}, "a": {}, "an": {}, "to": {}, "of": {}, "in": {}, "on": {}, "for": {}, "is": {}, "are": {},
		"and": {}, "or": {}, "with": {}, "what": {}, "how": {}, "why": {}, "when": {}, "where": {},
	}
	terms := make([]SparseTerm, 0, maxTerms)
	dropped := make(map[string]string)
	seen := make(map[string]struct{}, maxTerms)
	for _, part := range parts {
		term := strings.TrimSpace(part)
		if term == "" || len([]rune(term)) < 2 {
			if term != "" {
				dropped[term] = "too_short"
			}
			continue
		}
		if _, blocked := stopWords[term]; blocked {
			dropped[term] = "stopword"
			continue
		}
		if _, ok := seen[term]; ok {
			dropped[term] = "duplicate"
			continue
		}
		seen[term] = struct{}{}
		kind := "word"
		if isLikelyAcronym(term) {
			kind = "acronym"
		}
		terms = append(terms, SparseTerm{
			Value:  term,
			Kind:   kind,
			Source: "original",
		})
		if len(terms) >= maxTerms {
			break
		}
	}
	return terms, dropped
}

func flattenSparseTerms(terms []SparseTerm) []string {
	out := make([]string, 0, len(terms))
	for _, term := range terms {
		if strings.TrimSpace(term.Value) == "" {
			continue
		}
		out = append(out, term.Value)
	}
	return out
}

func isLikelyAcronym(term string) bool {
	if len(term) < 2 || len(term) > 8 {
		return false
	}
	return strings.ToUpper(term) == term || strings.ToLower(term) == term
}

func escapeLikeValue(value string) string {
	replacer := strings.NewReplacer(
		"\\", "\\\\",
		"\"", "\\\"",
		"%", "\\%",
		"_", "\\_",
	)
	return replacer.Replace(value)
}

func tokenizeWithFreq(text string) map[string]int {
	out := make(map[string]int)
	if strings.TrimSpace(text) == "" {
		return out
	}
	parts := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return false
		}
		return true
	})
	for _, part := range parts {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		out[p]++
	}
	return out
}
