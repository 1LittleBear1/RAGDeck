package infrastructure

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	authpkg "interview-agents/internal/auth"
	"interview-agents/internal/config"
	answerapp "interview-agents/internal/contexts/answer/application"
	d "interview-agents/internal/contexts/answer/domain"
	kbapp "interview-agents/internal/contexts/kb/application"
	kbdomain "interview-agents/internal/contexts/kb/domain"
	kbinfra "interview-agents/internal/contexts/kb/infrastructure"
	gw "interview-agents/internal/contexts/modelgateway/application"
	retrievalapp "interview-agents/internal/contexts/retrieval/application"
	record "interview-agents/internal/contexts/retrieval/infrastructure/record"
	"interview-agents/internal/milvus"
	"interview-agents/internal/milvus/retrieval"
	"interview-agents/internal/model"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
	"golang.org/x/time/rate"
	"gorm.io/gorm"
)

const (
	answerGenerationTimeout = 90 * time.Second

	answerEvidenceRuneLimit = 4000
)

// ProductionOptions 是 cmd/rag-server 注入生产适配器的显式配置快照。
type ProductionOptions struct {
	Gateway                     gw.Gateway
	AnswerStream                config.AnswerStreamConfig
	Trajectories                answerapp.TrajectoryRepository
	RAGEnabled                  bool
	AllowDevBypass              bool
	UserQPSLimit                int
	EnableHybridRetrieval       bool
	EnableEvidenceRefusal       bool
	EvidenceMinRerankScore      float64
	EvidenceMinDensity          float64
	EvidenceMinCitationCoverage float64
	KnowledgeCollection         string
	DefaultCollection           string
	LLM                         config.LLMConfig
	ResolveLLM                  func(context.Context, uint64, uint64) (config.LLMConfig, error)
	ResolveReranker             func(context.Context, uint64, uint64) (retrieval.Reranker, error)
	MilvusManager               *milvus.MilvusManager
}

// NewProductionUseCase 组装知识问答 application 服务及其生产适配器。
func NewProductionUseCase(options ProductionOptions) *answerapp.AnswerService {
	kbRepo := kbinfra.NewKBRepositoryAdapter()
	docRepo := kbinfra.NewDocumentRepositoryAdapter()
	binder := kbapp.NewCollectionBindingService(kbRepo, kbdomain.CollectionAssignmentPolicy{
		ConfigKnowledgeCollection: options.KnowledgeCollection,
		ConfigDefaultCollection:   options.DefaultCollection,
	})
	return answerapp.NewAnswerService(
		newKBAuthorizer(kbRepo, options.AllowDevBypass, options.UserQPSLimit),
		&answerEvidenceRetriever{options: options, binder: binder, documents: docRepo},
		&answerOpenAIGenerator{gateway: options.Gateway, config: options.LLM, resolve: options.ResolveLLM, summaryLimit: options.AnswerStream.PrefixCacheKBSummaryMaxRunes},
		answerUUIDGenerator{}, answerapp.StreamOptions{Repository: options.Trajectories, Enabled: options.AnswerStream.TrajectoryEnabled, PersistTimeout: time.Duration(options.AnswerStream.TrajectoryPersistTimeoutMS) * time.Millisecond, MaxBytes: options.AnswerStream.TrajectoryMaxBytes},
	)
}

type answerUUIDGenerator struct{}

func (answerUUIDGenerator) NewID() string { return uuid.NewString() }

type answerKBAuthorizer struct {
	repository     kbdomain.KnowledgeBaseRepository
	allowDevBypass bool
	qpsLimit       int
	mu             sync.Mutex
	limiters       map[uint]*rate.Limiter
}

func newKBAuthorizer(repository kbdomain.KnowledgeBaseRepository, allowDevBypass bool, qpsLimit int) *answerKBAuthorizer {
	return &answerKBAuthorizer{
		repository:     repository,
		allowDevBypass: allowDevBypass,
		qpsLimit:       qpsLimit,
		limiters:       make(map[uint]*rate.Limiter),
	}
}

func (a *answerKBAuthorizer) Authorize(ctx context.Context, kbIDs []uint64) error {
	_, err := a.AuthorizeSummaries(ctx, kbIDs)
	return err
}

func (a *answerKBAuthorizer) AuthorizeSummaries(ctx context.Context, kbIDs []uint64) ([]d.KBPrefixSummary, error) {
	var summaries []d.KBPrefixSummary
	identity := authpkg.GetIdentity(ctx)
	scopedRead := identity.AuthType == authpkg.AuthTypeInternalAgent && identity.UserID != 0 && identity.TenantID != 0 && len(kbIDs) == 1 && len(identity.KBIDs) == 1 && identity.KBIDs[0] == kbIDs[0] && authpkg.HasAPIKeyPermission(identity.Permissions, "retrieve")
	if !scopedRead && !a.identityAllowed(identity) {
		return nil, answerapp.NewAnswerError(answerapp.ErrorCodeUnauthorized, "需要有效的 JWT access token", nil)
	}
	if !a.allowRequest(identity.UserID) {
		return nil, answerapp.NewAnswerError(answerapp.ErrorCodeRateLimited, "知识问答请求过于频繁", nil)
	}

	for _, kbID := range kbIDs {
		kb, err := a.repository.GetByID(ctx, kbID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, answerapp.NewAnswerError(answerapp.ErrorCodeKnowledgeBaseNotFound, "知识库不存在", err)
			}
			return nil, answerapp.NewAnswerError(answerapp.ErrorCodeServiceUnavailable, "知识库授权服务不可用", err)
		}
		if !kbdomain.IsKnowledgeBaseAccessibleToActor(kb, kbdomain.ActorScope{TenantID: identity.TenantID, UserID: identity.UserID}) {
			return nil, answerapp.NewAnswerError(answerapp.ErrorCodeForbidden, "没有该知识库的读取权限", nil)
		}
		if kb.Status != kbdomain.KnowledgeBaseStatusActive {
			return nil, answerapp.NewAnswerError(answerapp.ErrorCodeServiceUnavailable, "知识库当前不可用于问答", nil)
		}
		summaries = append(summaries, d.KBPrefixSummary{KBID: kbID, Summary: kb.Description})
	}
	if _, err := retrievalapp.ProductionRetrieveAuthorizer().Authorize(ctx, kbIDs); err != nil {
		switch {
		case errors.Is(err, retrievalapp.ErrRetrieveIdentity):
			return nil, answerapp.NewAnswerError(answerapp.ErrorCodeUnauthorized, "需要有效身份", err)
		case errors.Is(err, retrievalapp.ErrRetrieveForbidden):
			return nil, answerapp.NewAnswerError(answerapp.ErrorCodeForbidden, "没有知识库读取权限", err)
		default:
			return nil, answerapp.NewAnswerError(answerapp.ErrorCodeServiceUnavailable, "知识库授权服务不可用", err)
		}
	}

	return summaries, nil
}

func (a *answerKBAuthorizer) identityAllowed(identity *authpkg.Identity) bool {
	if identity == nil || identity.UserID == 0 || identity.TenantID == 0 {
		return false
	}
	return identity.AuthType == authpkg.AuthTypeJWT ||
		(a.allowDevBypass && identity.AuthType == authpkg.AuthTypeDevAdminBypass)
}

func (a *answerKBAuthorizer) allowRequest(userID uint) bool {
	if a.qpsLimit <= 0 {
		return true
	}
	a.mu.Lock()
	limiter := a.limiters[userID]
	if limiter == nil {
		limiter = rate.NewLimiter(rate.Limit(a.qpsLimit), a.qpsLimit)
		a.limiters[userID] = limiter
	}
	a.mu.Unlock()
	return limiter.Allow()
}

type answerEvidenceRetriever struct {
	options   ProductionOptions
	binder    *kbapp.CollectionBindingService
	documents kbdomain.DocumentRepository
}

func (r *answerEvidenceRetriever) Retrieve(ctx context.Context, req answerapp.Request) (answerapp.Evidence, error) {
	if !r.options.RAGEnabled {
		return answerapp.Evidence{}, answerapp.NewAnswerError(answerapp.ErrorCodeServiceUnavailable, "RAG 服务未启用", nil)
	}
	manager := r.options.MilvusManager
	if manager == nil {
		return answerapp.Evidence{}, answerapp.NewAnswerError(answerapp.ErrorCodeServiceUnavailable, "Milvus 未初始化", nil)
	}
	retriever := manager.GetRetrieverService()
	if retriever == nil {
		return answerapp.Evidence{}, answerapp.NewAnswerError(answerapp.ErrorCodeServiceUnavailable, "检索服务未初始化", nil)
	}

	targets, collection, err := r.binder.BuildRetrieveTargets(ctx, req.KBIDs)
	if err != nil {
		return answerapp.Evidence{}, answerapp.NewAnswerError(answerapp.ErrorCodeRetrievalFailed, "解析知识库检索目标失败", err)
	}
	executorTargets := make([]retrievalapp.RetrieveTargetSpec, 0, len(targets))
	for _, target := range targets {
		executorTargets = append(executorTargets, retrievalapp.RetrieveTargetSpec{
			Collection: target.Collection,
			KBIDs:      append([]uint64(nil), target.KBIDs...),
		})
	}

	identity := authpkg.GetIdentity(ctx)
	if identity == nil || identity.TenantID == 0 {
		return answerapp.Evidence{}, answerapp.NewAnswerError(answerapp.ErrorCodeUnauthorized, "无法解析检索租户", nil)
	}
	useHybrid := r.options.EnableHybridRetrieval && manager.GetHybridRetriever() != nil
	startedAt := time.Now()
	result, err := retrievalapp.NewRetrieveExecutor(manager, retriever).ExecuteSearch(ctx, retrievalapp.ExecuteSearchParams{
		AuthorizedKBIDs: req.KBIDs, ReleaseVersion: "answer_v1", Debug: true, StepObserver: req.StepObserver, RetrievalMode: req.RetrievalMode, Query: req.Query, TenantID: identity.TenantID, Profile: req.Profile, MetadataFilter: req.CompiledFilter, TopK: req.Profile.DefaultTopK, RequestID: req.RequestID, QueryType: "general",
		UseHybrid: useHybrid, Targets: executorTargets, Collection: collection,
	})
	evidence := answerapp.Evidence{RequestID: req.RequestID}
	if result != nil {
		evidence.AgenticMetrics = result.Metrics.AgenticMetrics
	}
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return evidence, answerapp.NewAnswerError(answerapp.ErrorCodeTimeout, "证据检索超时", err)
		}
		return evidence, answerapp.NewAnswerError(answerapp.ErrorCodeRetrievalFailed, "证据检索失败", err)
	}
	if result == nil {
		evidence.Insufficient = true
		return evidence, nil
	}

	retrievalapp.AnnotateRetrieveDocs(result.Documents, collection, result.Metrics.RetrieverVersion, useHybrid)
	sortDocumentsByScore(result.Documents)
	if err := ctx.Err(); err != nil {
		return evidence, err
	}
	// 混合检索已用租户网关完成精排时，同一批证据只计费一次。
	gatewayReranked := r.options.Gateway != nil && useHybrid && manager.Config != nil && manager.Config.RAG.FeatureFlags.EnableAdvancedRerank && result.Metrics.RerankVersion != ""
	if r.options.ResolveReranker != nil && !gatewayReranked {
		identity := authpkg.GetIdentity(ctx)
		if identity == nil || identity.TenantID == 0 || identity.UserID == 0 {
			return evidence, answerapp.NewAnswerError(answerapp.ErrorCodeUnauthorized, "无法解析 Rerank 模型所属用户", nil)
		}
		reranker, resolveErr := r.options.ResolveReranker(ctx, identity.TenantID, uint64(identity.UserID))
		if resolveErr != nil {
			return evidence, answerapp.NewAnswerError(answerapp.ErrorCodeServiceUnavailable, "读取 Rerank 模型配置失败", resolveErr)
		}
		if reranker != nil {
			reranked, rerankErr := reranker.Rerank(retrieval.WithRerankRequestID(ctx, req.RequestID), req.Query, result.Documents)
			if rerankErr != nil {
				return evidence, answerapp.NewAnswerError(answerapp.ErrorCodeRetrievalFailed, "Rerank 执行失败", rerankErr)
			}
			if reranked != nil {
				result.Documents = reranked.Documents
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return evidence, err
	}
	citations := r.buildCitations(ctx, result.Documents, req.KBIDs)
	if err := ctx.Err(); err != nil {
		return evidence, err
	}
	outcome := retrievalapp.ResolveEvidenceGateOutcome(req.Query, result.Documents, result.Metrics, retrievalapp.ProfileEvidenceGate(req.Profile))
	evidence.Citations = citations
	evidence.Insufficient = outcome.Refused() || len(citations) == 0
	result.ConfirmVisibleEvidence(!evidence.Insufficient && len(citations) == len(result.Documents))
	// 同步写入检索审计日志与调试追踪，确保聊天页「查看检索过程」跳转可查。
	if strings.TrimSpace(req.RequestID) != "" {
		retrieveLog := buildAnswerRetrieveLog(req, identity, collection, useHybrid, result, citations, outcome, time.Since(startedAt))
		record.PersistRetrieveLog(retrieveLog, record.DefaultLogTimeout)
	}
	return evidence, nil
}

// buildAnswerRetrieveLog 将知识问答阶段的检索结果组装为标准 KBRetrieveLog（含 DebugTrace）。
func buildAnswerRetrieveLog(
	req answerapp.Request,
	identity *authpkg.Identity,
	collection string,
	useHybrid bool,
	result *retrievalapp.SearchResult,
	citations []answerapp.Citation,
	outcome retrievalapp.EvidenceGateOutcome,
	elapsed time.Duration,
) *model.KBRetrieveLog {
	metrics := result.Metrics
	if outcome.Refused() {
		metrics.EvidenceGateResult = "refused"
		if strings.TrimSpace(outcome.RefusalReason) != "" {
			metrics.RefusalReason = outcome.RefusalReason
		}
	} else if strings.TrimSpace(metrics.EvidenceGateResult) == "" {
		metrics.EvidenceGateResult = "pass"
	}

	resultStatus := model.RetrieveResultStatusSuccess
	if len(citations) == 0 {
		resultStatus = model.RetrieveResultStatusNoResult
	}

	routes := "dense"
	if useHybrid {
		routes = "dense+sparse"
	}

	kbParts := make([]string, 0, len(req.KBIDs))
	for _, id := range req.KBIDs {
		kbParts = append(kbParts, strconv.FormatUint(id, 10))
	}

	durationMs := elapsed.Milliseconds()

	retrieveLog := &model.KBRetrieveLog{
		RequestID:             req.RequestID,
		TenantID:              identity.TenantID,
		UserID:                identity.UserID,
		AuthType:              string(identity.AuthType),
		PermissionResult:      "allowed",
		SourceAPI:             "knowledge_answer",
		FusionStrategy:        metrics.FusionStrategy,
		RRFK:                  metrics.RRFK,
		KBIDs:                 strings.Join(kbParts, ","),
		Query:                 req.Query,
		FinalQuery:            firstNonEmpty(metrics.FinalQuery, req.Query),
		TopK:                  req.Profile.DefaultTopK,
		CandidateTopK:         metrics.CandidateTopK,
		FinalTopK:             metrics.FinalTopK,
		TokenBudget:           metrics.TokenBudget,
		ContextTokens:         metrics.ContextTokens,
		QueryType:             "general",
		TruncateReason:        metrics.TruncateReason,
		Rewrite:               metrics.RewriteQuery,
		RewriteStrategy:       metrics.RewriteStrategy,
		RewriteApplied:        metrics.RewriteApplied,
		Strategy:              firstNonEmpty(metrics.Strategy, req.Profile.Name),
		Routes:                routes,
		Collection:            collection,
		RetrieverVersion:      metrics.RetrieverVersion,
		EmptyReason:           metrics.EmptyReason,
		ParentChildEnabled:    metrics.ParentChildEnabled,
		ParentFillStrategy:    metrics.ParentFillStrategy,
		ParentFillCount:       metrics.ParentFillCount,
		ParentFillFallback:    metrics.ParentFillFallback,
		ParentFillTokens:      metrics.ParentFillTokens,
		TopKDecisionReason:    metrics.TopKDecisionReason,
		FinalCount:            len(citations),
		TruncatedCount:        metrics.TruncatedCount,
		DenseHits:             metrics.DenseHits,
		SparseHits:            metrics.SparseHits,
		DenseParticipation:    metrics.DenseParticipation,
		SparseParticipation:   metrics.SparseParticipation,
		PrimaryDenseCount:     metrics.PrimaryDenseCount,
		PrimarySparseCount:    metrics.PrimarySparseCount,
		DualRouteFinalCount:   metrics.DualRouteFinalCount,
		DenseContribution:     metrics.DenseContribution,
		SparseContribution:    metrics.SparseContribution,
		SparseCandidateBefore: metrics.SparseCandidateBefore,
		SparseCandidateAfter:  metrics.SparseCandidateAfter,
		EvidenceGateResult:    metrics.EvidenceGateResult,
		RefusalReason:         metrics.RefusalReason,
		CitationSupported:     metrics.CitationSupported,
		CitationSupportScore:  metrics.CitationSupportScore,
		UnsupportedClaimCount: metrics.UnsupportedClaimCount,
		ResultStatus:          resultStatus,
		EmbeddingMs:           metrics.EmbeddingMs,
		SearchMs:              metrics.SearchMs,
		PostprocessMs:         metrics.PostprocessMs,
		RerankMs:              metrics.RerankMs,
		RerankModel:           metrics.RerankModel,
		DurationMs:            durationMs,
	}

	thresholds := retrievalapp.DebugTraceThresholds{
		MinRerankScore:      req.Profile.EvidenceMinRerankScore,
		MinDensity:          req.Profile.EvidenceMinDensity,
		MinCitationCoverage: req.Profile.EvidenceMinCitationCoverage,
	}
	retrieveLog.DebugTrace = retrievalapp.EncodeDebugTraceResponse(retrievalapp.BuildDebugTraceResponse(
		retrievalapp.BuildDebugTraceLogInput(retrieveLog),
		metrics,
		citations,
		result.Debug,
		thresholds,
	))
	return retrieveLog
}

func (r *answerEvidenceRetriever) buildCitations(ctx context.Context, docs []*schema.Document, kbIDs []uint64) []answerapp.Citation {
	allowed := make(map[uint64]struct{}, len(kbIDs))
	for _, kbID := range kbIDs {
		allowed[kbID] = struct{}{}
	}
	citations := make([]answerapp.Citation, 0, len(docs))
	for _, doc := range docs {
		if ctx.Err() != nil {
			break
		}
		if doc == nil || strings.TrimSpace(doc.Content) == "" {
			continue
		}
		documentID := metadataUint64(doc.MetaData, "document_id")
		if documentID == 0 {
			continue
		}
		stored, err := r.documents.GetByID(ctx, documentID)
		if err != nil || stored == nil {
			continue
		}
		if _, ok := allowed[stored.KbID]; !ok {
			continue
		}
		chunkID := firstNonEmpty(doc.ID, metadataString(doc.MetaData, "chunk_id"))
		if chunkID == "" {
			continue
		}
		var pageNumber *int
		if page := metadataInt(doc.MetaData, "page_number"); page > 0 {
			pageCopy := page
			pageNumber = &pageCopy
		}
		citations = append(citations, answerapp.Citation{
			KBID: stored.KbID, DocumentID: documentID, ChunkID: chunkID,
			ChunkIndex: metadataInt(doc.MetaData, "chunk_index"), FileName: firstNonEmpty(metadataString(doc.MetaData, "file_name"), stored.FileName),
			Content: doc.Content, PageNumber: pageNumber, SectionTitle: metadataString(doc.MetaData, "section_title"), SourceURL: metadataString(doc.MetaData, "source_url"),
		})
	}
	return citations
}

func sortDocumentsByScore(docs []*schema.Document) {
	sort.SliceStable(docs, func(i, j int) bool {
		return documentDisplayScore(docs[i]) > documentDisplayScore(docs[j])
	})
}

func documentDisplayScore(doc *schema.Document) float64 {
	if doc == nil {
		return 0
	}
	if score := metadataFloat64(doc.MetaData, "rerank_score"); score > 0 {
		return score
	}
	return metadataFloat64(doc.MetaData, "score")
}

func metadataString(metadata map[string]interface{}, key string) string {
	if value, ok := metadata[key].(string); ok {
		return strings.TrimSpace(value)
	}
	return ""
}

func metadataUint64(metadata map[string]interface{}, key string) uint64 {
	switch value := metadata[key].(type) {
	case uint64:
		return value
	case uint:
		return uint64(value)
	case int:
		if value > 0 {
			return uint64(value)
		}
	case int64:
		if value > 0 {
			return uint64(value)
		}
	case float64:
		if value > 0 {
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

func metadataInt(metadata map[string]interface{}, key string) int {
	switch value := metadata[key].(type) {
	case int:
		return value
	case int64:
		return int(value)
	case float64:
		return int(value)
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(value))
		if err == nil {
			return parsed
		}
	}
	return 0
}

func metadataFloat64(metadata map[string]interface{}, key string) float64 {
	switch value := metadata[key].(type) {
	case float64:
		return value
	case float32:
		return float64(value)
	case int:
		return float64(value)
	case int64:
		return float64(value)
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err == nil {
			return parsed
		}
	}
	return 0
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

var _ answerapp.KBAuthorizer = (*answerKBAuthorizer)(nil)
var _ answerapp.Retriever = (*answerEvidenceRetriever)(nil)
var _ answerapp.Generator = (*answerOpenAIGenerator)(nil)
