package domain

import "time"
import policy "interview-agents/internal/contexts/retrieval/domain"

// CitationTarget 表示评估用例期望命中的引用目标，支持按 chunkID、文档ID、文件名多维匹配。
type CitationTarget struct {
	DocumentID uint64 `json:"document_id,omitempty"`
	ChunkID    string `json:"chunk_id,omitempty"`
	FileName   string `json:"file_name,omitempty"`
}

func (p StrategyProfile) validateRetrievalMode() error {
	_, _, err := policy.ResolveRetrievalMode(policy.StrategyProfileSpec{}, p.RetrievalMode)
	return err
}

// DatasetBundle 包装数据集版本信息与用例列表，用于导入/导出场景。
type DatasetBundle struct {
	DatasetVersion string        `json:"dataset_version,omitempty"`
	Description    string        `json:"description,omitempty"`
	Cases          []DatasetCase `json:"cases"`
}

// ProfileBundle 包装策略版本信息与策略列表。
type ProfileBundle struct {
	ProfileVersion string            `json:"profile_version,omitempty"`
	Description    string            `json:"description,omitempty"`
	Profiles       []StrategyProfile `json:"profiles"`
}

// DatasetCase 表示单条评估用例，承载查询、期望结果、引用目标等评估输入。
type DatasetCase struct {
	RetrievalMode               string         `json:"retrieval_mode,omitempty"`
	EnableTreeNavigation        *bool          `json:"enable_tree_navigation,omitempty"`
	TenantID                    uint64         `json:"tenant_id,omitempty"`
	Bucket                      string         `json:"bucket,omitempty"`
	AnchorQuotes                []AnchorTarget `json:"anchor_quotes,omitempty"`
	CrossChunkAnchors           []AnchorTarget `json:"cross_chunk_anchors,omitempty"`
	MetadataFilter              map[string]any `json:"metadata_filter,omitempty"`
	evidence                    []anchorMatch
	ID                          string           `json:"id"`
	Question                    string           `json:"question,omitempty"`
	Query                       string           `json:"query"`
	Context                     string           `json:"context,omitempty"`
	GroundTruth                 string           `json:"ground_truth,omitempty"`
	TopK                        int              `json:"top_k"`
	RelevantIDs                 []string         `json:"relevant_ids"`
	CitationTargets             []CitationTarget `json:"citation_targets,omitempty"`
	QueryType                   string           `json:"query_type,omitempty"`
	Scenario                    string           `json:"scenario,omitempty"`
	ExpectedBehavior            string           `json:"expected_behavior,omitempty"`
	ExpectedPrimaryRoute        string           `json:"expected_primary_route,omitempty"`
	ExpectedParticipatingRoutes []string         `json:"expected_participating_routes,omitempty"`
	MustContainTerms            []string         `json:"must_contain_terms,omitempty"`
	Difficulty                  string           `json:"difficulty,omitempty"`
	Tags                        []string         `json:"tags,omitempty"`
	KBIDs                       []uint64         `json:"kb_ids,omitempty"`
	Collection                  string           `json:"collection,omitempty"`
	Notes                       string           `json:"notes,omitempty"`
}

// StrategyProfile 描述一次评估运行中检索策略的完整配置。
type StrategyProfile struct {
	RetrievalMode               string  `json:"retrieval_mode,omitempty"`
	EnableTreeNavigation        *bool   `json:"enable_tree_navigation,omitempty"`
	DomainProfile               string  `json:"strategy_profile,omitempty"`
	SkipRerank                  bool    `json:"skip_rerank,omitempty"`
	Name                        string  `json:"name"`
	Label                       string  `json:"label,omitempty"`
	Family                      string  `json:"family,omitempty"`
	SplitStrategy               string  `json:"split_strategy,omitempty"`
	SplitVersion                string  `json:"split_version,omitempty"`
	EmbeddingBuildStrategy      string  `json:"embedding_build_strategy,omitempty"`
	ContextVersion              string  `json:"context_version,omitempty"`
	ContextualEmbeddingEnabled  bool    `json:"contextual_embedding_enabled,omitempty"`
	ContextualEmbeddingStrategy string  `json:"contextual_embedding_strategy,omitempty"`
	SemanticSecondarySplit      bool    `json:"semantic_secondary_split_enabled,omitempty"`
	SemanticBreakpointMethod    string  `json:"semantic_breakpoint_method,omitempty"`
	AgenticChunkingEnabled      bool    `json:"agentic_chunking_enabled,omitempty"`
	AgenticChunkingMode         string  `json:"agentic_chunking_mode,omitempty"`
	FusionStrategy              string  `json:"fusion_strategy,omitempty"`
	RRFK                        int     `json:"rrf_k,omitempty"`
	RRFDenseWeight              float64 `json:"rrf_dense_weight,omitempty"`
	RRFSparseWeight             float64 `json:"rrf_sparse_weight,omitempty"`
	Notes                       string  `json:"notes,omitempty"`
	Baseline                    bool    `json:"baseline,omitempty"`
	Candidate                   bool    `json:"candidate,omitempty"`
	Mode                        string  `json:"mode"`
	EnableQueryRewrite          bool    `json:"enable_query_rewrite,omitempty"`
	EnableDynamicTopK           bool    `json:"enable_dynamic_topk,omitempty"`
	EnableAdvancedRerank        bool    `json:"enable_advanced_rerank,omitempty"`
	EnableParentChildRetrieval  bool    `json:"enable_parent_child_retrieval,omitempty"`
	EnableStrategicTopK         bool    `json:"enable_strategic_topk,omitempty"`
	EnableEvidenceRefusal       bool    `json:"enable_evidence_refusal,omitempty"`
	EnableCitationConsistency   bool    `json:"enable_citation_consistency,omitempty"`
	EnableDomainTerms           bool    `json:"enable_domain_terms,omitempty"`
	EnableRouteSpecificRewrite  bool    `json:"enable_route_specific_rewrite,omitempty"`
	EnableModelAssistedRewrite  bool    `json:"enable_model_assisted_rewrite,omitempty"`
	CandidateTopK               int     `json:"candidate_top_k,omitempty"`
	DenseWeight                 float64 `json:"dense_weight,omitempty"`
	SparseWeight                float64 `json:"sparse_weight,omitempty"`
	MinTopK                     int     `json:"min_top_k,omitempty"`
	MaxTopK                     int     `json:"max_top_k,omitempty"`
	TokenBudget                 int     `json:"token_budget,omitempty"`
	MinAnswerChunks             int     `json:"min_answer_chunks,omitempty"`
	RewriteMaxExpansions        int     `json:"rewrite_max_expansions,omitempty"`
	RerankTimeoutMS             int     `json:"rerank_timeout_ms,omitempty"`
	RerankModel                 string  `json:"rerank_model,omitempty"`
	ParentChildFillStrategy     string  `json:"parent_child_fill_strategy,omitempty"`
	ParentChildWindowSize       int     `json:"parent_child_window_size,omitempty"`
	ParentChildMaxTokens        int     `json:"parent_child_max_tokens,omitempty"`
	StrategicTopKMinK           int     `json:"strategic_topk_min_k,omitempty"`
	StrategicTopKMaxK           int     `json:"strategic_topk_max_k,omitempty"`
	StrategicTopKBudgetRatio    float64 `json:"strategic_topk_budget_ratio,omitempty"`
	EvidenceMinRerankScore      float64 `json:"evidence_min_rerank_score,omitempty"`
	EvidenceMinDensity          float64 `json:"evidence_min_density,omitempty"`
	EvidenceMinCitationCoverage float64 `json:"evidence_min_citation_coverage,omitempty"`
	CitationCheckThreshold      float64 `json:"citation_check_threshold,omitempty"`
	CitationCheckVersion        string  `json:"citation_check_version,omitempty"`
	DomainTermTimeoutMS         int     `json:"domain_term_timeout_ms,omitempty"`
	ModelRewriteTimeoutMS       int     `json:"model_rewrite_timeout_ms,omitempty"`
	ModelRewriteShadowRatio     float64 `json:"model_rewrite_shadow_ratio,omitempty"`
}

// RetrievedItem 表示一次检索返回的单条结果，携带引用信息与原始元数据。
type RetrievedItem struct {
	ResultID  string
	Score     float64
	Citation  CitationTarget
	Route     string
	Source    map[string]interface{}
	RawFields map[string]interface{}
}

// SearchOutcome 表示一次检索的完整输出，包括结果列表与各类路由/改写统计。
type SearchOutcome struct {
	policy.AgenticMetrics
	policy.TreeNavMetrics
	Items                 []RetrievedItem
	Refused               bool
	RefusalReason         string
	CitationSupportScore  float64
	ContextualRecallGain  float64
	ChunkPurity           float64
	ChunkSelfContained    float64
	IngestLatencyMS       float64
	EmbeddingTextLength   int
	ChunksPerDocument     int
	ParentFillCount       int
	RewriteApplied        bool
	ModelRewriteApplied   bool
	DenseHits             int
	SparseHits            int
	DenseParticipation    int
	SparseParticipation   int
	PrimaryDenseCount     int
	PrimarySparseCount    int
	DualRouteFinalCount   int
	EmptyReason           string
	DenseContribution     int
	SparseContribution    int
	SparseCandidateBefore int
	SparseCandidateAfter  int
}

// QueryMetrics 表示单条查询的完整评估指标。
type QueryMetrics struct {
	policy.AgenticMetrics
	policy.TreeNavMetrics
	Bucket                      string            `json:"bucket"`
	FilterChecked               int               `json:"filter_checked"`
	FilterViolations            int               `json:"filter_violations"`
	Window                      *WindowComparison `json:"window,omitempty"`
	QueryID                     string            `json:"query_id"`
	Query                       string            `json:"query"`
	QueryType                   string            `json:"query_type,omitempty"`
	Tags                        []string          `json:"tags,omitempty"`
	TopK                        int               `json:"top_k"`
	Latency                     time.Duration     `json:"latency"`
	RecallAtK                   float64           `json:"recall_at_k"`
	MRR                         float64           `json:"mrr"`
	NDCG                        float64           `json:"ndcg"`
	CitationAccuracy            float64           `json:"citation_accuracy"`
	CitationPrecision           float64           `json:"citation_precision"`
	CitationRecall              float64           `json:"citation_recall"`
	LongDocCompleteness         float64           `json:"long_doc_completeness"`
	ContextualRecallGain        float64           `json:"contextual_recall_gain"`
	ChunkPurity                 float64           `json:"chunk_purity"`
	ChunkSelfContainedRate      float64           `json:"chunk_self_contained_rate"`
	IngestLatencyMS             float64           `json:"ingest_latency_ms"`
	EmbeddingTextLength         int               `json:"embedding_text_length"`
	ChunksPerDocument           int               `json:"chunks_per_document"`
	Refused                     bool              `json:"refused"`
	RefusalReason               string            `json:"refusal_reason,omitempty"`
	RefusalExpected             bool              `json:"refusal_expected"`
	RefusalCorrect              bool              `json:"refusal_correct"`
	RefusalFalsePositive        bool              `json:"refusal_false_positive"`
	ParentFillCount             int               `json:"parent_fill_count"`
	RewriteApplied              bool              `json:"rewrite_applied"`
	ModelRewriteApplied         bool              `json:"model_rewrite_applied"`
	ExpectedPrimaryRoute        string            `json:"expected_primary_route,omitempty"`
	ExpectedParticipatingRoutes []string          `json:"expected_participating_routes,omitempty"`
	MustContainTerms            []string          `json:"must_contain_terms,omitempty"`
	DenseHits                   int               `json:"dense_hits"`
	SparseHits                  int               `json:"sparse_hits"`
	DenseParticipation          int               `json:"dense_participation"`
	SparseParticipation         int               `json:"sparse_participation"`
	PrimaryDenseCount           int               `json:"primary_dense_count"`
	PrimarySparseCount          int               `json:"primary_sparse_count"`
	DualRouteFinalCount         int               `json:"dual_route_final_count"`
	PrimaryRoute                string            `json:"primary_route,omitempty"`
	EmptyResult                 bool              `json:"empty_result"`
	EmptyReason                 string            `json:"empty_reason,omitempty"`
	DenseContribution           int               `json:"dense_contribution"`
	SparseContribution          int               `json:"sparse_contribution"`
	SparseCandidateBefore       int               `json:"sparse_candidate_before_bm25"`
	SparseCandidateAfter        int               `json:"sparse_candidate_after_bm25"`
	ResultIDs                   []string          `json:"result_ids"`
	RelevantIDs                 []string          `json:"relevant_ids"`
	CitationTargets             []CitationTarget  `json:"citation_targets,omitempty"`
	RetrievalMetricsApplicable  bool              `json:"retrieval_metrics_applicable"`
	CitationMetricsApplicable   bool              `json:"citation_metrics_applicable"`
}

// MetricApplicability 表示聚合指标的适用样本范围。
type MetricApplicability struct {
	ApplicableCount int `json:"applicable_count"`
	TotalCount      int `json:"total_count"`
}

// AggregateMetrics 表示一组查询的聚合指标。
type AggregateMetrics struct {
	RefusalAccuracy             float64                        `json:"refusal_accuracy"`
	FalseRefusalRate            float64                        `json:"false_refusal_rate"`
	MetadataFilterViolationRate float64                        `json:"metadata_filter_violation_rate"`
	RecallAtK                   float64                        `json:"recall_at_k"`
	MRR                         float64                        `json:"mrr"`
	NDCG                        float64                        `json:"ndcg"`
	CitationAccuracy            float64                        `json:"citation_accuracy"`
	CitationPrecision           float64                        `json:"citation_precision"`
	CitationRecall              float64                        `json:"citation_recall"`
	LongDocCompleteness         float64                        `json:"long_doc_completeness"`
	ContextualRecallGain        float64                        `json:"contextual_recall_gain"`
	ChunkPurity                 float64                        `json:"chunk_purity"`
	ChunkSelfContainedRate      float64                        `json:"chunk_self_contained_rate"`
	EvidenceRefusalRate         float64                        `json:"evidence_refusal_rate"`
	RefusalFalsePositiveRate    float64                        `json:"refusal_false_positive_rate"`
	ParentFillGain              float64                        `json:"parent_fill_gain"`
	RewriteAppliedRate          float64                        `json:"rewrite_applied_rate"`
	ModelRewriteRate            float64                        `json:"model_rewrite_rate"`
	DenseHitRate                float64                        `json:"dense_hit_rate"`
	SparseHitRate               float64                        `json:"sparse_hit_rate"`
	DenseParticipationRate      float64                        `json:"dense_participation_rate"`
	SparseParticipationRate     float64                        `json:"sparse_participation_rate"`
	PrimaryDenseRate            float64                        `json:"primary_dense_rate"`
	PrimarySparseRate           float64                        `json:"primary_sparse_rate"`
	DualRouteRate               float64                        `json:"dual_route_rate"`
	EmptyRate                   float64                        `json:"empty_rate"`
	DenseRouteContribution      float64                        `json:"dense_route_contribution"`
	SparseRouteContribution     float64                        `json:"sparse_route_contribution"`
	IngestP95MS                 float64                        `json:"ingest_p95_ms"`
	AvgEmbeddingTextLength      float64                        `json:"avg_embedding_text_length"`
	P95EmbeddingTextLength      float64                        `json:"p95_embedding_text_length"`
	AvgChunksPerDocument        float64                        `json:"avg_chunks_per_document"`
	P95ChunksPerDocument        float64                        `json:"p95_chunks_per_document"`
	P50LatencyMS                float64                        `json:"p50_latency_ms"`
	P95LatencyMS                float64                        `json:"p95_latency_ms"`
	AvgLatencyMS                float64                        `json:"avg_latency_ms"`
	TotalLatency                time.Duration                  `json:"total_latency"`
	Applicability               map[string]MetricApplicability `json:"applicability"`
}

// StrategyResult 表示单个策略的完整评估结果。
type StrategyResult struct {
	Buckets  []BucketSummary  `json:"buckets,omitempty"`
	Strategy StrategyProfile  `json:"strategy"`
	Metrics  AggregateMetrics `json:"metrics"`
	Queries  []QueryMetrics   `json:"queries"`
}

// StrategyDelta 表示相邻策略之间的指标差异。
type StrategyDelta struct {
	Strategy                  string  `json:"strategy"`
	FusionStrategy            string  `json:"fusion_strategy,omitempty"`
	ComparedTo                string  `json:"compared_to"`
	ComparedToFusionStrategy  string  `json:"compared_to_fusion_strategy,omitempty"`
	RecallDelta               float64 `json:"recall_delta"`
	MRRDelta                  float64 `json:"mrr_delta"`
	NDCGDelta                 float64 `json:"ndcg_delta"`
	CitationAccuracyDelta     float64 `json:"citation_accuracy_delta"`
	CitationPrecisionDelta    float64 `json:"citation_precision_delta"`
	CitationRecallDelta       float64 `json:"citation_recall_delta"`
	LongDocCompletenessDelta  float64 `json:"long_doc_completeness_delta"`
	ContextualRecallGainDelta float64 `json:"contextual_recall_gain_delta"`
	ChunkPurityDelta          float64 `json:"chunk_purity_delta"`
	ChunkSelfContainedDelta   float64 `json:"chunk_self_contained_rate_delta"`
	ParentFillGainDelta       float64 `json:"parent_fill_gain_delta"`
	RefusalFalsePositiveDelta float64 `json:"refusal_false_positive_delta"`
	DenseHitRateDelta         float64 `json:"dense_hit_rate_delta"`
	SparseHitRateDelta        float64 `json:"sparse_hit_rate_delta"`
	DenseParticipationDelta   float64 `json:"dense_participation_delta"`
	SparseParticipationDelta  float64 `json:"sparse_participation_delta"`
	PrimaryDenseRateDelta     float64 `json:"primary_dense_rate_delta"`
	PrimarySparseRateDelta    float64 `json:"primary_sparse_rate_delta"`
	EmptyRateDelta            float64 `json:"empty_rate_delta"`
	IngestP95DeltaMS          float64 `json:"ingest_p95_delta_ms"`
	IngestP95DeltaRatio       float64 `json:"ingest_p95_delta_ratio"`
	AvgEmbeddingLengthDelta   float64 `json:"avg_embedding_text_length_delta"`
	P95EmbeddingLengthDelta   float64 `json:"p95_embedding_text_length_delta"`
	AvgChunksPerDocDelta      float64 `json:"avg_chunks_per_document_delta"`
	P95ChunksPerDocDelta      float64 `json:"p95_chunks_per_document_delta"`
	P95LatencyDeltaMS         float64 `json:"p95_latency_delta_ms"`
}

// ComparisonSummary 表示基线与候选策略的对比汇总。
type ComparisonSummary struct {
	Baseline                     string                         `json:"baseline"`
	Candidate                    string                         `json:"candidate"`
	BaselineFusionStrategy       string                         `json:"baseline_fusion_strategy,omitempty"`
	CandidateFusionStrategy      string                         `json:"candidate_fusion_strategy,omitempty"`
	RecallDelta                  float64                        `json:"recall_delta"`
	MRRDelta                     float64                        `json:"mrr_delta"`
	NDCGDelta                    float64                        `json:"ndcg_delta"`
	CitationAccuracyDelta        float64                        `json:"citation_accuracy_delta"`
	CitationPrecisionDelta       float64                        `json:"citation_precision_delta"`
	CitationRecallDelta          float64                        `json:"citation_recall_delta"`
	LongDocCompletenessDelta     float64                        `json:"long_doc_completeness_delta"`
	ContextualRecallGainDelta    float64                        `json:"contextual_recall_gain_delta"`
	ChunkPurityDelta             float64                        `json:"chunk_purity_delta"`
	ChunkSelfContainedDelta      float64                        `json:"chunk_self_contained_rate_delta"`
	ParentFillGainDelta          float64                        `json:"parent_fill_gain_delta"`
	EvidenceRefusalRateDelta     float64                        `json:"evidence_refusal_rate_delta"`
	RefusalFalsePositiveRate     float64                        `json:"refusal_false_positive_rate"`
	RewriteGainDelta             float64                        `json:"rewrite_gain_delta"`
	DenseRouteContributionDelta  float64                        `json:"dense_route_contribution_delta"`
	SparseRouteContributionDelta float64                        `json:"sparse_route_contribution_delta"`
	DenseHitRateDelta            float64                        `json:"dense_hit_rate_delta"`
	SparseHitRateDelta           float64                        `json:"sparse_hit_rate_delta"`
	DenseParticipationRateDelta  float64                        `json:"dense_participation_rate_delta"`
	SparseParticipationRateDelta float64                        `json:"sparse_participation_rate_delta"`
	PrimaryDenseRateDelta        float64                        `json:"primary_dense_rate_delta"`
	PrimarySparseRateDelta       float64                        `json:"primary_sparse_rate_delta"`
	EmptyRateDelta               float64                        `json:"empty_rate_delta"`
	IngestP95DeltaMS             float64                        `json:"ingest_p95_delta_ms"`
	IngestP95DeltaRatio          float64                        `json:"ingest_p95_delta_ratio"`
	AvgEmbeddingLengthDelta      float64                        `json:"avg_embedding_text_length_delta"`
	P95EmbeddingLengthDelta      float64                        `json:"p95_embedding_text_length_delta"`
	AvgChunksPerDocDelta         float64                        `json:"avg_chunks_per_document_delta"`
	P95ChunksPerDocDelta         float64                        `json:"p95_chunks_per_document_delta"`
	P95LatencyDeltaMS            float64                        `json:"p95_latency_delta_ms"`
	P95LatencyDeltaRatio         float64                        `json:"p95_latency_delta_ratio"`
	CandidateModelRewrite        bool                           `json:"candidate_model_rewrite"`
	Applicability                map[string]MetricApplicability `json:"applicability"`
}

// GateThresholds 定义质量门各项阈值。
type GateThresholds struct {
	MinRecallDelta               float64 `json:"min_recall_delta"`
	MinMRRDelta                  float64 `json:"min_mrr_delta"`
	MinNDCGDelta                 float64 `json:"min_ndcg_delta"`
	MinCitationAccuracyDelta     float64 `json:"min_citation_accuracy_delta"`
	MinCitationPrecisionDelta    float64 `json:"min_citation_precision_delta"`
	MinCitationRecallDelta       float64 `json:"min_citation_recall_delta"`
	MinContextualRecallGainDelta float64 `json:"min_contextual_recall_gain_delta"`
	MinChunkPurityDelta          float64 `json:"min_chunk_purity_delta"`
	MinChunkSelfContainedDelta   float64 `json:"min_chunk_self_contained_rate_delta"`
	MinParentFillGainDelta       float64 `json:"min_parent_fill_gain_delta"`
	MaxP95LatencyRegressionMS    float64 `json:"max_p95_latency_regression_ms"`
	MaxP95LatencyRegressionRatio float64 `json:"max_p95_latency_regression_ratio"`
	MaxIngestP95RegressionMS     float64 `json:"max_ingest_p95_regression_ms"`
	MaxIngestP95RegressionRatio  float64 `json:"max_ingest_p95_regression_ratio"`
	MaxAvgEmbeddingLengthDelta   float64 `json:"max_avg_embedding_text_length_delta"`
	MaxP95EmbeddingLengthDelta   float64 `json:"max_p95_embedding_text_length_delta"`
	MaxAvgChunksPerDocDelta      float64 `json:"max_avg_chunks_per_document_delta"`
	MaxP95ChunksPerDocDelta      float64 `json:"max_p95_chunks_per_document_delta"`
	MaxRefusalFalsePositiveRate  float64 `json:"max_refusal_false_positive_rate"`
	MinRewriteGainDelta          float64 `json:"min_rewrite_gain_delta"`
}

// GateCheck 表示质量门单条检查结果。
type GateCheck struct {
	Name            string  `json:"name"`
	Actual          float64 `json:"actual"`
	Expected        float64 `json:"expected"`
	Passed          bool    `json:"passed"`
	Status          string  `json:"status"`
	Direction       string  `json:"direction"`
	ApplicableCount int     `json:"applicable_count"`
	TotalCount      int     `json:"total_count"`
	Message         string  `json:"message"`
}

// GateResult 表示质量门整体判定结果。
type GateResult struct {
	Passed     bool           `json:"passed"`
	Thresholds GateThresholds `json:"thresholds"`
	Checks     []GateCheck    `json:"checks"`
}

// ReportConclusion 汇总报告首屏所需的质量结论与后续动作。
type ReportConclusion struct {
	Status          string   `json:"status"`
	Conclusive      bool     `json:"conclusive"`
	Improvement     string   `json:"improvement"`
	ReleaseDecision string   `json:"release_decision"`
	Summary         string   `json:"summary"`
	Regressions     []string `json:"regressions"`
	NextActions     []string `json:"next_actions"`
}

// Report 表示一次完整评估运行的报告。
type Report struct {
	RunID          string            `json:"run_id"`
	DatasetSize    int               `json:"dataset_size"`
	DatasetVersion string            `json:"dataset_version,omitempty"`
	ProfileVersion string            `json:"profile_version,omitempty"`
	GeneratedAt    time.Time         `json:"generated_at"`
	FusionStrategy string            `json:"fusion_strategy,omitempty"`
	Results        []StrategyResult  `json:"results"`
	Contribution   []StrategyDelta   `json:"contribution"`
	Comparison     ComparisonSummary `json:"comparison"`
	Gate           GateResult        `json:"gate"`
	Conclusion     ReportConclusion  `json:"conclusion"`
	Baseline       string            `json:"baseline"`
	Candidate      string            `json:"candidate"`
}
