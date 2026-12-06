package kb

import (
	"context"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"golang.org/x/crypto/bcrypt"
	"interview-agents/internal/auth"
	"interview-agents/internal/config"
	a "interview-agents/internal/contexts/kb/application"
	d "interview-agents/internal/contexts/kb/domain"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestVisitorIPTrustBoundary(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}
	for _, tc := range []struct{ peer, forwarded, want string }{
		{"198.51.100.3:8", "1.1.1.1", "198.51.100.3"}, {"192.0.2.2:8", "1.1.1.1,198.51.100.3,192.0.2.1", "198.51.100.3"}, {"192.0.2.2:8", "invalid", "192.0.2.2"},
	} {
		got, err := visitorIP(tc.peer, tc.forwarded, trusted)
		if err != nil || got != tc.want {
			t.Fatal(got, err)
		}
	}
}

type visitorRepo struct {
	a.ShareRepository
	password string
}

func (v visitorRepo) Find(context.Context, string) (d.KBShare, error) {
	return d.KBShare{Status: "active", TenantID: 8, KBID: 9, CreatedBy: 3, PasswordHash: v.password, DailyLimit: 2}, nil
}
func (v visitorRepo) ActiveKB(context.Context, uint64, uint64) (*d.KnowledgeBase, error) {
	return &d.KnowledgeBase{ID: 9, TenantID: 8, Status: d.KnowledgeBaseStatusActive}, nil
}
func (v visitorRepo) Touch(context.Context, string, time.Time) error { return nil }

type visitorQuota struct{ a.ShareRateLimiter }

func (visitorQuota) CheckPasswordLock(context.Context, string, string) (bool, int, error) {
	return false, 0, nil
}
func (visitorQuota) RecordPasswordFailure(context.Context, string, string, int, time.Duration) error {
	return nil
}
func (visitorQuota) ResetPasswordFailure(context.Context, string, string) error { return nil }
func (visitorQuota) AllowAsk(context.Context, string, string, int, int) (bool, string, error) {
	return true, "", nil
}

type visitorAnswer struct{ t *testing.T }

func (v visitorAnswer) AnswerShared(ctx context.Context, r a.PublicAnswerRequest) (a.PublicShareAnswer, error) {
	id, ok := auth.GetIdentityOk(ctx)
	if !ok || id.TenantID != 8 || len(id.KBIDs) != 1 || id.KBIDs[0] != 9 || r.KBID != 9 || r.RetrievalMode != "fast" || r.StrategyProfile != "standard" {
		v.t.Fatal(id, r)
	}
	return a.PublicShareAnswer{Answer: "资料正文", AnswerStatus: "grounded"}, nil
}
func TestVisitorPasswordHTTPAndScope(t *testing.T) {
	h := server.New()
	h.POST("/api/public/shares/:token/answer", PublicKBShare)
	hash, err := bcrypt.GenerateFromPassword([]byte("正确"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	old := kbShares
	defer InitKBShareHandler(old)
	InitKBShareHandler(a.NewKBShareService(visitorRepo{password: string(hash)}, visitorQuota{}, visitorAnswer{t}, config.DefaultShareConfig()))
	for _, v := range []struct {
		pwd      string
		code     int
		contains string
	}{{"错误", 403, "share_password_invalid"}, {"正确", 200, "资料正文"}} {
		body := `{"query":"提问","tenant_id":999,"kb_ids":[777],"strategy_profile":"deep","retrieval_mode":"agentic","password":"` + v.pwd + `"}`
		r := ut.PerformRequest(h.Engine, "POST", "/api/public/shares/token/answer", &ut.Body{Body: strings.NewReader(body), Len: len(body)}).Result()
		if r.StatusCode() != v.code || !strings.Contains(string(r.Body()), v.contains) {
			t.Fatal(r.StatusCode(), string(r.Body()))
		}
	}
}
