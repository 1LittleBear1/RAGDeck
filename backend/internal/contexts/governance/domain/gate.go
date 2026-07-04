package domain

import "time"

// DataAvailability 表达治理门指标数据来源的可用性状态，
// 用于明确 no-data / partial-data / DAO-error 语义。
type DataAvailability int

const (
	// DataAvailable 数据正常可用，按阈值参与门禁判定。
	DataAvailable DataAvailability = iota
	// DataEmpty 数据源返回空（no-data），指标未定义，按门禁兼容规则处理。
	DataEmpty
	// DataPartial 部分数据缺失，仅可用门禁子集，其余按 no-data 处理。
	DataPartial
	// DataError DAO 调用失败，指标不可信，对应门禁保守失败。
	DataError
)

// GateThresholds 治理门阈值配置（纯值对象）。
type GateThresholds struct {
	MaxCostPer1KQueries      float64
	MinAuditCoverageRate     float64
	MinCollectionHealthScore float64
	MaxExperimentErrorDelta  float64
}

// DefaultGateThresholds 返回默认治理门阈值，与历史实现保持一致。
func DefaultGateThresholds() GateThresholds {
	return GateThresholds{
		MaxCostPer1KQueries:      25,
		MinAuditCoverageRate:     0.6,
		MinCollectionHealthScore: 0.5,
		MaxExperimentErrorDelta:  0.2,
	}
}

// GateInput 治理门输入数据，由 application 层采集后传入。
// 各 DataAvailability 字段标记对应指标的数据来源状态，
// 用于在 no-data / DAO-error 场景下保持与历史实现一致的兼容语义。
type GateInput struct {
	GeneratedAt             time.Time
	CostPer1KQueries        float64
	CostDataAvailable       DataAvailability
	AuditCoverageRate       float64
	AuditDataAvailable      DataAvailability
	CollectionHealthScore   float64
	IndexDataAvailable      DataAvailability
	ExperimentErrorDeltas   []float64
	ExperimentDataAvailable DataAvailability
	RollbackRecommended     bool
	ReleaseDataAvailable    DataAvailability
}

// GateResult 治理门判定结果，字段与历史 governanceGateResponse 对齐。
type GateResult struct {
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

// EvaluateGate 根据输入和阈值执行治理门判定，返回逐门结果与风险列表。
//
// no-data / DAO-error 兼容语义（与历史实现冻结一致）：
//   - 成本无数据（DataEmpty）：视为通过，CostPer1KQueries 回填 0。
//   - 审计无数据（DataEmpty）：视为通过，AuditCoverageRate 回填 1.0。
//   - 索引无数据（DataEmpty）：视为失败，CollectionHealthScore 保持 0.0（与历史实现一致）。
//   - 实验无数据（DataEmpty）：视为通过，StrategyRegressionRate 回填 0。
//   - 发布无数据（DataEmpty）：视为通过，RollbackSuccessRate 回填 1.0。
//   - 任何指标 DataError：对应门禁保守失败。
//
// phase4 acceptance 兼容模式：将 ExperimentDataAvailable 和 ReleaseDataAvailable
// 设为 DataEmpty，即可复用本规则并获得 experiment/release 默认通过的行为。
func EvaluateGate(input GateInput, thresholds GateThresholds) GateResult {
	now := input.GeneratedAt
	if now.IsZero() {
		now = time.Now().UTC()
	}

	// 成本门禁
	costPer1K := input.CostPer1KQueries
	costGuardPassed := false
	switch input.CostDataAvailable {
	case DataEmpty:
		costPer1K = 0
		costGuardPassed = true
	case DataError:
		costGuardPassed = false
	default:
		costGuardPassed = costPer1K < thresholds.MaxCostPer1KQueries || costPer1K == 0
	}

	// 审计门禁
	auditCoverageRate := input.AuditCoverageRate
	auditGuardPassed := false
	switch input.AuditDataAvailable {
	case DataEmpty:
		auditCoverageRate = 1.0
		auditGuardPassed = true
	case DataError:
		auditGuardPassed = false
	default:
		auditGuardPassed = auditCoverageRate >= thresholds.MinAuditCoverageRate
	}

	// 索引门禁：无数据时健康分 0.0，门禁失败（与历史实现一致）
	collectionHealthScore := input.CollectionHealthScore
	indexGuardPassed := false
	switch input.IndexDataAvailable {
	case DataError:
		indexGuardPassed = false
	default:
		indexGuardPassed = collectionHealthScore >= thresholds.MinCollectionHealthScore
	}

	// 实验门禁
	strategyRegressionRate := 0.0
	experimentGuardPassed := false
	switch input.ExperimentDataAvailable {
	case DataEmpty:
		experimentGuardPassed = true
	case DataError:
		experimentGuardPassed = false
	default:
		experimentGuardPassed = true
		for _, delta := range input.ExperimentErrorDeltas {
			if delta > thresholds.MaxExperimentErrorDelta {
				experimentGuardPassed = false
				strategyRegressionRate = delta
				break
			}
		}
	}

	// 发布门禁
	rollbackRecommended := input.RollbackRecommended
	releaseGuardPassed := false
	rollbackSuccessRate := 0.0
	switch input.ReleaseDataAvailable {
	case DataEmpty:
		releaseGuardPassed = true
		rollbackSuccessRate = 1.0
	case DataError:
		releaseGuardPassed = false
		rollbackSuccessRate = 0.0
	default:
		releaseGuardPassed = !rollbackRecommended
		if releaseGuardPassed {
			rollbackSuccessRate = 1.0
		}
	}

	risks := buildGateRisks(costGuardPassed, auditGuardPassed, indexGuardPassed, experimentGuardPassed, releaseGuardPassed)

	return GateResult{
		GeneratedAt:            now,
		Passed:                 costGuardPassed && auditGuardPassed && indexGuardPassed && experimentGuardPassed && releaseGuardPassed,
		CostGuardPassed:        costGuardPassed,
		AuditGuardPassed:       auditGuardPassed,
		IndexGuardPassed:       indexGuardPassed,
		ExperimentGuardPassed:  experimentGuardPassed,
		ReleaseGuardPassed:     releaseGuardPassed,
		CollectionHealthScore:  collectionHealthScore,
		AuditCoverageRate:      auditCoverageRate,
		RollbackSuccessRate:    rollbackSuccessRate,
		StrategyRegressionRate: strategyRegressionRate,
		CostPer1KQueries:       costPer1K,
		Risks:                  risks,
	}
}

// buildGateRisks 根据各门禁结果生成风险提示列表（中文，与历史实现一致）。
func buildGateRisks(cost, audit, index, experiment, release bool) []string {
	risks := make([]string, 0, 6)
	if !cost {
		risks = append(risks, "成本门禁失败：每千次问答成本超出阈值")
	}
	if !audit {
		risks = append(risks, "审计门禁失败：审计覆盖率不足")
	}
	if !index {
		risks = append(risks, "索引门禁失败：collection 健康分过低")
	}
	if !experiment {
		risks = append(risks, "实验门禁失败：candidate 错误率回归过高")
	}
	if !release {
		risks = append(risks, "发布门禁失败：release summary 建议回滚")
	}
	return risks
}
