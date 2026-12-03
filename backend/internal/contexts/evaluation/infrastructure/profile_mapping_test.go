package infrastructure

import (
	"path/filepath"
	"testing"
	"time"

	"interview-agents/internal/config"
	"interview-agents/internal/contexts/evaluation/domain"
	"interview-agents/internal/milvus"
	"interview-agents/internal/milvus/native"
	"interview-agents/internal/milvus/retrieval"

	"github.com/cloudwego/eino/schema"
)

// TestResolveProfileConfigMapsMinMaxAndRRF 验证 MinMax 与 RRF 映射到不同的真实 Fusion 配置。
func TestResolveProfileConfigMapsMinMaxAndRRF(t *testing.T) {
	cfg := testEvaluationConfig()

	minmax, err := resolveProfileConfig(cfg, domain.StrategyProfile{
		Name:           "minmax",
		Mode:           domain.ProfileModeHybrid,
		FusionStrategy: domain.FusionStrategyMinMaxV1,
		DenseWeight:    0.6,
		SparseWeight:   0.4,
	})
	if err != nil {
		t.Fatalf("resolveProfileConfig(minmax) error = %v", err)
	}
	rrf, err := resolveProfileConfig(cfg, domain.StrategyProfile{
		Name:            "rrf",
		Mode:            domain.ProfileModeHybrid,
		FusionStrategy:  domain.FusionStrategyRRFV1,
		RRFK:            42,
		RRFDenseWeight:  0.55,
		RRFSparseWeight: 0.45,
	})
	if err != nil {
		t.Fatalf("resolveProfileConfig(rrf) error = %v", err)
	}

	if minmax.hybrid.FusionStrategy != domain.FusionStrategyMinMaxV1 {
		t.Fatalf("minmax fusion = %q", minmax.hybrid.FusionStrategy)
	}
	if rrf.hybrid.FusionStrategy != domain.FusionStrategyRRFV1 {
		t.Fatalf("rrf fusion = %q", rrf.hybrid.FusionStrategy)
	}
	if rrf.hybrid.RRFK != 42 || rrf.hybrid.RRFDenseWeight != 0.55 || rrf.hybrid.RRFSparseWeight != 0.45 {
		t.Fatalf("rrf config = %+v", rrf.hybrid)
	}
}

// TestResolvedFusionConfigChangesExecutionBehavior 验证映射后的配置会驱动不同 Fusion 算法。
func TestResolvedFusionConfigChangesExecutionBehavior(t *testing.T) {
	cfg := testEvaluationConfig()
	minmax, err := resolveProfileConfig(cfg, domain.StrategyProfile{
		Name:           "minmax",
		Mode:           domain.ProfileModeHybrid,
		FusionStrategy: domain.FusionStrategyMinMaxV1,
	})
	if err != nil {
		t.Fatalf("resolveProfileConfig(minmax) error = %v", err)
	}
	rrf, err := resolveProfileConfig(cfg, domain.StrategyProfile{
		Name:           "rrf",
		Mode:           domain.ProfileModeHybrid,
		FusionStrategy: domain.FusionStrategyRRFV1,
		RRFK:           60,
	})
	if err != nil {
		t.Fatalf("resolveProfileConfig(rrf) error = %v", err)
	}

	dense := []*schema.Document{{
		ID: "dense-1",
		MetaData: map[string]interface{}{
			"chunk_id":    "dense-1",
			"dense_score": 0.9,
		},
	}}
	sparse := []*schema.Document{{
		ID: "sparse-1",
		MetaData: map[string]interface{}{
			"chunk_id":     "sparse-1",
			"sparse_score": 0.8,
		},
	}}

	minmaxResult := retrieval.FuseRouteCandidates(dense, sparse, retrieval.FusionConfig{
		FusionStrategy: minmax.hybrid.FusionStrategy,
		DenseWeight:    minmax.hybrid.DenseWeight,
		SparseWeight:   minmax.hybrid.SparseWeight,
	})
	rrfResult := retrieval.FuseRouteCandidates(dense, sparse, retrieval.FusionConfig{
		FusionStrategy:  rrf.hybrid.FusionStrategy,
		RRFK:            rrf.hybrid.RRFK,
		RRFDenseWeight:  rrf.hybrid.RRFDenseWeight,
		RRFSparseWeight: rrf.hybrid.RRFSparseWeight,
	})

	if len(minmaxResult) == 0 || minmaxResult[0].FusionStrategy != domain.FusionStrategyMinMaxV1 {
		t.Fatalf("minmax result = %+v", minmaxResult)
	}
	if len(rrfResult) == 0 || rrfResult[0].FusionStrategy != domain.FusionStrategyRRFV1 {
		t.Fatalf("rrf result = %+v", rrfResult)
	}
	if _, ok := rrfResult[0].Doc.MetaData["rrf_score"]; !ok {
		t.Fatalf("rrf metadata = %+v, want rrf_score", rrfResult[0].Doc.MetaData)
	}
	if _, ok := minmaxResult[0].Doc.MetaData["rrf_score"]; ok {
		t.Fatalf("minmax metadata unexpectedly contains rrf_score: %+v", minmaxResult[0].Doc.MetaData)
	}
}

// TestResolveProfileConfigMapsAdvancedCapabilities 验证高级检索字段进入统一有效配置。
func TestResolveProfileConfigMapsAdvancedCapabilities(t *testing.T) {
	cfg := testEvaluationConfig()
	resolved, err := resolveProfileConfig(cfg, domain.StrategyProfile{
		Name:                        "advanced",
		Mode:                        domain.ProfileModeHybrid,
		EnableQueryRewrite:          true,
		EnableDomainTerms:           true,
		EnableRouteSpecificRewrite:  true,
		EnableModelAssistedRewrite:  true,
		EnableDynamicTopK:           true,
		EnableStrategicTopK:         true,
		EnableAdvancedRerank:        true,
		EnableParentChildRetrieval:  true,
		EnableEvidenceRefusal:       true,
		EnableCitationConsistency:   true,
		CandidateTopK:               12,
		StrategicTopKMinK:           3,
		StrategicTopKMaxK:           9,
		StrategicTopKBudgetRatio:    0.7,
		ParentChildFillStrategy:     "section_window",
		ParentChildWindowSize:       2,
		ParentChildMaxTokens:        900,
		EvidenceMinRerankScore:      0.3,
		EvidenceMinDensity:          0.4,
		EvidenceMinCitationCoverage: 0.5,
		CitationCheckThreshold:      0.8,
		CitationCheckVersion:        "v2",
		ModelRewriteShadowRatio:     0.25,
	})
	if err != nil {
		t.Fatalf("resolveProfileConfig() error = %v", err)
	}

	if !resolved.hybrid.DynamicTopK.StrategicEnabled || resolved.hybrid.DynamicTopK.StrategicMinTopK != 3 {
		t.Fatalf("dynamic topk config = %+v", resolved.hybrid.DynamicTopK)
	}
	if !resolved.hybrid.ParentChild.Enabled || resolved.hybrid.ParentChild.WindowSize != 2 {
		t.Fatalf("parent child config = %+v", resolved.hybrid.ParentChild)
	}
	if !resolved.hybrid.EvidenceGate.Enabled || resolved.hybrid.EvidenceGate.MinEvidenceDensity != 0.4 {
		t.Fatalf("evidence config = %+v", resolved.hybrid.EvidenceGate)
	}
	if !resolved.hybrid.CitationCheck.Enabled || resolved.hybrid.CitationCheck.Version != "v2" {
		t.Fatalf("citation config = %+v", resolved.hybrid.CitationCheck)
	}
	if resolved.rewrite == nil || !resolved.rewrite.EnableModelAssistedRewrite || resolved.rewrite.ModelRewriteShadowRatio != 0.25 {
		t.Fatalf("rewrite config = %+v", resolved.rewrite)
	}
	if !resolved.advancedRerank || resolved.rerankTimeout != 1500*time.Millisecond {
		t.Fatalf("rerank config: enabled=%v timeout=%s", resolved.advancedRerank, resolved.rerankTimeout)
	}
}

// TestExistingProfileBundlesRemainValid 验证现有检索与切分 Profile 文件保持兼容。
func TestExistingProfileBundlesRemainValid(t *testing.T) {
	files := []string{
		"retrieval_strategy_profiles.phase2.non_rrf.json",
		"chunking_strategy_profiles.example.json",
	}
	for _, name := range files {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join("..", "..", "..", "..", "scripts", "evaluation", name)
			bundle, err := LoadProfileBundle(path)
			if err != nil {
				t.Fatalf("LoadProfileBundle() error = %v", err)
			}
			if err := domain.ValidateStrategyProfiles(bundle.Profiles); err != nil {
				t.Fatalf("ValidateStrategyProfiles() error = %v", err)
			}
		})
	}
}

func testEvaluationConfig() *config.Config {
	return &config.Config{
		Milvus: config.MilvusConfig{TopK: 5},
		RAG: config.RAGConfig{
			Phase2: config.RAGPhase2Config{
				HybridDenseWeight:    0.7,
				HybridSparseWeight:   0.3,
				FusionStrategy:       domain.FusionStrategyMinMaxV1,
				RRFK:                 60,
				RRFDenseWeight:       0.7,
				RRFSparseWeight:      0.3,
				CandidateTopK:        10,
				MinTopK:              2,
				MaxTopK:              10,
				TokenBudget:          2000,
				MinAnswerChunks:      2,
				RewriteMaxExpansions: 3,
				RerankTimeoutMS:      1500,
				RerankModel:          "test-reranker",
			},
			Phase3: config.RAGPhase3Config{
				ParentChildFillStrategy:     "section_window",
				ParentChildWindowSize:       1,
				ParentChildMaxTokens:        1200,
				StrategicTopKMinK:           2,
				StrategicTopKMaxK:           8,
				StrategicTopKBudgetRatio:    0.6,
				EvidenceMinRerankScore:      0.2,
				EvidenceMinDensity:          0.3,
				EvidenceMinCitationCoverage: 0.4,
				CitationCheckThreshold:      0.7,
				CitationCheckVersion:        "v1",
				DomainTermTimeoutMS:         200,
				ModelRewriteTimeoutMS:       500,
				ModelRewriteShadowRatio:     0.1,
			},
		},
	}
}

func TestPublicSparseRequiresNative(t *testing.T) {
	cfg := config.DefaultBM25Config()
	sparse := &retrieval.SparseRetrieverConfig{}
	mgr := &milvus.MilvusManager{}
	if err := configurePublicSparse(sparse, mgr, cfg); err == nil {
		t.Fatal("原生客户端缺失应当失败")
	}
	mgr.Native = &native.Client{}
	if err := configurePublicSparse(sparse, mgr, cfg); err != nil {
		t.Fatal(err)
	}
	if sparse.Native != mgr.Native || sparse.BM25.FallbackToLegacyLike || !sparse.BM25.Enabled {
		t.Fatal("公开基准不能回退 LIKE")
	}
}
