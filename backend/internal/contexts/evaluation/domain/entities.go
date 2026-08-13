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
	TenantID         uint64            `json:"tenant_id"`
	RunID            string            `json:"run_id"`
	DatasetID        uint64            `json:"dataset_id"`
	DatasetVersion   int               `json:"dataset_version"`
	ScheduleID       *uint64           `json:"schedule_id,omitempty"`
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
	ID                  uint64     `json:"id"`
	TenantID            uint64     `json:"tenant_id"`
	Version             int        `json:"version"`
	ParentID            *uint64    `json:"parent_dataset_id,omitempty"`
	Name                string     `json:"name"`
	Description         string     `json:"description"`
	CoverageDescription string     `json:"coverage_description"`
	Purpose             string     `json:"purpose"`
	KbID                *uint64    `json:"kb_id"`
	CaseCount           int        `json:"case_count"`
	Status              string     `json:"status"`
	CreatedBy           uint       `json:"created_by"`
	LastValidatedAt     *time.Time `json:"last_validated_at,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

const (
	EvalDatasetPurposeRegression  = "regression"
	EvalDatasetPurposeGroundTruth = "ground_truth"
)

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
	TenantID  *uint64
	DatasetID *uint64
	Status    *string
	Page      int
	PageSize  int
}

// EvalDatasetFilter 评估数据集列表过滤条件。
type EvalDatasetFilter struct {
	TenantID *uint64
	KBID     *uint64
	Status   *string
	Keyword  *string
	Page     int
	PageSize int
}

// Editable 判断数据集是否允许原地修改样本；ready/archived 版本保持不可变。
func (d *EvalDataset) Editable() bool {
	return d != nil && (d.Status == EvalDatasetStatusDraft || d.Status == EvalDatasetStatusInvalid)
}

const (
	EvalScheduleStatusEnabled  = "enabled"
	EvalScheduleStatusDisabled = "disabled"
)

// EvalSchedule 是可持久化、可租约领取的定时回归计划。
type EvalSchedule struct {
	ID              uint64     `json:"id"`
	TenantID        uint64     `json:"tenant_id"`
	DatasetID       uint64     `json:"dataset_id"`
	Status          string     `json:"status"`
	IntervalSeconds int        `json:"interval_seconds"`
	MaxRetries      int        `json:"max_retries"`
	RetryCount      int        `json:"retry_count"`
	NextRunAt       time.Time  `json:"next_run_at"`
	LeaseOwner      string     `json:"lease_owner,omitempty"`
	LeaseUntil      *time.Time `json:"lease_until,omitempty"`
	LastRunID       string     `json:"last_run_id,omitempty"`
	LastError       string     `json:"last_error,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// QualityAlert 是评测失败的持久化事实记录。
type QualityAlert struct {
	ID        uint64    `json:"id"`
	TenantID  uint64    `json:"tenant_id"`
	DedupeKey string    `json:"dedupe_key"`
	RunID     string    `json:"run_id"`
	Severity  string    `json:"severity"`
	Status    string    `json:"status"`
	Summary   string    `json:"summary"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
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
