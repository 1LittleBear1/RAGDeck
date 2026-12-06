package domain

import "context"

type AgenticPlanRequest struct {
	Query                   string
	Evidence                []AgenticEvidence
	History, AllowedActions []string
	RemainingHops           int
}
type AgenticEvidence struct {
	Summary    string
	DocumentID uint64
	ChunkIndex int
	Score      float64
}
type AgenticPlanDecision struct {
	Action           string   `json:"action"`
	Reason           string   `json:"reason"`
	SubQueries       []string `json:"sub_queries"`
	RewriteQuery     string   `json:"rewrite_query"`
	TargetDocID      uint64   `json:"target_doc_id"`
	TargetChunkIndex int      `json:"target_chunk_index"`
}

type AgenticPlannerPort interface {
	Plan(context.Context, AgenticPlanRequest) (AgenticPlanDecision, error)
}
type ChunkWindowExpandRequest struct {
	TenantID, DocumentID      uint64
	AllowedKBIDs              []uint64
	MetadataFilter            CompiledMetadataFilter
	ChunkIndex, Before, After int
}
type ChunkWindowExpanderPort interface {
	Expand(context.Context, ChunkWindowExpandRequest) ([]CandidateDoc, error)
}

// RetrieverPort 定义密集检索器端口接口。
// 由 infrastructure 层实现，application 层通过此接口执行向量检索。
// 第一轮不替换现有 RetrieverService，仅建立接口边界。
type RetrieverPort interface {
	// Retrieve 执行密集检索，返回候选文档列表。
	Retrieve(ctx context.Context, query string, intent RetrieveIntent) ([]CandidateDoc, error)
}

// SparseRetrieverPort 定义稀疏检索器端口接口。
// 由 infrastructure 层实现，用于 BM25/倒排索引等稀疏检索通道。
type SparseRetrieverPort interface {
	// RetrieveSparse 执行稀疏检索，返回候选文档列表。
	RetrieveSparse(ctx context.Context, query string, intent RetrieveIntent) ([]CandidateDoc, error)
}

// QueryRewriterPort 定义查询改写器端口接口。
// 由 infrastructure 层实现，用于查询扩展、同义词改写等。
type QueryRewriterPort interface {
	// Rewrite 改写查询，返回改写结果。
	Rewrite(ctx context.Context, query string, intent RetrieveIntent) (RewriteResult, error)
}

// RewriteResult 包含查询改写结果。
type RewriteResult struct {
	RewriteQuery string
	FinalQuery   string
	DenseQuery   string
	SparseQuery  string
	Applied      bool
	Strategy     string
}

// RerankerPort 定义重排器端口接口。
// 由 infrastructure 层实现，用于 Cross-Encoder 或 Jaccard 重排。
// 注意：Cross-Encoder gRPC 连接应在 adapter 初始化时创建，不 per request 创建。
type RerankerPort interface {
	// Rerank 对候选文档进行重排，返回重排后的候选和元数据。
	Rerank(ctx context.Context, query string, candidates []CandidateDoc) ([]CandidateDoc, RerankMeta, error)
}

// ParentChildPort 定义父子文档补全端口接口。
// 由 infrastructure 层实现，用于 parent-child retrieval 的上下文补全。
type ParentChildPort interface {
	// Fill 对候选文档执行父子补全，返回补全后的候选列表。
	Fill(ctx context.Context, candidates []CandidateDoc) ([]CandidateDoc, ParentChildStats, error)
}

// ParentChildStats 包含父子补全的统计信息。
type ParentChildStats struct {
	Strategy      string
	FilledCount   int
	FallbackCount int
	FilledTokens  int
	Reason        string
}

// CitationCheckerPort 定义引用一致性检查端口接口。
// 由 infrastructure 层实现，用于检查检索结果的引用一致性。
type CitationCheckerPort interface {
	// Check 检查候选文档的引用一致性。
	Check(ctx context.Context, query string, candidates []CandidateDoc) CitationCheckResult
}

// RetrieveTraceReaderPort 定义检索 Trace 读取端口接口。
// 由 infrastructure 层实现，必须按 tenant_id + api_key_id + request_id 带作用域查询，
// 禁止先无作用域读取再在内存中过滤。
type RetrieveTraceReaderPort interface {
	// FindTrace 在给定作用域内读取检索 Trace；找不到时返回 ErrTraceNotFound。
	FindTrace(ctx context.Context, scope TraceScope) (*TraceRecord, error)
}

// DiagnosisAuditPort 定义诊断读取审计端口接口。
// 由 infrastructure 层复用现有审计表实现，不新增表。
type DiagnosisAuditPort interface {
	// RecordDiagnosisRead 记录一次诊断读取事件。
	RecordDiagnosisRead(ctx context.Context, event DiagnosisAuditEvent) error
}

// CitationCheckResult 包含引用一致性检查结果。
type CitationCheckResult struct {
	Supported         bool
	SupportScore      float64
	UnsupportedClaims []string
	Version           string
	LatencyMs         int64
	Error             string
}

type TreeNavigateRequest struct {
	TenantID                                                                      uint64
	AllowedKBIDs                                                                  []uint64
	Query                                                                         string
	MetadataFilter                                                                CompiledMetadataFilter
	MaxDocs, MaxNodesInPrompt, MaxSelectedNodes, MaxChunksPerNode, MaxTotalChunks int
}
type TreeSelectedNode struct {
	DocID   uint64 `json:"doc_id"`
	NodeKey string `json:"node_key"`
	Title   string `json:"title"`
	Reason  string `json:"reason"`
}
type TreeNavigateResult struct {
	Candidates                         []CandidateDoc
	SelectedNodes                      []TreeSelectedNode
	CandidateDocCount, PromptNodeCount int
	LatencyMs                          int64
	Status, DegradeReason              string
}
type TreeNavigatorPort interface {
	Navigate(context.Context, TreeNavigateRequest) (TreeNavigateResult, error)
}
type TreeNavMetrics struct {
	TreeNavEnabled       bool               `json:"tree_nav_enabled"`
	TreeNavStatus        string             `json:"tree_nav_status"`
	TreeNavDegradeReason string             `json:"tree_nav_degrade_reason"`
	TreeNavLatencyMs     int64              `json:"tree_nav_latency_ms"`
	TreeNavCandidateDocs int                `json:"tree_nav_candidate_docs"`
	TreeNavHits          int                `json:"tree_nav_hits"`
	TreeNavSelectedNodes []TreeSelectedNode `json:"tree_nav_selected_nodes"`
}
