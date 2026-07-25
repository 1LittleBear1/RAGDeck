package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"interview-agents/internal/contexts/evaluation/domain"
)

type fakeJudge struct {
	version string
	verdict domain.JudgeVerdict
	err     error
}

func (f fakeJudge) Version() string { return f.version }
func (f fakeJudge) Evaluate(context.Context, domain.JudgeInput) (domain.JudgeVerdict, error) {
	return f.verdict, f.err
}

type judgeResultMemoryRepo struct{ saved *domain.JudgeResult }

func (r *judgeResultMemoryRepo) Create(_ context.Context, result *domain.JudgeResult) error {
	result.ID = 1
	r.saved = result
	return nil
}
func (r *judgeResultMemoryRepo) Get(context.Context, uint64, uint64) (*domain.JudgeResult, error) {
	return r.saved, nil
}

type judgeDatasetRepo struct{ dataset *domain.EvalDataset }

func (r judgeDatasetRepo) Create(context.Context, *domain.EvalDataset) error { return nil }
func (r judgeDatasetRepo) GetByID(context.Context, uint64) (*domain.EvalDataset, error) {
	return r.dataset, nil
}
func (r judgeDatasetRepo) ListWithFilter(context.Context, domain.EvalDatasetFilter) ([]*domain.EvalDataset, int64, error) {
	return nil, 0, nil
}
func (r judgeDatasetRepo) UpdateMetadata(context.Context, uint64, domain.EvalDatasetMetadata) error {
	return nil
}
func (r judgeDatasetRepo) MarkValidated(context.Context, uint64, string, int) error { return nil }
func (r judgeDatasetRepo) UpdateCaseCount(context.Context, uint64, int) error       { return nil }

func judgeRequest() JudgeCalibrationRequest {
	return JudgeCalibrationRequest{TenantID: 7, RunID: "run-1", CaseID: "case-1", GoldenDatasetID: 3, GoldenDatasetVersion: 2, Query: "q", Answer: "a", GroundTruth: "g", DeterministicMetrics: map[string]float64{"recall": 0.8}}
}
func goldenDataset(tenant uint64) *domain.EvalDataset {
	return &domain.EvalDataset{ID: 3, TenantID: tenant, Version: 2, Purpose: domain.EvalDatasetPurposeGroundTruth}
}

func TestJudgeServicePersistsVersionedShadowResult(t *testing.T) {
	repo := &judgeResultMemoryRepo{}
	svc := NewJudgeService(fakeJudge{version: "judge-v2", verdict: domain.JudgeVerdict{Score: 0.9, Reason: "一致"}}, repo, judgeDatasetRepo{goldenDataset(7)})
	result, err := svc.Calibrate(context.Background(), judgeRequest())
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != domain.JudgeStatusSucceeded || result.JudgeVersion != "judge-v2" || result.GoldenDatasetVersion != 2 {
		t.Fatalf("result=%+v", result)
	}
}
func TestJudgeServiceDegradesToMetricsAndManualReview(t *testing.T) {
	repo := &judgeResultMemoryRepo{}
	svc := NewJudgeService(fakeJudge{version: "judge-v2", err: errors.New("timeout")}, repo, judgeDatasetRepo{goldenDataset(7)})
	result, err := svc.Calibrate(context.Background(), judgeRequest())
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != domain.JudgeStatusDegraded || !result.ManualReviewRequired || result.FallbackMetrics != "{\"recall\":0.8}" {
		t.Fatalf("result=%+v", result)
	}
}
func TestJudgeServiceRejectsCrossTenantGoldenDataset(t *testing.T) {
	svc := NewJudgeService(fakeJudge{version: "judge-v2"}, &judgeResultMemoryRepo{}, judgeDatasetRepo{goldenDataset(8)})
	if _, err := svc.Calibrate(context.Background(), judgeRequest()); err == nil {
		t.Fatal("expected tenant isolation error")
	}
}

var _ = time.Time{}
