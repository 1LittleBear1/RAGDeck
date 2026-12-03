package application

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"interview-agents/internal/auth"
	"interview-agents/internal/repository"
)

var ErrRetrieveIdentity = errors.New("需要有效的检索身份")
var ErrRetrieveForbidden = errors.New("知识库超出可检索范围")

type ReadableKBRepository interface {
	ActiveReadableKBIDs(context.Context, uint64, []uint64) ([]uint64, error)
}
type RetrieveAuthorizer struct{ repository ReadableKBRepository }

func NewRetrieveAuthorizer(repo ReadableKBRepository) RetrieveAuthorizer {
	return RetrieveAuthorizer{repo}
}
func ProductionRetrieveAuthorizer() RetrieveAuthorizer {
	return NewRetrieveAuthorizer(repository.NewKBTenantRepository(repository.GetDB()))
}

// AuthorizedRetrieveScope 仅包含本次身份和租户均已授权的知识库。
type AuthorizedRetrieveScope struct {
	TenantID uint64
	kbIDs    []uint64
}

func (s AuthorizedRetrieveScope) KBIDs() []uint64 { return slices.Clone(s.kbIDs) }

// Authorize 对显式请求整体授权。省略范围时只返回身份有权读取的启用知识库。
func (a RetrieveAuthorizer) Authorize(ctx context.Context, requested []uint64) (AuthorizedRetrieveScope, error) {
	var empty AuthorizedRetrieveScope
	id, ok := auth.GetIdentityOk(ctx)
	if !ok || id.TenantID == 0 || id.UserID == 0 {
		return empty, ErrRetrieveIdentity
	}
	var capabilities []uint64
	switch id.AuthType {
	case auth.AuthTypeAPIKey:
		capabilities = auth.APIKeyReadKBIDs(id.Permissions)
		if len(id.KBIDs) > 0 {
			capabilities = slices.DeleteFunc(capabilities, func(kb uint64) bool { return !slices.Contains(id.KBIDs, kb) })
		}
	case auth.AuthTypeInternalAgent:
		capabilities = id.KBIDs
	case auth.AuthTypeJWT, auth.AuthTypeDevAdminBypass:
	default:
		return empty, ErrRetrieveIdentity
	}
	if id.AuthType == auth.AuthTypeAPIKey || id.AuthType == auth.AuthTypeInternalAgent {
		if len(capabilities) == 0 || !auth.HasAPIKeyPermission(id.Permissions, "retrieve") {
			return empty, ErrRetrieveForbidden
		}
	}
	requestedSet := make(map[uint64]bool, len(requested))
	for _, kb := range requested {
		if kb == 0 || (capabilities != nil && !slices.Contains(capabilities, kb)) {
			return empty, ErrRetrieveForbidden
		}
		requestedSet[kb] = true
	}
	dbScope := requested
	if len(dbScope) == 0 {
		dbScope = capabilities
	}
	ids, err := a.repository.ActiveReadableKBIDs(ctx, id.TenantID, dbScope)
	if err != nil {
		return empty, fmt.Errorf("读取知识库权限: %w", err)
	}
	allowed := make(map[uint64]bool, len(ids))
	scope := AuthorizedRetrieveScope{TenantID: id.TenantID}
	for _, kb := range ids {
		if (len(requestedSet) == 0 || requestedSet[kb]) && (capabilities == nil || slices.Contains(capabilities, kb)) && !allowed[kb] {
			allowed[kb] = true
			scope.kbIDs = append(scope.kbIDs, kb)
		}
	}
	for _, kb := range requested {
		if !allowed[kb] {
			return empty, ErrRetrieveForbidden
		}
	}
	return scope, nil
}
