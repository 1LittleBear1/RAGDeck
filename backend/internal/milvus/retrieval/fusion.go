package retrieval

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/cloudwego/eino/schema"
)

const (
	// EmptyReasonNone 表示本次请求最终有结果。
	EmptyReasonNone = "None"
	// EmptyReasonAfterRetrieve 表示多路召回结束后候选池为空。
	EmptyReasonAfterRetrieve = "Empty-After-Retrieve"
	// EmptyReasonAfterFusion 表示召回有结果，但融合/去重后被全部淘空。
	EmptyReasonAfterFusion = "Empty-After-Fusion"
	// EmptyReasonAfterFilter 表示后续重排/过滤/截断后结果为空。
	EmptyReasonAfterFilter        = "Empty-After-Filter"
	EmptyReasonAfterChildRetrieve = "Empty-After-Child-Retrieve"
	EmptyReasonAfterParentFill    = "Empty-After-Parent-Fill"
	EmptyReasonAfterParentBudget  = "Empty-After-Parent-Budget"
)

// FusionConfig 控制多路候选的归一化与加权融合行为。
type FusionConfig struct {
	FusionStrategy  string
	RRFK            int
	RRFDenseWeight  float64
	RRFSparseWeight float64
	DenseWeight     float64
	SparseWeight    float64
}

// RouteContribution 记录单条文档在某一路由上的归一化贡献。
type RouteContribution struct {
	Route           string
	RawScore        float64
	NormalizedScore float64
	WeightedScore   float64
}

// FusedDocument 表示融合但尚未去重的候选项。
type FusedDocument struct {
	Doc              *schema.Document
	Key              string
	Score            float64
	PrimaryRoute     string
	FusionStrategy   string
	RouteContrib     map[string]float64
	RouteRawScores   map[string]float64
	RouteRanks       map[string]int
	RouteRRFContrib  map[string]float64
	Contributions    []RouteContribution
	SourceCollection string
}

// FuseRouteCandidates 对 dense/sparse 候选做归一化并生成统一主分。
func FuseRouteCandidates(denseDocs, sparseDocs []*schema.Document, cfg FusionConfig) []*FusedDocument {
	switch strings.TrimSpace(strings.ToLower(cfg.FusionStrategy)) {
	case "", "minmax_v1":
		return fuseMinMaxCandidates(denseDocs, sparseDocs, cfg)
	case "rrf_v1":
		return fuseRRFCandidates(denseDocs, sparseDocs, cfg)
	default:
		return fuseMinMaxCandidates(denseDocs, sparseDocs, cfg)
	}
}

func fuseMinMaxCandidates(denseDocs, sparseDocs []*schema.Document, cfg FusionConfig) []*FusedDocument {
	cfg = normalizeFusionConfig(cfg)
	inputs := []struct {
		route  string
		weight float64
		docs   []*schema.Document
	}{
		{route: routeDense, weight: cfg.DenseWeight, docs: denseDocs},
		{route: routeSparse, weight: cfg.SparseWeight, docs: sparseDocs},
	}

	results := make([]*FusedDocument, 0, len(denseDocs)+len(sparseDocs))
	for _, input := range inputs {
		rawScores := collectRouteScores(input.docs, input.route)
		stats := buildScoreStats(rawScores)
		for _, doc := range input.docs {
			if doc == nil {
				continue
			}
			key := buildDedupeKey(doc)
			if key == "" {
				continue
			}

			rawScore := readRouteScore(doc, input.route)
			normalizedScore := normalizeRouteScore(rawScore, stats)
			weightedScore := normalizedScore * input.weight

			annotatedDoc := cloneDocumentWithMetadata(doc)
			if annotatedDoc.MetaData == nil {
				annotatedDoc.MetaData = make(map[string]interface{})
			}
			annotatedDoc.MetaData["fusion_strategy"] = "minmax_v1"
			annotatedDoc.MetaData["fusion_score"] = weightedScore
			annotatedDoc.MetaData["score"] = weightedScore
			annotatedDoc.MetaData["route"] = input.route
			annotatedDoc.MetaData["route_score"] = rawScore

			results = append(results, &FusedDocument{
				Doc:            annotatedDoc,
				Key:            key,
				Score:          weightedScore,
				PrimaryRoute:   input.route,
				FusionStrategy: "minmax_v1",
				RouteContrib: map[string]float64{
					input.route: weightedScore,
				},
				RouteRawScores: map[string]float64{
					input.route: rawScore,
				},
				RouteRanks:      map[string]int{},
				RouteRRFContrib: map[string]float64{},
				Contributions: []RouteContribution{
					{
						Route:           input.route,
						RawScore:        rawScore,
						NormalizedScore: normalizedScore,
						WeightedScore:   weightedScore,
					},
				},
				SourceCollection: readCollectionFromDoc(doc),
			})
		}
	}

	sort.SliceStable(results, func(i, j int) bool {
		if nearlyEqual(results[i].Score, results[j].Score) {
			return results[i].Key < results[j].Key
		}
		return results[i].Score > results[j].Score
	})
	return results
}

func fuseRRFCandidates(denseDocs, sparseDocs []*schema.Document, cfg FusionConfig) []*FusedDocument {
	return rankedRRFCandidates(denseDocs, sparseDocs, nil, 0, cfg)
}
func rankedRRFCandidates(denseDocs, sparseDocs, treeDocs []*schema.Document, treeWeight float64, cfg FusionConfig) []*FusedDocument {
	cfg = normalizeRRFConfig(cfg)
	inputs := []struct {
		route  string
		weight float64
		docs   []*schema.Document
	}{
		{route: routeDense, weight: cfg.RRFDenseWeight, docs: denseDocs},
		{route: routeSparse, weight: cfg.RRFSparseWeight, docs: sparseDocs},
		{route: "tree_nav", weight: treeWeight, docs: treeDocs},
	}

	results := make([]*FusedDocument, 0, len(denseDocs)+len(sparseDocs))
	for _, input := range inputs {
		rankedDocs := append([]*schema.Document(nil), input.docs...)
		sort.SliceStable(rankedDocs, func(i, j int) bool {
			left := readRouteScore(rankedDocs[i], input.route)
			right := readRouteScore(rankedDocs[j], input.route)
			if nearlyEqual(left, right) {
				return buildDedupeKey(rankedDocs[i]) < buildDedupeKey(rankedDocs[j])
			}
			return left > right
		})
		for idx, doc := range rankedDocs {
			if doc == nil {
				continue
			}
			key := buildDedupeKey(doc)
			if key == "" {
				continue
			}
			rawScore := readRouteScore(doc, input.route)
			routeRank := idx + 1
			rrfScore := input.weight * (1.0 / float64(cfg.RRFK+routeRank))

			annotatedDoc := cloneDocumentWithMetadata(doc)
			if annotatedDoc.MetaData == nil {
				annotatedDoc.MetaData = make(map[string]interface{})
			}
			annotatedDoc.MetaData["fusion_strategy"] = "rrf_v1"
			annotatedDoc.MetaData["rrf_score"] = rrfScore
			annotatedDoc.MetaData["score"] = rrfScore
			annotatedDoc.MetaData["route"] = input.route
			annotatedDoc.MetaData["route_score"] = rawScore
			annotatedDoc.MetaData["route_rank"] = map[string]interface{}{input.route: routeRank}
			annotatedDoc.MetaData["route_rrf_contrib"] = map[string]interface{}{input.route: rrfScore}

			results = append(results, &FusedDocument{
				Doc:            annotatedDoc,
				Key:            key,
				Score:          rrfScore,
				PrimaryRoute:   input.route,
				FusionStrategy: "rrf_v1",
				RouteContrib: map[string]float64{
					input.route: rrfScore,
				},
				RouteRawScores: map[string]float64{
					input.route: rawScore,
				},
				RouteRanks: map[string]int{
					input.route: routeRank,
				},
				RouteRRFContrib: map[string]float64{
					input.route: rrfScore,
				},
				Contributions: []RouteContribution{
					{
						Route:           input.route,
						RawScore:        rawScore,
						NormalizedScore: float64(routeRank),
						WeightedScore:   rrfScore,
					},
				},
				SourceCollection: readCollectionFromDoc(doc),
			})
		}
	}

	sort.SliceStable(results, func(i, j int) bool {
		if nearlyEqual(results[i].Score, results[j].Score) {
			return results[i].Key < results[j].Key
		}
		return results[i].Score > results[j].Score
	})
	return results
}

func normalizeFusionConfig(cfg FusionConfig) FusionConfig {
	if cfg.DenseWeight <= 0 {
		cfg.DenseWeight = 0.7
	}
	if cfg.SparseWeight <= 0 {
		cfg.SparseWeight = 0.3
	}
	total := cfg.DenseWeight + cfg.SparseWeight
	if total <= 0 {
		return FusionConfig{DenseWeight: 0.7, SparseWeight: 0.3}
	}
	cfg.DenseWeight = cfg.DenseWeight / total
	cfg.SparseWeight = cfg.SparseWeight / total
	return cfg
}

func normalizeRRFConfig(cfg FusionConfig) FusionConfig {
	if cfg.RRFK <= 0 {
		cfg.RRFK = 60
	}
	if cfg.RRFDenseWeight <= 0 {
		cfg.RRFDenseWeight = cfg.DenseWeight
	}
	if cfg.RRFSparseWeight <= 0 {
		cfg.RRFSparseWeight = cfg.SparseWeight
	}
	total := cfg.RRFDenseWeight + cfg.RRFSparseWeight
	if total <= 0 {
		cfg.RRFDenseWeight = 0.7
		cfg.RRFSparseWeight = 0.3
		return cfg
	}
	cfg.RRFDenseWeight = cfg.RRFDenseWeight / total
	cfg.RRFSparseWeight = cfg.RRFSparseWeight / total
	return cfg
}

type scoreStats struct {
	min float64
	max float64
}

func buildScoreStats(scores []float64) scoreStats {
	if len(scores) == 0 {
		return scoreStats{}
	}
	stats := scoreStats{min: scores[0], max: scores[0]}
	for _, score := range scores[1:] {
		if score < stats.min {
			stats.min = score
		}
		if score > stats.max {
			stats.max = score
		}
	}
	return stats
}

func collectRouteScores(docs []*schema.Document, route string) []float64 {
	scores := make([]float64, 0, len(docs))
	for _, doc := range docs {
		if doc == nil {
			continue
		}
		scores = append(scores, readRouteScore(doc, route))
	}
	return scores
}

func normalizeRouteScore(score float64, stats scoreStats) float64 {
	if stats.max <= stats.min {
		if score <= 0 {
			return 0
		}
		return 1
	}
	normalized := (score - stats.min) / (stats.max - stats.min)
	if normalized < 0 {
		return 0
	}
	if normalized > 1 {
		return 1
	}
	return normalized
}

func readRouteScore(doc *schema.Document, route string) float64 {
	if doc == nil || doc.MetaData == nil {
		return 0
	}

	switch route {
	case routeDense:
		if value, ok := doc.MetaData["dense_score"]; ok {
			if score, ok := castScore(value); ok {
				return score
			}
		}
	case routeSparse:
		if value, ok := doc.MetaData["sparse_score"]; ok {
			if score, ok := castScore(value); ok {
				return score
			}
		}
	}

	return readDocScore(doc)
}

func castScore(value interface{}) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int32:
		return float64(v), true
	case int64:
		return float64(v), true
	default:
		return 0, false
	}
}

func buildDedupeKey(doc *schema.Document) string {
	if doc == nil {
		return ""
	}
	documentID := strings.TrimSpace(readMetadataString(doc, "document_id"))
	chunkID := strings.TrimSpace(readMetadataString(doc, "chunk_id"))
	if documentID != "" && chunkID != "" {
		return fmt.Sprintf("%s:%s", documentID, chunkID)
	}
	if documentID != "" {
		return documentID
	}
	if docID := strings.TrimSpace(doc.ID); docID != "" {
		return docID
	}
	return buildPseudoDocID(doc)
}

func cloneDocumentWithMetadata(doc *schema.Document) *schema.Document {
	if doc == nil {
		return nil
	}
	cloned := &schema.Document{
		ID:      doc.ID,
		Content: doc.Content,
	}
	if doc.MetaData != nil {
		cloned.MetaData = cloneMetadataMap(doc.MetaData)
	}
	return cloned
}

func readMetadataString(doc *schema.Document, key string) string {
	if doc == nil || doc.MetaData == nil {
		return ""
	}
	value, ok := doc.MetaData[key]
	if !ok || value == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(value))
}

func readCollectionFromDoc(doc *schema.Document) string {
	if doc == nil {
		return ""
	}
	for _, key := range []string{"collection", "collection_name"} {
		if value := readMetadataString(doc, key); value != "" {
			return value
		}
	}
	return ""
}

func nearlyEqual(a, b float64) bool {
	return math.Abs(a-b) <= 1e-9
}

// 有树证据时按当前版本切片坐标合并每路最高贡献，交给统一重排。
func fuseWithTree(dense, sparse, tree []*schema.Document, weight float64, cfg FusionConfig) []*FusedDocument {
	if len(tree) == 0 {
		return FuseRouteCandidates(dense, sparse, cfg)
	}
	candidates := rankedRRFCandidates(dense, sparse, tree, weight, cfg)
	aliases := map[string]string{}
	for _, doc := range tree {
		key := treeCoordinate(doc)
		if key != "" {
			if physical := treePhysicalKey(doc); physical != "" {
				aliases[physical] = key
			}
			if id := readMetadataString(doc, "milvus_id"); id != "" {
				aliases[readMetadataString(doc, "document_id")+":"+id] = key
			}
		}
	}
	merged := map[string]*FusedDocument{}
	for _, c := range candidates {
		key := aliases[treePhysicalKey(c.Doc)]
		if key == "" {
			key = treeCoordinate(c.Doc)
		}
		if key == "" {
			key = treePhysicalKey(c.Doc)
		}
		if key == "" {
			key = c.Key
		}
		c.Key = key
		item := merged[key]
		if item == nil {
			merged[key] = c
			continue
		}
		mergeFloatMaps(item.RouteContrib, c.RouteContrib)
		mergeFloatMaps(item.RouteRawScores, c.RouteRawScores)
		mergeIntMaps(item.RouteRanks, c.RouteRanks)
		mergeFloatMaps(item.RouteRRFContrib, c.RouteRRFContrib)
		if c.PrimaryRoute == "tree_nav" {
			for k, v := range c.Doc.MetaData {
				if strings.HasPrefix(k, "tree_") || k == "retrieval_channel" {
					item.Doc.MetaData[k] = v
				}
			}
		}
	}
	out := make([]*FusedDocument, 0, len(merged))
	for _, c := range merged {
		c.Score = c.RouteRRFContrib[routeDense] + c.RouteRRFContrib[routeSparse] + c.RouteRRFContrib["tree_nav"]
		c.Doc.MetaData["score"] = c.Score
		c.Doc.MetaData["rrf_score"] = c.Score
		out = append(out, c)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score == out[j].Score {
			return out[i].Key < out[j].Key
		}
		return out[i].Score > out[j].Score
	})
	return out
}
func treeCoordinate(doc *schema.Document) string {
	id, idx := readMetadataString(doc, "document_id"), readMetadataString(doc, "chunk_index")
	if id == "" || idx == "" {
		return ""
	}
	return id + ":index:" + idx
}

func treePhysicalKey(doc *schema.Document) string {
	id := readMetadataString(doc, "document_id")
	chunk := readMetadataString(doc, "chunk_id")
	if chunk == "" {
		chunk = doc.ID
	}
	if id == "" || chunk == "" {
		return ""
	}
	return id + ":" + chunk
}
