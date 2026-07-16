# 06-03 Baseline vs Candidate 对比

这一节讲为什么优化策略之前要冻结 baseline，以及 candidate 应该如何与 baseline 做可解释对比。在 RetrievalOps 里，“新策略更好”必须变成一份能复查的差异报告，而不是一句口头判断。

## 1. 学完这一节你应该能看懂什么

| 能力 | 对应项目文件 |
|---|---|
| 看懂 baseline/candidate 如何从评测运行里解析 | `backend/internal/contexts/evaluation/domain/runner.go` |
| 看懂报告如何呈现对比和贡献 | `backend/internal/contexts/evaluation/domain/types.go` |
| 看懂失败样本如何分类 | `backend/api/handler/kb/handler_eval_report.go` |
| 看懂评测报告页面如何展示差异 | `admin/src/components/admin/evaluation-report-page.tsx` |
| 对照已有回归报告模板 | `backend/docs/rag/kb-l7-retrieval-regression-report-template.md` |
| 对照 baseline 文档 | `backend/docs/baseline/phase2/README.md` |

## 2. 先用业务场景讲清楚它为什么存在

团队准备把 `candidate` 策略从内部流量推到 10% 灰度。它开启了高级重排和证据门禁，平均召回提升了 0.1，但部分 query 的延迟升高，且引用精确率略降。

如果没有 baseline，就只能说“候选策略看起来还行”。有了 baseline/candidate 对比，可以明确：

1. 哪些指标提升，哪些指标回退。
2. 回退是否超过 Gate 阈值。
3. 哪些失败样本最值得排查。
4. 策略中心是否允许继续灰度。

## 3. 先补齐必须懂的基础概念

Baseline，中文可以叫基线策略。它是当前稳定、可回滚、可解释的一套策略。优化前要冻结它，否则每次对比对象都变，指标就没有意义。

Candidate，中文可以叫候选策略。它是准备验证的新策略，可以只改一个开关，也可以改 TopK、重排、改写、证据门禁等多个能力。

Delta，中文就是差值。项目里 `ComparisonSummary` 记录 candidate 减 baseline 的结果，例如 `RecallDelta`、`P95LatencyDeltaMS`。

回归报告，是一次优化是否能上线的证据包。它不只写“提升多少”，还要写失败样本、风险、Gate、回滚方案。

## 4. 本项目真实功能链路总览

### 4.1 架构图

```mermaid
flowchart TD
  A["StrategyProfile 列表"] --> B["Runner 执行每个 profile"]
  B --> C["StrategyResult[]"]
  C --> D["resolveStrategyResult"]
  D --> E["Baseline Result"]
  D --> F["Candidate Result"]
  E --> G["buildComparison"]
  F --> G
  G --> H["Gate / Report / 策略中心"]
```

### 4.2 对比流程图

```mermaid
flowchart TD
  A["评测报告 results"] --> B{"显式 baseline_profile?"}
  B -->|是| C["按名称找 baseline"]
  B -->|否| D["找 Baseline=true 或第一个 profile"]
  A --> E{"显式 candidate_profile?"}
  E -->|是| F["按名称找 candidate"]
  E -->|否| G["找 Candidate=true 或最后一个 profile"]
  C --> H["计算指标差异"]
  D --> H
  F --> H
  G --> H
  H --> I["失败样本和 Gate"]
```

## 5. 本项目核心代码精读

文件：`backend/internal/contexts/evaluation/domain/runner.go`

```go
// resolveStrategyResult 决定哪个结果是 baseline 或 candidate。
// 它先尊重运行请求里的显式名称，再回退到 StrategyProfile 上的 Baseline/Candidate 标记。
// 如果这里选错，对比报告会把两个策略颠倒，Gate 也会给出错误结论。
func resolveStrategyResult(results []StrategyResult, explicitName string, preferBaseline, preferCandidate bool) *StrategyResult {
	if explicitName != "" {
		for i := range results {
			if results[i].Strategy.Name == explicitName {
				return &results[i]
			}
		}
	}
	for i := range results {
		if preferBaseline && results[i].Strategy.Baseline {
			return &results[i]
		}
		if preferCandidate && results[i].Strategy.Candidate {
			return &results[i]
		}
	}
	if preferCandidate && len(results) > 0 {
		return &results[len(results)-1]
	}
	if len(results) > 0 {
		return &results[0]
	}
	return nil
}
```

文件：`backend/internal/contexts/evaluation/domain/runner.go`

```go
// buildComparison 把候选策略指标减去基线指标。
// 正向指标如 Recall、MRR、Citation 越大越好；延迟和误伤率则需要结合 Gate 反向判断。
// 下游策略中心会读取这些 delta，决定是否展示为通过、失败或样本不足。
func buildComparison(baseline, candidate StrategyResult) ComparisonSummary {
	return ComparisonSummary{
		Baseline:                 baseline.Strategy.Name,
		Candidate:                candidate.Strategy.Name,
		RecallDelta:              candidate.Metrics.RecallAtK - baseline.Metrics.RecallAtK,
		MRRDelta:                 candidate.Metrics.MRR - baseline.Metrics.MRR,
		NDCGDelta:                candidate.Metrics.NDCG - baseline.Metrics.NDCG,
		CitationPrecisionDelta:   candidate.Metrics.CitationPrecision - baseline.Metrics.CitationPrecision,
		RefusalFalsePositiveRate: candidate.Metrics.RefusalFalsePositiveRate,
		P95LatencyDeltaMS:        candidate.Metrics.P95LatencyMS - baseline.Metrics.P95LatencyMS,
		P95LatencyDeltaRatio:     computeDeltaRatio(baseline.Metrics.P95LatencyMS, candidate.Metrics.P95LatencyMS),
		CandidateModelRewrite:    candidate.Strategy.EnableModelAssistedRewrite,
	}
}
```

文件：`backend/internal/contexts/evaluation/application/eval_report_service.go`。Handler 只负责返回应用服务生成的失败样本 DTO，归因规则不再放在 HTTP 层。

```go
// classifyFailureReason 把一条失败样本归因成页面可读的原因。
// 它让回归报告不只展示“candidate 变差”，还能提示是召回、引用、拒答还是延迟问题。
// 如果没有这个分类，研发只能逐条打开原始指标猜原因。
func classifyFailureReason(report *domain.Report, baseline domain.QueryMetrics, candidate domain.QueryMetrics) string {
	switch {
	case candidate.RecallAtK < baseline.RecallAtK:
		return "recall_regression"
	case candidate.CitationPrecision < baseline.CitationPrecision:
		return "citation_regression"
	case candidate.RefusalFalsePositive:
		return "refusal_false_positive"
	case candidate.EmptyResult && !baseline.EmptyResult:
		return "empty_result_regression"
	default:
		return "metric_regression"
	}
}
```

## 6. 专业字段和设计细节拆解

| 字段 | 中文解释 | 判断方式 | 用途 |
|---|---|---|---|
| `Baseline` | 基线策略名 | `baseline_profile` 或 `Baseline=true` | 稳定对照组 |
| `Candidate` | 候选策略名 | `candidate_profile` 或 `Candidate=true` | 待上线策略 |
| `ComparisonSummary` | 总体差异 | candidate 指标减 baseline 指标 | Gate 和报告摘要 |
| `Contribution` | 相邻策略贡献 | 当前策略减前一个策略 | 多策略链路中看每一步贡献 |
| `FailedRules` | Gate 失败规则 | `Gate.Checks` 中未通过项 | 决定是否继续灰度 |
| `FailureCase` | 失败样本 | baseline/candidate query 指标差异 | 定位 bad case |

## 7. 当时 AI 为什么可能会这样设计

这个设计把“指标计算”和“上线判断”拆开了。`Runner` 负责算每个策略的结果，`buildComparison` 负责形成差异，`EvaluateGate` 负责判断是否过门禁，`EvaluationReportPage` 负责展示失败样本。这种分层可以让同一份报告同时服务研发、算法、运营和发布审批。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

```text
请阅读本项目 baseline/candidate 对比实现：
backend/internal/contexts/evaluation/domain/runner.go
backend/internal/contexts/evaluation/domain/types.go
backend/api/handler/kb/handler_eval_report.go
admin/src/components/admin/evaluation-report-page.tsx

请输出：
baseline 和 candidate 的选择规则；
ComparisonSummary 每个 delta 的来源；
失败样本列表如何构造；
如果我要新增 “empty_rate_delta” 到报告页面，需要改哪些类型、API、前端列和测试。
```

## 9. 如何检查 AI 写得对不对

| 检查项 | 为什么重要 |
|---|---|
| baseline/candidate 没有颠倒 | 差值方向一错，所有结论都反了 |
| 正向指标和反向指标区分清楚 | 延迟增加不是好事，召回增加才是好事 |
| 失败样本能追到 query ID | 没有样本明细就无法修复 |
| 报告保留 `FusionStrategy` 等策略信息 | 否则看不出策略差异来源 |
| Gate 和报告使用同一份 comparison | 避免页面显示和门禁判断不一致 |
| 增加指标时同步改 Go 类型和 TS 类型 | 前后端契约必须一致 |

## 10. 常见问题和排障方法

| 症状 | 可能原因 | 检查位置 | 修复结果 |
|---|---|---|---|
| 报告提示 baseline missing | profiles 没有对应名称或标记 | `resolveStrategyResult` | 明确传入 `baseline_profile` |
| candidate 看似提升但 Gate 失败 | 延迟或拒答误伤超过阈值 | `Gate.Checks` | 降低风险能力或缩小灰度 |
| 失败样本没有 Debug Trace | request_id 没有对应检索日志 | `buildEvalRequestID`、检索日志 | 补齐 request_id 约定 |
| 多策略贡献看不懂 | profiles 顺序不清晰 | `buildContribution` | 按 baseline -> incremental -> candidate 排列 |
| 指标差异全为 0 | 两套 profile 实际配置相同 | `StrategyProfile` | 确认开关和参数确实变化 |

## 11. 本节总结和练习

三个要点：

1. baseline 是稳定对照组，candidate 是待验证策略。
2. 差异报告必须同时看收益和风险。
3. Gate 失败项和失败样本是后续优化的入口。

练习：

1. 找一份评测报告 JSON，手动解释 `comparison` 里的 5 个字段。
2. 设计一次“只开启 Citation Consistency”的 candidate，对比它应该影响哪些指标。
3. 让 AI 根据 `kb-l7-retrieval-regression-report-template.md` 生成回归报告草稿，然后你检查是否包含失败样本、Gate 和回滚建议。
