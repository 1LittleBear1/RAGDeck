package governance

import (
	govdomain "interview-agents/internal/contexts/governance/domain"
)

// 本包为旧 governance 实现的过渡 shim。
// 第三轮 Wave 2a 已将常量与类型迁入 contexts/governance/domain 与 interfaces，
// 第三轮 Wave 2b 已将补偿队列可变状态迁移至 contexts/governance/infrastructure。
// 此处仅保留常量与类型的 re-export 供旧调用方（config.go 等）编译通过。
// Wave 3a 切换 config.go 后本包可删除。

// === re-export：phase4 功能开关常量（定义已迁至 domain.FeatureFlag*）===
const (
	FlagCostGovernance         = govdomain.FlagCostGovernance
	FlagAuditCenter            = govdomain.FlagAuditCenter
	FlagVectorOps              = govdomain.FlagVectorOps
	FlagGovernanceAlerts       = govdomain.FlagGovernanceAlerts
	FlagWeeklyReport           = govdomain.FlagWeeklyReport
	FlagExperimentPlatform     = govdomain.FlagExperimentPlatform
	FlagIndexLifecycle         = govdomain.FlagIndexLifecycle
	FlagCostDashboard          = govdomain.FlagCostDashboard
	FlagComplianceAudit        = govdomain.FlagComplianceAudit
	FlagMilvusOpsTooling       = govdomain.FlagMilvusOpsTooling
	FlagCollectionSwitchGuard  = govdomain.FlagCollectionSwitchGuard
)

// === re-export：metric 常量（定义已迁至 domain.Metric*）===
const (
	MetricQualityScore       = govdomain.MetricQualityScore
	MetricCostPer1KQueries   = govdomain.MetricCostPer1KQueries
	MetricAvgContextTokens   = govdomain.MetricAvgContextTokens
	MetricStrategyRegression = govdomain.MetricStrategyRegression
	MetricRollbackSuccess    = govdomain.MetricRollbackSuccess
	MetricAuditCoverage      = govdomain.MetricAuditCoverage
	MetricCollectionHealth   = govdomain.MetricCollectionHealth
)

// === re-export：action 常量（定义已迁至 domain.Action*）===
const (
	ActionKBCreate           = govdomain.ActionKBCreate
	ActionDocumentUpload     = govdomain.ActionDocumentUpload
	ActionDocumentDelete     = govdomain.ActionDocumentDelete
	ActionIngestRetry        = govdomain.ActionIngestRetry
	ActionIngestCancel       = govdomain.ActionIngestCancel
	ActionRetrieveQuery      = govdomain.ActionRetrieveQuery
	ActionTraceView          = govdomain.ActionTraceView
	ActionEvalRunCreate      = govdomain.ActionEvalRunCreate
	ActionReportExport       = govdomain.ActionReportExport
	ActionStrategyFlagUpdate = govdomain.ActionStrategyFlagUpdate
	ActionStrategyRollback   = govdomain.ActionStrategyRollback
	ActionExperimentUpdate   = govdomain.ActionExperimentUpdate
	ActionExperimentRollback = govdomain.ActionExperimentRollback
	ActionCollectionRebuild  = govdomain.ActionCollectionRebuild
	ActionCollectionSwitch   = govdomain.ActionCollectionSwitch
	ActionCollectionRollback = govdomain.ActionCollectionRollback
	ActionAlertAck           = govdomain.ActionAlertAck
	ActionAlertResolve       = govdomain.ActionAlertResolve
	ActionPermissionChange   = govdomain.ActionPermissionChange
)

// === re-export：类型别名（定义已迁至 domain）===
type (
	TraceContext     = govdomain.TraceContext
	CompensationTask = govdomain.CompensationTask
)

// === re-export：函数（定义已迁至 domain）===

// FeatureFlagKeys 返回 phase4 功能开关列表（委托给 domain.FeatureFlagKeys）。
func FeatureFlagKeys() []string { return govdomain.FeatureFlagKeys() }

// MetricKeys 返回 phase4 指标 key 列表（委托给 domain.MetricKeys）。
func MetricKeys() []string { return govdomain.MetricKeys() }

// IsFeatureFlag 判断 flagKey 是否为 phase4 功能开关（委托给 domain.IsFeatureFlag）。
func IsFeatureFlag(flagKey string) bool { return govdomain.IsFeatureFlag(flagKey) }

// === 补偿队列可变状态已迁移至 infrastructure.CompensationQueue（Wave 2b）===
// 旧调用方请切换到 governanceinfra.DefaultCompensationQueue().Enqueue/Snapshot/Reset。
// 旧包级函数 EnqueueCompensation/SnapshotCompensationTasks/ResetCompensationTasks 已删除。
