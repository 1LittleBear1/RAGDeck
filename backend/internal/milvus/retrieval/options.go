package retrieval

import "interview-agents/internal/contexts/retrieval/domain"

// DocumentLanguage 文档语言标识，用于按语言维度过滤检索范围。
type DocumentLanguage string

const (
	LanguageGolang     DocumentLanguage = "golang"     // Go 语言相关文档
	LanguageJava       DocumentLanguage = "java"       // Java 语言相关文档
	LanguageMiddleware DocumentLanguage = "middleware" // 中间件相关文档
)

// DocumentCategory 文档类别标识，用于按知识类别过滤检索范围。
type DocumentCategory string

const (
	CategorySpecialized   DocumentCategory = "专项" // 专项知识文档
	CategoryComprehensive DocumentCategory = "综合" // 综合知识文档
	CategoryBasic         DocumentCategory = "基础" // 基础知识文档
)

// RetrieveOptions 检索选项，包含过滤条件、TopK、知识库范围、查询改写等参数。
type RetrieveOptions struct {
	TreeBatch             func() (domain.TreeNavigateResult, domain.TreeNavMetrics)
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
