package security

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// noopHandler 返回 200 并标记是否被调用，用于断言下游处理是否执行。
func noopHandler(called *bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*called = true
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
}

// TestWrapOriginProtection_EmptyOriginAllowed 验证当 Origin 头缺失且未要求必传时，
// 请求应放行且不写入 CORS 响应头（非浏览器请求无需 CORS）。
func TestWrapOriginProtection_EmptyOriginAllowed(t *testing.T) {
	called := false
	handler := WrapOriginProtection(noopHandler(&called), []string{"https://agent.example.com"}, false, nil)

	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	req.Header.Del("Origin")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if !called {
		t.Fatal("downstream handler not called")
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("CORS header set on missing origin: %q", got)
	}
}

// TestWrapOriginProtection_EmptyOriginRequired 验证当要求必传 Origin 头时，
// 缺失 Origin 的请求应被 403 拒绝且不进入下游处理（CSRF 防护）。
func TestWrapOriginProtection_EmptyOriginRequired(t *testing.T) {
	called := false
	handler := WrapOriginProtection(noopHandler(&called), []string{"https://agent.example.com"}, true, nil)

	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	req.Header.Del("Origin")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
	if called {
		t.Fatal("downstream handler should not be called for missing required origin")
	}
}

// TestWrapOriginProtection_DisallowedOrigin 验证不在白名单中的 Origin 应被 403 拒绝，
// 不写入 CORS 头，且 logger 应记录拒绝事件以便排查。
func TestWrapOriginProtection_DisallowedOrigin(t *testing.T) {
	called := false
	var buf bytes.Buffer
	logger := log.New(&buf, "", 0)
	handler := WrapOriginProtection(noopHandler(&called), []string{"https://agent.example.com"}, false, logger)

	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	req.Header.Set("Origin", "https://evil.example.com")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
	if called {
		t.Fatal("downstream handler should not be called for disallowed origin")
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("CORS header should not be set for disallowed origin: %q", got)
	}
	logOut := buf.String()
	if !strings.Contains(logOut, "https://evil.example.com") {
		t.Fatalf("log should record rejected origin, got: %s", logOut)
	}
	if !strings.Contains(logOut, "reject") {
		t.Fatalf("log should mention reject, got: %s", logOut)
	}
}

// TestWrapOriginProtection_AllowedOrigin 验证白名单内 Origin 的常规请求应放行，
// 且响应包含正确的 CORS 头（Allow-Origin / Allow-Methods / Allow-Headers / Vary）。
func TestWrapOriginProtection_AllowedOrigin(t *testing.T) {
	called := false
	handler := WrapOriginProtection(noopHandler(&called), []string{"https://agent.example.com"}, false, nil)

	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	req.Header.Set("Origin", "https://agent.example.com")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if !called {
		t.Fatal("downstream handler not called for allowed origin")
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://agent.example.com" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want allowed origin", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Methods"); !strings.Contains(got, "POST") || !strings.Contains(got, "GET") {
		t.Fatalf("Access-Control-Allow-Methods = %q, want POST and GET", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Headers"); !strings.Contains(got, "Authorization") || !strings.Contains(got, "MCP-Protocol-Version") {
		t.Fatalf("Access-Control-Allow-Headers = %q, want Authorization and MCP-Protocol-Version", got)
	}
	vary := rec.Header().Values("Vary")
	if !containsValue(vary, "Origin") {
		t.Fatalf("Vary header missing Origin, got %v", vary)
	}
}

// TestWrapOriginProtection_OptionsPreflight 验证允许的 Origin 的 OPTIONS 预检请求应返回 204，
// 写入 CORS 头且不进入下游处理（预检由中间件直接短路）。
func TestWrapOriginProtection_OptionsPreflight(t *testing.T) {
	called := false
	handler := WrapOriginProtection(noopHandler(&called), []string{"https://agent.example.com"}, false, nil)

	req := httptest.NewRequest(http.MethodOptions, "/mcp", nil)
	req.Header.Set("Origin", "https://agent.example.com")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rec.Code)
	}
	if called {
		t.Fatal("downstream handler should not be called for OPTIONS preflight")
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://agent.example.com" {
		t.Fatalf("Access-Control-Allow-Origin = %q on preflight", got)
	}
}

// TestWrapOriginProtection_ConfigWhitespaceTrimmed 验证配置中的 Origin 条目首尾空白会被 trim，
// 带空白的条目仍能匹配到去除空白后的请求 Origin，避免配置漂移导致的误拒。
func TestWrapOriginProtection_ConfigWhitespaceTrimmed(t *testing.T) {
	called := false
	// 配置含空白与空字符串条目
	handler := WrapOriginProtection(noopHandler(&called), []string{"  https://agent.example.com  ", "", "  "}, false, nil)

	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	req.Header.Set("Origin", "https://agent.example.com")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (config whitespace should be trimmed)", rec.Code)
	}
	if !called {
		t.Fatal("downstream handler not called")
	}
}

// TestWrapOriginProtection_EmptyOriginEntriesIgnored 验证空字符串与纯空白 Origin 条目被忽略，
// 不会导致空 Origin 请求被误放行（即空条目不匹配空 Origin）。
func TestWrapOriginProtection_EmptyOriginEntriesIgnored(t *testing.T) {
	called := false
	handler := WrapOriginProtection(noopHandler(&called), []string{"", "   "}, false, nil)

	// 空 Origin 请求：requireOriginHeader=false，应放行（但不是因为匹配到空条目）
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	req.Header.Del("Origin")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	// 提供一个 Origin：白名单实际为空，应被拒绝
	called = false
	req2 := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	req2.Header.Set("Origin", "https://any.example.com")
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (empty entries must not match any origin)", rec2.Code)
	}
	if called {
		t.Fatal("downstream should not be called for non-empty origin with empty whitelist")
	}
}

// TestWrapOriginProtection_NilLoggerDoesNotPanic 验证 logger 为 nil 时拒绝路径不会 panic。
func TestWrapOriginProtection_NilLoggerDoesNotPanic(t *testing.T) {
	called := false
	handler := WrapOriginProtection(noopHandler(&called), []string{"https://agent.example.com"}, false, nil)

	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	req.Header.Set("Origin", "https://evil.example.com")
	rec := httptest.NewRecorder()

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("handler panicked with nil logger: %v", r)
		}
	}()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}

func containsValue(values []string, target string) bool {
	for _, v := range values {
		if v == target {
			return true
		}
	}
	return false
}
