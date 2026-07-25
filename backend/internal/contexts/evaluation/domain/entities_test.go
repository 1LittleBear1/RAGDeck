package domain

import "testing"

func TestBuildEvalRequestIDIncludesRunIdentity(t *testing.T) {
	first := BuildEvalRequestID("run-a", "baseline", "case-1")
	second := BuildEvalRequestID("run-b", "baseline", "case-1")
	if first == second {
		t.Fatalf("request ids must differ across runs: %q", first)
	}
	if first != "eval-run-a-baseline-case-1" {
		t.Fatalf("unexpected request id: %q", first)
	}
}
