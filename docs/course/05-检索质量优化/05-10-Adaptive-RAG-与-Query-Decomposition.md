# 05-10 Adaptive RAG 与 Query Decomposition

这一节讲检索质量优化的组合形态：Adaptive RAG（自适应 RAG）和 Query Decomposition（查询分解）。本项目目前已经具备一组 Phase3 策略开关、状态、灰度和回滚合同；查询分解更多来自教学任务设计，适合作为后续高级策略接入。

## 1. 学完这一节你应该能看懂什么

| 能力 | 对应项目文件 |
|---|---|
| 看懂治理上下文管理的高级检索开关 | `backend/internal/contexts/governance/domain/flag_state.go` |
| 看懂策略状态、版本和回滚编排 | `backend/internal/contexts/governance/application/strategy_service.go` |
| 看懂配置持久化与热更新适配 | `backend/internal/contexts/governance/infrastructure/strategy_flag_store.go` |
| 看懂 Query Decomposition 教学任务 | `docs/docs_teach/TASK-010-query-decomposition.md` |
| 看懂 Adaptive RAG 教学任务 | `docs/docs_teach/TASK-011-adaptive-rag.md` |
| 看懂当前检索请求里的 query type 和 strategy version | `backend/internal/milvus/retrieval/options.go` |
| 看懂语义缓存为什么要求 query type 和 strategy version | `backend/api/handler/kb/semantic_cache_l2.go` |

## 2. 先用业务场景讲清楚它为什么存在

不同问题需要不同策略：

1. “CAS 是什么？”适合短 TopK、快速检索。
2. “对比 Kafka 和 RocketMQ 的顺序性、可靠性和延迟。”适合更大 TopK、可能需要查询分解。
3. “Spring AOP 为什么失效？”适合术语扩展、Sparse 加强和 Rerank。
4. “公司报销制度里没有海外差旅怎么办？”适合证据门禁和拒答。

Adaptive RAG 的目标不是让策略变复杂，而是让不同 query 走合适的策略，并且能灰度、评测、回滚。

## 3. 先补齐必须懂的基础概念

Adaptive RAG（自适应 RAG）就是根据 query 类型、风险等级、业务场景动态选择检索策略。

Query Decomposition（查询分解）就是把复杂问题拆成多个子问题分别检索，再聚合证据。例如“对比 A 和 B 在 C 方面的差异”可以拆成“A 在 C 方面是什么”“B 在 C 方面是什么”“差异是什么”。

Feature Flag 是功能开关。高级检索策略不应该一次性全量上线，而要支持 shadow、canary、enabled、rolling_back。

Strategy Version 是策略版本。缓存、评测、日志和回滚都要知道当前用的是哪一版策略。

## 4. 本项目真实功能链路总览

### 4.1 Adaptive RAG 架构图

```mermaid
flowchart TD
  A["用户 query"] --> B["Query Type / Risk 判断"]
  B --> C["策略路由"]
  C --> D["Feature Flag 状态"]
  D --> E{"策略是否启用"}
  E -->|否| F["Phase2 Baseline"]
  E -->|是| G["Parent-Child / StrategicTopK / Evidence / Rewrite"]
  G --> H["带 strategy_version 的检索结果"]
```

### 4.2 Query Decomposition 未来接入流程

```mermaid
flowchart TD
  A["复杂 query"] --> B["复杂度判断"]
  B --> C{"是否需要分解"}
  C -->|否| D["标准 Hybrid Retrieval"]
  C -->|是| E["生成 2-5 个子 query"]
  E --> F["每个子 query 独立检索"]
  F --> G["合并候选并去重"]
  G --> H["统一 Rerank 和 Evidence Gate"]
```

## 5. 本项目核心代码精读

文件：`backend/internal/contexts/governance/domain/flag_state.go`

```go
// managedFeatureFlags 是治理上下文的受管开关清单。
// Admin、回滚、状态列表和配置热更新都以它为准；
// 如果新增策略但没加入这里，前端和回滚链路可能看不到它。
var managedFeatureFlags = []string{
	FlagParentChildRetrieval,
	FlagStrategicTopK,
	FlagEvidenceRefusal,
	FlagCitationConsistency,
	FlagDomainTerms,
	FlagRouteSpecificRewrite,
	FlagModelAssistedRewrite,
}

// rollbackOrder 是高级策略的安全回滚顺序。
// 高风险、靠前置链路的能力先回滚，避免下游继续消费不稳定策略产生的数据。
var rollbackOrder = []string{
	FlagModelAssistedRewrite,
	FlagRouteSpecificRewrite,
	FlagDomainTerms,
	FlagEvidenceRefusal,
	FlagCitationConsistency,
	FlagStrategicTopK,
	FlagParentChildRetrieval,
}
```

文件：`backend/internal/contexts/governance/infrastructure/strategy_flag_store.go`。它调用 `domain/flag_state.go` 的受管开关与状态规则；Handler 则通过 `application/strategy_service.go` 和适配器进入这里。

```go
// UpdateFlag 是策略中心更新高级检索开关的入口。
// 它不是简单改 bool，而是校验状态、记录操作、保存版本，并触发检索管理器重配置。
func UpdateFlag(ctx context.Context, cfg *config.Config, flagKey string, enabled bool, status string, rolloutPercentage int, reason string, operatorID uint) (strategyFlagState, error) {
	if !govdomain.IsManagedFeatureFlag(flagKey) {
		return strategyFlagState{}, fmt.Errorf("unsupported flag_key: %s", flagKey)
	}
	if strings.TrimSpace(reason) == "" {
		return strategyFlagState{}, fmt.Errorf("reason is required")
	}
	if rolloutPercentage < 0 || rolloutPercentage > 100 {
		return strategyFlagState{}, fmt.Errorf("rollout_percentage must be between 0 and 100")
	}
	if !govdomain.IsStrategyStatus(status) {
		return strategyFlagState{}, fmt.Errorf("unsupported status: %s", status)
	}

	// 高风险策略不能从关闭直接全量启用。
	// 这保护模型辅助改写等能力先经过 shadow/canary，再进入 enabled。
	current := flagStates[flagKey]
	fromStatus := current.Status
	fromRollout := current.RolloutPercentage
	if isHighRiskFlag(flagKey) && !current.Enabled && enabled && status != govdomain.FlagStatusShadow && status != govdomain.FlagStatusCanary {
		return strategyFlagState{}, fmt.Errorf("high-risk flag %s must be enabled through shadow or canary first", flagKey)
	}

	snapshot := *cfg
	if !cfg.RAG.FeatureFlags.SetPhase3StrategyFlag(flagKey, enabled) {
		return strategyFlagState{}, fmt.Errorf("failed to apply flag_key: %s", flagKey)
	}
	applyRolloutSideEffects(cfg, flagKey, status, rolloutPercentage)
	if err := reconfigureManager(ctx, cfg); err != nil {
		*cfg = snapshot
		return strategyFlagState{}, err
	}

	current.Enabled = enabled
	current.Status = status
	current.RolloutPercentage = rolloutPercentage
	current.UpdatedAt = time.Now().UTC()
	flagStates[flagKey] = current
	recordOperationLocked("update_flag", flagKey, fromStatus, status, fromRollout, rolloutPercentage, reason, operatorID)
	appendVersionLocked(current, operatorID)
	return current, nil
}
```

## 6. 专业字段和设计细节拆解

| 概念 | 中文解释 | 项目映射 |
|---|---|---|
| `query_type` | 问题类型 | 检索选项、语义缓存 scope |
| `strategy_version` | 策略版本 | 检索选项、缓存、日志 |
| `Feature Flag` | 功能开关 | `domain.ManagedFeatureFlags()` |
| `shadow` | 影子模式，只观察不直接影响 | 高风险策略上线前 |
| `canary` | 小流量灰度 | 策略中心状态 |
| `rollback_order` | 回滚顺序 | `domain.RollbackOrder()` |
| Query Decomposition | 复杂问题拆分 | `TASK-010` 设计资料 |

Adaptive RAG 和 Semantic Cache 有强关系：如果同一个 query 在不同策略下可能返回不同结果，缓存 scope 就必须包含 `strategy_version` 和 `query_type`。

## 7. 当时 AI 为什么可能会这样设计

项目没有直接把“智能路由 + 查询分解 + 多步检索”一次性塞进主链路，而是先冻结 Phase3 feature flag、状态和回滚合同。这是很稳的企业做法：先保证策略能被灰度和撤回，再逐步接入高级算法。

把模型辅助改写标成 high risk，并要求 shadow/canary，是因为它最容易改变用户意图；把 Parent-Child、StrategicTopK 标成 medium，是因为它们主要改变证据上下文和数量。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

```text
请阅读 `backend/internal/contexts/governance/domain/flag_state.go`、`backend/internal/contexts/governance/application/strategy_service.go`、`backend/internal/contexts/governance/infrastructure/strategy_flag_adapter.go`，
`docs/docs_teach/TASK-010-query-decomposition.md` 和 `TASK-011-adaptive-rag.md`。
我要把 Query Decomposition 作为一个新的高级检索策略接入。
请先输出：
1. 需要新增哪个 feature flag 和 strategy_version；
2. query_type 如何识别复杂问题；
3. 子查询结果如何复用 Fusion/Dedupe/Rerank；
4. Semantic Cache scope 是否需要扩展；
5. shadow/canary/rollback 和评测方案。
```

## 9. 如何检查 AI 写得对不对

| 检查项 | 为什么重要 |
|---|---|
| 是否新增受管 feature flag | Admin 和回滚才能管理 |
| 是否有 strategy version | 缓存、评测和日志依赖 |
| 是否先 shadow/canary | 高级策略风险高 |
| 是否复用现有 Fusion/Dedupe/Rerank | 避免重复造一套质量链路 |
| 子查询是否保留原 query 关系 | 回答聚合需要解释 |
| 是否考虑缓存 scope | 防止不同策略结果复用 |

## 10. 常见问题和排障方法

现象：策略开关开启后没有效果。  
检查 flag 是否在 `ManagedFeatureFlags`，状态是否为 `enabled` 或灰度命中，配置是否热更新成功。

现象：缓存命中了旧策略结果。  
检查 `strategy_version` 是否进入 Semantic Cache scope。

现象：查询分解后结果重复或冲突。  
子查询结果必须重新进入 Dedupe、Rerank 和 Evidence Gate，而不是简单拼接。

## 11. 本节总结和练习

三个要点：

1. Adaptive RAG 的核心是策略路由、版本和可回滚。
2. Query Decomposition 适合复杂多跳问题，但必须复用现有质量治理链路。
3. 高级策略上线前先治理 feature flag 和评测合同。

练习：

1. 阅读 `contract.go`，列出 Phase3 受管开关和回滚顺序。
2. 阅读 `state.go`，解释为什么高风险开关不能直接 enabled。
3. 让 AI 设计 Query Decomposition 接入方案，再用本节检查表审查。
