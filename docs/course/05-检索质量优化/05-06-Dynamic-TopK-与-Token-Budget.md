# 05-06 Dynamic TopK 与 Token Budget

> **DDD 重构导航**：线上规则实现仍在 `backend/internal/milvus/retrieval/topk_policy.go` 并由混合检索链触发；DDD 策略契约在 `backend/internal/contexts/retrieval/domain/policies.go`，适配器在 `infrastructure/policy_adapters.go`。HTTP 主链仍走 `RetrieveExecutor`，不是 `RetrieveCoreService`。

```mermaid
flowchart LR
  A["请求 TopK"] --> B["混合检索候选"] --> C["动态 TopK"] --> D["Token Budget"] --> E["最终证据"]
```

这一节讲 TopK 和上下文预算。TopK 不是越大越好：太小会漏证据，太大会增加延迟、token 成本和幻觉风险。本项目用规则版 Dynamic TopK、策略版 Strategic TopK、Token Budget Guard 和 Score Cliff Guard 共同控制返回证据数量。

## 1. 学完这一节你应该能看懂什么

| 能力 | 对应项目文件 |
|---|---|
| 看懂检索选项里的 TopK 字段 | `backend/internal/milvus/retrieval/options.go` |
| 看懂规则版 Dynamic TopK | `backend/internal/milvus/retrieval/topk_policy.go` |
| 看懂策略版 Strategic TopK | `backend/internal/milvus/retrieval/topk_policy.go` |
| 看懂 token budget 如何截断证据 | `backend/internal/milvus/retrieval/topk_policy.go` |
| 看懂分数悬崖如何减少噪声 | `backend/internal/milvus/retrieval/topk_policy.go` |
| 对照已有教程 | `backend/docs/rag/kb-l3-strategic-dynamic-topk-token-budget-implementation-tutorial.md`、`backend/docs/rag/kb-l4-dynamic-topk-token-guard-implementation-tutorial.md` |

## 2. 先用业务场景讲清楚它为什么存在

用户问：“什么是 CAS？”这是短而精确的问题，返回 3 条强证据通常足够。

用户问：“对比 Redis、Kafka、RocketMQ 在削峰、顺序性和可靠性上的差异。”这是宽问题，需要更多上下文，TopK 太小会漏维度。

所以平台需要根据 query 类型、候选分布和 token 预算动态决定最终返回几条，而不是固定 `top_k=10`。

## 3. 先补齐必须懂的基础概念

TopK 是返回条数。项目里要区分两个值：

1. `CandidateTopK`：每一路先召回多少候选。
2. `FinalTopK`：最终交给回答或 API 的证据条数。

Token Budget 是上下文预算。每条证据都会占用 LLM 上下文，如果证据太多，成本会上升，还可能挤掉真正相关的内容。

Score Cliff（分数悬崖）是指第一条明显高于后面，说明后面可能是噪声。短精确问题遇到分数悬崖时，可以只保留强证据。

## 4. 本项目真实功能链路总览

### 4.1 TopK 决策架构图

```mermaid
flowchart TD
  A["query + requested_top_k"] --> B["DecideDynamicTopK"]
  B --> C{"StrategicEnabled"}
  C -->|否| D["规则版 FinalTopK"]
  C -->|是| E["分析分数分布/父块多样性/证据密度"]
  E --> F["Strategic TopK"]
  F --> G["ApplyTokenBudgetGuard"]
  G --> H["ApplyScoreCliffGuard"]
```

### 4.2 Token Budget 截断流程

```mermaid
flowchart TD
  A["Rerank 后候选"] --> B["先按 FinalTopK 截断"]
  B --> C{"是否有 token budget"}
  C -->|无| D["返回截断结果"]
  C -->|有| E["估算每条证据 token"]
  E --> F{"加入后是否超预算"}
  F -->|否| G["保留证据"]
  F -->|是| H["停止并记录 token_budget"]
  G --> I["更新剩余预算"]
```

## 5. 本项目核心代码精读

文件：`backend/internal/milvus/retrieval/topk_policy.go`

```go
// DecideDynamicTopK 是检索前的规则版 TopK 决策。
// 它只看 query 形态和请求参数，不依赖候选分布；
// 后面的 StrategicTopK 会在有候选后进一步修正。
func DecideDynamicTopK(query string, candidateTopK int, requestedTopK int, cfg DynamicTopKConfig) TopKDecision {
	minTopK, maxTopK := resolveTopKBounds(cfg.MinTopK, cfg.MaxTopK, candidateTopK)

	finalTopK := requestedTopK
	if finalTopK <= 0 {
		finalTopK = maxTopK
	}
	if !cfg.Enabled {
		finalTopK = clampInt(finalTopK, minTopK, maxTopK)
		return TopKDecision{
			CandidateTopK:  candidateTopK,
			RequestedTopK:  requestedTopK,
			FinalTopK:      finalTopK,
			TokenBudget:    cfg.TokenBudget,
			PolicyVersion:  TopKPolicyVersionRule,
			DecisionReason: "dynamic_topk_disabled",
		}
	}

	queryTrimmed := strings.TrimSpace(query)
	switch {
	case isBroadQuery(queryTrimmed):
		finalTopK = maxTopK
	case isShortPreciseQuery(queryTrimmed):
		finalTopK = minTopK
	default:
		finalTopK = minTopK + (maxTopK-minTopK)/2
	}

	return TopKDecision{
		CandidateTopK: candidateTopK,
		RequestedTopK: requestedTopK,
		FinalTopK:     clampInt(finalTopK, minTopK, maxTopK),
		TokenBudget:   cfg.TokenBudget,
		PolicyVersion: TopKPolicyVersionRule,
	}
}
```

这段逻辑的重点是“先保守决策”。它不会根据模型猜测无限扩 TopK，而是在上下限内调整。后续 `ApplyTokenBudgetGuard` 还会再次保护上下文长度。

## 6. 专业字段和设计细节拆解

| 字段 | 含义 | 作用 |
|---|---|---|
| `MinTopK` | 最少保留几条 | 防止证据太少 |
| `MaxTopK` | 最多保留几条 | 防止上下文爆炸 |
| `TokenBudget` | 证据上下文预算 | 控制成本和长度 |
| `MinAnswerChunks` | 即使超预算也尽量保留的最少证据 | 防止完全没证据 |
| `PolicyVersion` | 策略版本 | 支持灰度和回滚 |
| `TruncateReason` | 截断原因 | 排障为什么结果变少 |
| `EvidenceDensity` | 强证据密度 | Strategic TopK 判断扩缩 |

`requested_top_k` 是用户或调用方请求，不应无条件覆盖策略。项目里会把它作为 cap 处理，避免调用方要求过大导致成本不可控。

## 7. 当时 AI 为什么可能会这样设计

规则版先上线，是为了简单、可解释、可测试。策略版再读取分数分布、父块多样性和证据密度，是为了把“结果质量信号”纳入决策。

Token Budget Guard 放在重排后，是因为此时顺序更可信，截断才更安全。Score Cliff 只对短精确问题更激进，是为了避免宽问题被过早截断。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

```text
请阅读 `backend/internal/milvus/retrieval/topk_policy.go` 和 `topk_policy_test.go`。
我要调整 Dynamic TopK 策略以支持更长的综合问题。
请先输出：
1. 现有规则如何判断 broad、medium、short precise；
2. `CandidateTopK` 和 `FinalTopK` 的边界；
3. token budget 如何影响最终条数；
4. 哪些指标要写入日志；
5. 应新增哪些回归测试。
```

## 9. 如何检查 AI 写得对不对

| 检查项 | 为什么重要 |
|---|---|
| 是否区分 CandidateTopK 和 FinalTopK | 防止召回和返回混淆 |
| 是否保留上下限 | 防止成本失控 |
| 是否记录 `TruncateReason` | 结果变少要能解释 |
| 是否保留 `MinAnswerChunks` | 防止预算过低导致无证据 |
| 是否只在适合场景启用 Score Cliff | 防止宽问题漏证据 |
| 是否补充策略测试 | TopK 调整很容易产生回归 |

## 10. 常见问题和排障方法

现象：结果条数少于请求 TopK。  
看 `TruncateReason`，可能是 `final_topk`、`token_budget` 或 `score_cliff`。

现象：复杂问题回答缺维度。  
检查是否被 `requested_cap` 或 `MinTopK/MaxTopK` 限制。

现象：短问题返回太多噪声。  
检查 `isShortPreciseQuery` 和 Score Cliff 是否生效。

## 11. 本节总结和练习

三个要点：

1. TopK 控制质量、延迟和成本之间的平衡。
2. CandidateTopK 是候选池，FinalTopK 是最终证据数。
3. Token Budget 和 Score Cliff 是上线保护，不只是排序后处理。

练习：

1. 阅读 `topk_policy.go`，列出所有 `TruncateReason*`。
2. 阅读 `topk_policy_test.go`，找出分数悬崖和预算截断测试。
3. 让 AI 调整宽问题 TopK 策略，再用本节检查表审查。
