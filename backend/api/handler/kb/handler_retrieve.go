package kb

import (
	"context"
	"errors"
	"strings"
	"time"

	"interview-agents/api/response"
	authpkg "interview-agents/internal/auth"
	retrievalapp "interview-agents/internal/contexts/retrieval/application"
	online "interview-agents/internal/contexts/retrieval/application/online"
	retrievaldomain "interview-agents/internal/contexts/retrieval/domain"
	"interview-agents/internal/model"
	"interview-agents/internal/observability/metrics"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/google/uuid"
)

func Retrieve(ctx context.Context, c *app.RequestContext) {
	retrieveWithScope(ctx, c, nil)
}

// RetrieveAuthorized 复用公开接口已校验的知识库范围。
func RetrieveAuthorized(ctx context.Context, c *app.RequestContext, scope retrievalapp.AuthorizedRetrieveScope) {
	retrieveWithScope(ctx, c, &scope)
}

func retrieveWithScope(ctx context.Context, c *app.RequestContext, scope *retrievalapp.AuthorizedRetrieveScope) {
	requestID := uuid.New().String()
	metricsStartedAt := time.Now()
	metricsStatus := "success"
	metricsErrorCode := "none"
	metricsResultCount := 0
	defer func() {
		metrics.ObserveRetrieve(time.Since(metricsStartedAt), metricsStatus, metricsErrorCode, metricsResultCount)
	}()

	identity, ok := authpkg.GetIdentityOk(ctx)
	if !ok || identity.UserID == 0 || identity.TenantID == 0 {
		metricsStatus = "error"
		metricsErrorCode = "unauthorized"
		response.Unauthorized(ctx, c, "Authorization token is required")
		return
	}
	userID := identity.UserID
	if !allowRetrieveForUser(userID) {
		metricsStatus = "error"
		metricsErrorCode = "rate_limit_exceeded"
		response.Error(ctx, c, 429, "retrieve rate limit exceeded")
		return
	}

	var req retrieveRequest
	if err := c.BindAndValidate(&req); err != nil {
		metricsStatus = "error"
		metricsErrorCode = "invalid_param"
		response.BadRequest(ctx, c, "Invalid request: "+err.Error())
		return
	}
	req.Query = strings.TrimSpace(req.Query)
	if req.Query == "" {
		metricsStatus = "error"
		metricsErrorCode = "invalid_param"
		response.BadRequest(ctx, c, "query is required")
		return
	}

	profile, filter, err := retrievaldomain.ResolveSearchPolicy(req.StrategyProfile, req.MetadataFilter)
	if err != nil {
		metricsStatus, metricsErrorCode = "error", "invalid_param"
		response.BadRequest(ctx, c, err.Error())
		return
	}
	mode, _, err := retrievaldomain.ResolveRetrievalMode(profile, req.RetrievalMode)
	if err != nil {
		metricsStatus, metricsErrorCode = "error", "invalid_request"
		response.ErrorWithData(ctx, c, 400, err.Error(), map[string]any{"error_code": "invalid_request"})
		return
	}
	if scope == nil {
		ids := req.KBIDs
		if req.KBID != 0 {
			ids = append(ids, req.KBID)
		}
		authorized, err := retrievalapp.ProductionRetrieveAuthorizer().Authorize(ctx, ids)
		if err != nil {
			metricsStatus = "error"
			metricsErrorCode = "authorization_failed"
			switch {
			case errors.Is(err, retrievalapp.ErrRetrieveIdentity):
				response.Unauthorized(ctx, c, err.Error())
			case errors.Is(err, retrievalapp.ErrRetrieveForbidden):
				response.Forbidden(ctx, c, err.Error())
			default:
				response.Error(ctx, c, 503, "知识库授权服务不可用")
			}
			return
		}
		scope = &authorized
	}
	kbIDs := scope.KBIDs()
	if len(kbIDs) == 0 {
		response.Success(ctx, c, retrieveResponse{Meta: timingMeta(c, metricsStartedAt, retrievalapp.SearchMetrics{}), StrategyProfile: profile.Name, RequestID: requestID, Items: []retrieveItem{}})
		return
	}

	platform := model.KBRetrieveLog{}
	enrichRetrieveLogWithPlatformContext(ctx, c, &platform, "allowed")
	out := online.Retrieve(ctx, online.Request{Query: req.Query, RetrievalMode: req.RetrievalMode, EnableTreeNavigation: req.EnableTreeNavigation, TopK: req.TopK, Debug: req.Debug || queryFlag(c, "debug", "trace", "include_debug"), ForceRefresh: req.ForceRefresh || queryFlag(c, "force_refresh"), DisableCache: req.DisableCache || queryFlag(c, "disable_cache"), Platform: platform}, *scope, profile, filter, mode, requestID)
	metricsStatus, metricsErrorCode = out.Status, out.Reason
	if out.Err != nil {
		switch out.Reason {
		case "rag_disabled", "milvus_not_initialized", "retriever_not_initialized":
			response.Error(ctx, c, 503, out.Err.Error())
		default:
			response.ErrorFromErr(ctx, c, out.Err)
		}
		return
	}
	metricsResultCount = len(out.Items)
	response.Success(ctx, c, retrieveResponse{Meta: timingMeta(c, metricsStartedAt, out.Metrics), StrategyProfile: profile.Name, RequestID: requestID, Items: out.Items, EvidenceGateResult: out.Metrics.EvidenceGateResult, CitationCheck: out.CitationCheck, Refusal: out.Refusal})
}
func queryFlag(c *app.RequestContext, keys ...string) bool {
	for _, k := range keys {
		switch strings.ToLower(strings.TrimSpace(string(c.Query(k)))) {
		case "true", "1", "yes", "on":
			return true
		}
	}
	return false
}
func enrichRetrieveLogWithPlatformContext(ctx context.Context, c *app.RequestContext, entry *model.KBRetrieveLog, permissionResult string) {
	if entry == nil {
		return
	}

	identity := authpkg.GetIdentity(ctx)
	if identity.TenantID > 0 {
		entry.TenantID = identity.TenantID
	}
	if identity.AppID != "" {
		entry.AppID = identity.AppID
	}
	if identity.APIKeyID > 0 {
		entry.APIKeyID = identity.APIKeyID
	}
	if identity.AuthType != "" {
		entry.AuthType = string(identity.AuthType)
	}
	if identity.IsLegacy {
		entry.IsLegacy = true
	}

	if tenantID, ok := c.Get("tenant_id"); ok && entry.TenantID == 0 {
		switch v := tenantID.(type) {
		case uint64:
			entry.TenantID = v
		case uint:
			entry.TenantID = uint64(v)
		case int:
			if v > 0 {
				entry.TenantID = uint64(v)
			}
		}
	}
	if appID, ok := c.Get("app_id"); ok && entry.AppID == "" {
		if v, ok := appID.(string); ok {
			entry.AppID = v
		}
	}
	if apiKeyID, ok := c.Get("api_key_id"); ok && entry.APIKeyID == 0 {
		switch v := apiKeyID.(type) {
		case uint64:
			entry.APIKeyID = v
		case uint:
			entry.APIKeyID = uint64(v)
		case int:
			if v > 0 {
				entry.APIKeyID = uint64(v)
			}
		}
	}
	if authType, ok := c.Get("auth_type"); ok && entry.AuthType == "" {
		if v, ok := authType.(string); ok {
			entry.AuthType = v
		}
	}
	if isLegacy, ok := c.Get("is_legacy"); ok && !entry.IsLegacy {
		if v, ok := isLegacy.(bool); ok {
			entry.IsLegacy = v
		}
	}

	if permissionResult != "" {
		entry.PermissionResult = permissionResult
	}

	path := string(c.Path())
	switch {
	case strings.HasPrefix(path, "/v1/retrieve"):
		entry.SourceAPI = "v1"
	case path != "":
		entry.SourceAPI = "legacy_kb"
	}
}
