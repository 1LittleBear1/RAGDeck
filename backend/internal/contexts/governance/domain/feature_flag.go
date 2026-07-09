package domain

// phase4 功能开关常量（与历史 governance 实现保持一致，不修改对外 wire value）。
// 这些 flag 用于 config 层读取环境变量开关，区别于 flag_state.go 中的策略标志。
const (
	FlagCostGovernance   = "RAG_ENABLE_COST_GOVERNANCE"
	FlagAuditCenter      = "RAG_ENABLE_AUDIT_CENTER"
	FlagVectorOps        = "RAG_ENABLE_VECTOR_OPS"
	FlagGovernanceAlerts = "RAG_ENABLE_GOVERNANCE_ALERTS"
	FlagWeeklyReport     = "RAG_ENABLE_WEEKLY_REPORT"

	FlagExperimentPlatform    = "RAG_ENABLE_EXPERIMENT_PLATFORM"
	FlagIndexLifecycle        = "RAG_ENABLE_INDEX_LIFECYCLE"
	FlagCostDashboard         = "RAG_ENABLE_COST_DASHBOARD"
	FlagComplianceAudit       = "RAG_ENABLE_COMPLIANCE_AUDIT"
	FlagMilvusOpsTooling      = "RAG_ENABLE_MILVUS_OPS_TOOLING"
	FlagCollectionSwitchGuard = "RAG_ENABLE_COLLECTION_SWITCH_GUARD"
)

// phase4FeatureFlags 治理上下文 phase4 功能开关列表（只读）。
var phase4FeatureFlags = []string{
	FlagCostGovernance,
	FlagAuditCenter,
	FlagVectorOps,
	FlagGovernanceAlerts,
	FlagWeeklyReport,
}

// FeatureFlagKeys 返回 phase4 功能开关列表（副本）。
func FeatureFlagKeys() []string {
	return append([]string(nil), phase4FeatureFlags...)
}

// IsFeatureFlag 判断 flagKey 是否为 phase4 功能开关。
func IsFeatureFlag(flagKey string) bool {
	for _, candidate := range phase4FeatureFlags {
		if candidate == flagKey {
			return true
		}
	}
	return false
}
