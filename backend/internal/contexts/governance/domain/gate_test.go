package domain

import (
	"testing"
	"time"
)

func TestEvaluateGateAllPassed(t *testing.T) {
	now := time.Date(2026, 7, 4, 12, 0, 0, 0, time.UTC)
	input := GateInput{
		GeneratedAt:             now,
		CostPer1KQueries:        10,
		CostDataAvailable:       DataAvailable,
		AuditCoverageRate:       0.8,
		AuditDataAvailable:      DataAvailable,
		CollectionHealthScore:   0.7,
		IndexDataAvailable:      DataAvailable,
		ExperimentErrorDeltas:   []float64{0.05},
		ExperimentDataAvailable: DataAvailable,
		RollbackRecommended:     false,
		ReleaseDataAvailable:    DataAvailable,
	}
	result := EvaluateGate(input, DefaultGateThresholds())

	if !result.Passed {
		t.Fatalf("expected gate passed, got risks=%v", result.Risks)
	}
	if !result.CostGuardPassed || !result.AuditGuardPassed || !result.IndexGuardPassed ||
		!result.ExperimentGuardPassed || !result.ReleaseGuardPassed {
		t.Fatalf("expected all guards passed, got %+v", result)
	}
	if len(result.Risks) != 0 {
		t.Fatalf("expected no risks, got %v", result.Risks)
	}
	if result.RollbackSuccessRate != 1.0 {
		t.Fatalf("expected rollback success rate 1.0, got %f", result.RollbackSuccessRate)
	}
}

func TestEvaluateGateCostFailure(t *testing.T) {
	input := GateInput{
		CostPer1KQueries:        30,
		CostDataAvailable:       DataAvailable,
		AuditCoverageRate:       0.8,
		AuditDataAvailable:      DataAvailable,
		CollectionHealthScore:   0.7,
		IndexDataAvailable:      DataAvailable,
		ExperimentDataAvailable: DataAvailable,
		ReleaseDataAvailable:    DataAvailable,
	}
	result := EvaluateGate(input, DefaultGateThresholds())
	if result.Passed {
		t.Fatal("expected gate failed due to cost")
	}
	if result.CostGuardPassed {
		t.Fatal("expected cost guard failed")
	}
	if result.CostPer1KQueries != 30 {
		t.Fatalf("expected cost per 1k = 30, got %f", result.CostPer1KQueries)
	}
	if len(result.Risks) == 0 {
		t.Fatal("expected risks recorded")
	}
}

func TestEvaluateGateExperimentRegression(t *testing.T) {
	input := GateInput{
		CostPer1KQueries:        10,
		CostDataAvailable:       DataAvailable,
		AuditCoverageRate:       0.8,
		AuditDataAvailable:      DataAvailable,
		CollectionHealthScore:   0.7,
		IndexDataAvailable:      DataAvailable,
		ExperimentErrorDeltas:   []float64{0.05, 0.3},
		ExperimentDataAvailable: DataAvailable,
		ReleaseDataAvailable:    DataAvailable,
	}
	result := EvaluateGate(input, DefaultGateThresholds())
	if result.Passed {
		t.Fatal("expected gate failed due to experiment regression")
	}
	if result.ExperimentGuardPassed {
		t.Fatal("expected experiment guard failed")
	}
	if result.StrategyRegressionRate != 0.3 {
		t.Fatalf("expected strategy regression rate 0.3, got %f", result.StrategyRegressionRate)
	}
}

func TestEvaluateGateReleaseRollbackRecommended(t *testing.T) {
	input := GateInput{
		CostPer1KQueries:        10,
		CostDataAvailable:       DataAvailable,
		AuditCoverageRate:       0.8,
		AuditDataAvailable:      DataAvailable,
		CollectionHealthScore:   0.7,
		IndexDataAvailable:      DataAvailable,
		ExperimentDataAvailable: DataAvailable,
		RollbackRecommended:     true,
		ReleaseDataAvailable:    DataAvailable,
	}
	result := EvaluateGate(input, DefaultGateThresholds())
	if result.Passed {
		t.Fatal("expected gate failed due to release rollback recommended")
	}
	if result.ReleaseGuardPassed {
		t.Fatal("expected release guard failed")
	}
	if result.RollbackSuccessRate != 0.0 {
		t.Fatalf("expected rollback success rate 0.0, got %f", result.RollbackSuccessRate)
	}
}

func TestEvaluateGateCostNoData(t *testing.T) {
	input := GateInput{
		CostDataAvailable:       DataEmpty,
		AuditCoverageRate:       0.8,
		AuditDataAvailable:      DataAvailable,
		CollectionHealthScore:   0.7,
		IndexDataAvailable:      DataAvailable,
		ExperimentDataAvailable: DataAvailable,
		ReleaseDataAvailable:    DataAvailable,
	}
	result := EvaluateGate(input, DefaultGateThresholds())
	if !result.CostGuardPassed {
		t.Fatal("expected cost guard passed when no data")
	}
	if result.CostPer1KQueries != 0 {
		t.Fatalf("expected cost per 1k = 0 when no data, got %f", result.CostPer1KQueries)
	}
}

func TestEvaluateGateAuditNoData(t *testing.T) {
	input := GateInput{
		CostPer1KQueries:        10,
		CostDataAvailable:       DataAvailable,
		AuditDataAvailable:      DataEmpty,
		CollectionHealthScore:   0.7,
		IndexDataAvailable:      DataAvailable,
		ExperimentDataAvailable: DataAvailable,
		ReleaseDataAvailable:    DataAvailable,
	}
	result := EvaluateGate(input, DefaultGateThresholds())
	if !result.AuditGuardPassed {
		t.Fatal("expected audit guard passed when no data")
	}
	if result.AuditCoverageRate != 1.0 {
		t.Fatalf("expected audit coverage rate 1.0 when no data, got %f", result.AuditCoverageRate)
	}
}

func TestEvaluateGateIndexNoData(t *testing.T) {
	input := GateInput{
		CostPer1KQueries:        10,
		CostDataAvailable:       DataAvailable,
		AuditCoverageRate:       0.8,
		AuditDataAvailable:      DataAvailable,
		IndexDataAvailable:      DataEmpty,
		ExperimentDataAvailable: DataAvailable,
		ReleaseDataAvailable:    DataAvailable,
	}
	result := EvaluateGate(input, DefaultGateThresholds())
	if result.IndexGuardPassed {
		t.Fatal("expected index guard failed when no data (consistent with historical behavior)")
	}
	if result.CollectionHealthScore != 0.0 {
		t.Fatalf("expected collection health score 0.0 when no data, got %f", result.CollectionHealthScore)
	}
	if result.Passed {
		t.Fatal("expected gate failed due to index no-data")
	}
}

// TestEvaluateGatePhase4AcceptanceMode 验证 phase4 acceptance 兼容模式：
// experiment 和 release 标记为 DataEmpty 时默认通过，只检查 cost/audit/index。
func TestEvaluateGatePhase4AcceptanceMode(t *testing.T) {
	input := GateInput{
		CostPer1KQueries:        10,
		CostDataAvailable:       DataAvailable,
		AuditCoverageRate:       0.8,
		AuditDataAvailable:      DataAvailable,
		CollectionHealthScore:   0.7,
		IndexDataAvailable:      DataAvailable,
		ExperimentDataAvailable: DataEmpty,
		ReleaseDataAvailable:    DataEmpty,
	}
	result := EvaluateGate(input, DefaultGateThresholds())
	if !result.Passed {
		t.Fatalf("expected gate passed in phase4 acceptance mode, risks=%v", result.Risks)
	}
	if !result.ExperimentGuardPassed || !result.ReleaseGuardPassed {
		t.Fatal("expected experiment and release guards passed in phase4 acceptance mode")
	}
	if result.RollbackSuccessRate != 1.0 {
		t.Fatalf("expected rollback success rate 1.0 in phase4 mode, got %f", result.RollbackSuccessRate)
	}
}

func TestEvaluateGateDataError(t *testing.T) {
	input := GateInput{
		CostDataAvailable:       DataError,
		AuditDataAvailable:      DataAvailable,
		IndexDataAvailable:      DataAvailable,
		ExperimentDataAvailable: DataAvailable,
		ReleaseDataAvailable:    DataAvailable,
	}
	result := EvaluateGate(input, DefaultGateThresholds())
	if result.CostGuardPassed {
		t.Fatal("expected cost guard failed on data error")
	}
	if result.Passed {
		t.Fatal("expected gate failed on data error")
	}
}

func TestEvaluateGateRisksOrder(t *testing.T) {
	input := GateInput{
		CostPer1KQueries:        30,
		CostDataAvailable:       DataAvailable,
		AuditCoverageRate:       0.3,
		AuditDataAvailable:      DataAvailable,
		IndexDataAvailable:      DataEmpty,
		ExperimentErrorDeltas:   []float64{0.5},
		ExperimentDataAvailable: DataAvailable,
		RollbackRecommended:     true,
		ReleaseDataAvailable:    DataAvailable,
	}
	result := EvaluateGate(input, DefaultGateThresholds())
	if len(result.Risks) != 5 {
		t.Fatalf("expected 5 risks, got %d: %v", len(result.Risks), result.Risks)
	}
}
