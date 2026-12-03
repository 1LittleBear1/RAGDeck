package kb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	retrievaldomain "interview-agents/internal/contexts/retrieval/domain"
	"log"
	"strings"
	"sync"
	"time"

	"interview-agents/api/response"
	authpkg "interview-agents/internal/auth"
	answerapp "interview-agents/internal/contexts/answer/application"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/sse"
)

const (
	answerOverallTimeout = 120 * time.Second
)

type answerRequest struct {
	RetrievalMode   string                              `json:"retrieval_mode"`
	StrategyProfile string                              `json:"strategy_profile"`
	MetadataFilter  retrievaldomain.MetadataFilterInput `json:"metadata_filter"`
	ConversationID  string                              `json:"conversation_id"`
	Query           string                              `json:"query"`
	KBIDs           []uint64                            `json:"kb_ids"`
}

type answerUseCase interface {
	Answer(context.Context, answerapp.Request, answerapp.Sink) error
}

var (
	answerUseCaseInstance   answerUseCase
	answerAllowDevBypass    bool
	answerHeartbeatInterval time.Duration
)

// InitAnswerHandler 注入知识问答应用服务和入口身份策略。
// 生产适配器由 cmd/rag-server 负责组装，Handler 不读取全局配置。
func InitAnswerHandler(useCase answerUseCase, allowDevBypass bool, heartbeat ...time.Duration) {
	answerUseCaseInstance = useCase
	answerAllowDevBypass = allowDevBypass
	answerHeartbeatInterval = 0
	if len(heartbeat) > 0 {
		answerHeartbeatInterval = heartbeat[0]
	}
}

// AnswerStream 处理知识问答并按冻结契约输出 SSE。
func AnswerStream(ctx context.Context, c *app.RequestContext) {
	identity := authpkg.GetIdentity(ctx)
	if !isAnswerIdentityAllowed(identity) {
		writeAnswerHTTPError(ctx, c, answerapp.NewAnswerError(
			answerapp.ErrorCodeUnauthorized,
			"需要有效的 JWT access token",
			nil,
		))
		return
	}

	var req answerRequest
	if err := c.BindAndValidate(&req); err != nil {
		writeAnswerHTTPError(ctx, c, answerapp.NewAnswerError(
			answerapp.ErrorCodeInvalidRequest,
			"请求 JSON 无效",
			err,
		))
		return
	}

	if _, _, err := retrievaldomain.ResolveRetrievalMode(retrievaldomain.StrategyProfileSpec{}, req.RetrievalMode); err != nil {
		writeAnswerHTTPError(ctx, c, answerapp.NewAnswerError(answerapp.ErrorCodeInvalidRequest, err.Error(), err))
		return
	}
	useCase := answerUseCaseInstance
	if useCase == nil {
		writeAnswerHTTPError(ctx, c, answerapp.NewAnswerError(
			answerapp.ErrorCodeServiceUnavailable,
			"知识问答服务尚未初始化",
			nil,
		))
		return
	}

	// 管理端历史会话使用短名，应用层和前缀装配统一使用规范策略名。
	switch req.StrategyProfile {
	case "deep":
		req.StrategyProfile = retrievaldomain.StrategyProfileDeepStudy
	case "strict":
		req.StrategyProfile = retrievaldomain.StrategyProfileStrictPolicy
	}
	answerCtx, cancel := context.WithTimeout(ctx, answerOverallTimeout)
	defer cancel()

	sink := newAnswerSSESink(c)
	sink.cancel = cancel
	sink.interval = answerHeartbeatInterval
	err := useCase.Answer(answerCtx, answerapp.Request{
		ConversationID: req.ConversationID,
		RetrievalMode:  req.RetrievalMode, StrategyProfile: req.StrategyProfile, MetadataFilter: req.MetadataFilter,
		Query: req.Query,
		KBIDs: req.KBIDs,
	}, sink)
	if !sink.HasStarted() && errors.Is(answerCtx.Err(), context.Canceled) {
		return
	}
	if !sink.HasStarted() {
		if err == nil {
			err = answerapp.NewAnswerError(answerapp.ErrorCodeServiceUnavailable, "知识问答未建立事件流", nil)
		}
		writeAnswerHTTPError(ctx, c, err)
		return
	}

	if err != nil {
		log.Printf("[Answer] stream ended with error code=%s err=%v", answerapp.ErrorCodeOf(err), err)
	}
	if closeErr := sink.Close(); closeErr != nil {
		log.Printf("[Answer] failed to close SSE stream: %v", closeErr)
	}
}

func isAnswerIdentityAllowed(identity *authpkg.Identity) bool {
	if identity == nil || identity.UserID == 0 {
		return false
	}
	if identity.AuthType == authpkg.AuthTypeJWT {
		return true
	}
	return answerAllowDevBypass && identity.AuthType == authpkg.AuthTypeDevAdminBypass
}

type answerSSESink struct {
	mu            sync.Mutex
	seq           int64
	interval      time.Duration
	stopHeartbeat context.CancelFunc
	heartbeatDone chan struct{}
	cancel        context.CancelFunc
	context       *app.RequestContext
	writer        *sse.Writer
	started       bool
	closed        bool
}

func newAnswerSSESink(c *app.RequestContext) *answerSSESink {
	return &answerSSESink{context: c}
}

func (s *answerSSESink) HasStarted() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.started
}

func (s *answerSSESink) Started(ctx context.Context, event answerapp.StartedEvent) error {
	payload := map[string]any{
		"request_id": event.RequestID,
		"message_id": event.MessageID,
	}
	if event.ConversationID != "" {
		payload["conversation_id"] = event.ConversationID
	}
	if err := s.writeEvent("answer.started", event.MessageID, payload); err != nil {
		return err
	}
	s.startHeartbeat(ctx)
	return nil
}

func (s *answerSSESink) Delta(_ context.Context, event answerapp.DeltaEvent) error {
	return s.writeEvent("answer.delta", event.MessageID, map[string]any{
		"request_id": event.RequestID,
		"message_id": event.MessageID,
		"text":       event.Text,
	})
}

func (s *answerSSESink) Citations(_ context.Context, event answerapp.CitationsEvent) error {
	return s.writeEvent("answer.citations", event.MessageID, map[string]any{
		"request_id": event.RequestID,
		"message_id": event.MessageID,
		"citations":  toAnswerCitationPayloads(event.Citations),
	})
}

func (s *answerSSESink) Completed(_ context.Context, event answerapp.CompletedEvent) error {
	return s.writeEvent("answer.completed", event.MessageID, event)
}

func (s *answerSSESink) Error(_ context.Context, event answerapp.ErrorEvent) error {
	return s.writeEvent("answer.error", event.MessageID, map[string]any{
		"request_id": event.RequestID,
		"message_id": event.MessageID,
		"error_code": event.ErrorCode,
		"message":    event.Message,
		"retryable":  event.Retryable,
	})
}

func (s *answerSSESink) Meta(ctx context.Context, e answerapp.MetaEvent) error {
	return s.writeEvent("meta", e.MessageID, map[string]any{"request_id": e.RequestID, "message_id": e.MessageID, "strategy_profile": e.StrategyProfile, "retrieval_mode": e.RetrievalMode})
}
func (s *answerSSESink) publicEvent(name string, e answerapp.StepEvent) error {
	v := answerapp.PublicStep(e.TrajectoryStep)
	return s.writeEvent(name, e.MessageID, map[string]any{"request_id": e.RequestID, "message_id": e.MessageID, "phase": v.Phase, "action": v.Action, "summary": v.Summary, "added_candidates": v.Added, "latency_ms": v.LatencyMs})
}
func (s *answerSSESink) Step(ctx context.Context, e answerapp.StepEvent) error {
	return s.publicEvent("step", e)
}
func (s *answerSSESink) ToolStart(ctx context.Context, e answerapp.ToolStartEvent) error {
	return s.publicEvent("tool_start", e)
}
func (s *answerSSESink) ToolResult(ctx context.Context, e answerapp.ToolResultEvent) error {
	return s.publicEvent("tool_result", e)
}

func (s *answerSSESink) startHeartbeat(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.interval <= 0 || s.writer == nil || s.stopHeartbeat != nil {
		return
	}
	heartbeatCtx, stop := context.WithCancel(ctx)
	s.stopHeartbeat = stop
	done := make(chan struct{})
	s.heartbeatDone = done
	go func() {
		defer close(done)
		ticker := time.NewTicker(s.interval)
		defer ticker.Stop()
		for {
			select {
			case <-heartbeatCtx.Done():
				return
			case <-ticker.C:
				s.mu.Lock()
				if heartbeatCtx.Err() != nil {
					s.mu.Unlock()
					return
				}
				w := s.context.Response.GetHijackWriter()
				_, err := w.Write([]byte(": ping\n\n"))
				if err == nil {
					err = w.Flush()
				}
				s.mu.Unlock()
				if err != nil {
					if s.cancel != nil {
						s.cancel()
					}
					return
				}
			}
		}
	}()
}

func (s *answerSSESink) writeEvent(eventType string, eventID string, payload any) (err error) {
	defer func() {
		if err != nil && s.cancel != nil {
			s.cancel()
		}
	}()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("事件流已关闭")
	}
	s.seq++
	switch v := payload.(type) {
	case map[string]any:
		v["seq"] = s.seq
	case answerapp.CompletedEvent:
		payload = struct {
			answerapp.CompletedEvent
			Seq int64 `json:"seq"`
		}{v, s.seq}
	default:
		return errors.New("未知事件格式")
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if !s.started {
		s.context.Response.Header.Set("Connection", "keep-alive")
		s.context.Response.Header.Set("X-Accel-Buffering", "no")
		s.context.Response.Header.Set("Cache-Control", "no-cache")
		s.context.Response.Header.SetContentType("text/event-stream; charset=utf-8")
		s.started = true
	}
	// Hertz 的 ut.PerformRequest 没有网络 writer；测试路径直接追加标准 SSE 帧。
	if s.context.GetWriter() == nil {
		if _, err := fmt.Fprintf(s.context, "id: %s\nevent: %s\ndata: %s\n\n", eventID, eventType, data); err != nil {
			return err
		}
	} else {
		if s.writer == nil {
			s.writer = sse.NewWriter(s.context)
		}
		if err := s.writer.WriteEvent(eventID, eventType, data); err != nil {
			return err
		}
	}
	if (eventType == "answer.completed" || eventType == "answer.error") && s.stopHeartbeat != nil {
		s.stopHeartbeat()
	}
	return nil
}

func (s *answerSSESink) Close() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	s.closed = true
	stop, done := s.stopHeartbeat, s.heartbeatDone
	s.mu.Unlock()
	if stop != nil {
		stop()
		<-done
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.writer == nil {
		return nil
	}
	return s.writer.Close()
}

type answerCitationPayload struct {
	KBID         uint64 `json:"kb_id"`
	DocumentID   uint64 `json:"document_id"`
	ChunkID      string `json:"chunk_id"`
	ChunkIndex   int    `json:"chunk_index"`
	FileName     string `json:"file_name"`
	Content      string `json:"content"`
	PageNumber   *int   `json:"page_number,omitempty"`
	SectionTitle string `json:"section_title,omitempty"`
	SourceURL    string `json:"source_url,omitempty"`
}

func toAnswerCitationPayloads(citations []answerapp.Citation) []answerCitationPayload {
	payloads := make([]answerCitationPayload, 0, len(citations))
	for _, citation := range citations {
		payloads = append(payloads, answerCitationPayload{
			KBID:         citation.KBID,
			DocumentID:   citation.DocumentID,
			ChunkID:      citation.ChunkID,
			ChunkIndex:   citation.ChunkIndex,
			FileName:     citation.FileName,
			Content:      citation.Content,
			PageNumber:   citation.PageNumber,
			SectionTitle: citation.SectionTitle,
			SourceURL:    citation.SourceURL,
		})
	}
	return payloads
}

func writeAnswerHTTPError(ctx context.Context, c *app.RequestContext, err error) {
	code := answerapp.ErrorCodeOf(err)
	if code == "" {
		code = answerapp.ErrorCodeServiceUnavailable
	}
	status := answerHTTPStatus(code)
	message := "知识问答服务暂不可用"
	var answerErr *answerapp.AnswerError
	if errors.As(err, &answerErr) && strings.TrimSpace(answerErr.Message) != "" {
		message = answerErr.Message
	}
	data := map[string]any{"error_code": code}
	if requestID := answerapp.RequestIDOf(err); requestID != "" {
		data["request_id"] = requestID
	}
	response.ErrorWithData(ctx, c, status, message, data)
}

func answerHTTPStatus(code answerapp.ErrorCode) int {
	switch code {
	case answerapp.ErrorCodeInvalidRequest:
		return 400
	case answerapp.ErrorCodeUnauthorized:
		return 401
	case answerapp.ErrorCodeForbidden:
		return 403
	case answerapp.ErrorCodeKnowledgeBaseNotFound:
		return 404
	case answerapp.ErrorCodeQuotaExceeded, answerapp.ErrorCodeRateLimited:
		return 429
	case answerapp.ErrorCodeTimeout:
		return 504
	case answerapp.ErrorCodeRetrievalFailed, answerapp.ErrorCodeGenerationFailed:
		return 502
	default:
		return 503
	}
}

var _ answerapp.Sink = (*answerSSESink)(nil)
