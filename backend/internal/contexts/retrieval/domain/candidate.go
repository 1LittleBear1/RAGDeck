package domain

// 路由常量，标识候选文档来源的检索通道。
const (
	RouteDense  = "dense"
	RouteSparse = "sparse"
)

// 空结果原因常量，记录检索各阶段可能导致结果为空的原因。
const (
	EmptyReasonNone                = "None"
	EmptyReasonAfterRetrieve       = "Empty-After-Retrieve"
	EmptyReasonAfterFusion         = "Empty-After-Fusion"
	EmptyReasonAfterFilter         = "Empty-After-Filter"
	EmptyReasonAfterChildRetrieve  = "Empty-After-Child-Retrieve"
	EmptyReasonAfterParentFill     = "Empty-After-Parent-Fill"
	EmptyReasonAfterParentBudget   = "Empty-After-Parent-Budget"
	EmptyReasonEvidenceRefusal     = "Evidence-Refusal"
)

// 截断原因常量，记录 TopK 截断的具体原因。
const (
	TruncateReasonNone        = ""
	TruncateReasonFinalTopK   = "final_topk"
	TruncateReasonTokenBudget = "token_budget"
	TruncateReasonScoreCliff  = "score_cliff"
)

// CitationInfo 包含候选文档的引用信息，用于生成最终响应中的 citation 字段。
type CitationInfo struct {
	KBID       uint64
	DocumentID uint64
	ChunkID    string
	FileName   string
	ChunkIndex int
}

// SourceInfo 包含候选文档的来源元信息，用于生成最终响应中的 source 字段。
type SourceInfo struct {
	Route            string
	Collection       string
	RetrieverVersion string
}

// CandidateDoc 表示检索候选文档的纯领域表示。
// 该类型不依赖 Eino schema.Document 或 Milvus entity，
// 用于在 domain 和 application 层传递检索结果。
type CandidateDoc struct {
	ID       string
	Content  string
	Score    float64
	Route    string
	Citation CitationInfo
	Source   SourceInfo
	// Metadata 保留平台特定的元数据透传字段，domain 层不解释其内部结构。
	Metadata map[string]interface{}
}

// NewCandidateDoc 创建一个候选文档，初始化必要的默认值。
func NewCandidateDoc(id, content string, score float64) CandidateDoc {
	return CandidateDoc{
		ID:       id,
		Content:  content,
		Score:    score,
		Metadata: make(map[string]interface{}),
	}
}

// WithRoute 设置候选文档的路由来源并返回自身，支持链式调用。
func (d CandidateDoc) WithRoute(route string) CandidateDoc {
	d.Route = route
	if d.Metadata == nil {
		d.Metadata = make(map[string]interface{})
	}
	d.Metadata["route"] = route
	return d
}

// WithCollection 设置候选文档的 collection 来源并返回自身。
func (d CandidateDoc) WithCollection(collection string) CandidateDoc {
	d.Source.Collection = collection
	if d.Metadata == nil {
		d.Metadata = make(map[string]interface{})
	}
	d.Metadata["collection"] = collection
	return d
}

// RetrieveIntent 表示一次检索请求的领域意图，是 application 层编排的输入。
// 该类型不包含 HTTP 请求对象或平台配置，仅承载检索所需的领域信息。
type RetrieveIntent struct {
	Query            string
	OriginalQuery    string
	RewriteQuery     string
	FinalQuery       string
	DenseQuery       string
	SparseQuery      string
	TopK             int
	CandidateTopK    int
	KBIDs            []uint64
	KBScope          string
	ActiveGlobalKBID uint64
	Expr             string
	Collection       string
	RequestID        string
	Language         string
	Category         string
	RewriteStrategy  string
	RewriteApplied   bool
	ForceRewriteOff  bool
	ExperimentID     string
	StrategyVersion  string
	ReleaseID        string
	QueryType        string
}

// ResolveOriginalQuery 返回原始查询，若为空则回退到 Query。
func (i RetrieveIntent) ResolveOriginalQuery() string {
	if i.OriginalQuery != "" {
		return i.OriginalQuery
	}
	return i.Query
}

// ResolveFinalQuery 返回最终查询，若为空则回退到 OriginalQuery 或 Query。
func (i RetrieveIntent) ResolveFinalQuery() string {
	if i.FinalQuery != "" {
		return i.FinalQuery
	}
	if i.OriginalQuery != "" {
		return i.OriginalQuery
	}
	return i.Query
}

// RetrieveDecision 表示 TopK 策略的决策结果，记录最终保留数量和截断原因。
type RetrieveDecision struct {
	CandidateTopK          int
	RequestedTopK          int
	FinalTopK              int
	TokenBudget            int
	TokenBudgetRemaining   int
	EstimatedContextTokens int
	TruncateReason         string
	PolicyVersion          string
	ScoreDistribution      string
	RerankGap              float64
	EvidenceDensity        float64
	DecisionReason         string
}

// RetrieveOutcome 表示一次检索的完整领域输出，包含候选列表、决策和证据门控结果。
type RetrieveOutcome struct {
	Candidates   []CandidateDoc
	Decision     RetrieveDecision
	EvidenceGate EvidenceGateResult
	EmptyReason  string
	Metrics      RetrieveMetrics
}

// IsEmpty 判断检索结果是否为空。
func (o RetrieveOutcome) IsEmpty() bool {
	return len(o.Candidates) == 0
}

// IsRefused 判断检索是否被证据门控拒绝。
func (o RetrieveOutcome) IsRefused() bool {
	return o.EvidenceGate.Refused()
}
