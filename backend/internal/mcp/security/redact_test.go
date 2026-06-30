package security

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// TestAuthorizationFingerprint_MissingInput 验证空或纯空白 Authorization 头统一返回 "missing"，
// 避免日志中将缺失凭证误判为有效指纹。
func TestAuthorizationFingerprint_MissingInput(t *testing.T) {
	cases := []string{"", "   ", "\t\n", "  \t "}
	for _, in := range cases {
		if got := AuthorizationFingerprint(in); got != "missing" {
			t.Fatalf("AuthorizationFingerprint(%q) = %q, want %q", in, got, "missing")
		}
	}
}

// TestAuthorizationFingerprint_Format 验证非空头返回 "sha256:" 前缀 + 4 字节(8 个 hex 字符)的截断指纹，
// 确保日志中只暴露不可逆的短摘要而非完整 token。
func TestAuthorizationFingerprint_Format(t *testing.T) {
	got := AuthorizationFingerprint("Bearer secret-token")
	if !strings.HasPrefix(got, "sha256:") {
		t.Fatalf("fingerprint = %q, want sha256: prefix", got)
	}
	hexPart := strings.TrimPrefix(got, "sha256:")
	if len(hexPart) != 8 {
		t.Fatalf("hex part length = %d, want 8 (4 bytes)", len(hexPart))
	}
	// 必须是合法的小写 hex
	if _, err := hex.DecodeString(hexPart); err != nil {
		t.Fatalf("hex part %q is not valid hex: %v", hexPart, err)
	}
}

// TestAuthorizationFingerprint_Deterministic 验证相同输入产生相同指纹，保证日志可关联同一调用方。
func TestAuthorizationFingerprint_Deterministic(t *testing.T) {
	a := AuthorizationFingerprint("Bearer abc")
	b := AuthorizationFingerprint("Bearer abc")
	if a != b {
		t.Fatalf("non-deterministic: %q != %q", a, b)
	}
}

// TestAuthorizationFingerprint_Distinct 验证不同 token 产生不同指纹，避免关联到错误调用方。
func TestAuthorizationFingerprint_Distinct(t *testing.T) {
	a := AuthorizationFingerprint("Bearer token-one")
	b := AuthorizationFingerprint("Bearer token-two")
	if a == b {
		t.Fatalf("distinct tokens produced identical fingerprint %q", a)
	}
}

// TestAuthorizationFingerprint_DoesNotLeakToken 验证指纹输出不包含原始 token 的任何可识别片段，
// 这是脱敏的核心安全契约。
func TestAuthorizationFingerprint_DoesNotLeakToken(t *testing.T) {
	token := "Bearer super-secret-rag-token-123456"
	got := AuthorizationFingerprint(token)
	if strings.Contains(got, token) {
		t.Fatalf("fingerprint leaked full token: %q", got)
	}
	if strings.Contains(got, "super-secret-rag-token") {
		t.Fatalf("fingerprint leaked token fragment: %q", got)
	}
}

// TestAuthorizationFingerprint_MatchesTruncatedSHA256 验证指纹确实是完整 SHA-256 的前 4 字节截断，
// 锁定算法行为，防止未来被误改为更弱或更强的摘要而破坏日志可关联性。
func TestAuthorizationFingerprint_MatchesTruncatedSHA256(t *testing.T) {
	input := "Bearer some-deterministic-token"
	sum := sha256.Sum256([]byte(input))
	want := "sha256:" + hex.EncodeToString(sum[:4])
	if got := AuthorizationFingerprint(input); got != want {
		t.Fatalf("AuthorizationFingerprint = %q, want %q", got, want)
	}
}
