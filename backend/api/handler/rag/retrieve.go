package rag

import (
	"context"
	"errors"
	retrievalapp "interview-agents/internal/contexts/retrieval/application"
	retrievaldomain "interview-agents/internal/contexts/retrieval/domain"
	"log"
	"strings"
	"time"

	kb "interview-agents/api/handler/kb"
	"interview-agents/api/response"
	auth "interview-agents/internal/auth"
	"interview-agents/internal/repository"
	"interview-agents/internal/service"

	"github.com/cloudwego/hertz/pkg/app"
)

// RAGRetrieveRequest is the v1 public API request contract.
type RAGRetrieveRequest struct {
	RetrievalMode        string                              `json:"retrieval_mode"`
	AppID                string                              `json:"app_id"`
	KBID                 uint64                              `json:"kb_id"`
	KBIDs                []uint64                            `json:"kb_ids"`
	Query                string                              `json:"query" binding:"required"`
	TopK                 int                                 `json:"top_k"`
	EnableTreeNavigation *bool                               `json:"enable_tree_navigation"`
	StrategyProfile      string                              `json:"strategy_profile"`
	MetadataFilter       retrievaldomain.MetadataFilterInput `json:"metadata_filter"`
}

// RAGRetrieveResponse is the v1 public API response contract.
type RAGRetrieveResponse struct {
	StrategyProfile string            `json:"strategy_profile,omitempty"`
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
	// internalAgentAPIKeyID 为内置 Agent 检索日志提供稳定的内部作用域，不对应数据库 API Key。
	internalAgentAPIKeyID uint64 = ^uint64(0)
)

var (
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
	if _, ok := authorizeRequested(ctx, c, scope); !ok {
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

// Retrieve is the v1 public API handler for RAG retrieval.
// 已认证身份来自上下文，独立调用方可提交签名凭证或 API Key。
func Retrieve(ctx context.Context, c *app.RequestContext) {
	retrieveWith(ctx, c, kb.RetrieveAuthorized)
}
func retrieveWith(ctx context.Context, c *app.RequestContext, next func(context.Context, *app.RequestContext, retrievalapp.AuthorizedRetrieveScope)) {
	authStarted := time.Now()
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

	if _, _, err := retrievaldomain.ResolveRetrievalMode(retrievaldomain.StrategyProfileSpec{}, req.RetrievalMode); err != nil {
		writeRAGError(ctx, c, 400, "invalid_request", err.Error())
		return
	}
	if _, _, err := retrievaldomain.ResolveSearchPolicy(req.StrategyProfile, req.MetadataFilter); err != nil {
		response.BadRequest(ctx, c, err.Error())
		return
	}
	identity, authenticated := auth.GetIdentityOk(ctx)
	if !authenticated {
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

	if identity == nil {
		response.Unauthorized(ctx, c, "Authentication required")
		return
	}
	switch identity.AuthType {
	case auth.AuthTypeJWT, auth.AuthTypeAPIKey, auth.AuthTypeInternalAgent:
	default:
		response.Unauthorized(ctx, c, "Authentication required")
		return
	}
	scope, ok := authorizeRequested(ctx, c, resolveRequestedKBIDs(req))
	if !ok {
		return
	}
	req.AppID = identity.AppID
	if identity.AuthType == auth.AuthTypeAPIKey {
		repo := getAPIKeyRepo()
		if repo == nil {
			writeRAGError(ctx, c, 503, auth.ErrCodeAPIKeyInactive, "API key service is unavailable")
			return
		}
		if err := repo.UpdateLastUsed(identity.APIKeyID); err != nil {
			log.Printf("[Auth] 更新 API Key 使用时间失败: %v", err)
		}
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

	if string(c.GetHeader("X-RAG-Timing")) == "1" {
		c.Set("retrieve_auth_ms", time.Since(authStarted).Milliseconds())
	}
	next(ctx, c, scope)
}

func authorizeRequested(ctx context.Context, c *app.RequestContext, ids []uint64) (retrievalapp.AuthorizedRetrieveScope, bool) {
	if len(ids) == 0 {
		response.BadRequest(ctx, c, "kb_id or kb_ids is required")
		return retrievalapp.AuthorizedRetrieveScope{}, false
	}
	scope, err := retrievalapp.ProductionRetrieveAuthorizer().Authorize(ctx, ids)
	switch {
	case err == nil:
		return scope, true
	case errors.Is(err, retrievalapp.ErrRetrieveForbidden):
		writeRAGError(ctx, c, 403, auth.ErrCodePermissionDenied, err.Error())
	case errors.Is(err, retrievalapp.ErrRetrieveIdentity):
		response.Unauthorized(ctx, c, err.Error())
	default:
		response.Error(ctx, c, 503, "知识库授权服务不可用")
	}
	return scope, false
}
