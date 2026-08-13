package interfaces

import "interview-agents/internal/contexts/retrieval/domain"

// DiagnosisRequestDTO 表示诊断读取请求，不依赖 HTTP 细节。
type DiagnosisRequestDTO struct {
	RequestID string `json:"request_id"`
	Detail    string `json:"detail,omitempty"`
}

// RetrievalDiagnosisDTO 表示 retrieval-diagnosis-v1 的 compact 响应数据。
type RetrievalDiagnosisDTO struct {
	RequestID         string                `json:"request_id"`
	TraceVersion      string                `json:"trace_version"`
	DiagnosticVersion string                `json:"diagnostic_version"`
	Status            string                `json:"status"`
	Confidence        float64               `json:"confidence"`
	Findings          []RetrievalFindingDTO `json:"findings"`
	Summary           DiagnosisSummaryDTO   `json:"summary"`
}

// RetrievalFindingDTO 表示单条检索诊断结论。
type RetrievalFindingDTO struct {
	Code        string   `json:"code"`
	Stage       string   `json:"stage"`
	Severity    string   `json:"severity"`
	Summary     string   `json:"summary"`
	Evidence    []string `json:"evidence"`
	Suggestions []string `json:"suggestions"`
	Confidence  float64  `json:"confidence"`
}

// DiagnosisSummaryDTO 表示 compact 诊断摘要。
type DiagnosisSummaryDTO struct {
	OriginalQuery      string           `json:"original_query"`
	RewrittenQuery     string           `json:"rewritten_query"`
	CandidateTopK      int              `json:"candidate_top_k"`
	FinalTopK          int              `json:"final_top_k"`
	EvidenceGateResult string           `json:"evidence_gate_result"`
	Degraded           bool             `json:"degraded"`
	StageDurationsMs   map[string]int64 `json:"stage_durations_ms"`
}

// ToRetrievalDiagnosisDTO 把领域诊断结果转换为契约 DTO。
// 所有数组字段都保证为非 nil，避免 JSON 输出 null 破坏 Pi 侧严格校验。
func ToRetrievalDiagnosisDTO(diagnosis domain.RetrievalDiagnosis) RetrievalDiagnosisDTO {
	findings := make([]RetrievalFindingDTO, 0, len(diagnosis.Findings))
	for _, finding := range diagnosis.Findings {
		findings = append(findings, RetrievalFindingDTO{
			Code:        finding.Code,
			Stage:       finding.Stage,
			Severity:    finding.Severity,
			Summary:     finding.Summary,
			Evidence:    nonNilStrings(finding.Evidence),
			Suggestions: nonNilStrings(finding.Suggestions),
			Confidence:  finding.Confidence,
		})
	}

	durations := make(map[string]int64, len(diagnosis.Summary.StageDurationsMs))
	for key, value := range diagnosis.Summary.StageDurationsMs {
		durations[key] = value
	}

	return RetrievalDiagnosisDTO{
		RequestID:         diagnosis.RequestID,
		TraceVersion:      diagnosis.TraceVersion,
		DiagnosticVersion: diagnosis.DiagnosticVersion,
		Status:            diagnosis.Status,
		Confidence:        diagnosis.Confidence,
		Findings:          findings,
		Summary: DiagnosisSummaryDTO{
			OriginalQuery:      diagnosis.Summary.OriginalQuery,
			RewrittenQuery:     diagnosis.Summary.RewrittenQuery,
			CandidateTopK:      diagnosis.Summary.CandidateTopK,
			FinalTopK:          diagnosis.Summary.FinalTopK,
			EvidenceGateResult: diagnosis.Summary.EvidenceGateResult,
			Degraded:           diagnosis.Summary.Degraded,
			StageDurationsMs:   durations,
		},
	}
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}
