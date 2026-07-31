package domain

import (
	"strings"
	"testing"
)

// healthySnapshot 构造一个 Trace 完整、无异常的快照。
func healthySnapshot() TraceSnapshot {
	return TraceSnapshot{
		RequestID:      "req_diag_healthy",
		TraceVersion:   TraceVersionV2,
		DebugAvailable: true,
		RerankBefore: []DiagnosisCandidate{
			{ChunkID: "c1", Score: 0.9},
			{ChunkID: "c2", Score: 0.8},
		},
		RerankAfter: []DiagnosisCandidate{
			{ChunkID: "c1", Score: 0.95},
			{ChunkID: "c2", Score: 0.85},
		},
		CandidateScores:    []float64{0.95, 0.85},
		CandidateCount:     2,
		CandidateTopK:      2,
		FinalTopK:          2,
		EvidenceGateResult: "pass",
		FinalCount:         2,
		OriginalQuery:      "试用期员工如何审批？",
		StageDurations:     map[string]int64{"retrieval": 48},
	}
}

func findingByCode(findings []RetrievalFinding, code string) (RetrievalFinding, bool) {
	for _, finding := range findings {
		if finding.Code == code {
			return finding, true
		}
	}
	return RetrievalFinding{}, false
}

func TestDiagnoseRetrievalRules(t *testing.T) {
	tests := []struct {
		name           string
		snapshot       TraceSnapshot
		wantStatus     string
		wantConfidence float64
		wantCodes      []string
	}{
		{
			name:           "完整 Trace 无异常",
			snapshot:       healthySnapshot(),
			wantStatus:     DiagnosisStatusHealthy,
			wantConfidence: 0.80,
			wantCodes:      nil,
		},
		{
			name: "Trace 缺失为唯一 finding",
			snapshot: func() TraceSnapshot {
				snapshot := healthySnapshot()
				snapshot.DebugAvailable = false
				snapshot.TraceVersion = ""
				return snapshot
			}(),
			wantStatus:     DiagnosisStatusInsufficientTrace,
			wantConfidence: 1.00,
			wantCodes:      []string{FindingCodeTraceIncomplete},
		},
		{
			name: "contract gaps 非空",
			snapshot: func() TraceSnapshot {
				snapshot := healthySnapshot()
				snapshot.ContractGaps = []string{"rerank_results", " "}
				return snapshot
			}(),
			wantStatus:     DiagnosisStatusInsufficientTrace,
			wantConfidence: 1.00,
			wantCodes:      []string{FindingCodeTraceIncomplete},
		},
		{
			name: "链路降级",
			snapshot: func() TraceSnapshot {
				snapshot := healthySnapshot()
				snapshot.DegradationEnabled = true
				snapshot.DegradationReason = "reranker_unavailable"
				return snapshot
			}(),
			wantStatus:     DiagnosisStatusCritical,
			wantConfidence: 1.00,
			wantCodes:      []string{FindingCodePipelineDegraded},
		},
		{
			name: "路由报错",
			snapshot: func() TraceSnapshot {
				snapshot := healthySnapshot()
				snapshot.RouteErrors = []string{"sparse: bm25 timeout"}
				return snapshot
			}(),
			wantStatus:     DiagnosisStatusCritical,
			wantConfidence: 1.00,
			wantCodes:      []string{FindingCodePipelineDegraded},
		},
		{
			name: "Reranker fallback",
			snapshot: func() TraceSnapshot {
				snapshot := healthySnapshot()
				snapshot.RerankFallback = true
				return snapshot
			}(),
			wantStatus:     DiagnosisStatusCritical,
			wantConfidence: 1.00,
			wantCodes:      []string{FindingCodePipelineDegraded},
		},
		{
			name: "Rerank 把候选挤出 final_top_k",
			snapshot: func() TraceSnapshot {
				snapshot := healthySnapshot()
				snapshot.FinalTopK = 1
				snapshot.CandidateCount = 1
				snapshot.CandidateScores = []float64{0.95}
				snapshot.RerankAfter = []DiagnosisCandidate{
					{ChunkID: "c2", Score: 0.95},
					{ChunkID: "c1", Score: 0.4},
				}
				return snapshot
			}(),
			wantStatus:     DiagnosisStatusWarning,
			wantConfidence: 0.85,
			wantCodes:      []string{FindingCodeRerankDemotion},
		},
		{
			name: "Rerank 后候选消失",
			snapshot: func() TraceSnapshot {
				snapshot := healthySnapshot()
				snapshot.FinalTopK = 1
				snapshot.CandidateCount = 1
				snapshot.CandidateScores = []float64{0.95}
				snapshot.RerankAfter = []DiagnosisCandidate{{ChunkID: "c9", Score: 0.95}}
				return snapshot
			}(),
			wantStatus:     DiagnosisStatusWarning,
			wantConfidence: 0.85,
			wantCodes:      []string{FindingCodeRerankDemotion},
		},
		{
			name: "Rerank 数组为空不产生降级 finding",
			snapshot: func() TraceSnapshot {
				snapshot := healthySnapshot()
				snapshot.RerankBefore = nil
				snapshot.RerankAfter = nil
				return snapshot
			}(),
			wantStatus:     DiagnosisStatusHealthy,
			wantConfidence: 0.80,
			wantCodes:      nil,
		},
		{
			name: "TopK 边界分差过小",
			snapshot: func() TraceSnapshot {
				snapshot := healthySnapshot()
				snapshot.CandidateTopK = 20
				snapshot.FinalTopK = 2
				snapshot.CandidateCount = 3
				snapshot.CandidateScores = []float64{0.95, 0.85, 0.82}
				snapshot.RerankAfter = append(snapshot.RerankAfter, DiagnosisCandidate{ChunkID: "c3", Score: 0.82})
				snapshot.RerankBefore = append(snapshot.RerankBefore, DiagnosisCandidate{ChunkID: "c3", Score: 0.7})
				return snapshot
			}(),
			wantStatus:     DiagnosisStatusWarning,
			wantConfidence: 0.80,
			wantCodes:      []string{FindingCodeTopKTruncationRisk},
		},
		{
			name: "存在截断原因也触发 TopK 风险",
			snapshot: func() TraceSnapshot {
				snapshot := healthySnapshot()
				snapshot.FinalTopK = 1
				snapshot.CandidateCount = 2
				snapshot.CandidateScores = []float64{0.95, 0.10}
				snapshot.RerankBefore = nil
				snapshot.RerankAfter = nil
				snapshot.TruncateReason = "token_budget"
				return snapshot
			}(),
			wantStatus:     DiagnosisStatusWarning,
			wantConfidence: 0.80,
			wantCodes:      []string{FindingCodeTopKTruncationRisk},
		},
		{
			name: "候选数等于 final_top_k 不触发 TopK 风险",
			snapshot: func() TraceSnapshot {
				snapshot := healthySnapshot()
				snapshot.CandidateTopK = 2
				snapshot.FinalTopK = 2
				snapshot.TruncateReason = "token_budget"
				return snapshot
			}(),
			wantStatus:     DiagnosisStatusHealthy,
			wantConfidence: 0.80,
			wantCodes:      nil,
		},
		{
			name: "Evidence Gate 拒答",
			snapshot: func() TraceSnapshot {
				snapshot := healthySnapshot()
				snapshot.EvidenceGateResult = "refused"
				snapshot.RefusalReason = "No-Retrieval-Hit"
				snapshot.FinalCount = 0
				return snapshot
			}(),
			wantStatus:     DiagnosisStatusCritical,
			wantConfidence: 1.00,
			wantCodes:      []string{FindingCodeEvidenceInsufficient},
		},
		{
			name: "结果为空且有拒答原因",
			snapshot: func() TraceSnapshot {
				snapshot := healthySnapshot()
				snapshot.EvidenceGateResult = "pass"
				snapshot.RefusalReason = "Out-Of-KB-Scope"
				snapshot.FinalCount = 0
				return snapshot
			}(),
			wantStatus:     DiagnosisStatusCritical,
			wantConfidence: 1.00,
			wantCodes:      []string{FindingCodeEvidenceInsufficient},
		},
		{
			name: "降级与 TopK 风险同时存在",
			snapshot: func() TraceSnapshot {
				snapshot := healthySnapshot()
				snapshot.DegradationEnabled = true
				snapshot.FinalTopK = 1
				snapshot.CandidateCount = 2
				snapshot.CandidateScores = []float64{0.95, 0.93}
				snapshot.RerankBefore = nil
				snapshot.RerankAfter = nil
				return snapshot
			}(),
			wantStatus:     DiagnosisStatusCritical,
			wantConfidence: 1.00,
			wantCodes:      []string{FindingCodePipelineDegraded, FindingCodeTopKTruncationRisk},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := DiagnoseRetrieval(tt.snapshot)

			if result.DiagnosticVersion != DiagnosticVersion {
				t.Fatalf("diagnostic_version = %q", result.DiagnosticVersion)
			}
			if result.Status != tt.wantStatus {
				t.Fatalf("status = %q, want %q, findings=%v", result.Status, tt.wantStatus, result.Findings)
			}
			if result.Confidence != tt.wantConfidence {
				t.Fatalf("confidence = %v, want %v", result.Confidence, tt.wantConfidence)
			}
			if len(result.Findings) != len(tt.wantCodes) {
				t.Fatalf("findings count = %d, want %d, findings=%v", len(result.Findings), len(tt.wantCodes), result.Findings)
			}
			for _, code := range tt.wantCodes {
				finding, ok := findingByCode(result.Findings, code)
				if !ok {
					t.Fatalf("missing finding %s in %v", code, result.Findings)
				}
				if finding.Stage == "" || finding.Severity == "" || finding.Summary == "" {
					t.Fatalf("finding %s incomplete: %+v", code, finding)
				}
				if len(finding.Evidence) == 0 || len(finding.Evidence) > MaxEvidenceCount {
					t.Fatalf("finding %s evidence = %v", code, finding.Evidence)
				}
				if len(finding.Suggestions) == 0 || len(finding.Suggestions) > MaxSuggestionCount {
					t.Fatalf("finding %s suggestions = %v", code, finding.Suggestions)
				}
				if finding.Confidence <= 0 || finding.Confidence > 1 {
					t.Fatalf("finding %s confidence = %v", code, finding.Confidence)
				}
			}
		})
	}
}

func TestDiagnoseRetrievalRerankEvidenceKeepsFactsWithoutContent(t *testing.T) {
	snapshot := healthySnapshot()
	snapshot.FinalTopK = 1
	snapshot.CandidateCount = 1
	snapshot.CandidateScores = []float64{0.95}
	snapshot.RerankAfter = []DiagnosisCandidate{
		{ChunkID: "c2", Score: 0.95},
		{ChunkID: "c1", Score: 0.30},
	}

	result := DiagnoseRetrieval(snapshot)
	finding, ok := findingByCode(result.Findings, FindingCodeRerankDemotion)
	if !ok {
		t.Fatalf("missing rerank finding: %v", result.Findings)
	}
	joined := strings.Join(finding.Evidence, "|")
	if !strings.Contains(joined, "chunk_id=c1") || !strings.Contains(joined, "排名") {
		t.Fatalf("evidence should include chunk_id and ranks: %v", finding.Evidence)
	}
}

func TestDiagnoseRetrievalTruncatesQueriesSafely(t *testing.T) {
	snapshot := healthySnapshot()
	snapshot.OriginalQuery = strings.Repeat("试", MaxQueryRunes+20)
	snapshot.RewrittenQuery = strings.Repeat("审", MaxQueryRunes+1)

	result := DiagnoseRetrieval(snapshot)

	if got := len([]rune(result.Summary.OriginalQuery)); got != MaxQueryRunes {
		t.Fatalf("original_query runes = %d, want %d", got, MaxQueryRunes)
	}
	if got := len([]rune(result.Summary.RewrittenQuery)); got != MaxQueryRunes {
		t.Fatalf("rewritten_query runes = %d, want %d", got, MaxQueryRunes)
	}
	if !strings.HasPrefix(result.Summary.OriginalQuery, "试") {
		t.Fatalf("truncation broke UTF-8: %q", result.Summary.OriginalQuery)
	}
}

func TestDiagnoseRetrievalDropsNegativeStageDurations(t *testing.T) {
	snapshot := healthySnapshot()
	snapshot.StageDurations = map[string]int64{"retrieval": 48, "rerank": -1, " ": 3}

	result := DiagnoseRetrieval(snapshot)

	if len(result.Summary.StageDurationsMs) != 1 {
		t.Fatalf("stage durations = %v", result.Summary.StageDurationsMs)
	}
	if result.Summary.StageDurationsMs["retrieval"] != 48 {
		t.Fatalf("retrieval duration = %v", result.Summary.StageDurationsMs)
	}
}

func TestDiagnoseRetrievalEvidenceTruncatedByRunes(t *testing.T) {
	snapshot := healthySnapshot()
	snapshot.DebugAvailable = false
	snapshot.ContractGaps = []string{strings.Repeat("字", MaxEvidenceRunes+50)}

	result := DiagnoseRetrieval(snapshot)
	finding, ok := findingByCode(result.Findings, FindingCodeTraceIncomplete)
	if !ok {
		t.Fatal("missing trace finding")
	}
	for _, item := range finding.Evidence {
		if len([]rune(item)) > MaxEvidenceRunes {
			t.Fatalf("evidence too long: %d runes", len([]rune(item)))
		}
	}
}
