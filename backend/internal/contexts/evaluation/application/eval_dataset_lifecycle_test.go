package application

import (
	"context"
	"testing"

	"interview-agents/internal/contexts/evaluation/domain"
)

type lifecycleDatasetRepo struct {
	source  *domain.EvalDataset
	created *domain.EvalDataset
}

func (r *lifecycleDatasetRepo) Create(_ context.Context, d *domain.EvalDataset) error {
	d.ID = 11
	r.created = d
	return nil
}
func (r *lifecycleDatasetRepo) GetByID(context.Context, uint64) (*domain.EvalDataset, error) {
	return r.source, nil
}
func (r *lifecycleDatasetRepo) ListWithFilter(context.Context, domain.EvalDatasetFilter) ([]*domain.EvalDataset, int64, error) {
	return nil, 0, nil
}
func (r *lifecycleDatasetRepo) UpdateMetadata(context.Context, uint64, domain.EvalDatasetMetadata) error {
	return nil
}
func (r *lifecycleDatasetRepo) MarkValidated(context.Context, uint64, string, int) error { return nil }
func (r *lifecycleDatasetRepo) UpdateCaseCount(context.Context, uint64, int) error       { return nil }

type lifecycleCaseRepo struct {
	source  []*domain.EvalCase
	created []*domain.EvalCase
}

func (r *lifecycleCaseRepo) Create(_ context.Context, c *domain.EvalCase) error {
	copied := *c
	r.created = append(r.created, &copied)
	return nil
}
func (r *lifecycleCaseRepo) GetByID(context.Context, uint64) (*domain.EvalCase, error) {
	return nil, nil
}
func (r *lifecycleCaseRepo) ListAllByDatasetID(context.Context, uint64) ([]*domain.EvalCase, error) {
	return r.source, nil
}
func (r *lifecycleCaseRepo) ListWithFilter(context.Context, domain.EvalCaseFilter) ([]*domain.EvalCase, int64, error) {
	return nil, 0, nil
}
func (r *lifecycleCaseRepo) CountByDatasetID(context.Context, uint64) (int64, error) {
	return int64(len(r.created)), nil
}
func (r *lifecycleCaseRepo) ExistsByDatasetIDAndCaseKey(context.Context, uint64, string) (bool, error) {
	return false, nil
}
func (r *lifecycleCaseRepo) UpdateValidation(context.Context, uint64, uint64, string, []string) error {
	return nil
}

func TestCloneDatasetCreatesNextEditableVersion(t *testing.T) {
	datasets := &lifecycleDatasetRepo{source: &domain.EvalDataset{ID: 7, TenantID: 3, Version: 4, Name: "golden", Status: domain.EvalDatasetStatusReady}}
	cases := &lifecycleCaseRepo{source: []*domain.EvalCase{{ID: 5, DatasetID: 7, CaseKey: "case-1", ValidationStatus: domain.EvalCaseValidationStatusValid}}}
	clone, err := NewEvalDatasetService(datasets, cases).CloneDataset(context.Background(), 7, 9)
	if err != nil {
		t.Fatal(err)
	}
	if clone.Version != 5 || clone.Status != domain.EvalDatasetStatusDraft || clone.ParentID == nil || *clone.ParentID != 7 || len(cases.created) != 1 || cases.created[0].DatasetID != 11 || cases.created[0].ValidationStatus != domain.EvalCaseValidationStatusUnchecked {
		t.Fatalf("invalid clone: %#v cases=%#v", clone, cases.created)
	}
}

func TestCreateCaseRejectsReadyDatasetMutation(t *testing.T) {
	service := NewEvalDatasetService(&lifecycleDatasetRepo{source: &domain.EvalDataset{ID: 7, Status: domain.EvalDatasetStatusReady}}, &lifecycleCaseRepo{})
	if _, err := service.CreateCase(context.Background(), CreateCaseRequest{DatasetID: 7, CaseKey: "case", Query: "q", TopK: 1}); err == nil {
		t.Fatal("ready dataset mutation should fail")
	}
}
