package application

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"interview-agents/internal/contexts/evaluation/domain"
	myerrors "interview-agents/internal/errors"

	"github.com/google/uuid"
)

// CreateRunRequest 创建评估运行的 application 层请求。
type CreateRunRequest struct {
	TenantID         uint64
	DatasetID        uint64
	BaselineProfile  string
	CandidateProfile string
	Profiles         []domain.StrategyProfile
	GateThresholds   domain.GateThresholds
	CreatedBy        uint
}

// EvalRunService 评估运行应用服务。
type EvalRunService struct {
	runRepo     domain.EvalRunRepository
	datasetRepo domain.EvalDatasetRepository
	caseRepo    domain.EvalCaseRepository
	reportStore domain.EvalReportStore
	executor    domain.EvalRunExecutor
}

// NewEvalRunService 创建评估运行应用服务。
func NewEvalRunService(
	runRepo domain.EvalRunRepository,
	datasetRepo domain.EvalDatasetRepository,
	caseRepo domain.EvalCaseRepository,
	reportStore domain.EvalReportStore,
	executor domain.EvalRunExecutor,
) *EvalRunService {
	return &EvalRunService{
		runRepo:     runRepo,
		datasetRepo: datasetRepo,
		caseRepo:    caseRepo,
		reportStore: reportStore,
		executor:    executor,
	}
}

// ListRuns 按过滤条件列出评估运行。
func (s *EvalRunService) ListRuns(ctx context.Context, filter domain.EvalRunFilter) ([]*domain.EvalRun, int64, error) {
	return s.runRepo.ListWithFilter(ctx, filter)
}

// GetRun 根据 runID 获取评估运行。
func (s *EvalRunService) GetRun(ctx context.Context, runID string) (*domain.EvalRun, error) {
	return s.runRepo.GetByRunID(ctx, runID)
}

// CreateAndExecuteRun 创建评估运行并启动异步执行。
func (s *EvalRunService) CreateAndExecuteRun(ctx context.Context, req CreateRunRequest) (*domain.EvalRun, error) {
	profiles := req.Profiles
	if len(profiles) == 0 {
		profiles = domain.DefaultProfiles()
	}
	if err := domain.ValidateStrategyProfiles(profiles); err != nil {
		return nil, myerrors.NewInvalidParamError(err.Error())
	}

	dataset, err := s.datasetRepo.GetByID(ctx, req.DatasetID)
	if err != nil {
		return nil, err
	}
	if dataset.Status != domain.EvalDatasetStatusReady {
		return nil, myerrors.NewInvalidParamError("only ready datasets can start evaluation runs")
	}
	if req.TenantID > 0 && dataset.TenantID != req.TenantID {
		return nil, myerrors.NewNotFoundError("evaluation dataset")
	}

	cases, err := s.caseRepo.ListAllByDatasetID(ctx, req.DatasetID)
	if err != nil {
		return nil, fmt.Errorf("failed to load evaluation cases: %w", err)
	}
	if len(cases) == 0 {
		return nil, myerrors.NewInvalidParamError("evaluation dataset is empty")
	}

	baselineProfile, err := resolveRunProfileName(profiles, strings.TrimSpace(req.BaselineProfile), true)
	if err != nil {
		return nil, err
	}
	candidateProfile, err := resolveRunProfileName(profiles, strings.TrimSpace(req.CandidateProfile), false)
	if err != nil {
		return nil, err
	}

	thresholds := req.GateThresholds
	if isZeroGateThresholds(thresholds) {
		thresholds = domain.DefaultGateThresholds()
	}

	run := &domain.EvalRun{
		TenantID:         dataset.TenantID,
		RunID:            uuid.NewString(),
		DatasetID:        req.DatasetID,
		DatasetVersion:   dataset.Version,
		BaselineProfile:  baselineProfile,
		CandidateProfile: candidateProfile,
		Profiles:         profiles,
		GateThresholds:   thresholds,
		Status:           domain.EvalRunStatusPending,
		Progress:         0,
		CaseTotal:        len(cases),
		CaseFinished:     0,
		CreatedBy:        req.CreatedBy,
	}
	if err := s.runRepo.Create(ctx, run); err != nil {
		return nil, fmt.Errorf("failed to create evaluation run: %w", err)
	}

	go s.ExecuteRun(context.Background(), run.RunID)
	return run, nil
}

// ExecuteRun 执行评估运行的核心编排。
func (s *EvalRunService) ExecuteRun(ctx context.Context, runID string) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()

	run, err := s.runRepo.GetByRunID(ctx, runID)
	if err != nil {
		log.Printf("读取评估 %s 失败: %v", runID, err)
		return
	}

	startedAt := time.Now()
	if err := s.runRepo.MarkRunning(ctx, runID, startedAt); err != nil {
		log.Printf("启动评估 %s 失败: %v", runID, err)
		return
	}
	if err := s.runRepo.UpdateProgress(ctx, runID, domain.EvalRunProgress{
		Progress:     1,
		CaseTotal:    run.CaseTotal,
		CaseFinished: 0,
	}); err != nil {
		s.failRun(ctx, runID, fmt.Errorf("更新初始进度: %w", err))
		return
	}

	cases, err := s.caseRepo.ListAllByDatasetID(ctx, run.DatasetID)
	if err != nil {
		s.failRun(ctx, runID, fmt.Errorf("load dataset cases: %w", err))
		return
	}
	if len(cases) == 0 {
		s.failRun(ctx, runID, fmt.Errorf("evaluation dataset is empty"))
		return
	}

	dataset := make([]domain.DatasetCase, 0, len(cases))
	for _, c := range cases {
		dataset = append(dataset, c.ToDatasetCase())
	}

	report, err := s.executor.Execute(ctx, run.ToExecutionSpec(), dataset)
	if err != nil {
		s.failRun(ctx, runID, err)
		return
	}
	report.RunID = run.RunID
	report.DatasetVersion = fmt.Sprintf("v%d", run.DatasetVersion)

	reportPath, err := s.reportStore.Save(ctx, runID, report)
	if err != nil {
		s.failRun(ctx, runID, err)
		return
	}

	if err := s.runRepo.MarkSucceeded(ctx, runID, reportPath, time.Now()); err != nil {
		log.Printf("保存评估 %s 完成状态失败: %v", runID, err)
	}
}

// failRun 将评估运行标记为失败。
func (s *EvalRunService) failRun(ctx context.Context, runID string, err error) {
	stateCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if updateErr := s.runRepo.MarkFailed(stateCtx, runID, err.Error(), time.Now()); updateErr != nil {
		log.Printf("评估 %s 失败: %v；保存失败状态: %v", runID, err, updateErr)
	}
}

// resolveRunProfileName 解析基线或候选策略名称。
func resolveRunProfileName(profiles []domain.StrategyProfile, explicit string, baseline bool) (string, error) {
	explicit = strings.TrimSpace(explicit)
	if explicit != "" {
		for _, profile := range profiles {
			if strings.EqualFold(profile.Name, explicit) {
				return profile.Name, nil
			}
		}
		return "", fmt.Errorf("profile %q not found", explicit)
	}

	for _, profile := range profiles {
		if baseline && profile.Baseline {
			return profile.Name, nil
		}
		if !baseline && profile.Candidate {
			return profile.Name, nil
		}
	}

	if len(profiles) == 0 {
		return "", fmt.Errorf("profiles are required")
	}
	if baseline {
		return profiles[0].Name, nil
	}
	return profiles[len(profiles)-1].Name, nil
}

// isZeroGateThresholds 判断阈值是否为零值。
func isZeroGateThresholds(thresholds domain.GateThresholds) bool {
	return thresholds == (domain.GateThresholds{})
}
