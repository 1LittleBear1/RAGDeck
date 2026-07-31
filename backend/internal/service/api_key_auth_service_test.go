package service

import (
	"errors"
	"reflect"
	"testing"
	"time"

	authpkg "interview-agents/internal/auth"
	"interview-agents/internal/model"

	"gorm.io/gorm"
)

type apiKeyAuthRepoStub struct {
	keys map[string]*model.RAGAPIKey
	err  error
}

func (s *apiKeyAuthRepoStub) GetByKeyHash(keyHash string) (*model.RAGAPIKey, error) {
	if s.err != nil {
		return nil, s.err
	}
	if key, ok := s.keys[keyHash]; ok {
		return key, nil
	}
	return nil, gorm.ErrRecordNotFound
}

func newAPIKeyAuthStub(status string, expiresAt *time.Time, permissions []string, kbIDs []uint64) (*APIKeyAuthService, string) {
	token := "rag_" + "0123456789abcdef0123456789abcdef"
	key := &model.RAGAPIKey{
		ID:          3,
		TenantID:    1,
		UserID:      11,
		AppID:       "pi-agent",
		Permissions: authpkg.EncodeAPIKeyPermissions(permissions, kbIDs),
		Status:      status,
		ExpiresAt:   expiresAt,
	}
	repo := &apiKeyAuthRepoStub{keys: map[string]*model.RAGAPIKey{authpkg.HashAPIKey(token): key}}
	return NewAPIKeyAuthService(repo), token
}

func TestAPIKeyAuthServiceAuthenticatesActiveKey(t *testing.T) {
	service, token := newAPIKeyAuthStub("active", nil, []string{APIKeyPermissionRetrieve, APIKeyPermissionDiagnosisRead}, []uint64{7, 9})

	identity, err := service.AuthenticateBearer("Bearer " + token)
	if err != nil {
		t.Fatalf("AuthenticateBearer() error = %v", err)
	}
	if identity.TenantID != 1 || identity.APIKeyID != 3 || identity.UserID != 11 || identity.AppID != "pi-agent" {
		t.Fatalf("identity = %+v", identity)
	}
	if !reflect.DeepEqual(identity.KBIDs, []uint64{7, 9}) {
		t.Fatalf("kb_ids = %v", identity.KBIDs)
	}
	if !identity.HasPermission(APIKeyPermissionRetrieve) || !identity.HasPermission(APIKeyPermissionDiagnosisRead) {
		t.Fatalf("permissions = %v", identity.Permissions)
	}
}

func TestAPIKeyAuthServiceRejectsLegacyKeyWithoutDiagnosisRead(t *testing.T) {
	service, token := newAPIKeyAuthStub("active", nil, []string{APIKeyPermissionRetrieve}, []uint64{7})

	identity, err := service.AuthenticateBearer("Bearer " + token)
	if err != nil {
		t.Fatalf("AuthenticateBearer() error = %v", err)
	}
	if !identity.HasPermission(APIKeyPermissionRetrieve) {
		t.Fatal("legacy key must keep retrieve permission")
	}
	if identity.HasPermission(APIKeyPermissionDiagnosisRead) {
		t.Fatal("legacy key must not gain diagnosis:read")
	}
}

func TestAPIKeyAuthServiceMapsFailures(t *testing.T) {
	past := time.Now().Add(-time.Hour)
	activeService, activeToken := newAPIKeyAuthStub("active", nil, []string{APIKeyPermissionRetrieve}, []uint64{7})
	revokedService, revokedToken := newAPIKeyAuthStub("revoked", nil, []string{APIKeyPermissionRetrieve}, []uint64{7})
	expiredService, expiredToken := newAPIKeyAuthStub("active", &past, []string{APIKeyPermissionRetrieve}, []uint64{7})
	inactiveService, inactiveToken := newAPIKeyAuthStub("inactive", nil, []string{APIKeyPermissionRetrieve}, []uint64{7})

	tests := []struct {
		name    string
		service *APIKeyAuthService
		header  string
		wantErr error
	}{
		{name: "缺少 Bearer", service: activeService, header: activeToken, wantErr: ErrAPIKeyInvalid},
		{name: "格式非法", service: activeService, header: "Bearer short", wantErr: ErrAPIKeyInvalid},
		{name: "Key 不存在", service: activeService, header: "Bearer rag_ffffffffffffffffffffffffffffffff", wantErr: ErrAPIKeyInvalid},
		{name: "已撤销", service: revokedService, header: "Bearer " + revokedToken, wantErr: ErrAPIKeyRevoked},
		{name: "已过期", service: expiredService, header: "Bearer " + expiredToken, wantErr: ErrAPIKeyExpired},
		{name: "不可用状态", service: inactiveService, header: "Bearer " + inactiveToken, wantErr: ErrAPIKeyInactive},
		{name: "依赖不可用", service: NewAPIKeyAuthService(nil), header: "Bearer " + activeToken, wantErr: ErrAPIKeyServiceUnavailable},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.service.AuthenticateBearer(tt.header)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestAPIKeyAuthServiceMapsDatabaseFailureToServiceUnavailable(t *testing.T) {
	service := NewAPIKeyAuthService(&apiKeyAuthRepoStub{err: errors.New("database unavailable")})

	_, err := service.AuthenticateBearer("Bearer rag_0123456789abcdef0123456789abcdef")
	if !errors.Is(err, ErrAPIKeyServiceUnavailable) {
		t.Fatalf("error = %v, want ErrAPIKeyServiceUnavailable", err)
	}
	if errors.Is(err, ErrAPIKeyInvalid) {
		t.Fatalf("database failure must not be reported as invalid api key: %v", err)
	}
}

func TestAPIKeyAuthServiceMapsRecordNotFoundToInvalid(t *testing.T) {
	service := NewAPIKeyAuthService(&apiKeyAuthRepoStub{err: gorm.ErrRecordNotFound})

	_, err := service.AuthenticateBearer("Bearer rag_0123456789abcdef0123456789abcdef")
	if !errors.Is(err, ErrAPIKeyInvalid) {
		t.Fatalf("error = %v, want ErrAPIKeyInvalid", err)
	}
	if errors.Is(err, ErrAPIKeyServiceUnavailable) {
		t.Fatalf("record not found must not be reported as dependency failure: %v", err)
	}
}
