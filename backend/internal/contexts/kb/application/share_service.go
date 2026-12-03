package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"golang.org/x/crypto/bcrypt"
	"interview-agents/internal/auth"
	"interview-agents/internal/config"
	d "interview-agents/internal/contexts/kb/domain"
	"log"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrShareInput    = errors.New("分享参数无效")
	ErrShareGone     = errors.New("分享链接已过期或已被撤销")
	ErrSharePassword = errors.New("访问密码错误，请重新输入")
	ErrShareLocked   = errors.New("密码输错次数过多，请稍后再试")
	ErrShareRate     = errors.New("操作过于频繁")
	ErrShareLimit    = errors.New("今日提问次数已达上限")
)

type ShareRepository interface {
	WritableKB(context.Context, uint64, uint64) error
	ActiveKB(context.Context, uint64, uint64) (*d.KnowledgeBase, error)
	Create(context.Context, *d.KBShare) error
	List(context.Context, uint64, uint64) ([]d.KBShare, error)
	Revoke(context.Context, uint64, uint64, uint64, time.Time) error
	Find(context.Context, string) (d.KBShare, error)
	Touch(context.Context, string, time.Time) error
}
type ShareRateLimiter interface {
	AllowAsk(context.Context, string, string, int, int) (bool, string, error)
	CheckPasswordLock(context.Context, string, string) (bool, int, error)
	RecordPasswordFailure(context.Context, string, string, int, time.Duration) error
	ResetPasswordFailure(context.Context, string, string) error
}
type PublicShareAskInput struct{ Token, ClientIP, Query, Password string }
type PublicAnswerRequest struct {
	KBID                                  uint64
	Query, StrategyProfile, RetrievalMode string
}
type PublicCitation struct {
	KBID         uint64 `json:"kb_id"`
	DocumentID   uint64 `json:"document_id"`
	ChunkID      string `json:"chunk_id"`
	ChunkIndex   int    `json:"chunk_index"`
	FileName     string `json:"file_name"`
	Content      string `json:"content"`
	PageNumber   *int   `json:"page_number,omitempty"`
	SectionTitle string `json:"section_title,omitempty"`
}
type PublicShareAnswer struct {
	Answer       string           `json:"answer"`
	AnswerStatus string           `json:"answer_status"`
	Citations    []PublicCitation `json:"citations"`
}
type ShareAnswerer interface {
	AnswerShared(context.Context, PublicAnswerRequest) (PublicShareAnswer, error)
}
type KBShareService struct {
	repo    ShareRepository
	limiter ShareRateLimiter
	answer  ShareAnswerer
	cfg     config.ShareConfig
}

func NewKBShareService(repo ShareRepository, l ShareRateLimiter, a ShareAnswerer, c config.ShareConfig) *KBShareService {
	return &KBShareService{repo, l, a, c}
}

type CreateShareInput struct {
	KBID          uint64 `json:"-"`
	Password      string `json:"password"`
	DailyLimit    *int   `json:"daily_limit"`
	ExpiresInDays int    `json:"expires_in_days"`
}

func (s *KBShareService) manage(ctx context.Context, kb uint64) (*auth.Identity, error) {
	id, ok := auth.GetIdentityOk(ctx)
	if !ok || id.TenantID == 0 || id.UserID == 0 || !auth.HasPermission(id.Role, auth.PermKBWrite) || (id.AuthType != auth.AuthTypeJWT && id.AuthType != auth.AuthTypeDevAdminBypass) {
		return nil, d.ErrShareNotFound
	}
	err := s.repo.WritableKB(ctx, id.TenantID, kb)
	if err != nil {
		return nil, err
	}
	return id, nil
}
func shareHash(token string) string {
	v := sha256.Sum256([]byte(token))
	return hex.EncodeToString(v[:])
}
func (s *KBShareService) CreateShare(ctx context.Context, p CreateShareInput) (d.KBShare, error) {
	var v d.KBShare
	id, err := s.manage(ctx, p.KBID)
	if err != nil {
		return v, err
	}
	if len(p.Password) > 72 || p.ExpiresInDays < 0 || p.ExpiresInDays > 36500 || (p.DailyLimit != nil && *p.DailyLimit < 0) {
		return v, ErrShareInput
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return v, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	limit := s.cfg.DefaultDailyLimit
	if p.DailyLimit != nil {
		limit = *p.DailyLimit
	}
	v = d.KBShare{Token: token, TokenHash: shareHash(token), KBID: p.KBID, TenantID: id.TenantID, CreatedBy: uint64(id.UserID), DailyLimit: d.EffectiveDailyLimit(limit, s.cfg.DefaultDailyLimit, s.cfg.MaxDailyLimit), Status: d.ShareActive}
	if p.Password != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(p.Password), bcrypt.DefaultCost)
		if err != nil {
			return v, err
		}
		v.PasswordHash = string(hash)
		v.HasPassword = true
	}
	if p.ExpiresInDays > 0 {
		expiry := time.Now().UTC().AddDate(0, 0, p.ExpiresInDays)
		v.ExpiresAt = &expiry
	}
	err = s.repo.Create(ctx, &v)
	v.PasswordHash = ""
	v.TokenHash = ""
	return v, err
}
func (s *KBShareService) ListShares(ctx context.Context, kb uint64) ([]d.KBShare, error) {
	id, err := s.manage(ctx, kb)
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.List(ctx, id.TenantID, kb)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	for i := range rows {
		v := &rows[i]
		v.Status = v.EffectiveStatus(now)
		v.HasPassword = v.PasswordHash != ""
		v.PasswordHash = ""
		v.TokenHash = ""
	}
	return rows, nil
}
func (s *KBShareService) RevokeShare(ctx context.Context, kb, share uint64) error {
	id, err := s.manage(ctx, kb)
	if err != nil {
		return err
	}
	return s.repo.Revoke(ctx, id.TenantID, kb, share, time.Now().UTC())
}
func (s *KBShareService) resolve(ctx context.Context, token string) (d.KBShare, *d.KnowledgeBase, error) {
	var v d.KBShare
	if token == "" || len(token) > 128 {
		return v, nil, d.ErrShareNotFound
	}
	v, err := s.repo.Find(ctx, shareHash(token))
	if err != nil {
		return v, nil, err
	}
	if v.EffectiveStatus(time.Now()) != d.ShareActive {
		return v, nil, ErrShareGone
	}
	kb, err := s.repo.ActiveKB(ctx, v.TenantID, v.KBID)
	if err != nil {
		return v, nil, err
	}
	if kb == nil || kb.ID != v.KBID || kb.TenantID != v.TenantID || kb.Status != d.KnowledgeBaseStatusActive {
		return v, nil, d.ErrShareNotFound
	}
	v.DailyLimit = d.EffectiveDailyLimit(v.DailyLimit, s.cfg.DefaultDailyLimit, s.cfg.MaxDailyLimit)
	return v, kb, nil
}
func (s *KBShareService) GetPublicMeta(ctx context.Context, token string) (d.PublicShareMeta, error) {
	v, k, err := s.resolve(ctx, token)
	if err != nil {
		return d.PublicShareMeta{}, err
	}
	return d.PublicShareMeta{Token: token, KBName: k.Name, KBDescription: k.Description, RequiresPassword: v.PasswordHash != "", DailyLimit: v.DailyLimit, ExpiresAt: v.ExpiresAt}, nil
}
func (s *KBShareService) checkPassword(ctx context.Context, v d.KBShare, p PublicShareAskInput) error {
	if v.PasswordHash == "" {
		return nil
	}
	locked, _, err := s.limiter.CheckPasswordLock(ctx, v.TokenHash, p.ClientIP)
	if err != nil {
		return err
	}
	if locked {
		return ErrShareLocked
	}
	if err := bcrypt.CompareHashAndPassword([]byte(v.PasswordHash), []byte(p.Password)); err != nil {
		if err := s.limiter.RecordPasswordFailure(ctx, v.TokenHash, p.ClientIP, s.cfg.PasswordMaxFailures, time.Duration(s.cfg.PasswordLockMinutes)*time.Minute); err != nil {
			return err
		}
		return ErrSharePassword
	}
	return s.limiter.ResetPasswordFailure(ctx, v.TokenHash, p.ClientIP)
}
func (s *KBShareService) AnswerPublicQuestion(ctx context.Context, p PublicShareAskInput) (PublicShareAnswer, error) {
	var out PublicShareAnswer
	p.Query = strings.TrimSpace(p.Query)
	if p.Query == "" || utf8.RuneCountInString(p.Query) > 1000 || p.ClientIP == "" {
		return out, ErrShareInput
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(s.cfg.AnswerTimeoutMS)*time.Millisecond)
	defer cancel()
	v, _, err := s.resolve(ctx, p.Token)
	if err != nil {
		return out, err
	}
	if s.limiter == nil || s.answer == nil {
		return out, errors.New("分享问答服务未就绪")
	}
	if err := s.checkPassword(ctx, v, p); err != nil {
		return out, err
	}
	allowed, reason, err := s.limiter.AllowAsk(ctx, v.TokenHash, p.ClientIP, v.DailyLimit, s.cfg.IPPerMinuteLimit)
	if err != nil {
		return out, err
	}
	if !allowed {
		if reason == "share_daily_limit_exceeded" {
			return out, ErrShareLimit
		}
		return out, ErrShareRate
	}
	id := auth.Identity{AuthType: auth.AuthTypeInternalAgent, TenantID: v.TenantID, UserID: uint(v.CreatedBy), KBIDs: []uint64{v.KBID}, Permissions: []string{"retrieve"}}
	out, err = s.answer.AnswerShared(auth.WithIdentity(ctx, &id), PublicAnswerRequest{KBID: v.KBID, Query: p.Query, StrategyProfile: "standard", RetrievalMode: "fast"})
	if err != nil {
		return PublicShareAnswer{}, err
	}
	touch, stop := context.WithTimeout(ctx, 200*time.Millisecond)
	defer stop()
	if err := s.repo.Touch(touch, v.TokenHash, time.Now().UTC()); err != nil {
		log.Printf("分享访问时间更新失败 id=%d err=%T", v.ID, err)
	}
	return out, nil
}
