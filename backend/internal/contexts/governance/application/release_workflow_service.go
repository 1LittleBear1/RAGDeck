package application

import (
	"context"
	"strings"
	"time"

	"interview-agents/internal/contexts/governance/domain"
	"interview-agents/internal/model"
)

type ReleaseWorkflowService struct {
	repo ReleaseWorkflowRepository
}

func NewReleaseWorkflowService(repo ReleaseWorkflowRepository) *ReleaseWorkflowService {
	return &ReleaseWorkflowService{repo: repo}
}

// Get 按租户读取发布申请，避免接口层直接访问持久化实现。
func (s *ReleaseWorkflowService) Get(ctx context.Context, tenantID, releaseID uint64) (*model.KBReleaseRequest, error) {
	return s.repo.Get(ctx, tenantID, releaseID)
}

func (s *ReleaseWorkflowService) Create(ctx context.Context, release *model.KBReleaseRequest) error {
	if release.TenantID == 0 || release.DatasetID == 0 || strings.TrimSpace(release.DatasetVersion) == "" ||
		strings.TrimSpace(release.EvalRunID) == "" || strings.TrimSpace(release.BaselineVersion) == "" ||
		strings.TrimSpace(release.CandidateVersion) == "" || release.CreatedBy == 0 {
		return domain.ErrReleaseEvidenceNeeded
	}
	release.Status = domain.ReleaseStatusDraft
	return s.repo.Create(ctx, release, operation(release, "", release.Status, "创建发布申请", release.CreatedBy, ""))
}

// Advance 按固定顺序执行 internal、canary、observing、full 放量。
func (s *ReleaseWorkflowService) Advance(ctx context.Context, tenantID, releaseID uint64, target, reason string, operatorID uint) (*model.KBReleaseRequest, error) {
	release, err := s.repo.Get(ctx, tenantID, releaseID)
	if err != nil {
		return nil, err
	}
	allowed := map[string]string{
		domain.ReleaseStatusDraft:     domain.ReleaseStatusInternal,
		domain.ReleaseStatusInternal:  domain.ReleaseStatusCanary,
		domain.ReleaseStatusCanary:    domain.ReleaseStatusObserving,
		domain.ReleaseStatusObserving: domain.ReleaseStatusFull,
	}
	if allowed[release.Status] != target {
		return nil, domain.ErrReleaseInvalidState
	}
	if target == domain.ReleaseStatusFull && strings.EqualFold(release.RiskLevel, "high") && !release.OfflineGatePassed {
		return nil, domain.ErrReleaseGateBlocked
	}
	from := release.Status
	release.Status = target
	if err := s.repo.Transition(ctx, release, operation(release, from, target, reason, operatorID, ""), nil); err != nil {
		return nil, err
	}
	return release, nil
}

func (s *ReleaseWorkflowService) Observe(ctx context.Context, tenantID, releaseID uint64, observation *model.KBReleaseObservation, operatorID uint) (*model.KBReleaseRequest, error) {
	release, err := s.repo.Get(ctx, tenantID, releaseID)
	if err != nil {
		return nil, err
	}
	if release.Status != domain.ReleaseStatusCanary && release.Status != domain.ReleaseStatusObserving {
		return nil, domain.ErrReleaseInvalidState
	}
	observation.TenantID, observation.ReleaseID, observation.ObservedAt = tenantID, releaseID, time.Now().UTC()
	target := domain.ReleaseStatusObserving
	if !observation.Healthy {
		target = domain.ReleaseStatusPaused
	}
	from := release.Status
	release.Status = target
	if err := s.repo.Transition(ctx, release, operation(release, from, target, "记录灰度观测", operatorID, ""), observation); err != nil {
		return nil, err
	}
	return release, nil
}

func (s *ReleaseWorkflowService) Rollback(ctx context.Context, tenantID, releaseID uint64, reason string, operatorID uint) (*model.KBReleaseRequest, error) {
	release, err := s.repo.Get(ctx, tenantID, releaseID)
	if err != nil {
		return nil, err
	}
	if release.Status == domain.ReleaseStatusDraft || release.Status == domain.ReleaseStatusRolledBack {
		return nil, domain.ErrReleaseInvalidState
	}
	from := release.Status
	release.Status = domain.ReleaseStatusRolledBack
	op := operation(release, from, release.Status, reason, operatorID, release.BaselineVersion)
	if err := s.repo.Transition(ctx, release, op, nil); err != nil {
		return nil, err
	}
	return release, nil
}

func operation(r *model.KBReleaseRequest, from, to, reason string, operator uint, target string) *model.KBReleaseOperation {
	return &model.KBReleaseOperation{TenantID: r.TenantID, ReleaseID: r.ID, FromStatus: from, ToStatus: to, Reason: strings.TrimSpace(reason), OperatorID: operator, TargetVersion: target}
}

// ReleaseWorkflowRepository 定义发布聚合的事务持久化端口。
type ReleaseWorkflowRepository interface {
	Create(context.Context, *model.KBReleaseRequest, *model.KBReleaseOperation) error
	Get(context.Context, uint64, uint64) (*model.KBReleaseRequest, error)
	Transition(context.Context, *model.KBReleaseRequest, *model.KBReleaseOperation, *model.KBReleaseObservation) error
}
