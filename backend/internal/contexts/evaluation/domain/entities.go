package domain

import (
	"fmt"
	"time"
)

// 评估运行状态常量，沿用现有模型语义，不得引入 completed。
const (
	EvalRunStatusPending   = "pending"
	EvalRunStatusRunning   = "running"
	EvalRunStatusSucceeded = "succeeded"
	EvalRunStatusFailed    = "failed"
	EvalRunStatusCanceled  = "canceled"
)

// 评估数据集状态常量。
const (
	EvalDatasetStatusDraft    = "draft"
	EvalDatasetStatusReady    = "ready"
	EvalDatasetStatusInvalid  = "invalid"
	EvalDatasetStatusArchived = "archived"
)

// 评估用例校验状态常量。
const (
	EvalCaseValidationStatusValid     = "valid"
	EvalCaseValidationStatusInvalid   = "invalid"
	EvalCaseValidationStatusUnchecked = "unchecked"
)

// EvalRun 评估运行实体，不带 GORM tag。
type EvalRun struct {
	ID               uint64            `json:"id"`
	RunID            string            `json:"run_id"`
	DatasetID        uint64            `json:"dataset_id"`
	BaselineProfile  string            `json:"baseline_profile"`
	CandidateProfile string            `json:"candidate_profile"`
	Profiles         []StrategyProfile `json:"profiles,omitempty"`
	GateThresholds   GateThresholds    `json:"gate_thresholds"`
	Status           string            `json:"status"`
	Progress         int               `json:"progress"`
	CaseTotal        int               `json:"case_total"`
	CaseFinished     int               `json:"case_finished"`
	ReportPath       string            `json:"report_path"`
	ErrorMsg         string            `json:"error_msg"`
	CreatedBy        uint              `json:"created_by"`
	StartedAt        *time.Time        `json:"started_at"`
	FinishedAt       *time.Time        `json:"finished_at"`
	CreatedAt        time.Time         `json:"created_at"`
	UpdatedAt        time.Time         `json:"updated_at"`
}

// EvalRunProgress 表达评估运行进度，不包含数据库字段名。
type EvalRunProgress struct {
	Progress     int
	CaseTotal    int
	CaseFinished int
}

// EvalDataset 评估数据集实体。
type EvalDataset struct {
	ID          uint64    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	KbID        *uint64   `json:"kb_id"`
	CaseCount   int       `json:"case_count"`
	Status      string    `json:"status"`
	CreatedBy   uint      `json:"created_by"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// EvalDatasetMetadata 表达数据集可编辑元信息，不包含 GORM 更新字段。
type EvalDatasetMetadata struct {
	Name        string
	Description string
	Status      string
}

// EvalCase 评估用例实体。
type EvalCase struct {
	ID               uint64           `json:"id"`
	DatasetID        uint64           `json:"dataset_id"`
	CaseKey          string           `json:"case_key"`
	Query            string           `json:"query"`
	TopK             int              `json:"top_k"`
	RelevantIDs      []string         `json:"relevant_ids"`
	CitationTargets  []CitationTarget `json:"citation_targets"`
	QueryType        string           `json:"query_type"`
	Tags             []string         `json:"tags"`
	KBIDs            []uint64         `json:"kb_ids"`
	Collection       string           `json:"collection"`
	Notes            string           `json:"notes"`
	ValidationStatus string           `json:"validation_status"`
	ValidationErrors []string         `json:"validation_errors"`
	CreatedAt        time.Time        `json:"created_at"`
	UpdatedAt        time.Time        `json:"updated_at"`
}

// EvalRunFilter 评估运行列表过滤条件。
type EvalRunFilter struct {
	DatasetID *uint64
	Status    *string
	Page      int
	PageSize  int
}

// EvalDatasetFilter 评估数据集列表过滤条件。
type EvalDatasetFilter struct {
	KBID     *uint64
	Status   *string
	Keyword  *string
	Page     int
	PageSize int
}

// EvalCaseFilter 评估用例列表过滤条件。
type EvalCaseFilter struct {
	DatasetID        uint64
	QueryType        *string
	Tag              *string
	ValidationStatus *string
	Keyword          *string
	Page             int
	PageSize         int
}

// RunExecutionSpec 表达执行评估运行所需的策略配置，不依赖 GORM 模型。
type RunExecutionSpec struct {
	RunID            string
	Profiles         []StrategyProfile
	GateThresholds   GateThresholds
	BaselineProfile  string
	CandidateProfile string
}

// ToDatasetCase 将 EvalCase 转换为评估运行使用的 DatasetCase。
func (c *EvalCase) ToDatasetCase() DatasetCase {
	return DatasetCase{
		ID:              c.CaseKey,
		Query:           c.Query,
		TopK:            c.TopK,
		RelevantIDs:     c.RelevantIDs,
		CitationTargets: c.CitationTargets,
		QueryType:       c.QueryType,
		Tags:            c.Tags,
		KBIDs:           c.KBIDs,
		Collection:      c.Collection,
		Notes:           c.Notes,
	}
}

// ToExecutionSpec 从 EvalRun 提取执行评估所需的策略配置。
func (r *EvalRun) ToExecutionSpec() RunExecutionSpec {
	return RunExecutionSpec{
		RunID:            r.RunID,
		Profiles:         r.Profiles,
		GateThresholds:   r.GateThresholds,
		BaselineProfile:  r.BaselineProfile,
		CandidateProfile: r.CandidateProfile,
	}
}

// BuildEvalRequestID 构建评估检索追踪用的 request_id，需与 searcher 适配器保持一致。
func BuildEvalRequestID(runID string, profileName string, caseID string) string {
	return fmt.Sprintf("eval-%s-%s-%s", runID, profileName, caseID)
}
