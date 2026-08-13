package auth

import "time"

// RegisterRequest 用户注册请求参数。
type RegisterRequest struct {
	Email      string `json:"email" binding:"required,email"`
	Password   string `json:"password" binding:"required,min=12"`
	Name       string `json:"name" binding:"required"`
	TenantName string `json:"tenant_name"`
}

// RegisterResponse 用户注册响应，返回用户 ID、邮箱和租户 ID。
type RegisterResponse struct {
	UserID   uint   `json:"user_id"`
	Email    string `json:"email"`
	TenantID uint64 `json:"tenant_id"`
}

// LoginRequest 用户登录请求参数。
type LoginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

// LoginResponse 用户登录响应，包含 access/refresh token 和用户基本信息。
type LoginResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	UserID       uint   `json:"user_id"`
	Role         string `json:"role"`
	TenantID     uint64 `json:"tenant_id"`
}

// CreateAPIKeyRequest 创建 API Key 请求参数。
type CreateAPIKeyRequest struct {
	Name        string   `json:"name" binding:"required"`
	AppID       string   `json:"app_id" binding:"required"`
	Permissions []string `json:"permissions"`
	KBIDs       []uint64 `json:"kb_ids"`
	ExpiresIn   int      `json:"expires_in"`
}

// CreateAPIKeyResponse 创建 API Key 响应，包含明文 key（仅创建时返回一次）。
type CreateAPIKeyResponse struct {
	ID          uint64   `json:"id"`
	Name        string   `json:"name"`
	AppID       string   `json:"app_id"`
	Key         string   `json:"key"`
	KeyPrefix   string   `json:"key_prefix"`
	Permissions []string `json:"permissions"`
	KBIDs       []uint64 `json:"kb_ids"`
	Status      string   `json:"status"`
	ExpiresAt   string   `json:"expires_at"`
	CreatedAt   string   `json:"created_at"`
}

// APIKeyItem API Key 列表项，用于展示（不包含明文 key）。
type APIKeyItem struct {
	ID          uint64   `json:"id"`
	Name        string   `json:"name"`
	AppID       string   `json:"app_id"`
	KeyPrefix   string   `json:"key_prefix"`
	Permissions []string `json:"permissions"`
	KBIDs       []uint64 `json:"kb_ids"`
	Status      string   `json:"status"`
	LastUsedAt  string   `json:"last_used_at"`
	ExpiresAt   string   `json:"expires_at"`
	CreatedAt   string   `json:"created_at"`
}

// UpdateAPIKeyRequest 更新 API Key 请求参数（名称和权限）。
type UpdateAPIKeyRequest struct {
	Name        string   `json:"name"`
	Permissions []string `json:"permissions"`
	KBIDs       []uint64 `json:"kb_ids"`
}

// RotateAPIKeyResponse 轮换 API Key 响应，包含新生成的明文 key。
type RotateAPIKeyResponse struct {
	ID          uint64   `json:"id"`
	Key         string   `json:"key"`
	KeyPrefix   string   `json:"key_prefix"`
	CreatedAt   string   `json:"created_at"`
	Permissions []string `json:"permissions"`
	KBIDs       []uint64 `json:"kb_ids"`
}

// TenantResponse 租户信息响应。
type TenantResponse struct {
	TenantID          uint64    `json:"tenant_id"`
	Name              string    `json:"name"`
	Slug              string    `json:"slug"`
	Plan              string    `json:"plan"`
	Status            string    `json:"status"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
	MaxKBCount        int       `json:"max_kb_count"`
	MaxDocCount       int       `json:"max_doc_count"`
	MaxStorageMB      int       `json:"max_storage_mb"`
	MaxAPICallsPerDay int       `json:"max_api_calls_per_day"`
}

// TenantUsageLimits 租户使用配额限制。
type TenantUsageLimits struct {
	MaxKBCount        int `json:"max_kb_count"`
	MaxDocCount       int `json:"max_doc_count"`
	MaxStorageMB      int `json:"max_storage_mb"`
	MaxAPICallsPerDay int `json:"max_api_calls_per_day"`
}

// TenantUsageResponse 租户当前使用量响应。
type TenantUsageResponse struct {
	APICallsToday int               `json:"api_calls_today"`
	KBCount       int               `json:"kb_count"`
	DocCount      int               `json:"doc_count"`
	StorageMB     int64             `json:"storage_mb"`
	Limits        TenantUsageLimits `json:"limits"`
}

const (
	ErrCodeInvalidCredentials = "INVALID_CREDENTIALS"
	ErrCodeEmailExists        = "EMAIL_ALREADY_EXISTS"
	ErrCodeWeakPassword       = "WEAK_PASSWORD"
	ErrCodeInvalidAPIKey      = "INVALID_API_KEY"
	ErrCodeAPIKeyRevoked      = "API_KEY_REVOKED"
	ErrCodeAPIKeyExpired      = "API_KEY_EXPIRED"
	ErrCodeAPIKeyInactive     = "API_KEY_INACTIVE"
	ErrCodePermissionDenied   = "PERMISSION_DENIED"
	ErrCodeTenantNotFound     = "TENANT_NOT_FOUND"
	ErrCodeTenantDisabled     = "TENANT_DISABLED"
	ErrCodeQuotaExceeded      = "QUOTA_EXCEEDED"
	ErrCodeTokenExpired       = "TOKEN_EXPIRED"
	ErrCodeTokenInvalid       = "TOKEN_INVALID"
)
