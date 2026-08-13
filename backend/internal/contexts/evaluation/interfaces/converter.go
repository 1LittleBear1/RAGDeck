package interfaces

import (
	"interview-agents/internal/contexts/evaluation/application"
	"interview-agents/internal/contexts/evaluation/domain"
)

// FailureMetricsDTO 失败用例的单策略指标。
type FailureMetricsDTO struct {
	RecallAtK        float64 `json:"recall_at_k"`
	MRR              float64 `json:"mrr"`
	NDCG             float64 `json:"ndcg"`
	CitationAccuracy float64 `json:"citation_accuracy"`
	LatencyMS        int64   `json:"latency_ms"`
}

// FailureDeltaDTO 失败用例的基线与候选指标差异。
type FailureDeltaDTO struct {
	RecallDelta           float64 `json:"recall_delta"`
	MRRDelta              float64 `json:"mrr_delta"`
	NDCGDelta             float64 `json:"ndcg_delta"`
	CitationAccuracyDelta float64 `json:"citation_accuracy_delta"`
	LatencyDeltaMS        int64   `json:"latency_delta_ms"`
}

// FailureCaseDTO 失败用例的完整信息。
type FailureCaseDTO struct {
	CaseID             string            `json:"case_id"`
	Query              string            `json:"query"`
	QueryType          string            `json:"query_type,omitempty"`
	Tags               []string          `json:"tags,omitempty"`
	FailureReason      string            `json:"failure_reason"`
	FailureReasons     []string          `json:"failure_reasons"`
	BaselineMetrics    FailureMetricsDTO `json:"baseline_metrics"`
	CandidateMetrics   FailureMetricsDTO `json:"candidate_metrics"`
	Delta              FailureDeltaDTO   `json:"delta"`
	BaselineRequestID  string            `json:"baseline_request_id,omitempty"`
	CandidateRequestID string            `json:"candidate_request_id,omitempty"`
}

// FailureCaseListResponse 失败用例列表响应。
type FailureCaseListResponse struct {
	Items    []FailureCaseDTO `json:"items"`
	Total    int64            `json:"total"`
	Page     int              `json:"page"`
	PageSize int              `json:"page_size"`
}

// ConvertFailureCase 将 application 层 FailureCase 转换为 DTO。
func ConvertFailureCase(fc application.FailureCase) FailureCaseDTO {
	return FailureCaseDTO{
		CaseID:         fc.CaseID,
		Query:          fc.Query,
		QueryType:      fc.QueryType,
		Tags:           fc.Tags,
		FailureReason:  fc.FailureReason,
		FailureReasons: append([]string(nil), fc.FailureReasons...),
		BaselineMetrics: FailureMetricsDTO{
			RecallAtK:        fc.BaselineMetrics.RecallAtK,
			MRR:              fc.BaselineMetrics.MRR,
			NDCG:             fc.BaselineMetrics.NDCG,
			CitationAccuracy: fc.BaselineMetrics.CitationAccuracy,
			LatencyMS:        fc.BaselineMetrics.LatencyMS,
		},
		CandidateMetrics: FailureMetricsDTO{
			RecallAtK:        fc.CandidateMetrics.RecallAtK,
			MRR:              fc.CandidateMetrics.MRR,
			NDCG:             fc.CandidateMetrics.NDCG,
			CitationAccuracy: fc.CandidateMetrics.CitationAccuracy,
			LatencyMS:        fc.CandidateMetrics.LatencyMS,
		},
		Delta: FailureDeltaDTO{
			RecallDelta:           fc.Delta.RecallDelta,
			MRRDelta:              fc.Delta.MRRDelta,
			NDCGDelta:             fc.Delta.NDCGDelta,
			CitationAccuracyDelta: fc.Delta.CitationAccuracyDelta,
			LatencyDeltaMS:        fc.Delta.LatencyDeltaMS,
		},
		BaselineRequestID:  fc.BaselineRequestID,
		CandidateRequestID: fc.CandidateRequestID,
	}
}

// ConvertFailureCaseList 将 application 层失败用例列表转换为 DTO 列表。
func ConvertFailureCaseList(result *application.FailureCaseListResult) FailureCaseListResponse {
	items := make([]FailureCaseDTO, 0, len(result.Items))
	for _, item := range result.Items {
		items = append(items, ConvertFailureCase(item))
	}
	return FailureCaseListResponse{
		Items:    items,
		Total:    result.Total,
		Page:     result.Page,
		PageSize: result.PageSize,
	}
}

// ValidationIssueDTO 校验问题 DTO。
type ValidationIssueDTO struct {
	CaseID  uint64   `json:"case_id"`
	CaseKey string   `json:"case_key"`
	Errors  []string `json:"errors"`
}

// ValidationResponseDTO 校验结果响应 DTO。
type ValidationResponseDTO struct {
	DatasetID      uint64               `json:"dataset_id"`
	Status         string               `json:"status"`
	CaseCount      int                  `json:"case_count"`
	ValidCount     int                  `json:"valid_count"`
	InvalidCount   int                  `json:"invalid_count"`
	UncheckedCount int                  `json:"unchecked_count"`
	Issues         []ValidationIssueDTO `json:"issues"`
}

// ConvertValidationResult 将 application 层校验结果转换为 DTO。
func ConvertValidationResult(result *application.ValidationResult) ValidationResponseDTO {
	issues := make([]ValidationIssueDTO, 0, len(result.Issues))
	for _, issue := range result.Issues {
		issues = append(issues, ValidationIssueDTO{
			CaseID:  issue.CaseID,
			CaseKey: issue.CaseKey,
			Errors:  issue.Errors,
		})
	}
	return ValidationResponseDTO{
		DatasetID:      result.DatasetID,
		Status:         result.Status,
		CaseCount:      result.CaseCount,
		ValidCount:     result.ValidCount,
		InvalidCount:   result.InvalidCount,
		UncheckedCount: result.UncheckedCount,
		Issues:         issues,
	}
}

// ImportResultDTO 导入结果响应 DTO。
type ImportResultDTO struct {
	Imported int              `json:"imported"`
	Failed   int              `json:"failed"`
	Errors   []ImportErrorDTO `json:"errors"`
}

// ImportErrorDTO 导入错误 DTO。
type ImportErrorDTO struct {
	Index   int    `json:"index"`
	CaseKey string `json:"case_key,omitempty"`
	Message string `json:"message"`
}

// ConvertImportResult 将 application 层导入结果转换为 DTO。
func ConvertImportResult(result *application.ImportResult) ImportResultDTO {
	errors := make([]ImportErrorDTO, 0, len(result.Errors))
	for _, e := range result.Errors {
		errors = append(errors, ImportErrorDTO{
			Index:   e.Index,
			CaseKey: e.CaseKey,
			Message: e.Message,
		})
	}
	return ImportResultDTO{
		Imported: result.Imported,
		Failed:   result.Failed,
		Errors:   errors,
	}
}

// Ensure domain import is used (for types referenced in DTOs above).
var _ domain.EvalRun
