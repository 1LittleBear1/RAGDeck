package ragrouter

import (
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"interview-agents/internal/auth"
	"interview-agents/internal/config"
	"interview-agents/internal/middleware"
	"testing"
	"time"
)

func TestSessionAndShareHTTPRoutes(t *testing.T) {
	old, enabled := jwtManager, config.Global.RAG.Enabled
	defer func() { jwtManager = old; config.Global.RAG.Enabled = enabled }()
	jwtManager = auth.NewJWTManager(auth.JWTConfig{Secret: t.Name(), AccessTTL: time.Minute})
	config.Global.RAG.Enabled = true
	h := server.New()
	Register(h, h.Group("/api/admin", middleware.JWTAuth(jwtManager)))
	for _, v := range []struct {
		method, path string
		want         int
	}{
		{"GET", "/api/v1/chat/sessions", 401}, {"POST", "/api/v1/chat/sessions", 401}, {"GET", "/api/v1/chat/sessions/id", 401}, {"PATCH", "/api/v1/chat/sessions/id", 401}, {"DELETE", "/api/v1/chat/sessions/id", 401},
		{"POST", "/api/admin/kb/1/shares", 401}, {"GET", "/api/admin/kb/1/shares", 401}, {"DELETE", "/api/admin/kb/1/shares/2", 401},
		{"GET", "/api/public/shares/token", 503}, {"POST", "/api/public/shares/token/answer", 503},
	} {
		res := ut.PerformRequest(h.Engine, v.method, v.path, nil).Result()
		if res.StatusCode() != v.want {
			t.Fatal(v, res.StatusCode())
		}
	}
}
