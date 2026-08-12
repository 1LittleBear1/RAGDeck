package application

import (
	"context"
	"fmt"
	"strings"

	"interview-agents/internal/contexts/evaluation/domain"
	myerrors "interview-agents/internal/errors"
)

// FailureMetrics 失败用例的单策略指标。
type FailureMetrics struct {
	RecallAtK        float64
	MRR              float64
	NDCG             float64
	CitationAccuracy float64
	LatencyMS        int64
}

// FailureDelta 失败用例的基线与候选指标差异。
type FailureDelta struct {
	RecallDelta           float64
	MRRDelta              float64
	NDCGDelta             float64
	CitationAccuracyDelta float64
	LatencyDeltaMS        int64
}

// FailureCase 失败用例的完整信息。
type FailureCase struct {
	CaseID             string
	Query              string
	QueryType          string
	Tags               []string
	FailureReason      string
	FailureReasons     []string
	BaselineMetrics    FailureMetrics
	CandidateMetrics   FailureMetrics
	Delta              FailureDelta
	BaselineRequestID  string
	CandidateRequestID string
}

// FailureCaseFilter 失败用例列表过滤条件。
type FailureCaseFilter struct {
	FailureReason string
	QueryType     string
	Tag           string
	Page          int
	PageSize      int
}

// FailureCaseListResult 失败用例列表结果。
type FailureCaseListResult struct {
	Items    []FailureCase
	Total    int64
	Page     int
	PageSize int
}

// EvalReportService 评估报告应用服务。
type EvalReportService struct {
	runRepo           domain.EvalRunRepository
	reportStore       domain.EvalReportStore
	retrieveLogFinder domain.RetrieveLogFinder
}

// NewEvalReportService 创建评估报告应用服务。
func NewEvalReportService(
	runRepo domain.EvalRunRepository,
	reportStore domain.EvalReportStore,
	retrieveLogFinder domain.RetrieveLogFinder,
) *EvalReportService {
	return &EvalReportService{
		runRepo:           runRepo,
		reportStore:       reportStore,
		retrieveLogFinder: retrieveLogFinder,
	}
}

// GetReport 获取评估报告。
func (s *EvalReportService) GetReport(ctx context.Context, runID string) (*domain.Report, error) {
	run, err := s.mustSucceededRun(ctx, runID)
	if err != nil {
		return nil, err
	}
	report, err := s.reportStore.Load(ctx, run.ReportPath)
	if err != nil {
		return nil, err
	}
	report.Conclusion = domain.BuildReportConclusion(report)
	return report, nil
}

// ListFailureCases 获取失败用例列表。
func (s *EvalReportService) ListFailureCases(ctx context.Context, runID string, filter FailureCaseFilter) (*FailureCaseListResult, error) {
	run, err := s.mustSucceededRun(ctx, runID)
	if err != nil {
		return nil, err
	}

	report, err := s.reportStore.Load(ctx, run.ReportPath)
	if err != nil {
		return nil, err
	}

	baselineResult, candidateResult, err := resolveBaselineCandidateResults(report)
	if err != nil {
		return nil, err
	}

	baselineTraceMap := s.buildTraceAvailabilityMap(ctx, run.RunID, run.BaselineProfile, baselineResult.Queries)
	candidateTraceMap := s.buildTraceAvailabilityMap(ctx, run.RunID, run.CandidateProfile, candidateResult.Queries)

	failureReasonFilter := strings.TrimSpace(filter.FailureReason)
	queryTypeFilter := strings.TrimSpace(filter.QueryType)
	tagFilter := strings.TrimSpace(filter.Tag)

	items := make([]FailureCase, 0)
	baselineByID := make(map[string]domain.QueryMetrics, len(baselineResult.Queries))
	for _, query := range baselineResult.Queries {
		baselineByID[query.QueryID] = query
	}

	for _, candidateQuery := range candidateResult.Queries {
		baselineQuery, ok := baselineByID[candidateQuery.QueryID]
		if !ok {
			continue
		}

		failureReasons := classifyFailureReasons(report, baselineQuery, candidateQuery)
		if len(failureReasons) == 0 {
			continue
		}
		if failureReasonFilter != "" && !stringSliceContains(failureReasons, failureReasonFilter) {
			continue
		}
		if queryTypeFilter != "" && !strings.EqualFold(candidateQuery.QueryType, queryTypeFilter) {
			continue
		}
		if tagFilter != "" && !stringSliceContains(candidateQuery.Tags, tagFilter) {
			continue
		}

		item := FailureCase{
			CaseID:         candidateQuery.QueryID,
			Query:          candidateQuery.Query,
			QueryType:      candidateQuery.QueryType,
			Tags:           append([]string(nil), candidateQuery.Tags...),
			FailureReason:  failureReasons[0],
			FailureReasons: failureReasons,
			BaselineMetrics: FailureMetrics{
				RecallAtK:        baselineQuery.RecallAtK,
				MRR:              baselineQuery.MRR,
				NDCG:             baselineQuery.NDCG,
				CitationAccuracy: baselineQuery.CitationAccuracy,
				LatencyMS:        baselineQuery.Latency.Milliseconds(),
			},
			CandidateMetrics: FailureMetrics{
				RecallAtK:        candidateQuery.RecallAtK,
				MRR:              candidateQuery.MRR,
				NDCG:             candidateQuery.NDCG,
				CitationAccuracy: candidateQuery.CitationAccuracy,
				LatencyMS:        candidateQuery.Latency.Milliseconds(),
			},
			Delta: FailureDelta{
				RecallDelta:           candidateQuery.RecallAtK - baselineQuery.RecallAtK,
				MRRDelta:              candidateQuery.MRR - baselineQuery.MRR,
				NDCGDelta:             candidateQuery.NDCG - baselineQuery.NDCG,
				CitationAccuracyDelta: candidateQuery.CitationAccuracy - baselineQuery.CitationAccuracy,
				LatencyDeltaMS:        candidateQuery.Latency.Milliseconds() - baselineQuery.Latency.Milliseconds(),
			},
		}
		if baselineTraceMap[item.CaseID] {
			item.BaselineRequestID = domain.BuildEvalRequestID(run.RunID, run.BaselineProfile, item.CaseID)
		}
		if candidateTraceMap[item.CaseID] {
			item.CandidateRequestID = domain.BuildEvalRequestID(run.RunID, run.CandidateProfile, item.CaseID)
		}
		items = append(items, item)
	}

	total := int64(len(items))
	page := filter.Page
	pageSize := filter.PageSize
	start := (page - 1) * pageSize
	if start > len(items) {
		start = len(items)
	}
	end := start + pageSize
	if end > len(items) {
		end = len(items)
	}

	return &FailureCaseListResult{
		Items:    items[start:end],
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

// mustSucceededRun 校验运行已成功并返回运行实体。
func (s *EvalReportService) mustSucceededRun(ctx context.Context, runID string) (*domain.EvalRun, error) {
	runID = strings.TrimSpace(runID)
	if runID == "" {
		return nil, myerrors.NewInvalidParamError("run_id is required")
	}

	run, err := s.runRepo.GetByRunID(ctx, runID)
	if err != nil {
		return nil, err
	}
	if run.Status != domain.EvalRunStatusSucceeded {
		return nil, myerrors.NewInvalidParamError("evaluation report is not ready")
	}
	if strings.TrimSpace(run.ReportPath) == "" {
		return nil, myerrors.NewNotFoundError("evaluation report")
	}
	return run, nil
}

// buildTraceAvailabilityMap 构建用例 ID 到检索日志是否存在的映射。
func (s *EvalReportService) buildTraceAvailabilityMap(ctx context.Context, runID string, profileName string, queries []domain.QueryMetrics) map[string]bool {
	requestIDs := make([]string, 0, len(queries))
	caseToRequestID := make(map[string]string, len(queries))
	for _, query := range queries {
		requestID := domain.BuildEvalRequestID(runID, profileName, query.QueryID)
		requestIDs = append(requestIDs, requestID)
		caseToRequestID[query.QueryID] = requestID
	}

	available := make(map[string]bool, len(queries))
	if len(requestIDs) == 0 {
		return available
	}

	existing, err := s.retrieveLogFinder.FindExistingRequestIDs(ctx, requestIDs)
	if err != nil {
		return available
	}
	for caseID, requestID := range caseToRequestID {
		available[caseID] = existing[requestID]
	}
	return available
}

// resolveBaselineCandidateResults 从报告中解析基线与候选策略结果。
func resolveBaselineCandidateResults(report *domain.Report) (*domain.StrategyResult, *domain.StrategyResult, error) {
	var baselineResult *domain.StrategyResult
	var candidateResult *domain.StrategyResult
	for i := range report.Results {
		if report.Results[i].Strategy.Name == report.Baseline {
			baselineResult = &report.Results[i]
		}
		if report.Results[i].Strategy.Name == report.Candidate {
			candidateResult = &report.Results[i]
		}
	}
	if baselineResult == nil || candidateResult == nil {
		return nil, nil, fmt.Errorf("baseline or candidate strategy results are missing")
	}
	return baselineResult, candidateResult, nil
}

// classifyFailureReason 根据基线与候选指标差异判定失败原因。
func classifyFailureReasons(report *domain.Report, baseline domain.QueryMetrics, candidate domain.QueryMetrics) []string {
	reasons := make([]string, 0, 6)
	checks := []struct {
		failed bool
		reason string
	}{
		{candidate.RecallAtK < baseline.RecallAtK, "recall_miss"},
		{candidate.CitationAccuracy < baseline.CitationAccuracy, "citation_miss"},
		{candidate.MRR < baseline.MRR, "mrr_drop"},
		{candidate.NDCG < baseline.NDCG, "ndcg_drop"},
		{candidate.Latency > baseline.Latency, "latency_regression"},
		{!report.Gate.Passed, "gate_failed"},
	}
	for _, check := range checks {
		if check.failed {
			reasons = append(reasons, check.reason)
		}
	}
	return reasons
}

func stringSliceContains(items []string, target string) bool {
	target = strings.TrimSpace(target)
	if target == "" {
		return false
	}
	for _, item := range items {
		if strings.EqualFold(strings.TrimSpace(item), target) {
			return true
		}
	}
	return false
}
