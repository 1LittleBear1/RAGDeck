package service

import (
	"errors"
	"testing"
)

type stubAPICallQuotaChecker struct {
	err       error
	tenantIDs []uint64
}

func (s *stubAPICallQuotaChecker) CheckAPICallLimit(tenantID uint64) error {
	s.tenantIDs = append(s.tenantIDs, tenantID)
	return s.err
}

func TestAPICallQuotaServiceDoesNotIncrementWhenCheckFails(t *testing.T) {
	quotaErr := errors.New("quota exceeded")
	checker := &stubAPICallQuotaChecker{err: quotaErr}
	incrementCalls := 0
	quotaService := newAPICallQuotaService(checker, func(uint64) {
		incrementCalls++
	})

	err := quotaService.consume(7)
	if !errors.Is(err, quotaErr) {
		t.Fatalf("consume error = %v, want %v", err, quotaErr)
	}
	if len(checker.tenantIDs) != 1 || checker.tenantIDs[0] != 7 {
		t.Fatalf("checked tenant IDs = %v, want [7]", checker.tenantIDs)
	}
	if incrementCalls != 0 {
		t.Fatalf("increment calls = %d, want 0", incrementCalls)
	}
}

func TestAPICallQuotaServiceIncrementsAfterCheckPasses(t *testing.T) {
	checker := &stubAPICallQuotaChecker{}
	incrementedTenantID := uint64(0)
	incrementCalls := 0
	quotaService := newAPICallQuotaService(checker, func(tenantID uint64) {
		incrementedTenantID = tenantID
		incrementCalls++
	})

	if err := quotaService.consume(9); err != nil {
		t.Fatalf("consume error: %v", err)
	}
	if len(checker.tenantIDs) != 1 || checker.tenantIDs[0] != 9 {
		t.Fatalf("checked tenant IDs = %v, want [9]", checker.tenantIDs)
	}
	if incrementCalls != 1 || incrementedTenantID != 9 {
		t.Fatalf("increment calls = %d tenant ID = %d, want 1 and 9", incrementCalls, incrementedTenantID)
	}
}

func TestAPICallQuotaServiceRejectsMissingDependencies(t *testing.T) {
	var quotaService *apiCallQuotaService
	if err := quotaService.consume(1); err == nil {
		t.Fatal("consume error = nil, want missing dependencies error")
	}

	quotaService = newAPICallQuotaService(nil, func(uint64) {})
	if err := quotaService.consume(1); err == nil {
		t.Fatal("consume error = nil, want missing checker error")
	}
}
