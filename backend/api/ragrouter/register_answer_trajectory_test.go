package ragrouter

import (
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"interview-agents/internal/auth"
	"interview-agents/internal/config"
	"testing"
	"time"
)

func TestRegisteredTrajectoryRoutesRequireIdentity(t *testing.T) {
	previous, enabled := jwtManager, config.Global.RAG.Enabled
	defer func() { jwtManager = previous; config.Global.RAG.Enabled = enabled }()
	jwtManager = auth.NewJWTManager(auth.JWTConfig{Secret: t.Name(), AccessTTL: time.Minute})
	config.Global.RAG.Enabled = true
	h := server.Default()
	Register(h, h.Group("/api/admin"))
	for _, p := range []string{"/api/admin/answer/trajectories", "/api/admin/answer/trajectories/missing"} {
		if res := ut.PerformRequest(h.Engine, "GET", p, nil).Result(); res.StatusCode() != 401 {
			t.Fatal(p, res.StatusCode())
		}
	}
}
