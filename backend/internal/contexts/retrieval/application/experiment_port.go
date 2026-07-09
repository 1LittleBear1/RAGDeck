package application

import (
	"context"

	"interview-agents/internal/config"
	"interview-agents/internal/rag/experiment"
)

// ExperimentDecision 实验决策结果（application 层 DTO，与 experiment.Decision 字段一致）。
// 第三轮 Wave 5a：包装 experiment.Decide，handler 不再直调 experiment 包。
// 字段 JSON tag 与 experiment.Decision 保持一致，确保 API response shape 不变。
type ExperimentDecision struct {
	ExperimentID      string             `json:"experiment_id"`
	ExperimentName    string             `json:"experiment_name,omitempty"`
	StrategyType      string             `json:"strategy_type,omitempty"`
	Group             string             `json:"group,omitempty"`
	BaselineVersion   string             `json:"baseline_version,omitempty"`
	CandidateVersion  string             `json:"candidate_version,omitempty"`
	TrafficRatio      int                `json:"traffic_ratio,omitempty"`
	TargetKBIDs       []uint64           `json:"target_kb_ids,omitempty"`
	TargetQueryTypes  []string           `json:"target_query_types,omitempty"`
	TargetEnvironment string             `json:"target_environment,omitempty"`
	ShadowMode        bool               `json:"shadow_mode"`
	Matched           bool               `json:"matched"`
	Reason            string             `json:"reason,omitempty"`
	Override          ExperimentOverride `json:"override"`
}

// ExperimentOverride 实验覆盖项（与 experiment.Override 字段一致）。
type ExperimentOverride struct {
	QueryType       string
	CandidateTopK   int
	ForceRewriteOff bool
}

// ExperimentPort 实验决策端口，由 infrastructure 层实现 adapter 包装 experiment 包。
type ExperimentPort interface {
	Decide(ctx context.Context, cfg *config.Config, userID uint, userRole string, kbIDs []uint64, query, requestID string, topK int) ExperimentDecision
}

// ExperimentGroup 常量（与 experiment.Group* 保持一致，避免 handler 直引 experiment 包）。
const (
	ExperimentGroupBaseline  = experiment.GroupBaseline
	ExperimentGroupCandidate = experiment.GroupCandidate
	ExperimentGroupShadow    = experiment.GroupShadow
)

// ExperimentAdapter 实验决策适配器，包装遗留 experiment 包。
// 放在 application 层避免循环依赖（infrastructure 已被 application 依赖）。
type ExperimentAdapter struct{}

// NewExperimentAdapter 创建实验决策适配器。
func NewExperimentAdapter() *ExperimentAdapter {
	return &ExperimentAdapter{}
}

// Decide 包装 experiment.Decide，返回 application 层 DTO。
func (a *ExperimentAdapter) Decide(ctx context.Context, cfg *config.Config, userID uint, userRole string, kbIDs []uint64, query, requestID string, topK int) ExperimentDecision {
	d := experiment.Decide(cfg, userID, userRole, kbIDs, query, requestID, topK)
	return ExperimentDecision{
		ExperimentID:      d.ExperimentID,
		ExperimentName:    d.ExperimentName,
		StrategyType:      d.StrategyType,
		Group:             d.Group,
		BaselineVersion:   d.BaselineVersion,
		CandidateVersion:  d.CandidateVersion,
		TrafficRatio:      d.TrafficRatio,
		TargetKBIDs:       append([]uint64(nil), d.TargetKBIDs...),
		TargetQueryTypes:  append([]string(nil), d.TargetQueryTypes...),
		TargetEnvironment: d.TargetEnvironment,
		ShadowMode:        d.ShadowMode,
		Matched:           d.Matched,
		Reason:            d.Reason,
		Override: ExperimentOverride{
			QueryType:       d.Override.QueryType,
			CandidateTopK:   d.Override.CandidateTopK,
			ForceRewriteOff: d.Override.ForceRewriteOff,
		},
	}
}
