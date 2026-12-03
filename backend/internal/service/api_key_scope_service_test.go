package service

import (
	"errors"
	"reflect"
	"testing"

	"interview-agents/internal/model"

	"gorm.io/gorm"
)

type apiKeyScopeKBRepoStub struct {
	items map[uint64]map[uint64]*model.KBKnowledgeBase
	err   error
	calls [][2]uint64
}

func (s *apiKeyScopeKBRepoStub) GetByIDForTenant(tenantID, kbID uint64) (*model.KBKnowledgeBase, error) {
	s.calls = append(s.calls, [2]uint64{tenantID, kbID})
	if s.err != nil {
		return nil, s.err
	}
	if tenantItems, ok := s.items[tenantID]; ok {
		if kb, exists := tenantItems[kbID]; exists {
			return kb, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func TestAPIKeyScopeServiceValidateNormalizesAndChecksTenantOwnership(t *testing.T) {
	repo := &apiKeyScopeKBRepoStub{items: map[uint64]map[uint64]*model.KBKnowledgeBase{
		1: {
			2: {ID: 2, TenantID: 1},
			3: {ID: 3, TenantID: 1},
		},
	}}
	svc := NewAPIKeyScopeService(repo)

	permissions, kbIDs, err := svc.Validate(1, []string{" retrieve ", "retrieve"}, []uint64{2, 2, 3})
	if err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	if !reflect.DeepEqual(permissions, []string{"retrieve"}) {
		t.Fatalf("permissions = %v, want [retrieve]", permissions)
	}
	if !reflect.DeepEqual(kbIDs, []uint64{2, 3}) {
		t.Fatalf("kbIDs = %v, want [2 3]", kbIDs)
	}
	if !reflect.DeepEqual(repo.calls, [][2]uint64{{1, 2}, {1, 3}}) {
		t.Fatalf("repository calls = %v", repo.calls)
	}
}

func TestAPIKeyScopeServiceValidateRejectsInvalidScopeBeforeRepository(t *testing.T) {
	tests := []struct {
		name        string
		permissions []string
		kbIDs       []uint64
	}{
		{name: "缺少 retrieve", permissions: nil, kbIDs: []uint64{1}},
		{name: "包含未知权限", permissions: []string{"retrieve", "audit"}, kbIDs: []uint64{1}},
		{name: "知识库为空", permissions: []string{"retrieve"}, kbIDs: nil},
		{name: "知识库含零", permissions: []string{"retrieve"}, kbIDs: []uint64{0}},
		{name: "知识库超过十个", permissions: []string{"retrieve"}, kbIDs: []uint64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &apiKeyScopeKBRepoStub{}
			svc := NewAPIKeyScopeService(repo)
			_, _, err := svc.Validate(1, tt.permissions, tt.kbIDs)
			if !errors.Is(err, ErrAPIKeyScopeInvalid) {
				t.Fatalf("Validate() error = %v, want ErrAPIKeyScopeInvalid", err)
			}
			if len(repo.calls) != 0 {
				t.Fatalf("invalid scope should not query repository, calls=%v", repo.calls)
			}
		})
	}
}

func TestAPIKeyScopeServiceValidateAcceptsDiagnosisReadAndDeduplicates(t *testing.T) {
	repo := &apiKeyScopeKBRepoStub{items: map[uint64]map[uint64]*model.KBKnowledgeBase{
		1: {7: {ID: 7, TenantID: 1}},
	}}
	svc := NewAPIKeyScopeService(repo)

	permissions, kbIDs, err := svc.Validate(
		1,
		[]string{" retrieve ", "diagnosis:read", "retrieve", "diagnosis:read"},
		[]uint64{7},
	)
	if err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	if !reflect.DeepEqual(permissions, []string{"retrieve", "diagnosis:read"}) {
		t.Fatalf("permissions = %v, want [retrieve diagnosis:read]", permissions)
	}
	if !reflect.DeepEqual(kbIDs, []uint64{7}) {
		t.Fatalf("kbIDs = %v, want [7]", kbIDs)
	}
}

func TestAPIKeyScopeServiceValidateRequiresRetrieveAlongsideDiagnosisRead(t *testing.T) {
	repo := &apiKeyScopeKBRepoStub{}
	svc := NewAPIKeyScopeService(repo)

	_, _, err := svc.Validate(1, []string{"diagnosis:read"}, []uint64{7})
	if !errors.Is(err, ErrAPIKeyScopeInvalid) {
		t.Fatalf("Validate() error = %v, want ErrAPIKeyScopeInvalid", err)
	}
	if len(repo.calls) != 0 {
		t.Fatalf("invalid scope should not query repository, calls=%v", repo.calls)
	}
}

func TestIngestPermissionIsExplicit(t *testing.T) {
	for _, tc := range []struct {
		permissions []string
		valid       bool
	}{
		{[]string{"retrieve", "ingest"}, true}, {[]string{"retrieve"}, true}, {[]string{"ingest"}, false}, {[]string{"retrieve", "unknown"}, false},
	} {
		got, err := normalizeAPIKeyPermissions(tc.permissions)
		if tc.valid && (err != nil || !reflect.DeepEqual(got, tc.permissions)) {
			t.Fatalf("权限 %v 得到 %v, %v", tc.permissions, got, err)
		}
		if !tc.valid && !errors.Is(err, ErrAPIKeyScopeInvalid) {
			t.Fatalf("应拒绝 %v，得到 %v", tc.permissions, err)
		}
	}
}

func TestAPIKeyScopeServiceValidateMapsTenantMissToNotFound(t *testing.T) {
	svc := NewAPIKeyScopeService(&apiKeyScopeKBRepoStub{items: map[uint64]map[uint64]*model.KBKnowledgeBase{
		2: {7: {ID: 7, TenantID: 2}},
	}})

	_, _, err := svc.Validate(1, []string{"retrieve"}, []uint64{7})
	if !errors.Is(err, ErrAPIKeyScopeNotFound) {
		t.Fatalf("Validate() error = %v, want ErrAPIKeyScopeNotFound", err)
	}
}

func TestAPIKeyScopeServiceValidatePreservesRepositoryError(t *testing.T) {
	dbErr := errors.New("database unavailable")
	svc := NewAPIKeyScopeService(&apiKeyScopeKBRepoStub{err: dbErr})

	_, _, err := svc.Validate(1, []string{"retrieve"}, []uint64{1})
	if !errors.Is(err, dbErr) {
		t.Fatalf("Validate() error = %v, want database error", err)
	}
}

func TestAPIKeyScopeServiceValidateRejectsUnavailableDependency(t *testing.T) {
	svc := NewAPIKeyScopeService(nil)

	_, _, err := svc.Validate(1, []string{"retrieve"}, []uint64{1})
	if err == nil || errors.Is(err, ErrAPIKeyScopeInvalid) || errors.Is(err, ErrAPIKeyScopeNotFound) {
		t.Fatalf("Validate() error = %v, want dependency error", err)
	}
}
