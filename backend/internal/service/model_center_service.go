package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"gorm.io/gorm"
	"interview-agents/internal/model"
)

var (
	ErrModelCenterNotFound = errors.New("模型中心记录不存在")
	ErrModelCenterInvalid  = errors.New("模型中心参数无效")
	ErrModelTestFailed     = errors.New("模型连接测试失败")
	ErrModelCenterInUse    = errors.New("模型正在被业务场景使用")
)

type ModelCenterService struct {
	db     *gorm.DB
	cipher *ModelCredentialCipher
}

type CreateProviderInput struct{ Name, Provider, BaseURL, APIKey string }
type CreateModelInput struct {
	ProviderID                 uint64
	Type, DisplayName, ModelID string
	Parameters                 map[string]any
}
type UpdateModelInput struct {
	DisplayName string
	ModelID     string
	Parameters  map[string]any
}
type SaveBindingInput struct {
	Scene           string
	PrimaryModelID  uint64
	FallbackModelID *uint64
	Settings        map[string]any
}

// AgentRuntimeModel 是仅供内部 Pi Agent 使用的运行时模型配置。
type AgentRuntimeModel struct {
	ProviderID uint64         `json:"provider_id"`
	Provider   string         `json:"provider"`
	BaseURL    string         `json:"base_url"`
	APIKey     string         `json:"api_key"`
	ModelID    string         `json:"model_id"`
	Name       string         `json:"name"`
	Parameters map[string]any `json:"parameters"`
}

type AgentRuntimeConfig struct {
	Primary  AgentRuntimeModel  `json:"primary"`
	Fallback *AgentRuntimeModel `json:"fallback,omitempty"`
	Settings map[string]any     `json:"settings"`
}

func NewModelCenterService(db *gorm.DB, cipher *ModelCredentialCipher) *ModelCenterService {
	return &ModelCenterService{db: db, cipher: cipher}
}

func (s *ModelCenterService) ListProviders(tenantID, userID uint64) ([]model.RAGModelProvider, error) {
	var items []model.RAGModelProvider
	err := s.db.Where("tenant_id = ? AND user_id = ? AND status = ?", tenantID, userID, "active").Order("created_at DESC").Find(&items).Error
	return items, err
}

func maskModelKey(key string) string {
	trimmed := strings.TrimSpace(key)
	if len(trimmed) <= 4 {
		return "••••"
	}
	return trimmed[:min(3, len(trimmed))] + "••••" + trimmed[len(trimmed)-4:]
}

func (s *ModelCenterService) CreateProvider(tenantID, userID uint64, in CreateProviderInput) (*model.RAGModelProvider, error) {
	if strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.Provider) == "" || strings.TrimSpace(in.BaseURL) == "" || strings.TrimSpace(in.APIKey) == "" {
		return nil, ErrModelCenterInvalid
	}
	ciphertext, err := s.cipher.Encrypt(strings.TrimSpace(in.APIKey))
	if err != nil {
		return nil, err
	}
	item := &model.RAGModelProvider{TenantID: tenantID, UserID: userID, Name: strings.TrimSpace(in.Name), Provider: strings.ToLower(strings.TrimSpace(in.Provider)), BaseURL: strings.TrimRight(strings.TrimSpace(in.BaseURL), "/"), CredentialCiphertext: ciphertext, KeyMask: maskModelKey(in.APIKey), Status: "active"}
	if err := s.db.Create(item).Error; err != nil {
		return nil, err
	}
	return item, nil
}

func validModelType(value string) bool {
	return value == "llm" || value == "embedding" || value == "rerank"
}

func (s *ModelCenterService) CreateModel(tenantID, userID uint64, in CreateModelInput) (*model.RAGUserModel, error) {
	if !validModelType(in.Type) || in.ProviderID == 0 || strings.TrimSpace(in.DisplayName) == "" || strings.TrimSpace(in.ModelID) == "" {
		return nil, ErrModelCenterInvalid
	}
	var count int64
	if err := s.db.Model(&model.RAGModelProvider{}).Where("id=? AND tenant_id=? AND user_id=? AND status=?", in.ProviderID, tenantID, userID, "active").Count(&count).Error; err != nil {
		return nil, err
	}
	if count != 1 {
		return nil, ErrModelCenterNotFound
	}
	parameters, err := json.Marshal(in.Parameters)
	if err != nil {
		return nil, ErrModelCenterInvalid
	}
	item := &model.RAGUserModel{TenantID: tenantID, UserID: userID, ProviderID: in.ProviderID, Type: in.Type, DisplayName: strings.TrimSpace(in.DisplayName), ModelID: strings.TrimSpace(in.ModelID), ParametersJSON: string(parameters), Status: "active", TestStatus: "untested"}
	if err := s.db.Create(item).Error; err != nil {
		return nil, err
	}
	return item, nil
}

func (s *ModelCenterService) ListModels(tenantID, userID uint64, modelType string) ([]model.RAGUserModel, error) {
	query := s.db.Preload("Provider").Where("rag_user_model.tenant_id=? AND rag_user_model.user_id=? AND rag_user_model.status=?", tenantID, userID, "active")
	if modelType != "" {
		if !validModelType(modelType) {
			return nil, ErrModelCenterInvalid
		}
		query = query.Where("rag_user_model.type=?", modelType)
	}
	var items []model.RAGUserModel
	err := query.Order("rag_user_model.created_at DESC").Find(&items).Error
	return items, err
}

func (s *ModelCenterService) UpdateModel(tenantID, userID, id uint64, in UpdateModelInput) (*model.RAGUserModel, error) {
	if strings.TrimSpace(in.DisplayName) == "" || strings.TrimSpace(in.ModelID) == "" {
		return nil, ErrModelCenterInvalid
	}
	parameters, err := json.Marshal(in.Parameters)
	if err != nil {
		return nil, ErrModelCenterInvalid
	}
	result := s.db.Model(&model.RAGUserModel{}).Where("id=? AND tenant_id=? AND user_id=? AND status=?", id, tenantID, userID, "active").Updates(map[string]any{
		"display_name": strings.TrimSpace(in.DisplayName), "model_id": strings.TrimSpace(in.ModelID),
		"parameters_json": string(parameters), "test_status": "untested", "last_tested_at": nil,
	})
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected != 1 {
		return nil, ErrModelCenterNotFound
	}
	var item model.RAGUserModel
	if err := s.db.Preload("Provider").First(&item, id).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

func (s *ModelCenterService) DeleteModel(tenantID, userID, id uint64) error {
	var count int64
	if err := s.db.Model(&model.RAGModelBinding{}).Where("tenant_id=? AND user_id=? AND (primary_model_id=? OR fallback_model_id=?)", tenantID, userID, id, id).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return ErrModelCenterInUse
	}
	result := s.db.Model(&model.RAGUserModel{}).Where("id=? AND tenant_id=? AND user_id=? AND status=?", id, tenantID, userID, "active").Update("status", "deleted")
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrModelCenterNotFound
	}
	return nil
}

func (s *ModelCenterService) TestModel(tenantID, userID, id uint64) (*model.RAGUserModel, error) {
	var item model.RAGUserModel
	if err := s.db.Preload("Provider").Where("id=? AND tenant_id=? AND user_id=? AND status=?", id, tenantID, userID, "active").First(&item).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrModelCenterNotFound
		}
		return nil, err
	}
	if item.Provider == nil {
		return nil, ErrModelCenterNotFound
	}
	apiKey, err := s.cipher.Decrypt(item.Provider.CredentialCiphertext)
	if err != nil {
		return nil, err
	}
	endpoint, payload := modelTestRequest(item)
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, strings.TrimRight(item.Provider.BaseURL, "/")+endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrModelTestFailed, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		if updateErr := s.updateModelTestStatus(tenantID, userID, id, "failed"); updateErr != nil {
			return nil, fmt.Errorf("%w: %v（状态更新失败：%v）", ErrModelTestFailed, err, updateErr)
		}
		return nil, fmt.Errorf("%w: %v", ErrModelTestFailed, err)
	}
	defer resp.Body.Close()
	responseBody, readErr := io.ReadAll(io.LimitReader(resp.Body, 2048))
	if readErr != nil {
		return nil, fmt.Errorf("%w: 无法读取响应", ErrModelTestFailed)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		if updateErr := s.updateModelTestStatus(tenantID, userID, id, "failed"); updateErr != nil {
			return nil, fmt.Errorf("%w: HTTP %d（状态更新失败：%v）", ErrModelTestFailed, resp.StatusCode, updateErr)
		}
		return nil, fmt.Errorf("%w: HTTP %d %s", ErrModelTestFailed, resp.StatusCode, strings.TrimSpace(string(responseBody)))
	}

	now := time.Now()
	result := s.db.Model(&model.RAGUserModel{}).Where("id=? AND tenant_id=? AND user_id=? AND status=?", id, tenantID, userID, "active").Updates(map[string]any{"test_status": "passed", "last_tested_at": now})
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected != 1 {
		return nil, ErrModelCenterNotFound
	}
	if err := s.db.Preload("Provider").First(&item, id).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

func modelTestRequest(item model.RAGUserModel) (string, map[string]any) {
	switch item.Type {
	case "embedding":
		return "/embeddings", map[string]any{"model": item.ModelID, "input": "连接测试"}
	case "rerank":
		return "/rerank", map[string]any{"model": item.ModelID, "query": "连接测试", "documents": []string{"测试文档"}, "top_n": 1}
	default:
		return "/chat/completions", map[string]any{"model": item.ModelID, "messages": []map[string]string{{"role": "user", "content": "请回复 OK"}}, "max_tokens": 8, "stream": false}
	}
}

func (s *ModelCenterService) updateModelTestStatus(tenantID, userID, id uint64, status string) error {
	return s.db.Model(&model.RAGUserModel{}).Where("id=? AND tenant_id=? AND user_id=?", id, tenantID, userID).Update("test_status", status).Error
}

func (s *ModelCenterService) SaveBinding(tenantID, userID uint64, in SaveBindingInput) (*model.RAGModelBinding, error) {
	expectedType, ok := bindingModelType(in.Scene)
	if !ok || in.PrimaryModelID == 0 {
		return nil, ErrModelCenterInvalid
	}
	ids := []uint64{in.PrimaryModelID}
	if in.FallbackModelID != nil {
		ids = append(ids, *in.FallbackModelID)
	}
	var count int64
	if err := s.db.Model(&model.RAGUserModel{}).Where("tenant_id=? AND user_id=? AND type=? AND status=? AND id IN ?", tenantID, userID, expectedType, "active", ids).Count(&count).Error; err != nil {
		return nil, err
	}
	if count != int64(len(ids)) {
		return nil, fmt.Errorf("%w: 场景只能绑定自己的已启用 %s 模型", ErrModelCenterInvalid, expectedType)
	}
	settings, err := json.Marshal(in.Settings)
	if err != nil {
		return nil, ErrModelCenterInvalid
	}
	item := &model.RAGModelBinding{TenantID: tenantID, UserID: userID, Scene: in.Scene, PrimaryModelID: in.PrimaryModelID, FallbackModelID: in.FallbackModelID, SettingsJSON: string(settings)}
	err = s.db.Where("tenant_id=? AND user_id=? AND scene=?", tenantID, userID, in.Scene).Assign(map[string]any{"primary_model_id": in.PrimaryModelID, "fallback_model_id": in.FallbackModelID, "settings_json": string(settings)}).FirstOrCreate(item).Error
	return item, err
}

func bindingModelType(scene string) (string, bool) {
	switch scene {
	case "knowledge_answer", "query_rewrite", "pi_agent_diagnosis":
		return "llm", true
	case "knowledge_embedding":
		return "embedding", true
	case "knowledge_rerank":
		return "rerank", true
	default:
		return "", false
	}
}

func (s *ModelCenterService) ListBindings(tenantID, userID uint64) ([]model.RAGModelBinding, error) {
	var items []model.RAGModelBinding
	err := s.db.Where("tenant_id=? AND user_id=?", tenantID, userID).Find(&items).Error
	return items, err
}

func (s *ModelCenterService) GetAgentRuntimeConfig(tenantID, userID uint64) (*AgentRuntimeConfig, error) {
	return s.GetRuntimeConfig(tenantID, userID, "pi_agent_diagnosis")
}

// GetRuntimeConfigContext 将本次场景绑定和凭据查询关联到调用方的取消信号。
func (s *ModelCenterService) GetRuntimeConfigContext(ctx context.Context, tenantID, userID uint64, scene string) (*AgentRuntimeConfig, error) {
	scoped := *s
	scoped.db = s.db.WithContext(ctx)
	return scoped.GetRuntimeConfig(tenantID, userID, scene)
}

// GetRuntimeConfig 按业务场景读取当前绑定，调用方每次请求读取即可即时生效。
func (s *ModelCenterService) GetRuntimeConfig(tenantID, userID uint64, scene string) (*AgentRuntimeConfig, error) {
	expectedType, ok := bindingModelType(scene)
	if !ok {
		return nil, ErrModelCenterInvalid
	}
	var binding model.RAGModelBinding
	if err := s.db.Where("tenant_id=? AND user_id=? AND scene=?", tenantID, userID, scene).First(&binding).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrModelCenterNotFound
		}
		return nil, err
	}
	primary, err := s.runtimeModel(tenantID, userID, binding.PrimaryModelID, expectedType)
	if err != nil {
		return nil, err
	}
	config := &AgentRuntimeConfig{Primary: *primary, Settings: map[string]any{}}
	if binding.FallbackModelID != nil {
		config.Fallback, err = s.runtimeModel(tenantID, userID, *binding.FallbackModelID, expectedType)
		if err != nil {
			return nil, err
		}
	}
	if err := json.Unmarshal([]byte(binding.SettingsJSON), &config.Settings); err != nil {
		return nil, err
	}
	return config, nil
}

func (s *ModelCenterService) runtimeModel(tenantID, userID, id uint64, expectedType string) (*AgentRuntimeModel, error) {
	var item model.RAGUserModel
	if err := s.db.Preload("Provider").Where("id=? AND tenant_id=? AND user_id=? AND type=? AND status=?", id, tenantID, userID, expectedType, "active").First(&item).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrModelCenterNotFound
		}
		return nil, err
	}
	if item.Provider == nil {
		return nil, ErrModelCenterNotFound
	}
	apiKey, err := s.cipher.Decrypt(item.Provider.CredentialCiphertext)
	if err != nil {
		return nil, err
	}
	parameters := map[string]any{}
	if err := json.Unmarshal([]byte(item.ParametersJSON), &parameters); err != nil {
		return nil, err
	}
	return &AgentRuntimeModel{ProviderID: item.ProviderID, Provider: item.Provider.Provider, BaseURL: item.Provider.BaseURL, APIKey: apiKey, ModelID: item.ModelID, Name: item.DisplayName, Parameters: parameters}, nil
}
