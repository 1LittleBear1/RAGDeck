package application

import (
	"context"
	"errors"
	"fmt"
	authpkg "interview-agents/internal/auth"
	d "interview-agents/internal/contexts/answer/domain"
	retrievaldomain "interview-agents/internal/contexts/retrieval/domain"
	"io"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	maxConversationIDLength = 128
	maxQueryLength          = 4000
	maxKnowledgeBaseCount   = 10
)

// AnswerStatus 是回答正常结束时允许返回的状态。
type AnswerStatus string

const (
	AnswerStatusGrounded             AnswerStatus = "grounded"
	AnswerStatusInsufficientEvidence AnswerStatus = "insufficient_evidence"
)

// ErrorCode 是知识问答契约冻结的错误码。
type ErrorCode string

const (
	ErrorCodeInvalidRequest        ErrorCode = "invalid_request"
	ErrorCodeUnauthorized          ErrorCode = "unauthorized"
	ErrorCodeForbidden             ErrorCode = "forbidden"
	ErrorCodeKnowledgeBaseNotFound ErrorCode = "knowledge_base_not_found"
	ErrorCodeQuotaExceeded         ErrorCode = "quota_exceeded"
	ErrorCodeRateLimited           ErrorCode = "rate_limited"
	ErrorCodeTimeout               ErrorCode = "timeout"
	ErrorCodeGenerationFailed      ErrorCode = "generation_failed"
	ErrorCodeRetrievalFailed       ErrorCode = "retrieval_failed"
	ErrorCodeServiceUnavailable    ErrorCode = "service_unavailable"
)

// AnswerError 是 application 层对外返回的可分类错误。
type AnswerError struct {
	Code      ErrorCode
	Message   string
	RequestID string
	Cause     error
}

func (e *AnswerError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	return string(e.Code)
}

func (e *AnswerError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// NewAnswerError 创建可跨 application 与接口层传递的分类错误。
func NewAnswerError(code ErrorCode, message string, cause error) *AnswerError {
	return &AnswerError{Code: code, Message: message, Cause: cause}
}

// ErrorCodeOf 从错误链中读取冻结错误码。
func ErrorCodeOf(err error) ErrorCode {
	var answerErr *AnswerError
	if errors.As(err, &answerErr) {
		return answerErr.Code
	}
	return ""
}

// RequestIDOf 读取错误发生前已经建立的请求标识。
func RequestIDOf(err error) string {
	var answerErr *AnswerError
	if errors.As(err, &answerErr) {
		return answerErr.RequestID
	}
	return ""
}

// Request 是知识问答的输入和可选检索观察器。
type Request struct {
	StepObserver    func(retrievaldomain.AgenticStepTrace)
	RetrievalMode   string
	StrategyProfile string
	MetadataFilter  map[string]any
	Profile         retrievaldomain.StrategyProfileSpec
	CompiledFilter  retrievaldomain.CompiledMetadataFilter
	RequestID       string
	ConversationID  string
	Query           string
	KBIDs           []uint64
}

// Citation 是回答可以引用的最小真实证据。
type Citation struct {
	KBID         uint64
	DocumentID   uint64
	ChunkID      string
	ChunkIndex   int
	FileName     string
	Content      string
	PageNumber   *int
	SectionTitle string
	SourceURL    string
}

// Evidence 是检索层返回给回答编排的证据事实。
type Evidence struct {
	AgenticMetrics retrievaldomain.AgenticMetrics
	RequestID      string
	Citations      []Citation
	Insufficient   bool
}

// GenerationRequest 是生成器消费的显式输入，不隐藏证据来源。
type GenerationRequest struct {
	StrategyProfile    string
	KBContextSummaries []d.KBPrefixSummary
	ConversationID     string
	Query              string
	KBIDs              []uint64
	RequestID          string
	Citations          []Citation
}

// KBAuthorizer 在检索前按当前上下文身份重新校验知识库权限。
type KBAuthorizer interface {
	Authorize(ctx context.Context, kbIDs []uint64) error
}

// Retriever 获取生成回答所需的真实证据。
type Retriever interface {
	Retrieve(ctx context.Context, request Request) (Evidence, error)
}

// StreamReader 隔离 Eino 流类型，io.EOF 表示生成正常结束。
type StreamReader interface {
	Next() (string, error)
	Close() error
}

// Generator 创建回答正文增量流。
type Generator interface {
	Stream(ctx context.Context, request GenerationRequest) (StreamReader, error)
}

// IDGenerator 为一次回答生成稳定且唯一的标识。
type IDGenerator interface {
	NewID() string
}

type StartedEvent struct {
	RequestID      string
	MessageID      string
	ConversationID string
}

type DeltaEvent struct {
	RequestID string
	MessageID string
	Text      string
}

type CitationsEvent struct {
	RequestID string
	MessageID string
	Citations []Citation
}

type CompletedEvent struct {
	RequestID             string        `json:"request_id"`
	MessageID             string        `json:"message_id"`
	AnswerStatus          AnswerStatus  `json:"answer_status"`
	FinishReason          string        `json:"finish_reason,omitempty"`
	StopReason            string        `json:"stop_reason,omitempty"`
	RetrievalMs           int64         `json:"retrieval_ms,omitempty"`
	GenerationMs          int64         `json:"generation_ms,omitempty"`
	TotalMs               int64         `json:"total_ms,omitempty"`
	Usage                 *d.TokenUsage `json:"usage,omitempty"`
	StaticPrefixEstTokens int           `json:"static_prefix_est_tokens,omitempty"`
}

type ErrorEvent struct {
	RequestID string
	MessageID string
	ErrorCode ErrorCode
	Message   string
	Retryable bool
}

// Sink 接收严格有序的回答事件，由接口层负责转换成 SSE。
type Sink interface {
	Started(ctx context.Context, event StartedEvent) error
	Delta(ctx context.Context, event DeltaEvent) error
	Citations(ctx context.Context, event CitationsEvent) error
	Completed(ctx context.Context, event CompletedEvent) error
	Error(ctx context.Context, event ErrorEvent) error
}

type AnswerService struct {
	sessions     ChatSessionStore
	previewRunes int
	options      StreamOptions
	authorizer   KBAuthorizer
	retriever    Retriever
	generator    Generator
	idGenerator  IDGenerator
}

func NewAnswerService(
	authorizer KBAuthorizer,
	retriever Retriever,
	generator Generator,
	idGenerator IDGenerator,
	options ...StreamOptions,
) *AnswerService {
	var opt StreamOptions
	if len(options) > 0 {
		opt = options[0]
	}
	return &AnswerService{options: opt,
		authorizer:  authorizer,
		retriever:   retriever,
		generator:   generator,
		idGenerator: idGenerator,
	}
}

// Answer 按授权、检索、生成、终态的顺序执行一次回答。
func (s *AnswerService) Answer(ctx context.Context, request Request, sink Sink) (result error) {
	start := time.Now()
	if err := ctx.Err(); err != nil {
		return err
	}
	normalized, err := normalizeRequest(request)
	if err != nil {
		return err
	}
	if s == nil || s.authorizer == nil || s.retriever == nil || s.idGenerator == nil || sink == nil {
		return NewAnswerError(ErrorCodeServiceUnavailable, "知识问答服务依赖未就绪", nil)
	}

	var summaries []d.KBPrefixSummary
	if a, ok := s.authorizer.(interface {
		AuthorizeSummaries(context.Context, []uint64) ([]d.KBPrefixSummary, error)
	}); ok {
		summaries, err = a.AuthorizeSummaries(ctx, normalized.KBIDs)
	} else {
		err = s.authorizer.Authorize(ctx, normalized.KBIDs)
	}
	if err != nil {
		return classifyPreStreamError(err, ErrorCodeServiceUnavailable, "知识库授权失败")
	}

	requestID := strings.TrimSpace(s.idGenerator.NewID())
	if requestID == "" {
		return NewAnswerError(ErrorCodeServiceUnavailable, "无法生成唯一请求标识", nil)
	}
	normalized.RequestID = requestID
	mode, _, err := retrievaldomain.ResolveRetrievalMode(normalized.Profile, normalized.RetrievalMode)
	if err != nil {
		return err
	}
	run := answerRun{start: start, trajectory: d.AnswerTrajectory{
		RequestID: requestID, ConversationID: normalized.ConversationID,
		KBIDs: normalized.KBIDs, StrategyProfile: normalized.Profile.Name,
		RequestedMode: normalized.RetrievalMode, EffectiveMode: mode,
		QueryPreview: d.SanitizePreview(normalized.Query, 256), CreatedAt: start,
	}}
	if id, ok := authpkg.GetIdentityOk(ctx); ok {
		run.trajectory.TenantID = id.TenantID
		run.trajectory.UserID = uint64(id.UserID)
	}
	defer func() { run.persist(ctx, s.options, result) }()
	var transcript []byte
	persistTurn := s.sessions != nil && normalized.ConversationID != ""
	if persistTurn {
		if err := s.beginTurn(ctx, normalized); err != nil {
			return err
		}
		defer func() { s.finishTurn(ctx, &run, string(transcript), result) }()
	}
	var messageID string
	started := StartedEvent{RequestID: requestID, ConversationID: normalized.ConversationID}
	prepareMessage := func() error {
		messageID = strings.TrimSpace(s.idGenerator.NewID())
		if messageID == "" || requestID == messageID {
			return withRequestID(NewAnswerError(ErrorCodeServiceUnavailable, "无法生成唯一回答标识", nil), requestID)
		}
		run.trajectory.MessageID = messageID
		started.MessageID = messageID
		return nil
	}
	steps, early := sink.(StepSink)
	if err := ctx.Err(); err != nil {
		return err
	}
	if early {
		if err := prepareMessage(); err != nil {
			return err
		}
		if err := sink.Started(ctx, started); err != nil {
			return sinkError("发送 answer.started 失败", err)
		}
		if err := steps.Meta(ctx, MetaEvent{requestID, messageID, normalized.Profile.Name, mode}); err != nil {
			return sinkError("发送 meta 失败", err)
		}
	}
	fail := func(cause *AnswerError) error {
		cause = withRequestID(cause, requestID)
		if early && ctx.Err() == nil {
			return s.emitStreamError(ctx, sink, requestID, messageID, cause)
		}
		return cause
	}
	var observeErr error
	retrieveCtx, stopRetrieve := context.WithCancel(ctx)
	if early || persistTurn || (s.options.Enabled && s.options.Repository != nil) {
		normalized.StepObserver = func(step retrievaldomain.AgenticStepTrace) {
			if request.StepObserver != nil {
				request.StepObserver(step)
			}
			if observeErr == nil {
				observeErr = run.observe(ctx, steps, step)
				if observeErr != nil {
					stopRetrieve()
				}
			}
		}
	}
	retrieveStart := time.Now()
	evidence, err := s.retriever.Retrieve(retrieveCtx, normalized)
	stopRetrieve()
	run.trajectory.RetrievalMs = time.Since(retrieveStart).Milliseconds()
	if evidence.AgenticMetrics.EffectiveMode != "" {
		run.trajectory.EffectiveMode = evidence.AgenticMetrics.EffectiveMode
	}
	run.trajectory.StopReason = evidence.AgenticMetrics.StopReason
	if observeErr != nil {
		return sinkError("发送检索步骤失败", observeErr)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}

	if err != nil {
		return fail(classifyPreStreamError(err, ErrorCodeRetrievalFailed, "证据检索失败"))
	}
	if id := strings.TrimSpace(evidence.RequestID); id != "" && id != requestID {
		return fail(NewAnswerError(ErrorCodeServiceUnavailable, "检索请求标识与回答请求不一致", nil))
	}
	if !early {
		if err := prepareMessage(); err != nil {
			return err
		}
	}
	run.citations = evidence.Citations
	startLegacy := func() error {
		if early {
			return nil
		}
		return sink.Started(ctx, started)
	}
	if evidence.Insufficient {
		if err := startLegacy(); err != nil {
			return sinkError("发送 answer.started 失败", err)
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := sink.Completed(ctx, run.complete(AnswerStatusInsufficientEvidence)); err != nil {
			return sinkError("发送 answer.completed 失败", err)
		}
		return nil
	}

	if s.generator == nil {
		return fail(NewAnswerError(ErrorCodeServiceUnavailable, "回答生成器未就绪", nil))
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	generationCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	run.generation = time.Now()
	reader, err := s.generator.Stream(generationCtx, GenerationRequest{StrategyProfile: normalized.Profile.Name, KBContextSummaries: summaries,
		ConversationID: normalized.ConversationID,
		Query:          normalized.Query,
		KBIDs:          append([]uint64(nil), normalized.KBIDs...),
		RequestID:      requestID,
		Citations:      append([]Citation(nil), evidence.Citations...),
	})
	if err != nil {
		return fail(classifyPreStreamError(err, ErrorCodeGenerationFailed, "回答生成失败"))
	}
	if reader == nil {
		return fail(NewAnswerError(ErrorCodeGenerationFailed, "回答生成器返回了空流", nil))
	}

	run.usage, _ = reader.(UsageReader)
	if p, ok := reader.(interface{ StaticPrefixEstTokens() int }); ok {
		run.trajectory.StaticPrefixEstTokens = p.StaticPrefixEstTokens()
	}
	var readerCloseErr error
	closeReader := sync.OnceFunc(func() { cancel(); readerCloseErr = reader.Close() })
	closeStream := func() error { closeReader(); return readerCloseErr }
	closed := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(closed)
		closeReader()
	})
	defer func() {
		if !stop() {
			<-closed
		}
	}()
	if ctx.Err() != nil {
		return errors.Join(ctx.Err(), closeStream())
	}
	if err := startLegacy(); err != nil {
		if closeErr := closeStream(); closeErr != nil {
			return sinkError("发送 answer.started 且关闭生成流失败", errors.Join(err, closeErr))
		}
		return sinkError("发送 answer.started 失败", err)
	}

	for {
		if ctx.Err() != nil {
			return errors.Join(ctx.Err(), closeStream())
		}
		delta, nextErr := reader.Next()
		if ctx.Err() != nil {
			return errors.Join(ctx.Err(), closeStream())
		}
		if nextErr == nil {
			if delta == "" {
				continue
			}
			if persistTurn {
				transcript = append(transcript, delta...)
			}
			if err := sink.Delta(ctx, DeltaEvent{RequestID: requestID, MessageID: messageID, Text: delta}); err != nil {
				if closeErr := closeStream(); closeErr != nil {
					return sinkError("发送 answer.delta 且关闭生成流失败", errors.Join(err, closeErr))
				}
				return sinkError("发送 answer.delta 失败", err)
			}
			continue
		}

		if errors.Is(nextErr, io.EOF) {
			if closeErr := closeStream(); closeErr != nil {
				return s.emitStreamError(ctx, sink, requestID, messageID, closeErr)
			}
			break
		}

		if closeErr := closeStream(); closeErr != nil {
			nextErr = errors.Join(nextErr, closeErr)
		}
		return s.emitStreamError(ctx, sink, requestID, messageID, nextErr)
	}

	if err := ctx.Err(); err != nil {
		return err
	}
	if err := sink.Citations(ctx, CitationsEvent{
		RequestID: requestID,
		MessageID: messageID,
		Citations: append([]Citation(nil), evidence.Citations...),
	}); err != nil {
		return sinkError("发送 answer.citations 失败", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := sink.Completed(ctx, run.complete(AnswerStatusGrounded)); err != nil {
		return sinkError("发送 answer.completed 失败", err)
	}
	return nil
}

func (s *AnswerService) emitStreamError(
	ctx context.Context,
	sink Sink,
	requestID string,
	messageID string,
	cause error,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	classified := classifyStreamError(cause)
	if err := sink.Error(ctx, ErrorEvent{
		RequestID: requestID,
		MessageID: messageID,
		ErrorCode: classified.Code,
		Message:   classified.Message,
		Retryable: isRetryableErrorCode(classified.Code),
	}); err != nil {
		return sinkError("发送 answer.error 失败", errors.Join(classified, err))
	}
	return classified
}

func normalizeRequest(request Request) (Request, error) {
	request.ConversationID = strings.TrimSpace(request.ConversationID)
	request.Query = strings.TrimSpace(request.Query)
	if utf8.RuneCountInString(request.ConversationID) > maxConversationIDLength {
		return Request{}, NewAnswerError(ErrorCodeInvalidRequest, "conversation_id 长度不能超过 128 个字符", nil)
	}
	if request.Query == "" {
		return Request{}, NewAnswerError(ErrorCodeInvalidRequest, "query 不能为空", nil)
	}
	if utf8.RuneCountInString(request.Query) > maxQueryLength {
		return Request{}, NewAnswerError(ErrorCodeInvalidRequest, "query 长度不能超过 4000 个字符", nil)
	}
	if len(request.KBIDs) == 0 {
		return Request{}, NewAnswerError(ErrorCodeInvalidRequest, "kb_ids 至少包含一个知识库", nil)
	}

	seen := make(map[uint64]struct{}, len(request.KBIDs))
	kbIDs := make([]uint64, 0, len(request.KBIDs))
	for _, kbID := range request.KBIDs {
		if kbID == 0 {
			return Request{}, NewAnswerError(ErrorCodeInvalidRequest, "kb_ids 必须为正整数", nil)
		}
		if _, exists := seen[kbID]; exists {
			continue
		}
		seen[kbID] = struct{}{}
		kbIDs = append(kbIDs, kbID)
	}
	if len(kbIDs) > maxKnowledgeBaseCount {
		return Request{}, NewAnswerError(ErrorCodeInvalidRequest, "kb_ids 去重后不能超过 10 个知识库", nil)
	}
	profile, filter, err := retrievaldomain.ResolveSearchPolicy(request.StrategyProfile, request.MetadataFilter)
	if err != nil {
		return Request{}, NewAnswerError(ErrorCodeInvalidRequest, err.Error(), err)
	}
	if _, _, err := retrievaldomain.ResolveRetrievalMode(profile, request.RetrievalMode); err != nil {
		return Request{}, NewAnswerError(ErrorCodeInvalidRequest, err.Error(), err)
	}
	request.Profile, request.CompiledFilter = profile, filter
	request.KBIDs = kbIDs
	return request, nil
}

func classifyPreStreamError(err error, fallback ErrorCode, message string) *AnswerError {
	var answerErr *AnswerError
	if errors.As(err, &answerErr) {
		return answerErr
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return NewAnswerError(ErrorCodeTimeout, "请求处理超时", err)
	}
	return NewAnswerError(fallback, message, err)
}

func classifyStreamError(err error) *AnswerError {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return NewAnswerError(ErrorCodeTimeout, "回答生成超时", err)
	}
	var answerErr *AnswerError
	if errors.As(err, &answerErr) {
		return answerErr
	}
	return NewAnswerError(ErrorCodeGenerationFailed, "回答生成失败", err)
}

func sinkError(message string, err error) *AnswerError {
	return NewAnswerError(ErrorCodeServiceUnavailable, fmt.Sprintf("%s: %v", message, err), err)
}

func isRetryableErrorCode(code ErrorCode) bool {
	switch code {
	case ErrorCodeRateLimited, ErrorCodeTimeout, ErrorCodeServiceUnavailable:
		return true
	default:
		return false
	}
}

func withRequestID(answerErr *AnswerError, requestID string) *AnswerError {
	if answerErr == nil || strings.TrimSpace(requestID) == "" || answerErr.RequestID != "" {
		return answerErr
	}
	copy := *answerErr
	copy.RequestID = requestID
	return &copy
}
