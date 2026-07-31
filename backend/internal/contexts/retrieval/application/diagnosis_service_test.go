package application

import (
	"context"
	"errors"
	"strings"
	"testing"

	"interview-agents/internal/contexts/retrieval/domain"
)

type traceReaderStub struct {
	record *domain.TraceRecord
	err    error
	scopes []domain.TraceScope
}

func (s *traceReaderStub) FindTrace(ctx context.Context, scope domain.TraceScope) (*domain.TraceRecord, error) {
	s.scopes = append(s.scopes, scope)
	if s.err != nil {
		return nil, s.err
	}
	return s.record, nil
}

type diagnosisAuditStub struct {
	events []domain.DiagnosisAuditEvent
	err    error
}

func (s *diagnosisAuditStub) RecordDiagnosisRead(ctx context.Context, event domain.DiagnosisAuditEvent) error {
	s.events = append(s.events, event)
	return s.err
}

func healthyTraceJSON(t *testing.T) string {
	t.Helper()
	trace := DebugTraceResponse{
		RequestID:      "req_diag_001",
		DebugAvailable: true,
		OriginalQuery:  "试用期员工如何审批？",
		RewrittenQuery: "试用期员工审批流程",
		TopKDecision: DebugTraceTopKDecisionResponse{
			CandidateTopK: 2,
			FinalTopK:     2,
		},
		RerankResults: DebugTraceRerankResponse{
			Before: []DebugDocument{{ChunkID: "c1", Score: 0.9}, {ChunkID: "c2", Score: 0.8}},
			After:  []DebugDocument{{ChunkID: "c1", RerankScore: 0.95}, {ChunkID: "c2", RerankScore: 0.85}},
		},
		EvidenceGate:   DebugTraceEvidenceGateResponse{EvidenceGateResult: "pass"},
		StageDurations: map[string]int64{"retrieval": 48},
	}
	encoded := EncodeDebugTraceResponse(trace)
	if encoded == "" {
		t.Fatal("encode trace failed")
	}
	return encoded
}

func newHealthyRecord(t *testing.T) *domain.TraceRecord {
	t.Helper()
	return &domain.TraceRecord{
		RequestID:  "req_diag_001",
		KBIDs:      []uint64{7},
		RawTrace:   healthyTraceJSON(t),
		FinalCount: 2,
		UserID:     11,
	}
}

func newHealthyQuery() DiagnosisQuery {
	return DiagnosisQuery{
		RequestID:    " req_diag_001 ",
		Detail:       "",
		TenantID:     1,
		APIKeyID:     3,
		AllowedKBIDs: []uint64{7, 9},
	}
}

func TestDiagnosisServiceReturnsHealthyDiagnosisWithScopedQueryAndAudit(t *testing.T) {
	traces := &traceReaderStub{record: newHealthyRecord(t)}
	audit := &diagnosisAuditStub{}
	service := NewDiagnosisService(traces, audit)

	diagnosis, err := service.Diagnose(context.Background(), newHealthyQuery())
	if err != nil {
		t.Fatalf("Diagnose() error = %v", err)
	}

	if diagnosis.Status != domain.DiagnosisStatusHealthy {
		t.Fatalf("status = %q, findings=%v", diagnosis.Status, diagnosis.Findings)
	}
	if diagnosis.Confidence != 0.80 {
		t.Fatalf("confidence = %v", diagnosis.Confidence)
	}
	if diagnosis.TraceVersion != domain.TraceVersionV2 {
		t.Fatalf("trace_version = %q", diagnosis.TraceVersion)
	}
	if diagnosis.DiagnosticVersion != domain.DiagnosticVersion {
		t.Fatalf("diagnostic_version = %q", diagnosis.DiagnosticVersion)
	}
	if diagnosis.Summary.RewrittenQuery != "试用期员工审批流程" {
		t.Fatalf("rewritten_query = %q", diagnosis.Summary.RewrittenQuery)
	}

	wantScope := domain.TraceScope{TenantID: 1, APIKeyID: 3, RequestID: "req_diag_001"}
	if len(traces.scopes) != 1 || traces.scopes[0] != wantScope {
		t.Fatalf("scopes = %+v, want %+v", traces.scopes, wantScope)
	}
	if len(audit.events) != 1 {
		t.Fatalf("audit events = %+v", audit.events)
	}
	event := audit.events[0]
	if event.RequestID != "req_diag_001" || event.TenantID != 1 || event.APIKeyID != 3 || event.UserID != 11 {
		t.Fatalf("audit event = %+v", event)
	}
	if event.Status != domain.DiagnosisStatusHealthy || event.Result != "success" {
		t.Fatalf("audit event status = %+v", event)
	}
}

func TestDiagnosisServiceRejectsInvalidRequest(t *testing.T) {
	tests := []struct {
		name  string
		query func(DiagnosisQuery) DiagnosisQuery
	}{
		{name: "request_id 为空", query: func(q DiagnosisQuery) DiagnosisQuery {
			q.RequestID = "   "
			return q
		}},
		{name: "request_id 超长", query: func(q DiagnosisQuery) DiagnosisQuery {
			q.RequestID = strings.Repeat("a", maxRequestIDLength+1)
			return q
		}},
		{name: "detail 非 compact", query: func(q DiagnosisQuery) DiagnosisQuery {
			q.Detail = "full"
			return q
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			traces := &traceReaderStub{record: newHealthyRecord(t)}
			service := NewDiagnosisService(traces, &diagnosisAuditStub{})

			_, err := service.Diagnose(context.Background(), tt.query(newHealthyQuery()))
			if !errors.Is(err, ErrDiagnosisInvalidRequest) {
				t.Fatalf("error = %v, want ErrDiagnosisInvalidRequest", err)
			}
			if len(traces.scopes) != 0 {
				t.Fatalf("invalid request must not query trace: %+v", traces.scopes)
			}
		})
	}
}

func TestDiagnosisServiceRejectsMissingOwnership(t *testing.T) {
	tests := []struct {
		name  string
		query func(DiagnosisQuery) DiagnosisQuery
	}{
		{name: "缺少租户", query: func(q DiagnosisQuery) DiagnosisQuery {
			q.TenantID = 0
			return q
		}},
		{name: "缺少 API Key", query: func(q DiagnosisQuery) DiagnosisQuery {
			q.APIKeyID = 0
			return q
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			traces := &traceReaderStub{record: newHealthyRecord(t)}
			service := NewDiagnosisService(traces, &diagnosisAuditStub{})

			_, err := service.Diagnose(context.Background(), tt.query(newHealthyQuery()))
			if !errors.Is(err, ErrDiagnosisPermissionDenied) {
				t.Fatalf("error = %v, want ErrDiagnosisPermissionDenied", err)
			}
			if len(traces.scopes) != 0 {
				t.Fatalf("unauthorized request must not query trace: %+v", traces.scopes)
			}
		})
	}
}

func TestDiagnosisServiceMapsScopeMissToNotFound(t *testing.T) {
	traces := &traceReaderStub{err: domain.ErrTraceNotFound}
	audit := &diagnosisAuditStub{}
	service := NewDiagnosisService(traces, audit)

	_, err := service.Diagnose(context.Background(), newHealthyQuery())
	if !errors.Is(err, ErrDiagnosisTraceNotFound) {
		t.Fatalf("error = %v, want ErrDiagnosisTraceNotFound", err)
	}
	if len(audit.events) != 0 {
		t.Fatalf("missing trace must not be audited as success: %+v", audit.events)
	}
}

func TestDiagnosisServiceRejectsKBOutsideKeyScope(t *testing.T) {
	tests := []struct {
		name    string
		kbIDs   []uint64
		allowed []uint64
	}{
		{name: "越权 KB", kbIDs: []uint64{7, 8}, allowed: []uint64{7}},
		{name: "Trace 未记录 KB", kbIDs: nil, allowed: []uint64{7}},
		{name: "Key 无 KB 范围", kbIDs: []uint64{7}, allowed: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			record := newHealthyRecord(t)
			record.KBIDs = tt.kbIDs
			audit := &diagnosisAuditStub{}
			service := NewDiagnosisService(&traceReaderStub{record: record}, audit)

			query := newHealthyQuery()
			query.AllowedKBIDs = tt.allowed

			_, err := service.Diagnose(context.Background(), query)
			if !errors.Is(err, ErrDiagnosisPermissionDenied) {
				t.Fatalf("error = %v, want ErrDiagnosisPermissionDenied", err)
			}
			if len(audit.events) != 0 {
				t.Fatalf("denied request must not be audited as success: %+v", audit.events)
			}
		})
	}
}

func TestDiagnosisServiceReportsTraceNotReady(t *testing.T) {
	record := newHealthyRecord(t)
	record.RawTrace = "   "
	service := NewDiagnosisService(&traceReaderStub{record: record}, &diagnosisAuditStub{})

	_, err := service.Diagnose(context.Background(), newHealthyQuery())
	if !errors.Is(err, ErrDiagnosisTraceNotReady) {
		t.Fatalf("error = %v, want ErrDiagnosisTraceNotReady", err)
	}
}

func TestDiagnosisServiceReportsDecodeFailureWithoutLeakingTrace(t *testing.T) {
	record := newHealthyRecord(t)
	record.RawTrace = "{not-json"
	service := NewDiagnosisService(&traceReaderStub{record: record}, &diagnosisAuditStub{})

	_, err := service.Diagnose(context.Background(), newHealthyQuery())
	if !errors.Is(err, ErrDiagnosisFailed) {
		t.Fatalf("error = %v, want ErrDiagnosisFailed", err)
	}
	if strings.Contains(err.Error(), "not-json") {
		t.Fatalf("error must not leak raw trace: %v", err)
	}
}

func TestDiagnosisServiceReportsLegacyTraceAsInsufficient(t *testing.T) {
	trace := DebugTraceResponse{
		RequestID:      "req_diag_001",
		DebugAvailable: false,
		ContractGaps:   []string{"rerank_results"},
		OriginalQuery:  "历史请求",
		TopKDecision:   DebugTraceTopKDecisionResponse{CandidateTopK: 5, FinalTopK: 5},
	}
	record := newHealthyRecord(t)
	record.RawTrace = EncodeDebugTraceResponse(trace)

	audit := &diagnosisAuditStub{}
	service := NewDiagnosisService(&traceReaderStub{record: record}, audit)

	diagnosis, err := service.Diagnose(context.Background(), newHealthyQuery())
	if err != nil {
		t.Fatalf("Diagnose() error = %v", err)
	}
	if diagnosis.Status != domain.DiagnosisStatusInsufficientTrace {
		t.Fatalf("status = %q, findings = %v", diagnosis.Status, diagnosis.Findings)
	}
	if diagnosis.TraceVersion != "" {
		t.Fatalf("trace_version = %q, want empty for legacy trace", diagnosis.TraceVersion)
	}
	if len(audit.events) != 1 || len(audit.events[0].FindingCodes) != 1 {
		t.Fatalf("audit events = %+v", audit.events)
	}
	if audit.events[0].FindingCodes[0] != domain.FindingCodeTraceIncomplete {
		t.Fatalf("audit finding codes = %v", audit.events[0].FindingCodes)
	}
}

func TestDiagnosisServiceFailsWhenAuditWriteFails(t *testing.T) {
	audit := &diagnosisAuditStub{err: errors.New("audit table unavailable")}
	service := NewDiagnosisService(&traceReaderStub{record: newHealthyRecord(t)}, audit)

	_, err := service.Diagnose(context.Background(), newHealthyQuery())
	if !errors.Is(err, ErrDiagnosisFailed) {
		t.Fatalf("error = %v, want ErrDiagnosisFailed", err)
	}
}

func TestDiagnosisServiceRejectsUnavailableDependencies(t *testing.T) {
	service := NewDiagnosisService(nil, nil)

	_, err := service.Diagnose(context.Background(), newHealthyQuery())
	if !errors.Is(err, ErrDiagnosisFailed) {
		t.Fatalf("error = %v, want ErrDiagnosisFailed", err)
	}
}

func TestDiagnosisServiceKeepsRerankAndTopKFindingsFromRealTrace(t *testing.T) {
	trace := DebugTraceResponse{
		RequestID:      "req_diag_002",
		DebugAvailable: true,
		OriginalQuery:  "试用期员工如何审批？",
		TopKDecision:   DebugTraceTopKDecisionResponse{CandidateTopK: 20, FinalTopK: 2},
		RerankResults: DebugTraceRerankResponse{
			Before: []DebugDocument{{ChunkID: "c1", Score: 0.91}, {ChunkID: "c2", Score: 0.90}},
			After: []DebugDocument{
				{ChunkID: "c3", RerankScore: 0.95},
				{ChunkID: "c2", RerankScore: 0.90},
				{ChunkID: "c1", RerankScore: 0.88},
			},
		},
		FilterResults:  DebugTraceFilterResponse{TruncateReason: "token_budget"},
		EvidenceGate:   DebugTraceEvidenceGateResponse{EvidenceGateResult: "pass"},
		StageDurations: map[string]int64{"rerank": 35},
	}
	record := newHealthyRecord(t)
	record.RawTrace = EncodeDebugTraceResponse(trace)

	service := NewDiagnosisService(&traceReaderStub{record: record}, &diagnosisAuditStub{})

	diagnosis, err := service.Diagnose(context.Background(), newHealthyQuery())
	if err != nil {
		t.Fatalf("Diagnose() error = %v", err)
	}
	if diagnosis.Status != domain.DiagnosisStatusWarning {
		t.Fatalf("status = %q, findings=%v", diagnosis.Status, diagnosis.Findings)
	}
	codes := map[string]bool{}
	for _, finding := range diagnosis.Findings {
		codes[finding.Code] = true
		for _, evidence := range finding.Evidence {
			if strings.Contains(evidence, "content") {
				t.Fatalf("evidence must not contain candidate content: %q", evidence)
			}
		}
	}
	if !codes[domain.FindingCodeRerankDemotion] || !codes[domain.FindingCodeTopKTruncationRisk] {
		t.Fatalf("findings = %v", diagnosis.Findings)
	}
	if diagnosis.Summary.CandidateTopK != 20 || diagnosis.Summary.FinalTopK != 2 {
		t.Fatalf("summary = %+v", diagnosis.Summary)
	}
}
