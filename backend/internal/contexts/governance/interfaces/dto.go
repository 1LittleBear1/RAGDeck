package interfaces

import "time"

// GateResponse 治理门响应 DTO，与历史 governanceGateResponse 结构一致。
// 用于保持 HTTP API 响应结构不变。
type GateResponse struct {
	GeneratedAt            time.Time `json:"generated_at"`
	Passed                 bool      `json:"passed"`
	CostGuardPassed        bool      `json:"cost_guard_passed"`
	AuditGuardPassed       bool      `json:"audit_guard_passed"`
	IndexGuardPassed       bool      `json:"index_guard_passed"`
	ExperimentGuardPassed  bool      `json:"experiment_guard_passed"`
	ReleaseGuardPassed     bool      `json:"release_guard_passed"`
	CollectionHealthScore  float64   `json:"collection_health_score"`
	AuditCoverageRate      float64   `json:"audit_coverage_rate"`
	RollbackSuccessRate    float64   `json:"rollback_success_rate"`
	StrategyRegressionRate float64   `json:"strategy_regression_rate"`
	CostPer1KQueries       float64   `json:"cost_per_1k_queries"`
	Risks                  []string  `json:"risks"`
}

// FlagStateDTO 策略标志状态 DTO，JSON tag 与历史 phase3admin.FlagState 一致。
type FlagStateDTO struct {
	FlagKey           string    `json:"flag_key"`
	Label             string    `json:"label"`
	Status            string    `json:"status"`
	Enabled           bool      `json:"enabled"`
	RolloutPercentage int       `json:"rollout_percentage"`
	StrategyVersion   string    `json:"strategy_version"`
	RiskLevel         string    `json:"risk_level"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// VersionRecordDTO 策略版本记录 DTO，JSON tag 与历史 phase3admin.VersionRecord 一致。
type VersionRecordDTO struct {
	VersionID         string                 `json:"version_id"`
	FlagKey           string                 `json:"flag_key"`
	Label             string                 `json:"label"`
	CreatedAt         time.Time              `json:"created_at"`
	CreatedBy         string                 `json:"created_by"`
	GateStatus        string                 `json:"gate_status"`
	BaselineReportID  string                 `json:"baseline_report_id,omitempty"`
	CandidateReportID string                 `json:"candidate_report_id,omitempty"`
	Metadata          map[string]interface{} `json:"metadata,omitempty"`
}

// OperationRecordDTO 策略操作记录 DTO，JSON tag 与历史 phase3admin.OperationRecord 一致。
type OperationRecordDTO struct {
	ID                    string    `json:"id"`
	OperatorID            uint      `json:"operator_id"`
	Operation             string    `json:"operation"`
	FlagKey               string    `json:"flag_key,omitempty"`
	FromStatus            string    `json:"from_status,omitempty"`
	ToStatus              string    `json:"to_status,omitempty"`
	FromRolloutPercentage int       `json:"from_rollout_percentage,omitempty"`
	ToRolloutPercentage   int       `json:"to_rollout_percentage,omitempty"`
	Reason                string    `json:"reason"`
	CreatedAt             time.Time `json:"created_at"`
}

// RollbackResultDTO 策略回滚结果 DTO，JSON tag 与历史 phase3admin.RollbackResult 一致。
type RollbackResultDTO struct {
	RollbackID    string         `json:"rollback_id"`
	Status        string         `json:"status"`
	ChangedFlags  []FlagStateDTO `json:"changed_flags"`
	TargetVersion string         `json:"target_version"`
	StartedAt     time.Time      `json:"started_at"`
	FinishedAt    time.Time      `json:"finished_at"`
	ErrorMsg      string         `json:"error_msg,omitempty"`
}

// ExperimentRecordDTO 实验配置记录 DTO，JSON tag 与历史 experiment.ConfigRecord 一致。
type ExperimentRecordDTO struct {
	ExperimentID      string    `json:"experiment_id"`
	ExperimentName    string    `json:"experiment_name"`
	StrategyType      string    `json:"strategy_type"`
	BaselineVersion   string    `json:"baseline_version"`
	CandidateVersion  string    `json:"candidate_version"`
	TrafficRatio      int       `json:"traffic_ratio"`
	TargetKBIDs       []uint64  `json:"target_kb_ids,omitempty"`
	TargetQueryTypes  []string  `json:"target_query_types,omitempty"`
	TargetEnvironment string    `json:"target_environment,omitempty"`
	ShadowMode        bool      `json:"shadow_mode"`
	StartTime         time.Time `json:"start_time"`
	EndTime           time.Time `json:"end_time"`
	Owner             string    `json:"owner"`
	Status            string    `json:"status"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// ExperimentSummaryDTO 实验汇总 DTO，JSON tag 与历史 experiment.Summary 一致。
type ExperimentSummaryDTO struct {
	ExperimentID          string    `json:"experiment_id"`
	ExperimentName        string    `json:"experiment_name"`
	StrategyType          string    `json:"strategy_type"`
	Status                string    `json:"status"`
	ShadowMode            bool      `json:"shadow_mode"`
	TrafficRatio          int       `json:"traffic_ratio"`
	BaselineVersion       string    `json:"baseline_version"`
	CandidateVersion      string    `json:"candidate_version"`
	StartTime             time.Time `json:"start_time"`
	EndTime               time.Time `json:"end_time"`
	Owner                 string    `json:"owner"`
	BaselineSampleSize    int       `json:"baseline_sample_size"`
	CandidateSampleSize   int       `json:"candidate_sample_size"`
	ShadowSampleSize      int       `json:"shadow_sample_size"`
	AvgDurationDeltaMS    float64   `json:"avg_duration_delta_ms"`
	AvgContextTokensDelta float64   `json:"avg_context_tokens_delta"`
	ErrorRateDelta        float64   `json:"error_rate_delta"`
	UpdatedAt             time.Time `json:"updated_at"`
}

// IndexSwitchResultDTO 索引切换结果 DTO，JSON tag 与历史 indexlifecycle.SwitchResult 一致。
type IndexSwitchResultDTO struct {
	ActiveIndexVersion   string    `json:"active_index_version"`
	PreviousIndexVersion string    `json:"previous_index_version,omitempty"`
	SwitchedAt           time.Time `json:"switched_at"`
}
