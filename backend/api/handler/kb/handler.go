package kb

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"interview-agents/api/response"
	"interview-agents/internal/config"
	"interview-agents/internal/contexts/kb/application"
	access "interview-agents/internal/contexts/kb/application/access"
	kbdomain "interview-agents/internal/contexts/kb/domain"
	kbinfra "interview-agents/internal/contexts/kb/infrastructure"
	kbdto "interview-agents/internal/contexts/kb/interfaces"
	retrievalapp "interview-agents/internal/contexts/retrieval/application"
	retrievaldomain "interview-agents/internal/contexts/retrieval/domain"
	myerrors "interview-agents/internal/errors"
	"interview-agents/internal/middleware"
	"interview-agents/internal/model"

	"github.com/cloudwego/hertz/pkg/app"
	"golang.org/x/time/rate"
)

const (
	defaultKBPageSize = 10
	// maxKBPageSize 列表分页 page_size 上限，防止恶意传入超大值拖垮数据库与内存。
	// 超过该值的 page_size 会被 clampPageSize 截断为该值（FUNC-02）。
	maxKBPageSize                = 100
	defaultRetrieveTimeout       = 3 * time.Second
	// maxKnowledgeFileSize 单个知识文档上传上限（50MB），与 parser-provider 保持一致。
	maxKnowledgeFileSize         = 50 * 1024 * 1024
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
		f, err := kbinfra.SharedFactory()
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
	Debug                bool                                `json:"debug"`
	ForceRefresh         bool                                `json:"force_refresh"`
	DisableCache         bool                                `json:"disable_cache"`
	RetrievalMode        string                              `json:"retrieval_mode"`
	EnableTreeNavigation *bool                               `json:"enable_tree_navigation"`
	StrategyProfile      string                              `json:"strategy_profile"`
	MetadataFilter       retrievaldomain.MetadataFilterInput `json:"metadata_filter"`
	KBID                 uint64                              `json:"kb_id"`               // 单知识库检索 ID（与 kb_ids 二选一，均可空时检索当前身份获准读取的活跃 KB）
	KBIDs                []uint64                            `json:"kb_ids"`              // 多知识库检索 ID 列表
	Query                string                              `json:"query" vd:"len($)>0"` // 检索查询语句（必填，非空）
	TopK                 int                                 `json:"top_k"`               // 结果数受档位上下限约束，省略时使用档位默认值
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
	Version    uint32 `json:"version,omitempty"`
	Updated    bool   `json:"updated,omitempty"`
	DocumentID uint64 `json:"document_id"`      // 文档 ID
	JobID      uint64 `json:"job_id"`           // 入库任务 ID
	Status     string `json:"status"`           // 任务状态（accepted/failed 等）
	Reused     bool   `json:"reused,omitempty"` // 是否复用已有文档（重复文件上传时为 true）
}

// jobListResponse 入库任务列表响应。
type jobListResponse struct {
	Items    []*model.KBIngestJob `json:"items"`     // 任务列表
	Total    int64                `json:"total"`     // 总条数
	Page     int                  `json:"page"`      // 当前页码
	PageSize int                  `json:"page_size"` // 每页条数（受 FUNC-02 上限 100 约束）
}

// citation 检索结果引用来源，标识命中文本片段所属的知识库、文档和分块位置。
type retrieveTimingMeta struct {
	StageLatencies map[string]int64 `json:"stage_latencies_ms"`
}

func timingMeta(c *app.RequestContext, started time.Time, m retrievalapp.SearchMetrics) *retrieveTimingMeta {
	if string(c.GetHeader("X-RAG-Timing")) != "1" {
		return nil
	}
	authMS := c.GetInt64("retrieve_auth_ms")
	return &retrieveTimingMeta{StageLatencies: map[string]int64{"auth_ms": authMS, "embed_ms": m.EmbeddingMs, "dense_ms": m.SearchMs - m.SparseMs, "sparse_ms": m.SparseMs, "rerank_ms": m.RerankMs, "total_ms": authMS + time.Since(started).Milliseconds()}}
}

type retrieveResponse struct {
	Meta               *retrieveTimingMeta               `json:"meta,omitempty"`
	StrategyProfile    string                            `json:"strategy_profile,omitempty"`
	RequestID          string                            `json:"request_id"`                     // 请求唯一标识
	Items              []retrieveItem                    `json:"items"`                          // 检索结果列表
	EvidenceGateResult string                            `json:"evidence_gate_result,omitempty"` // 证据门控判定结果
	CitationCheck      *retrievalapp.CitationCheckResult `json:"citation_check,omitempty"`       // 引用校验结果
	Refusal            *retrievalapp.RefusalPayload      `json:"refusal,omitempty"`              // 拒绝响应（证据不足时）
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

	var documentID uint64
	if raw := c.PostForm("document_id"); raw != "" {
		documentID, err = parseUint64(raw, "document_id")
		if err != nil {
			response.BadRequest(ctx, c, err.Error())
			return
		}
		if documentID == 0 {
			response.BadRequest(ctx, c, "document_id must be positive")
			return
		}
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

	factory := getKBFactory()
	if factory == nil {
		response.InternalServerError(ctx, c, "知识库服务未初始化")
		return
	}
	result, err := factory.DocumentCommandService().Upload(ctx, application.UploadDocumentCommand{
		KBID:        kbID,
		DocumentID:  documentID,
		FileName:    fileName,
		FileType:    fileType,
		ContentType: fileHeader.Header.Get("Content-Type"),
		Content:     content,
		Hash:        fileHash,
		Scope:       actorScope(c),
	})
	if err != nil {
		if errors.Is(err, application.ErrKBNotFound) || errors.Is(err, application.ErrDocumentNotFound) {
			response.NotFound(ctx, c, err.Error())
			return
		}
		response.ErrorFromErr(ctx, c, myerrors.NewDBError("文档上传失败", err))
		return
	}
	response.Success(ctx, c, uploadDocumentResponse{
		DocumentID: result.DocumentID,
		JobID:      result.JobID,
		Status:     result.Status,
		Reused:     result.Reused,
		Version:    result.Version,
		Updated:    result.Updated,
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

func mustKnowledgeBaseExistForActor(c *app.RequestContext, id uint64) (*model.KBKnowledgeBase, error) {
	return access.MustKnowledgeBaseExistForActor(actorScope(c), id)
}
func mustJobExistForActor(c *app.RequestContext, id uint64) (*model.KBIngestJob, error) {
	return access.MustJobExistForActor(actorScope(c), id)
}
func mustDocumentExistForActor(c *app.RequestContext, id uint64) (*model.KBDocument, error) {
	return access.MustDocumentExistForActor(actorScope(c), id)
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

func validateKnowledgeFile(fileHeader *multipart.FileHeader) (string, error) {
	if fileHeader == nil {
		return "", fmt.Errorf("file is required")
	}
	if fileHeader.Size > maxKnowledgeFileSize {
		return "", fmt.Errorf("file size cannot exceed 50MB")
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
		if err := file.Close(); err != nil {
			log.Printf("关闭上传文件失败: %v", err)
		}
	}(file)

	content, err := io.ReadAll(io.LimitReader(file, maxKnowledgeFileSize+1))
	if err != nil {
		return nil, "", fmt.Errorf("failed to read uploaded file: %w", err)
	}
	if len(content) == 0 {
		return nil, "", fmt.Errorf("uploaded file is empty")
	}
	if len(content) > maxKnowledgeFileSize {
		return nil, "", fmt.Errorf("file size cannot exceed 50MB")
	}

	sum := sha256.Sum256(content)
	return content, hex.EncodeToString(sum[:]), nil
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

func getOperationReason(c *app.RequestContext) string {
	reason := strings.TrimSpace(string(c.Query("operation_reason")))
	if reason != "" {
		return reason
	}
	return strings.TrimSpace(c.PostForm("operation_reason"))
}
