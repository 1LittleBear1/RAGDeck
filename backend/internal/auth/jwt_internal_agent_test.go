package auth

import (
	"testing"
	"time"
)

func TestInternalAgentTokenRoundTrip(t *testing.T) {
	manager := NewJWTManager(JWTConfig{Secret: "internal-agent-test-secret", Issuer: "test"})
	token, err := manager.GenerateInternalAgentToken(7, 9, "member", []uint64{11, 12}, time.Minute)
	if err != nil {
		t.Fatalf("生成内部 Agent 凭证失败: %v", err)
	}
	claims, err := manager.ValidateInternalAgentToken(token)
	if err != nil {
		t.Fatalf("验证内部 Agent 凭证失败: %v", err)
	}
	if claims.UserID != 7 || claims.TenantID != 9 || len(claims.KBIDs) != 2 || claims.AppID != "ragdeck-pi-agent" {
		t.Fatalf("内部 Agent 凭证声明不符合预期: %+v", claims)
	}
}

func TestInternalAgentTokenRejectsLongTTLAndAccessToken(t *testing.T) {
	manager := NewJWTManager(JWTConfig{Secret: "internal-agent-test-secret", AccessTTL: time.Hour})
	if _, err := manager.GenerateInternalAgentToken(1, 1, "member", []uint64{1}, 16*time.Minute); err == nil {
		t.Fatal("超过十五分钟的内部 Agent 凭证应被拒绝")
	}
	accessToken, err := manager.GenerateAccessToken(1, 1, "member")
	if err != nil {
		t.Fatalf("生成访问凭证失败: %v", err)
	}
	if _, err := manager.ValidateInternalAgentToken(accessToken); err == nil {
		t.Fatal("普通访问凭证不得作为内部 Agent 凭证")
	}
}
