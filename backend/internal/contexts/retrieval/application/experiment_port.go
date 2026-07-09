package application

import (
	"context"

	"interview-agents/internal/config"
)

// ExperimentDecision 实验决策结果（application 层 DTO）。
// 字段 JSON tag 与 experiment_store.experimentDecision 保持一致，确保 API response shape 不变。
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

// ExperimentOverride 实验覆盖项。
type ExperimentOverride struct {
	QueryType       string
	CandidateTopK   int
	ForceRewriteOff bool
}

// ExperimentPort 实验决策端口，由 infrastructure 层实现 adapter。
type ExperimentPort interface {
	Decide(ctx context.Context, cfg *config.Config, userID uint, userRole string, kbIDs []uint64, query, requestID string, topK int) ExperimentDecision
}

// ExperimentGroup 常量（wire value 与 governance/infrastructure.Group* 一致）。
const (
	ExperimentGroupBaseline  = "baseline"
	ExperimentGroupCandidate = "candidate"
	ExperimentGroupShadow    = "shadow"
)
