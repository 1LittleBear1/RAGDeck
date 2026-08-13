package domain

import "testing"

// 场景：缺少历史 Debug Trace（legacy_debug_trace_missing）只能产生 TRACE_INCOMPLETE，
// 不能被判定为真实链路降级，状态必须是 insufficient_trace。
func TestDiagnoseRetrievalLegacyDebugTraceMissingIsNotDegradation(t *testing.T) {
	snapshot := TraceSnapshot{
		RequestID:          "req-legacy-missing",
		DebugAvailable:     false,
		ContractGaps:       []string{"route_hits", "rerank_results"},
		DegradationEnabled: true,
		DegradationReason:  LegacyDebugTraceMissingReason,
		CandidateTopK:      5,
		FinalTopK:          3,
		FinalCount:         3,
		EvidenceGateResult: "disabled",
		OriginalQuery:      "试用期员工如何审批？",
	}

	diagnosis := DiagnoseRetrieval(snapshot)

	if len(diagnosis.Findings) != 1 {
		t.Fatalf("findings = %+v, want only TRACE_INCOMPLETE", diagnosis.Findings)
	}
	if diagnosis.Findings[0].Code != FindingCodeTraceIncomplete {
		t.Fatalf("finding code = %s, want %s", diagnosis.Findings[0].Code, FindingCodeTraceIncomplete)
	}
	if diagnosis.Status != DiagnosisStatusInsufficientTrace {
		t.Fatalf("status = %s, want %s", diagnosis.Status, DiagnosisStatusInsufficientTrace)
	}
	for _, finding := range diagnosis.Findings {
		if finding.Code == FindingCodePipelineDegraded {
			t.Fatal("PIPELINE_DEGRADED must not be produced for legacy_debug_trace_missing")
		}
		if finding.Severity == SeverityCritical {
			t.Fatalf("severity = %s, want non-critical", finding.Severity)
		}
	}
	if diagnosis.Summary.Degraded {
		t.Fatal("summary.degraded = true, want false")
	}
}

// 场景：真实的 Reranker fallback 仍必须输出 PIPELINE_DEGRADED。
func TestDiagnoseRetrievalRealRerankFallbackStillDegraded(t *testing.T) {
	snapshot := TraceSnapshot{
		RequestID:      "req-real-fallback",
		TraceVersion:   TraceVersionV2,
		DebugAvailable: true,
		RerankFallback: true,
		RerankReason:   "rerank_timeout",
		CandidateTopK:  5,
		FinalTopK:      3,
		FinalCount:     3,
	}

	diagnosis := DiagnoseRetrieval(snapshot)

	found := false
	for _, finding := range diagnosis.Findings {
		if finding.Code == FindingCodePipelineDegraded {
			found = true
			if finding.Severity != SeverityCritical {
				t.Fatalf("severity = %s, want critical", finding.Severity)
			}
		}
	}
	if !found {
		t.Fatalf("findings = %+v, want PIPELINE_DEGRADED", diagnosis.Findings)
	}
	if diagnosis.Status != DiagnosisStatusCritical {
		t.Fatalf("status = %s, want %s", diagnosis.Status, DiagnosisStatusCritical)
	}
}

// 场景：真实降级（非 legacy 原因）仍必须输出 PIPELINE_DEGRADED。
func TestDiagnoseRetrievalRealDegradationStillDegraded(t *testing.T) {
	snapshot := TraceSnapshot{
		RequestID:          "req-real-degraded",
		TraceVersion:       TraceVersionV2,
		DebugAvailable:     true,
		DegradationEnabled: true,
		DegradationReason:  "sparse_route_unavailable",
		CandidateTopK:      5,
		FinalTopK:          3,
		FinalCount:         3,
	}

	diagnosis := DiagnoseRetrieval(snapshot)

	if diagnosis.Status != DiagnosisStatusCritical {
		t.Fatalf("status = %s, want %s", diagnosis.Status, DiagnosisStatusCritical)
	}
	if !diagnosis.Summary.Degraded {
		t.Fatal("summary.degraded = false, want true")
	}
}

// 场景：Trace 完整且无异常时为 healthy，置信度固定 0.80。
func TestDiagnoseRetrievalHealthyWhenTraceComplete(t *testing.T) {
	snapshot := TraceSnapshot{
		RequestID:          "req-healthy",
		TraceVersion:       TraceVersionV2,
		DebugAvailable:     true,
		CandidateTopK:      3,
		FinalTopK:          3,
		FinalCount:         3,
		EvidenceGateResult: "disabled",
	}

	diagnosis := DiagnoseRetrieval(snapshot)

	if diagnosis.Status != DiagnosisStatusHealthy {
		t.Fatalf("status = %s, want %s", diagnosis.Status, DiagnosisStatusHealthy)
	}
	if len(diagnosis.Findings) != 0 {
		t.Fatalf("findings = %+v, want empty", diagnosis.Findings)
	}
	if diagnosis.Confidence != healthyConfidence {
		t.Fatalf("confidence = %v, want %v", diagnosis.Confidence, healthyConfidence)
	}
	if diagnosis.DiagnosticVersion != DiagnosticVersion {
		t.Fatalf("diagnostic_version = %s, want %s", diagnosis.DiagnosticVersion, DiagnosticVersion)
	}
}
