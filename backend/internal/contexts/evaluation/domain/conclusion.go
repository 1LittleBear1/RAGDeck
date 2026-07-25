package domain

import "strings"

const minimumConclusiveSampleSize = 30

// BuildReportConclusion 根据样本规模、质量门与退化项生成可发布结论。
func BuildReportConclusion(report *Report) ReportConclusion {
	regressions := make([]string, 0)
	missingChecks := false
	for _, check := range report.Gate.Checks {
		if check.Status == "skipped" || (check.TotalCount > 0 && check.ApplicableCount == 0) {
			missingChecks = true
			continue
		}
		if !check.Passed {
			regressions = append(regressions, check.Name)
		}
	}

	if report.DatasetSize < minimumConclusiveSampleSize || len(report.Gate.Checks) == 0 || missingChecks {
		reasons := make([]string, 0, 2)
		if report.DatasetSize < minimumConclusiveSampleSize {
			reasons = append(reasons, "样本量不足 30 条")
		}
		if len(report.Gate.Checks) == 0 || missingChecks {
			reasons = append(reasons, "必要测试缺失或不适用")
		}
		return ReportConclusion{
			Status: "inconclusive", Conclusive: false, Improvement: "unknown", ReleaseDecision: "hold",
			Summary:     "证据不足，暂不能判断候选策略是否变好：" + strings.Join(reasons, "；"),
			Regressions: regressions,
			NextActions: []string{"补齐缺失测试并扩大评测样本", "查看 Gate 检查与失败样本"},
		}
	}

	if !report.Gate.Passed {
		return ReportConclusion{
			Status: "regressed", Conclusive: true, Improvement: "no", ReleaseDecision: "rejected",
			Summary: "候选策略未通过离线质量门，不建议发布。", Regressions: regressions,
			NextActions: []string{"优先查看退化 Gate 项", "下钻失败样本与对应 Trace"},
		}
	}

	return ReportConclusion{
		Status: "improved", Conclusive: true, Improvement: "yes", ReleaseDecision: "approved",
		Summary: "候选策略通过离线质量门，可以进入受控发布流程。", Regressions: []string{},
		NextActions: []string{"复核关键指标与失败样本", "提交受控发布申请"},
	}
}
