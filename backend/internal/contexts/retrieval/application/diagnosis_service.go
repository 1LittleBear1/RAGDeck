package application

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"interview-agents/internal/contexts/retrieval/domain"
)

// 诊断读取的业务错误，Handler 负责映射为 HTTP 状态码与错误码。
var (
	// ErrDiagnosisInvalidRequest 请求参数非法。
	ErrDiagnosisInvalidRequest = errors.New("diagnosis request invalid")
	// ErrDiagnosisPermissionDenied 缺少权限、跨 API Key 或请求 KB 超出 Key Scope。
	ErrDiagnosisPermissionDenied = errors.New("diagnosis permission denied")
	// ErrDiagnosisTraceNotFound 作用域内找不到该 request_id。
	ErrDiagnosisTraceNotFound = errors.New("diagnosis trace not found")
	// ErrDiagnosisTraceNotReady 检索日志已存在但 Trace 尚未完成持久化。
	ErrDiagnosisTraceNotReady = errors.New("diagnosis trace not ready")
	// ErrDiagnosisFailed Trace 解码、规则执行或审计写入失败。
	ErrDiagnosisFailed = errors.New("diagnosis failed")
)

// DiagnosisDetailCompact 本阶段唯一允许的 detail 取值。
const DiagnosisDetailCompact = "compact"

// maxRequestIDLength request_id 去除首尾空格后的最大长度。
const maxRequestIDLength = 64

// DiagnosisQuery 诊断读取请求，由 Handler 从 HTTP 请求与认证身份转换而来。
type DiagnosisQuery struct {
	RequestID    string
	Detail       string
	TenantID     uint64
	APIKeyID     uint64
	UserID       uint
	AllowedKBIDs []uint64
}

// DiagnosisService 检索诊断应用服务，负责归属校验、KB Scope 校验、诊断编排与审计。
type DiagnosisService struct {
	traces domain.RetrieveTraceReaderPort
	audit  domain.DiagnosisAuditPort
}

// NewDiagnosisService 创建检索诊断应用服务。
func NewDiagnosisService(
	traces domain.RetrieveTraceReaderPort,
	audit domain.DiagnosisAuditPort,
) *DiagnosisService {
	return &DiagnosisService{traces: traces, audit: audit}
}

// Diagnose 读取指定请求的 Trace 并输出 compact 诊断结果。
func (s *DiagnosisService) Diagnose(ctx context.Context, query DiagnosisQuery) (domain.RetrievalDiagnosis, error) {
	empty := domain.RetrievalDiagnosis{}

	requestID := strings.TrimSpace(query.RequestID)
	if requestID == "" || len(requestID) > maxRequestIDLength {
		return empty, fmt.Errorf("%w: request_id", ErrDiagnosisInvalidRequest)
	}
	detail := strings.TrimSpace(query.Detail)
	if detail == "" {
		detail = DiagnosisDetailCompact
	}
	if detail != DiagnosisDetailCompact {
		return empty, fmt.Errorf("%w: detail", ErrDiagnosisInvalidRequest)
	}
	if query.TenantID == 0 || query.APIKeyID == 0 {
		return empty, fmt.Errorf("%w: 缺少租户或 API Key 归属", ErrDiagnosisPermissionDenied)
	}
	if s == nil || s.traces == nil || s.audit == nil {
		return empty, fmt.Errorf("%w: 诊断依赖不可用", ErrDiagnosisFailed)
	}

	record, err := s.traces.FindTrace(ctx, domain.TraceScope{
		TenantID:  query.TenantID,
		APIKeyID:  query.APIKeyID,
		RequestID: requestID,
	})
	if err != nil {
		if errors.Is(err, domain.ErrTraceNotFound) {
			return empty, fmt.Errorf("%w: %s", ErrDiagnosisTraceNotFound, requestID)
		}
		return empty, fmt.Errorf("查询检索 Trace 失败: %w", err)
	}
	if record == nil {
		return empty, fmt.Errorf("%w: %s", ErrDiagnosisTraceNotFound, requestID)
	}
	if !kbScopeAllowed(record.KBIDs, query.AllowedKBIDs) {
		return empty, fmt.Errorf("%w: 请求知识库超出 API Key 范围", ErrDiagnosisPermissionDenied)
	}
	if strings.TrimSpace(record.RawTrace) == "" {
		return empty, fmt.Errorf("%w: %s", ErrDiagnosisTraceNotReady, requestID)
	}

	trace, err := DecodeDebugTraceResponse(record.RawTrace)
	if err != nil {
		return empty, fmt.Errorf("%w: Trace 解码失败", ErrDiagnosisFailed)
	}
	if trace == nil {
		return empty, fmt.Errorf("%w: %s", ErrDiagnosisTraceNotReady, requestID)
	}

	diagnosis := domain.DiagnoseRetrieval(buildTraceSnapshot(requestID, record, trace))

	auditEvent := domain.DiagnosisAuditEvent{
		RequestID:    requestID,
		TenantID:     query.TenantID,
		APIKeyID:     query.APIKeyID,
		UserID:       record.UserID,
		KBIDs:        append([]uint64(nil), record.KBIDs...),
		Status:       diagnosis.Status,
		FindingCodes: findingCodes(diagnosis.Findings),
		Result:       "success",
	}
	if err := s.audit.RecordDiagnosisRead(ctx, auditEvent); err != nil {
		return empty, fmt.Errorf("%w: 诊断审计写入失败: %v", ErrDiagnosisFailed, err)
	}

	return diagnosis, nil
}

// buildTraceSnapshot 把 Debug Trace 响应转换为领域诊断快照，不做任何阈值判断。
func buildTraceSnapshot(requestID string, record *domain.TraceRecord, trace *DebugTraceResponse) domain.TraceSnapshot {
	traceVersion := ""
	if trace.DebugAvailable {
		traceVersion = domain.TraceVersionV2
	}

	rerankBefore := toDiagnosisCandidates(trace.RerankResults.Before)
	rerankAfter := toDiagnosisCandidates(trace.RerankResults.After)

	candidates := rerankAfter
	if len(candidates) == 0 {
		candidates = toDiagnosisCandidates(trace.FusionResults.After)
	}
	scores := make([]float64, 0, len(candidates))
	for _, candidate := range candidates {
		scores = append(scores, candidate.Score)
	}

	routeErrors := make([]string, 0, len(trace.RouteHits))
	for _, route := range trace.RouteHits {
		if strings.TrimSpace(route.Error) == "" {
			continue
		}
		routeErrors = append(routeErrors, strings.TrimSpace(route.Route)+": "+strings.TrimSpace(route.Error))
	}

	stageDurations := make(map[string]int64, len(trace.StageDurations))
	for key, value := range trace.StageDurations {
		stageDurations[key] = value
	}

	return domain.TraceSnapshot{
		RequestID:          requestID,
		TraceVersion:       traceVersion,
		DebugAvailable:     trace.DebugAvailable,
		ContractGaps:       append([]string(nil), trace.ContractGaps...),
		DegradationEnabled: trace.Degradation.Enabled,
		DegradationReason:  trace.Degradation.Reason,
		RouteErrors:        routeErrors,
		RerankFallback:     trace.RerankResults.Fallback,
		RerankReason:       trace.RerankResults.Reason,
		RerankBefore:       rerankBefore,
		RerankAfter:        rerankAfter,
		CandidateScores:    scores,
		CandidateCount:     len(candidates),
		CandidateTopK:      trace.TopKDecision.CandidateTopK,
		FinalTopK:          trace.TopKDecision.FinalTopK,
		TruncateReason:     trace.FilterResults.TruncateReason,
		EvidenceGateResult: trace.EvidenceGate.EvidenceGateResult,
		RefusalReason:      trace.EvidenceGate.RefusalReason,
		FinalCount:         record.FinalCount,
		OriginalQuery:      trace.OriginalQuery,
		RewrittenQuery:     trace.RewrittenQuery,
		StageDurations:     stageDurations,
	}
}

// toDiagnosisCandidates 只保留 chunk_id 和分数，丢弃正文与 metadata。
func toDiagnosisCandidates(documents []DebugDocument) []domain.DiagnosisCandidate {
	if len(documents) == 0 {
		return nil
	}
	result := make([]domain.DiagnosisCandidate, 0, len(documents))
	for _, document := range documents {
		score := document.RerankScore
		if score == 0 {
			score = document.Score
		}
		result = append(result, domain.DiagnosisCandidate{
			ChunkID: strings.TrimSpace(document.ChunkID),
			Score:   score,
		})
	}
	return result
}

// kbScopeAllowed 校验请求涉及的知识库全部在 API Key 范围内；无法确认时一律拒绝。
func kbScopeAllowed(requestKBIDs, allowedKBIDs []uint64) bool {
	if len(requestKBIDs) == 0 || len(allowedKBIDs) == 0 {
		return false
	}
	allowed := make(map[uint64]struct{}, len(allowedKBIDs))
	for _, kbID := range allowedKBIDs {
		allowed[kbID] = struct{}{}
	}
	for _, kbID := range requestKBIDs {
		if _, ok := allowed[kbID]; !ok {
			return false
		}
	}
	return true
}

func findingCodes(findings []domain.RetrievalFinding) []string {
	codes := make([]string, 0, len(findings))
	for _, finding := range findings {
		codes = append(codes, finding.Code)
	}
	return codes
}
