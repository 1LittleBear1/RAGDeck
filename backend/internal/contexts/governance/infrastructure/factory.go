package infrastructure

import (
	"interview-agents/internal/config"
	"interview-agents/internal/contexts/governance/application"
	"interview-agents/internal/rag/experiment"
)

// NewStrategyGovernanceService 创建策略治理应用服务，注入 StrategyFlagAdapter。
// cfg 通常是 &config.Global，adapter 持有引用以支持 config mutation。
func NewStrategyGovernanceService(cfg *config.Config) *application.StrategyGovernanceService {
	adapter := NewStrategyFlagAdapter(cfg)
	return application.NewStrategyGovernanceService(adapter)
}

// NewGateService 创建治理门应用服务，注入 GateDataCollector。
func NewGateService() *application.GateService {
	collector := NewGateDataCollector()
	return application.NewGateService(collector)
}

// NewExperimentGovernanceService 创建实验治理应用服务。
// ExperimentAdapter 同时实现 ExperimentPort 和 ExperimentSummaryPort。
// 同时向 experiment 包注入 CompensationQueue enqueuer，打通 experiment.Rollback 的补偿入队。
func NewExperimentGovernanceService(cfg *config.Config) *application.ExperimentGovernanceService {
	adapter := NewExperimentAdapter(cfg)
	// 注入补偿队列 enqueuer，让 experiment.Rollback 的补偿任务入队到共享单例。
	experiment.SetCompensationEnqueuer(compensationQueueEnqueuer{})
	return application.NewExperimentGovernanceService(adapter, adapter)
}

// compensationQueueEnqueuer 桥接 experiment.CompensationEnqueuer 到 CompensationQueue。
// 避免 experiment 包直接 import governance/infrastructure 形成循环依赖。
type compensationQueueEnqueuer struct{}

func (compensationQueueEnqueuer) Enqueue(scope, traceID, requestID, reason string, payload map[string]interface{}) {
	DefaultCompensationQueue().Enqueue(scope, traceID, requestID, reason, payload)
}

// NewReleaseGovernanceService 创建发布治理应用服务。
func NewReleaseGovernanceService() *application.ReleaseGovernanceService {
	adapter := NewReleaseOverrideAdapter()
	return application.NewReleaseGovernanceService(adapter)
}

// NewIndexSwitchGovernanceService 创建索引切换治理应用服务。
func NewIndexSwitchGovernanceService(cfg *config.Config) *application.IndexSwitchGovernanceService {
	adapter := NewIndexSwitchAdapter(cfg)
	return application.NewIndexSwitchGovernanceService(adapter)
}
