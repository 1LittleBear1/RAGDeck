package application

import (
	"context"
	"errors"
	"testing"

	"interview-agents/internal/contexts/governance/domain"
	"interview-agents/internal/model"
)

type releaseWorkflowMemoryRepo struct {
	release      *model.KBReleaseRequest
	ops          []*model.KBReleaseOperation
	observations []*model.KBReleaseObservation
}

func (r *releaseWorkflowMemoryRepo) Create(_ context.Context, release *model.KBReleaseRequest, op *model.KBReleaseOperation) error {
	release.ID, op.ReleaseID = 1, 1
	r.release = release
	r.ops = append(r.ops, op)
	return nil
}
func (r *releaseWorkflowMemoryRepo) Get(_ context.Context, tenantID, id uint64) (*model.KBReleaseRequest, error) {
	if r.release == nil || r.release.TenantID != tenantID || r.release.ID != id {
		return nil, domain.ErrReleaseNotFound
	}
	copy := *r.release
	return &copy, nil
}
func (r *releaseWorkflowMemoryRepo) Transition(_ context.Context, release *model.KBReleaseRequest, op *model.KBReleaseOperation, observation *model.KBReleaseObservation) error {
	r.release = release
	r.ops = append(r.ops, op)
	if observation != nil {
		r.observations = append(r.observations, observation)
	}
	return nil
}

func validRelease(gatePassed bool) *model.KBReleaseRequest {
	return &model.KBReleaseRequest{TenantID: 7, ReleaseKey: "release-1", DatasetID: 2, DatasetVersion: "v3", EvalRunID: "run-4", BaselineVersion: "base-v1", CandidateVersion: "cand-v2", RiskLevel: "high", OfflineGatePassed: gatePassed, CreatedBy: 9}
}

func TestReleaseWorkflowNormalRollout(t *testing.T) {
	repo := &releaseWorkflowMemoryRepo{}
	svc := NewReleaseWorkflowService(repo)
	release := validRelease(true)
	if err := svc.Create(context.Background(), release); err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{domain.ReleaseStatusInternal, domain.ReleaseStatusCanary} {
		if _, err := svc.Advance(context.Background(), 7, 1, status, "正常放量", 9); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.Observe(context.Background(), 7, 1, &model.KBReleaseObservation{SampleSize: 100, QualityDelta: 0.1, Healthy: true}, 9); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Advance(context.Background(), 7, 1, domain.ReleaseStatusFull, "观测通过", 9); err != nil {
		t.Fatal(err)
	}
	if repo.release.Status != domain.ReleaseStatusFull || len(repo.observations) != 1 {
		t.Fatalf("unexpected rollout: %+v", repo.release)
	}
}

func TestReleaseWorkflowBlocksHighRiskWithoutGate(t *testing.T) {
	repo := &releaseWorkflowMemoryRepo{}
	svc := NewReleaseWorkflowService(repo)
	release := validRelease(false)
	if err := svc.Create(context.Background(), release); err != nil {
		t.Fatal(err)
	}
	repo.release.Status = domain.ReleaseStatusObserving
	_, err := svc.Advance(context.Background(), 7, 1, domain.ReleaseStatusFull, "尝试全量", 9)
	if !errors.Is(err, domain.ErrReleaseGateBlocked) {
		t.Fatalf("got %v", err)
	}
}

func TestReleaseWorkflowPauseAndRollbackToExplicitBaseline(t *testing.T) {
	repo := &releaseWorkflowMemoryRepo{}
	svc := NewReleaseWorkflowService(repo)
	release := validRelease(true)
	if err := svc.Create(context.Background(), release); err != nil {
		t.Fatal(err)
	}
	repo.release.Status = domain.ReleaseStatusCanary
	if _, err := svc.Observe(context.Background(), 7, 1, &model.KBReleaseObservation{SampleSize: 30, ErrorRateDelta: 0.2, Healthy: false}, 9); err != nil {
		t.Fatal(err)
	}
	if repo.release.Status != domain.ReleaseStatusPaused {
		t.Fatalf("status=%s", repo.release.Status)
	}
	if _, err := svc.Rollback(context.Background(), 7, 1, "异常回滚", 9); err != nil {
		t.Fatal(err)
	}
	last := repo.ops[len(repo.ops)-1]
	if repo.release.Status != domain.ReleaseStatusRolledBack || last.TargetVersion != "base-v1" {
		t.Fatalf("release=%+v op=%+v", repo.release, last)
	}
}

func TestReleaseWorkflowTenantIsolation(t *testing.T) {
	repo := &releaseWorkflowMemoryRepo{}
	svc := NewReleaseWorkflowService(repo)
	release := validRelease(true)
	if err := svc.Create(context.Background(), release); err != nil {
		t.Fatal(err)
	}
	_, err := svc.Advance(context.Background(), 8, 1, domain.ReleaseStatusInternal, "越权", 9)
	if !errors.Is(err, domain.ErrReleaseNotFound) {
		t.Fatalf("got %v", err)
	}
}
