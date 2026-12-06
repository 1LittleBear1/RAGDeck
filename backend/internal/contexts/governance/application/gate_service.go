package application

import (
	"context"
	"time"

	"interview-agents/internal/contexts/governance/domain"
)

// GateService 治理门应用服务，负责聚合治理门数据并执行门禁判定。
// 不直接依赖 GORM、Hertz、Milvus、Redis，通过 GateDataCollector 端口采集数据。
type GateService struct {
	dataCollector domain.GateDataCollector
}

// NewGateService 创建治理门应用服务。
func NewGateService(dataCollector domain.GateDataCollector) *GateService {
	return &GateService{dataCollector: dataCollector}
}

// Evaluate 完整模式：采集所有数据并执行 5 门判定。
// DAO 错误时直接返回 error，与历史 GetGovernanceGate 行为一致。
func (s *GateService) Evaluate(ctx context.Context, since, until time.Time) (domain.GateResult, error) {
	input, err := s.dataCollector.CollectGateInput(ctx, since, until)
	if err != nil {
		return domain.GateResult{}, err
	}
	return domain.EvaluateGate(input, domain.DefaultGateThresholds()), nil
}

// EvaluatePhase4Acceptance phase4 兼容模式：只检查 cost/audit/index 门。
// 采集错误直接返回，缺少可靠证据时不得通过验收。
func (s *GateService) EvaluatePhase4Acceptance(ctx context.Context, since, until time.Time) (domain.GateResult, error) {
	input, err := s.dataCollector.CollectGateInput(ctx, since, until)
	if err != nil {
		return domain.GateResult{}, err
	}
	if input.GeneratedAt.IsZero() {
		input.GeneratedAt = time.Now().UTC()
	}
	// phase4 兼容：experiment/release 标记为无数据，默认通过
	input.ExperimentDataAvailable = domain.DataEmpty
	input.ReleaseDataAvailable = domain.DataEmpty
	return domain.EvaluateGate(input, domain.DefaultGateThresholds()), nil
}
