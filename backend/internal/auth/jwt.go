// Package auth 提供认证与授权能力。
//
// 主要能力：
//   - JWT 管理：生成/验证 access token 和 refresh token
//   - 密码管理：bcrypt 哈希、强度校验
//   - API Key 管理：生成/验证/轮换 API Key
//   - RBAC 权限控制：基于角色的权限检查
//   - 租户引导：首次启动时自动创建管理员
//
// 典型使用场景：Handler 层通过 Identity 上下文获取当前用户信息，Service 层通过 RBAC 校验权限。
package auth

import (
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// JWTClaims 自定义 JWT Claims
type JWTClaims struct {
	UserID      uint64   `json:"user_id"`
	TenantID    uint64   `json:"tenant_id"`
	Role        string   `json:"role"`
	AuthType    string   `json:"auth_type"`
	TokenType   string   `json:"token_type"`
	AppID       string   `json:"app_id,omitempty"`
	KBIDs       []uint64 `json:"kb_ids,omitempty"`
	Permissions []string `json:"permissions,omitempty"`
	jwt.RegisteredClaims
}

const InternalAgentTokenType = "internal_agent"

// GenerateInternalAgentToken 为内置 Agent 生成短期、受知识库范围约束的调用凭证。
func (m *JWTManager) GenerateInternalAgentToken(userID, tenantID uint64, role string, kbIDs []uint64, ttl time.Duration) (string, error) {
	if ttl <= 0 || ttl > 15*time.Minute {
		return "", fmt.Errorf("internal agent token ttl must be between 1ns and 15m")
	}
	claims := JWTClaims{
		UserID: userID, TenantID: tenantID, Role: role,
		AuthType: string(AuthTypeInternalAgent), TokenType: InternalAgentTokenType,
		AppID: "ragdeck-pi-agent", KBIDs: append([]uint64(nil), kbIDs...),
		Permissions: []string{"retrieve", "diagnosis:read"},
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(ttl)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    m.config.Issuer,
			Audience:  jwt.ClaimStrings{"ragdeck-pi-agent"},
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(m.config.Secret))
}

// ValidateInternalAgentToken 验证内置 Agent 凭证及其专用用途。
func (m *JWTManager) ValidateInternalAgentToken(tokenString string) (*JWTClaims, error) {
	claims, err := m.ValidateToken(tokenString)
	if err != nil {
		return nil, err
	}
	if claims.TokenType != InternalAgentTokenType || claims.AuthType != string(AuthTypeInternalAgent) || claims.AppID != "ragdeck-pi-agent" {
		return nil, fmt.Errorf("invalid internal agent token purpose")
	}
	if len(claims.KBIDs) == 0 {
		return nil, fmt.Errorf("internal agent token has no knowledge base scope")
	}
	return claims, nil
}

// JWTConfig JWT 配置
type JWTConfig struct {
	Secret     string
	AccessTTL  time.Duration
	RefreshTTL time.Duration
	Issuer     string
}

// JWTManager JWT 管理器
type JWTManager struct {
	config JWTConfig
}

// NewJWTManager 创建 JWT 管理器
func NewJWTManager(config JWTConfig) *JWTManager {
	if config.Issuer == "" {
		config.Issuer = "rag-platform"
	}
	return &JWTManager{config: config}
}

// GenerateAccessToken 生成 access token
func (m *JWTManager) GenerateAccessToken(userID, tenantID uint64, role string) (string, error) {
	return m.generateToken(userID, tenantID, role, "access", m.config.AccessTTL)
}

// GenerateRefreshToken 生成 refresh token
func (m *JWTManager) GenerateRefreshToken(userID, tenantID uint64, role string) (string, error) {
	return m.generateToken(userID, tenantID, role, "refresh", m.config.RefreshTTL)
}

func (m *JWTManager) generateToken(userID, tenantID uint64, role, tokenType string, ttl time.Duration) (string, error) {
	claims := JWTClaims{
		UserID:    userID,
		TenantID:  tenantID,
		Role:      role,
		AuthType:  "jwt",
		TokenType: tokenType,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(ttl)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    m.config.Issuer,
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(m.config.Secret))
}

// ValidateToken 验证 token
func (m *JWTManager) ValidateToken(tokenString string) (*JWTClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &JWTClaims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(m.config.Secret), nil
	})

	if err != nil {
		return nil, fmt.Errorf("parse token: %w", err)
	}

	claims, ok := token.Claims.(*JWTClaims)
	if !ok || !token.Valid {
		return nil, fmt.Errorf("invalid token")
	}

	return claims, nil
}

// ParseTokenClaims 解析 token（不验证过期）
func (m *JWTManager) ParseTokenClaims(tokenString string) (*JWTClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &JWTClaims{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(m.config.Secret), nil
	}, jwt.WithoutClaimsValidation())

	if err != nil {
		return nil, fmt.Errorf("parse token: %w", err)
	}

	claims, ok := token.Claims.(*JWTClaims)
	if !ok {
		return nil, fmt.Errorf("invalid claims")
	}

	return claims, nil
}
