# 06-05 实验状态与 A/B Test

这一节讲实验平台。策略发布回答“是否把某个策略上线”，实验平台回答“怎样在受控范围内比较 baseline 和 candidate”。它处理状态、目标范围、流量分桶、影子模式和结果汇总。

## 1. 学完这一节你应该能看懂什么

| 能力 | 对应项目文件 |
|---|---|
| 看懂实验配置与端口契约 | `backend/internal/contexts/governance/domain/ports.go` |
| 看懂实验用例编排 | `backend/internal/contexts/governance/application/experiment_service.go` |
| 看懂分流决策与内存态存储适配 | `backend/internal/contexts/governance/infrastructure/experiment_store.go`、`experiment_adapter.go` |
| 看懂实验 Admin API | `backend/api/handler/kb/handler_experiment.go` |
| 看懂实验如何进入检索主链路 | `backend/api/handler/kb/handler.go` |
| 看懂实验对知识库绑定和缓存策略的影响 | `backend/api/handler/kb/knowledge_base_binding.go`、`backend/api/handler/kb/semantic_cache_l2.go` |
| 看懂前端类型定义 | `admin/src/types/kb.ts` |

## 2. 先用业务场景讲清楚它为什么存在

团队想验证“把候选 TopK 从 5 调到 8 是否提升召回”。直接全量改配置风险太大，只在线下评测又可能不代表真实用户流量。实验平台提供中间方案：

1. 只对某些知识库生效。
2. 只对某些问题类型生效。
3. 只让稳定哈希后的 10% 用户进入 candidate。
4. 支持 shadow mode，让候选策略只记录观察，不影响用户结果。
5. 根据检索日志汇总样本数、延迟差异、上下文 token 差异和错误率差异。

## 3. 先补齐必须懂的基础概念

A/B Test，中文叫 A/B 实验。A 是 baseline，B 是 candidate。它不是随机“试试看”，而是要有目标范围、分桶规则、开始结束时间、成功指标和回滚条件。

分桶，指把用户或请求稳定分到 baseline 或 candidate。项目里用 `userID` 或 `requestID` 做 FNV 哈希，保证同一个用户或请求键稳定落入同一组。

Shadow Mode，中文叫影子模式。它让 candidate 在后台观察或标记，但不一定影响用户看到的主结果。适合高风险策略先验证日志和成本。

实验状态机，指实验从 `draft` 到 `running`、`paused`、`stopped`、`finished` 的生命周期。没有状态机，实验可能在过期后仍然影响线上。

## 4. 本项目真实功能链路总览

### 4.1 架构图

```mermaid
flowchart TD
  A["实验配置 API"] --> B["ExperimentGovernanceService.SaveExperiment"]
  B --> C["内存实验状态"]
  D["检索请求"] --> E["ExperimentAdapter.Decide"]
  E --> F["baseline/candidate/shadow 决策"]
  F --> G["RetrieveOptions 覆盖"]
  G --> H["检索日志记录 experiment_id/group"]
  H --> I["ExperimentGovernanceService.BuildSummary"]
```

### 4.2 实验决策流程

```mermaid
flowchart TD
  A["请求进入检索链路"] --> B{"实验平台是否启用"}
  B -->|否| C["no_active_experiment"]
  B -->|是| D{"状态 running 且在时间窗内"}
  D -->|否| C
  D -->|是| E{"环境/知识库/query_type 是否匹配"}
  E -->|否| C
  E -->|是| F{"Shadow Mode?"}
  F -->|是| G["shadow"]
  F -->|否| H{"是否命中流量桶"}
  H -->|是| I["candidate + override"]
  H -->|否| J["baseline"]
```

## 5. 本项目核心代码精读

文件：`backend/internal/contexts/governance/infrastructure/experiment_store.go`（当前存储模型）；跨层契约见 `backend/internal/contexts/governance/domain/ports.go` 的 `ExperimentRecord`

```go
// experimentConfigRecord 是基础设施层当前的实验配置存储模型。
// 它描述实验比较什么策略、影响哪些知识库/问题类型/环境、流量比例是多少。
// 如果缺少这些边界，实验就会变成不可控的线上配置变更。
type experimentConfigRecord struct {
	ExperimentID      string    `json:"experiment_id"`
	ExperimentName    string    `json:"experiment_name"`
	StrategyType      string    `json:"strategy_type"`
	BaselineVersion   string    `json:"baseline_version"`
	CandidateVersion  string    `json:"candidate_version"`
	TrafficRatio      int       `json:"traffic_ratio"`
	TargetKBIDs       []uint64  `json:"target_kb_ids,omitempty"`
	TargetQueryTypes  []string  `json:"target_query_types,omitempty"`
	TargetEnvironment string    `json:"target_environment,omitempty"`
	ShadowMode        bool      `json:"shadow_mode"`
	Status            string    `json:"status"`
}
```

文件：`backend/internal/contexts/governance/infrastructure/experiment_store.go`。检索应用层通过 `experiment_adapter.go` 的 `ExperimentAdapter.Decide` 调用它，而不是直接依赖存储细节。

```go
// decideOne 是一次检索请求是否进入实验的判断核心。
// 它先检查平台、状态、时间窗、环境、知识库和问题类型，再做 shadow 或 A/B 分桶。
// 顺序不能随意调换：范围过滤必须早于分桶，否则无关流量会被错误计入实验。
func decideOne(cfg *config.Config, record experimentConfigRecord, scope requestScope) experimentDecision {
	if !cfg.RAG.FeatureFlags.EnableExperimentPlatform {
		return experimentDecision{Reason: "experiment_platform_disabled"}
	}
	if record.Status != StatusRunning {
		return experimentDecision{Reason: "experiment_not_running"}
	}
	if !matchesEnvironment(scope.userRole, record.TargetEnvironment) {
		return experimentDecision{Reason: "environment_mismatch"}
	}
	if len(record.TargetKBIDs) > 0 && !matchesAnyKB(scope.kbIDs, record.TargetKBIDs) {
		return experimentDecision{Reason: "kb_mismatch"}
	}
	if len(record.TargetQueryTypes) > 0 && !containsFold(record.TargetQueryTypes, scope.queryType) {
		return experimentDecision{Reason: "query_type_mismatch"}
	}
	if record.ShadowMode {
		return experimentDecision{Matched: true, Group: GroupShadow, Reason: "shadow_mode", Override: buildOverride(record, scope)}
	}
	if !matchesBucket(scope.userID, scope.requestID, record.TrafficRatio) {
		return experimentDecision{Matched: true, Group: GroupBaseline, Reason: "baseline_bucket"}
	}
	return experimentDecision{Matched: true, Group: GroupCandidate, Reason: "candidate_bucket", Override: buildOverride(record, scope)}
}
```

文件：`backend/internal/contexts/governance/infrastructure/experiment_store.go`；`ExperimentAdapter` 会把这里的结果转换为 Retrieval 应用层 DTO。

```go
// buildOverride 把实验候选版本翻译成检索链路能理解的覆盖参数。
// 例如 candidate_topk 实验会改变 CandidateTopK，rewrite 实验可以强制关闭改写。
// 如果这里和检索链路字段不一致，日志会显示进入 candidate，但实际策略没有变化。
func buildOverride(record experimentConfigRecord, scope requestScope) experimentOverride {
	override := experimentOverride{QueryType: scope.queryType}
	switch record.StrategyType {
	case StrategyTypeCandidateTopK:
		if value, err := parseCandidateTopK(record.CandidateVersion); err == nil {
			override.CandidateTopK = value
		}
	case StrategyTypeRewrite:
		if strings.EqualFold(strings.TrimSpace(record.CandidateVersion), "rewrite_off") {
			override.ForceRewriteOff = true
		}
	}
	return override
}
```

## 6. 专业字段和设计细节拆解

| 字段 | 中文解释 | 影响 |
|---|---|---|
| `strategy_type` | 实验策略类型 | 当前支持 `rewrite` 和 `candidate_topk` |
| `baseline_version` | 基线版本 | 日志和报告里的 A 组 |
| `candidate_version` | 候选版本 | 可解析成 TopK 或改写开关 |
| `traffic_ratio` | 候选流量比例 | 0 到 100，决定多少请求进入 B 组 |
| `target_kb_ids` | 目标知识库 | 限定实验影响范围 |
| `target_query_types` | 目标问题类型 | 避免所有问题都进入实验 |
| `target_environment` | 目标环境 | `all`、`internal`、`external` |
| `shadow_mode` | 影子模式 | 命中后进入 shadow 组 |
| `status` | 实验状态 | 只有 `running` 会影响请求 |

## 7. 当时 AI 为什么可能会这样设计

实验治理现在放在 `internal/contexts/governance`，而不是写进某个 handler：领域层定义端口和记录，应用层编排保存、决策、回滚与汇总，基础设施层实现当前的配置存储和稳定分桶。这样检索主链路、Admin API、周报和缓存策略可以共享同一套实验决策。`Decision` 同时带 `Group`、`Reason` 和 `Override`，让日志、排障和策略分析知道“为什么这个请求进入了哪一组”。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

```text
请阅读实验平台相关代码：
backend/internal/contexts/governance/domain/ports.go
backend/internal/contexts/governance/application/experiment_service.go
backend/internal/contexts/governance/infrastructure/experiment_store.go
backend/api/handler/kb/handler_experiment.go
backend/api/handler/kb/handler.go
backend/api/handler/kb/knowledge_base_binding.go

请输出：
实验配置字段含义；
Decide 的完整判断顺序；
baseline、candidate、shadow 组如何产生；
实验结果如何从检索日志汇总；
如果新增 rerank_model 实验类型，需要改哪些结构、解析、覆盖参数、日志字段和测试。
```

## 9. 如何检查 AI 写得对不对

| 检查项 | 为什么重要 |
|---|---|
| 状态不是 `running` 时不生效 | 防止暂停或结束实验继续影响线上 |
| 时间窗检查正确 | 防止过期实验污染数据 |
| 先范围匹配再分桶 | 保证样本只来自目标范围 |
| 分桶稳定 | 同一用户反复跳组会污染实验 |
| `Override` 真正进入检索参数 | 否则实验只是日志标签 |
| 日志包含 experiment_id/group | 没有日志就无法汇总实验结果 |
| shadow 不污染缓存 | 高风险候选结果不能进入可复用缓存 |

## 10. 常见问题和排障方法

| 症状 | 可能原因 | 检查位置 | 修复结果 |
|---|---|---|---|
| 所有请求都是 no_active_experiment | 平台开关未启用或无 running 实验 | `EnableExperimentPlatform`、`Status` | 开启并启动实验 |
| candidate 样本太少 | `traffic_ratio` 太低或目标范围太窄 | `TrafficRatio`、`TargetKBIDs` | 扩大比例或范围 |
| candidate 没有效果 | `buildOverride` 未映射到检索参数 | `knowledge_base_binding.go` | 搜索参数实际变化 |
| shadow 结果影响缓存 | 缓存未识别 shadow 高风险 | `semantic_cache_l2.go` | shadow 不写入高风险缓存 |
| 汇总没有延迟差异 | 日志缺少 experiment group | `BuildSummary` 输入日志 | baseline/candidate 样本都有值 |

## 11. 本节总结和练习

三个要点：

1. 实验平台把策略验证限制在明确范围内。
2. A/B 分桶要稳定、可解释、可追踪。
3. 实验结果必须落到日志和汇总指标，否则无法决策。

练习：

1. 设计一个 `candidate_topk` 从 5 到 8 的实验配置。
2. 阅读 `matchesBucket`，解释为什么它比随机数更适合实验。
3. 让 AI 新增一种实验策略类型，然后你检查是否同步改了校验、覆盖、日志和测试。
