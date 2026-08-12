package service

import (
	apperrors "interview-agents/internal/errors"
	"interview-agents/internal/quota"
	"interview-agents/internal/repository"
)

type apiCallQuotaChecker interface {
	CheckAPICallLimit(tenantID uint64) error
}

type apiCallQuotaService struct {
	checker   apiCallQuotaChecker
	increment func(tenantID uint64)
}

func newAPICallQuotaService(
	checker apiCallQuotaChecker,
	increment func(tenantID uint64),
) *apiCallQuotaService {
	return &apiCallQuotaService{
		checker:   checker,
		increment: increment,
	}
}

// ConsumeDailyAPICallQuota 检查租户每日 API 调用配额，并在通过后记录本次调用。
func ConsumeDailyAPICallQuota(tenantID uint64) error {
	db := repository.GetDB()
	if db == nil {
		return apperrors.NewInternalError("quota checker database is nil", nil)
	}

	quotaService := newAPICallQuotaService(
		quota.NewQuotaChecker(db),
		func(currentTenantID uint64) {
			quota.IncrAPICall(currentTenantID)
		},
	)
	return quotaService.consume(tenantID)
}

func (s *apiCallQuotaService) consume(tenantID uint64) error {
	if s == nil || s.checker == nil || s.increment == nil {
		return apperrors.NewInternalError("api call quota service dependencies are nil", nil)
	}
	if err := s.checker.CheckAPICallLimit(tenantID); err != nil {
		return err
	}

	s.increment(tenantID)
	return nil
}
