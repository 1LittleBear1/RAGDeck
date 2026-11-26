package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	authpkg "interview-agents/internal/auth"
	"interview-agents/internal/config"
	answerapp "interview-agents/internal/contexts/answer/application"
	kbapp "interview-agents/internal/contexts/kb/application"
	kbdomain "interview-agents/internal/contexts/kb/domain"
	kbinfra "interview-agents/internal/contexts/kb/infrastructure"
	retrievalapp "interview-agents/internal/contexts/retrieval/application"
	"interview-agents/internal/milvus"
	"interview-agents/internal/milvus/retrieval"

	openai "github.com/cloudwego/eino-ext/components/model/openai"
	einomodel "github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
	"golang.org/x/time/rate"
	"gorm.io/gorm"
)

const (
	answerGenerationTimeout = 90 * time.Second
	answerEvidenceTopK      = 5
	answerEvidenceRuneLimit = 4000
)

// ProductionOptions 是 cmd/rag-server 注入生产适配器的显式配置快照。
type ProductionOptions struct {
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
		&answerOpenAIGenerator{config: options.LLM, resolve: options.ResolveLLM},
		answerUUIDGenerator{},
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
	identity := authpkg.GetIdentity(ctx)
	if !a.identityAllowed(identity) {
		return answerapp.NewAnswerError(answerapp.ErrorCodeUnauthorized, "需要有效的 JWT access token", nil)
	}
	if !a.allowRequest(identity.UserID) {
		return answerapp.NewAnswerError(answerapp.ErrorCodeRateLimited, "知识问答请求过于频繁", nil)
	}

	for _, kbID := range kbIDs {
		kb, err := a.repository.GetByID(ctx, kbID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return answerapp.NewAnswerError(answerapp.ErrorCodeKnowledgeBaseNotFound, "知识库不存在", err)
			}
			return answerapp.NewAnswerError(answerapp.ErrorCodeServiceUnavailable, "知识库授权服务不可用", err)
		}
		if !kbdomain.IsKnowledgeBaseAccessibleToActor(kb, kbdomain.ActorScope{TenantID: identity.TenantID, UserID: identity.UserID}) {
			return answerapp.NewAnswerError(answerapp.ErrorCodeForbidden, "没有该知识库的读取权限", nil)
		}
		if kb.Status != kbdomain.KnowledgeBaseStatusActive {
			return answerapp.NewAnswerError(answerapp.ErrorCodeServiceUnavailable, "知识库当前不可用于问答", nil)
		}
	}
	if _, err := retrievalapp.ProductionRetrieveAuthorizer().Authorize(ctx, kbIDs); err != nil {
		switch {
		case errors.Is(err, retrievalapp.ErrRetrieveIdentity):
			return answerapp.NewAnswerError(answerapp.ErrorCodeUnauthorized, "需要有效身份", err)
		case errors.Is(err, retrievalapp.ErrRetrieveForbidden):
			return answerapp.NewAnswerError(answerapp.ErrorCodeForbidden, "没有知识库读取权限", err)
		default:
			return answerapp.NewAnswerError(answerapp.ErrorCodeServiceUnavailable, "知识库授权服务不可用", err)
		}
	}

	return nil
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

	useHybrid := r.options.EnableHybridRetrieval && manager.GetHybridRetriever() != nil
	result, err := retrievalapp.NewRetrieveExecutor(manager, retriever).ExecuteSearch(ctx, retrievalapp.ExecuteSearchParams{
		Query: req.Query, TopK: answerEvidenceTopK, RequestID: req.RequestID, QueryType: "general",
		UseHybrid: useHybrid, Targets: executorTargets, Collection: collection,
	})
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return answerapp.Evidence{}, answerapp.NewAnswerError(answerapp.ErrorCodeTimeout, "证据检索超时", err)
		}
		return answerapp.Evidence{}, answerapp.NewAnswerError(answerapp.ErrorCodeRetrievalFailed, "证据检索失败", err)
	}
	if result == nil {
		return answerapp.Evidence{RequestID: req.RequestID, Insufficient: true}, nil
	}

	retrievalapp.AnnotateRetrieveDocs(result.Documents, collection, result.Metrics.RetrieverVersion, useHybrid)
	sortDocumentsByScore(result.Documents)
	if r.options.ResolveReranker != nil {
		identity := authpkg.GetIdentity(ctx)
		if identity == nil || identity.TenantID == 0 || identity.UserID == 0 {
			return answerapp.Evidence{}, answerapp.NewAnswerError(answerapp.ErrorCodeUnauthorized, "无法解析 Rerank 模型所属用户", nil)
		}
		reranker, resolveErr := r.options.ResolveReranker(ctx, identity.TenantID, uint64(identity.UserID))
		if resolveErr != nil {
			return answerapp.Evidence{}, answerapp.NewAnswerError(answerapp.ErrorCodeServiceUnavailable, "读取 Rerank 模型配置失败", resolveErr)
		}
		if reranker != nil {
			reranked, rerankErr := reranker.Rerank(ctx, req.Query, result.Documents)
			if rerankErr != nil {
				return answerapp.Evidence{}, answerapp.NewAnswerError(answerapp.ErrorCodeRetrievalFailed, "Rerank 执行失败", rerankErr)
			}
			if reranked != nil {
				result.Documents = reranked.Documents
			}
		}
	}
	citations := r.buildCitations(ctx, result.Documents, req.KBIDs)
	outcome := retrievalapp.ResolveEvidenceGateOutcome(req.Query, result.Documents, result.Metrics, retrievalapp.EvidenceGateConfig{
		Enabled: r.options.EnableEvidenceRefusal, MinRerankScore: r.options.EvidenceMinRerankScore,
		MinEvidenceDensity: r.options.EvidenceMinDensity, MinCitationCoverage: r.options.EvidenceMinCitationCoverage,
	})
	return answerapp.Evidence{RequestID: req.RequestID, Citations: citations, Insufficient: outcome.Refused() || len(citations) == 0}, nil
}

func (r *answerEvidenceRetriever) buildCitations(ctx context.Context, docs []*schema.Document, kbIDs []uint64) []answerapp.Citation {
	allowed := make(map[uint64]struct{}, len(kbIDs))
	for _, kbID := range kbIDs {
		allowed[kbID] = struct{}{}
	}
	citations := make([]answerapp.Citation, 0, len(docs))
	for _, doc := range docs {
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

type answerOpenAIGenerator struct {
	config  config.LLMConfig
	resolve func(context.Context, uint64, uint64) (config.LLMConfig, error)
}

func (g *answerOpenAIGenerator) Stream(ctx context.Context, req answerapp.GenerationRequest) (answerapp.StreamReader, error) {
	runtimeConfig := g.config
	if g.resolve != nil {
		identity := authpkg.GetIdentity(ctx)
		if identity == nil || identity.TenantID == 0 || identity.UserID == 0 {
			return nil, answerapp.NewAnswerError(answerapp.ErrorCodeUnauthorized, "无法解析知识问答模型所属用户", nil)
		}
		resolved, err := g.resolve(ctx, identity.TenantID, uint64(identity.UserID))
		if err != nil {
			return nil, answerapp.NewAnswerError(answerapp.ErrorCodeServiceUnavailable, "读取知识问答模型配置失败", err)
		}
		runtimeConfig = resolved
	}
	provider := strings.ToLower(strings.TrimSpace(runtimeConfig.ProviderName))
	if provider != "" && provider != "openai" && provider != "openai-compatible" && provider != "openai_compatible" {
		return nil, answerapp.NewAnswerError(answerapp.ErrorCodeServiceUnavailable, "当前 LLM provider 暂不支持知识问答", nil)
	}
	if strings.TrimSpace(runtimeConfig.APIKey) == "" || strings.TrimSpace(runtimeConfig.ModelName) == "" {
		return nil, answerapp.NewAnswerError(answerapp.ErrorCodeServiceUnavailable, "知识问答 LLM 尚未配置", nil)
	}
	model, err := newAnswerChatModel(ctx, runtimeConfig)
	if err != nil {
		return nil, answerapp.NewAnswerError(answerapp.ErrorCodeServiceUnavailable, "初始化知识问答 LLM 失败", err)
	}
	generationCtx, cancel := context.WithTimeout(ctx, answerGenerationTimeout)
	stream, err := model.Stream(generationCtx, buildAnswerMessages(req))
	if err != nil {
		cancel()
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return nil, answerapp.NewAnswerError(answerapp.ErrorCodeTimeout, "回答生成超时", err)
		}
		return nil, answerapp.NewAnswerError(answerapp.ErrorCodeGenerationFailed, "回答生成失败", err)
	}
	return &answerEinoStreamReader{stream: stream, cancel: cancel}, nil
}

var newAnswerChatModel = func(ctx context.Context, cfg config.LLMConfig) (einomodel.BaseChatModel, error) {
	maxTokens := 1024
	temperature := float32(0.1)
	return openai.NewChatModel(ctx, &openai.ChatModelConfig{
		APIKey: strings.TrimSpace(cfg.APIKey), BaseURL: strings.TrimSpace(cfg.BaseURL), Model: strings.TrimSpace(cfg.ModelName),
		Timeout: answerGenerationTimeout, MaxCompletionTokens: &maxTokens, Temperature: &temperature,
	})
}

func buildAnswerMessages(req answerapp.GenerationRequest) []*schema.Message {
	const systemPrompt = "你是企业知识库问答助手。只能根据给定证据回答；证据不足时明确说明不知道，不得补充外部事实。每个关键结论使用 [1]、[2] 形式标注对应证据编号。"
	parts := []string{"问题：\n", req.Query, "\n\n证据：\n"}
	for index, citation := range req.Citations {
		parts = append(parts, fmt.Sprintf("[%d] 文件：%s；chunk_id：%s\n%s\n\n", index+1, citation.FileName, citation.ChunkID, truncateEvidence(citation.Content)))
	}
	return []*schema.Message{schema.SystemMessage(systemPrompt), schema.UserMessage(strings.Join(parts, ""))}
}

func truncateEvidence(content string) string {
	runes := []rune(strings.TrimSpace(content))
	if len(runes) <= answerEvidenceRuneLimit {
		return string(runes)
	}
	return string(runes[:answerEvidenceRuneLimit]) + "…"
}

type answerEinoStreamReader struct {
	stream *schema.StreamReader[*schema.Message]
	cancel context.CancelFunc
}

func (r *answerEinoStreamReader) Next() (string, error) {
	message, err := r.stream.Recv()
	if err != nil || message == nil {
		return "", err
	}
	return message.Content, nil
}

func (r *answerEinoStreamReader) Close() error {
	if r.cancel != nil {
		defer r.cancel()
	}
	if r.stream != nil {
		r.stream.Close()
	}
	return nil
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
var _ answerapp.StreamReader = (*answerEinoStreamReader)(nil)
