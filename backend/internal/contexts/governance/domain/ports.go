package domain

import (
	"context"
	"time"
)

// GateDataCollector 治理门数据采集端口，由 infrastructure 层实现。
// 负责从检索日志、成本追踪、索引注册、审计事件等数据源聚合治理门输入。
type GateDataCollector interface {
	// CollectGateInput 采集指定时间窗口内的治理门输入数据。
	CollectGateInput(ctx context.Context, since, until time.Time) (GateInput, error)
}

// StrategyFlagPort 策略标志管理端口，封装 phase3admin 的标志管理能力。
// config mutation 和 Milvus reconfigure 由实现层处理，不暴露给 domain。
type StrategyFlagPort interface {
	ListFlags(ctx context.Context) ([]FlagState, error)
	UpdateFlag(ctx context.Context, req UpdateFlagRequest) (FlagState, error)
	ListVersions(ctx context.Context, flagKey string) ([]VersionRecord, error)
	GetVersion(ctx context.Context, versionID string) (VersionRecord, bool, error)
	Rollback(ctx context.Context, req RollbackRequest) (RollbackResult, error)
	ListOperations(ctx context.Context, flagKey string) ([]OperationRecord, error)
}

// UpdateFlagRequest 更新策略标志请求。
type UpdateFlagRequest struct {
	FlagKey           string
	Enabled           bool
	Status            string
	RolloutPercentage int
	Reason            string
	OperatorID        uint
}

// RollbackRequest 策略回滚请求。
type RollbackRequest struct {
	TargetVersion string
	FlagKeys      []string
	Reason        string
	OperatorID    uint
}

// VersionRecord 策略版本记录（纯领域类型）。
type VersionRecord struct {
	VersionID         string
	FlagKey           string
	Label             string
	CreatedAt         time.Time
	CreatedBy         string
	GateStatus        string
	BaselineReportID  string
	CandidateReportID string
	Metadata          map[string]interface{}
}

// OperationRecord 策略操作记录（纯领域类型）。
type OperationRecord struct {
	ID                    string
	OperatorID            uint
	Operation             string
	FlagKey               string
	FromStatus            string
	ToStatus              string
	FromRolloutPercentage int
	ToRolloutPercentage   int
	Reason                string
	CreatedAt             time.Time
}

// RollbackResult 策略回滚结果（纯领域类型）。
type RollbackResult struct {
	RollbackID    string
	Status        string
	ChangedFlags  []FlagState
	TargetVersion string
	StartedAt     time.Time
	FinishedAt    time.Time
	ErrorMsg      string
}

// ExperimentPort 实验管理端口，封装 experiment 包的实验管理能力。
type ExperimentPort interface {
	ListExperiments(ctx context.Context) ([]ExperimentRecord, error)
	GetExperiment(ctx context.Context, experimentID string) (ExperimentRecord, bool, error)
	SaveExperiment(ctx context.Context, record ExperimentRecord) (ExperimentRecord, error)
	RollbackExperiment(ctx context.Context, experimentID, reason string) (ExperimentRecord, error)
}

// ExperimentRecord 实验配置记录（纯领域类型）。
type ExperimentRecord struct {
	ExperimentID      string
	ExperimentName    string
	StrategyType      string
	BaselineVersion   string
	CandidateVersion  string
	TrafficRatio      int
	TargetKBIDs       []uint64
	TargetQueryTypes  []string
	TargetEnvironment string
	ShadowMode        bool
	StartTime         time.Time
	EndTime           time.Time
	Owner             string
	Status            string
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// IndexSwitchPort 索引切换端口，封装 indexlifecycle 的治理相关能力。
// Register/Build/HealthCheck 属 Index Ops，不进 Governance 首轮。
type IndexSwitchPort interface {
	CanSwitch(ctx context.Context, indexVersion string) (bool, error)
	SwitchActive(ctx context.Context, indexVersion string, operatorID uint, reason string) (IndexSwitchResult, error)
	RollbackActive(ctx context.Context, operatorID uint, reason string) (IndexSwitchResult, error)
}

// IndexSwitchResult 索引切换结果（纯领域类型）。
type IndexSwitchResult struct {
	ActiveIndexVersion   string
	PreviousIndexVersion string
	SwitchedAt           time.Time
}

// ReleaseOverridePort 发布运行时覆盖端口。
type ReleaseOverridePort interface {
	GetOverride(ctx context.Context) (ReleaseOverride, error)
	SetOverride(ctx context.Context, stage, reason string, updatedBy uint) (ReleaseOverride, error)
	ClearOverride(ctx context.Context) error
}

// ReleaseOverride 发布运行时覆盖（纯领域类型）。
type ReleaseOverride struct {
	Active    bool
	Stage     string
	Reason    string
	UpdatedBy uint
	UpdatedAt time.Time
}
