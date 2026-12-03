package ragrouter

import (
	"context"
	kbhandler "interview-agents/api/handler/kb"
	"interview-agents/internal/auth"
	"interview-agents/internal/config"
	answerapp "interview-agents/internal/contexts/answer/application"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
)

// TestRegister_PanicsWhenJWTManagerNil 验证 jwtManager 未注入时启动 fail-fast（SEC-04）
// 受保护路由不得在无认证下降级注册
func TestRegister_PanicsWhenJWTManagerNil(t *testing.T) {
	// 保存并恢复全局 jwtManager
	original := jwtManager
	jwtManager = nil
	defer func() { jwtManager = original }()

	h := server.Default()

	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected Register to panic when jwtManager is nil (SEC-04)")
		}
	}()
	// adminGroup 传入一个空组，nil 检查在最前面，不会真正注册路由
	Register(h, h.Group("/api/admin"))
}

// TestBuildAuthRateLimiter_Returns429 验证超速率限制返回 429（SEC-08）
func TestBuildAuthRateLimiter_Returns429(t *testing.T) {
	// 设置低阈值便于测试：每分钟 2 次
	t.Setenv("RAG_AUTH_RATE_LIMIT_PER_MIN", "2")

	limiter := buildAuthRateLimiter()

	h := server.Default()
	h.Use(limiter)
	h.POST("/v1/auth/login", func(ctx context.Context, c *app.RequestContext) {
		c.JSON(http.StatusOK, map[string]string{"ok": "true"})
	})

	// burst=2，前 2 次放行，第 3 次应返回 429
	var lastStatus int
	for i := 0; i < 3; i++ {
		resp := ut.PerformRequest(h.Engine, http.MethodPost, "/v1/auth/login", nil).Result()
		lastStatus = resp.StatusCode()
		if i < 2 && lastStatus != http.StatusOK {
			t.Fatalf("request #%d: expected 200, got %d", i+1, lastStatus)
		}
	}
	if lastStatus != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after exceeding rate limit (SEC-08), got %d", lastStatus)
	}
}

// TestBuildAuthRateLimiter_DefaultThreshold 验证未设置环境变量时使用默认阈值 10/min
func TestBuildAuthRateLimiter_DefaultThreshold(t *testing.T) {
	t.Setenv("RAG_AUTH_RATE_LIMIT_PER_MIN", "")

	limiter := buildAuthRateLimiter()
	if limiter == nil {
		t.Fatal("expected non-nil rate limiter handler")
	}

	h := server.Default()
	h.Use(limiter)
	h.POST("/v1/auth/login", func(ctx context.Context, c *app.RequestContext) {
		c.JSON(http.StatusOK, map[string]string{"ok": "true"})
	})

	// 默认 burst=10，前 10 次应放行
	for i := 0; i < 10; i++ {
		resp := ut.PerformRequest(h.Engine, http.MethodPost, "/v1/auth/login", nil).Result()
		if resp.StatusCode() != http.StatusOK {
			t.Fatalf("request #%d: expected 200 within default threshold, got %d", i+1, resp.StatusCode())
		}
	}
	// 第 11 次应 429
	resp := ut.PerformRequest(h.Engine, http.MethodPost, "/v1/auth/login", nil).Result()
	if resp.StatusCode() != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after exceeding default rate limit, got %d", resp.StatusCode())
	}
}

func TestAnswerStreamRegisteredWithJWTAndPreStreamValidation(t *testing.T) {
	oldManager, enabled := jwtManager, config.Global.RAG.Enabled
	t.Cleanup(func() {
		jwtManager = oldManager
		config.Global.RAG.Enabled = enabled
		kbhandler.InitAnswerHandler(nil, false)
	})
	jwtManager = auth.NewJWTManager(auth.JWTConfig{Secret: t.Name(), AccessTTL: time.Minute})
	config.Global.RAG.Enabled = true
	kbhandler.InitAnswerHandler(answerapp.NewAnswerService(nil, nil, nil, nil), false)
	h := server.Default()
	Register(h, h.Group("/api/admin"))
	const path = "/api/v1/answer/stream"
	if resp := ut.PerformRequest(h.Engine, "POST", path, nil).Result(); resp.StatusCode() != 401 {
		t.Fatal(resp.StatusCode())
	}
	token, err := jwtManager.GenerateAccessToken(7, 3, "owner")
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{`{"query":"q","kb_ids":[7],"strategy_profile":"fast"}`, `{"query":"q","kb_ids":[7],"metadata_filter":{"tenant_id":3}}`} {
		resp := ut.PerformRequest(h.Engine, "POST", path, &ut.Body{Body: strings.NewReader(body), Len: len(body)}, ut.Header{Key: "Content-Type", Value: "application/json"}, ut.Header{Key: "Authorization", Value: "Bearer " + token}).Result()
		if resp.StatusCode() != 400 || !strings.Contains(string(resp.Body()), "invalid_request") || strings.Contains(string(resp.Header.ContentType()), "event-stream") {
			t.Fatal(resp.StatusCode(), string(resp.Body()))
		}
	}
}
