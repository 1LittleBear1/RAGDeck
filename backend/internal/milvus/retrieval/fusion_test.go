package retrieval

import (
	"testing"

	"github.com/cloudwego/eino/schema"
)

func TestFuseRouteCandidatesAndDedupe(t *testing.T) {
	denseDocs := []*schema.Document{
		{
			ID:      "dense-1",
			Content: "golang map runtime internals",
			MetaData: map[string]interface{}{
				"document_id": "doc-1",
				"chunk_id":    "chunk-1",
				"dense_score": 0.91,
				"score":       0.91,
			},
		},
		{
			ID:      "dense-2",
			Content: "java hashmap internals",
			MetaData: map[string]interface{}{
				"document_id": "doc-2",
				"chunk_id":    "chunk-1",
				"dense_score": 0.42,
				"score":       0.42,
			},
		},
	}
	sparseDocs := []*schema.Document{
		{
			ID:      "sparse-1",
			Content: "golang map runtime internals",
			MetaData: map[string]interface{}{
				"document_id":  "doc-1",
				"chunk_id":     "chunk-1",
				"sparse_score": 11.2,
				"score":        11.2,
			},
		},
		{
			ID:      "sparse-3",
			Content: "go channel concurrency",
			MetaData: map[string]interface{}{
				"document_id":  "doc-3",
				"chunk_id":     "chunk-1",
				"sparse_score": 3.6,
				"score":        3.6,
			},
		},
	}

	fused := FuseRouteCandidates(denseDocs, sparseDocs, FusionConfig{
		DenseWeight:  0.7,
		SparseWeight: 0.3,
	})
	if len(fused) != 4 {
		t.Fatalf("expected 4 fused candidates, got %d", len(fused))
	}

	merged := DeduplicateFusedDocuments(fused)
	if len(merged) != 3 {
		t.Fatalf("expected 3 deduped results, got %d", len(merged))
	}

	first := merged[0]
	if got := readMetadataString(first, "route"); got != routeDense {
		t.Fatalf("expected primary route %q, got %q", routeDense, got)
	}

	source, ok := first.MetaData["source"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected source metadata map, got %T", first.MetaData["source"])
	}
	if source["route"] != routeDense {
		t.Fatalf("expected source.route=%q, got %v", routeDense, source["route"])
	}
	if source["retriever_version"] != hybridRetrieverVersion {
		t.Fatalf("expected source.retriever_version=%q, got %v", hybridRetrieverVersion, source["retriever_version"])
	}

	routeContrib, ok := source["route_contrib"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected source.route_contrib map, got %T", source["route_contrib"])
	}
	if _, exists := routeContrib[routeDense]; !exists {
		t.Fatalf("expected dense contribution to exist")
	}
	if _, exists := routeContrib[routeSparse]; !exists {
		t.Fatalf("expected sparse contribution to exist")
	}
}

func TestBuildDedupeKeyPrefersDocumentAndChunkID(t *testing.T) {
	doc := &schema.Document{
		ID:      "fallback-id",
		Content: "same chunk",
		MetaData: map[string]interface{}{
			"document_id": "doc-9",
			"chunk_id":    "chunk-3",
		},
	}

	if got := buildDedupeKey(doc); got != "doc-9:chunk-3" {
		t.Fatalf("unexpected dedupe key: %s", got)
	}
}

func TestDeduplicateFusedDocumentsPrefersTableChunkOverContainingSection(t *testing.T) {
	fused := []*FusedDocument{
		{
			Key:            "doc-18:doc-18-child-004",
			Doc:            makeFusedTestDoc("section", "doc-18", "doc-18-child-004", "markdown_heading_section", 100, 900, 0.47),
			Score:          0.47,
			PrimaryRoute:   routeDense,
			FusionStrategy: "minmax_v1",
			RouteContrib:   map[string]float64{routeDense: 0.47},
			RouteRawScores: map[string]float64{routeDense: 0.47},
		},
		{
			Key:            "doc-18:doc-18-child-006",
			Doc:            makeFusedTestDoc("table", "doc-18", "doc-18-child-006", "table", 320, 780, 0.49),
			Score:          0.49,
			PrimaryRoute:   routeDense,
			FusionStrategy: "minmax_v1",
			RouteContrib:   map[string]float64{routeDense: 0.49},
			RouteRawScores: map[string]float64{routeDense: 0.49},
		},
	}

	merged := DeduplicateFusedDocuments(fused)
	if len(merged) != 1 {
		t.Fatalf("expected containing section to be removed, got %d docs", len(merged))
	}
	if merged[0].ID != "table" {
		t.Fatalf("expected table chunk to be kept, got %s", merged[0].ID)
	}
}

func TestDeduplicateFusedDocumentsKeepsNonOverlappingTableAndSection(t *testing.T) {
	fused := []*FusedDocument{
		{
			Key:            "doc-18:doc-18-child-004",
			Doc:            makeFusedTestDoc("section", "doc-18", "doc-18-child-004", "markdown_heading_section", 100, 250, 0.47),
			Score:          0.47,
			PrimaryRoute:   routeDense,
			FusionStrategy: "minmax_v1",
			RouteContrib:   map[string]float64{routeDense: 0.47},
			RouteRawScores: map[string]float64{routeDense: 0.47},
		},
		{
			Key:            "doc-18:doc-18-child-006",
			Doc:            makeFusedTestDoc("table", "doc-18", "doc-18-child-006", "table", 320, 780, 0.49),
			Score:          0.49,
			PrimaryRoute:   routeDense,
			FusionStrategy: "minmax_v1",
			RouteContrib:   map[string]float64{routeDense: 0.49},
			RouteRawScores: map[string]float64{routeDense: 0.49},
		},
	}

	merged := DeduplicateFusedDocuments(fused)
	if len(merged) != 2 {
		t.Fatalf("expected non-overlapping chunks to be kept, got %d docs", len(merged))
	}
}

func TestDeduplicateFusedDocumentsPrefersTableChunkWhenDocxSpansDoNotContain(t *testing.T) {
	sectionDoc := makeFusedTestDoc("section", "doc-21", "doc-21-child-005", "markdown_heading_section", 100, 420, 0.4798)
	sectionDoc.Content = "## 2. 计费规则 云消息队列 RocketMQ 版的基础计算规格费用按照规格大小计费，支持包年包月和按量付费两种计费方式，具体计费信息如下表所示： | 项目 | 按量付费 | 包年包月 | 计费项 | 按实际购买的计算规格收费。 | 计费公式 | 计算规格费用 = 实例购买后的服务时长（小时） × 规格单价（元/小时） | 计费周期 | 按小时计费 当前计费周期内，若实例的服务时间不足1小时按照1小时计算。"

	tableDoc := makeFusedTestDoc("table", "doc-21", "doc-21-child-007", "table", 600, 900, 0.49)
	tableDoc.Content = "Table table-001 | 项目 | 按量付费 | 包年包月 || 计费项 | 按实际购买的计算规格收费。 | 按实际购买的计算规格收费。 || 计费公式 | 计算规格费用 = 实例购买后的服务时长（小时） × 规格单价（元/小时） | 计算规格费用 = 购买时长（月） × 规格单价（元/月） || 计费周期 | 按小时计费 当前计费周期内，若实例的服务时间不足1小时按照1小时计算。 | 按月计费"

	fused := []*FusedDocument{
		{
			Key:            "doc-21:doc-21-child-005",
			Doc:            sectionDoc,
			Score:          0.4798,
			PrimaryRoute:   routeDense,
			FusionStrategy: "minmax_v1",
			RouteContrib:   map[string]float64{routeDense: 0.4798},
			RouteRawScores: map[string]float64{routeDense: 0.4798},
		},
		{
			Key:            "doc-21:doc-21-child-007",
			Doc:            tableDoc,
			Score:          0.49,
			PrimaryRoute:   routeDense,
			FusionStrategy: "minmax_v1",
			RouteContrib:   map[string]float64{routeDense: 0.49},
			RouteRawScores: map[string]float64{routeDense: 0.49},
		},
	}

	merged := DeduplicateFusedDocuments(fused)
	if len(merged) != 1 {
		t.Fatalf("expected docx section duplicate to be removed, got %d docs", len(merged))
	}
	if merged[0].ID != "table" {
		t.Fatalf("expected table chunk to be kept, got %s", merged[0].ID)
	}
}

func TestSummarizeFinalRouteStats(t *testing.T) {
	docs := []*schema.Document{
		{
			ID: "doc-1",
			MetaData: map[string]interface{}{
				"route": "dense",
				"route_contrib": map[string]interface{}{
					"dense":  0.7,
					"sparse": 0.4,
				},
			},
		},
		{
			ID: "doc-2",
			MetaData: map[string]interface{}{
				"route": "sparse",
				"route_contrib": map[string]interface{}{
					"sparse": 0.6,
				},
			},
		},
	}

	stats := summarizeFinalRouteStats(docs)
	if stats.DenseParticipation != 1 {
		t.Fatalf("DenseParticipation = %d, want 1", stats.DenseParticipation)
	}
	if stats.SparseParticipation != 2 {
		t.Fatalf("SparseParticipation = %d, want 2", stats.SparseParticipation)
	}
	if stats.PrimaryDenseCount != 1 || stats.PrimarySparseCount != 1 {
		t.Fatalf("unexpected primary counts: %+v", stats)
	}
	if stats.DualRouteFinalCount != 1 {
		t.Fatalf("DualRouteFinalCount = %d, want 1", stats.DualRouteFinalCount)
	}
}

func makeFusedTestDoc(id, documentID, chunkID, unit string, start, end int, score float64) *schema.Document {
	return &schema.Document{
		ID:      id,
		Content: id + " content",
		MetaData: map[string]interface{}{
			"document_id":        documentID,
			"chunk_id":           chunkID,
			"chunking_unit":      unit,
			"child_start_offset": start,
			"child_end_offset":   end,
			"dense_score":        score,
			"score":              score,
		},
	}
}

func TestFuseRouteCandidatesRRFAnnotatesRanksAndContrib(t *testing.T) {
	denseDocs := []*schema.Document{
		{
			ID: "dense-1",
			MetaData: map[string]interface{}{
				"document_id": "doc-1",
				"chunk_id":    "chunk-1",
				"dense_score": 0.9,
			},
		},
	}
	sparseDocs := []*schema.Document{
		{
			ID: "sparse-1",
			MetaData: map[string]interface{}{
				"document_id":  "doc-1",
				"chunk_id":     "chunk-1",
				"sparse_score": 8.0,
			},
		},
	}

	fused := FuseRouteCandidates(denseDocs, sparseDocs, FusionConfig{
		FusionStrategy:  "rrf_v1",
		RRFK:            60,
		RRFDenseWeight:  0.7,
		RRFSparseWeight: 0.3,
		DenseWeight:     0.7,
		SparseWeight:    0.3,
	})
	if len(fused) != 2 {
		t.Fatalf("expected 2 fused docs, got %d", len(fused))
	}
	if fused[0].FusionStrategy != "rrf_v1" {
		t.Fatalf("FusionStrategy = %q, want rrf_v1", fused[0].FusionStrategy)
	}

	merged := DeduplicateFusedDocuments(fused)
	if len(merged) != 1 {
		t.Fatalf("expected 1 merged doc, got %d", len(merged))
	}
	doc := merged[0]
	if got := readMetadataString(doc, "primary_route"); got == "" {
		t.Fatalf("expected primary_route metadata")
	}
	if got := readMetadataString(doc, "fusion_strategy"); got != "rrf_v1" {
		t.Fatalf("fusion_strategy = %q, want rrf_v1", got)
	}
	if _, ok := doc.MetaData["route_rank"].(map[string]interface{}); !ok {
		t.Fatalf("expected route_rank map, got %T", doc.MetaData["route_rank"])
	}
	if _, ok := doc.MetaData["route_rrf_contrib"].(map[string]interface{}); !ok {
		t.Fatalf("expected route_rrf_contrib map, got %T", doc.MetaData["route_rrf_contrib"])
	}
}

func TestTreeRRFCrossChapterAndOverlap(t *testing.T) {
	doc := func(id string, i int) *schema.Document {
		return &schema.Document{ID: id, Content: id, MetaData: map[string]any{"document_id": 9, "chunk_index": i, "chunk_id": id, "score": 1.0}}
	}
	chapter, annex := doc("第三章", 2), doc("附录B", 14)
	annex.MetaData["tree_node_key"] = "B"
	repeated := doc("新版本同章", 2)
	repeated.MetaData["tree_node_key"] = "3"
	cfg := FusionConfig{FusionStrategy: "minmax_v1", RRFK: 60, RRFDenseWeight: 0.55, RRFSparseWeight: 0.45}
	dense, sparse := []*schema.Document{chapter}, []*schema.Document{chapter}
	result := DeduplicateFusedDocuments(fuseWithTree(dense, sparse, []*schema.Document{annex, repeated}, 0.9, cfg))
	if len(result) != 2 || readMetadataString(result[0], "tree_node_key") != "3" || readMetadataString(result[1], "tree_node_key") != "B" {
		t.Fatal(result)
	}
	scores := getRouteContrib(result[0].MetaData)
	if len(scores) != 3 || !nearlyEqual(readDocScore(result[0]), scores["dense"]+scores["sparse"]+scores["tree_nav"]) {
		t.Fatal(scores, result[0].MetaData)
	}
	fallback := DeduplicateFusedDocuments(fuseWithTree(dense, sparse, nil, 0.9, cfg))
	if len(fallback) != 1 || readMetadataString(fallback[0], "fusion_strategy") != "minmax_v1" {
		t.Fatal(fallback)
	}
}
