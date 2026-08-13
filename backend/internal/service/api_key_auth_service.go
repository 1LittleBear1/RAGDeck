package service

import (
	"errors"
	"fmt"
	"strings"

	authpkg "interview-agents/internal/auth"
	"interview-agents/internal/model"
	"interview-agents/internal/repository"

	"gorm.io/gorm"
)

// API Key 认证失败的业务错误，Handler 负责映射为 HTTP 状态码与错误码。
var (
	ErrAPIKeyInvalid            = errors.New("api key invalid")
	ErrAPIKeyRevoked            = errors.New("api key revoked")
	ErrAPIKeyExpired            = errors.New("api key expired")
	ErrAPIKeyInactive           = errors.New("api key inactive")
	ErrAPIKeyServiceUnavailable = errors.New("api key service unavailable")
)

// bearerPrefix Authorization 头部的 Bearer 前缀。
const bearerPrefix = "Bearer "

type apiKeyAuthRepository interface {
	GetByKeyHash(keyHash string) (*model.RAGAPIKey, error)
}

// APIKeyIdentity 外部 API Key 解析出的身份，不包含 Key 明文与 hash。
type APIKeyIdentity struct {
	TenantID    uint64
	UserID      uint
	APIKeyID    uint64
	AppID       string
	Permissions []string
	KBIDs       []uint64
}

// APIKeyAuthService 负责把 Authorization 头解析为外部 API Key 身份。
// 让 Handler 不必直接依赖 repository/model 即可完成 API Key 认证。
type APIKeyAuthService struct {
	repo apiKeyAuthRepository
}

// NewAPIKeyAuthService 创建 API Key 认证服务。
func NewAPIKeyAuthService(repo apiKeyAuthRepository) *APIKeyAuthService {
	return &APIKeyAuthService{repo: repo}
}

// NewAPIKeyAuthServiceFromDB 从数据库依赖创建 API Key 认证服务。
// 由组合根调用，避免 Handler 直接依赖 repository。
func NewAPIKeyAuthServiceFromDB(db *gorm.DB) *APIKeyAuthService {
	if db == nil {
		return NewAPIKeyAuthService(nil)
	}
	return NewAPIKeyAuthService(repository.NewRAGAPIKeyRepository(db))
}

// AuthenticateBearer 校验 Authorization 头中的 Bearer API Key 并返回身份。
// 任何失败都不回显 Key 明文。
func (s *APIKeyAuthService) AuthenticateBearer(authorizationHeader string) (*APIKeyIdentity, error) {
	if s == nil || s.repo == nil {
		return nil, ErrAPIKeyServiceUnavailable
	}
	header := strings.TrimSpace(authorizationHeader)
	if !strings.HasPrefix(header, bearerPrefix) {
		return nil, ErrAPIKeyInvalid
	}
	token := strings.TrimSpace(strings.TrimPrefix(header, bearerPrefix))
	if !authpkg.ValidateAPIKeyFormat(token) {
		return nil, ErrAPIKeyInvalid
	}

	apiKey, err := s.repo.GetByKeyHash(authpkg.HashAPIKey(token))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrAPIKeyInvalid
		}
		// 数据库等依赖故障不得伪装成无效 API Key，交由上层返回 503。
		return nil, fmt.Errorf("%w: 查询 API Key 失败: %v", ErrAPIKeyServiceUnavailable, err)
	}
	if apiKey == nil {
		return nil, ErrAPIKeyInvalid
	}
	switch apiKey.Status {
	case "active":
	case "revoked":
		return nil, ErrAPIKeyRevoked
	default:
		return nil, ErrAPIKeyInactive
	}
	if authpkg.IsAPIKeyExpired(apiKey.ExpiresAt) {
		return nil, ErrAPIKeyExpired
	}

	return &APIKeyIdentity{
		TenantID:    apiKey.TenantID,
		UserID:      uint(apiKey.UserID),
		APIKeyID:    apiKey.ID,
		AppID:       apiKey.AppID,
		Permissions: authpkg.ParsePermissions(apiKey.Permissions),
		KBIDs:       authpkg.APIKeyKBIDs(apiKey.Permissions),
	}, nil
}

// HasPermission 判断身份是否具备指定外部权限。
func (i *APIKeyIdentity) HasPermission(permission string) bool {
	if i == nil {
		return false
	}
	return authpkg.HasAPIKeyPermission(i.Permissions, permission)
}
