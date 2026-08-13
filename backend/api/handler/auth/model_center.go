package auth

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"
	"gorm.io/gorm"
	"interview-agents/api/response"
	authpkg "interview-agents/internal/auth"
	"interview-agents/internal/model"
	"interview-agents/internal/service"
)

var modelCenterService *service.ModelCenterService
var modelCenterJWTManager *authpkg.JWTManager

func SetModelCenterJWTManager(manager *authpkg.JWTManager) { modelCenterJWTManager = manager }

func InitModelCenterHandler(db *gorm.DB) error {
	cipher, err := service.NewModelCredentialCipher([]byte(os.Getenv("MODEL_CREDENTIAL_ENCRYPTION_KEY")))
	if err != nil {
		return err
	}
	modelCenterService = service.NewModelCenterService(db, cipher)
	return nil
}

func modelIdentity(ctx context.Context) (uint64, uint64, bool) {
	identity, ok := authpkg.GetIdentityOk(ctx)
	if !ok || identity.UserID == 0 || identity.TenantID == 0 {
		return 0, 0, false
	}
	return identity.TenantID, uint64(identity.UserID), true
}
func writeModelError(ctx context.Context, c *app.RequestContext, err error) {
	switch {
	case errors.Is(err, service.ErrModelCenterInvalid):
		response.BadRequest(ctx, c, err.Error())
	case errors.Is(err, service.ErrModelCenterNotFound):
		response.NotFound(ctx, c, err.Error())
	case errors.Is(err, service.ErrModelTestFailed):
		response.Error(ctx, c, 502, err.Error())
	case errors.Is(err, service.ErrModelCenterInUse):
		response.Error(ctx, c, 409, "模型正在被业务场景使用，请先更换场景模型")
	default:
		response.InternalServerError(ctx, c, "模型中心操作失败")
	}
}

func requireModelCenter(ctx context.Context, c *app.RequestContext) bool {
	if modelCenterService != nil {
		return true
	}
	response.Error(ctx, c, 503, "模型中心尚未配置加密密钥")
	return false
}

type providerRequest struct {
	Name     string `json:"name"`
	Provider string `json:"provider"`
	BaseURL  string `json:"base_url"`
	APIKey   string `json:"api_key"`
}

func ListModelProviders(ctx context.Context, c *app.RequestContext) {
	if !requireModelCenter(ctx, c) {
		return
	}
	tenant, user, ok := modelIdentity(ctx)
	if !ok {
		response.Unauthorized(ctx, c, "请先登录")
		return
	}
	items, err := modelCenterService.ListProviders(tenant, user)
	if err != nil {
		writeModelError(ctx, c, err)
		return
	}
	response.Success(ctx, c, map[string]any{"items": items})
}
func CreateModelProvider(ctx context.Context, c *app.RequestContext) {
	if !requireModelCenter(ctx, c) {
		return
	}
	tenant, user, ok := modelIdentity(ctx)
	if !ok {
		response.Unauthorized(ctx, c, "请先登录")
		return
	}
	var req providerRequest
	if err := c.BindAndValidate(&req); err != nil {
		response.BadRequest(ctx, c, "请求参数无效")
		return
	}
	item, err := modelCenterService.CreateProvider(tenant, user, service.CreateProviderInput{Name: req.Name, Provider: req.Provider, BaseURL: req.BaseURL, APIKey: req.APIKey})
	if err != nil {
		writeModelError(ctx, c, err)
		return
	}
	response.Success(ctx, c, item)
}

type modelRequest struct {
	ProviderID  uint64         `json:"provider_id"`
	Type        string         `json:"type"`
	DisplayName string         `json:"display_name"`
	ModelID     string         `json:"model_id"`
	Parameters  map[string]any `json:"parameters"`
}

func modelView(item model.RAGUserModel) map[string]any {
	var parameters map[string]any
	_ = json.Unmarshal([]byte(item.ParametersJSON), &parameters)
	return map[string]any{"id": item.ID, "provider_id": item.ProviderID, "type": item.Type, "display_name": item.DisplayName, "model_id": item.ModelID, "parameters": parameters, "status": item.Status, "test_status": item.TestStatus, "last_tested_at": item.LastTestedAt, "provider": item.Provider}
}
func ListUserModels(ctx context.Context, c *app.RequestContext) {
	if !requireModelCenter(ctx, c) {
		return
	}
	tenant, user, ok := modelIdentity(ctx)
	if !ok {
		response.Unauthorized(ctx, c, "请先登录")
		return
	}
	items, err := modelCenterService.ListModels(tenant, user, string(c.Query("type")))
	if err != nil {
		writeModelError(ctx, c, err)
		return
	}
	views := make([]map[string]any, 0, len(items))
	for _, item := range items {
		views = append(views, modelView(item))
	}
	response.Success(ctx, c, map[string]any{"items": views})
}
func CreateUserModel(ctx context.Context, c *app.RequestContext) {
	if !requireModelCenter(ctx, c) {
		return
	}
	tenant, user, ok := modelIdentity(ctx)
	if !ok {
		response.Unauthorized(ctx, c, "请先登录")
		return
	}
	var req modelRequest
	if err := c.BindAndValidate(&req); err != nil {
		response.BadRequest(ctx, c, "请求参数无效")
		return
	}
	item, err := modelCenterService.CreateModel(tenant, user, service.CreateModelInput{ProviderID: req.ProviderID, Type: req.Type, DisplayName: req.DisplayName, ModelID: req.ModelID, Parameters: req.Parameters})
	if err != nil {
		writeModelError(ctx, c, err)
		return
	}
	response.Success(ctx, c, modelView(*item))
}

func UpdateUserModel(ctx context.Context, c *app.RequestContext) {
	if !requireModelCenter(ctx, c) {
		return
	}
	tenant, user, ok := modelIdentity(ctx)
	if !ok {
		response.Unauthorized(ctx, c, "请先登录")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(ctx, c, "模型 ID 无效")
		return
	}
	var req modelRequest
	if err := c.BindAndValidate(&req); err != nil {
		response.BadRequest(ctx, c, "请求参数无效")
		return
	}
	item, err := modelCenterService.UpdateModel(tenant, user, id, service.UpdateModelInput{DisplayName: req.DisplayName, ModelID: req.ModelID, Parameters: req.Parameters})
	if err != nil {
		writeModelError(ctx, c, err)
		return
	}
	response.Success(ctx, c, modelView(*item))
}

func DeleteUserModel(ctx context.Context, c *app.RequestContext) {
	if !requireModelCenter(ctx, c) {
		return
	}
	tenant, user, ok := modelIdentity(ctx)
	if !ok {
		response.Unauthorized(ctx, c, "请先登录")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(ctx, c, "模型 ID 无效")
		return
	}
	if err := modelCenterService.DeleteModel(tenant, user, id); err != nil {
		writeModelError(ctx, c, err)
		return
	}
	response.Success(ctx, c, map[string]any{"id": id})
}
func TestUserModel(ctx context.Context, c *app.RequestContext) {
	if !requireModelCenter(ctx, c) {
		return
	}
	tenant, user, ok := modelIdentity(ctx)
	if !ok {
		response.Unauthorized(ctx, c, "请先登录")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(ctx, c, "模型 ID 无效")
		return
	}
	item, err := modelCenterService.TestModel(tenant, user, id)
	if err != nil {
		writeModelError(ctx, c, err)
		return
	}
	response.Success(ctx, c, modelView(*item))
}

type bindingRequest struct {
	Scene           string         `json:"scene"`
	PrimaryModelID  uint64         `json:"primary_model_id"`
	FallbackModelID *uint64        `json:"fallback_model_id"`
	Settings        map[string]any `json:"settings"`
}

func ListModelBindings(ctx context.Context, c *app.RequestContext) {
	if !requireModelCenter(ctx, c) {
		return
	}
	tenant, user, ok := modelIdentity(ctx)
	if !ok {
		response.Unauthorized(ctx, c, "请先登录")
		return
	}
	items, err := modelCenterService.ListBindings(tenant, user)
	if err != nil {
		writeModelError(ctx, c, err)
		return
	}
	response.Success(ctx, c, map[string]any{"items": items})
}
func SaveModelBinding(ctx context.Context, c *app.RequestContext) {
	if !requireModelCenter(ctx, c) {
		return
	}
	tenant, user, ok := modelIdentity(ctx)
	if !ok {
		response.Unauthorized(ctx, c, "请先登录")
		return
	}
	var req bindingRequest
	if err := c.BindAndValidate(&req); err != nil {
		response.BadRequest(ctx, c, "请求参数无效")
		return
	}
	item, err := modelCenterService.SaveBinding(tenant, user, service.SaveBindingInput{Scene: req.Scene, PrimaryModelID: req.PrimaryModelID, FallbackModelID: req.FallbackModelID, Settings: req.Settings})
	if err != nil {
		writeModelError(ctx, c, err)
		return
	}
	response.Success(ctx, c, item)
}

// GetPiAgentRuntimeConfig 只接受短期内部 Agent 凭证，不向浏览器侧模型接口暴露明文密钥。
func GetPiAgentRuntimeConfig(ctx context.Context, c *app.RequestContext) {
	if !requireModelCenter(ctx, c) {
		return
	}
	if modelCenterJWTManager == nil {
		response.Error(ctx, c, 503, "内部 Agent 认证尚未初始化")
		return
	}
	authorization := strings.TrimSpace(string(c.GetHeader("Authorization")))
	if !strings.HasPrefix(authorization, "Bearer ") {
		response.Unauthorized(ctx, c, "缺少内部 Agent 凭证")
		return
	}
	claims, err := modelCenterJWTManager.ValidateInternalAgentToken(strings.TrimSpace(strings.TrimPrefix(authorization, "Bearer ")))
	if err != nil {
		response.Unauthorized(ctx, c, "内部 Agent 凭证无效")
		return
	}
	config, err := modelCenterService.GetAgentRuntimeConfig(claims.TenantID, claims.UserID)
	if err != nil {
		writeModelError(ctx, c, err)
		return
	}
	response.Success(ctx, c, config)
}
