package domain

import (
	"context"
	"time"
)

// EvalRunRepository 评估运行仓储接口。
type EvalRunRepository interface {
	Create(ctx context.Context, run *EvalRun) error
	GetByRunID(ctx context.Context, runID string) (*EvalRun, error)
	ListWithFilter(ctx context.Context, filter EvalRunFilter) ([]*EvalRun, int64, error)
	MarkRunning(ctx context.Context, runID string, startedAt time.Time) error
	MarkSucceeded(ctx context.Context, runID string, reportPath string, finishedAt time.Time) error
	MarkFailed(ctx context.Context, runID string, errorMsg string, finishedAt time.Time) error
	UpdateProgress(ctx context.Context, runID string, progress EvalRunProgress) error
}

// EvalDatasetRepository 评估数据集仓储接口。
type EvalDatasetRepository interface {
	Create(ctx context.Context, dataset *EvalDataset) error
	GetByID(ctx context.Context, id uint64) (*EvalDataset, error)
	ListWithFilter(ctx context.Context, filter EvalDatasetFilter) ([]*EvalDataset, int64, error)
	UpdateMetadata(ctx context.Context, id uint64, metadata EvalDatasetMetadata) error
	MarkValidated(ctx context.Context, id uint64, status string, caseCount int) error
	UpdateCaseCount(ctx context.Context, id uint64, count int) error
}

// EvalCaseRepository 评估用例仓储接口。
type EvalCaseRepository interface {
	Create(ctx context.Context, evalCase *EvalCase) error
	GetByID(ctx context.Context, id uint64) (*EvalCase, error)
	ListAllByDatasetID(ctx context.Context, datasetID uint64) ([]*EvalCase, error)
	ListWithFilter(ctx context.Context, filter EvalCaseFilter) ([]*EvalCase, int64, error)
	CountByDatasetID(ctx context.Context, datasetID uint64) (int64, error)
	ExistsByDatasetIDAndCaseKey(ctx context.Context, datasetID uint64, caseKey string) (bool, error)
	UpdateValidation(ctx context.Context, datasetID uint64, caseID uint64, status string, errors []string) error
}

// EvalReportStore 评估报告存储接口（文件系统抽象）。
type EvalReportStore interface {
	Save(ctx context.Context, runID string, report *Report) (string, error)
	Load(ctx context.Context, reportPath string) (*Report, error)
}

// EvalRunExecutor 评估运行执行器接口，由基础设施层实现。
type EvalRunExecutor interface {
	Execute(ctx context.Context, spec RunExecutionSpec, dataset []DatasetCase) (*Report, error)
}

// RetrieveLogFinder 检索日志查询接口，用于失败用例追踪。
type RetrieveLogFinder interface {
	FindExistingRequestIDs(ctx context.Context, requestIDs []string) (map[string]bool, error)
}
