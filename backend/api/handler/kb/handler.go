// Package kb 提供知识库管理的 HTTP Handler 层，负责解析请求、调用 Service/Application 层、组装响应。
//
// 主要能力：
//   - 知识库 CRUD（创建、列表、删除）
//   - 文档上传与入库任务管理（上传、重试、取消、删除）
//   - 知识库检索（向量检索、重排、融合、证据门控）
//   - 检索审计日志与调试视图
//   - 指标概览与仪表盘统计
//   - 发布状态管理（回滚、激活、暂停/恢复入库）
//
// 典型使用场景：前端知识库管理页面、检索 API 调用、运维仪表盘。
package kb

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"interview-agents/api/response"
	authpkg "interview-agents/internal/auth"
	"interview-agents/internal/config"
	govapplication "interview-agents/internal/contexts/governance/application"
	govdomain "interview-agents/internal/contexts/governance/domain"
	governanceinfra "interview-agents/internal/contexts/governance/infrastructure"
	"interview-agents/internal/contexts/kb/application"
	kbdomain "interview-agents/internal/contexts/kb/domain"
	kbinfra "interview-agents/internal/contexts/kb/infrastructure"
	kbdto "interview-agents/internal/contexts/kb/interfaces"
	retrievalapp "interview-agents/internal/contexts/retrieval/application"
	myerrors "interview-agents/internal/errors"
	"interview-agents/internal/middleware"
	"interview-agents/internal/milvus"
	"interview-agents/internal/model"
	"interview-agents/internal/observability/metrics"
	"interview-agents/internal/ragqueue"
	"interview-agents/internal/repository"
	"interview-agents/internal/storage"

	"github.com/cloudwego/eino/schema"
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/google/uuid"
	"golang.org/x/time/rate"
	"gorm.io/gorm"
)

const (
	defaultKBPageSize            = 10
	// maxKBPageSize 列表分页 page_size 上限，防止恶意传入超大值拖垮数据库与内存。
	// 超过该值的 page_size 会被 clampPageSize 截断为该值（FUNC-02）。
	maxKBPageSize                = 100
	defaultRetrieveTopK          = 5
	defaultRetrieveTimeout       = 3 * time.Second
	maxRetrieveTopK              = 20
	maxKnowledgeFileSize         = 20 * 1024 * 1024
	knowledgeUploadFormKey       = "file"
	defaultReleaseSummaryMinutes = 60
	maxReleaseSummaryMinutes     = 7 * 24 * 60
)

var (
	retrieveLimiterMu sync.Mutex
	retrieveLimiters  = map[uint]*rate.Limiter{}
)

var (
	kbFactoryOnce sync.Once
	kbFactory     *kbinfra.Factory
)

// getKBFactory 懒初始化 KB 上下文 Factory。
// Factory 聚合了 KB 上下文的所有 application 服务和 infrastructure 适配器。
// 初始化失败时返回 nil，由调用方处理。
func getKBFactory() *kbinfra.Factory {
	kbFactoryOnce.Do(func() {
		f, err := kbinfra.NewFactory()
		if err != nil {
			log.Printf("[KB] failed to create factory: %v", err)
			return
		}
		kbFactory = f
	})
	return kbFactory
}

// createKnowledgeBaseRequest 创建知识库请求体。
type createKnowledgeBaseRequest struct {
	Name        string `json:"name" vd:"len($)>0"` // 知识库名称（必填，非空）
	Description string `json:"description"`        // 知识库描述（可选）
}

// retrieveRequest 知识库检索请求体。
type retrieveRequest struct {
	StrategyProfile string         `json:"strategy_profile"`
	MetadataFilter  map[string]any `json:"metadata_filter"`
	KBID            uint64         `json:"kb_id"`               // 单知识库检索 ID（与 kb_ids 二选一，均可空时检索当前身份获准读取的活跃 KB）
	KBIDs []uint64 `json:"kb_ids"`  // 多知识库检索 ID 列表
	Query string   `json:"query" vd:"len($)>0"` // 检索查询语句（必填，非空）
	TopK  int      `json:"top_k"`   // 返回结果数上限，0 时取默认值，会被 clampTopK 限制到 maxRetrieveTopK
}

// knowledgeBaseListResponse 知识库列表响应（旧版，直接暴露 GORM 模型）。
// ARCH-02 存量违规：响应直接使用 *model.KBKnowledgeBase，新接口应改用 kbdto.KnowledgeBaseListResponse。
type knowledgeBaseListResponse struct {
	Items    []*model.KBKnowledgeBase `json:"items"`     // 知识库列表
	Total    int64                    `json:"total"`     // 总条数
	Page     int                      `json:"page"`      // 当前页码
	PageSize int                      `json:"page_size"` // 每页条数（受 FUNC-02 上限 100 约束）
}

// uploadDocumentResponse 上传文档响应体。
type uploadDocumentResponse struct {
	DocumentID uint64 `json:"document_id"`           // 文档 ID
	JobID      uint64 `json:"job_id"`                // 入库任务 ID
	Status     string `json:"status"`                // 任务状态（accepted/failed 等）
	Reused     bool   `json:"reused,omitempty"`      // 是否复用已有文档（重复文件上传时为 true）
}

// jobListResponse 入库任务列表响应。
type jobListResponse struct {
	Items    []*model.KBIngestJob `json:"items"`     // 任务列表
	Total    int64                `json:"total"`     // 总条数
	Page     int                  `json:"page"`      // 当前页码
	PageSize int                  `json:"page_size"` // 每页条数（受 FUNC-02 上限 100 约束）
}

// citation 检索结果引用来源，标识命中文本片段所属的知识库、文档和分块位置。
type citation struct {
	KBID          uint64 `json:"kb_id"`                     // 知识库 ID
	DocumentID    uint64 `json:"document_id"`               // 文档 ID
	ChunkID       string `json:"chunk_id"`                  // 分块 ID
	FileName      string `json:"file_name"`                 // 源文件名
	ChunkIndex    int    `json:"chunk_index"`               // 分块索引
	SnippetOffset int    `json:"snippet_offset,omitempty"` // 匹配片段在分块内的偏移量
}

// source 检索结果溯源信息，记录命中文本片段的检索路由、切分策略、Parent-Child 关系及引用校验等元数据。
type source struct {
	Route                   string  `json:"route"`                          // 检索路由（dense/sparse/hybrid）
	Collection              string  `json:"collection"`                     // Milvus collection 名称
	RetrieverVersion        string  `json:"retriever_version"`              // 检索器版本
	SplitStrategy           string  `json:"split_strategy"`                 // 切分策略
	SplitVersion            string  `json:"split_version"`                  // 切分版本
	SourceFileType          string  `json:"source_file_type"`               // 源文件类型
	EmbeddingBuildStrategy  string  `json:"embedding_build_strategy"`       // 向量构建策略
	ContextVersion          string  `json:"context_version"`                // 上下文版本
	EmbeddingContentHash    string  `json:"embedding_content_hash"`         // 向量内容哈希
	ContextPrefixHash       string  `json:"context_prefix_hash"`            // 上下文前缀哈希
	SemanticSplitEnabled    bool    `json:"semantic_split_enabled"`         // 是否启用语义切分
	SemanticBreakpoint      string  `json:"semantic_breakpoint_method"`     // 语义断点方法
	AgenticChunkingMode     string  `json:"agentic_chunking_mode"`          // Agentic 切分模式
	AgenticShadowGenerated  bool    `json:"agentic_shadow_generated"`       // 是否生成 Agentic 影子切分
	AgenticShadowCandidates int     `json:"agentic_shadow_candidate_count"` // Agentic 影子候选数量
	ParentChildAvailable    bool    `json:"parent_child_available"`         // 是否有 Parent-Child 关系
	ParentID                string  `json:"parent_id"`                      // 父分块 ID
	ChildID                 string  `json:"child_id"`                       // 子分块 ID
	SectionTitle            string  `json:"section_title"`                  // 章节标题
	HierarchyPath           string  `json:"hierarchy_path"`                 // 层级路径
	ParentFillStrategy      string  `json:"parent_fill_strategy"`           // 父填充策略
	ParentFillTokens        int     `json:"parent_fill_tokens"`             // 父填充 token 数
	ParentFillReason        string  `json:"parent_fill_reason"`             // 父填充原因
	CitationSupported       bool    `json:"citation_supported"`             // 是否支持引用
	CitationSupportScore    float64 `json:"citation_support_score"`         // 引用支持度评分
	CitationCheckVersion    string  `json:"citation_check_version"`         // 引用校验版本
	LowSupportCitation      bool    `json:"low_support_citation"`           // 是否为低支持度引用
}

// retrieveItem 单条检索结果，包含命中文本内容、相关性评分、引用来源和溯源信息。
type retrieveItem struct {
	Content  string   `json:"content"`   // 命中文本内容
	Score    float64  `json:"score"`     // 相关性评分
	Citation citation `json:"citation"`  // 引用来源
	Source   source   `json:"source"`    // 溯源信息
}

// retrieveResponse 检索接口响应体，包含请求 ID、结果列表、证据门控结果和引用校验信息。
type retrieveResponse struct {
	RequestID          string                            `json:"request_id"`                     // 请求唯一标识
	Items              []retrieveItem                    `json:"items"`                          // 检索结果列表
	EvidenceGateResult string                            `json:"evidence_gate_result,omitempty"` // 证据门控判定结果
	CitationCheck      *retrievalapp.CitationCheckResult `json:"citation_check,omitempty"`       // 引用校验结果
	Refusal            *retrievalapp.RefusalPayload      `json:"refusal,omitempty"`              // 拒绝响应（证据不足时）
}

// releaseSummaryResponse 发布摘要响应体，汇总指定时间窗口内的检索指标与发布阶段统计。
type releaseSummaryResponse struct {
	WindowMinutes         int            `json:"window_minutes"`          // 统计时间窗口（分钟）
	Since                 time.Time      `json:"since"`                   // 统计起始时间
	TotalRequests         int            `json:"total_requests"`          // 总请求数
	StrategyCounts        map[string]int `json:"strategy_counts"`         // 按策略分组计数
	ReleaseStageCounts    map[string]int `json:"release_stage_counts"`    // 按发布阶段分组计数
	ResultStatusCounts    map[string]int `json:"result_status_counts"`    // 按结果状态分组计数
	EmptyReasonCounts     map[string]int `json:"empty_reason_counts"`     // 按空结果原因分组计数
	RouteContribution     map[string]int `json:"route_contribution"`      // 路由贡献度（dense/sparse）
	RewriteGainBuckets    map[string]int `json:"rewrite_gain_buckets"`    // 重写增益分布
	RewriteAppliedRate    float64        `json:"rewrite_applied_rate"`    // 重写应用率
	ParentFillRate        float64        `json:"parent_fill_rate"`        // 父填充应用率
	EvidenceRefusalRate   float64        `json:"evidence_refusal_rate"`   // 证据拒绝率
	ModelRewriteErrorRate float64        `json:"model_rewrite_error_rate"` // 模型重写错误率
	AvgCitationSupport    float64        `json:"avg_citation_support"`    // 平均引用支持度
	P95DurationMs         int64          `json:"p95_duration_ms"`         // P95 检索延迟（毫秒）
	P95RerankMs           int64          `json:"p95_rerank_ms"`           // P95 重排延迟（毫秒）
	RollbackRecommended   bool           `json:"rollback_recommended"`    // 是否建议回滚
	Risks                 []string       `json:"risks"`                   // 风险提示列表
	AcceptanceTemplate    string         `json:"acceptance_template"`     // 验收模板路径
}

// retrieveDebugQueryView 调试视图中的查询信息，展示原始查询、重写查询和最终查询。
type retrieveDebugQueryView struct {
	Original string `json:"original"`            // 原始查询
	Rewrite  string `json:"rewrite,omitempty"`   // 重写后的查询
	Final    string `json:"final,omitempty"`     // 最终送入检索的查询
}

// retrieveDebugRouteView 调试视图中的路由信息，展示各路由的命中数、参与度和贡献度。
type retrieveDebugRouteView struct {
	Route           string `json:"route"`                      // 路由名称（dense/sparse）
	FinalQuery      string `json:"final_query,omitempty"`      // 该路由的最终查询
	RewriteStrategy string `json:"rewrite_strategy,omitempty"` // 该路由的重写策略
	Hits            int    `json:"hits"`                       // 命中数
	Participation   int    `json:"participation"`              // 参与融合的文档数
	PrimaryCount    int    `json:"primary_count"`              // 作为主路由的文档数
	Contribution    int    `json:"contribution"`               // 最终结果贡献数
}

// retrieveDebugTopKView 调试视图中的 TopK 截断信息，展示候选数、token 预算和截断决策。
type retrieveDebugTopKView struct {
	CandidateTopK        int     `json:"candidate_topk"`            // 候选 TopK 数量
	FinalTopK            int     `json:"final_topk"`                // 最终保留数量
	TokenBudget          int     `json:"token_budget"`              // token 预算上限
	TokenBudgetRemaining int     `json:"token_budget_remaining"`    // 剩余 token 预算
	ContextTokens        int     `json:"context_tokens"`            // 实际上下文 token 数
	TruncateReason       string  `json:"truncate_reason,omitempty"` // 截断原因
	PolicyVersion        string  `json:"policy_version,omitempty"`  // 策略版本
	ScoreDistribution    string  `json:"score_distribution,omitempty"` // 评分分布
	RerankGap            float64 `json:"rerank_gap,omitempty"`      // 重排分数间距
	EvidenceDensity      float64 `json:"evidence_density,omitempty"` // 证据密度
	DecisionReason       string  `json:"decision_reason,omitempty"` // 决策原因
}

// retrieveDebugParentFillItem 调试视图中单个 Parent-Child 填充项，记录填充前后内容变化。
type retrieveDebugParentFillItem struct {
	ChunkID          string `json:"chunk_id,omitempty"`       // 子分块 ID
	ParentID         string `json:"parent_id,omitempty"`      // 父分块 ID
	Strategy         string `json:"strategy,omitempty"`       // 填充策略
	Reason           string `json:"reason,omitempty"`         // 填充原因
	Applied          bool   `json:"applied"`                  // 是否实际应用了填充
	FillCount        int    `json:"fill_count"`               // 填充的父分块数
	FillTokens       int    `json:"fill_tokens"`              // 填充消耗的 token 数
	BeforeContent    string `json:"before_content,omitempty"` // 填充前的子分块内容
	AfterContent     string `json:"after_content,omitempty"`  // 填充后的完整内容
	OriginalChildLen int    `json:"original_child_len"`       // 原始子分块内容长度（rune）
	FilledContentLen int    `json:"filled_content_len"`       // 填充后内容长度（rune）
}

// retrieveDebugParentChildView 调试视图中的 Parent-Child 填充概览，汇总填充统计和明细。
type retrieveDebugParentChildView struct {
	Enabled       bool                          `json:"enabled"`              // 是否启用 Parent-Child 填充
	Strategy      string                        `json:"strategy,omitempty"`   // 全局填充策略
	FillCount     int                           `json:"fill_count"`           // 成功填充数
	FallbackCount int                           `json:"fallback_count"`       // 回退填充数
	FillTokens    int                           `json:"fill_tokens"`          // 总填充 token 数
	Items         []retrieveDebugParentFillItem `json:"items,omitempty"`      // 填充明细列表
}

// retrieveDebugRewriteView 调试视图中的查询重写信息，包含词典重写和模型辅助重写的详情。
type retrieveDebugRewriteView struct {
	Applied             bool     `json:"applied"`                           // 是否应用了重写
	Strategy            string   `json:"strategy,omitempty"`                // 重写策略名称
	GainBucket          string   `json:"gain_bucket,omitempty"`             // 重写增益分桶
	DenseQuery          string   `json:"dense_query,omitempty"`             // Dense 路由查询
	SparseQuery         string   `json:"sparse_query,omitempty"`            // Sparse 路由查询
	TermDictScope       string   `json:"term_dict_scope,omitempty"`         // 词典作用域
	TermDictVersion     string   `json:"term_dict_version,omitempty"`       // 词典版本
	TermHits            []string `json:"term_hits,omitempty"`               // 命中的词典术语
	ModelApplied        bool     `json:"model_applied"`                     // 是否应用了模型重写
	ModelShadow         bool     `json:"model_shadow"`                      // 是否为影子模式
	ModelRiskLevel      string   `json:"model_risk_level,omitempty"`        // 模型重写风险等级
	ModelTerms          []string `json:"model_terms,omitempty"`             // 模型重写术语
	RouteDenseStrategy  string   `json:"route_dense_strategy,omitempty"`    // Dense 路由重写策略
	RouteSparseStrategy string   `json:"route_sparse_strategy,omitempty"`   // Sparse 路由重写策略
}

// retrieveDebugEvidenceView 调试视图中的证据门控信息，展示判定结果和不支持的声明。
type retrieveDebugEvidenceView struct {
	Result               string   `json:"result,omitempty"`                 // 门控判定结果
	RefusalReason        string   `json:"refusal_reason,omitempty"`         // 拒绝原因
	CitationSupportScore float64  `json:"citation_support_score,omitempty"` // 引用支持度评分
	UnsupportedClaims    []string `json:"unsupported_claims,omitempty"`     // 不支持的声明列表
	UnsupportedCount     int      `json:"unsupported_count"`                // 不支持声明数量
	Error                string   `json:"error,omitempty"`                  // 执行错误信息
}

// retrieveDebugCitationView 调试视图中的引用校验信息，展示校验结果和延迟。
type retrieveDebugCitationView struct {
	Supported        bool    `json:"supported"`                   // 引用是否通过校验
	SupportScore     float64 `json:"support_score,omitempty"`     // 引用支持度评分
	UnsupportedCount int     `json:"unsupported_count"`           // 不支持的引用数量
	Version          string  `json:"version,omitempty"`           // 引用校验版本
	LatencyMs        int64   `json:"latency_ms,omitempty"`        // 校验延迟（毫秒）
	Error            string  `json:"error,omitempty"`             // 校验错误信息
}

// retrieveDebugTrace 检索调试跟踪全量数据，聚合查询、路由、TopK、重写、证据门控等各环节的详细信息。
type retrieveDebugTrace struct {
	RequestID           string                       `json:"request_id"`                      // 请求唯一标识
	Strategy            string                       `json:"strategy,omitempty"`              // 检索策略
	FusionStrategy      string                       `json:"fusion_strategy,omitempty"`       // 融合策略
	RRFK                int                          `json:"rrf_k,omitempty"`                 // RRF 融合 K 参数
	ReleaseStage        string                       `json:"release_stage,omitempty"`         // 发布阶段
	ReleaseReason       string                       `json:"release_reason,omitempty"`        // 发布原因
	ResultStatus        string                       `json:"result_status,omitempty"`         // 结果状态
	EmptyReason         string                       `json:"empty_reason,omitempty"`          // 空结果原因
	FinalCount          int                          `json:"final_count"`                     // 最终结果数
	Query               retrieveDebugQueryView       `json:"query"`                           // 查询信息
	Routes              []retrieveDebugRouteView     `json:"routes"`                          // 路由详情列表
	TopK                retrieveDebugTopKView        `json:"topk"`                            // TopK 截断信息
	ParentChild         retrieveDebugParentChildView `json:"parent_child"`                    // Parent-Child 填充信息
	Rewrite             retrieveDebugRewriteView     `json:"rewrite"`                         // 查询重写信息
	EvidenceGate        retrieveDebugEvidenceView    `json:"evidence_gate"`                   // 证据门控信息
	CitationCheck       retrieveDebugCitationView    `json:"citation_check"`                  // 引用校验信息
	FinalItems          []retrieveItem               `json:"final_items,omitempty"`           // 最终结果列表
	Collection          string                       `json:"collection,omitempty"`            // Milvus collection 名称
	RetrieverVersion    string                       `json:"retriever_version,omitempty"`     // 检索器版本
	DenseHits           int                          `json:"dense_hits"`                      // Dense 路由命中数
	SparseHits          int                          `json:"sparse_hits"`                     // Sparse 路由命中数
	DenseParticipation  int                          `json:"dense_participation"`             // Dense 参与融合数
	SparseParticipation int                          `json:"sparse_participation"`            // Sparse 参与融合数
	PrimaryDenseCount   int                          `json:"primary_dense_count"`             // Dense 主路由结果数
	PrimarySparseCount  int                          `json:"primary_sparse_count"`            // Sparse 主路由结果数
	DualRouteFinalCount int                          `json:"dual_route_final_count"`          // 双路由最终结果数
	DenseContribution   int                          `json:"dense_contribution"`              // Dense 贡献数
	SparseContribution  int                          `json:"sparse_contribution"`             // Sparse 贡献数
}

// CreateKnowledgeBase 处理创建知识库的请求。
// 请求：需登录，请求体为 createKnowledgeBaseRequest（name 必填、description 可选）。
// 调用 KB 上下文 application 服务 factory.KBService().Create 完成创建（含 tenant legacy fallback、
// lazy assign、admin 权限授予），重名返回 400，成功返回 kbdto.KnowledgeBaseDTO。
func CreateKnowledgeBase(ctx context.Context, c *app.RequestContext) {
	userID := middleware.GetUserID(c)
	if userID == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}
	tenantID := getCurrentTenantID(c)

	var req createKnowledgeBaseRequest
	if err := c.BindAndValidate(&req); err != nil {
		response.BadRequest(ctx, c, "Invalid request: "+err.Error())
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	req.Description = strings.TrimSpace(req.Description)
	if req.Name == "" {
		response.BadRequest(ctx, c, "name is required")
		return
	}

	// 转调 KB 上下文 application 服务，保留 tenant legacy fallback、lazy assign、admin 权限授予。
	factory := getKBFactory()
	if factory == nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("KB factory not initialized", nil))
		return
	}

	kb, err := factory.KBService().Create(ctx, application.CreateKBCommand{
		Name:        req.Name,
		Description: req.Description,
		Scope: kbdomain.ActorScope{
			TenantID: tenantID,
			UserID:   userID,
		},
	})
	if err != nil {
		if errors.Is(err, application.ErrKBNameAlreadyExists) {
			response.BadRequest(ctx, c, "knowledge base name already exists")
			return
		}
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to create knowledge base", err))
		return
	}

	response.Success(ctx, c, kbdto.ToKnowledgeBaseDTO(kb))
}

// ListKnowledgeBases 处理分页列出当前用户可访问知识库的请求。
// 请求：需登录，按 tenant/user 隔离；查询参数 page、page_size 经 getPagination 规范化（FUNC-02 上限 100）。
// 调用 KB 上下文 application 服务 factory.KBService().List 一次性分页获取 KB 列表与总数，
// 返回 kbdto.KnowledgeBaseListResponse。
//
// PERF-01：本接口已通过 KBService().List 在 service 层一次性分页查询，
// 响应 DTO 不含逐 KB 的文档数/任务数，handler 层不存在"对每个 KB 单独查询统计"的 N+1 问题。
// 若后续列表项需要补充文档数/任务数，应在 service/repository 层使用 GROUP BY kb_id 聚合查询
// 一次获取，禁止在 handler 层循环调用 repository（避免扩大 ARCH-02 存量违规面）。
func ListKnowledgeBases(ctx context.Context, c *app.RequestContext) {
	userID := middleware.GetUserID(c)
	if userID == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}
	tenantID := getCurrentTenantID(c)

	page, pageSize := getPagination(c)

	// 转调 KB 上下文 application 服务，保留 tenant legacy fallback 和 lazy assign。
	factory := getKBFactory()
	if factory == nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("KB factory not initialized", nil))
		return
	}

	items, total, err := factory.KBService().List(ctx, kbdomain.ActorScope{
		TenantID: tenantID,
		UserID:   userID,
	}, page, pageSize)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to list knowledge bases", err))
		return
	}

	response.Success(ctx, c, kbdto.KnowledgeBaseListResponse{
		Items:    kbdto.ToKnowledgeBaseDTOList(items),
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	})
}

// UploadDocument 处理上传文档到知识库的请求（multipart/form-data）。
// 请求：需登录，表单字段 kb_id、file；调用 KBService 校验 KB 存在性并解析 collection，
// 再经文档解析/切分/入库流程创建文档与入库任务（重复文件复用已有文档），
// 返回 uploadDocumentResponse（document_id、job_id、status）。
func UploadDocument(ctx context.Context, c *app.RequestContext) {
	userID := middleware.GetUserID(c)
	if userID == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}

	kbID, err := parseUint64(c.PostForm("kb_id"), "kb_id")
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}

	kb, err := mustKnowledgeBaseExistForActor(c, kbID)
	if err != nil {
		response.ErrorFromErr(ctx, c, err)
		return
	}
	collection, err := ensureKnowledgeBaseCollectionAssigned(kb)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to resolve knowledge base collection", err))
		return
	}

	fileHeader, err := c.FormFile(knowledgeUploadFormKey)
	if err != nil || fileHeader == nil {
		response.BadRequest(ctx, c, "file is required")
		return
	}

	fileName := filepath.Base(fileHeader.Filename)
	fileType, err := validateKnowledgeFile(fileHeader)
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}

	content, fileHash, err := readKnowledgeFile(fileHeader)
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}

	existingDoc, err := model.KBDocumentDao.GetByFileHash(kbID, fileHash)
	if err == nil && existingDoc != nil {
		jobID := uint64(0)
		if job, jobErr := model.KBIngestJobDao.GetLatestByDocumentID(existingDoc.ID); jobErr == nil && job != nil {
			jobID = job.ID
		}
		response.Success(ctx, c, uploadDocumentResponse{
			DocumentID: existingDoc.ID,
			JobID:      jobID,
			Status:     string(existingDoc.Status),
			Reused:     true,
		})
		return
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to check duplicate document", err))
		return
	}

	ossClient, err := getKnowledgeOSS()
	if err != nil {
		response.InternalServerError(ctx, c, "failed to initialize knowledge storage")
		return
	}

	objectKey := buildKnowledgeObjectKey(kbID, fileName)
	storagePath, err := ossClient.PutObject(ctx, objectKey, bytes.NewReader(content), int64(len(content)), fileHeader.Header.Get("Content-Type"))
	if err != nil {
		response.InternalServerError(ctx, c, "failed to save document")
		return
	}

	resourceTenantID := kb.TenantID
	if resourceTenantID == 0 {
		resourceTenantID = getCurrentTenantID(c)
	}

	doc := &model.KBDocument{
		TenantID:    resourceTenantID,
		KbID:        kbID,
		UserID:      userID,
		FileName:    fileName,
		FileType:    fileType,
		FileSize:    int64(len(content)),
		FileHash:    fileHash,
		StoragePath: storagePath,
		Status:      model.KBDocumentStatusPending,
	}
	job := &model.KBIngestJob{
		TenantID:   resourceTenantID,
		KbID:       kbID,
		DocumentID: 0,
		UserID:     userID,
		Status:     model.KBIngestJobStatusPending,
	}

	if err := repository.GetDB().Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(doc).Error; err != nil {
			return err
		}
		job.DocumentID = doc.ID
		if err := tx.Create(job).Error; err != nil {
			return err
		}
		return nil
	}); err != nil {
		if removeErr := os.Remove(storagePath); removeErr != nil {
			log.Printf("清理失败的上传文件: %v", removeErr)
		}
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to create ingest job", err))
		return
	}

	publishErr := ragqueue.PublishKnowledgeIngest(ctx, ragqueue.KnowledgeIngestPayload{
		UserID:          userID,
		OperatorAdminID: userID,
		KBID:            kbID,
		DocumentID:      doc.ID,
		JobID:           job.ID,
		FilePath:        storagePath,
		FileType:        fileType,
		Collection:      collection,
	})
	if publishErr != nil {
		log.Printf("[KB Upload] failed to publish ingest message: job_id=%d document_id=%d kb_id=%d user_id=%d err=%v",
			job.ID, doc.ID, kbID, userID, publishErr)
		errMsg := "failed to enqueue ingest task: " + publishErr.Error()
		if updateErr := model.KBIngestJobDao.UpdateFailureState(
			job.ID,
			model.KBIngestJobStatusFailed,
			errMsg,
			"enqueue_error",
			errMsg,
			nil,
			false,
		); updateErr != nil {
			log.Printf("记录任务 %d 的入队失败状态: %v", job.ID, updateErr)
		}
		if updateErr := model.KBDocumentDao.UpdateStatus(doc.ID, model.KBDocumentStatusFailed, errMsg); updateErr != nil {
			log.Printf("记录文档 %d 的入队失败状态: %v", doc.ID, updateErr)
		}
		response.InternalServerError(ctx, c, "failed to enqueue ingest task")
		return
	}
	persistAuditEvent(&model.KBAuditEvent{
		AuditTraceID: fmt.Sprintf("audit-upload-%d-%d", job.ID, doc.ID),
		OperatorID:   userID,
		UserID:       userID,
		KBID:         kbID,
		DocumentID:   doc.ID,
		Action:       govdomain.ActionDocumentUpload,
		ResourceType: "document",
		ResourceID:   strconv.FormatUint(doc.ID, 10),
		AfterData:    fmt.Sprintf(`{"file_name":"%s","job_id":%d}`, doc.FileName, job.ID),
		Result:       "accepted",
	})

	response.Success(ctx, c, uploadDocumentResponse{
		DocumentID: doc.ID,
		JobID:      job.ID,
		Status:     string(job.Status),
	})
}

// ListDocuments 处理分页列出指定知识库文档的请求。
// 请求：需登录，查询参数 kb_id 必填，page、page_size 经 getPagination 规范化（FUNC-02 上限 100）。
// 调用 KB 上下文 application 服务 factory.DocumentCommandService().List 按 actor 隔离分页查询，
// KB 不存在返回 404，成功返回 kbdto.DocumentListResponse。
func ListDocuments(ctx context.Context, c *app.RequestContext) {
	userID := middleware.GetUserID(c)
	if userID == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}

	kbID, err := parseUint64(string(c.Query("kb_id")), "kb_id")
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}

	page, pageSize := getPagination(c)

	factory := getKBFactory()
	if factory == nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("KB factory not initialized", nil))
		return
	}

	items, total, err := factory.DocumentCommandService().List(ctx, application.ListDocumentsQuery{
		Scope:    actorScope(c),
		KBID:     kbID,
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		if errors.Is(err, application.ErrKBNotFound) {
			response.ErrorFromErr(ctx, c, myerrors.NewNotFoundError("knowledge base"))
			return
		}
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to list documents", err))
		return
	}

	response.Success(ctx, c, kbdto.DocumentListResponse{
		Items:    kbdto.ToDocumentDTOList(items),
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	})
}

// ListJobs 处理分页列入库/检索任务的请求。
// 请求：需登录，可选查询参数 kb_id、status 过滤，page、page_size 经 getPagination 规范化（FUNC-02 上限 100）。
// 调用 KB 上下文 application 服务 factory.JobService().List 按 actor 隔离分页查询，
// KB 不存在返回 404，成功返回 kbdto.IngestJobListResponse。
func ListJobs(ctx context.Context, c *app.RequestContext) {
	userID := middleware.GetUserID(c)
	if userID == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}

	var status *kbdomain.JobStatus
	statusRaw := strings.TrimSpace(string(c.Query("status")))
	if statusRaw != "" {
		parsed, ok := kbdomain.ParseJobStatus(statusRaw)
		if !ok {
			response.BadRequest(ctx, c, "status is invalid")
			return
		}
		status = &parsed
	}

	var kbID *uint64
	kbIDRaw := strings.TrimSpace(string(c.Query("kb_id")))
	if kbIDRaw != "" {
		parsed, err := parseUint64(kbIDRaw, "kb_id")
		if err != nil {
			response.BadRequest(ctx, c, err.Error())
			return
		}
		kbID = &parsed
	}

	page, pageSize := getPagination(c)

	factory := getKBFactory()
	if factory == nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("KB factory not initialized", nil))
		return
	}

	items, total, err := factory.JobService().List(ctx, application.ListJobsQuery{
		Scope:    actorScope(c),
		KBID:     kbID,
		Status:   status,
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		if errors.Is(err, application.ErrKBNotFound) {
			response.ErrorFromErr(ctx, c, myerrors.NewNotFoundError("knowledge base"))
			return
		}
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to list jobs", err))
		return
	}

	response.Success(ctx, c, kbdto.IngestJobListResponse{
		Items:    kbdto.ToIngestJobDTOList(items),
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	})
}

// GetJob 处理查询单个入库任务详情的请求。
// 请求：需登录，路径参数 job_id；校验 actor 访问权限后加载任务，
// 返回 kbdto.IngestJobDTO。
func GetJob(ctx context.Context, c *app.RequestContext) {
	userID := middleware.GetUserID(c)
	if userID == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}

	jobID, err := parseUint64(c.Param("job_id"), "job_id")
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}

	factory := getKBFactory()
	if factory == nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("KB factory not initialized", nil))
		return
	}

	job, err := factory.JobService().GetForActor(ctx, jobID, actorScope(c))
	if err != nil {
		if errors.Is(err, application.ErrJobNotFound) {
			response.ErrorFromErr(ctx, c, myerrors.NewNotFoundError("job"))
			return
		}
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to get job", err))
		return
	}
	response.Success(ctx, c, kbdto.ToIngestJobDTO(job))
}

// RetryJob 处理重试入库任务的请求。
// 请求：需登录，路径参数 job_id；校验 actor 访问权限后调用 JobService().Retry，
// 仅允许 failed/dead 状态的任务重试，返回 kbdto.IngestJobDTO 或 retry accepted 消息。
func RetryJob(ctx context.Context, c *app.RequestContext) {
	userID := middleware.GetUserID(c)
	if userID == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}

	jobID, err := parseUint64(c.Param("job_id"), "job_id")
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}

	factory := getKBFactory()
	if factory == nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("KB factory not initialized", nil))
		return
	}

	result, err := factory.JobService().Retry(ctx, jobID, actorScope(c), getOperationReason(c))
	if err != nil {
		switch {
		case errors.Is(err, application.ErrJobNotFound):
			response.ErrorFromErr(ctx, c, myerrors.NewNotFoundError("job"))
		case errors.Is(err, application.ErrJobRetryNotAllowed):
			response.BadRequest(ctx, c, "manual retry only allowed for failed/dead jobs")
		case errors.Is(err, application.ErrDocumentNotFound):
			response.NotFound(ctx, c, "document not found")
		case errors.Is(err, application.ErrJobTransitionInvalid):
			response.BadRequest(ctx, c, "job status transition is invalid")
		case errors.Is(err, application.ErrPublishIngestFailed):
			response.InternalServerError(ctx, c, "failed to enqueue retry task")
		default:
			response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to retry job", err))
		}
		return
	}

	if result.Job == nil {
		response.Success(ctx, c, map[string]interface{}{
			"job_id":  result.JobID,
			"status":  result.Status,
			"message": "retry accepted",
		})
		return
	}
	response.Success(ctx, c, kbdto.ToIngestJobDTO(result.Job))
}

// CancelJob 处理取消入库任务的请求。
// 请求：需登录，路径参数 job_id；校验 actor 访问权限后调用 JobService().Cancel，
// 不允许取消的任务返回 400，成功返回 kbdto.IngestJobDTO 或 job canceled 消息。
func CancelJob(ctx context.Context, c *app.RequestContext) {
	userID := middleware.GetUserID(c)
	if userID == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}

	jobID, err := parseUint64(c.Param("job_id"), "job_id")
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}

	factory := getKBFactory()
	if factory == nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("KB factory not initialized", nil))
		return
	}

	result, err := factory.JobService().Cancel(ctx, jobID, actorScope(c), getOperationReason(c))
	if err != nil {
		switch {
		case errors.Is(err, application.ErrJobNotFound):
			response.ErrorFromErr(ctx, c, myerrors.NewNotFoundError("job"))
		case errors.Is(err, application.ErrJobCancelNotAllowed):
			response.BadRequest(ctx, c, "job cannot be canceled in current status")
		case errors.Is(err, application.ErrJobTransitionInvalid):
			response.BadRequest(ctx, c, "job status transition is invalid")
		default:
			response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to cancel job", err))
		}
		return
	}

	if result.Job == nil {
		response.Success(ctx, c, map[string]interface{}{
			"job_id":  result.JobID,
			"status":  result.Status,
			"message": "job canceled",
		})
		return
	}
	response.Success(ctx, c, kbdto.ToIngestJobDTO(result.Job))
}

// DeleteDocument 处理删除文档的请求。
// 请求：需登录，路径参数 document_id；校验 actor 访问权限后调用 DocumentCommandService().Delete，
// 文档不存在返回 404，成功返回 document_id 和 deleted=true。
func DeleteDocument(ctx context.Context, c *app.RequestContext) {
	userID := middleware.GetUserID(c)
	if userID == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}

	documentID, err := parseUint64(c.Param("document_id"), "document_id")
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}

	factory := getKBFactory()
	if factory == nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("KB factory not initialized", nil))
		return
	}

	if err := factory.DocumentCommandService().Delete(ctx, documentID, actorScope(c), getOperationReason(c)); err != nil {
		if errors.Is(err, application.ErrDocumentNotFound) {
			response.ErrorFromErr(ctx, c, myerrors.NewNotFoundError("document"))
			return
		}
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to delete document", err))
		return
	}

	response.Success(ctx, c, map[string]interface{}{
		"document_id": documentID,
		"deleted":     true,
	})
}

// Retrieve 处理知识库检索请求（核心检索 API）。
// 请求：需登录且未触发用户级限流，请求体为 retrieveRequest（query 必填，可选 kb_id/kb_ids、top_k）。
// 编排流程：解析活跃 KB -> 灰度/实验决策 -> 语义缓存命中判断 -> 向量检索（dense/sparse/hybrid）
// -> 重排 -> 证据门/引用校验 -> 返回 retrieveResponse；并记录 metrics 与审计。
func Retrieve(ctx context.Context, c *app.RequestContext) {
	retrieveWithScope(ctx, c, nil)
}

// RetrieveAuthorized 复用公开接口已校验的知识库范围。
func RetrieveAuthorized(ctx context.Context, c *app.RequestContext, scope retrievalapp.AuthorizedRetrieveScope) {
	retrieveWithScope(ctx, c, &scope)
}

func retrieveWithScope(ctx context.Context, c *app.RequestContext, scope *retrievalapp.AuthorizedRetrieveScope) {
	requestID := uuid.New().String()
	metricsStartedAt := time.Now()
	metricsStatus := "success"
	metricsErrorCode := "none"
	metricsResultCount := 0
	defer func() {
		metrics.ObserveRetrieve(time.Since(metricsStartedAt), metricsStatus, metricsErrorCode, metricsResultCount)
	}()

	identity, ok := authpkg.GetIdentityOk(ctx)
	if !ok || identity.UserID == 0 || identity.TenantID == 0 {
		metricsStatus = "error"
		metricsErrorCode = "unauthorized"
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}
	userID := identity.UserID
	if !allowRetrieveForUser(userID) {
		metricsStatus = "error"
		metricsErrorCode = "rate_limit_exceeded"
		response.Error(ctx, c, 429, "retrieve rate limit exceeded")
		return
	}

	var req retrieveRequest
	if err := c.BindAndValidate(&req); err != nil {
		metricsStatus = "error"
		metricsErrorCode = "invalid_param"
		response.BadRequest(ctx, c, "Invalid request: "+err.Error())
		return
	}
	req.Query = strings.TrimSpace(req.Query)
	if req.Query == "" {
		metricsStatus = "error"
		metricsErrorCode = "invalid_param"
		response.BadRequest(ctx, c, "query is required")
		return
	}

	if scope == nil {
		ids := req.KBIDs
		if req.KBID != 0 {
			ids = append(ids, req.KBID)
		}
		authorized, err := retrievalapp.ProductionRetrieveAuthorizer().Authorize(ctx, ids)
		if err != nil {
			metricsStatus = "error"
			metricsErrorCode = "authorization_failed"
			switch {
			case errors.Is(err, retrievalapp.ErrRetrieveIdentity):
				response.Unauthorized(ctx, c, err.Error())
			case errors.Is(err, retrievalapp.ErrRetrieveForbidden):
				response.Forbidden(ctx, c, err.Error())
			default:
				response.Error(ctx, c, 503, "知识库授权服务不可用")
			}
			return
		}
		scope = &authorized
	}
	kbIDs := scope.KBIDs()
	if len(kbIDs) == 0 {
		response.Success(ctx, c, retrieveResponse{RequestID: requestID, Items: []retrieveItem{}})
		return
	}
	if !config.Global.RAG.Enabled {
		metricsStatus = "error"
		metricsErrorCode = "rag_disabled"
		response.Error(ctx, c, 503, "RAG is disabled")
		return
	}

	manager, err := milvus.GetMilvusManager()
	if err != nil {
		metricsStatus = "error"
		metricsErrorCode = "milvus_not_initialized"
		response.Error(ctx, c, 503, "Milvus is not initialized")
		return
	}
	retriever := manager.GetRetrieverService()
	if retriever == nil {
		metricsStatus = "error"
		metricsErrorCode = "retriever_not_initialized"
		response.Error(ctx, c, 503, "Retriever is not initialized")
		return
	}
	phase2Available := config.Global.RAG.FeatureFlags.EnableHybridRetrieval && manager.GetHybridRetriever() != nil
	releaseSvc := governanceinfra.NewReleaseGovernanceService()
	releaseDecision := releaseSvc.Decide(ctx, config.Global.RAG, phase2Available, userID, identity.Role)
	useHybrid := releaseDecision.UsePhase2 && manager.GetHybridRetriever() != nil

	topK := clampTopK(req.TopK)
	experimentAdapter := governanceinfra.NewExperimentAdapter(&config.Global)
	experimentDecision := experimentAdapter.Decide(ctx, &config.Global, userID, identity.Role, kbIDs, req.Query, requestID, topK)
	queryType := firstNonEmptyString(experimentDecision.Override.QueryType, "general")
	semanticCacheStrategyVersion := resolveSemanticCacheStrategyVersion(experimentDecision, releaseDecision)

	targets, collection, err := buildKnowledgeBaseRetrieveTargets(kbIDs)
	if err != nil {
		metricsStatus = "error"
		metricsErrorCode = "db_error"
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to resolve knowledge base collections", err))
		return
	}
	expr := buildKBFilterExpr(kbIDs)
	retrieveTimeout := resolveRetrieveTimeout()
	retrieveCtx, cancel := context.WithTimeout(ctx, retrieveTimeout)
	defer cancel()

	semanticCacheEnabled := config.Global.RAG.FeatureFlags.EnableSemanticCache
	cacheStore, fingerprint, cacheErr := prepareSemanticCache(retrieveCtx, identity, kbIDs, targets, req)
	if cacheErr != nil {
		log.Printf("读取语义缓存指纹失败 request_id=%s: %v", requestID, cacheErr)
	}
	hit, semanticCacheTrace, hitErr := trySemanticCacheHit(
		retrieveCtx,
		semanticCacheLookupInput{
			cacheFingerprint:   fingerprint,
			RequestID:          requestID,
			TenantID:           identity.TenantID,
			UserID:             userID,
			Query:              req.Query,
			TopK:               topK,
			KBIDs:              kbIDs,
			QueryType:          queryType,
			StrategyVersion:    semanticCacheStrategyVersion,
			ExperimentDecision: experimentDecision,
			DebugRequested:     isSemanticCacheDebugRequest(c),
		},
		cacheStore,
		resolveSemanticCacheEmbedder(manager),
	)
	metrics.ObserveSemanticCacheLookup(
		semanticCacheTrace.Enabled,
		semanticCacheTrace.Hit,
		semanticCacheTrace.Reason,
		time.Duration(semanticCacheTrace.LookupMs)*time.Millisecond,
		maxFloat64(semanticCacheTrace.Similarity, semanticCacheTrace.HighestSimilarity),
	)
	if hitErr != nil {
		log.Printf("[Semantic Cache] request_id=%s reason=%s err=%v", requestID, semanticCacheTrace.Reason, hitErr)
	} else if hit != nil {
		searchMetrics := retrievalapp.SearchMetrics{
			OriginalQuery:                  req.Query,
			FinalQuery:                     req.Query,
			QueryType:                      queryType,
			Strategy:                       releaseDecision.Strategy,
			ReleaseStage:                   releaseDecision.Stage,
			ReleaseReason:                  releaseDecision.Reason,
			ExperimentID:                   experimentDecision.ExperimentID,
			ExperimentGroup:                experimentDecision.Group,
			StrategyVersion:                semanticCacheStrategyVersion,
			ReleaseID:                      firstNonEmptyString(experimentDecision.ExperimentID),
			CollectionVersion:              collection,
			RetrieverVersion:               firstNonEmptyString(hit.RetrieverVersion, retrievalapp.DenseRetrieverVersion),
			CandidateTopK:                  topK,
			FinalTopK:                      len(hit.Response.Items),
			TopKDecisionReason:             "semantic_cache_hit",
			TopKPolicyVersion:              semanticCacheTopKPolicyVersion,
			EmptyReason:                    retrievalapp.EmptyReasonNone,
			EvidenceGateResult:             firstNonEmptyString(hit.Response.EvidenceGateResult, retrievalapp.EvidenceGateResultDisabled),
			CitationSupported:              hit.Response.CitationCheck != nil && hit.Response.CitationCheck.Supported,
			SemanticCacheEnabled:           semanticCacheEnabled,
			SemanticCacheHit:               true,
			SemanticCacheLookupMs:          semanticCacheTrace.LookupMs,
			SemanticCacheSimilarity:        semanticCacheTrace.Similarity,
			SemanticCacheEntryID:           semanticCacheTrace.EntryID,
			SemanticCacheReason:            semanticCacheTrace.Reason,
			SemanticCacheCandidateCount:    semanticCacheTrace.CandidateCount,
			SemanticCacheThreshold:         semanticCacheTrace.Threshold,
			SemanticCacheHighestSimilarity: maxFloat64(semanticCacheTrace.HighestSimilarity, semanticCacheTrace.Similarity),
			EmbeddingCacheEnabled:          semanticCacheTrace.EmbeddingCache.Enabled,
			EmbeddingCacheHit:              semanticCacheTrace.EmbeddingCache.Hit,
			EmbeddingCacheLookupMs:         semanticCacheTrace.EmbeddingCache.LookupMs,
			EmbeddingCacheReason:           semanticCacheTrace.EmbeddingCache.Reason,
			CitationSupportScore: func() float64 {
				if hit.Response.CitationCheck != nil {
					return hit.Response.CitationCheck.SupportScore
				}
				return 0
			}(),
			UnsupportedClaims: func() []string {
				if hit.Response.CitationCheck != nil {
					return append([]string(nil), hit.Response.CitationCheck.UnsupportedClaims...)
				}
				return nil
			}(),
			UnsupportedClaimCount: func() int {
				if hit.Response.CitationCheck != nil {
					return hit.Response.CitationCheck.UnsupportedClaimCount
				}
				return 0
			}(),
			CitationCheckVersion: func() string {
				if hit.Response.CitationCheck != nil {
					return hit.Response.CitationCheck.Version
				}
				return ""
			}(),
			CitationCheckLatencyMs: func() int64 {
				if hit.Response.CitationCheck != nil {
					return hit.Response.CitationCheck.LatencyMs
				}
				return 0
			}(),
			CitationCheckError: func() string {
				if hit.Response.CitationCheck != nil {
					return hit.Response.CitationCheck.Error
				}
				return ""
			}(),
			EmbeddingMs:       hit.EmbeddingMs,
			PostprocessMs:     hit.LookupMs - hit.EmbeddingMs,
			DenseHits:         len(hit.Response.Items),
			DenseContribution: len(hit.Response.Items),
		}
		if hit.Response.Refusal != nil {
			searchMetrics.RefusalReason = hit.Response.Refusal.Reason
			searchMetrics.CitationSupportScore = hit.Response.Refusal.CitationSupportScore
		}

		retrieveLog := &model.KBRetrieveLog{
			RequestID:               requestID,
			ExperimentID:            searchMetrics.ExperimentID,
			ExperimentGroup:         searchMetrics.ExperimentGroup,
			StrategyVersion:         searchMetrics.StrategyVersion,
			CollectionVersion:       searchMetrics.CollectionVersion,
			ReleaseID:               searchMetrics.ReleaseID,
			UserID:                  userID,
			KBIDs:                   formatKBIDs(kbIDs),
			Query:                   req.Query,
			FinalQuery:              req.Query,
			Expr:                    expr,
			TopK:                    topK,
			CandidateTopK:           searchMetrics.CandidateTopK,
			FinalTopK:               searchMetrics.FinalTopK,
			QueryType:               queryType,
			Strategy:                searchMetrics.Strategy,
			ReleaseStage:            searchMetrics.ReleaseStage,
			ReleaseReason:           searchMetrics.ReleaseReason,
			Routes:                  "semantic_cache",
			Collection:              collection,
			RetrieverVersion:        searchMetrics.RetrieverVersion,
			EmptyReason:             searchMetrics.EmptyReason,
			TopKDecisionReason:      searchMetrics.TopKDecisionReason,
			FinalCount:              len(hit.Response.Items),
			DenseHits:               searchMetrics.DenseHits,
			DenseContribution:       searchMetrics.DenseContribution,
			EvidenceGateResult:      searchMetrics.EvidenceGateResult,
			RefusalReason:           searchMetrics.RefusalReason,
			CitationSupported:       searchMetrics.CitationSupported,
			CitationSupportScore:    searchMetrics.CitationSupportScore,
			RewriteGainBucket:       "not_applied",
			UnsupportedClaimCount:   searchMetrics.UnsupportedClaimCount,
			CitationCheckVersion:    searchMetrics.CitationCheckVersion,
			CitationCheckLatencyMs:  searchMetrics.CitationCheckLatencyMs,
			CitationCheckError:      searchMetrics.CitationCheckError,
			SemanticCacheEnabled:    searchMetrics.SemanticCacheEnabled,
			SemanticCacheHit:        searchMetrics.SemanticCacheHit,
			SemanticCacheLookupMs:   searchMetrics.SemanticCacheLookupMs,
			SemanticCacheSimilarity: searchMetrics.SemanticCacheSimilarity,
			SemanticCacheEntryID:    searchMetrics.SemanticCacheEntryID,
			SemanticCacheReason:     searchMetrics.SemanticCacheReason,
			EmbeddingCacheEnabled:   searchMetrics.EmbeddingCacheEnabled,
			EmbeddingCacheHit:       searchMetrics.EmbeddingCacheHit,
			EmbeddingCacheLookupMs:  searchMetrics.EmbeddingCacheLookupMs,
			EmbeddingCacheReason:    searchMetrics.EmbeddingCacheReason,
			ResultStatus:            model.RetrieveResultStatusSuccess,
			EmbeddingMs:             searchMetrics.EmbeddingMs,
			PostprocessMs:           searchMetrics.PostprocessMs,
			DurationMs:              hit.LookupMs,
			TimeoutMs:               retrieveTimeout.Milliseconds(),
		}
		enrichRetrieveLogWithPlatformContext(ctx, c, retrieveLog, "allowed")
		// 语义缓存命中同样要保存可诊断的 Trace：本次没有执行召回与重排，
		// 因此只记录缓存查找与被复用的最终上下文，不伪造未发生的阶段事实。
		retrieveLog.DebugTrace = retrievalapp.EncodeDebugTraceResponse(retrievalapp.BuildDebugTraceResponse(
			buildDebugTraceLogInput(retrieveLog),
			searchMetrics,
			hit.Response.Items,
			retrievalapp.BuildSemanticCacheDebugTrace(retrievalapp.SemanticCacheTraceInput{
				Query:       req.Query,
				Items:       toDebugDocuments(hit.Response.Items),
				EmbeddingMs: hit.EmbeddingMs,
				LookupMs:    semanticCacheTrace.LookupMs,
			}),
			buildDebugTraceThresholds(),
		))
		persistRetrieveLog(retrieveLog)
		costTrace := buildRetrieveCostTrace(retrieveLog)
		persistCostTrace(costTrace)
		if costTrace != nil {
			metrics.ObserveSemanticCacheSavedCost(costTrace.CacheSavedRetrievalCost, costTrace.CacheSavedRerankCost)
		}

		if config.Global.RAG.FeatureFlags.EnableRetrieveAudit {
			log.Printf(
				"[KB Retrieve] source_api=legacy_kb request_id=%s strategy=%s release_stage=%s release_reason=%q query=%q final_query=%q semantic_cache_enabled=%t semantic_cache_hit=%t semantic_cache_reason=%q semantic_cache_entry_id=%s semantic_cache_similarity=%.4f semantic_cache_lookup_ms=%d semantic_cache_candidates=%d user_id=%d kb_ids=%v expr=%q topk=%d final_count=%d duration_ms=%d result_status=%s",
				requestID,
				retrieveLog.Strategy,
				retrieveLog.ReleaseStage,
				retrieveLog.ReleaseReason,
				req.Query,
				retrieveLog.FinalQuery,
				retrieveLog.SemanticCacheEnabled,
				true,
				retrieveLog.SemanticCacheReason,
				retrieveLog.SemanticCacheEntryID,
				retrieveLog.SemanticCacheSimilarity,
				retrieveLog.SemanticCacheLookupMs,
				semanticCacheTrace.CandidateCount,
				userID,
				kbIDs,
				expr,
				topK,
				len(hit.Response.Items),
				hit.LookupMs,
				string(retrieveLog.ResultStatus),
			)
		}

		metricsResultCount = len(hit.Response.Items)
		response.Success(ctx, c, hit.Response)
		return
	}

	start := time.Now()
	executor := retrievalapp.NewRetrieveExecutor(manager, retriever)
	executorTargets := make([]retrievalapp.RetrieveTargetSpec, len(targets))
	for i, t := range targets {
		executorTargets[i] = retrievalapp.RetrieveTargetSpec{
			Collection: t.Collection,
			KBIDs:      t.KBIDs,
		}
	}
	searchResult, searchErr := executor.ExecuteSearch(retrieveCtx, retrievalapp.ExecuteSearchParams{
		Query:              req.Query,
		TopK:               topK,
		RequestID:          requestID,
		QueryType:          queryType,
		UseHybrid:          useHybrid,
		Targets:            executorTargets,
		Collection:         collection,
		ExperimentDecision: experimentDecision,
	})
	durationMs := time.Since(start).Milliseconds()
	if searchResult == nil {
		searchResult = &retrievalapp.SearchResult{}
	}
	searchResult.Metrics.SemanticCacheEnabled = semanticCacheEnabled
	searchResult.Metrics.SemanticCacheHit = semanticCacheTrace.Hit
	searchResult.Metrics.SemanticCacheLookupMs = semanticCacheTrace.LookupMs
	searchResult.Metrics.SemanticCacheSimilarity = semanticCacheTrace.Similarity
	searchResult.Metrics.SemanticCacheEntryID = semanticCacheTrace.EntryID
	searchResult.Metrics.SemanticCacheReason = semanticCacheTrace.Reason
	searchResult.Metrics.SemanticCacheCandidateCount = semanticCacheTrace.CandidateCount
	searchResult.Metrics.SemanticCacheThreshold = semanticCacheTrace.Threshold
	searchResult.Metrics.SemanticCacheHighestSimilarity = semanticCacheTrace.HighestSimilarity
	searchResult.Metrics.Strategy = releaseDecision.Strategy
	searchResult.Metrics.ReleaseStage = releaseDecision.Stage
	searchResult.Metrics.ReleaseReason = releaseDecision.Reason
	searchResult.Metrics.QueryType = queryType
	searchResult.Metrics.ExperimentID = experimentDecision.ExperimentID
	switch experimentDecision.Group {
	case retrievalapp.ExperimentGroupCandidate, retrievalapp.ExperimentGroupShadow:
		searchResult.Metrics.StrategyVersion = firstNonEmptyString(experimentDecision.CandidateVersion, searchResult.Metrics.StrategyVersion)
	case retrievalapp.ExperimentGroupBaseline:
		searchResult.Metrics.StrategyVersion = firstNonEmptyString(experimentDecision.BaselineVersion, searchResult.Metrics.StrategyVersion)
	}
	searchResult.Metrics.ReleaseID = firstNonEmptyString(experimentDecision.ExperimentID, searchResult.Metrics.ReleaseID)
	searchResult.Metrics.ExperimentGroup = experimentDecision.Group
	searchResult.Metrics.CollectionVersion = firstNonEmptyString(searchResult.Metrics.CollectionVersion, collection)
	if searchResult.Metrics.RetrieverVersion == "" {
		if useHybrid {
			searchResult.Metrics.RetrieverVersion = retrievalapp.HybridRetrieverVersion
		} else {
			searchResult.Metrics.RetrieverVersion = retrievalapp.DenseRetrieverVersion
		}
	}
	if searchErr != nil {
		metricsStatus, metricsErrorCode = classifyRetrieveError(searchErr, retrieveCtx)
		metrics.ObserveRetrieveStrategy(searchResult.Metrics.Strategy, searchResult.Metrics.ReleaseStage, releaseDecision.Reason, metricsStatus)
		metrics.ObserveRetrieveEmptyReason(searchResult.Metrics.Strategy, searchResult.Metrics.ReleaseStage, firstNonEmptyString(searchResult.Metrics.EmptyReason, retrievalapp.EmptyReasonAfterRetrieve))
		errorStatus := classifyRetrieveResultStatus(metricsStatus)
		retrieveLog := &model.KBRetrieveLog{
			RequestID:               requestID,
			ExperimentID:            searchResult.Metrics.ExperimentID,
			ExperimentGroup:         searchResult.Metrics.ExperimentGroup,
			StrategyVersion:         searchResult.Metrics.StrategyVersion,
			FusionStrategy:          searchResult.Metrics.FusionStrategy,
			RRFK:                    searchResult.Metrics.RRFK,
			IndexVersion:            searchResult.Metrics.IndexVersion,
			CollectionVersion:       searchResult.Metrics.CollectionVersion,
			CostTraceID:             searchResult.Metrics.CostTraceID,
			AuditTraceID:            searchResult.Metrics.AuditTraceID,
			ReleaseID:               searchResult.Metrics.ReleaseID,
			UserID:                  userID,
			KBIDs:                   formatKBIDs(kbIDs),
			Query:                   req.Query,
			FinalQuery:              firstNonEmptyString(searchResult.Metrics.FinalQuery, req.Query),
			Expr:                    expr,
			TopK:                    topK,
			CandidateTopK:           searchResult.Metrics.CandidateTopK,
			FinalTopK:               searchResult.Metrics.FinalTopK,
			TokenBudget:             searchResult.Metrics.TokenBudget,
			ContextTokens:           searchResult.Metrics.ContextTokens,
			QueryType:               queryType,
			TruncateReason:          searchResult.Metrics.TruncateReason,
			Rewrite:                 searchResult.Metrics.RewriteQuery,
			RewriteStrategy:         searchResult.Metrics.RewriteStrategy,
			RewriteApplied:          searchResult.Metrics.RewriteApplied,
			Strategy:                searchResult.Metrics.Strategy,
			ReleaseStage:            searchResult.Metrics.ReleaseStage,
			ReleaseReason:           searchResult.Metrics.ReleaseReason,
			Routes:                  resolveRetrieveRoutes(useHybrid),
			Collection:              collection,
			RetrieverVersion:        searchResult.Metrics.RetrieverVersion,
			EmptyReason:             firstNonEmptyString(searchResult.Metrics.EmptyReason, retrievalapp.EmptyReasonAfterRetrieve),
			ParentChildEnabled:      searchResult.Metrics.ParentChildEnabled,
			ParentFillStrategy:      searchResult.Metrics.ParentFillStrategy,
			ParentFillCount:         searchResult.Metrics.ParentFillCount,
			ParentFillFallback:      searchResult.Metrics.ParentFillFallback,
			ParentFillTokens:        searchResult.Metrics.ParentFillTokens,
			TopKDecisionReason:      searchResult.Metrics.TopKDecisionReason,
			EvidenceGateResult:      searchResult.Metrics.EvidenceGateResult,
			RefusalReason:           searchResult.Metrics.RefusalReason,
			CitationSupported:       searchResult.Metrics.CitationSupported,
			CitationSupportScore:    searchResult.Metrics.CitationSupportScore,
			RewriteGainBucket:       retrievalapp.ClassifyRewriteGainBucket(searchResult.Metrics, 0, string(errorStatus)),
			UnsupportedClaimCount:   searchResult.Metrics.UnsupportedClaimCount,
			CitationCheckVersion:    searchResult.Metrics.CitationCheckVersion,
			CitationCheckLatencyMs:  searchResult.Metrics.CitationCheckLatencyMs,
			EvidenceGateError:       searchResult.Metrics.EvidenceGateError,
			CitationCheckError:      searchResult.Metrics.CitationCheckError,
			SemanticCacheEnabled:    searchResult.Metrics.SemanticCacheEnabled,
			SemanticCacheHit:        searchResult.Metrics.SemanticCacheHit,
			SemanticCacheLookupMs:   searchResult.Metrics.SemanticCacheLookupMs,
			SemanticCacheSimilarity: searchResult.Metrics.SemanticCacheSimilarity,
			SemanticCacheEntryID:    searchResult.Metrics.SemanticCacheEntryID,
			SemanticCacheReason:     searchResult.Metrics.SemanticCacheReason,
			EmbeddingCacheEnabled:   searchResult.Metrics.EmbeddingCacheEnabled,
			EmbeddingCacheHit:       searchResult.Metrics.EmbeddingCacheHit,
			EmbeddingCacheLookupMs:  searchResult.Metrics.EmbeddingCacheLookupMs,
			EmbeddingCacheReason:    searchResult.Metrics.EmbeddingCacheReason,
			ResultStatus:            errorStatus,
			ErrorCode:               metricsErrorCode,
			ErrorMsg:                searchErr.Error(),
			EmbeddingMs:             searchResult.Metrics.EmbeddingMs,
			SearchMs:                searchResult.Metrics.SearchMs,
			PostprocessMs:           searchResult.Metrics.PostprocessMs,
			RerankMs:                searchResult.Metrics.RerankMs,
			RerankModel:             searchResult.Metrics.RerankModel,
			DenseHits:               searchResult.Metrics.DenseHits,
			SparseHits:              searchResult.Metrics.SparseHits,
			DenseParticipation:      searchResult.Metrics.DenseParticipation,
			SparseParticipation:     searchResult.Metrics.SparseParticipation,
			PrimaryDenseCount:       searchResult.Metrics.PrimaryDenseCount,
			PrimarySparseCount:      searchResult.Metrics.PrimarySparseCount,
			DualRouteFinalCount:     searchResult.Metrics.DualRouteFinalCount,
			DenseContribution:       searchResult.Metrics.DenseContribution,
			SparseContribution:      searchResult.Metrics.SparseContribution,
			SparseCandidateBefore:   searchResult.Metrics.SparseCandidateBefore,
			SparseCandidateAfter:    searchResult.Metrics.SparseCandidateAfter,
			DurationMs:              durationMs,
			TimeoutMs:               retrieveTimeout.Milliseconds(),
		}
		enrichRetrieveLogWithPlatformContext(ctx, c, retrieveLog, "allowed")
		retrieveLog.DebugTrace = retrievalapp.EncodeDebugTraceResponse(retrievalapp.BuildDebugTraceResponse(
			buildDebugTraceLogInput(retrieveLog),
			searchResult.Metrics,
			nil,
			searchResult.Debug,
			buildDebugTraceThresholds(),
		))
		persistRetrieveLog(retrieveLog)
		costTrace := buildRetrieveCostTrace(retrieveLog)
		persistCostTrace(costTrace)
		if costTrace != nil {
			metrics.ObserveSemanticCacheSavedCost(costTrace.CacheSavedRetrievalCost, costTrace.CacheSavedRerankCost)
		}
		response.ErrorFromErr(ctx, c, myerrors.NewMilvusError("knowledge retrieve failed", searchErr))
		return
	}

	docs := searchResult.Documents
	searchMetrics := searchResult.Metrics
	retrievalapp.AnnotateRetrieveDocs(docs, collection, searchMetrics.RetrieverVersion, useHybrid)
	sortRetrieveDocsByDisplayScore(docs)

	allowedKBs := make(map[uint64]struct{}, len(kbIDs))
	for _, id := range kbIDs {
		allowedKBs[id] = struct{}{}
	}

	queryLower := strings.ToLower(req.Query)
	items := make([]retrieveItem, 0, len(docs))
	for _, doc := range docs {
		if doc == nil {
			continue
		}

		documentID := getUint64Metadata(doc.MetaData, "document_id")
		if documentID == 0 {
			continue
		}
		storedDoc, err := model.KBDocumentDao.GetByID(documentID)
		if err != nil || storedDoc == nil {
			continue
		}
		if _, ok := allowedKBs[storedDoc.KbID]; !ok {
			continue
		}

		route := firstNonEmptyString(getStringMetadata(doc.MetaData, "route"), resolvePrimaryRoute(useHybrid))
		items = append(items, retrieveItem{
			Content: doc.Content,
			Score:   resolveRetrieveItemScore(doc),
			Citation: citation{
				KBID:          storedDoc.KbID,
				DocumentID:    documentID,
				ChunkID:       firstNonEmptyString(doc.ID, getStringMetadata(doc.MetaData, "chunk_id")),
				FileName:      firstNonEmptyString(getStringMetadata(doc.MetaData, "file_name"), storedDoc.FileName),
				ChunkIndex:    getIntMetadata(doc.MetaData, "chunk_index"),
				SnippetOffset: computeSnippetOffset(doc.Content, queryLower),
			},
			Source: source{
				Route:                   route,
				Collection:              firstNonEmptyString(getStringMetadata(doc.MetaData, "collection"), collection),
				RetrieverVersion:        firstNonEmptyString(getStringMetadata(doc.MetaData, "retriever_version"), searchMetrics.RetrieverVersion),
				SplitStrategy:           getStringMetadata(doc.MetaData, "split_strategy"),
				SplitVersion:            getStringMetadata(doc.MetaData, "split_version"),
				SourceFileType:          getStringMetadata(doc.MetaData, "source_file_type"),
				EmbeddingBuildStrategy:  getStringMetadata(doc.MetaData, "embedding_build_strategy"),
				ContextVersion:          getStringMetadata(doc.MetaData, "context_version"),
				EmbeddingContentHash:    getStringMetadata(doc.MetaData, "embedding_content_hash"),
				ContextPrefixHash:       getStringMetadata(doc.MetaData, "context_prefix_hash"),
				SemanticSplitEnabled:    getBoolMetadata(doc.MetaData, "semantic_split_enabled"),
				SemanticBreakpoint:      getStringMetadata(doc.MetaData, "semantic_breakpoint_method"),
				AgenticChunkingMode:     getStringMetadata(doc.MetaData, "agentic_chunking_mode"),
				AgenticShadowGenerated:  getBoolMetadata(doc.MetaData, "agentic_shadow_generated"),
				AgenticShadowCandidates: getIntMetadata(doc.MetaData, "agentic_shadow_candidate_count"),
				ParentChildAvailable:    getBoolMetadata(doc.MetaData, "parent_child_available"),
				ParentID:                getStringMetadata(doc.MetaData, "parent_id"),
				ChildID:                 firstNonEmptyString(getStringMetadata(doc.MetaData, "child_id"), firstNonEmptyString(doc.ID, getStringMetadata(doc.MetaData, "chunk_id"))),
				SectionTitle:            getStringMetadata(doc.MetaData, "section_title"),
				HierarchyPath:           getStringMetadata(doc.MetaData, "hierarchy_path"),
				ParentFillStrategy:      getStringMetadata(doc.MetaData, "parent_fill_strategy"),
				ParentFillTokens:        getIntMetadata(doc.MetaData, "parent_fill_tokens"),
				ParentFillReason:        getStringMetadata(doc.MetaData, "parent_fill_reason"),
				CitationSupported:       getBoolMetadata(doc.MetaData, "citation_supported"),
				CitationSupportScore:    getFloat64Metadata(doc.MetaData, "citation_support_score"),
				CitationCheckVersion:    getStringMetadata(doc.MetaData, "citation_check_version"),
				LowSupportCitation:      getBoolMetadata(doc.MetaData, "low_support_citation"),
			},
		})
	}

	evidenceOutcome := retrievalapp.ResolveEvidenceGateOutcome(req.Query, docs, searchMetrics, retrievalapp.EvidenceGateConfig{
		Enabled:             config.Global.RAG.FeatureFlags.EnableEvidenceRefusal,
		MinRerankScore:      config.Global.RAG.Phase3.EvidenceMinRerankScore,
		MinEvidenceDensity:  config.Global.RAG.Phase3.EvidenceMinDensity,
		MinCitationCoverage: config.Global.RAG.Phase3.EvidenceMinCitationCoverage,
	})
	searchMetrics.EvidenceGateResult = evidenceOutcome.Result
	searchMetrics.RefusalReason = evidenceOutcome.RefusalReason
	searchMetrics.CitationSupportScore = evidenceOutcome.CitationSupportScore
	searchMetrics.EvidenceGateError = evidenceOutcome.Error
	citationCheck := retrievalapp.BuildCitationCheckResponse(searchMetrics)
	refusal := retrievalapp.BuildStandardRefusalPayload(evidenceOutcome)

	resultStatus := model.RetrieveResultStatusSuccess
	emptyReason := searchMetrics.EmptyReason
	if refusal != nil {
		items = []retrieveItem{}
		resultStatus = model.RetrieveResultStatusFilteredOut
		emptyReason = retrievalapp.EmptyReasonEvidenceRefusal
	} else if len(items) == 0 {
		if searchMetrics.HitCount > 0 {
			resultStatus = model.RetrieveResultStatusFilteredOut
			emptyReason = firstNonEmptyString(emptyReason, retrievalapp.EmptyReasonAfterFilter)
		} else {
			resultStatus = model.RetrieveResultStatusNoResult
			emptyReason = firstNonEmptyString(emptyReason, retrievalapp.EmptyReasonAfterRetrieve)
		}
	} else {
		emptyReason = firstNonEmptyString(emptyReason, retrievalapp.EmptyReasonNone)
	}
	searchMetrics.EmptyReason = emptyReason

	metrics.ObserveRetrieveStrategy(searchMetrics.Strategy, searchMetrics.ReleaseStage, searchMetrics.ReleaseReason, string(resultStatus))
	metrics.ObserveRetrieveEmptyReason(searchMetrics.Strategy, searchMetrics.ReleaseStage, emptyReason)
	metrics.ObserveRetrieveRewrite(searchMetrics.Strategy, searchMetrics.ReleaseStage, searchMetrics.RewriteApplied || extractRewriteApplied(docs))
	if searchMetrics.RerankMs > 0 {
		metrics.ObserveRetrieveRerank(searchMetrics.Strategy, searchMetrics.ReleaseStage, firstNonEmptyString(searchMetrics.RerankModel, "none"), "ok", time.Duration(searchMetrics.RerankMs)*time.Millisecond)
	}
	metrics.ObserveRetrieveRouteContribution("dense", searchMetrics.Strategy, searchMetrics.ReleaseStage, countRoute(items, "dense"))
	metrics.ObserveRetrieveRouteContribution("sparse", searchMetrics.Strategy, searchMetrics.ReleaseStage, countRoute(items, "sparse"))

	retrieveLog := &model.KBRetrieveLog{
		RequestID:               requestID,
		ExperimentID:            searchMetrics.ExperimentID,
		ExperimentGroup:         searchMetrics.ExperimentGroup,
		StrategyVersion:         searchMetrics.StrategyVersion,
		FusionStrategy:          searchMetrics.FusionStrategy,
		RRFK:                    searchMetrics.RRFK,
		IndexVersion:            searchMetrics.IndexVersion,
		CollectionVersion:       searchMetrics.CollectionVersion,
		CostTraceID:             searchMetrics.CostTraceID,
		AuditTraceID:            searchMetrics.AuditTraceID,
		ReleaseID:               searchMetrics.ReleaseID,
		UserID:                  userID,
		KBIDs:                   formatKBIDs(kbIDs),
		Query:                   req.Query,
		FinalQuery:              firstNonEmptyString(searchMetrics.FinalQuery, extractFinalQuery(docs), req.Query),
		Expr:                    expr,
		TopK:                    topK,
		CandidateTopK:           searchMetrics.CandidateTopK,
		FinalTopK:               searchMetrics.FinalTopK,
		TokenBudget:             searchMetrics.TokenBudget,
		ContextTokens:           searchMetrics.ContextTokens,
		QueryType:               queryType,
		TruncateReason:          searchMetrics.TruncateReason,
		Rewrite:                 firstNonEmptyString(searchMetrics.RewriteQuery, extractRewriteQuery(docs)),
		RewriteStrategy:         firstNonEmptyString(searchMetrics.RewriteStrategy, extractRewriteStrategy(docs)),
		RewriteApplied:          searchMetrics.RewriteApplied || extractRewriteApplied(docs),
		Strategy:                searchMetrics.Strategy,
		ReleaseStage:            searchMetrics.ReleaseStage,
		ReleaseReason:           searchMetrics.ReleaseReason,
		Routes:                  resolveRetrieveRoutes(useHybrid),
		Collection:              collection,
		RetrieverVersion:        searchMetrics.RetrieverVersion,
		EmptyReason:             emptyReason,
		ParentChildEnabled:      searchMetrics.ParentChildEnabled,
		ParentFillStrategy:      searchMetrics.ParentFillStrategy,
		ParentFillCount:         searchMetrics.ParentFillCount,
		ParentFillFallback:      searchMetrics.ParentFillFallback,
		ParentFillTokens:        searchMetrics.ParentFillTokens,
		TopKDecisionReason:      searchMetrics.TopKDecisionReason,
		FinalCount:              len(items),
		TruncatedCount:          searchMetrics.TruncatedCount,
		DenseHits:               searchMetrics.DenseHits,
		SparseHits:              searchMetrics.SparseHits,
		DenseParticipation:      searchMetrics.DenseParticipation,
		SparseParticipation:     searchMetrics.SparseParticipation,
		PrimaryDenseCount:       searchMetrics.PrimaryDenseCount,
		PrimarySparseCount:      searchMetrics.PrimarySparseCount,
		DualRouteFinalCount:     searchMetrics.DualRouteFinalCount,
		DenseContribution:       searchMetrics.DenseContribution,
		SparseContribution:      searchMetrics.SparseContribution,
		SparseCandidateBefore:   searchMetrics.SparseCandidateBefore,
		SparseCandidateAfter:    searchMetrics.SparseCandidateAfter,
		EvidenceGateResult:      searchMetrics.EvidenceGateResult,
		RefusalReason:           searchMetrics.RefusalReason,
		CitationSupported:       searchMetrics.CitationSupported,
		CitationSupportScore:    searchMetrics.CitationSupportScore,
		RewriteGainBucket:       retrievalapp.ClassifyRewriteGainBucket(searchMetrics, len(items), string(resultStatus)),
		UnsupportedClaimCount:   searchMetrics.UnsupportedClaimCount,
		CitationCheckVersion:    searchMetrics.CitationCheckVersion,
		CitationCheckLatencyMs:  searchMetrics.CitationCheckLatencyMs,
		EvidenceGateError:       searchMetrics.EvidenceGateError,
		CitationCheckError:      searchMetrics.CitationCheckError,
		SemanticCacheEnabled:    searchMetrics.SemanticCacheEnabled,
		SemanticCacheHit:        searchMetrics.SemanticCacheHit,
		SemanticCacheLookupMs:   searchMetrics.SemanticCacheLookupMs,
		SemanticCacheSimilarity: searchMetrics.SemanticCacheSimilarity,
		SemanticCacheEntryID:    searchMetrics.SemanticCacheEntryID,
		SemanticCacheReason:     searchMetrics.SemanticCacheReason,
		EmbeddingCacheEnabled:   searchMetrics.EmbeddingCacheEnabled,
		EmbeddingCacheHit:       searchMetrics.EmbeddingCacheHit,
		EmbeddingCacheLookupMs:  searchMetrics.EmbeddingCacheLookupMs,
		EmbeddingCacheReason:    searchMetrics.EmbeddingCacheReason,
		ResultStatus:            resultStatus,
		EmbeddingMs:             searchMetrics.EmbeddingMs,
		SearchMs:                searchMetrics.SearchMs,
		PostprocessMs:           searchMetrics.PostprocessMs,
		RerankMs:                searchMetrics.RerankMs,
		RerankModel:             searchMetrics.RerankModel,
		DurationMs:              durationMs,
		TimeoutMs:               retrieveTimeout.Milliseconds(),
	}
	enrichRetrieveLogWithPlatformContext(ctx, c, retrieveLog, "allowed")
	retrieveLog.DebugTrace = retrievalapp.EncodeDebugTraceResponse(retrievalapp.BuildDebugTraceResponse(
		buildDebugTraceLogInput(retrieveLog),
		searchMetrics,
		items,
		searchResult.Debug,
		buildDebugTraceThresholds(),
	))
	persistRetrieveLog(retrieveLog)
	costTrace := buildRetrieveCostTrace(retrieveLog)
	persistCostTrace(costTrace)
	if costTrace != nil {
		metrics.ObserveSemanticCacheSavedCost(costTrace.CacheSavedRetrievalCost, costTrace.CacheSavedRerankCost)
	}

	if config.Global.RAG.FeatureFlags.EnableRetrieveAudit {
		log.Printf(
			"[KB Retrieve] source_api=legacy_kb request_id=%s strategy=%s release_stage=%s release_reason=%q query=%q final_query=%q rewrite=%q rewrite_strategy=%q rewrite_applied=%t rewrite_gain_bucket=%q semantic_cache_enabled=%t semantic_cache_hit=%t semantic_cache_reason=%q semantic_cache_entry_id=%s semantic_cache_similarity=%.4f semantic_cache_lookup_ms=%d user_id=%d kb_ids=%v kb_scope=%q expr=%q topk=%d candidate_topk=%d final_topk=%d token_budget=%d truncate_reason=%q topk_decision_reason=%q parent_child_enabled=%t parent_fill_strategy=%q parent_fill_count=%d evidence_gate_result=%q refusal_reason=%q citation_supported=%t citation_support_score=%.4f unsupported_claim_count=%d citation_check_version=%q citation_check_latency_ms=%d citation_check_error=%q evidence_gate_error=%q routes=%q final_count=%d hit_count=%d truncated_count=%d empty_reason=%s dense_hits=%d sparse_hits=%d dense_contrib=%d sparse_contrib=%d rerank_ms=%d duration_ms=%d embedding_ms=%d search_ms=%d postprocess_ms=%d timeout_ms=%d result_status=%s",
			requestID,
			retrieveLog.Strategy,
			retrieveLog.ReleaseStage,
			retrieveLog.ReleaseReason,
			req.Query,
			retrieveLog.FinalQuery,
			retrieveLog.Rewrite,
			retrieveLog.RewriteStrategy,
			retrieveLog.RewriteApplied,
			retrieveLog.RewriteGainBucket,
			retrieveLog.SemanticCacheEnabled,
			retrieveLog.SemanticCacheHit,
			retrieveLog.SemanticCacheReason,
			retrieveLog.SemanticCacheEntryID,
			retrieveLog.SemanticCacheSimilarity,
			retrieveLog.SemanticCacheLookupMs,
			userID,
			kbIDs,
			"global",
			expr,
			topK,
			searchMetrics.CandidateTopK,
			searchMetrics.FinalTopK,
			searchMetrics.TokenBudget,
			searchMetrics.TruncateReason,
			retrieveLog.TopKDecisionReason,
			retrieveLog.ParentChildEnabled,
			retrieveLog.ParentFillStrategy,
			retrieveLog.ParentFillCount,
			retrieveLog.EvidenceGateResult,
			retrieveLog.RefusalReason,
			retrieveLog.CitationSupported,
			retrieveLog.CitationSupportScore,
			retrieveLog.UnsupportedClaimCount,
			retrieveLog.CitationCheckVersion,
			retrieveLog.CitationCheckLatencyMs,
			retrieveLog.CitationCheckError,
			retrieveLog.EvidenceGateError,
			retrieveLog.Routes,
			len(items),
			searchMetrics.HitCount,
			searchMetrics.TruncatedCount,
			retrieveLog.EmptyReason,
			retrieveLog.DenseHits,
			retrieveLog.SparseHits,
			retrieveLog.DenseContribution,
			retrieveLog.SparseContribution,
			retrieveLog.RerankMs,
			durationMs,
			searchMetrics.EmbeddingMs,
			searchMetrics.SearchMs,
			searchMetrics.PostprocessMs,
			retrieveTimeout.Milliseconds(),
			string(resultStatus),
		)
	}

	metricsResultCount = len(items)

	// L3: 语义缓存回填（异步）
	scheduleSemanticCacheBackfill(
		semanticCacheBackfillInput{
			cacheFingerprint:   fingerprint,
			RequestID:          requestID,
			TenantID:           identity.TenantID,
			Query:              req.Query,
			TopK:               topK,
			KBIDs:              kbIDs,
			QueryType:          queryType,
			StrategyVersion:    semanticCacheStrategyVersion,
			ExperimentDecision: experimentDecision,
			DebugRequested:     isSemanticCacheDebugRequest(c),
			RetrieverVersion:   searchMetrics.RetrieverVersion,
			Response: retrieveResponse{
				RequestID:          requestID,
				Items:              items,
				EvidenceGateResult: searchMetrics.EvidenceGateResult,
				CitationCheck:      citationCheck,
				Refusal:            refusal,
			},
			ResultStatus: resultStatus,
		},
		cacheStore,
		resolveSemanticCacheEmbedder(manager),
	)

	response.Success(ctx, c, retrieveResponse{
		RequestID:          requestID,
		Items:              items,
		EvidenceGateResult: searchMetrics.EvidenceGateResult,
		CitationCheck:      citationCheck,
		Refusal:            refusal,
	})
}

func resolveRetrieveItemScore(doc *schema.Document) float64 {
	return readRetrieveDocScore(doc)
}

func resolveAppErrorCode(err error, fallback string) string {
	if err == nil {
		return fallback
	}
	var appErr *myerrors.AppError
	if errors.As(err, &appErr) && appErr != nil {
		return strings.ToLower(string(appErr.Code))
	}
	return fallback
}

func resolveRetrieveRoutes(useHybrid bool) string {
	if useHybrid {
		return "dense+sparse"
	}
	return "dense"
}

func resolvePrimaryRoute(useHybrid bool) string {
	if useHybrid {
		return "hybrid"
	}
	return "dense"
}

func extractFinalQuery(docs []*schema.Document) string {
	return getStringMetadataFromDocs(docs, "final_query")
}

func extractRewriteQuery(docs []*schema.Document) string {
	return getStringMetadataFromDocs(docs, "rewrite_query")
}

func extractRewriteStrategy(docs []*schema.Document) string {
	return getStringMetadataFromDocs(docs, "rewrite_strategy")
}

func extractRewriteApplied(docs []*schema.Document) bool {
	for _, doc := range docs {
		if doc == nil || doc.MetaData == nil {
			continue
		}
		if value, ok := doc.MetaData["rewrite_applied"]; ok {
			switch v := value.(type) {
			case bool:
				return v
			case string:
				return strings.EqualFold(strings.TrimSpace(v), "true")
			}
		}
	}
	return false
}

func getStringMetadataFromDocs(docs []*schema.Document, key string) string {
	for _, doc := range docs {
		if value := getStringMetadata(doc.MetaData, key); value != "" {
			return value
		}
	}
	return ""
}

func buildRetrieveDebugTrace(
	logEntry *model.KBRetrieveLog,
	searchMetrics retrievalapp.SearchMetrics,
	docs []*schema.Document,
	items []retrieveItem,
) retrieveDebugTrace {
	trace := retrieveDebugTrace{
		Query: retrieveDebugQueryView{
			Original: firstNonEmptyString(searchMetrics.OriginalQuery, searchMetrics.FinalQuery, searchMetrics.RewriteQuery, func() string {
				if logEntry != nil {
					return logEntry.Query
				}
				return ""
			}()),
			Rewrite: firstNonEmptyString(searchMetrics.RewriteQuery, func() string {
				if logEntry != nil {
					return logEntry.Rewrite
				}
				return ""
			}()),
			Final: firstNonEmptyString(searchMetrics.FinalQuery, func() string {
				if logEntry != nil {
					return logEntry.FinalQuery
				}
				return ""
			}()),
		},
		Routes: []retrieveDebugRouteView{
			{
				Route:           "dense",
				FinalQuery:      firstNonEmptyString(searchMetrics.DenseQuery, searchMetrics.FinalQuery),
				RewriteStrategy: searchMetrics.RouteRewriteDense,
				Hits:            searchMetrics.DenseHits,
				Participation:   searchMetrics.DenseParticipation,
				PrimaryCount:    searchMetrics.PrimaryDenseCount,
				Contribution:    searchMetrics.DenseContribution,
			},
			{
				Route:           "sparse",
				FinalQuery:      firstNonEmptyString(searchMetrics.SparseQuery, searchMetrics.FinalQuery),
				RewriteStrategy: searchMetrics.RouteRewriteSparse,
				Hits:            searchMetrics.SparseHits,
				Participation:   searchMetrics.SparseParticipation,
				PrimaryCount:    searchMetrics.PrimarySparseCount,
				Contribution:    searchMetrics.SparseContribution,
			},
		},
		TopK: retrieveDebugTopKView{
			CandidateTopK:        searchMetrics.CandidateTopK,
			FinalTopK:            searchMetrics.FinalTopK,
			TokenBudget:          searchMetrics.TokenBudget,
			TokenBudgetRemaining: searchMetrics.TokenBudgetRemain,
			ContextTokens:        searchMetrics.ContextTokens,
			TruncateReason:       searchMetrics.TruncateReason,
			PolicyVersion:        searchMetrics.TopKPolicyVersion,
			ScoreDistribution:    searchMetrics.ScoreDistribution,
			RerankGap:            searchMetrics.RerankGap,
			EvidenceDensity:      searchMetrics.EvidenceDensity,
			DecisionReason: firstNonEmptyString(searchMetrics.TopKDecisionReason, func() string {
				if logEntry != nil {
					return logEntry.TopKDecisionReason
				}
				return ""
			}()),
		},
		ParentChild: retrieveDebugParentChildView{
			Enabled: searchMetrics.ParentChildEnabled,
			Strategy: firstNonEmptyString(searchMetrics.ParentFillStrategy, func() string {
				if logEntry != nil {
					return logEntry.ParentFillStrategy
				}
				return ""
			}()),
			FillCount: maxInt(searchMetrics.ParentFillCount, func() int {
				if logEntry != nil {
					return logEntry.ParentFillCount
				}
				return 0
			}()),
			FallbackCount: maxInt(searchMetrics.ParentFillFallback, func() int {
				if logEntry != nil {
					return logEntry.ParentFillFallback
				}
				return 0
			}()),
			FillTokens: maxInt(searchMetrics.ParentFillTokens, func() int {
				if logEntry != nil {
					return logEntry.ParentFillTokens
				}
				return 0
			}()),
			Items: buildParentFillDebugItems(docs),
		},
		Rewrite: retrieveDebugRewriteView{
			Applied: searchMetrics.RewriteApplied,
			Strategy: firstNonEmptyString(searchMetrics.RewriteStrategy, func() string {
				if logEntry != nil {
					return logEntry.RewriteStrategy
				}
				return ""
			}()),
			GainBucket: func() string {
				if logEntry != nil {
					return logEntry.RewriteGainBucket
				}
				return ""
			}(),
			DenseQuery:          searchMetrics.DenseQuery,
			SparseQuery:         searchMetrics.SparseQuery,
			TermDictScope:       searchMetrics.TermDictScope,
			TermDictVersion:     searchMetrics.TermDictVersion,
			TermHits:            append([]string(nil), searchMetrics.TermHits...),
			ModelApplied:        searchMetrics.ModelRewriteApplied,
			ModelShadow:         searchMetrics.ModelRewriteShadow,
			ModelRiskLevel:      searchMetrics.ModelRewriteRiskLevel,
			ModelTerms:          append([]string(nil), searchMetrics.ModelRewriteTerms...),
			RouteDenseStrategy:  searchMetrics.RouteRewriteDense,
			RouteSparseStrategy: searchMetrics.RouteRewriteSparse,
		},
		EvidenceGate: retrieveDebugEvidenceView{
			Result: firstNonEmptyString(searchMetrics.EvidenceGateResult, func() string {
				if logEntry != nil {
					return logEntry.EvidenceGateResult
				}
				return ""
			}()),
			RefusalReason: firstNonEmptyString(searchMetrics.RefusalReason, func() string {
				if logEntry != nil {
					return logEntry.RefusalReason
				}
				return ""
			}()),
			CitationSupportScore: firstNonEmptyFloat(searchMetrics.CitationSupportScore, func() float64 {
				if logEntry != nil {
					return logEntry.CitationSupportScore
				}
				return 0
			}()),
			UnsupportedClaims: append([]string(nil), searchMetrics.UnsupportedClaims...),
			UnsupportedCount: maxInt(searchMetrics.UnsupportedClaimCount, func() int {
				if logEntry != nil {
					return logEntry.UnsupportedClaimCount
				}
				return 0
			}()),
			Error: firstNonEmptyString(searchMetrics.EvidenceGateError, func() string {
				if logEntry != nil {
					return logEntry.EvidenceGateError
				}
				return ""
			}()),
		},
		CitationCheck: retrieveDebugCitationView{
			Supported: searchMetrics.CitationSupported,
			SupportScore: firstNonEmptyFloat(searchMetrics.CitationSupportScore, func() float64 {
				if logEntry != nil {
					return logEntry.CitationSupportScore
				}
				return 0
			}()),
			UnsupportedCount: maxInt(searchMetrics.UnsupportedClaimCount, func() int {
				if logEntry != nil {
					return logEntry.UnsupportedClaimCount
				}
				return 0
			}()),
			Version: firstNonEmptyString(searchMetrics.CitationCheckVersion, func() string {
				if logEntry != nil {
					return logEntry.CitationCheckVersion
				}
				return ""
			}()),
			LatencyMs: maxInt64(searchMetrics.CitationCheckLatencyMs, func() int64 {
				if logEntry != nil {
					return logEntry.CitationCheckLatencyMs
				}
				return 0
			}()),
			Error: firstNonEmptyString(searchMetrics.CitationCheckError, func() string {
				if logEntry != nil {
					return logEntry.CitationCheckError
				}
				return ""
			}()),
		},
		FinalItems: items,
	}
	if logEntry != nil {
		trace.RequestID = logEntry.RequestID
		trace.Strategy = logEntry.Strategy
		trace.FusionStrategy = logEntry.FusionStrategy
		trace.RRFK = logEntry.RRFK
		trace.ReleaseStage = logEntry.ReleaseStage
		trace.ReleaseReason = logEntry.ReleaseReason
		trace.ResultStatus = string(logEntry.ResultStatus)
		trace.EmptyReason = logEntry.EmptyReason
		trace.FinalCount = logEntry.FinalCount
		trace.Collection = logEntry.Collection
		trace.RetrieverVersion = logEntry.RetrieverVersion
		trace.DenseHits = logEntry.DenseHits
		trace.SparseHits = logEntry.SparseHits
		trace.DenseParticipation = logEntry.DenseParticipation
		trace.SparseParticipation = logEntry.SparseParticipation
		trace.PrimaryDenseCount = logEntry.PrimaryDenseCount
		trace.PrimarySparseCount = logEntry.PrimarySparseCount
		trace.DualRouteFinalCount = logEntry.DualRouteFinalCount
		trace.DenseContribution = logEntry.DenseContribution
		trace.SparseContribution = logEntry.SparseContribution
	}
	if trace.RequestID == "" {
		trace.RequestID = "unknown"
	}
	return trace
}

func buildParentFillDebugItems(docs []*schema.Document) []retrieveDebugParentFillItem {
	if len(docs) == 0 {
		return nil
	}
	items := make([]retrieveDebugParentFillItem, 0, len(docs))
	for _, doc := range docs {
		if doc == nil || doc.MetaData == nil {
			continue
		}
		before := getStringMetadata(doc.MetaData, "original_child_content")
		after := strings.TrimSpace(doc.Content)
		items = append(items, retrieveDebugParentFillItem{
			ChunkID:          firstNonEmptyString(getStringMetadata(doc.MetaData, "child_id"), getStringMetadata(doc.MetaData, "chunk_id"), doc.ID),
			ParentID:         getStringMetadata(doc.MetaData, "parent_id"),
			Strategy:         getStringMetadata(doc.MetaData, "parent_fill_strategy"),
			Reason:           getStringMetadata(doc.MetaData, "parent_fill_reason"),
			Applied:          getBoolMetadata(doc.MetaData, "parent_fill_applied"),
			FillCount:        getIntMetadata(doc.MetaData, "parent_fill_count"),
			FillTokens:       getIntMetadata(doc.MetaData, "parent_fill_tokens"),
			BeforeContent:    before,
			AfterContent:     after,
			OriginalChildLen: len([]rune(before)),
			FilledContentLen: len([]rune(after)),
		})
	}
	return items
}

func encodeRetrieveDebugTrace(trace retrieveDebugTrace) string {
	data, err := json.Marshal(trace)
	if err != nil {
		return ""
	}
	return string(data)
}

func decodeRetrieveDebugTrace(raw string) (*retrieveDebugTrace, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	var trace retrieveDebugTrace
	if err := json.Unmarshal([]byte(raw), &trace); err != nil {
		return nil, err
	}
	return &trace, nil
}

func classifyRetrieveError(err error, retrieveCtx context.Context) (string, string) {
	if err == nil {
		return "success", "none"
	}
	errText := strings.ToLower(err.Error())
	if errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(retrieveCtx.Err(), context.DeadlineExceeded) ||
		strings.Contains(errText, "timeout") ||
		strings.Contains(errText, "deadline exceeded") {
		return "timeout", "timeout"
	}
	return "error", "milvus_error"
}

func resolveRetrieveTimeout() time.Duration {
	timeoutMs := config.Global.RAG.Thresholds.RetrieveTimeoutMS
	if timeoutMs <= 0 {
		return defaultRetrieveTimeout
	}
	return time.Duration(timeoutMs) * time.Millisecond
}

func allowRetrieveForUser(userID uint) bool {
	limit := config.Global.RAG.Thresholds.UserQPSLimit
	if limit <= 0 {
		return true
	}

	retrieveLimiterMu.Lock()
	limiter, exists := retrieveLimiters[userID]
	if !exists {
		burst := limit
		if burst < 1 {
			burst = 1
		}
		limiter = rate.NewLimiter(rate.Limit(limit), burst)
		retrieveLimiters[userID] = limiter
	}
	retrieveLimiterMu.Unlock()

	return limiter.Allow()
}

func mustKnowledgeBaseExist(kbID uint64) (*model.KBKnowledgeBase, error) {
	kb, err := model.KBKnowledgeBaseDao.GetByID(kbID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, myerrors.NewNotFoundError("knowledge base")
		}
		return nil, myerrors.NewDBError("failed to get knowledge base", err)
	}
	return kb, nil
}

func mustKnowledgeBaseExistForActor(c *app.RequestContext, kbID uint64) (*model.KBKnowledgeBase, error) {
	kb, err := mustKnowledgeBaseExist(kbID)
	if err != nil {
		return nil, err
	}
	if !isKnowledgeBaseAccessibleToActor(kb, getCurrentTenantID(c), middleware.GetUserID(c)) {
		return nil, myerrors.NewNotFoundError("knowledge base")
	}
	return kb, nil
}

func mustDocumentExistForActor(c *app.RequestContext, documentID uint64) (*model.KBDocument, error) {
	doc, err := model.KBDocumentDao.GetByID(documentID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, myerrors.NewNotFoundError("document")
		}
		return nil, myerrors.NewDBError("failed to get document", err)
	}
	if _, err := mustKnowledgeBaseExistForActor(c, doc.KbID); err != nil {
		return nil, err
	}
	return doc, nil
}

func mustJobExistForActor(c *app.RequestContext, jobID uint64) (*model.KBIngestJob, error) {
	job, err := model.KBIngestJobDao.GetByID(jobID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, myerrors.NewNotFoundError("job")
		}
		return nil, myerrors.NewDBError("failed to get job", err)
	}
	if _, err := mustKnowledgeBaseExistForActor(c, job.KbID); err != nil {
		return nil, err
	}
	return job, nil
}

func getCurrentTenantID(c *app.RequestContext) uint64 {
	if c == nil {
		return 0
	}
	tid, ok := c.Get("tenant_id")
	if !ok {
		return 0
	}
	switch v := tid.(type) {
	case uint64:
		return v
	case uint:
		return uint64(v)
	case uint32:
		return uint64(v)
	case int:
		if v > 0 {
			return uint64(v)
		}
	case int64:
		if v > 0 {
			return uint64(v)
		}
	case float64:
		if v > 0 {
			return uint64(v)
		}
	}
	return 0
}

// actorScope 从请求上下文构建操作者作用域，供 application 服务消费。
// 保留 tenant legacy fallback 语义：tenantID 与 userID 由 getCurrentTenantID 和 middleware 提供。
func actorScope(c *app.RequestContext) kbdomain.ActorScope {
	return kbdomain.ActorScope{
		TenantID: getCurrentTenantID(c),
		UserID:   middleware.GetUserID(c),
	}
}

func isKnowledgeBaseAccessibleToActor(kb *model.KBKnowledgeBase, tenantID uint64, userID uint) bool {
	if kb == nil || userID == 0 {
		return false
	}
	if tenantID > 0 && kb.TenantID > 0 {
		return kb.TenantID == tenantID
	}
	return kb.UserID == userID
}

func applyActorIsolationScope(query *gorm.DB, tenantID uint64, userID uint, tenantColumn, userColumn string) *gorm.DB {
	if tenantID > 0 {
		return query.Where(
			fmt.Sprintf("(%s = ? OR (%s = 0 AND %s = ?))", tenantColumn, tenantColumn, userColumn),
			tenantID,
			userID,
		)
	}
	if userID > 0 {
		return query.Where(fmt.Sprintf("%s = ?", userColumn), userID)
	}
	return query.Where("1 = 0")
}

// getPagination 从查询参数解析分页 page 与 page_size。
// 解析规则：
//   - page 默认 1，<=0 时回退为 1。
//   - page_size 经 clampPageSize 规范化：默认 defaultKBPageSize，<=0 回退默认值，超过 maxKBPageSize 截断为 100。
//
// 该函数是 KB 上下文所有列表 API 的统一分页入口，修复此处即可覆盖
// KB 列表、文档列表、任务列表、审计/告警/成本/评测/策略版本/检索审计/入库日志等列表接口。
func getPagination(c *app.RequestContext) (int, int) {
	page := getIntWithDefault(string(c.Query("page")), 1)
	if page <= 0 {
		page = 1
	}
	pageSize := clampPageSize(getIntWithDefault(string(c.Query("page_size")), defaultKBPageSize))
	return page, pageSize
}

// clampPageSize 将 page_size 规范化到 [defaultKBPageSize, maxKBPageSize] 区间。
// FUNC-02：统一分页上限，防止恶意传入超大 page_size 拖垮数据库与内存。
//   - pageSize <= 0 时回退为默认值 defaultKBPageSize（10）。
//   - pageSize > maxKBPageSize（100）时截断为 100，采用截断而非 400 报错，对调用方更友好。
//   - 其余原值返回。
//
// 提取为纯函数以便单元测试覆盖边界值（见 handler_func_test.go）。
func clampPageSize(pageSize int) int {
	if pageSize <= 0 {
		return defaultKBPageSize
	}
	if pageSize > maxKBPageSize {
		return maxKBPageSize
	}
	return pageSize
}

func parseOptionalRFC3339Query(c *app.RequestContext, field string) (*time.Time, error) {
	raw := strings.TrimSpace(string(c.Query(field)))
	if raw == "" {
		return nil, nil
	}

	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, fmt.Errorf("%s must be a valid RFC3339 timestamp", field)
	}

	parsed = parsed.UTC()
	return &parsed, nil
}

func clampTopK(topK int) int {
	if topK <= 0 {
		return defaultRetrieveTopK
	}
	if topK > maxRetrieveTopK {
		return maxRetrieveTopK
	}
	return topK
}

func getKnowledgeOSS() (storage.OSS, error) {
	wd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	return storage.NewLocalOSS(filepath.Join(wd, "uploads", "knowledge"))
}

func validateKnowledgeFile(fileHeader *multipart.FileHeader) (string, error) {
	if fileHeader == nil {
		return "", fmt.Errorf("file is required")
	}
	if fileHeader.Size > maxKnowledgeFileSize {
		return "", fmt.Errorf("file size cannot exceed 20MB")
	}

	ext := strings.ToLower(filepath.Ext(fileHeader.Filename))
	switch ext {
	case ".pdf":
		return "pdf", nil
	case ".txt":
		return "txt", nil
	case ".md":
		return "md", nil
	case ".markdown":
		return "markdown", nil
	case ".docx":
		return "docx", nil
	case ".html":
		return "html", nil
	case ".htm":
		return "htm", nil
	default:
		return "", fmt.Errorf("only pdf/txt/md/markdown/docx/html/htm files are supported")
	}
}

func readKnowledgeFile(fileHeader *multipart.FileHeader) ([]byte, string, error) {
	file, err := fileHeader.Open()
	if err != nil {
		return nil, "", fmt.Errorf("failed to open uploaded file: %w", err)
	}
	defer func(file multipart.File) {
		_ = file.Close()
	}(file)

	content, err := io.ReadAll(io.LimitReader(file, maxKnowledgeFileSize+1))
	if err != nil {
		return nil, "", fmt.Errorf("failed to read uploaded file: %w", err)
	}
	if len(content) == 0 {
		return nil, "", fmt.Errorf("uploaded file is empty")
	}
	if len(content) > maxKnowledgeFileSize {
		return nil, "", fmt.Errorf("file size cannot exceed 20MB")
	}

	sum := sha256.Sum256(content)
	return content, hex.EncodeToString(sum[:]), nil
}

func buildKnowledgeObjectKey(kbID uint64, fileName string) string {
	safeName := strings.ReplaceAll(filepath.Base(fileName), " ", "_")
	return fmt.Sprintf("kb_%d_%d_%s", kbID, time.Now().UnixNano(), safeName)
}

func resolveRetrieveKBIDs(req retrieveRequest, activeKBIDs []uint64) []uint64 {
	activeSet := make(map[uint64]struct{}, len(activeKBIDs))
	for _, id := range activeKBIDs {
		if id > 0 {
			activeSet[id] = struct{}{}
		}
	}
	if len(activeSet) == 0 {
		return nil
	}

	candidates := make([]uint64, 0, len(req.KBIDs)+1)
	for _, id := range req.KBIDs {
		if id > 0 {
			candidates = append(candidates, id)
		}
	}
	if req.KBID > 0 {
		candidates = append(candidates, req.KBID)
	}

	if len(candidates) == 0 {
		result := make([]uint64, 0, len(activeSet))
		for id := range activeSet {
			result = append(result, id)
		}
		return result
	}

	result := make([]uint64, 0, len(candidates))
	seen := make(map[uint64]struct{}, len(candidates))
	for _, id := range candidates {
		if _, ok := activeSet[id]; !ok {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result
}

func buildKBFilterExpr(kbIDs []uint64) string {
	if len(kbIDs) == 0 {
		return ""
	}
	if len(kbIDs) == 1 {
		return fmt.Sprintf("metadata['kb_id'] == %d", kbIDs[0])
	}

	conditions := make([]string, 0, len(kbIDs))
	for _, id := range kbIDs {
		if id == 0 {
			continue
		}
		conditions = append(conditions, fmt.Sprintf("metadata['kb_id'] == %d", id))
	}
	if len(conditions) == 0 {
		return ""
	}
	return "(" + strings.Join(conditions, " || ") + ")"
}

func parseUint64(raw string, field string) (uint64, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return 0, fmt.Errorf("%s is required", field)
	}
	parsed, err := strconv.ParseUint(value, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s must be a valid integer", field)
	}
	return parsed, nil
}

func getIntWithDefault(raw string, fallback int) int {
	value := strings.TrimSpace(raw)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func getUint64Metadata(metadata map[string]interface{}, key string) uint64 {
	if metadata == nil {
		return 0
	}
	switch value := metadata[key].(type) {
	case uint64:
		return value
	case uint32:
		return uint64(value)
	case uint:
		return uint64(value)
	case int:
		if value >= 0 {
			return uint64(value)
		}
	case int64:
		if value >= 0 {
			return uint64(value)
		}
	case float64:
		if value >= 0 {
			return uint64(value)
		}
	case float32:
		if value >= 0 {
			return uint64(value)
		}
	case string:
		parsed, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64)
		if err == nil {
			return parsed
		}
	}
	return 0
}

func getIntMetadata(metadata map[string]interface{}, key string) int {
	if metadata == nil {
		return 0
	}
	switch value := metadata[key].(type) {
	case int:
		return value
	case int64:
		return int(value)
	case uint64:
		return int(value)
	case float64:
		return int(value)
	case float32:
		return int(value)
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(value))
		if err == nil {
			return parsed
		}
	}
	return 0
}

func getFloat64Metadata(metadata map[string]interface{}, key string) float64 {
	if metadata == nil {
		return 0
	}
	switch value := metadata[key].(type) {
	case float64:
		return value
	case float32:
		return float64(value)
	case int:
		return float64(value)
	case int64:
		return float64(value)
	case uint64:
		return float64(value)
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err == nil {
			return parsed
		}
	}
	return 0
}

func getBoolMetadata(metadata map[string]interface{}, key string) bool {
	if metadata == nil {
		return false
	}
	value, ok := metadata[key]
	if !ok || value == nil {
		return false
	}
	switch v := value.(type) {
	case bool:
		return v
	case string:
		return strings.EqualFold(strings.TrimSpace(v), "true")
	default:
		return strings.EqualFold(strings.TrimSpace(fmt.Sprint(v)), "true")
	}
}

func getStringMetadata(metadata map[string]interface{}, key string) string {
	if metadata == nil {
		return ""
	}
	switch value := metadata[key].(type) {
	case string:
		return value
	case []byte:
		return string(value)
	default:
		if value != nil {
			return fmt.Sprint(value)
		}
	}
	return ""
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func firstNonEmptyFloat(primary float64, fallback float64) float64 {
	if primary > 0 {
		return primary
	}
	return fallback
}

func maxInt(a int, b int) int {
	if b > a {
		return b
	}
	return a
}

func maxInt64(a int64, b int64) int64 {
	if b > a {
		return b
	}
	return a
}

func maxFloat64(a float64, b float64) float64 {
	if b > a {
		return b
	}
	return a
}

func getOperationReason(c *app.RequestContext) string {
	reason := strings.TrimSpace(string(c.Query("operation_reason")))
	if reason != "" {
		return reason
	}
	return strings.TrimSpace(c.PostForm("operation_reason"))
}

func computeSnippetOffset(content, queryLower string) int {
	if queryLower == "" || content == "" {
		return -1
	}
	idx := strings.Index(strings.ToLower(content), queryLower)
	if idx >= 0 {
		return idx
	}
	words := strings.Fields(queryLower)
	if len(words) > 0 {
		idx = strings.Index(strings.ToLower(content), words[0])
		if idx >= 0 {
			return idx
		}
	}
	return -1
}

// toDebugDocuments 把公共检索结果转换为 Debug Trace 文档快照。
// 只保留排名诊断需要的引用与分数，不写入正文，避免 Trace 携带完整候选内容。
func toDebugDocuments(items []retrieveItem) []retrievalapp.DebugDocument {
	if len(items) == 0 {
		return nil
	}
	documents := make([]retrievalapp.DebugDocument, 0, len(items))
	for _, item := range items {
		documents = append(documents, retrievalapp.DebugDocument{
			DocumentID: item.Citation.DocumentID,
			ChunkID:    item.Citation.ChunkID,
			FileName:   item.Citation.FileName,
			Route:      item.Source.Route,
			Score:      item.Score,
			Collection: item.Source.Collection,
		})
	}
	return documents
}

// retrieveLogPersistTimeout 同步写入检索日志的最长等待时间。
// 数据库卡顿时不能无限阻塞 /v1/retrieve：超时后立即返回，写入仍在后台继续，
// 同时记录超时并进入补偿队列。测试可覆盖该变量。
var retrieveLogPersistTimeout = 800 * time.Millisecond

// persistRetrieveLog 同步持久化检索日志（含 Debug Trace），并带明确超时。
// 必须在 /v1/retrieve 返回 request_id 之前完成写入：否则外部 Agent 紧接着调用
// GET /v1/retrieve/{request_id}/diagnosis 会因为记录尚未落库而收到 404，
// 而契约规定该窗口只能是 200 或 409 TRACE_NOT_READY。
// 写入失败或超时都不影响检索响应，但 error 必须被检查并进入补偿队列。
func persistRetrieveLog(entry *model.KBRetrieveLog) {
	if repository.GetDB() == nil {
		log.Printf("[KB Retrieve Audit] skip persist because db is not initialized request_id=%s", entry.RequestID)
		return
	}
	done := make(chan error, 1)
	go func() {
		done <- model.KBRetrieveLogDao.Create(entry)
	}()
	timer := time.NewTimer(retrieveLogPersistTimeout)
	defer timer.Stop()
	select {
	case err := <-done:
		if err != nil {
			log.Printf("[KB Retrieve Audit] failed to persist retrieve log request_id=%s err=%v", entry.RequestID, err)
			enqueueRetrieveLogCompensation(entry, "persist_retrieve_log_failed")
		}
	case <-timer.C:
		log.Printf(
			"[KB Retrieve Audit] persist retrieve log timeout request_id=%s timeout=%s",
			entry.RequestID,
			retrieveLogPersistTimeout,
		)
		enqueueRetrieveLogCompensation(entry, "persist_retrieve_log_timeout")
	}
}

// enqueueRetrieveLogCompensation 记录检索日志写入异常并进入补偿队列。
func enqueueRetrieveLogCompensation(entry *model.KBRetrieveLog, reason string) {
	metrics.IncError("retrieve_audit", reason)
	traceID := firstNonEmptyString(entry.AuditTraceID, entry.RequestID)
	governanceinfra.DefaultCompensationQueue().Enqueue(
		"retrieve_audit",
		traceID,
		entry.RequestID,
		reason,
		map[string]interface{}{
			"request_id":       entry.RequestID,
			"audit_trace_id":   entry.AuditTraceID,
			"strategy_version": entry.StrategyVersion,
		},
	)
}

func persistCostTrace(entry *model.KBCostTrace) {
	if entry == nil {
		return
	}
	if repository.GetDB() == nil {
		log.Printf("[KB Cost] skip persist because db is not initialized cost_trace_id=%s", entry.CostTraceID)
		return
	}
	go func() {
		if err := model.KBCostTraceDao.Create(entry); err != nil {
			log.Printf("[KB Cost] failed to persist cost trace cost_trace_id=%s err=%v", entry.CostTraceID, err)
			metrics.IncError("cost_trace", "persist_failed")
		}
	}()
}

func persistAuditEvent(entry *model.KBAuditEvent) {
	if entry == nil {
		return
	}
	if repository.GetDB() == nil {
		log.Printf("[KB Audit] skip persist because db is not initialized audit_trace_id=%s action=%s", entry.AuditTraceID, entry.Action)
		return
	}
	go func() {
		if err := model.KBAuditEventDao.Create(entry); err != nil {
			log.Printf("[KB Audit] failed to persist audit event audit_trace_id=%s action=%s err=%v", entry.AuditTraceID, entry.Action, err)
			metrics.IncError("audit_event", "persist_failed")
			governanceinfra.DefaultCompensationQueue().Enqueue(
				"audit_event",
				firstNonEmptyString(entry.AuditTraceID, entry.RequestID),
				entry.RequestID,
				"persist_audit_event_failed",
				map[string]interface{}{
					"action":        entry.Action,
					"resource_type": entry.ResourceType,
					"resource_id":   entry.ResourceID,
				},
			)
		}
	}()
}

func enrichRetrieveLogWithPlatformContext(ctx context.Context, c *app.RequestContext, entry *model.KBRetrieveLog, permissionResult string) {
	if entry == nil {
		return
	}

	identity := authpkg.GetIdentity(ctx)
	if identity.TenantID > 0 {
		entry.TenantID = identity.TenantID
	}
	if identity.AppID != "" {
		entry.AppID = identity.AppID
	}
	if identity.APIKeyID > 0 {
		entry.APIKeyID = identity.APIKeyID
	}
	if identity.AuthType != "" {
		entry.AuthType = string(identity.AuthType)
	}
	if identity.IsLegacy {
		entry.IsLegacy = true
	}

	if tenantID, ok := c.Get("tenant_id"); ok && entry.TenantID == 0 {
		switch v := tenantID.(type) {
		case uint64:
			entry.TenantID = v
		case uint:
			entry.TenantID = uint64(v)
		case int:
			if v > 0 {
				entry.TenantID = uint64(v)
			}
		}
	}
	if appID, ok := c.Get("app_id"); ok && entry.AppID == "" {
		if v, ok := appID.(string); ok {
			entry.AppID = v
		}
	}
	if apiKeyID, ok := c.Get("api_key_id"); ok && entry.APIKeyID == 0 {
		switch v := apiKeyID.(type) {
		case uint64:
			entry.APIKeyID = v
		case uint:
			entry.APIKeyID = uint64(v)
		case int:
			if v > 0 {
				entry.APIKeyID = uint64(v)
			}
		}
	}
	if authType, ok := c.Get("auth_type"); ok && entry.AuthType == "" {
		if v, ok := authType.(string); ok {
			entry.AuthType = v
		}
	}
	if isLegacy, ok := c.Get("is_legacy"); ok && !entry.IsLegacy {
		if v, ok := isLegacy.(bool); ok {
			entry.IsLegacy = v
		}
	}

	if permissionResult != "" {
		entry.PermissionResult = permissionResult
	}

	path := string(c.Path())
	switch {
	case strings.HasPrefix(path, "/v1/retrieve"):
		entry.SourceAPI = "v1"
	case path != "":
		entry.SourceAPI = "legacy_kb"
	}
}

func buildRetrieveCostTrace(logEntry *model.KBRetrieveLog) *model.KBCostTrace {
	if logEntry == nil {
		return nil
	}
	kbID := firstKBIDFromCSV(logEntry.KBIDs)
	embeddingTokens := maxInt(logEntry.CandidateTopK*24, 0)
	completionTokens := maxInt(logEntry.FinalCount*48, 0)
	retrievalCostEstimate := float64(logEntry.DenseHits+logEntry.SparseHits) * 0.00002
	rerankCostEstimate := float64(maxInt(logEntry.CandidateTopK, logEntry.FinalTopK)) * 0.00003
	embeddingCost := float64(embeddingTokens) * 0.0000008
	llmCost := float64(logEntry.ContextTokens+completionTokens) * 0.0000015
	vectorStorageCost := float64(maxInt(logEntry.FinalCount, 1)) * 0.000005
	retrievalCost := retrievalCostEstimate
	rerankCost := rerankCostEstimate
	cacheSavedRetrievalCost := 0.0
	cacheSavedRerankCost := 0.0
	if logEntry.SemanticCacheHit {
		cacheSavedRetrievalCost = retrievalCostEstimate
		cacheSavedRerankCost = rerankCostEstimate
		retrievalCost = 0
		rerankCost = 0
	}
	totalCost := embeddingCost + retrievalCost + rerankCost + llmCost + vectorStorageCost

	return &model.KBCostTrace{
		RequestID:               logEntry.RequestID,
		CostTraceID:             firstNonEmptyString(logEntry.CostTraceID, logEntry.RequestID),
		KBID:                    kbID,
		UserID:                  logEntry.UserID,
		ExperimentID:            logEntry.ExperimentID,
		StrategyVersion:         logEntry.StrategyVersion,
		QueryType:               logEntry.QueryType,
		EmbeddingTokens:         embeddingTokens,
		ContextTokens:           logEntry.ContextTokens,
		CompletionTokens:        completionTokens,
		RetrievalCandidateCount: logEntry.DenseHits + logEntry.SparseHits,
		RerankCandidateCount:    maxInt(logEntry.CandidateTopK, logEntry.FinalTopK),
		LLMModel:                firstNonEmptyString(logEntry.RerankModel, "rag-answer-estimator"),
		EmbeddingCost:           embeddingCost,
		RetrievalCost:           retrievalCost,
		RerankCost:              rerankCost,
		CacheSavedRetrievalCost: cacheSavedRetrievalCost,
		CacheSavedRerankCost:    cacheSavedRerankCost,
		LLMCost:                 llmCost,
		VectorStorageCost:       vectorStorageCost,
		TotalCost:               totalCost,
	}
}

func firstKBIDFromCSV(raw string) uint64 {
	for _, part := range strings.Split(strings.TrimSpace(raw), ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		value, err := strconv.ParseUint(part, 10, 64)
		if err == nil {
			return value
		}
	}
	return 0
}

func mustDocumentKBID(documentID uint64) uint64 {
	if documentID == 0 {
		return 0
	}
	doc, err := model.KBDocumentDao.GetByID(documentID)
	if err != nil || doc == nil {
		return 0
	}
	return doc.KbID
}

func classifyRetrieveResultStatus(metricsStatus string) model.RetrieveResultStatus {
	switch metricsStatus {
	case "timeout":
		return model.RetrieveResultStatusTimeout
	case "error":
		return model.RetrieveResultStatusError
	default:
		return model.RetrieveResultStatusSuccess
	}
}

func formatKBIDs(ids []uint64) string {
	if len(ids) == 0 {
		return ""
	}
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatUint(id, 10)
	}
	return strings.Join(parts, ",")
}

// buildDebugTraceLogInput 从 KBRetrieveLog 提取调试追踪所需的日志字段。
// 避免 application 层直接依赖 model.KBRetrieveLog（GORM 模型）。
func buildDebugTraceLogInput(logEntry *model.KBRetrieveLog) retrievalapp.DebugTraceLogInput {
	if logEntry == nil {
		return retrievalapp.DebugTraceLogInput{}
	}
	return retrievalapp.DebugTraceLogInput{
		RequestID:               logEntry.RequestID,
		FusionStrategy:          logEntry.FusionStrategy,
		RRFK:                    logEntry.RRFK,
		KBIDs:                   logEntry.KBIDs,
		Query:                   logEntry.Query,
		Rewrite:                 logEntry.Rewrite,
		FinalQuery:              logEntry.FinalQuery,
		RewriteStrategy:         logEntry.RewriteStrategy,
		RewriteGainBucket:       logEntry.RewriteGainBucket,
		TopKDecisionReason:      logEntry.TopKDecisionReason,
		RefusalReason:           logEntry.RefusalReason,
		SemanticCacheSimilarity: logEntry.SemanticCacheSimilarity,
		SemanticCacheLookupMs:   logEntry.SemanticCacheLookupMs,
		SemanticCacheReason:     logEntry.SemanticCacheReason,
		SemanticCacheEntryID:    logEntry.SemanticCacheEntryID,
		SemanticCacheHit:        logEntry.SemanticCacheHit,
		SemanticCacheEnabled:    logEntry.SemanticCacheEnabled,
		EmbeddingCacheEnabled:   logEntry.EmbeddingCacheEnabled,
		EmbeddingCacheHit:       logEntry.EmbeddingCacheHit,
		EmbeddingCacheLookupMs:  logEntry.EmbeddingCacheLookupMs,
		EmbeddingCacheReason:    logEntry.EmbeddingCacheReason,
		ParentFillStrategy:      logEntry.ParentFillStrategy,
		ParentFillCount:         logEntry.ParentFillCount,
		ParentFillFallback:      logEntry.ParentFillFallback,
		ParentFillTokens:        logEntry.ParentFillTokens,
		CreatedAt:               logEntry.CreatedAt,
		EvidenceGateResult:      logEntry.EvidenceGateResult,
		EvidenceGateError:       logEntry.EvidenceGateError,
		CitationCheckVersion:    logEntry.CitationCheckVersion,
		CitationCheckLatencyMs:  logEntry.CitationCheckLatencyMs,
		CitationCheckError:      logEntry.CitationCheckError,
		UnsupportedClaimCount:   logEntry.UnsupportedClaimCount,
	}
}

// buildDebugTraceThresholds 从全局配置构建调试追踪阈值。
func buildDebugTraceThresholds() retrievalapp.DebugTraceThresholds {
	return retrievalapp.DebugTraceThresholds{
		MinRerankScore:             config.Global.RAG.Phase3.EvidenceMinRerankScore,
		MinDensity:                 config.Global.RAG.Phase3.EvidenceMinDensity,
		MinCitationCoverage:        config.Global.RAG.Phase3.EvidenceMinCitationCoverage,
		SemanticCacheSimilarityThreshold: config.Global.RAG.SemanticCache.SimilarityThreshold,
	}
}

func countRoute(items []retrieveItem, route string) int {
	total := 0
	for _, item := range items {
		if strings.EqualFold(strings.TrimSpace(item.Source.Route), route) {
			total++
		}
	}
	return total
}

func percentileInt64(values []int64, q float64) int64 {
	if len(values) == 0 {
		return 0
	}
	if q <= 0 {
		q = 0
	}
	if q >= 1 {
		q = 1
	}
	sorted := append([]int64(nil), values...)
	for i := 0; i < len(sorted); i++ {
		for j := i + 1; j < len(sorted); j++ {
			if sorted[j] < sorted[i] {
				sorted[i], sorted[j] = sorted[j], sorted[i]
			}
		}
	}
	index := int(float64(len(sorted)-1) * q)
	return sorted[index]
}

func resolveMetricsOverviewRange(rangeName string) (time.Duration, time.Duration, int, bool) {
	switch rangeName {
	case "1h":
		return time.Hour, 5 * time.Minute, 12, true
	case "24h":
		return 24 * time.Hour, time.Hour, 24, true
	case "7d":
		return 7 * 24 * time.Hour, 6 * time.Hour, 28, true
	default:
		return 0, 0, 0, false
	}
}

func alignTimeBucket(ts time.Time, bucketSize time.Duration) time.Time {
	if bucketSize <= 0 {
		return ts.UTC()
	}

	utc := ts.UTC()
	seconds := int64(bucketSize / time.Second)
	if seconds <= 0 {
		return utc
	}
	return time.Unix((utc.Unix()/seconds)*seconds, 0).UTC()
}

func buildIngestSuccessRateSeries(jobs []*model.KBIngestJob, start time.Time, bucketSize time.Duration, bucketCount int) []metricsOverviewBucketRate {
	if len(jobs) == 0 {
		return []metricsOverviewBucketRate{}
	}

	type aggregate struct {
		total   int
		success int
	}

	aggregates := make([]aggregate, bucketCount)
	for _, job := range jobs {
		if job == nil {
			continue
		}
		index := bucketIndex(job.CreatedAt.UTC(), start, bucketSize, bucketCount)
		if index < 0 {
			continue
		}
		switch job.Status {
		case model.KBIngestJobStatusCompleted:
			aggregates[index].total++
			aggregates[index].success++
		case model.KBIngestJobStatusFailed, model.KBIngestJobStatusDead:
			aggregates[index].total++
		}
	}

	series := make([]metricsOverviewBucketRate, 0, bucketCount)
	for i := 0; i < bucketCount; i++ {
		rate := 0.0
		if aggregates[i].total > 0 {
			rate = float64(aggregates[i].success) / float64(aggregates[i].total)
		}
		series = append(series, metricsOverviewBucketRate{
			Bucket:  start.Add(time.Duration(i) * bucketSize),
			Rate:    rate,
			Total:   aggregates[i].total,
			Success: aggregates[i].success,
		})
	}
	return series
}

func buildRetrieveRequestCountSeries(logs []*model.KBRetrieveLog, start time.Time, bucketSize time.Duration, bucketCount int) []metricsOverviewBucketCount {
	if len(logs) == 0 {
		return []metricsOverviewBucketCount{}
	}

	counts := make([]int, bucketCount)
	for _, logEntry := range logs {
		if logEntry == nil {
			continue
		}
		index := bucketIndex(logEntry.CreatedAt.UTC(), start, bucketSize, bucketCount)
		if index >= 0 {
			counts[index]++
		}
	}

	series := make([]metricsOverviewBucketCount, 0, bucketCount)
	for i := 0; i < bucketCount; i++ {
		series = append(series, metricsOverviewBucketCount{
			Bucket: start.Add(time.Duration(i) * bucketSize),
			Count:  counts[i],
		})
	}
	return series
}

func buildRetrieveP95Series(logs []*model.KBRetrieveLog, start time.Time, bucketSize time.Duration, bucketCount int) []metricsOverviewBucketP95 {
	if len(logs) == 0 {
		return []metricsOverviewBucketP95{}
	}

	valuesByBucket := make([][]int64, bucketCount)
	for _, logEntry := range logs {
		if logEntry == nil {
			continue
		}
		index := bucketIndex(logEntry.CreatedAt.UTC(), start, bucketSize, bucketCount)
		if index >= 0 {
			valuesByBucket[index] = append(valuesByBucket[index], logEntry.DurationMs)
		}
	}

	series := make([]metricsOverviewBucketP95, 0, bucketCount)
	for i := 0; i < bucketCount; i++ {
		series = append(series, metricsOverviewBucketP95{
			Bucket: start.Add(time.Duration(i) * bucketSize),
			P95Ms:  percentileInt64(valuesByBucket[i], 0.95),
		})
	}
	return series
}

func buildRetrieveEmptyRateSeries(logs []*model.KBRetrieveLog, start time.Time, bucketSize time.Duration, bucketCount int) []metricsOverviewBucketRate {
	if len(logs) == 0 {
		return []metricsOverviewBucketRate{}
	}

	type aggregate struct {
		total int
		empty int
	}

	aggregates := make([]aggregate, bucketCount)
	for _, logEntry := range logs {
		if logEntry == nil {
			continue
		}
		index := bucketIndex(logEntry.CreatedAt.UTC(), start, bucketSize, bucketCount)
		if index < 0 {
			continue
		}
		aggregates[index].total++
		if logEntry.ResultStatus == model.RetrieveResultStatusNoResult {
			aggregates[index].empty++
		}
	}

	series := make([]metricsOverviewBucketRate, 0, bucketCount)
	for i := 0; i < bucketCount; i++ {
		rate := 0.0
		if aggregates[i].total > 0 {
			rate = float64(aggregates[i].empty) / float64(aggregates[i].total)
		}
		series = append(series, metricsOverviewBucketRate{
			Bucket: start.Add(time.Duration(i) * bucketSize),
			Rate:   rate,
			Total:  aggregates[i].total,
			Empty:  aggregates[i].empty,
		})
	}
	return series
}

func buildParentFillAppliedRateSeries(logs []*model.KBRetrieveLog, start time.Time, bucketSize time.Duration, bucketCount int) []metricsOverviewBucketRate {
	return buildBucketRateSeries(logs, start, bucketSize, bucketCount, func(logEntry *model.KBRetrieveLog) bool {
		return logEntry.ParentFillCount > 0
	})
}

func buildEvidenceRefusalRateSeries(logs []*model.KBRetrieveLog, start time.Time, bucketSize time.Duration, bucketCount int) []metricsOverviewBucketRate {
	return buildBucketRateSeries(logs, start, bucketSize, bucketCount, func(logEntry *model.KBRetrieveLog) bool {
		return strings.EqualFold(logEntry.EvidenceGateResult, retrievalapp.EvidenceGateResultRefused)
	})
}

func buildRouteSpecificRewriteGainRateSeries(logs []*model.KBRetrieveLog, start time.Time, bucketSize time.Duration, bucketCount int) []metricsOverviewBucketRate {
	return buildBucketScopedRateSeries(logs, start, bucketSize, bucketCount,
		func(logEntry *model.KBRetrieveLog) bool {
			return strings.Contains(strings.ToLower(logEntry.RewriteStrategy), retrievalapp.RewriteStrategyRouteSpecific)
		},
		func(logEntry *model.KBRetrieveLog) bool {
			bucket := strings.TrimSpace(strings.ToLower(logEntry.RewriteGainBucket))
			return bucket == "gain_candidate" || bucket == "route_gain_candidate" || bucket == "model_gain_candidate"
		},
	)
}

func buildModelRewriteErrorRateSeries(logs []*model.KBRetrieveLog, start time.Time, bucketSize time.Duration, bucketCount int) []metricsOverviewBucketRate {
	return buildBucketScopedRateSeries(logs, start, bucketSize, bucketCount,
		func(logEntry *model.KBRetrieveLog) bool {
			return strings.Contains(strings.ToLower(logEntry.RewriteStrategy), retrievalapp.RewriteStrategyModelAssistedShadow)
		},
		func(logEntry *model.KBRetrieveLog) bool {
			bucket := strings.TrimSpace(strings.ToLower(logEntry.RewriteGainBucket))
			return logEntry.ResultStatus == model.RetrieveResultStatusError ||
				logEntry.ResultStatus == model.RetrieveResultStatusTimeout ||
				strings.HasPrefix(bucket, "risk_") ||
				bucket == "error"
		},
	)
}

func buildCitationSupportScoreSeries(logs []*model.KBRetrieveLog, start time.Time, bucketSize time.Duration, bucketCount int) []metricsOverviewBucketAverage {
	if len(logs) == 0 {
		return []metricsOverviewBucketAverage{}
	}

	type aggregate struct {
		total float64
		count int
	}
	aggregates := make([]aggregate, bucketCount)
	for _, logEntry := range logs {
		if logEntry == nil {
			continue
		}
		index := bucketIndex(logEntry.CreatedAt.UTC(), start, bucketSize, bucketCount)
		if index < 0 {
			continue
		}
		aggregates[index].total += logEntry.CitationSupportScore
		aggregates[index].count++
	}

	series := make([]metricsOverviewBucketAverage, 0, bucketCount)
	for i := 0; i < bucketCount; i++ {
		avg := 0.0
		if aggregates[i].count > 0 {
			avg = aggregates[i].total / float64(aggregates[i].count)
		}
		series = append(series, metricsOverviewBucketAverage{
			Bucket:  start.Add(time.Duration(i) * bucketSize),
			Average: avg,
			Count:   aggregates[i].count,
		})
	}
	return series
}

func buildRouteContributionTotal(logs []*model.KBRetrieveLog) map[string]int {
	total := map[string]int{
		"dense":  0,
		"sparse": 0,
	}
	for _, logEntry := range logs {
		if logEntry == nil {
			continue
		}
		total["dense"] += logEntry.DenseContribution
		total["sparse"] += logEntry.SparseContribution
	}
	return total
}

func buildRewriteGainBucketCounts(logs []*model.KBRetrieveLog) map[string]int {
	counts := make(map[string]int)
	for _, logEntry := range logs {
		if logEntry == nil {
			continue
		}
		bucket := strings.TrimSpace(logEntry.RewriteGainBucket)
		if bucket == "" {
			bucket = "unknown"
		}
		counts[bucket]++
	}
	return counts
}

func buildBucketRateSeries(logs []*model.KBRetrieveLog, start time.Time, bucketSize time.Duration, bucketCount int, matched func(*model.KBRetrieveLog) bool) []metricsOverviewBucketRate {
	return buildBucketScopedRateSeries(logs, start, bucketSize, bucketCount,
		func(*model.KBRetrieveLog) bool { return true },
		matched,
	)
}

func buildBucketScopedRateSeries(
	logs []*model.KBRetrieveLog,
	start time.Time,
	bucketSize time.Duration,
	bucketCount int,
	scoped func(*model.KBRetrieveLog) bool,
	matched func(*model.KBRetrieveLog) bool,
) []metricsOverviewBucketRate {
	if len(logs) == 0 {
		return []metricsOverviewBucketRate{}
	}

	type aggregate struct {
		total   int
		matched int
	}
	aggregates := make([]aggregate, bucketCount)
	for _, logEntry := range logs {
		if logEntry == nil || !scoped(logEntry) {
			continue
		}
		index := bucketIndex(logEntry.CreatedAt.UTC(), start, bucketSize, bucketCount)
		if index < 0 {
			continue
		}
		aggregates[index].total++
		if matched(logEntry) {
			aggregates[index].matched++
		}
	}

	series := make([]metricsOverviewBucketRate, 0, bucketCount)
	for i := 0; i < bucketCount; i++ {
		rate := 0.0
		if aggregates[i].total > 0 {
			rate = float64(aggregates[i].matched) / float64(aggregates[i].total)
		}
		series = append(series, metricsOverviewBucketRate{
			Bucket: start.Add(time.Duration(i) * bucketSize),
			Rate:   rate,
			Total:  aggregates[i].total,
			Empty:  aggregates[i].matched,
		})
	}
	return series
}

func buildRetrieveErrorTopN(logs []*model.KBRetrieveLog) []metricsOverviewErrorType {
	if len(logs) == 0 {
		return []metricsOverviewErrorType{}
	}

	counts := make(map[string]int)
	for _, logEntry := range logs {
		if logEntry == nil || logEntry.ResultStatus != model.RetrieveResultStatusError {
			continue
		}
		errorCode := strings.TrimSpace(logEntry.ErrorCode)
		if errorCode == "" {
			errorCode = "unknown"
		}
		counts[errorCode]++
	}
	if len(counts) == 0 {
		return []metricsOverviewErrorType{}
	}

	items := make([]metricsOverviewErrorType, 0, len(counts))
	for errorCode, count := range counts {
		items = append(items, metricsOverviewErrorType{
			ErrorCode: errorCode,
			Count:     count,
		})
	}

	for i := 0; i < len(items); i++ {
		for j := i + 1; j < len(items); j++ {
			if items[j].Count > items[i].Count || (items[j].Count == items[i].Count && items[j].ErrorCode < items[i].ErrorCode) {
				items[i], items[j] = items[j], items[i]
			}
		}
	}
	if len(items) > 5 {
		items = items[:5]
	}
	return items
}

func buildCostOverviewSeries(costs []*model.KBCostTrace, start time.Time, bucketSize time.Duration, bucketCount int) []metricsOverviewCostBreakdown {
	if len(costs) == 0 {
		return []metricsOverviewCostBreakdown{}
	}

	type aggregate struct {
		totalCost         float64
		embeddingCost     float64
		retrievalCost     float64
		rerankCost        float64
		llmCost           float64
		vectorStorageCost float64
		contextTokens     int
		queries           int
	}

	aggregates := make([]aggregate, bucketCount)
	for _, item := range costs {
		if item == nil {
			continue
		}
		index := bucketIndex(item.CreatedAt.UTC(), start, bucketSize, bucketCount)
		if index < 0 {
			continue
		}
		aggregates[index].totalCost += item.TotalCost
		aggregates[index].embeddingCost += item.EmbeddingCost
		aggregates[index].retrievalCost += item.RetrievalCost
		aggregates[index].rerankCost += item.RerankCost
		aggregates[index].llmCost += item.LLMCost
		aggregates[index].vectorStorageCost += item.VectorStorageCost
		aggregates[index].contextTokens += item.ContextTokens
		aggregates[index].queries++
	}

	series := make([]metricsOverviewCostBreakdown, 0, bucketCount)
	for i := 0; i < bucketCount; i++ {
		item := metricsOverviewCostBreakdown{
			Bucket:            start.Add(time.Duration(i) * bucketSize),
			TotalCost:         aggregates[i].totalCost,
			EmbeddingCost:     aggregates[i].embeddingCost,
			RetrievalCost:     aggregates[i].retrievalCost,
			RerankCost:        aggregates[i].rerankCost,
			LLMCost:           aggregates[i].llmCost,
			VectorStorageCost: aggregates[i].vectorStorageCost,
		}
		if aggregates[i].queries > 0 {
			item.CostPer1KQueries = aggregates[i].totalCost / float64(aggregates[i].queries) * 1000
			item.AvgContextTokens = float64(aggregates[i].contextTokens) / float64(aggregates[i].queries)
		}
		series = append(series, item)
	}
	return series
}

func bucketIndex(ts, start time.Time, bucketSize time.Duration, bucketCount int) int {
	if ts.Before(start) {
		return -1
	}

	offset := ts.Sub(start)
	if offset < 0 {
		return -1
	}

	index := int(offset / bucketSize)
	if index >= bucketCount {
		return -1
	}
	return index
}

func requireAdmin(ctx context.Context, c *app.RequestContext) bool {
	if middleware.GetUserID(c) == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return false
	}
	role := strings.ToLower(strings.TrimSpace(middleware.GetUserRole(c)))
	if role != "admin" && role != "owner" {
		response.Error(ctx, c, 403, "admin role required")
		return false
	}
	return true
}

// GetRetrieveAuditLog 处理查询单条检索审计日志的请求。
// 请求：需登录，路径参数 request_id；调用 model.KBRetrieveLogDao.GetByRequestID 查询，
// 日志不存在返回 404，成功返回 KBRetrieveLog 原始记录。
func GetRetrieveAuditLog(ctx context.Context, c *app.RequestContext) {
	userID := middleware.GetUserID(c)
	if userID == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}

	requestID := strings.TrimSpace(c.Param("request_id"))
	if requestID == "" {
		response.BadRequest(ctx, c, "request_id is required")
		return
	}

	logEntry, err := model.KBRetrieveLogDao.GetByRequestID(requestID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.NotFound(ctx, c, "retrieve log not found")
			return
		}
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to get retrieve log", err))
		return
	}

	response.Success(ctx, c, logEntry)
}

// GetRetrieveDebugView 处理查询检索调试视图的请求。
// 请求：需登录，路径参数 request_id；先尝试从日志中解码已存储的 debug trace，
// 若不存在则从日志字段重建，返回 retrievalapp.DebugTraceResponse。
func GetRetrieveDebugView(ctx context.Context, c *app.RequestContext) {
	userID := middleware.GetUserID(c)
	if userID == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}

	requestID := strings.TrimSpace(c.Param("request_id"))
	if requestID == "" {
		response.BadRequest(ctx, c, "request_id is required")
		return
	}

	logEntry, err := model.KBRetrieveLogDao.GetByRequestID(requestID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.NotFound(ctx, c, "retrieve log not found")
			return
		}
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to get retrieve debug trace", err))
		return
	}

	trace, err := retrievalapp.DecodeDebugTraceResponse(logEntry.DebugTrace)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewInternalError("failed to decode retrieve debug trace", err))
		return
	}
	if trace == nil {
		fallback := retrievalapp.BuildDebugTraceResponse(
			buildDebugTraceLogInput(logEntry),
			retrievalapp.SearchMetrics{
				OriginalQuery:          logEntry.Query,
				RewriteQuery:           logEntry.Rewrite,
				FinalQuery:             logEntry.FinalQuery,
				RewriteStrategy:        logEntry.RewriteStrategy,
				RewriteApplied:         logEntry.RewriteApplied,
				ParentChildEnabled:     logEntry.ParentChildEnabled,
				ParentFillStrategy:     logEntry.ParentFillStrategy,
				ParentFillCount:        logEntry.ParentFillCount,
				ParentFillFallback:     logEntry.ParentFillFallback,
				ParentFillTokens:       logEntry.ParentFillTokens,
				TopKDecisionReason:     logEntry.TopKDecisionReason,
				EvidenceGateResult:     logEntry.EvidenceGateResult,
				RefusalReason:          logEntry.RefusalReason,
				CitationSupported:      logEntry.CitationSupported,
				CitationSupportScore:   logEntry.CitationSupportScore,
				UnsupportedClaimCount:  logEntry.UnsupportedClaimCount,
				CitationCheckVersion:   logEntry.CitationCheckVersion,
				CitationCheckLatencyMs: logEntry.CitationCheckLatencyMs,
				EvidenceGateError:      logEntry.EvidenceGateError,
				CitationCheckError:     logEntry.CitationCheckError,
				CandidateTopK:          logEntry.CandidateTopK,
				FinalTopK:              logEntry.FinalTopK,
				TokenBudget:            logEntry.TokenBudget,
				TruncateReason:         logEntry.TruncateReason,
				DenseHits:              logEntry.DenseHits,
				SparseHits:             logEntry.SparseHits,
				DenseParticipation:     logEntry.DenseParticipation,
				SparseParticipation:    logEntry.SparseParticipation,
				PrimaryDenseCount:      logEntry.PrimaryDenseCount,
				PrimarySparseCount:     logEntry.PrimarySparseCount,
				DualRouteFinalCount:    logEntry.DualRouteFinalCount,
				DenseContribution:      logEntry.DenseContribution,
				SparseContribution:     logEntry.SparseContribution,
				SparseCandidateBefore:  logEntry.SparseCandidateBefore,
				SparseCandidateAfter:   logEntry.SparseCandidateAfter,
			}, nil, nil, buildDebugTraceThresholds(),
		)
		trace = &fallback
	}
	if trace.RequestID == "" {
		trace.RequestID = logEntry.RequestID
	}
	if trace.CreatedAt.IsZero() {
		trace.CreatedAt = logEntry.CreatedAt
	}

	response.Success(ctx, c, trace)
}

// retrieveAuditListResponse 检索审计日志分页列表响应。
type retrieveAuditListResponse struct {
	Items    []*model.KBRetrieveLog `json:"items"`     // 日志列表
	Total    int64                  `json:"total"`     // 总条数
	Page     int                    `json:"page"`      // 当前页码
	PageSize int                    `json:"page_size"` // 每页条数
}

// metricsOverviewBucketRate 指标概览中的比率时序桶，记录每个时间桶的成功率和总数。
type metricsOverviewBucketRate struct {
	Bucket  time.Time `json:"bucket"`             // 时间桶起点
	Rate    float64   `json:"rate"`               // 比率值（0~1）
	Total   int       `json:"total"`              // 总数
	Success int       `json:"success,omitempty"`  // 成功数
	Empty   int       `json:"empty,omitempty"`    // 空结果数
}

// metricsOverviewBucketCount 指标概览中的计数时序桶。
type metricsOverviewBucketCount struct {
	Bucket time.Time `json:"bucket"` // 时间桶起点
	Count  int       `json:"count"`  // 计数值
}

// metricsOverviewBucketP95 指标概览中的 P95 延迟时序桶。
type metricsOverviewBucketP95 struct {
	Bucket time.Time `json:"bucket"` // 时间桶起点
	P95Ms  int64     `json:"p95_ms"` // P95 延迟（毫秒）
}

// metricsOverviewBucketAverage 指标概览中的均值时序桶。
type metricsOverviewBucketAverage struct {
	Bucket  time.Time `json:"bucket"`  // 时间桶起点
	Average float64   `json:"average"` // 均值
	Count   int       `json:"count"`   // 样本数
}

// metricsOverviewErrorType 错误类型分布条目。
type metricsOverviewErrorType struct {
	ErrorCode string `json:"error_code"` // 错误码
	Count     int    `json:"count"`      // 出现次数
}

// metricsOverviewCostBreakdown 成本概览时序桶，按时间粒度拆分各类成本。
type metricsOverviewCostBreakdown struct {
	Bucket            time.Time `json:"bucket"`              // 时间桶起点
	TotalCost         float64   `json:"total_cost"`          // 总成本
	CostPer1KQueries  float64   `json:"cost_per_1k_queries"` // 每千次查询成本
	EmbeddingCost     float64   `json:"embedding_cost"`      // 向量化成本
	RetrievalCost     float64   `json:"retrieval_cost"`      // 检索成本
	RerankCost        float64   `json:"rerank_cost"`         // 重排成本
	LLMCost           float64   `json:"llm_cost"`            // LLM 调用成本
	VectorStorageCost float64   `json:"vector_storage_cost"` // 向量存储成本
	AvgContextTokens  float64   `json:"avg_context_tokens"`  // 平均上下文 token 数
}

// metricsOverviewResponse 指标概览响应体，聚合多维时序指标数据。
type metricsOverviewResponse struct {
	Range                        string                         `json:"range"`                             // 时间范围（1h/24h/7d）
	IngestSuccessRate            []metricsOverviewBucketRate    `json:"ingest_success_rate"`               // 入库成功率时序
	RetrieveRequestCount         []metricsOverviewBucketCount   `json:"retrieve_request_count"`            // 检索请求量时序
	RetrieveP95Ms                []metricsOverviewBucketP95     `json:"retrieve_p95_ms"`                   // 检索 P95 延迟时序
	RetrieveEmptyRate            []metricsOverviewBucketRate    `json:"retrieve_empty_rate"`               // 检索空结果率时序
	ParentFillAppliedRate        []metricsOverviewBucketRate    `json:"parent_fill_applied_rate"`          // 父填充应用率时序
	EvidenceRefusalRate          []metricsOverviewBucketRate    `json:"evidence_refusal_rate"`             // 证据拒绝率时序
	RouteSpecificRewriteGainRate []metricsOverviewBucketRate    `json:"route_specific_rewrite_gain_rate"`  // 路由重写增益率时序
	ModelRewriteErrorRate        []metricsOverviewBucketRate    `json:"model_rewrite_error_rate"`          // 模型重写错误率时序
	CitationSupportScore         []metricsOverviewBucketAverage `json:"citation_support_score"`            // 引用支持度时序
	RouteContributionTotal       map[string]int                 `json:"route_contribution_total"`          // 路由贡献度汇总
	RewriteGainBucketCounts      map[string]int                 `json:"rewrite_gain_bucket_counts"`        // 重写增益分布
	ErrorTypeTopN                []metricsOverviewErrorType     `json:"error_type_topn"`                   // Top N 错误类型
	CostOverview                 []metricsOverviewCostBreakdown `json:"cost_overview"`                     // 成本概览时序
}

// ingestLogDetailResponse 入库任务详情响应体，包含任务信息和操作日志。
type ingestLogDetailResponse struct {
	Job           *model.KBIngestJob         `json:"job"`            // 入库任务详情
	OperationLogs []*model.KBJobOperationLog `json:"operation_logs"` // 操作日志列表
}

// ListRetrieveAuditLogs 处理分页列出检索审计日志的请求。
// 请求：需登录，支持 kb_id、result_status、start_time、end_time、query_keyword、request_id 过滤，
// page、page_size 经 getPagination 规范化（FUNC-02 上限 100）。
// 调用 model.KBRetrieveLogDao.ListWithFilter 一次性分页查询（存量违规，待下沉 service），
// 返回 retrieveAuditListResponse。
//
// PERF-01：本接口使用单次 ListWithFilter 查询同时获取分页数据与 total，无 N+1 问题。
func ListRetrieveAuditLogs(ctx context.Context, c *app.RequestContext) {
	userID := middleware.GetUserID(c)
	if userID == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}

	page, pageSize := getPagination(c)

	var kbID *uint64
	kbIDRaw := strings.TrimSpace(string(c.Query("kb_id")))
	if kbIDRaw != "" {
		parsed, err := parseUint64(kbIDRaw, "kb_id")
		if err != nil {
			response.BadRequest(ctx, c, err.Error())
			return
		}
		kbID = &parsed
	}

	statusRaw := strings.TrimSpace(string(c.Query("result_status")))
	var status *model.RetrieveResultStatus
	if statusRaw != "" {
		parsed, ok := model.ParseRetrieveResultStatus(statusRaw)
		if !ok {
			response.BadRequest(ctx, c, "result_status is invalid")
			return
		}
		status = &parsed
	}

	startTime, err := parseOptionalRFC3339Query(c, "start_time")
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}
	endTime, err := parseOptionalRFC3339Query(c, "end_time")
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}
	if startTime != nil && endTime != nil && startTime.After(*endTime) {
		response.BadRequest(ctx, c, "start_time cannot be later than end_time")
		return
	}

	queryKeywordRaw := strings.TrimSpace(string(c.Query("query_keyword")))
	var queryKeyword *string
	if queryKeywordRaw != "" {
		queryKeyword = &queryKeywordRaw
	}

	requestIDRaw := strings.TrimSpace(string(c.Query("request_id")))
	var requestID *string
	if requestIDRaw != "" {
		requestID = &requestIDRaw
	}

	items, total, err := model.KBRetrieveLogDao.ListWithFilter(model.KBRetrieveLogListFilter{
		UserID:       &userID,
		KBID:         kbID,
		ResultStatus: status,
		StartTime:    startTime,
		EndTime:      endTime,
		QueryKeyword: queryKeyword,
		RequestID:    requestID,
		Page:         page,
		PageSize:     pageSize,
	})
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to list retrieve logs", err))
		return
	}

	response.Success(ctx, c, retrieveAuditListResponse{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	})
}

// GetMetricsOverview 处理获取指标概览的请求。
// 请求：需登录，查询参数 range（1h/24h/7d，默认 24h）和可选 kb_id；
// 按时间窗口加载检索日志、成本追踪和入库任务，聚合生成多维指标时序数据，
// 返回 metricsOverviewResponse（含成功率、请求量、P95、空结果率、成本等）。
func GetMetricsOverview(ctx context.Context, c *app.RequestContext) {
	if middleware.GetUserID(c) == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}

	var kbID *uint64
	kbIDRaw := strings.TrimSpace(string(c.Query("kb_id")))
	if kbIDRaw != "" {
		parsed, err := parseUint64(kbIDRaw, "kb_id")
		if err != nil {
			response.BadRequest(ctx, c, err.Error())
			return
		}
		kbID = &parsed
	}

	rangeName := strings.TrimSpace(string(c.Query("range")))
	if rangeName == "" {
		rangeName = "24h"
	}
	window, bucketSize, bucketCount, ok := resolveMetricsOverviewRange(rangeName)
	if !ok {
		response.BadRequest(ctx, c, "range must be one of 1h, 24h, 7d")
		return
	}

	endExclusive := alignTimeBucket(time.Now().UTC(), bucketSize).Add(bucketSize)
	startInclusive := endExclusive.Add(-window)
	queryEnd := endExclusive.Add(-time.Nanosecond)

	retrieveLogs, err := model.KBRetrieveLogDao.ListByCreatedAt(startInclusive, queryEnd, kbID)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to load retrieve logs for metrics overview", err))
		return
	}
	costTraces, err := model.KBCostTraceDao.ListByCreatedAt(startInclusive, queryEnd, kbID)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to load cost traces for metrics overview", err))
		return
	}

	ingestJobs, err := model.KBIngestJobDao.ListByCreatedAt(startInclusive, queryEnd, kbID)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to load ingest jobs for metrics overview", err))
		return
	}

	response.Success(ctx, c, metricsOverviewResponse{
		Range:                        rangeName,
		IngestSuccessRate:            buildIngestSuccessRateSeries(ingestJobs, startInclusive, bucketSize, bucketCount),
		RetrieveRequestCount:         buildRetrieveRequestCountSeries(retrieveLogs, startInclusive, bucketSize, bucketCount),
		RetrieveP95Ms:                buildRetrieveP95Series(retrieveLogs, startInclusive, bucketSize, bucketCount),
		RetrieveEmptyRate:            buildRetrieveEmptyRateSeries(retrieveLogs, startInclusive, bucketSize, bucketCount),
		ParentFillAppliedRate:        buildParentFillAppliedRateSeries(retrieveLogs, startInclusive, bucketSize, bucketCount),
		EvidenceRefusalRate:          buildEvidenceRefusalRateSeries(retrieveLogs, startInclusive, bucketSize, bucketCount),
		RouteSpecificRewriteGainRate: buildRouteSpecificRewriteGainRateSeries(retrieveLogs, startInclusive, bucketSize, bucketCount),
		ModelRewriteErrorRate:        buildModelRewriteErrorRateSeries(retrieveLogs, startInclusive, bucketSize, bucketCount),
		CitationSupportScore:         buildCitationSupportScoreSeries(retrieveLogs, startInclusive, bucketSize, bucketCount),
		RouteContributionTotal:       buildRouteContributionTotal(retrieveLogs),
		RewriteGainBucketCounts:      buildRewriteGainBucketCounts(retrieveLogs),
		ErrorTypeTopN:                buildRetrieveErrorTopN(retrieveLogs),
		CostOverview:                 buildCostOverviewSeries(costTraces, startInclusive, bucketSize, bucketCount),
	})
}

// ListIngestLogs 处理分页列入库任务日志的请求。
// 请求：需登录，支持 kb_id、status、error_code、start_time、end_time 过滤，
// page、page_size 经 getPagination 规范化（FUNC-02 上限 100）。
// 直接基于 repository.GetDB + applyActorIsolationScope 构建 GORM 查询，一次 Count + 一次分页 Find
// （ARCH-02 存量违规：handler 直接操作 repository/model，待渐进重构到 service）。
// 返回 jobListResponse。
//
// PERF-01：本接口使用单次 Count + 单次 Find，无 N+1 问题。
func ListIngestLogs(ctx context.Context, c *app.RequestContext) {
	userID := middleware.GetUserID(c)
	if userID == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}
	tenantID := getCurrentTenantID(c)

	var kbID *uint64
	kbIDRaw := strings.TrimSpace(string(c.Query("kb_id")))
	if kbIDRaw != "" {
		parsed, err := parseUint64(kbIDRaw, "kb_id")
		if err != nil {
			response.BadRequest(ctx, c, err.Error())
			return
		}
		kbID = &parsed
		if _, err := mustKnowledgeBaseExistForActor(c, parsed); err != nil {
			response.ErrorFromErr(ctx, c, err)
			return
		}
	}

	var status *model.KBIngestJobStatus
	statusRaw := strings.TrimSpace(string(c.Query("status")))
	if statusRaw != "" {
		parsed, ok := model.ParseKBIngestJobStatus(statusRaw)
		if !ok {
			response.BadRequest(ctx, c, "status is invalid")
			return
		}
		status = &parsed
	}

	errorCodeRaw := strings.TrimSpace(string(c.Query("error_code")))
	var errorCode *string
	if errorCodeRaw != "" {
		errorCode = &errorCodeRaw
	}

	startTime, err := parseOptionalRFC3339Query(c, "start_time")
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}
	endTime, err := parseOptionalRFC3339Query(c, "end_time")
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}
	if startTime != nil && endTime != nil && startTime.After(*endTime) {
		response.BadRequest(ctx, c, "start_time cannot be later than end_time")
		return
	}

	page, pageSize := getPagination(c)
	var items []*model.KBIngestJob
	var total int64
	query := applyActorIsolationScope(
		repository.GetDB().Model(&model.KBIngestJob{}),
		tenantID,
		userID,
		"tenant_id",
		"user_id",
	)
	if kbID != nil {
		query = query.Where("kb_id = ?", *kbID)
	}
	if status != nil {
		query = query.Where("status = ?", *status)
	}
	if errorCode != nil && strings.TrimSpace(*errorCode) != "" {
		query = query.Where("last_error_code = ?", strings.TrimSpace(*errorCode))
	}
	if startTime != nil {
		query = query.Where("created_at >= ?", *startTime)
	}
	if endTime != nil {
		query = query.Where("created_at <= ?", *endTime)
	}
	err = query.Count(&total).Error
	if err == nil {
		err = query.Offset((page - 1) * pageSize).
			Limit(pageSize).
			Order("created_at DESC").
			Find(&items).Error
	}
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to list ingest logs", err))
		return
	}

	response.Success(ctx, c, jobListResponse{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	})
}

// GetIngestLogDetail 处理查询单个入库任务详情的请求。
// 请求：需登录，路径参数 job_id；校验 actor 访问权限后加载任务及其操作日志，
// 返回 ingestLogDetailResponse（job + operation_logs）。
func GetIngestLogDetail(ctx context.Context, c *app.RequestContext) {
	if middleware.GetUserID(c) == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}

	jobID, err := parseUint64(c.Param("job_id"), "job_id")
	if err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}

	job, err := mustJobExistForActor(c, jobID)
	if err != nil {
		response.ErrorFromErr(ctx, c, err)
		return
	}

	operationLogs, err := model.KBJobOperationLogDao.ListByJobID(jobID)
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to get ingest operation logs", err))
		return
	}

	response.Success(ctx, c, ingestLogDetailResponse{
		Job:           job,
		OperationLogs: operationLogs,
	})
}

// GetReleaseStatus 处理获取发布状态的请求。
// 请求：需管理员权限；调用 ReleaseGovernanceService().GetReleaseStatus 获取当前发布阶段和配置，
// 返回发布状态详情。
func GetReleaseStatus(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	svc := governanceinfra.NewReleaseGovernanceService()
	response.Success(ctx, c, svc.GetReleaseStatus(ctx, config.Global.RAG))
}

// RollbackRelease 处理回滚发布的请求。
// 请求：需管理员权限，查询参数或表单字段 reason（默认 manual_rollback）；
// 调用 ReleaseGovernanceService().RollbackRelease 回滚到 Phase1，记录 metrics，返回回滚结果。
func RollbackRelease(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	// 旧端点仅为兼容历史调用；新发布必须使用带 release_id 的受控工作流。
	c.Header("Deprecation", "true")
	c.Header("Link", "</api/admin/kb/releases/{release_id}/rollback>; rel=successor-version")

	userID := middleware.GetUserID(c)
	reason := firstNonEmptyString(strings.TrimSpace(string(c.Query("reason"))), strings.TrimSpace(c.PostForm("reason")), "manual_rollback")
	svc := governanceinfra.NewReleaseGovernanceService()
	result := svc.RollbackRelease(ctx, reason, userID)
	metrics.ObserveReleaseRollback("rollback", govapplication.ReleaseStagePhase1)
	response.Success(ctx, c, result)
}

// ActivateRelease 处理激活发布的请求。
// 请求：需管理员权限；调用 ReleaseGovernanceService().ActivateRelease 推进到下一发布阶段，
// 记录 metrics，返回激活结果。
func ActivateRelease(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}
	// 旧端点无法携带离线证据，显式标记弃用，避免被误认为新的发布状态源。
	c.Header("Deprecation", "true")
	c.Header("Link", "</api/admin/kb/releases/{release_id}/transitions>; rel=successor-version")

	svc := governanceinfra.NewReleaseGovernanceService()
	result := svc.ActivateRelease(ctx, config.Global.RAG)
	metrics.ObserveReleaseRollback("resume", svc.NormalizeStage(config.Global.RAG.Release.Stage))
	response.Success(ctx, c, result)
}

// GetReleaseSummary 处理获取发布摘要的请求。
// 请求：需管理员权限，查询参数 minutes（默认 60，上限 10080）；
// 按时间窗口加载检索日志，聚合策略分布、重写增益、P95 延迟等指标，
// 判断是否建议回滚，返回 releaseSummaryResponse。
func GetReleaseSummary(ctx context.Context, c *app.RequestContext) {
	if !requireAdmin(ctx, c) {
		return
	}

	minutes := getIntWithDefault(string(c.Query("minutes")), defaultReleaseSummaryMinutes)
	if minutes <= 0 {
		minutes = defaultReleaseSummaryMinutes
	}
	if minutes > maxReleaseSummaryMinutes {
		minutes = maxReleaseSummaryMinutes
	}

	since := time.Now().Add(-time.Duration(minutes) * time.Minute)
	var logs []*model.KBRetrieveLog
	if err := repository.GetDB().Where("created_at >= ?", since).Order("created_at DESC").Find(&logs).Error; err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to load release summary logs", err))
		return
	}

	summary := buildReleaseSummary(minutes, since, logs)
	response.Success(ctx, c, summary)
}

func buildReleaseSummary(minutes int, since time.Time, logs []*model.KBRetrieveLog) releaseSummaryResponse {
	summary := releaseSummaryResponse{
		WindowMinutes:      minutes,
		Since:              since,
		StrategyCounts:     map[string]int{},
		ReleaseStageCounts: map[string]int{},
		ResultStatusCounts: map[string]int{},
		EmptyReasonCounts:  map[string]int{},
		RewriteGainBuckets: map[string]int{},
		RouteContribution: map[string]int{
			"dense":  0,
			"sparse": 0,
		},
		AcceptanceTemplate: "backend/docs/kb-l8-phase2-rollout-acceptance-template.md",
	}
	if len(logs) == 0 {
		return summary
	}

	rewriteApplied := 0
	durationValues := make([]int64, 0, len(logs))
	rerankValues := make([]int64, 0, len(logs))
	phase2Requests := 0
	phase2Failures := 0
	phase2EmptyAfterFilter := 0
	parentFillRequests := 0
	evidenceRefusals := 0
	modelRewriteRequests := 0
	modelRewriteErrors := 0
	totalCitationSupport := 0.0

	for _, item := range logs {
		if item == nil {
			continue
		}
		summary.TotalRequests++
		summary.StrategyCounts[firstNonEmptyString(item.Strategy, "unknown")]++
		summary.ReleaseStageCounts[firstNonEmptyString(item.ReleaseStage, "unknown")]++
		summary.ResultStatusCounts[string(item.ResultStatus)]++
		summary.EmptyReasonCounts[firstNonEmptyString(item.EmptyReason, retrievalapp.EmptyReasonNone)]++
		summary.RewriteGainBuckets[firstNonEmptyString(item.RewriteGainBucket, "unknown")]++
		summary.RouteContribution["dense"] += item.DenseContribution
		summary.RouteContribution["sparse"] += item.SparseContribution
		if item.RewriteApplied {
			rewriteApplied++
		}
		if item.ParentFillCount > 0 {
			parentFillRequests++
		}
		if strings.EqualFold(item.EvidenceGateResult, retrievalapp.EvidenceGateResultRefused) {
			evidenceRefusals++
		}
		if strings.Contains(strings.ToLower(item.RewriteStrategy), retrievalapp.RewriteStrategyModelAssistedShadow) {
			modelRewriteRequests++
			if item.ResultStatus == model.RetrieveResultStatusError ||
				item.ResultStatus == model.RetrieveResultStatusTimeout ||
				strings.HasPrefix(strings.ToLower(item.RewriteGainBucket), "risk_") ||
				strings.EqualFold(item.RewriteGainBucket, "error") {
				modelRewriteErrors++
			}
		}
		totalCitationSupport += item.CitationSupportScore
		if item.DurationMs > 0 {
			durationValues = append(durationValues, item.DurationMs)
		}
		if item.RerankMs > 0 {
			rerankValues = append(rerankValues, item.RerankMs)
		}
		if item.Strategy == govapplication.ReleaseStrategyPhase2 {
			phase2Requests++
			if item.ResultStatus == model.RetrieveResultStatusError || item.ResultStatus == model.RetrieveResultStatusTimeout {
				phase2Failures++
			}
			if item.EmptyReason == retrievalapp.EmptyReasonAfterFilter {
				phase2EmptyAfterFilter++
			}
		}
	}

	summary.RewriteAppliedRate = float64(rewriteApplied) / float64(len(logs))
	summary.ParentFillRate = float64(parentFillRequests) / float64(len(logs))
	summary.EvidenceRefusalRate = float64(evidenceRefusals) / float64(len(logs))
	summary.AvgCitationSupport = totalCitationSupport / float64(len(logs))
	if modelRewriteRequests > 0 {
		summary.ModelRewriteErrorRate = float64(modelRewriteErrors) / float64(modelRewriteRequests)
	}
	summary.P95DurationMs = percentileInt64(durationValues, 0.95)
	summary.P95RerankMs = percentileInt64(rerankValues, 0.95)
	if phase2Requests > 0 {
		errorRate := float64(phase2Failures) / float64(phase2Requests)
		emptyAfterFilterRate := float64(phase2EmptyAfterFilter) / float64(phase2Requests)
		if errorRate > 0.03 {
			summary.RollbackRecommended = true
			summary.Risks = append(summary.Risks, fmt.Sprintf("phase2 error rate %.2f%% exceeds 3%%", errorRate*100))
		}
		if emptyAfterFilterRate > 0.15 {
			summary.RollbackRecommended = true
			summary.Risks = append(summary.Risks, fmt.Sprintf("phase2 Empty-After-Filter ratio %.2f%% exceeds 15%%", emptyAfterFilterRate*100))
		}
	}
	if summary.P95DurationMs > 2000 {
		summary.RollbackRecommended = true
		summary.Risks = append(summary.Risks, fmt.Sprintf("retrieve P95 latency %dms exceeds 2000ms", summary.P95DurationMs))
	}
	if summary.P95RerankMs > 800 {
		summary.Risks = append(summary.Risks, fmt.Sprintf("rerank P95 latency %dms exceeds 800ms", summary.P95RerankMs))
	}
	if summary.ModelRewriteErrorRate > 0.2 {
		summary.Risks = append(summary.Risks, fmt.Sprintf("model rewrite error rate %.2f%% exceeds 20%%", summary.ModelRewriteErrorRate*100))
	}

	return summary
}

// PauseIngest 处理暂停入库消费的请求。
// 请求：需登录；调用 ragqueue.PauseKnowledgeIngest 暂停消息消费，返回 {"paused": true}。
func PauseIngest(ctx context.Context, c *app.RequestContext) {
	if middleware.GetUserID(c) == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}

	ragqueue.PauseKnowledgeIngest()
	response.Success(ctx, c, map[string]interface{}{"paused": true})
}

// ResumeIngest 处理恢复入库消费的请求。
// 请求：需登录；调用 ragqueue.ResumeKnowledgeIngest 恢复消息消费，返回 {"paused": false}。
func ResumeIngest(ctx context.Context, c *app.RequestContext) {
	if middleware.GetUserID(c) == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}

	ragqueue.ResumeKnowledgeIngest()
	response.Success(ctx, c, map[string]interface{}{"paused": false})
}

// GetIngestStatus 处理查询入库消费状态的请求。
// 请求：需登录；调用 ragqueue.IsKnowledgeIngestPaused 查询当前消费是否暂停，返回 {"paused": bool}。
func GetIngestStatus(ctx context.Context, c *app.RequestContext) {
	if middleware.GetUserID(c) == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}

	paused := ragqueue.IsKnowledgeIngestPaused()
	response.Success(ctx, c, map[string]interface{}{"paused": paused})
}

// dashboardStatsResponse 仪表盘统计响应体（按当前用户/租户隔离聚合）。
type dashboardStatsResponse struct {
	KBCount            int64 `json:"kb_count"`            // 知识库总数
	DocumentCount      int64 `json:"document_count"`      // 文档总数（未软删）
	ProcessingJobCount int64 `json:"processing_job_count"` // 处理中任务数（pending/processing/retrying）
	FailedJobCount     int64 `json:"failed_job_count"`    // 失败任务数（failed/dead）
}

// GetDashboardStats 处理获取当前用户仪表盘统计的请求。
// 请求：需登录，按 tenant/user 隔离；分别聚合统计 KB 数、文档数、处理中任务数、失败任务数，
// 返回 dashboardStatsResponse。
//
// ARCH-02 存量违规：本函数直接使用 repository.GetDB + model 聚合查询，待渐进重构到 service。
// PERF-01：使用 4 次独立聚合 Count（固定次数，非 N+1），未按 KB 维度循环查询。
func GetDashboardStats(ctx context.Context, c *app.RequestContext) {
	userID := middleware.GetUserID(c)
	if userID == 0 {
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}
	tenantID := getCurrentTenantID(c)

	var kbCount int64
	err := applyActorIsolationScope(
		repository.GetDB().Model(&model.KBKnowledgeBase{}),
		tenantID,
		userID,
		"tenant_id",
		"user_id",
	).Count(&kbCount).Error
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to count knowledge bases", err))
		return
	}

	var docCount int64
	err = applyActorIsolationScope(
		repository.GetDB().Model(&model.KBDocument{}).Where("deleted = 0"),
		tenantID,
		userID,
		"tenant_id",
		"user_id",
	).Count(&docCount).Error
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to count documents", err))
		return
	}

	var processingCount int64
	err = applyActorIsolationScope(
		repository.GetDB().Model(&model.KBIngestJob{}).Where("status IN ?", []model.KBIngestJobStatus{
			model.KBIngestJobStatusPending,
			model.KBIngestJobStatusProcessing,
			model.KBIngestJobStatusRetrying,
		}),
		tenantID,
		userID,
		"tenant_id",
		"user_id",
	).Count(&processingCount).Error
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to count processing jobs", err))
		return
	}

	var failedCount int64
	err = applyActorIsolationScope(
		repository.GetDB().Model(&model.KBIngestJob{}).Where("status IN ?", []model.KBIngestJobStatus{
			model.KBIngestJobStatusFailed,
			model.KBIngestJobStatusDead,
		}),
		tenantID,
		userID,
		"tenant_id",
		"user_id",
	).Count(&failedCount).Error
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("failed to count failed jobs", err))
		return
	}

	response.Success(ctx, c, dashboardStatsResponse{
		KBCount:            kbCount,
		DocumentCount:      docCount,
		ProcessingJobCount: processingCount,
		FailedJobCount:     failedCount,
	})
}
