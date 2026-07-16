# 06-02 Evaluation Runner 与指标计算

这一节讲离线评测如何真正跑起来。项目里的 Evaluation Runner 会对同一批评测样本执行多套策略，收集每条 query 的结果，然后计算召回、排序、引用、拒答、路由贡献、延迟和 Gate。它是“策略能不能上线”的计算层。

## 1. 学完这一节你应该能看懂什么

| 能力 | 对应项目文件 |
|---|---|
| 看懂评测运行如何创建和异步执行 | `backend/api/handler/kb/handler_eval_run.go` |
| 看懂 Runner 如何执行多策略评测 | `backend/internal/contexts/evaluation/domain/runner.go` |
| 看懂指标计算方式 | `backend/internal/contexts/evaluation/domain/metrics.go` |
| 看懂 Gate 阈值如何阻止低质量策略 | `backend/internal/contexts/evaluation/domain/gate.go` |
| 看懂应用服务如何编排运行生命周期 | `backend/internal/contexts/evaluation/application/eval_run_service.go` |
| 看懂真实检索器如何接入评测框架 | `backend/internal/contexts/evaluation/infrastructure/searcher_adapter.go` |
| 看懂评测脚本入口 | `backend/scripts/evaluation/evaluate.py`、`backend/scripts/evaluation/evaluate_trulens.py` |

## 2. 先用业务场景讲清楚它为什么存在

一个候选策略打开了 Query Rewrite 和 Parent-Child Retrieval。它在少数问题上召回更好，但延迟更高，且有几条原本能回答的问题被证据门禁拒答了。这个时候不能只看“平均召回提升”，还要问：

1. 召回提升是否超过门槛？
2. P95 延迟是否恶化到不可接受？
3. 拒答误伤率是否变高？
4. 引用准确率有没有下降？
5. 哪些 query 失败，能不能点回 Debug Trace？

Runner 的作用就是把这些问题变成可计算的报告，而不是靠人凭感觉判断。

## 3. 先补齐必须懂的基础概念

Evaluation Runner，就是离线评测执行器。它接收一批 `domain.DatasetCase` 和多套 `domain.StrategyProfile`，对每条样本调用真实检索器，最后生成 `domain.Report`。DDD 重构后，纯计算在领域层，运行状态编排在应用层，Milvus 检索适配在基础设施层。

策略配置，项目字段是 `StrategyProfile`。它描述本次评测打开哪些检索能力，例如 `EnableQueryRewrite`、`EnableDynamicTopK`、`EnableAdvancedRerank`、`EnableEvidenceRefusal`、`FusionStrategy`。

召回率 `RecallAtK`，意思是在前 K 条结果里找到了多少正确证据。它回答“该找的有没有找回来”。

MRR，意思是第一个正确结果排在多靠前。它回答“正确证据是不是排在用户容易看到的位置”。

NDCG，意思是整体排序质量。它比 Recall 更关注正确结果的位置。

Gate，中文可以叫质量门禁。它用阈值检查候选策略是否满足上线条件，例如召回提升至少 0.08，P95 延迟回退比例不能超过 20%。

## 4. 本项目真实功能链路总览

### 4.1 架构图

```mermaid
flowchart TD
  A["Admin 创建评测运行"] --> B["CreateEvalRun"]
  B --> C["KBEvalRun 状态 pending"]
  C --> D["EvalRunService.ExecuteRun 异步任务"]
  D --> E["EvalRunExecutor"]
  E --> F["Evaluation 领域层 domain.Runner"]
  F --> G["真实 Retriever / HybridRetriever"]
  F --> H["Report JSON"]
```

### 4.2 主流程图

```mermaid
flowchart TD
  A["加载 ready 数据集"] --> B["解析 profiles 和 Gate 阈值"]
  B --> C["创建 KBEvalRun"]
  C --> D["状态 running"]
  D --> E["逐策略执行所有样本"]
  E --> F["计算 QueryMetrics"]
  F --> G["聚合 AggregateMetrics"]
  G --> H["构建 ComparisonSummary"]
  H --> I["EvaluateGate"]
  I --> J["保存 runtime/eval-reports/{run_id}.json"]
```

`CreateEvalRun` 只负责解析 HTTP 请求并调用 `EvalRunService.CreateAndExecuteRun`。应用服务校验数据集、创建运行记录并启动 goroutine；真正的评测在 `EvalRunService.ExecuteRun` 中完成：加载样本、转成 `domain.DatasetCase`、调用 `EvalRunExecutor.Execute`、保存报告并更新状态。

## 5. 本项目核心代码精读

文件：`backend/api/handler/kb/handler_eval_run.go`

```go
// CreateEvalRun 是 Admin 触发离线评测的入口。
// 它不在 HTTP 请求里同步跑完整评测，否则一次大数据集会阻塞接口甚至超时。
// 它只校验数据集、解析策略和 Gate，然后创建 pending 记录并异步执行。
func CreateEvalRun(ctx context.Context, c *app.RequestContext) {
	var req createEvalRunRequest
	if err := c.BindAndValidate(&req); err != nil {
		response.BadRequest(ctx, c, "invalid request: "+err.Error())
		return
	}

	// Handler 只把 DTO 转成应用层请求；数据集 ready 校验、运行记录创建和 goroutine 生命周期
	// 都由 EvalRunService 统一编排，避免 HTTP 层绕过领域状态约束。
	service := newEvalRunService()
	run, err := service.CreateAndExecuteRun(ctx, application.CreateRunRequest{
		DatasetID:        req.DatasetID,
		BaselineProfile:  req.BaselineProfile,
		CandidateProfile: req.CandidateProfile,
		Profiles:         req.Profiles,
		GateThresholds:   req.GateThresholds,
		CreatedBy:        middleware.GetUserID(c),
	})
	if err != nil {
		response.ErrorFromErr(ctx, c, err)
		return
	}
	response.Success(ctx, c, run)
}
```

文件：`backend/internal/contexts/evaluation/infrastructure/searcher_adapter.go`

```go
// DefaultEvalRunExecutor 把“评测框架”连接到“真实检索服务”。
// Runner 只认识 Searcher 接口，不关心底层是普通向量检索还是混合检索。
// 这样后续增加新策略时，只要在 buildSearcher 中翻译 StrategyProfile 即可。
func (e *DefaultEvalRunExecutor) Execute(ctx context.Context, spec domain.RunExecutionSpec, dataset []domain.DatasetCase) (*domain.Report, error) {
	manager, err := milvus.GetMilvusManager()
	if err != nil {
		return nil, err
	}

	runner := &domain.Runner{
		Factory: func(profile domain.StrategyProfile) (domain.Searcher, error) {
			return buildSearcher(&config.Global, manager, profile, config.Global.Milvus.CollectionName)
		},
	}
	return runner.Run(
		ctx,
		dataset,
		spec.Profiles,
		spec.GateThresholds,
		spec.BaselineProfile,
		spec.CandidateProfile,
	)
}
```

文件：`backend/internal/contexts/evaluation/domain/runner.go`

```go
// Run 是离线评测核心循环。
// 它对每个策略 profile 跑完整数据集，再把每条 query 的结果聚合成策略级指标。
// 后面的 baseline/candidate 对比和 Gate 都依赖 results 里的 Metrics 与 Queries。
func (r *Runner) Run(ctx context.Context, dataset []DatasetCase, profiles []StrategyProfile, thresholds GateThresholds, baselineName, candidateName string) (*Report, error) {
	if len(dataset) == 0 {
		return nil, fmt.Errorf("evaluation dataset is empty")
	}
	if len(profiles) == 0 {
		return nil, fmt.Errorf("strategy profiles are empty")
	}

	results := make([]StrategyResult, 0, len(profiles))
	for _, profile := range profiles {
		searcher, err := r.Factory(profile)
		if err != nil {
			return nil, fmt.Errorf("create searcher for %s: %w", profile.Name, err)
		}

		// 每条样本都会变成 QueryMetrics。
		// 如果这里漏掉 ResultIDs 或 CitationTargets，报告能生成，但 Recall 和引用指标会失真。
		queryMetrics := make([]QueryMetrics, 0, len(dataset))
		for _, item := range dataset {
			outcome, err := searcher.Search(ctx, item)
			if err != nil {
				return nil, fmt.Errorf("strategy %s query %s failed: %w", profile.Name, item.ID, err)
			}
			_ = outcome
			_ = queryMetrics
		}

		results = append(results, StrategyResult{
			Strategy: profile,
			Metrics:  aggregateQueryMetrics(queryMetrics, nil, 0),
			Queries:  queryMetrics,
		})
	}
	return &Report{Results: results}, nil
}
```

上面是教学摘录，省略了完整字段赋值。真实代码会把每条样本计算成 `QueryMetrics`，包括 `RecallAtK`、`MRR`、`NDCG`、`CitationAccuracy`、`RefusalFalsePositive`、`DenseContribution`、`SparseContribution` 等。

文件：`backend/internal/contexts/evaluation/domain/gate.go`

```go
// EvaluateGate 是策略上线前的质量门禁。
// 它不重新跑检索，只检查 Runner 已经算出的 baseline/candidate 差异。
// 如果某条 check 失败，策略中心和评测报告都会把它展示为不可安全放量的原因。
func EvaluateGate(comparison ComparisonSummary, thresholds GateThresholds) GateResult {
	checks := []GateCheck{
		{
			Name:     "recall_at_k_delta",
			Actual:   comparison.RecallDelta,
			Expected: thresholds.MinRecallDelta,
			Passed:   comparison.RecallDelta >= thresholds.MinRecallDelta,
			Message:  "candidate recall gain must stay above threshold",
		},
		{
			Name:     "p95_latency_regression_ratio",
			Actual:   comparison.P95LatencyDeltaRatio,
			Expected: thresholds.MaxP95LatencyRegressionRatio,
			Passed:   comparison.P95LatencyDeltaRatio <= thresholds.MaxP95LatencyRegressionRatio,
			Message:  "candidate P95 regression ratio must stay within threshold",
		},
	}
	return GateResult{Checks: checks}
}
```

## 6. 专业字段和设计细节拆解

| 指标 | 中文含义 | 代码位置 | 用途 |
|---|---|---|---|
| `RecallAtK` | 前 K 条里命中多少正确证据 | `computeRecallAtK` | 判断召回能力 |
| `MRR` | 第一个正确结果的倒数排名 | `computeMRR` | 判断首个正确结果是否靠前 |
| `NDCG` | 排序质量 | `computeNDCG` | 判断整体排序 |
| `CitationAccuracy` | 引用目标命中比例 | `computeCitationAccuracy` | 判断引用是否可信 |
| `RefusalFalsePositiveRate` | 不该拒答却拒答的比例 | `aggregateQueryMetrics` | 防止证据门禁误伤 |
| `P95LatencyMS` | 95 分位延迟 | `percentileLatency` | 防止候选策略拖慢线上 |
| `DenseRouteContribution` | Dense 路由贡献 | `aggregateQueryMetrics` | 判断混合检索中语义召回作用 |
| `SparseRouteContribution` | Sparse 路由贡献 | `aggregateQueryMetrics` | 判断关键词召回作用 |

## 7. 当时 AI 为什么可能会这样设计

Runner 采用 `Searcher` 接口是为了隔离评测框架和检索实现。评测框架只关心输入样本和输出结果，具体策略如何构造由 `EvalRunExecutor` 负责。这样做有三个好处：

1. 评测核心逻辑可以用 fake searcher 写单元测试。
2. 新增策略时不用改指标计算逻辑。
3. 离线报告和线上检索共享真实链路，避免“评测跑的是假实现”。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

```text
请阅读本项目离线评测执行链路：
backend/api/handler/kb/handler_eval_run.go
backend/internal/contexts/evaluation/application/eval_run_service.go
backend/internal/contexts/evaluation/infrastructure/searcher_adapter.go
backend/internal/contexts/evaluation/domain/runner.go
backend/internal/contexts/evaluation/domain/metrics.go
backend/internal/contexts/evaluation/domain/gate.go

请先不要改代码，输出：
1. CreateEvalRun 到 Report 保存的完整调用链；
2. 每个 QueryMetrics 字段来自哪里；
3. Gate 的默认阈值和失败条件；
4. 如果新增一个 “empty_result_delta” Gate，需要改哪些文件、测试哪些场景。
```

## 9. 如何检查 AI 写得对不对

| 检查项 | 为什么重要 |
|---|---|
| 是否继续使用 `Searcher` 接口 | 避免把指标逻辑和检索实现耦合死 |
| 是否保留异步执行 | 避免 HTTP 请求长时间阻塞 |
| 是否校验 ready 数据集 | 避免坏样本进入报告 |
| 是否正确处理 baseline/candidate | 没有对比就没有 Gate |
| 是否保留每条 query 的明细 | 失败排查依赖明细 |
| 是否测试 Gate pass/fail | 上线门禁必须可回归 |

## 10. 常见问题和排障方法

| 症状 | 可能原因 | 检查位置 | 修复结果 |
|---|---|---|---|
| 评测运行一直 pending | goroutine 未执行或执行异常 | `EvalRunService.ExecuteRun`、后台日志 | 状态进入 running/succeeded/failed |
| 运行失败提示 dataset empty | 数据集没有样本或转换失败 | `KBEvalCaseDao.ListAllByDatasetID` | 样本数量正常 |
| 报告没有 Gate | `thresholds` 或 comparison 构建失败 | `Runner.Run`、`EvaluateGate` | 报告包含 `gate.checks` |
| P95 延迟异常高 | 候选策略重排或改写慢 | `P95LatencyMS`、检索日志 | 调整超时或灰度范围 |
| 拒答误伤率高 | 证据门禁阈值过严 | `RefusalFalsePositiveRate` | 降低阈值或修正样本标签 |

## 11. 本节总结和练习

三个要点：

1. Runner 是离线评测的执行与指标计算中心。
2. `EvalRunExecutor` 负责把策略配置翻译成真实检索器。
3. Gate 把指标差异变成上线前的硬性检查。

练习：

1. 阅读 `runner_test.go`，找出 Gate 失败的测试用例。
2. 手动解释 `RecallAtK`、`MRR`、`NDCG` 在同一条 query 上的区别。
3. 让 AI 设计一个新增指标，然后你检查它是否同时改了类型、计算、报告和测试。
