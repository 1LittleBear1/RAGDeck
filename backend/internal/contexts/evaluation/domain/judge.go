package domain

import (
	"context"
	"time"
)

const (
	JudgeStatusSucceeded = "succeeded"
	JudgeStatusDegraded  = "degraded"
)

// JudgeInput 是与具体模型 SDK 无关的裁判输入。
type JudgeInput struct{ Query, Answer, GroundTruth string }
type JudgeVerdict struct {
	Score  float64
	Reason string
}

// Judge 由 Eino/OpenAI 兼容适配器或测试 fake 实现。
type Judge interface {
	Version() string
	Evaluate(context.Context, JudgeInput) (JudgeVerdict, error)
}

type JudgeResult struct {
	ID                   uint64    `json:"id"`
	TenantID             uint64    `json:"tenant_id"`
	RunID                string    `json:"run_id"`
	CaseID               string    `json:"case_id"`
	JudgeVersion         string    `json:"judge_version"`
	GoldenDatasetID      uint64    `json:"golden_dataset_id"`
	GoldenDatasetVersion int       `json:"golden_dataset_version"`
	Score                float64   `json:"score"`
	Reason               string    `json:"reason"`
	Status               string    `json:"status"`
	FallbackMetrics      string    `json:"fallback_metrics"`
	ManualReviewRequired bool      `json:"manual_review_required"`
	ErrorMessage         string    `json:"error_message,omitempty"`
	CreatedAt            time.Time `json:"created_at"`
}

type JudgeResultRepository interface {
	Create(context.Context, *JudgeResult) error
	Get(context.Context, uint64, uint64) (*JudgeResult, error)
}
