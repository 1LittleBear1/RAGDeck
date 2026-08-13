package domain

import "testing"

func TestBuildReportConclusionRejectsGateRegression(t *testing.T) {
	report := &Report{DatasetSize: 100, Gate: GateResult{Passed: false, Checks: []GateCheck{{Name: "mrr_delta", Passed: false, Status: "failed"}}}}
	got := BuildReportConclusion(report)
	if !got.Conclusive || got.ReleaseDecision != "rejected" || len(got.Regressions) != 1 || got.Regressions[0] != "mrr_delta" {
		t.Fatalf("unexpected conclusion: %+v", got)
	}
}

func TestBuildReportConclusionKeepsSmallSampleInconclusive(t *testing.T) {
	report := &Report{DatasetSize: 12, Gate: GateResult{Passed: true, Checks: []GateCheck{{Name: "recall_at_k_delta", Passed: true, Status: "passed"}}}}
	got := BuildReportConclusion(report)
	if got.Conclusive || got.Improvement != "unknown" || got.ReleaseDecision != "hold" {
		t.Fatalf("small sample must not produce a definite conclusion: %+v", got)
	}
}

func TestBuildReportConclusionKeepsMissingTestInconclusive(t *testing.T) {
	report := &Report{DatasetSize: 100, Gate: GateResult{Passed: true, Checks: []GateCheck{{Name: "citation_recall_delta", Passed: true, Status: "skipped"}}}}
	got := BuildReportConclusion(report)
	if got.Conclusive || got.Status != "inconclusive" {
		t.Fatalf("missing test must not produce a definite conclusion: %+v", got)
	}
}
