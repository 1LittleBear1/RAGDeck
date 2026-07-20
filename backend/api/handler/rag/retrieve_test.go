package rag

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

	"interview-agents/internal/repository"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
)

// withGlobalDBNil 临时将全局 DB 置 nil 以隔离认证路径测试，结束后恢复原值。
// 用于聚焦 401/500 路径，避免真实 DB 依赖。
func withGlobalDBNil(t *testing.T) {
	t.Helper()
	orig := repository.DB
	repository.DB = nil
	t.Cleanup(func() { repository.DB = orig })
}

func newRetrieveTestServer() *server.Hertz {
	h := server.Default()
	h.POST("/v1/retrieve", Retrieve)
	return h
}

func decodeRetrieveResponseCode(t *testing.T, body []byte) int {
	t.Helper()
	var payload struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("failed to decode response: %v body=%s", err, string(body))
	}
	return payload.Code
}

// performRetrieve 发起一次 /v1/retrieve 请求，返回 HTTP 状态码与业务 code。
func performRetrieve(t *testing.T, h *server.Hertz, body string) (int, int) {
	t.Helper()
	resp := ut.PerformRequest(h.Engine, http.MethodPost, "/v1/retrieve",
		&ut.Body{Body: bytes.NewReader([]byte(body)), Len: len(body)},
		ut.Header{Key: "Content-Type", Value: "application/json"},
	).Result()
	return resp.StatusCode(), decodeRetrieveResponseCode(t, resp.Body())
}

// --- 纯函数测试：legacy 白名单从环境变量读取（SEC-03 核心）---

// TestGetLegacyAppIDs_ParsesFromEnv 验证白名单从 RAG_LEGACY_APP_IDS 解析，含空格与空段时正确 trim。
func TestGetLegacyAppIDs_ParsesFromEnv(t *testing.T) {
	t.Setenv("RAG_LEGACY_APP_IDS", "interview-agent, mianshiba-web ,, mianshiba-admin")
	ids := getLegacyAppIDs()
	if len(ids) != 3 {
		t.Fatalf("expected 3 ids, got %d: %v", len(ids), ids)
	}
	want := map[string]bool{"interview-agent": true, "mianshiba-web": true, "mianshiba-admin": true}
	for _, id := range ids {
		if !want[id] {
			t.Fatalf("unexpected id %q in %v", id, ids)
		}
	}
}

// TestGetLegacyAppIDs_UnsetReturnsNil 验证未配置时返回 nil。
func TestGetLegacyAppIDs_UnsetReturnsNil(t *testing.T) {
	t.Setenv("RAG_LEGACY_APP_IDS", "")
	if ids := getLegacyAppIDs(); ids != nil {
		t.Fatalf("expected nil when env empty/unset, got %v", ids)
	}
}

// TestIsLegacyAppID_HitAndMiss 验证命中返回 true、不命中与空串返回 false。
func TestIsLegacyAppID_HitAndMiss(t *testing.T) {
	t.Setenv("RAG_LEGACY_APP_IDS", "interview-agent,mianshiba-web")
	if !isLegacyAppID("interview-agent") {
		t.Fatal("expected interview-agent to be legacy")
	}
	if !isLegacyAppID("mianshiba-web") {
		t.Fatal("expected mianshiba-web to be legacy")
	}
	if isLegacyAppID("evil-app") {
		t.Fatal("evil-app must not be legacy")
	}
	if isLegacyAppID("") {
		t.Fatal("empty app_id must not be legacy")
	}
}

// TestIsLegacyAppID_UnsetReturnsFalse 验证未配置白名单时任何 app_id 均返回 false（legacy 被禁用）。
func TestIsLegacyAppID_UnsetReturnsFalse(t *testing.T) {
	t.Setenv("RAG_LEGACY_APP_IDS", "")
	if isLegacyAppID("interview-agent") {
		t.Fatal("when whitelist unset, any app_id must return false (legacy disabled)")
	}
}

// --- Retrieve 行为测试：认证优先级与 legacy 降级显式化（ISO-03/SEC-03）---
// 说明：以下用例聚焦 401 拒绝路径与 legacy 命中放行路径，这些路径在
// repository.GetDB() 真正使用之前即可断言，因此无需 DB/Milvus 依赖。
// 完整 systemTenant 端到端检索需要 KB 栈，留作集成测试。

// TestRetrieve_NoAuthNoAppID_Returns401 验证无 Authorization 且无 app_id 时返回 401（不静默降级）。
func TestRetrieve_NoAuthNoAppID_Returns401(t *testing.T) {
	t.Setenv("RAG_LEGACY_APP_IDS", "")
	withGlobalDBNil(t)

	h := newRetrieveTestServer()
	status, code := performRetrieve(t, h, `{"query":"hello"}`)
	if status != http.StatusUnauthorized || code != 401 {
		t.Fatalf("expected 401, got status=%d code=%d", status, code)
	}
}

// TestRetrieve_LegacyWhitelistUnset_Returns401 验证 RAG_LEGACY_APP_IDS 未配置时，
// 即使携带 app_id 也返回 401（legacy 路径被完全禁用）。
func TestRetrieve_LegacyWhitelistUnset_Returns401(t *testing.T) {
	t.Setenv("RAG_LEGACY_APP_IDS", "")
	withGlobalDBNil(t)

	h := newRetrieveTestServer()
	status, code := performRetrieve(t, h, `{"query":"hello","app_id":"interview-agent"}`)
	if status != http.StatusUnauthorized || code != 401 {
		t.Fatalf("expected 401 when whitelist unset, got status=%d code=%d", status, code)
	}
}

// TestRetrieve_AppIDNotInWhitelist_Returns401 验证 app_id 不在白名单时返回 401。
func TestRetrieve_AppIDNotInWhitelist_Returns401(t *testing.T) {
	t.Setenv("RAG_LEGACY_APP_IDS", "interview-agent,mianshiba-web")
	withGlobalDBNil(t)

	h := newRetrieveTestServer()
	status, code := performRetrieve(t, h, `{"query":"hello","app_id":"evil-app"}`)
	if status != http.StatusUnauthorized || code != 401 {
		t.Fatalf("expected 401 for app_id not in whitelist, got status=%d code=%d", status, code)
	}
}

// TestRetrieve_LegacyAppIDHit_EntersLegacyAuth 验证 app_id 命中白名单后 legacy 认证通过，
// 进入授权阶段。由于全局 DB 置 nil，authorizeRetrieveKBIDs 返回 500（Database is not initialized），
// 间接证明已走到 systemTenant 路径（而非被 401 拒绝）。
func TestRetrieve_LegacyAppIDHit_EntersLegacyAuth(t *testing.T) {
	t.Setenv("RAG_LEGACY_APP_IDS", "interview-agent")
	withGlobalDBNil(t)

	h := newRetrieveTestServer()
	status, code := performRetrieve(t, h, `{"query":"hello","app_id":"interview-agent"}`)
	// 关键断言一：不是 401（证明 legacy 认证已放行，未静默降级被拒）
	if status == http.StatusUnauthorized {
		t.Fatalf("legacy app_id in whitelist should not be rejected as 401, got status=%d code=%d", status, code)
	}
	// 关键断言二：为 500（DB 未初始化），证明已进入 systemTenant 授权阶段
	if status != http.StatusInternalServerError || code != 500 {
		t.Fatalf("expected 500 (DB not initialized) after legacy auth pass, got status=%d code=%d", status, code)
	}
}
