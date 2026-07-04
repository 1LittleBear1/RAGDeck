package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"interview-agents/internal/contexts/governance/domain"
)

// mockGateDataCollector 测试用 GateDataCollector mock。
type mockGateDataCollector struct {
	input domain.GateInput
	err   error
}

func (m *mockGateDataCollector) CollectGateInput(ctx context.Context, since, until time.Time) (domain.GateInput, error) {
	return m.input, m.err
}

func TestGateServiceEvaluate(t *testing.T) {
	collector := &mockGateDataCollector{
		input: domain.GateInput{
			CostPer1KQueries:        10,
			CostDataAvailable:       domain.DataAvailable,
			AuditCoverageRate:       0.8,
			AuditDataAvailable:      domain.DataAvailable,
			CollectionHealthScore:   0.7,
			IndexDataAvailable:      domain.DataAvailable,
			ExperimentDataAvailable: domain.DataAvailable,
			ReleaseDataAvailable:    domain.DataAvailable,
		},
	}
	svc := NewGateService(collector)
	result, err := svc.Evaluate(context.Background(), time.Now().Add(-24*time.Hour), time.Now())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.Passed {
		t.Fatalf("expected gate passed, risks=%v", result.Risks)
	}
}

func TestGateServiceEvaluateDAOError(t *testing.T) {
	collector := &mockGateDataCollector{
		err: errors.New("db connection failed"),
	}
	svc := NewGateService(collector)
	_, err := svc.Evaluate(context.Background(), time.Now().Add(-24*time.Hour), time.Now())
	if err == nil {
		t.Fatal("expected error on DAO failure")
	}
}

func TestGateServiceEvaluatePhase4Acceptance(t *testing.T) {
	collector := &mockGateDataCollector{
		input: domain.GateInput{
			CostPer1KQueries:        10,
			CostDataAvailable:       domain.DataAvailable,
			AuditCoverageRate:       0.8,
			AuditDataAvailable:      domain.DataAvailable,
			CollectionHealthScore:   0.7,
			IndexDataAvailable:      domain.DataAvailable,
			ExperimentDataAvailable: domain.DataAvailable,
			ReleaseDataAvailable:    domain.DataAvailable,
		},
	}
	svc := NewGateService(collector)
	result, err := svc.EvaluatePhase4Acceptance(context.Background(), time.Now().Add(-24*time.Hour), time.Now())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.Passed {
		t.Fatalf("expected gate passed in phase4 mode, risks=%v", result.Risks)
	}
	if !result.ExperimentGuardPassed || !result.ReleaseGuardPassed {
		t.Fatal("expected experiment and release guards passed in phase4 mode")
	}
}

func TestGateServiceEvaluatePhase4AcceptanceIgnoresError(t *testing.T) {
	collector := &mockGateDataCollector{
		input: domain.GateInput{
			CostPer1KQueries:        10,
			CostDataAvailable:       domain.DataAvailable,
			AuditCoverageRate:       0.8,
			AuditDataAvailable:      domain.DataAvailable,
			CollectionHealthScore:   0.7,
			IndexDataAvailable:      domain.DataAvailable,
		},
		err: errors.New("partial failure"),
	}
	svc := NewGateService(collector)
	result, err := svc.EvaluatePhase4Acceptance(context.Background(), time.Now().Add(-24*time.Hour), time.Now())
	if err != nil {
		t.Fatalf("phase4 mode should ignore DAO error, got: %v", err)
	}
	if !result.Passed {
		t.Fatalf("expected gate passed in phase4 mode despite partial error, risks=%v", result.Risks)
	}
}

// mockStrategyFlagPort 测试用 StrategyFlagPort mock。
type mockStrategyFlagPort struct {
	flags []domain.FlagState
	err   error
}

func (m *mockStrategyFlagPort) ListFlags(ctx context.Context) ([]domain.FlagState, error) {
	return m.flags, m.err
}
func (m *mockStrategyFlagPort) UpdateFlag(ctx context.Context, req domain.UpdateFlagRequest) (domain.FlagState, error) {
	if m.err != nil {
		return domain.FlagState{}, m.err
	}
	return domain.FlagState{FlagKey: req.FlagKey, Enabled: req.Enabled, Status: req.Status}, nil
}
func (m *mockStrategyFlagPort) ListVersions(ctx context.Context, flagKey string) ([]domain.VersionRecord, error) {
	return nil, nil
}
func (m *mockStrategyFlagPort) GetVersion(ctx context.Context, versionID string) (domain.VersionRecord, bool, error) {
	return domain.VersionRecord{}, false, nil
}
func (m *mockStrategyFlagPort) Rollback(ctx context.Context, req domain.RollbackRequest) (domain.RollbackResult, error) {
	return domain.RollbackResult{}, m.err
}
func (m *mockStrategyFlagPort) ListOperations(ctx context.Context, flagKey string) ([]domain.OperationRecord, error) {
	return nil, nil
}

func TestStrategyGovernanceServiceUpdateFlagValidation(t *testing.T) {
	port := &mockStrategyFlagPort{}
	svc := NewStrategyGovernanceService(port)

	// 无效 flagKey 应被校验拦截
	_, err := svc.UpdateFlag(context.Background(), domain.UpdateFlagRequest{
		FlagKey: "RAG_UNKNOWN",
		Status:  domain.FlagStatusEnabled,
		Reason:  "test",
	})
	if err == nil {
		t.Fatal("expected validation error for unknown flag")
	}

	// 空 reason 应被校验拦截
	_, err = svc.UpdateFlag(context.Background(), domain.UpdateFlagRequest{
		FlagKey: domain.FlagStrategicTopK,
		Status:  domain.FlagStatusEnabled,
		Reason:  "",
	})
	if err == nil {
		t.Fatal("expected validation error for empty reason")
	}

	// 合法请求应通过
	_, err = svc.UpdateFlag(context.Background(), domain.UpdateFlagRequest{
		FlagKey:           domain.FlagStrategicTopK,
		Enabled:           true,
		Status:            domain.FlagStatusEnabled,
		RolloutPercentage: 100,
		Reason:            "rollout",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestStrategyGovernanceServiceRollbackValidation(t *testing.T) {
	port := &mockStrategyFlagPort{}
	svc := NewStrategyGovernanceService(port)

	_, err := svc.Rollback(context.Background(), domain.RollbackRequest{
		TargetVersion: domain.StrategyTargetPhase2Baseline,
		Reason:        "",
	})
	if err == nil {
		t.Fatal("expected validation error for empty reason")
	}
}
