package infrastructure

import (
	"interview-agents/internal/config"
	"interview-agents/internal/contexts/governance/application"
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
func NewExperimentGovernanceService(cfg *config.Config) *application.ExperimentGovernanceService {
	adapter := NewExperimentAdapter(cfg)
	return application.NewExperimentGovernanceService(adapter, adapter)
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
