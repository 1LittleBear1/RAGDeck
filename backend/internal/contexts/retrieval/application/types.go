package application

import (
	"strings"

	"interview-agents/internal/contexts/retrieval/domain"

	"github.com/cloudwego/eino/schema"
)

// SearchMetrics 检索阶段的可观测性指标，作为 application 层 ACL 类型，
// 隔离 handler 对 internal/milvus/retrieval 的直接依赖。
// 字段与 retrieval.SearchMetrics 保持一一对应，由 infrastructure adapter 做转换。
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

// SearchDocument 复用真实检索引擎已经使用的文档载体。
type SearchDocument = schema.Document

// ConfirmVisibleEvidence 在调用者完成引用鉴权后提交不可变快照；拒答或部分可见时丢弃。
func (r *SearchResult) ConfirmVisibleEvidence(accepted bool) {
	if r != nil && r.confirmCache != nil {
		confirm := r.confirmCache
		r.confirmCache = nil
		if accepted {
			confirm()
		}
	}
}

// SearchResult 携带候选文档、本轮指标和调试信息。
type SearchResult struct {
	confirmCache func()
	Documents    []*schema.Document
	Metrics      SearchMetrics
	Debug        *DebugTrace
}

// RetrieveOptions 检索选项，作为 application 层 ACL 类型。
type RetrieveOptions struct {
	EnableTreeNavigation  *bool
	TreeFilter            domain.CompiledMetadataFilter
	StrategyProfile       string
	StrategyProfileSource string
	MetadataFilterExpr    string
	MetadataFilterDigest  string
	MetadataFilterFields  []string
	DenseWeightOverride   float64
	SparseWeightOverride  float64
	DynamicTopKOverride   *DynamicTopKConfig
	EvidenceGateOverride  *EvidenceGateConfig
	Language              DocumentLanguage
	Category              DocumentCategory
	Expr                  string
	TenantID              uint64
	AllowedKBIDs          []uint64
	TopK                  int
	CandidateTopK         int
	Database              string
	Collection            string
	RequestID             string
	KBScope               string
	ActiveGlobalKBID      uint64
	OriginalQuery         string
	RewriteQuery          string
	FinalQuery            string
	RewriteStrategy       string
	RewriteApplied        bool
	QueryType             string
	ForceRewriteOff       bool
	ExperimentID          string
	StrategyVersion       string
	ReleaseID             string
}

// DocumentLanguage 文档语言类型。
type DocumentLanguage string

const (
	LanguageGolang     DocumentLanguage = "golang"
	LanguageJava       DocumentLanguage = "java"
	LanguageMiddleware DocumentLanguage = "middleware"
)

// DocumentCategory 文档分类类型。
type DocumentCategory string

const (
	CategorySpecialized   DocumentCategory = "专项"
	CategoryComprehensive DocumentCategory = "综合"
	CategoryBasic         DocumentCategory = "基础"
)

// DynamicTopKConfig 定义请求级 TopK 与预算参数。
type DynamicTopKConfig struct {
	Enabled              bool
	MinTopK              int
	MaxTopK              int
	TokenBudget          int
	MinAnswerChunks      int
	StrategicEnabled     bool
	StrategicMinTopK     int
	StrategicMaxTopK     int
	StrategicBudgetRatio float64
}

// EvidenceGateConfig 证据门控配置。
type EvidenceGateConfig struct {
	Enabled             bool
	MinRerankScore      float64
	MinEvidenceDensity  float64
	MinCitationCoverage float64
}

// EvidenceGateOutcome 证据门控评估结果。
type EvidenceGateOutcome struct {
	Result               string
	RefusalReason        string
	CitationSupportScore float64
	Error                string
}

// Refused 判断证据门控是否拒绝。
func (o EvidenceGateOutcome) Refused() bool {
	return strings.EqualFold(strings.TrimSpace(o.Result), EvidenceGateResultRefused)
}

// --- Debug Trace 类型 ---

// DebugDocument 调试文档快照。
type DebugDocument struct {
	DocumentID         uint64                 `json:"document_id,omitempty"`
	ChunkID            string                 `json:"chunk_id,omitempty"`
	ParentID           string                 `json:"parent_id,omitempty"`
	FileName           string                 `json:"file_name,omitempty"`
	Route              string                 `json:"route,omitempty"`
	Score              float64                `json:"score,omitempty"`
	RerankScore        float64                `json:"rerank_score,omitempty"`
	Content            string                 `json:"content,omitempty"`
	Collection         string                 `json:"collection,omitempty"`
	SectionTitle       string                 `json:"section_title,omitempty"`
	HierarchyPath      string                 `json:"hierarchy_path,omitempty"`
	SplitStrategy      string                 `json:"split_strategy,omitempty"`
	EmbeddingStrategy  string                 `json:"embedding_build_strategy,omitempty"`
	ContextVersion     string                 `json:"context_version,omitempty"`
	SemanticSplit      bool                   `json:"semantic_split_enabled,omitempty"`
	ContextPrefix      string                 `json:"context_prefix,omitempty"`
	OriginalChild      string                 `json:"original_child_content,omitempty"`
	ParentFillApplied  bool                   `json:"parent_fill_applied,omitempty"`
	ParentFillStrategy string                 `json:"parent_fill_strategy,omitempty"`
	ParentFillReason   string                 `json:"parent_fill_reason,omitempty"`
	Metadata           map[string]interface{} `json:"metadata,omitempty"`
}

// RouteDebugHit 路由调试命中信息。
type RouteDebugHit struct {
	Route                  string            `json:"route"`
	Query                  string            `json:"query,omitempty"`
	Hits                   []DebugDocument   `json:"hits,omitempty"`
	HitsCount              int               `json:"hits_count,omitempty"`
	ParticipationCount     int               `json:"participation_count,omitempty"`
	PrimaryCount           int               `json:"primary_count,omitempty"`
	Contribution           int               `json:"contribution"`
	SparseTerms            []string          `json:"sparse_terms,omitempty"`
	FallbackReason         string            `json:"fallback_reason,omitempty"`
	TermSources            map[string]string `json:"term_sources,omitempty"`
	DroppedTerms           map[string]string `json:"dropped_terms,omitempty"`
	PerTermCandidateCounts map[string]int    `json:"per_term_candidate_counts,omitempty"`
	CandidateCountBefore   int               `json:"candidate_count_before_bm25,omitempty"`
	CandidateCountAfter    int               `json:"candidate_count_after_bm25,omitempty"`
	LatencyMs              int64             `json:"latency_ms,omitempty"`
	Error                  string            `json:"error,omitempty"`
}

// FusionDebugInfo 融合调试信息。
type FusionDebugInfo struct {
	Before                   []DebugDocument `json:"before,omitempty"`
	After                    []DebugDocument `json:"after,omitempty"`
	DenseParticipationCount  int             `json:"dense_participation_count,omitempty"`
	SparseParticipationCount int             `json:"sparse_participation_count,omitempty"`
	DualRouteFinalCount      int             `json:"dual_route_final_count,omitempty"`
	PrimaryRouteDistribution map[string]int  `json:"primary_route_distribution,omitempty"`
}

// DedupeDebugInfo 去重调试信息。
type DedupeDebugInfo struct {
	BeforeCount int             `json:"before_count"`
	AfterCount  int             `json:"after_count"`
	Removed     []DebugDocument `json:"removed,omitempty"`
}

// RerankDebugInfo 重排调试信息。
type RerankDebugInfo struct {
	Before        []DebugDocument `json:"before,omitempty"`
	After         []DebugDocument `json:"after,omitempty"`
	RerankModel   string          `json:"rerank_model,omitempty"`
	RerankVersion string          `json:"rerank_version,omitempty"`
	Fallback      bool            `json:"fallback,omitempty"`
	Reason        string          `json:"reason,omitempty"`
}

// FilterDebugInfo 过滤调试信息。
type FilterDebugInfo struct {
	BeforeCount    int             `json:"before_count"`
	AfterCount     int             `json:"after_count"`
	Removed        []DebugDocument `json:"removed,omitempty"`
	DropReasons    map[string]int  `json:"drop_reasons,omitempty"`
	TruncateReason string          `json:"truncate_reason,omitempty"`
}

// ParentChildDebugInfo 父子补全调试信息。
type ParentChildDebugInfo struct {
	ChildHits      []DebugDocument `json:"child_hits,omitempty"`
	ParentContexts []DebugDocument `json:"parent_contexts,omitempty"`
	FallbackReason string          `json:"fallback_reason,omitempty"`
}

// DegradationDebugInfo 降级调试信息。
type DegradationDebugInfo struct {
	Enabled          bool   `json:"enabled"`
	Reason           string `json:"reason,omitempty"`
	FallbackStrategy string `json:"fallback_strategy,omitempty"`
	ErrorCode        string `json:"error_code,omitempty"`
}

// DebugTrace 完整调试链路。
type DebugTrace struct {
	domain.AgenticMetrics
	RetrievalMode string `json:"retrieval_mode,omitempty"`
	domain.TreeNavMetrics
	RouteHits      []RouteDebugHit      `json:"route_hits,omitempty"`
	Fusion         FusionDebugInfo      `json:"fusion,omitempty"`
	Dedupe         DedupeDebugInfo      `json:"dedupe,omitempty"`
	Rerank         RerankDebugInfo      `json:"rerank,omitempty"`
	Filter         FilterDebugInfo      `json:"filter,omitempty"`
	ParentChild    ParentChildDebugInfo `json:"parent_child,omitempty"`
	FinalResults   []DebugDocument      `json:"final_results,omitempty"`
	StageDurations map[string]int64     `json:"stage_durations,omitempty"`
	Degradation    DegradationDebugInfo `json:"degradation,omitempty"`
}

// --- 常量 ---

const (
	// DenseRetrieverVersion 密集检索器版本。
	DenseRetrieverVersion = "phase1-dense-v1"
	// HybridRetrieverVersion 混合检索器版本。
	HybridRetrieverVersion = "phase2-hybrid-v1"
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
	EmptyReasonAfterChildRetrieve = "Empty-After-Child-Retrieve" // 子文档召回后候选池为空
	EmptyReasonAfterParentFill    = "Empty-After-Parent-Fill"    // 父文档补全后结果为空
	EmptyReasonAfterParentBudget  = "Empty-After-Parent-Budget"  // 父文档补全超出 Token 预算
)

const (
	EvidenceGateResultDisabled     = "disabled"      // 证据门控未启用
	EvidenceGateResultPass         = "pass"          // 证据门控通过
	EvidenceGateResultRefused      = "refused"       // 证据门控拒绝
	EvidenceGateResultDegradedPass = "degraded_pass" // 证据门控降级通过

	RefusalReasonNoRetrievalHit            = "No-Retrieval-Hit"               // 无检索命中
	RefusalReasonLowRerankConfidence       = "Low-Rerank-Confidence"          // 重排置信度过低
	RefusalReasonInsufficientCitationCover = "Insufficient-Citation-Coverage" // 引用覆盖不足
	RefusalReasonContradictoryEvidence     = "Contradictory-Evidence"         // 存在矛盾证据
	RefusalReasonOutOfKBScope              = "Out-Of-KB-Scope"                // 超出知识库范围
	EmptyReasonEvidenceRefusal             = "Evidence-Refusal"               // 证据门控拒绝导致结果为空
)

const (
	RewriteStrategyNone                = "none"                  // 无改写
	RewriteStrategyBlacklist           = "blacklist"             // 黑名单过滤
	RewriteStrategyRuleBased           = "rule_based"            // 规则改写
	RewriteStrategyTimeout             = "timeout_fallback"      // 超时降级
	RewriteStrategyDomainTerms         = "domain_terms"          // 领域术语改写
	RewriteStrategyRouteSpecific       = "route_specific"        // 路由特定改写
	RewriteStrategyModelAssistedShadow = "model_assisted_shadow" // 模型辅助改写（影子模式）
)
