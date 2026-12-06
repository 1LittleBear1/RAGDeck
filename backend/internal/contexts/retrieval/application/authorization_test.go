package application

import (
	"context"
	"errors"
	"interview-agents/internal/auth"
	"slices"
	"testing"
)

type readableKBs []uint64

func (ids readableKBs) ActiveReadableKBIDs(context.Context, uint64, []uint64) ([]uint64, error) {
	return ids, nil
}
func TestRetrieveIdentityBounds(t *testing.T) {
	a := NewRetrieveAuthorizer(readableKBs{1, 2})
	if _, err := a.Authorize(context.Background(), nil); !errors.Is(err, ErrRetrieveIdentity) {
		t.Fatal(err)
	}
	for _, id := range []*auth.Identity{
		{TenantID: 1, UserID: 7, AuthType: auth.AuthTypeInternalAgent, Permissions: []string{"retrieve"}, KBIDs: []uint64{1}},
		{TenantID: 1, UserID: 7, AuthType: auth.AuthTypeAPIKey, Permissions: []string{"retrieve", "kb:1:read"}},
	} {
		ctx := auth.WithIdentity(context.Background(), id)
		scope, err := a.Authorize(ctx, nil)
		if err != nil || !slices.Equal(scope.KBIDs(), []uint64{1}) {
			t.Fatalf("隐式范围 %v, %v", scope, err)
		}
		if _, err := a.Authorize(ctx, []uint64{1, 2}); !errors.Is(err, ErrRetrieveForbidden) {
			t.Fatalf("越界请求: %v", err)
		}
	}
}

func TestRetrieveScopeNeverExpandsRequestedIDs(t *testing.T) {
	a := NewRetrieveAuthorizer(readableKBs{1, 2})
	id := &auth.Identity{TenantID: 1, UserID: 7, AuthType: auth.AuthTypeJWT}
	ctx := auth.WithIdentity(context.Background(), id)
	s, err := a.Authorize(ctx, []uint64{1})
	if err != nil || !slices.Equal(s.KBIDs(), []uint64{1}) {
		t.Fatalf("显式范围被扩大: %v %v", s, err)
	}
	id.AuthType = auth.AuthTypeAPIKey
	id.Permissions = []string{"retrieve"}
	if _, err := a.Authorize(ctx, nil); !errors.Is(err, ErrRetrieveForbidden) {
		t.Fatalf("无 KB 权限的 API Key 被放行: %v", err)
	}
}
