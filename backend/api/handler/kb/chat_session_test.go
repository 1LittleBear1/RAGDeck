package kb

import (
	"context"
	"github.com/cloudwego/hertz/pkg/common/ut"
	a "interview-agents/internal/contexts/answer/application"
	d "interview-agents/internal/contexts/answer/domain"
	"strings"
	"testing"
)

type sessionPageRepo struct {
	a.ChatSessionRepository
	t *testing.T
}

func (s sessionPageRepo) ListSessions(ctx context.Context, o a.SessionOwner, page, size int) ([]d.ChatSession, int64, error) {
	if o.TenantID != 3 || o.UserID != 7 || page != 2 || size != 100 {
		s.t.Fatal(o, page, size)
	}
	return []d.ChatSession{{ID: "我的会话"}}, 1, nil
}
func TestSessionHTTPPageScope(t *testing.T) {
	old := chatSessions
	defer InitChatSessionHandler(old)
	InitChatSessionHandler(a.NewChatSessionService(sessionPageRepo{t: t}))
	h := newAnswerTestServer()
	h.GET("/api/v1/chat/sessions", ChatSessions)
	for _, v := range []struct {
		path     string
		code     int
		contains string
	}{{"?page=2&page_size=110&tenant_id=100", 200, "我的会话"}, {"?page_size=no", 400, "分页参数"}} {
		r := ut.PerformRequest(h.Engine, "GET", "/api/v1/chat/sessions"+v.path, nil).Result()
		if r.StatusCode() != v.code || !strings.Contains(string(r.Body()), v.contains) {
			t.Fatal(r.StatusCode(), string(r.Body()))
		}
	}
}
