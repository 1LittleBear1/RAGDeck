package application

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"interview-agents/internal/auth"
	d "interview-agents/internal/contexts/answer/domain"
	"log"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var ErrSessionNotFound = errors.New("会话不存在")
var ErrSessionIdentity = errors.New("需要登录")
var ErrSessionInput = errors.New("会话参数无效")

type SessionOwner struct{ TenantID, UserID uint64 }
type SessionPatch struct {
	Title           *string   `json:"title"`
	KBIDs           *[]uint64 `json:"kb_ids"`
	StrategyProfile *string   `json:"strategy_profile"`
}
type ChatSessionRepository interface {
	CreateSession(context.Context, d.ChatSession) error
	ListSessions(context.Context, SessionOwner, int, int) ([]d.ChatSession, int64, error)
	GetSessionWithMessages(context.Context, SessionOwner, string, int) (d.ChatSession, error)
	RenameSession(context.Context, SessionOwner, string, SessionPatch) error
	DeleteSession(context.Context, SessionOwner, string) error
	AppendTurnMessage(context.Context, SessionOwner, string, d.ChatMessage) error
}
type ChatSessionService struct{ repo ChatSessionRepository }

func NewChatSessionService(repo ChatSessionRepository) *ChatSessionService {
	return &ChatSessionService{repo}
}
func sessionOwner(ctx context.Context) (SessionOwner, error) {
	id, ok := auth.GetIdentityOk(ctx)
	if !ok || id.TenantID == 0 || id.UserID == 0 {
		return SessionOwner{}, ErrSessionIdentity
	}
	return SessionOwner{id.TenantID, uint64(id.UserID)}, nil
}
func (p *SessionPatch) normalize() error {
	if p.Title != nil {
		s := strings.TrimSpace(*p.Title)
		if s == "" || utf8.RuneCountInString(s) > 120 {
			return ErrSessionInput
		}
		p.Title = &s
	}
	if p.KBIDs != nil {
		if len(*p.KBIDs) > 10 {
			return ErrSessionInput
		}
		for _, id := range *p.KBIDs {
			if id == 0 {
				return ErrSessionInput
			}
		}
	}
	if p.StrategyProfile != nil {
		switch *p.StrategyProfile {
		case "standard", "strict", "deep", "strict_policy", "deep_study":
		default:
			return ErrSessionInput
		}
		s := d.NormalizeStrategyProfile(*p.StrategyProfile)
		p.StrategyProfile = &s
	}
	return nil
}
func (s *ChatSessionService) CreateSession(ctx context.Context, p SessionPatch) (d.ChatSession, error) {
	var v d.ChatSession
	o, err := sessionOwner(ctx)
	if err != nil {
		return v, err
	}
	if err = p.normalize(); err != nil {
		return v, err
	}
	now := time.Now().UTC()
	v = d.ChatSession{ID: uuid.NewString(), TenantID: o.TenantID, UserID: o.UserID, Title: "新对话", StrategyProfile: "standard", KBIDs: []uint64{}, CreatedAt: now, UpdatedAt: now}
	if p.Title != nil {
		v.Title = *p.Title
	}
	if p.KBIDs != nil {
		v.KBIDs = *p.KBIDs
	}
	if p.StrategyProfile != nil {
		v.StrategyProfile = *p.StrategyProfile
	}
	return v, s.repo.CreateSession(ctx, v)
}
func (s *ChatSessionService) ListSessions(ctx context.Context, page, size int) ([]d.ChatSession, int64, error) {
	o, err := sessionOwner(ctx)
	if err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if size <= 0 {
		size = 40
	}
	size = min(size, 100)
	if page > int(^uint(0)>>1)/size {
		return nil, 0, ErrSessionInput
	}
	return s.repo.ListSessions(ctx, o, page, size)
}
func (s *ChatSessionService) GetSessionWithMessages(ctx context.Context, id string) (d.ChatSession, error) {
	o, err := sessionOwner(ctx)
	if err != nil {
		return d.ChatSession{}, err
	}
	return s.repo.GetSessionWithMessages(ctx, o, id, 200)
}
func (s *ChatSessionService) RenameSession(ctx context.Context, id string, p SessionPatch) error {
	o, err := sessionOwner(ctx)
	if err != nil {
		return err
	}
	if err = p.normalize(); err != nil {
		return err
	}
	if p.Title == nil && p.KBIDs == nil && p.StrategyProfile == nil {
		return ErrSessionInput
	}
	return s.repo.RenameSession(ctx, o, id, p)
}
func (s *ChatSessionService) DeleteSession(ctx context.Context, id string) error {
	o, err := sessionOwner(ctx)
	if err != nil {
		return err
	}
	return s.repo.DeleteSession(ctx, o, id)
}

type ChatSessionStore interface {
	CheckOwner(context.Context, string) error
	Append(context.Context, string, d.ChatMessage) error
}

func (s *ChatSessionService) CheckOwner(ctx context.Context, id string) error {
	o, err := sessionOwner(ctx)
	if err != nil {
		return err
	}
	_, err = s.repo.GetSessionWithMessages(ctx, o, id, 0)
	return err
}
func (s *ChatSessionService) Append(ctx context.Context, id string, m d.ChatMessage) error {
	o, err := sessionOwner(ctx)
	if err != nil {
		return err
	}
	m.ID = uuid.NewString()
	m.CreatedAt = time.Now().UTC()
	return s.repo.AppendTurnMessage(ctx, o, id, m)
}
func (s *AnswerService) beginTurn(ctx context.Context, r Request) error {
	if err := s.sessions.CheckOwner(ctx, r.ConversationID); err != nil {
		if errors.Is(err, ErrSessionNotFound) || errors.Is(err, ErrSessionIdentity) {
			return NewAnswerError(ErrorCodeForbidden, "无法访问该会话", err)
		}
		return NewAnswerError(ErrorCodeServiceUnavailable, "会话归属校验失败", err)
	}
	err := s.sessions.Append(ctx, r.ConversationID, d.ChatMessage{Role: "user", Content: r.Query, Status: "grounded", RequestID: r.RequestID, StrategyProfile: r.Profile.Name, KBIDs: r.KBIDs})
	if errors.Is(err, ErrSessionNotFound) {
		return NewAnswerError(ErrorCodeForbidden, "无法访问该会话", err)
	}
	if err != nil {
		log.Printf("用户消息写入失败 request_id=%s err=%T", r.RequestID, err)
	}
	return nil
}
func (s *AnswerService) finishTurn(ctx context.Context, run *answerRun, content string, result error) {
	t := run.trajectory
	status := t.AnswerStatus
	if result != nil {
		status = "failed"
		if errors.Is(ctx.Err(), context.Canceled) || errors.Is(result, context.Canceled) {
			status = "stopped"
		}
	}
	refs := make([]d.CitationSnapshot, 0, min(20, len(run.citations)))
	for _, c := range run.citations[:min(20, len(run.citations))] {
		refs = append(refs, d.CitationSnapshot(c))
	}
	steps := make([]d.StepSnapshot, 0, len(run.steps))
	for i, v := range run.steps {
		steps = append(steps, d.StepSnapshot{ID: strconv.Itoa(i + 1), Title: PublicStep(v).Summary, Status: "completed", DurationMs: v.LatencyMs})
	}
	save, cancel := context.WithTimeout(context.WithoutCancel(ctx), 500*time.Millisecond)
	defer cancel()
	if err := s.sessions.Append(save, t.ConversationID, d.ChatMessage{Role: "assistant", Content: content, Status: status, RequestID: t.RequestID, StrategyProfile: t.StrategyProfile, Citations: d.BuildCitationSnapshots(refs, 20, s.previewRunes), Steps: steps}); err != nil {
		log.Printf("助手消息写入失败 request_id=%s err=%T", t.RequestID, err)
	}
}

// WithSessionStore 在组合根初始化时配置会话持久化。
func (s *AnswerService) WithSessionStore(store ChatSessionStore, previewRunes int) *AnswerService {
	s.sessions = store
	s.previewRunes = previewRunes
	return s
}
