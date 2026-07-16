# 06-04 策略中心：Feature Flag、版本与灰度

这一节讲策略中心。评测报告告诉我们 candidate 是否值得上线，策略中心负责把“值得上线”变成可控制的开关、版本、灰度比例、操作记录和回滚入口。

## 1. 学完这一节你应该能看懂什么

| 能力 | 对应项目文件 |
|---|---|
| 看懂策略开关列表、更新和回滚 API | `backend/api/handler/kb/handler_strategy.go` |
| 看懂策略影响和 Gate 摘要 API | `backend/api/handler/kb/handler_strategy_insights.go` |
| 看懂策略中心页面 | `admin/src/components/admin/strategy-center-page.tsx` |
| 看懂策略中心使用说明 | `docs/admin页面功能详解/07-策略中心使用说明.md` |
| 看懂策略治理领域规则 | `backend/internal/contexts/governance/domain/flag_state.go` |
| 看懂策略治理应用编排 | `backend/internal/contexts/governance/application/strategy_service.go` |
| 看懂配置、版本记录的基础设施适配 | `backend/internal/contexts/governance/infrastructure/strategy_flag_adapter.go`、`strategy_flag_store.go` |

## 2. 先用业务场景讲清楚它为什么存在

一个候选策略通过了离线评测 Gate。团队下一步不是直接全量打开，而是先在内部环境或小比例用户里放量。策略中心要回答：

1. 哪个 Feature Flag 控制这项能力？
2. 当前状态是 disabled、shadow、canary 还是 enabled？
3. 灰度比例是多少？
4. 最近一次版本和操作记录是什么？
5. 离线 Gate 和在线 Impact 是否支持继续放量？
6. 如果异常，能否快速回滚到基线？

没有策略中心，RAG 优化就会变成“改配置、发服务、看日志、手动回滚”的高风险流程。

## 3. 先补齐必须懂的基础概念

Feature Flag，中文叫功能开关。它控制某个检索策略是否启用，例如 Parent-Child Retrieval、Strategic TopK、Evidence Refusal、Citation Consistency。

策略版本，指某次策略状态或参数变化留下的记录。项目里策略中心会展示 `strategy_version`，用于追踪“这次改动是哪一版”。

灰度比例，项目字段是 `rollout_percentage`。它表示只让一部分流量进入候选策略，降低全量风险。

Gate 摘要，是离线评测报告对策略是否通过质量门禁的简化展示。策略中心通过 `GetStrategyGates` 从最近成功的评测运行里读取。

Impact，中文叫策略影响。它结合在线检索日志和离线报告，展示 rewrite gain、parent fill gain、拒答率、引用支持分、P95 延迟差异、空结果率和错误率等。

## 4. 本项目真实功能链路总览

### 4.1 架构图

```mermaid
flowchart TD
  A["StrategyCenterPage"] --> B["策略开关 API"]
  A --> C["策略洞察 API"]
  B --> D["Governance 应用层 StrategyGovernanceService"]
  D --> E["领域层开关规则"]
  D --> F["基础设施层配置与版本存储"]
  D --> E["Feature Flag 状态与版本"]
  C --> F["评测报告 Report"]
  C --> G["在线检索日志 KBRetrieveLog"]
  F --> H["Gate 摘要"]
  G --> I["Impact 指标"]
```

### 4.2 策略治理流程

```mermaid
flowchart TD
  A["离线评测通过"] --> B["策略中心选择 Feature Flag"]
  B --> C["修改状态和 rollout_percentage"]
  C --> D["生成版本与操作日志"]
  D --> E["观察 Impact 和 Gate"]
  E --> F{"指标是否稳定"}
  F -->|是| G["扩大灰度或全量"]
  F -->|否| H["RollbackStrategy 回滚"]
```

## 5. 本项目核心代码精读

文件：`backend/api/handler/kb/handler_strategy.go`

```go
// UpdateStrategyFlag 是策略中心修改开关和灰度比例的入口。
// 它不直接改检索代码，而是把用户操作交给 Governance 应用服务统一编排；领域层校验规则，基础设施层记录版本并更新配置。
// 下游检索链路会按这些 Feature Flag 决定是否启用具体策略能力。
func UpdateStrategyFlag(ctx context.Context, c *app.RequestContext) {
	flagKey := strings.TrimSpace(c.Param("flag_key"))
	if flagKey == "" {
		response.BadRequest(ctx, c, "flag_key is required")
		return
	}

	var req updateStrategyFlagRequest
	if err := c.BindAndValidate(&req); err != nil {
		response.BadRequest(ctx, c, "invalid request: "+err.Error())
		return
	}

	// UpdateFlag 会处理 enabled、status、rollout_percentage 和 reason。
	// 如果绕过这个入口直接改全局配置，会丢失版本、操作记录和审计事件。
	svc := governanceinfra.NewStrategyGovernanceService(&config.Global)
	state, err := svc.UpdateFlag(ctx, govdomain.UpdateFlagRequest{
		FlagKey:           flagKey,
		Enabled:           req.Enabled,
		Status:            strings.TrimSpace(req.Status),
		RolloutPercentage: req.RolloutPercentage,
		Reason:            strings.TrimSpace(req.Reason),
		OperatorID:        middleware.GetUserID(c),
	})
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewValidationError(err.Error()))
		return
	}
	response.Success(ctx, c, state)
}
```

文件：`backend/api/handler/kb/handler_strategy.go`

```go
// RollbackStrategy 是策略中心的显式回滚入口。
// target_version 为空时回到 Phase2 baseline，这让紧急情况下可以用一个清晰动作切回稳定策略。
// flag_keys 支持只回滚部分策略，也支持全局回滚。
func RollbackStrategy(ctx context.Context, c *app.RequestContext) {
	var req rollbackStrategyRequest
	if err := c.BindAndValidate(&req); err != nil {
		response.BadRequest(ctx, c, "invalid request: "+err.Error())
		return
	}

	targetVersion := strings.TrimSpace(req.TargetVersion)
	if targetVersion == "" {
		targetVersion = govdomain.StrategyTargetPhase2Baseline
	}

	svc := governanceinfra.NewStrategyGovernanceService(&config.Global)
	result, err := svc.Rollback(ctx, govdomain.RollbackRequest{
		TargetVersion: targetVersion,
		FlagKeys:      req.FlagKeys,
		Reason:        strings.TrimSpace(req.Reason),
		OperatorID:    middleware.GetUserID(c),
	})
	if err != nil {
		response.ErrorFromErr(ctx, c, myerrors.NewValidationError(err.Error()))
		return
	}
	response.Success(ctx, c, result)
}
```

文件：`backend/api/handler/kb/handler_strategy_insights.go`

```go
// GetStrategyGates 把最近一次相关离线评测报告转成策略中心的 Gate 摘要。
// 它会按 flagKey 过滤“候选 profile 是否真的改变了这个开关”。
// 否则策略中心可能拿到一份无关报告，误判当前开关已经通过 Gate。
func GetStrategyGates(ctx context.Context, c *app.RequestContext) {
	flagKey, versionID, err := resolveStrategySelection(c)
	if err != nil {
		response.ErrorFromErr(ctx, c, err)
		return
	}

	evalCtx, evalErr := findLatestRelevantEvalContext(flagKey)
	if evalErr != nil {
		response.ErrorFromErr(ctx, c, evalErr)
		return
	}

	resp := strategyGateSummaryResponse{
		FlagKey:    flagKey,
		Version:    versionID,
		GateStatus: strategyGateStatusMissingReport,
	}
	if evalCtx == nil {
		resp.ContractGaps = []string{"eval_report"}
		response.Success(ctx, c, resp)
		return
	}

	resp.Passed = evalCtx.Report.Gate.Passed
	resp.GateStatus = strategyGateStatusFailed
	if evalCtx.Report.Gate.Passed {
		resp.GateStatus = strategyGateStatusPassed
	}
	response.Success(ctx, c, resp)
}
```

## 6. 专业字段和设计细节拆解

| 字段 | 中文解释 | 所在层 | 常见误解 |
|---|---|---|---|
| `flag_key` | 策略开关唯一键 | 前后端 API | 不是页面展示名，不能随便改 |
| `enabled` | 是否启用 | 策略状态 | 启用不代表全量，仍可能受灰度比例限制 |
| `status` | 策略阶段状态 | 策略中心 | 通常表示 disabled、shadow、canary、enabled、error、rollback |
| `rollout_percentage` | 灰度比例 | 策略中心 | 不是评测比例，是线上流量比例 |
| `strategy_version` | 策略版本 | 版本记录 | 用于审计和回滚，不是代码版本 |
| `gate_status` | Gate 结果摘要 | 策略洞察 | 来自离线评测报告，不等同于在线稳定 |
| `contract_gaps` | 数据契约缺口 | 策略洞察 | 表示缺少日志、报告或指标，不能假装指标为 0 |

## 7. 当时 AI 为什么可能会这样设计

策略中心把“开关管理”和“质量洞察”放在同一页面，是为了让操作者在修改策略前能看到证据。`handler_strategy.go` 负责写状态，`handler_strategy_insights.go` 负责读评测和日志，这样写操作和观测操作互不混杂，但页面能形成一个完整决策面板。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

```text
请阅读本项目策略中心实现：
backend/api/handler/kb/handler_strategy.go
backend/api/handler/kb/handler_strategy_insights.go
admin/src/components/admin/strategy-center-page.tsx
docs/admin页面功能详解/07-策略中心使用说明.md

请输出：
Feature Flag 列表、更新、版本、回滚、Impact、Gate 的 API 链路；
每个策略状态和 rollout_percentage 的含义；
如果新增一个策略开关 RAG_ENABLE_X，需要修改哪些 Governance 领域规则、应用服务、基础设施适配、handler、前端类型和测试；
上线、灰度、回滚的验收清单。
```

## 9. 如何检查 AI 写得对不对

| 检查项 | 为什么重要 |
|---|---|
| 是否校验 `flag_key` 是受管开关 | 防止任意配置被页面改动 |
| 是否记录 reason 和 operator | 策略变更必须可审计 |
| 是否生成版本记录 | 没有版本就无法回滚 |
| 是否区分离线 Gate 和在线 Impact | 二者解决的问题不同 |
| 是否保留 `contract_gaps` | 缺数据时不能误报健康 |
| 是否补前端类型和页面测试 | 策略中心是高风险运营入口 |

## 10. 常见问题和排障方法

| 症状 | 可能原因 | 检查位置 | 修复结果 |
|---|---|---|---|
| 策略开关无法修改 | `flag_key` 不受支持或状态非法 | `govdomain.IsManagedFeatureFlag`、`StrategyGovernanceService.UpdateFlag` | 使用受管开关 |
| Gate 显示 missing report | 没有成功评测报告 | `findLatestRelevantEvalContext` | 先跑相关评测 |
| Impact 样本不足 | baseline 或 candidate 日志少于阈值 | `strategySampleTooSmall` | 延长观察窗口或增加流量 |
| 回滚后仍有异常 | 只回滚了部分开关 | `RollbackStrategy` 请求体 | 执行全量回滚到 baseline |
| 页面显示 contract gap | 日志或报告字段缺失 | `GetStrategyImpact` | 补日志字段或评测报告 |

## 11. 本节总结和练习

三个要点：

1. 策略中心是 Feature Flag、版本、灰度和回滚的操作入口。
2. Gate 证明离线评测是否过关，Impact 证明线上运行是否稳定。
3. 所有策略变更都应该有 reason、版本和审计记录。

练习：

1. 找到 `StrategyCenterPage` 中加载详情的 `loadDetail`，列出它并发请求了哪些接口。
2. 设计一个从 `shadow` 到 `canary` 的放量计划。
3. 让 AI 为新增 Feature Flag 生成改动方案，然后检查是否包含回滚、审计和测试。
