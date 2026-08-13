package interfaces

import (
	"encoding/json"
	"strings"
	"testing"

	"interview-agents/internal/contexts/retrieval/domain"
)

func TestToRetrievalDiagnosisDTOKeepsContractShape(t *testing.T) {
	dto := ToRetrievalDiagnosisDTO(domain.RetrievalDiagnosis{
		RequestID:         "req_diag_contract_001",
		TraceVersion:      domain.TraceVersionV2,
		DiagnosticVersion: domain.DiagnosticVersion,
		Status:            domain.DiagnosisStatusWarning,
		Confidence:        0.8,
		Findings: []domain.RetrievalFinding{{
			Code:        domain.FindingCodeTopKTruncationRisk,
			Stage:       domain.FindingStageTopK,
			Severity:    domain.SeverityWarning,
			Summary:     "相关候选可能在 TopK 边界被截断",
			Evidence:    []string{"候选数为 20，最终仅保留 5 条"},
			Suggestions: []string{"提高 candidate_top_k 后运行 Baseline/Candidate 评测"},
			Confidence:  0.8,
		}},
		Summary: domain.DiagnosisSummary{
			OriginalQuery:      "试用期员工如何审批？",
			RewrittenQuery:     "试用期员工审批流程",
			CandidateTopK:      20,
			FinalTopK:          5,
			EvidenceGateResult: "pass",
			StageDurationsMs:   map[string]int64{"rewrite": 12},
		},
	})

	encoded, err := json.Marshal(dto)
	if err != nil {
		t.Fatalf("marshal dto: %v", err)
	}

	var payload map[string]interface{}
	if err := json.Unmarshal(encoded, &payload); err != nil {
		t.Fatalf("unmarshal dto: %v", err)
	}

	for _, key := range []string{
		"request_id", "trace_version", "diagnostic_version", "status",
		"confidence", "findings", "summary",
	} {
		if _, ok := payload[key]; !ok {
			t.Fatalf("missing field %q in %s", key, encoded)
		}
	}

	summary, ok := payload["summary"].(map[string]interface{})
	if !ok {
		t.Fatalf("summary shape = %s", encoded)
	}
	for _, key := range []string{
		"original_query", "rewritten_query", "candidate_top_k", "final_top_k",
		"evidence_gate_result", "degraded", "stage_durations_ms",
	} {
		if _, ok := summary[key]; !ok {
			t.Fatalf("missing summary field %q in %s", key, encoded)
		}
	}
}

func TestToRetrievalDiagnosisDTOEmitsEmptyArraysInsteadOfNull(t *testing.T) {
	dto := ToRetrievalDiagnosisDTO(domain.RetrievalDiagnosis{
		RequestID:         "req_diag_healthy",
		DiagnosticVersion: domain.DiagnosticVersion,
		Status:            domain.DiagnosisStatusHealthy,
		Confidence:        0.8,
		Findings: []domain.RetrievalFinding{{
			Code:     domain.FindingCodeTraceIncomplete,
			Stage:    domain.FindingStageTrace,
			Severity: domain.SeverityWarning,
			Summary:  "Trace 不完整",
		}},
	})

	encoded, err := json.Marshal(dto)
	if err != nil {
		t.Fatalf("marshal dto: %v", err)
	}
	if got := string(encoded); strings.Contains(got, "null") {
		t.Fatalf("dto must not contain null: %s", got)
	}
}
