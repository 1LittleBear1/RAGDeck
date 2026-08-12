package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"interview-agents/internal/contexts/evaluation/domain"
)

type JudgeCalibrationRequest struct {
	TenantID             uint64             `json:"tenant_id"`
	RunID                string             `json:"run_id"`
	CaseID               string             `json:"case_id"`
	GoldenDatasetID      uint64             `json:"golden_dataset_id"`
	GoldenDatasetVersion int                `json:"golden_dataset_version"`
	Query                string             `json:"query"`
	Answer               string             `json:"answer"`
	GroundTruth          string             `json:"ground_truth"`
	DeterministicMetrics map[string]float64 `json:"deterministic_metrics"`
}

type JudgeService struct {
	judge    domain.Judge
	results  domain.JudgeResultRepository
	datasets domain.EvalDatasetRepository
}

func NewJudgeService(judge domain.Judge, results domain.JudgeResultRepository, datasets domain.EvalDatasetRepository) *JudgeService {
	return &JudgeService{judge: judge, results: results, datasets: datasets}
}

func (s *JudgeService) Calibrate(ctx context.Context, req JudgeCalibrationRequest) (*domain.JudgeResult, error) {
	dataset, err := s.datasets.GetByID(ctx, req.GoldenDatasetID)
	if err != nil {
		return nil, err
	}
	if dataset.TenantID != req.TenantID {
		return nil, errors.New("golden dataset not found")
	}
	if dataset.Purpose != domain.EvalDatasetPurposeGroundTruth || dataset.Version != req.GoldenDatasetVersion {
		return nil, errors.New("golden dataset version is invalid")
	}
	if req.TenantID == 0 || strings.TrimSpace(req.RunID) == "" || strings.TrimSpace(req.CaseID) == "" {
		return nil, errors.New("judge calibration scope is required")
	}
	result := &domain.JudgeResult{TenantID: req.TenantID, RunID: req.RunID, CaseID: req.CaseID, JudgeVersion: s.judge.Version(), GoldenDatasetID: dataset.ID, GoldenDatasetVersion: dataset.Version}
	verdict, judgeErr := s.judge.Evaluate(ctx, domain.JudgeInput{Query: req.Query, Answer: req.Answer, GroundTruth: req.GroundTruth})
	if judgeErr != nil {
		fallback, marshalErr := json.Marshal(req.DeterministicMetrics)
		if marshalErr != nil {
			return nil, fmt.Errorf("marshal fallback metrics: %w", marshalErr)
		}
		result.Status, result.FallbackMetrics, result.ManualReviewRequired, result.ErrorMessage = domain.JudgeStatusDegraded, string(fallback), true, judgeErr.Error()
	} else {
		result.Status, result.Score, result.Reason = domain.JudgeStatusSucceeded, verdict.Score, verdict.Reason
	}
	if err := s.results.Create(ctx, result); err != nil {
		return nil, err
	}
	return result, nil
}
