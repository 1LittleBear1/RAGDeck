package ragrouter

import (
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"interview-agents/internal/auth"
	"testing"
	"time"
)

func TestUsageRoutesRequireJWT(t *testing.T) {
	old := jwtManager
	defer func() { jwtManager = old }()
	jwtManager = auth.NewJWTManager(auth.JWTConfig{Secret: t.Name(), AccessTTL: time.Minute})
	h := server.New()
	Register(h, h.Group("/api/admin"))
	for _, route := range []string{"summary", "logs"} {
		res := ut.PerformRequest(h.Engine, "GET", "/api/auth/model-center/usage/"+route, nil).Result()
		if res.StatusCode() != 401 {
			t.Fatal(route, res.StatusCode())
		}
	}
}
