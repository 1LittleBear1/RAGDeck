package application

import (
	"context"
	"strings"
	"testing"
	"time"

	"interview-agents/internal/contexts/evaluation/domain"
)

// TestCreateAndExecuteRunRejectsInvalidProfileBeforeCreate 验证非法 Profile 不会写入运行记录。
func TestCreateAndExecuteRunRejectsInvalidProfileBeforeCreate(t *testing.T) {
	runRepo := &profileValidationRunRepo{}
	service := NewEvalRunService(
		runRepo,
		&profileValidationDatasetRepo{dataset: &domain.EvalDataset{ID: 1, Status: domain.EvalDatasetStatusReady}},
		&profileValidationCaseRepo{cases: []*domain.EvalCase{{ID: 1, DatasetID: 1, CaseKey: "case-1", Query: "test", TopK: 5}}},
		nil,
		nil,
	)

	_, err := service.CreateAndExecuteRun(context.Background(), CreateRunRequest{
		DatasetID: 1,
		Profiles: []domain.StrategyProfile{
			{Name: "baseline", Mode: domain.ProfileModeDense, Baseline: true},
			{Name: "candidate", Mode: domain.ProfileModeHybrid, Candidate: true, FusionStrategy: "unknown"},
		},
	})
	if err == nil {
		t.Fatal("CreateAndExecuteRun() error = nil")
	}
	if !strings.Contains(err.Error(), "candidate") || !strings.Contains(err.Error(), "fusion_strategy") {
		t.Fatalf("error = %q, want profile and field", err)
	}
	if runRepo.created {
		t.Fatal("invalid profile created an evaluation run")
	}
}

type profileValidationRunRepo struct {
	created bool
}

func (r *profileValidationRunRepo) Create(context.Context, *domain.EvalRun) error {
	r.created = true
	return nil
}

func (r *profileValidationRunRepo) GetByRunID(context.Context, string) (*domain.EvalRun, error) {
	return nil, nil
}

func (r *profileValidationRunRepo) ListWithFilter(context.Context, domain.EvalRunFilter) ([]*domain.EvalRun, int64, error) {
	return nil, 0, nil
}

func (r *profileValidationRunRepo) MarkRunning(context.Context, string, time.Time) error { return nil }
func (r *profileValidationRunRepo) MarkSucceeded(context.Context, string, string, time.Time) error {
	return nil
}
func (r *profileValidationRunRepo) MarkFailed(context.Context, string, string, time.Time) error {
	return nil
}
func (r *profileValidationRunRepo) UpdateProgress(context.Context, string, domain.EvalRunProgress) error {
	return nil
}

type profileValidationDatasetRepo struct {
	dataset *domain.EvalDataset
}

func (r *profileValidationDatasetRepo) Create(context.Context, *domain.EvalDataset) error { return nil }
func (r *profileValidationDatasetRepo) GetByID(context.Context, uint64) (*domain.EvalDataset, error) {
	return r.dataset, nil
}
func (r *profileValidationDatasetRepo) ListWithFilter(context.Context, domain.EvalDatasetFilter) ([]*domain.EvalDataset, int64, error) {
	return nil, 0, nil
}
func (r *profileValidationDatasetRepo) UpdateMetadata(context.Context, uint64, domain.EvalDatasetMetadata) error {
	return nil
}
func (r *profileValidationDatasetRepo) MarkValidated(context.Context, uint64, string, int) error {
	return nil
}
func (r *profileValidationDatasetRepo) UpdateCaseCount(context.Context, uint64, int) error {
	return nil
}

type profileValidationCaseRepo struct {
	cases []*domain.EvalCase
}

func (r *profileValidationCaseRepo) Create(context.Context, *domain.EvalCase) error { return nil }
func (r *profileValidationCaseRepo) GetByID(context.Context, uint64) (*domain.EvalCase, error) {
	return nil, nil
}
func (r *profileValidationCaseRepo) ListAllByDatasetID(context.Context, uint64) ([]*domain.EvalCase, error) {
	return r.cases, nil
}
func (r *profileValidationCaseRepo) ListWithFilter(context.Context, domain.EvalCaseFilter) ([]*domain.EvalCase, int64, error) {
	return nil, 0, nil
}
func (r *profileValidationCaseRepo) CountByDatasetID(context.Context, uint64) (int64, error) {
	return int64(len(r.cases)), nil
}
func (r *profileValidationCaseRepo) ExistsByDatasetIDAndCaseKey(context.Context, uint64, string) (bool, error) {
	return false, nil
}
func (r *profileValidationCaseRepo) UpdateValidation(context.Context, uint64, uint64, string, []string) error {
	return nil
}
