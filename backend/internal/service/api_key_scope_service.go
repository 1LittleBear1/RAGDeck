package service

import (
	"errors"
	"strings"

	authpkg "interview-agents/internal/auth"
	"interview-agents/internal/model"
	"interview-agents/internal/repository"

	"gorm.io/gorm"
)

var (
	ErrAPIKeyScopeInvalid   = errors.New("api key scope invalid")
	ErrAPIKeyScopeNotFound  = errors.New("api key scope knowledge base not found")
	ErrAPIKeyScopeForbidden = errors.New("api key scope forbidden")
)

type apiKeyScopeKBRepository interface {
	GetByIDForTenant(tenantID, kbID uint64) (*model.KBKnowledgeBase, error)
}

// APIKeyScopeService 负责规范化 API Key 权限范围并校验知识库租户归属。
type APIKeyScopeService struct {
	kbRepo apiKeyScopeKBRepository
}

// NewAPIKeyScopeService 创建 API Key 权限范围服务。
func NewAPIKeyScopeService(kbRepo apiKeyScopeKBRepository) *APIKeyScopeService {
	return &APIKeyScopeService{kbRepo: kbRepo}
}

// NewAPIKeyScopeServiceFromDB 从数据库依赖创建权限范围服务，避免 Handler 直接构造 KB Repository。
func NewAPIKeyScopeServiceFromDB(db *gorm.DB) *APIKeyScopeService {
	if db == nil {
		return NewAPIKeyScopeService(nil)
	}
	return NewAPIKeyScopeService(repository.NewKBTenantRepository(db))
}

// Validate 规范化 permissions 和 kb_ids，并确保所有知识库属于当前租户。
func (s *APIKeyScopeService) Validate(tenantID uint64, permissions []string, kbIDs []uint64) ([]string, []uint64, error) {
	normalizedPermissions, err := normalizeAPIKeyPermissions(permissions)
	if err != nil {
		return nil, nil, err
	}

	normalizedKBIDs, err := normalizeAPIKeyKBIDs(kbIDs)
	if err != nil {
		return nil, nil, err
	}
	if tenantID == 0 || s == nil || s.kbRepo == nil {
		return nil, nil, errors.New("api key scope dependencies are unavailable")
	}

	for _, kbID := range normalizedKBIDs {
		if _, err := s.kbRepo.GetByIDForTenant(tenantID, kbID); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, nil, ErrAPIKeyScopeNotFound
			}
			return nil, nil, err
		}
	}

	return normalizedPermissions, normalizedKBIDs, nil
}

// 外部 API Key 允许的权限白名单。
// diagnosis:read 用于只读检索诊断接口；创建 Key 时仍必须包含 retrieve。
const (
	APIKeyPermissionIngest        = "ingest"
	APIKeyPermissionRetrieve      = "retrieve"
	APIKeyPermissionDiagnosisRead = "diagnosis:read"
)

// allowedAPIKeyPermissions 外部 API Key 允许的权限集合。
var allowedAPIKeyPermissions = map[string]struct{}{
	APIKeyPermissionIngest:        {},
	APIKeyPermissionRetrieve:      {},
	APIKeyPermissionDiagnosisRead: {},
}

func normalizeAPIKeyPermissions(permissions []string) ([]string, error) {
	normalized := make([]string, 0, len(permissions))
	seen := make(map[string]struct{}, len(permissions))
	for _, permission := range permissions {
		permission = strings.TrimSpace(permission)
		if _, allowed := allowedAPIKeyPermissions[permission]; !allowed {
			return nil, ErrAPIKeyScopeInvalid
		}
		if _, exists := seen[permission]; exists {
			continue
		}
		seen[permission] = struct{}{}
		normalized = append(normalized, permission)
	}
	if !authpkg.HasAPIKeyPermission(normalized, APIKeyPermissionRetrieve) {
		return nil, ErrAPIKeyScopeInvalid
	}
	return normalized, nil
}

func normalizeAPIKeyKBIDs(kbIDs []uint64) ([]uint64, error) {
	normalized := make([]uint64, 0, len(kbIDs))
	seen := make(map[uint64]struct{}, len(kbIDs))
	for _, kbID := range kbIDs {
		if kbID == 0 {
			return nil, ErrAPIKeyScopeInvalid
		}
		if _, exists := seen[kbID]; exists {
			continue
		}
		seen[kbID] = struct{}{}
		normalized = append(normalized, kbID)
	}
	if len(normalized) == 0 || len(normalized) > 10 {
		return nil, ErrAPIKeyScopeInvalid
	}
	return normalized, nil
}
