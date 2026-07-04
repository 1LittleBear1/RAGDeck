package interfaces

import "interview-agents/internal/contexts/governance/domain"

// ToGateResponse 将 domain.GateResult 转换为 GateResponse DTO。
// 保持 HTTP API 响应结构与历史实现一致。
func ToGateResponse(result domain.GateResult) GateResponse {
	return GateResponse{
		GeneratedAt:            result.GeneratedAt,
		Passed:                 result.Passed,
		CostGuardPassed:        result.CostGuardPassed,
		AuditGuardPassed:       result.AuditGuardPassed,
		IndexGuardPassed:       result.IndexGuardPassed,
		ExperimentGuardPassed:  result.ExperimentGuardPassed,
		ReleaseGuardPassed:     result.ReleaseGuardPassed,
		CollectionHealthScore:  result.CollectionHealthScore,
		AuditCoverageRate:      result.AuditCoverageRate,
		RollbackSuccessRate:    result.RollbackSuccessRate,
		StrategyRegressionRate: result.StrategyRegressionRate,
		CostPer1KQueries:       result.CostPer1KQueries,
		Risks:                  result.Risks,
	}
}
