package auth

import (
	"context"
	"errors"
	"log"
	"strconv"
	"time"

	"interview-agents/api/response"
	authpkg "interview-agents/internal/auth"
	"interview-agents/internal/model"
	"interview-agents/internal/repository"
	"interview-agents/internal/service"

	"github.com/cloudwego/hertz/pkg/app"
	"gorm.io/gorm"
)

var (
	apiKeyRepo         *repository.RAGAPIKeyRepository
	apiKeyScopeService *service.APIKeyScopeService
)

// InitAPIKeyHandler 初始化 API Key handler 依赖
func InitAPIKeyHandler(db *gorm.DB) {
	apiKeyRepo = repository.NewRAGAPIKeyRepository(db)
	apiKeyScopeService = service.NewAPIKeyScopeServiceFromDB(db)
}

// ListAPIKeys 获取 API Key 列表
func ListAPIKeys(ctx context.Context, c *app.RequestContext) {
	identity := authpkg.GetIdentity(ctx)
	if identity.UserID == 0 {
		response.Error(ctx, c, 401, "Not authenticated")
		return
	}

	keys, err := apiKeyRepo.ListByTenantID(identity.TenantID)
	if err != nil {
		response.InternalServerError(ctx, c, "Failed to list API keys")
		return
	}

	items := make([]authpkg.APIKeyItem, 0, len(keys))
	for _, key := range keys {
		items = append(items, authpkg.APIKeyItem{
			ID:          key.ID,
			Name:        key.Name,
			AppID:       key.AppID,
			KeyPrefix:   key.KeyPrefix,
			Permissions: authpkg.ExternalAPIKeyPermissions(key.Permissions),
			KBIDs:       authpkg.APIKeyKBIDs(key.Permissions),
			Status:      key.Status,
			LastUsedAt:  formatTime(key.LastUsedAt),
			ExpiresAt:   formatTime(key.ExpiresAt),
			CreatedAt:   key.CreatedAt.Format(time.RFC3339),
		})
	}

	response.Success(ctx, c, map[string]interface{}{
		"items": items,
		"total": len(items),
	})
}

// CreateAPIKey 创建 API Key
func CreateAPIKey(ctx context.Context, c *app.RequestContext) {
	identity := authpkg.GetIdentity(ctx)
	if identity.UserID == 0 {
		response.Error(ctx, c, 401, "Not authenticated")
		return
	}

	var req authpkg.CreateAPIKeyRequest
	if err := c.BindAndValidate(&req); err != nil {
		response.BadRequest(ctx, c, "Invalid request: "+err.Error())
		return
	}
	permissions, kbIDs, err := apiKeyScopeService.Validate(identity.TenantID, req.Permissions, req.KBIDs)
	if err != nil {
		writeAPIKeyScopeError(ctx, c, err)
		return
	}

	// 生成 API Key
	key, keyHash, keyPrefix, err := authpkg.GenerateAPIKey()
	if err != nil {
		log.Printf("[Auth] Generate API key failed: %v", err)
		response.InternalServerError(ctx, c, "Failed to generate API key")
		return
	}

	// 计算过期时间
	var expiresAt *time.Time
	if req.ExpiresIn > 0 {
		t := time.Now().Add(time.Duration(req.ExpiresIn) * time.Second)
		expiresAt = &t
	}

	// 创建记录
	apiKey := &model.RAGAPIKey{
		TenantID:    identity.TenantID,
		UserID:      uint64(identity.UserID),
		AppID:       req.AppID,
		KeyHash:     keyHash,
		KeyPrefix:   keyPrefix,
		Name:        req.Name,
		Permissions: authpkg.EncodeAPIKeyPermissions(permissions, kbIDs),
		Status:      "active",
		ExpiresAt:   expiresAt,
	}

	if err := apiKeyRepo.Create(apiKey); err != nil {
		log.Printf("[Auth] Create API key failed: %v", err)
		response.InternalServerError(ctx, c, "Failed to create API key")
		return
	}

	log.Printf("[Auth] API key created: id=%d, app_id=%s, tenant_id=%d", apiKey.ID, req.AppID, identity.TenantID)

	response.Success(ctx, c, authpkg.CreateAPIKeyResponse{
		ID:          apiKey.ID,
		Name:        apiKey.Name,
		AppID:       apiKey.AppID,
		Key:         key, // 只在创建时返回明文
		KeyPrefix:   keyPrefix,
		Permissions: permissions,
		KBIDs:       kbIDs,
		Status:      apiKey.Status,
		ExpiresAt:   formatTime(apiKey.ExpiresAt),
		CreatedAt:   apiKey.CreatedAt.Format(time.RFC3339),
	})
}

// UpdateAPIKey 更新 API Key
func UpdateAPIKey(ctx context.Context, c *app.RequestContext) {
	identity := authpkg.GetIdentity(ctx)
	if identity.UserID == 0 {
		response.Error(ctx, c, 401, "Not authenticated")
		return
	}

	id, err := parseUintParam(c, "id")
	if err != nil {
		response.BadRequest(ctx, c, "Invalid API key ID")
		return
	}

	var req authpkg.UpdateAPIKeyRequest
	if err := c.BindAndValidate(&req); err != nil {
		response.BadRequest(ctx, c, "Invalid request: "+err.Error())
		return
	}

	apiKey, err := apiKeyRepo.GetByID(id)
	if err != nil {
		response.Error(ctx, c, 404, "API key not found")
		return
	}

	// 检查权限
	if apiKey.TenantID != identity.TenantID {
		response.Error(ctx, c, 403, "Access denied")
		return
	}

	// 更新字段
	if req.Name != "" {
		apiKey.Name = req.Name
	}
	if req.Permissions != nil || req.KBIDs != nil {
		externalPermissions := authpkg.ExternalAPIKeyPermissions(apiKey.Permissions)
		kbIDs := authpkg.APIKeyKBIDs(apiKey.Permissions)
		if req.Permissions != nil {
			externalPermissions = req.Permissions
		}
		if req.KBIDs != nil {
			kbIDs = req.KBIDs
		}
		validatedPermissions, validatedKBIDs, scopeErr := apiKeyScopeService.Validate(identity.TenantID, externalPermissions, kbIDs)
		if scopeErr != nil {
			writeAPIKeyScopeError(ctx, c, scopeErr)
			return
		}
		apiKey.Permissions = authpkg.EncodeAPIKeyPermissions(validatedPermissions, validatedKBIDs)
	}

	if err := apiKeyRepo.Update(apiKey); err != nil {
		response.InternalServerError(ctx, c, "Failed to update API key")
		return
	}

	response.Success(ctx, c, authpkg.APIKeyItem{
		ID:          apiKey.ID,
		Name:        apiKey.Name,
		AppID:       apiKey.AppID,
		KeyPrefix:   apiKey.KeyPrefix,
		Permissions: authpkg.ExternalAPIKeyPermissions(apiKey.Permissions),
		KBIDs:       authpkg.APIKeyKBIDs(apiKey.Permissions),
		Status:      apiKey.Status,
		LastUsedAt:  formatTime(apiKey.LastUsedAt),
		ExpiresAt:   formatTime(apiKey.ExpiresAt),
		CreatedAt:   apiKey.CreatedAt.Format(time.RFC3339),
	})
}

// DeleteAPIKey 吊销 API Key
func DeleteAPIKey(ctx context.Context, c *app.RequestContext) {
	identity := authpkg.GetIdentity(ctx)
	if identity.UserID == 0 {
		response.Error(ctx, c, 401, "Not authenticated")
		return
	}

	id, err := parseUintParam(c, "id")
	if err != nil {
		response.BadRequest(ctx, c, "Invalid API key ID")
		return
	}

	apiKey, err := apiKeyRepo.GetByID(id)
	if err != nil {
		response.Error(ctx, c, 404, "API key not found")
		return
	}

	// 检查权限
	if apiKey.TenantID != identity.TenantID {
		response.Error(ctx, c, 403, "Access denied")
		return
	}

	if err := apiKeyRepo.Delete(id); err != nil {
		response.InternalServerError(ctx, c, "Failed to revoke API key")
		return
	}

	log.Printf("[Auth] API key revoked: id=%d, tenant_id=%d", id, identity.TenantID)

	response.Success(ctx, c, map[string]string{"message": "API key revoked"})
}

// 辅助函数

// RotateAPIKey 轮换现有 API Key 的密钥材料并保持权限范围。
func RotateAPIKey(ctx context.Context, c *app.RequestContext) {
	identity := authpkg.GetIdentity(ctx)
	if identity.UserID == 0 {
		response.Error(ctx, c, 401, "Not authenticated")
		return
	}

	id, err := parseUintParam(c, "id")
	if err != nil {
		response.BadRequest(ctx, c, "Invalid API key ID")
		return
	}

	apiKey, err := apiKeyRepo.GetByIDForTenant(identity.TenantID, id)
	if err != nil {
		response.Error(ctx, c, 404, "API key not found")
		return
	}

	if apiKey.Status != "active" {
		response.Error(ctx, c, 400, "API key is not active")
		return
	}

	key, keyHash, keyPrefix, err := authpkg.GenerateAPIKey()
	if err != nil {
		log.Printf("[Auth] Generate rotated API key failed: %v", err)
		response.InternalServerError(ctx, c, "Failed to generate API key")
		return
	}

	apiKey.KeyHash = keyHash
	apiKey.KeyPrefix = keyPrefix

	if err := apiKeyRepo.Update(apiKey); err != nil {
		log.Printf("[Auth] Rotate API key failed: id=%d tenant_id=%d err=%v", id, identity.TenantID, err)
		response.InternalServerError(ctx, c, "Failed to rotate API key")
		return
	}

	log.Printf("[Auth] API key rotated: id=%d, tenant_id=%d", id, identity.TenantID)

	response.Success(ctx, c, authpkg.RotateAPIKeyResponse{
		ID:          apiKey.ID,
		Key:         key,
		KeyPrefix:   keyPrefix,
		CreatedAt:   apiKey.CreatedAt.Format(time.RFC3339),
		Permissions: authpkg.ExternalAPIKeyPermissions(apiKey.Permissions),
		KBIDs:       authpkg.APIKeyKBIDs(apiKey.Permissions),
	})
}

func writeAPIKeyScopeError(ctx context.Context, c *app.RequestContext, err error) {
	switch {
	case errors.Is(err, service.ErrAPIKeyScopeInvalid):
		response.BadRequest(ctx, c, "permissions only supports retrieve and kb_ids must contain 1 to 10 positive IDs")
	case errors.Is(err, service.ErrAPIKeyScopeNotFound):
		response.Error(ctx, c, 404, "Knowledge base not found")
	case errors.Is(err, service.ErrAPIKeyScopeForbidden):
		response.Error(ctx, c, 403, "Permission denied")
	default:
		response.InternalServerError(ctx, c, "Failed to validate API key knowledge base scope")
	}
}

func parseUintParam(c *app.RequestContext, name string) (uint64, error) {
	val := c.Param(name)
	return strconv.ParseUint(val, 10, 64)
}

func formatTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.RFC3339)
}
