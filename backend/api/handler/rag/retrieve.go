package rag

import (
	"context"
	"errors"
	"log"
	"os"
	"strings"
	"time"

	kb "interview-agents/api/handler/kb"
	"interview-agents/api/response"
	auth "interview-agents/internal/auth"
	"interview-agents/internal/repository"
	"interview-agents/internal/service"

	"github.com/cloudwego/hertz/pkg/app"
	"gorm.io/gorm"
)

// RAGRetrieveRequest is the v1 public API request contract.
type RAGRetrieveRequest struct {
	AppID           string                 `json:"app_id"`
	KBID            uint64                 `json:"kb_id"`
	KBIDs           []uint64               `json:"kb_ids"`
	Query           string                 `json:"query" binding:"required"`
	TopK            int                    `json:"top_k"`
	StrategyProfile string                 `json:"strategy_profile"`
	MetadataFilter  map[string]interface{} `json:"metadata_filter"`
}

// RAGRetrieveResponse is the v1 public API response contract.
type RAGRetrieveResponse struct {
	RequestID       string            `json:"request_id"`
	Items           []RAGRetrieveItem `json:"items"`
	StrategyVersion string            `json:"strategy_version"`
	RequestCost     RAGRequestCost    `json:"request_cost"`
}

// RAGRetrieveItem represents a single retrieval result in the v1 API.
type RAGRetrieveItem struct {
	Content  string      `json:"content"`
	Score    float64     `json:"score"`
	Citation RAGCitation `json:"citation"`
	Source   RAGSource   `json:"source"`
}

// RAGCitation contains citation information for a retrieval result.
type RAGCitation struct {
	KBID       uint64 `json:"kb_id"`
	DocumentID uint64 `json:"document_id"`
	ChunkID    string `json:"chunk_id"`
	FileName   string `json:"file_name"`
	ChunkIndex int    `json:"chunk_index"`
}

// RAGSource contains source metadata for a retrieval result.
type RAGSource struct {
	Route            string `json:"route"`
	Collection       string `json:"collection"`
	RetrieverVersion string `json:"retriever_version"`
}

// RAGRequestCost contains cost information for the request.
type RAGRequestCost struct {
	EstimatedCost float64 `json:"estimated_cost"`
}

const (
	systemTenantID uint64 = 1
	systemUserID   uint   = 1
	// internalAgentAPIKeyID 为内置 Agent 检索日志提供稳定的内部作用域，不对应数据库 API Key。
	internalAgentAPIKeyID uint64 = ^uint64(0)
)

var (
	kbTenantRepo             *repository.KBTenantRepository
	kbPermService            *service.KBPermissionService
	consumeDailyAPICallQuota = service.ConsumeDailyAPICallQuota
	internalAgentJWTManager  *auth.JWTManager
)

// SetInternalAgentJWTManager 注入内置 Agent 短期凭证管理器。
func SetInternalAgentJWTManager(manager *auth.JWTManager) {
	internalAgentJWTManager = manager
}

type issueInternalAgentTokenRequest struct {
	KBIDs []uint64 `json:"kb_ids"`
}

// IssueInternalAgentToken 为当前登录用户签发仅供内置 Pi Agent 使用的短期凭证。
func IssueInternalAgentToken(ctx context.Context, c *app.RequestContext) {
	identity, ok := auth.GetIdentityOk(ctx)
	if !ok || identity.AuthType != auth.AuthTypeJWT || identity.TenantID == 0 || identity.UserID == 0 {
		writeRAGError(ctx, c, 401, auth.ErrCodeInvalidAPIKey, "Authenticated user is required")
		return
	}
	if internalAgentJWTManager == nil {
		writeRAGError(ctx, c, 503, auth.ErrCodeAPIKeyInactive, "Internal Agent token service is unavailable")
		return
	}
	var req issueInternalAgentTokenRequest
	if err := c.BindAndValidate(&req); err != nil {
		response.BadRequest(ctx, c, "Invalid request: "+err.Error())
		return
	}
	scope := resolveRequestedKBIDs(RAGRetrieveRequest{KBIDs: req.KBIDs})
	if len(scope) == 0 {
		response.BadRequest(ctx, c, "kb_ids is required")
		return
	}
	if !authorizeRetrieveKBIDs(ctx, c, identity.TenantID, RAGRetrieveRequest{KBIDs: scope}, true) {
		return
	}
	token, err := internalAgentJWTManager.GenerateInternalAgentToken(uint64(identity.UserID), identity.TenantID, identity.Role, scope, 5*time.Minute)
	if err != nil {
		writeRAGError(ctx, c, 500, auth.ErrCodeAPIKeyInactive, "Failed to issue Internal Agent token")
		return
	}
	response.Success(ctx, c, map[string]interface{}{
		"token": token, "token_type": "Bearer", "expires_in": 300, "kb_ids": scope,
	})
}

func containsUint64(values []uint64, expected uint64) bool {
	for _, value := range values {
		if value == expected {
			return true
		}
	}
	return false
}

func internalAgentIdentity(token string) (*auth.Identity, bool) {
	if internalAgentJWTManager == nil {
		return nil, false
	}
	claims, err := internalAgentJWTManager.ValidateInternalAgentToken(token)
	if err != nil {
		return nil, false
	}
	return &auth.Identity{
		AuthType: auth.AuthTypeInternalAgent, TenantID: claims.TenantID, UserID: uint(claims.UserID),
		Role: claims.Role, AppID: claims.AppID, APIKeyID: internalAgentAPIKeyID,
		Permissions: claims.Permissions, KBIDs: claims.KBIDs,
	}, true
}

func writeRAGError(ctx context.Context, c *app.RequestContext, status int, code string, message string) {
	response.ErrorWithData(ctx, c, status, message, map[string]interface{}{"error_code": code})
}

func getAPIKeyRepo() *repository.RAGAPIKeyRepository {
	db := repository.GetDB()
	if db == nil {
		return nil
	}
	return repository.NewRAGAPIKeyRepository(db)
}

func initRetrieveDependencies() bool {
	db := repository.GetDB()
	if db == nil {
		return false
	}
	if kbTenantRepo == nil {
		kbTenantRepo = repository.NewKBTenantRepository(db)
	}
	if kbPermService == nil {
		kbPermService = service.NewKBPermissionService(
			repository.NewRAGTenantKBPermissionRepository(db),
		)
	}
	return true
}

func setIdentityContext(ctx context.Context, c *app.RequestContext, identity *auth.Identity) context.Context {
	ctx = auth.WithIdentity(ctx, identity)
	c.Set("auth_type", string(identity.AuthType))
	c.Set("user_id", identity.UserID)
	c.Set("role", identity.Role)
	c.Set("tenant_id", identity.TenantID)
	c.Set("app_id", identity.AppID)
	c.Set("api_key_id", identity.APIKeyID)
	c.Set("is_legacy", identity.IsLegacy)
	return ctx
}

func resolveRequestedKBIDs(req RAGRetrieveRequest) []uint64 {
	ids := make([]uint64, 0, len(req.KBIDs)+1)
	seen := make(map[uint64]struct{}, len(req.KBIDs)+1)

	for _, kbID := range req.KBIDs {
		if kbID == 0 {
			continue
		}
		if _, ok := seen[kbID]; ok {
			continue
		}
		seen[kbID] = struct{}{}
		ids = append(ids, kbID)
	}

	if req.KBID > 0 {
		if _, ok := seen[req.KBID]; !ok {
			ids = append(ids, req.KBID)
		}
	}

	return ids
}

func authorizeRetrieveKBIDs(ctx context.Context, c *app.RequestContext, tenantID uint64, req RAGRetrieveRequest, requireTenantPermission bool) bool {
	if tenantID == 0 {
		response.Error(ctx, c, 401, "Authentication required")
		return false
	}
	if !initRetrieveDependencies() {
		response.Error(ctx, c, 500, "Database is not initialized")
		return false
	}

	requestedKBIDs := resolveRequestedKBIDs(req)
	if len(requestedKBIDs) == 0 {
		response.BadRequest(ctx, c, "kb_id or kb_ids is required")
		return false
	}

	for _, kbID := range requestedKBIDs {
		if _, err := kbTenantRepo.GetByIDForTenant(tenantID, kbID); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				response.Error(ctx, c, 404, "Knowledge base not found")
				return false
			}
			response.Error(ctx, c, 500, "Failed to validate knowledge base access")
			return false
		}

		if requireTenantPermission {
			allowed, err := kbPermService.CheckPermission(tenantID, kbID, "read")
			if err != nil {
				response.Error(ctx, c, 500, "Failed to validate knowledge base permission")
				return false
			}
			if !allowed {
				response.Error(ctx, c, 403, "Permission denied")
				return false
			}
		}
	}

	return true
}

// legacyAppIDEnvKey 是控制 legacy app_id 白名单的环境变量名（SEC-03）。
// 未配置或为空时，legacy 认证路径被完全禁用，任何 app_id 均被拒绝，避免硬编码白名单导致的安全降级。
const legacyAppIDEnvKey = "RAG_LEGACY_APP_IDS"

// getLegacyAppIDs 从环境变量 RAG_LEGACY_APP_IDS 解析 legacy app_id 白名单（SEC-03）。
// 逗号分隔，自动 trim 空格并忽略空段。未配置或为空时返回 nil，表示 legacy 路径禁用。
func getLegacyAppIDs() []string {
	raw := os.Getenv(legacyAppIDEnvKey)
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	ids := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		ids = append(ids, p)
	}
	if len(ids) == 0 {
		return nil
	}
	return ids
}

// isLegacyAppID 判断 app_id 是否在 legacy 白名单中（SEC-03）。
// 白名单未配置时返回 false（legacy 路径被禁用，不允许静默降级放行）。
func isLegacyAppID(appID string) bool {
	if appID == "" {
		return false
	}
	for _, id := range getLegacyAppIDs() {
		if id == appID {
			return true
		}
	}
	return false
}

// Retrieve is the v1 public API handler for RAG retrieval.
// Auth priority: API Key (header) > JWT (header) > Legacy app_id (body).
func Retrieve(ctx context.Context, c *app.RequestContext) {
	var req RAGRetrieveRequest
	if err := c.BindAndValidate(&req); err != nil {
		response.BadRequest(ctx, c, "Invalid request: "+err.Error())
		return
	}

	req.Query = strings.TrimSpace(req.Query)
	if req.Query == "" {
		response.BadRequest(ctx, c, "query is required")
		return
	}

	identity := auth.GetIdentity(ctx)
	if identity.AuthType == "" {
		authHeader := string(c.GetHeader("Authorization"))
		if strings.HasPrefix(authHeader, "Bearer ") {
			token := strings.TrimPrefix(authHeader, "Bearer ")
			if agentIdentity, valid := internalAgentIdentity(token); valid {
				identity = agentIdentity
				ctx = setIdentityContext(ctx, c, identity)
			} else {
				if !auth.ValidateAPIKeyFormat(token) {
					writeRAGError(ctx, c, 401, auth.ErrCodeInvalidAPIKey, "Invalid API key")
					return
				}
				apiKeyRepo := getAPIKeyRepo()
				if apiKeyRepo == nil {
					writeRAGError(ctx, c, 503, auth.ErrCodeAPIKeyInactive, "API key service is unavailable")
					return
				}
				keyHash := auth.HashAPIKey(token)
				apiKey, err := apiKeyRepo.GetByKeyHash(keyHash)
				if err != nil {
					writeRAGError(ctx, c, 401, auth.ErrCodeInvalidAPIKey, "Invalid API key")
					return
				}
				if apiKey.Status == "revoked" {
					writeRAGError(ctx, c, 401, auth.ErrCodeAPIKeyRevoked, "API key is revoked")
					return
				}
				if apiKey.Status != "active" {
					writeRAGError(ctx, c, 401, auth.ErrCodeAPIKeyInactive, "API key is inactive")
					return
				}
				if auth.IsAPIKeyExpired(apiKey.ExpiresAt) {
					writeRAGError(ctx, c, 401, auth.ErrCodeAPIKeyExpired, "API key is expired")
					return
				}

				identity = &auth.Identity{
					AuthType:    auth.AuthTypeAPIKey,
					TenantID:    apiKey.TenantID,
					UserID:      uint(apiKey.UserID),
					Role:        "member",
					AppID:       apiKey.AppID,
					APIKeyID:    apiKey.ID,
					Permissions: auth.ParsePermissions(apiKey.Permissions),
				}
				ctx = setIdentityContext(ctx, c, identity)
			}
		}
	}

	switch identity.AuthType {
	case auth.AuthTypeAPIKey:
		req.AppID = identity.AppID
		ctx = setIdentityContext(ctx, c, identity)
		requestedKBIDs := resolveRequestedKBIDs(req)
		if !auth.HasAPIKeyPermission(identity.Permissions, "retrieve") {
			writeRAGError(ctx, c, 403, auth.ErrCodePermissionDenied, "API key does not allow retrieve")
			return
		}
		for _, kbID := range requestedKBIDs {
			if !auth.HasAPIKeyKBReadScope(identity.Permissions, kbID) {
				writeRAGError(ctx, c, 403, auth.ErrCodePermissionDenied, "API key does not allow this knowledge base")
				return
			}
		}
		if !authorizeRetrieveKBIDs(ctx, c, identity.TenantID, req, false) {
			return
		}
		apiKeyRepo := getAPIKeyRepo()
		if apiKeyRepo == nil {
			writeRAGError(ctx, c, 503, auth.ErrCodeAPIKeyInactive, "API key service is unavailable")
			return
		}
		if err := apiKeyRepo.UpdateLastUsed(identity.APIKeyID); err != nil {
			log.Printf("[Auth] update API key last_used_at failed: id=%d err=%v", identity.APIKeyID, err)
		}

	case auth.AuthTypeJWT:
		if req.AppID == "" {
			req.AppID = identity.AppID
		}
		ctx = setIdentityContext(ctx, c, identity)
		if !authorizeRetrieveKBIDs(ctx, c, identity.TenantID, req, true) {
			return
		}

	case auth.AuthTypeInternalAgent:
		req.AppID = identity.AppID
		for _, kbID := range resolveRequestedKBIDs(req) {
			if !containsUint64(identity.KBIDs, kbID) {
				writeRAGError(ctx, c, 403, auth.ErrCodePermissionDenied, "Internal Agent token does not allow this knowledge base")
				return
			}
		}
		ctx = setIdentityContext(ctx, c, identity)
		if !authorizeRetrieveKBIDs(ctx, c, identity.TenantID, req, true) {
			return
		}

	case auth.AuthTypeLegacyAppID, "":
		if req.AppID == "" {
			// 无 app_id 且无其他认证，统一返回 401，避免静默降级（SEC-03）
			response.Error(ctx, c, 401, "Authentication required")
			return
		}
		if !isLegacyAppID(req.AppID) {
			// app_id 不在白名单或白名单未配置，返回 401 拒绝（SEC-03）
			response.Error(ctx, c, 401, "Invalid app_id")
			return
		}

		identity = &auth.Identity{
			AuthType: auth.AuthTypeLegacyAppID,
			TenantID: systemTenantID,
			UserID:   systemUserID,
			Role:     "member",
			AppID:    req.AppID,
			IsLegacy: true,
		}
		ctx = setIdentityContext(ctx, c, identity)
		log.Printf("[Auth] Legacy app_id=%s, deprecated after Phase 2", req.AppID)
		if !authorizeRetrieveKBIDs(ctx, c, identity.TenantID, req, true) {
			return
		}

	default:
		response.Error(ctx, c, 401, "Authentication required")
		return
	}

	if err := consumeDailyAPICallQuota(identity.TenantID); err != nil {
		writeRAGError(ctx, c, 429, auth.ErrCodeQuotaExceeded, "API call quota exceeded")
		return
	}

	log.Printf(
		"[RAG Public API] source_api=v1 auth_type=%s tenant_id=%d app_id=%s query=%q top_k=%d",
		identity.AuthType,
		identity.TenantID,
		req.AppID,
		req.Query,
		req.TopK,
	)

	kb.Retrieve(ctx, c)
}
