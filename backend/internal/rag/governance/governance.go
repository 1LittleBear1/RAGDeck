package governance

import (
	"fmt"
	"sort"
	"sync"
	"time"

	govdomain "interview-agents/internal/contexts/governance/domain"
)

// 本包为旧 governance 实现的过渡 shim，保留可变全局状态与函数签名供旧调用方继续使用。
// 第三轮 Wave 2a 已将常量与类型迁入 contexts/governance/domain 与 interfaces，
// 此处通过 re-export 保持旧调用方（config.go 等）编译通过。
// Wave 2b 将迁移补偿队列可变状态到 infrastructure，Wave 3a 切换 config.go 后本包可删除。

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

// === re-export：API prefix 常量（定义已迁至 interfaces）===
// 注意：API prefix 属于接口层，已迁至 contexts/governance/interfaces。
// 旧调用方若仍引用 governance.CostAPIPrefix 等，请尽快切换到 interfaces 包。
// 此处暂不 re-export，避免接口层常量在 domain 之外被重复暴露；
// 如发现旧调用方仍引用，按需补充 re-export 或直接切换引用。

// === re-export：类型别名（定义已迁至 domain）===
type (
	TraceContext    = govdomain.TraceContext
	CompensationTask = govdomain.CompensationTask
)

// === re-export：函数（定义已迁至 domain）===

// FeatureFlagKeys 返回 phase4 功能开关列表（委托给 domain.FeatureFlagKeys）。
func FeatureFlagKeys() []string { return govdomain.FeatureFlagKeys() }

// MetricKeys 返回 phase4 指标 key 列表（委托给 domain.MetricKeys）。
func MetricKeys() []string { return govdomain.MetricKeys() }

// IsFeatureFlag 判断 flagKey 是否为 phase4 功能开关（委托给 domain.IsFeatureFlag）。
func IsFeatureFlag(flagKey string) bool { return govdomain.IsFeatureFlag(flagKey) }

// === 补偿队列可变状态（Wave 2b 迁移至 infrastructure）===

var (
	compensationMu      sync.Mutex
	compensationCounter int
	compensationTasks   []govdomain.CompensationTask
)

// EnqueueCompensation 入队一条补偿任务（保留旧签名，返回类型通过 alias 等价于 domain.CompensationTask）。
func EnqueueCompensation(scope, traceID, requestID, reason string, payload map[string]interface{}) CompensationTask {
	compensationMu.Lock()
	defer compensationMu.Unlock()

	compensationCounter++
	task := govdomain.CompensationTask{
		ID:        fmt.Sprintf("governance-comp-%d", compensationCounter),
		Scope:     scope,
		TraceID:   traceID,
		RequestID: requestID,
		Reason:    reason,
		Payload:   clonePayload(payload),
		CreatedAt: time.Now().UTC(),
	}
	compensationTasks = append([]govdomain.CompensationTask{task}, compensationTasks...)
	if len(compensationTasks) > 256 {
		compensationTasks = compensationTasks[:256]
	}
	return task
}

// SnapshotCompensationTasks 返回当前补偿任务列表快照（按 CreatedAt 倒序）。
func SnapshotCompensationTasks() []CompensationTask {
	compensationMu.Lock()
	defer compensationMu.Unlock()

	items := make([]govdomain.CompensationTask, 0, len(compensationTasks))
	for _, item := range compensationTasks {
		item.Payload = clonePayload(item.Payload)
		items = append(items, item)
	}
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].CreatedAt.After(items[j].CreatedAt)
	})
	return items
}

// ResetCompensationTasks 清空补偿任务列表与计数器。
func ResetCompensationTasks() {
	compensationMu.Lock()
	defer compensationMu.Unlock()

	compensationCounter = 0
	compensationTasks = nil
}

func clonePayload(payload map[string]interface{}) map[string]interface{} {
	if len(payload) == 0 {
		return nil
	}
	cloned := make(map[string]interface{}, len(payload))
	for key, value := range payload {
		cloned[key] = value
	}
	return cloned
}
