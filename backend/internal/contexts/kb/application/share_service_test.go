package application_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"interview-agents/internal/auth"
	"interview-agents/internal/config"
	a "interview-agents/internal/contexts/kb/application"
	d "interview-agents/internal/contexts/kb/domain"
	i "interview-agents/internal/contexts/kb/infrastructure"
	"strings"
	"testing"
	"time"
)

func (r *shareRecords) WritableKB(ctx context.Context, t, k uint64) error {
	_, err := r.ActiveKB(ctx, t, k)
	return err
}

type shareRecords struct {
	v       d.KBShare
	missing bool
}

func (r *shareRecords) ActiveKB(ctx context.Context, t, k uint64) (*d.KnowledgeBase, error) {
	if t != 3 || k != 7 || r.missing {
		return nil, d.ErrShareNotFound
	}
	return &d.KnowledgeBase{ID: 7, TenantID: 3, Name: "手册", Status: d.KnowledgeBaseStatusActive}, nil
}
func (r *shareRecords) Create(ctx context.Context, v *d.KBShare) error { r.v = *v; return nil }
func (r *shareRecords) List(context.Context, uint64, uint64) ([]d.KBShare, error) {
	return []d.KBShare{r.v}, nil
}
func (r *shareRecords) Revoke(context.Context, uint64, uint64, uint64, time.Time) error {
	r.v.Status = d.ShareRevoked
	return nil
}
func (r *shareRecords) Find(ctx context.Context, hash string) (d.KBShare, error) {
	if hash != r.v.TokenHash {
		return d.KBShare{}, d.ErrShareNotFound
	}
	return r.v, nil
}
func (r *shareRecords) Touch(context.Context, string, time.Time) error {
	return errors.New("存储错误")
}

type scopedAnswer struct {
	t     *testing.T
	calls int
}

func (s *scopedAnswer) AnswerShared(ctx context.Context, r a.PublicAnswerRequest) (a.PublicShareAnswer, error) {
	id, ok := auth.GetIdentityOk(ctx)
	dl, timeout := ctx.Deadline()
	if !ok || id.TenantID != 3 || id.UserID != 4 || id.AuthType != auth.AuthTypeInternalAgent || len(id.KBIDs) != 1 || id.KBIDs[0] != 7 || r.KBID != 7 || r.StrategyProfile != "standard" || r.RetrievalMode != "fast" || !timeout || time.Until(dl) > 30*time.Second {
		s.t.Fatal(id, r, dl)
	}
	s.calls++
	return a.PublicShareAnswer{Answer: "答"}, nil
}
func TestShareManagementAndPublicGates(t *testing.T) {
	repo := &shareRecords{}
	cfg := config.DefaultShareConfig()
	cfg.PasswordMaxFailures = 2
	cfg.IPPerMinuteLimit = 1
	answer := &scopedAnswer{t: t}
	s := a.NewKBShareService(repo, i.NewShareLimiter(nil), answer, cfg)
	principal := func(tenant uint64, role string) context.Context {
		return auth.WithIdentity(context.Background(), &auth.Identity{AuthType: auth.AuthTypeJWT, TenantID: tenant, UserID: 4, Role: role})
	}
	ctx := principal(3, "admin")
	limit := 0
	input := a.CreateShareInput{KBID: 7, Password: "口令", DailyLimit: &limit}
	for _, other := range []context.Context{principal(2, "admin"), principal(3, "viewer")} {
		if _, err := s.CreateShare(other, input); !errors.Is(err, d.ErrShareNotFound) {
			t.Fatal(err)
		}
		if _, err := s.ListShares(other, 7); !errors.Is(err, d.ErrShareNotFound) {
			t.Fatal(err)
		}
		if err := s.RevokeShare(other, 7, 1); !errors.Is(err, d.ErrShareNotFound) {
			t.Fatal(err)
		}
	}
	first, err := s.CreateShare(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	v, err := s.CreateShare(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.RawURLEncoding.DecodeString(v.Token)
	if err != nil || len(raw) != 32 || v.Token == first.Token || v.DailyLimit != 500 || !v.HasPassword || repo.v.PasswordHash == input.Password || len(repo.v.TokenHash) != 64 {
		t.Fatal(v, err)
	}
	meta, err := s.GetPublicMeta(ctx, v.Token)
	if err != nil || !meta.RequiresPassword || meta.KBName != "手册" {
		t.Fatal(meta, err)
	}
	b, err := json.Marshal(meta)
	if err != nil || strings.Contains(string(b), "hash") || strings.Contains(string(b), "tenant") {
		t.Fatal(string(b), err)
	}
	ask := func(ip, pwd string, want error) {
		_, err := s.AnswerPublicQuestion(principal(99, "owner"), a.PublicShareAskInput{Token: v.Token, ClientIP: ip, Query: "问题", Password: pwd})
		if !errors.Is(err, want) {
			t.Fatalf("应为 %v，得到 %v", want, err)
		}
	}
	ask("一", "错", a.ErrSharePassword)
	ask("一", "口令", nil)
	ask("一", "错", a.ErrSharePassword)
	ask("一", "错", a.ErrSharePassword)
	ask("一", "口令", a.ErrShareLocked)
	ask("二", "口令", nil)
	ask("二", "口令", a.ErrShareRate)
	if _, err := s.GetPublicMeta(ctx, "未知"); !errors.Is(err, d.ErrShareNotFound) {
		t.Fatal(err)
	}
	repo.missing = true
	ask("三", "口令", d.ErrShareNotFound)
	repo.missing = false
	past := time.Now().Add(-time.Hour)
	repo.v.ExpiresAt = &past
	ask("三", "口令", a.ErrShareGone)
	repo.v.ExpiresAt = nil
	if err := s.RevokeShare(ctx, 7, 1); err != nil {
		t.Fatal(err)
	}
	ask("三", "口令", a.ErrShareGone)
	if answer.calls != 2 {
		t.Fatal(answer.calls)
	}
}
