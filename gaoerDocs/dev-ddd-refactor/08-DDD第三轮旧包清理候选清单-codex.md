# DDD 第三轮旧包清理候选清单（Codex）

> 状态：Wave 5 产出  
> 基准：第二轮 DDD 重构完成后的 `dev` 分支  
> 用途：为第三轮旧包删除、依赖方向硬约束和模块收口提供依据

## 1. 总结

- 可删除候选：`internal/service/kb`（休眠代码）、`internal/milvus/evaluation`（仅休眠代码引用）
- 需保留 infrastructure：`internal/milvus/retrieval`、`internal/rag/experiment`、`internal/rag/release`、`internal/ragqueue`
- 需先补 adapter：`internal/rag/phase3`、`internal/rag/phase3admin`、`internal/rag/governance`
- 不建议第三轮处理：`internal/ragqueue`（仍是真实 MQ infrastructure）

## 2. 包级清单

| 包/文件 | 当前职责 | 当前引用方 | 第二轮后状态 | 第三轮动作 | 删除前置条件 | 风险等级 |
| --- | --- | --- | --- | --- | --- | --- |
| `internal/milvus/evaluation` | 评估类型定义 + Runner + 指标 + 门 + IO | `internal/service/kb/eval_execution.go`（休眠） | 仅休眠代码引用 | 删除休眠代码后删除包 | 1. 确认 eval_execution.go 无调用方 2. 确认 contexts/evaluation/domain 类型完整 | 低 |
| `internal/milvus/retrieval` | 检索引擎实现（HybridRetriever, RetrieverService, SearchMetrics, EvidenceGate 等） | handler.go(5), handler_refusal.go, retrieval_debug_trace_v2.go, semantic_cache_l*.go, retrieve_executor.go, infrastructure adapters(4), evaluation searcher_adapter, governance gate_data_collector | 仍是真实 infrastructure，被 adapters 包装 | 提取共享类型到独立包，减少 handler 直接引用 | 1. 提取 SearchMetrics/SearchResult/DebugTrace 类型 2. 将 handler 对类型的引用改为通过 application/interfaces | 高 |
| `internal/service/kb` | 旧评估执行器（休眠代码） | 无外部调用方 | 只剩休眠代码 | 直接删除 | 确认无调用方（已验证） | 低 |
| `internal/rag/phase3` | 策略常量 + wire value + IsManagedFeatureFlag | handler_strategy_insights.go, ragrouter/register.go, phase3admin, 测试 | 部分兼容常量 | 将常量迁移到 governance domain 后删除 | 1. 确认 domain/flag_state.go 常量完整 2. 迁移 ragrouter 路由常量 | 中 |
| `internal/rag/phase3admin` | 策略标志进程内状态机 | StrategyFlagAdapter, handler_strategy_insights.go(GetVersion), 测试 | 仍是真实 infrastructure | 补齐 StrategyGovernanceService.GetVersion 后删除直接引用 | 1. 补齐 application GetVersion 2. 迁移 handler_strategy_insights | 中 |
| `internal/rag/experiment` | 实验配置状态机 + Decide + BuildSummary | ExperimentAdapter, handler.go(Decide), semantic_cache_l*.go, knowledge_base_binding.go, handler_strategy_insights.go | 仍是真实 infrastructure | 将 experiment.Decide 包装到 retrieval application | 1. 在 retrieve executor 中包装 Decide 2. 将 semantic cache 依赖收口 | 高 |
| `internal/rag/release` | 发布策略决策 + runtime override | ReleaseOverrideAdapter, handler.go(Decide/GetReleaseStatus/RollbackRelease/ActivateRelease), semantic_cache_l5.go | 仍是真实 infrastructure | 将 release.Decide 包装到 retrieval/governance application | 1. 在 retrieve executor 中包装 Decide 2. 迁移 release handler 到 governance application | 高 |
| `internal/rag/governance` | 审计 action 常量 + 补偿任务队列 | handler_audit.go(常量), handler_alerts.go, handler.go(EnqueueCompensation) | 部分兼容常量 | 将常量迁移到 governance domain，补偿队列收口 | 1. 迁移 action 常量 2. 补偿队列通过 adapter 调用 | 中 |
| `internal/ragqueue` | MQ 消息队列实现 | ragplatform/mq, contexts/kb/infrastructure/queue_adapter.go | 仍是真实 infrastructure | 保持 | 无需删除 | - |

## 3. 不可删除原因

| 包/文件 | 原因 | 解除条件 |
| --- | --- | --- |
| `internal/milvus/retrieval` | HybridRetriever/RetrieverService 是真实检索引擎实现，被多个 adapter 包装；handler 仍直接使用 SearchMetrics/SearchResult 等类型用于日志、注解、debug trace | 提取共享类型到独立包；将 handler 类型引用改为通过 application/interfaces 层 |
| `internal/rag/experiment` | experiment.Decide 仍被 handler.go Retrieve 链路直接调用用于流量分桶；semantic cache 依赖 experimentDecision | 将 experiment.Decide 包装到 retrieval application 层；semantic cache 通过端口抽象 |
| `internal/rag/release` | release.Decide 仍被 handler.go Retrieve 链路直接调用；release handler（GetReleaseStatus/Rollback/Activate）仍在 handler.go 中 | 将 release.Decide 包装到 retrieval application；release handler 迁移到 governance application |
| `internal/rag/phase3admin` | 进程内状态机仍是 StrategyFlagAdapter 的底层实现；handler_strategy_insights.go 仍直接调用 GetVersion | 补齐 application GetVersion；确认 adapter 覆盖所有操作 |
| `internal/rag/governance` | 审计 action 常量被多个 handler 引用；补偿任务队列被 handler.go 调用 | 迁移常量到 domain；补偿队列通过 adapter 调用 |
| `internal/ragqueue` | 真实 MQ 消息队列实现，被 ragplatform 和 kb infrastructure adapter 使用 | 无需删除，保持作为 infrastructure |

## 4. 建议第三轮顺序

1. **删除休眠代码**：删除 `internal/service/kb/eval_execution.go`，然后删除 `internal/milvus/evaluation` 包。
2. **迁移 phase3 常量**：将 `internal/rag/phase3/contract.go` 中的常量迁移到 `contexts/governance/domain/flag_state.go`，更新所有引用方，然后删除 `phase3` 包。
3. **迁移 governance 常量**：将 `internal/rag/governance/governance.go` 中的 action 常量迁移到 governance domain，更新引用方。
4. **补齐 phase3admin adapter**：在 StrategyGovernanceService 中补齐 GetVersion，迁移 handler_strategy_insights.go 的直接调用。
5. **包装 experiment.Decide**：在 retrieval application 层包装 experiment.Decide，消除 handler.go 对 experiment 包的直接依赖。
6. **包装 release.Decide**：在 retrieval/governance application 层包装 release.Decide，迁移 release handler。
7. **提取检索共享类型**：将 SearchMetrics、SearchResult、DebugTrace 等类型提取到独立包，减少 handler 对 milvus/retrieval 的直接类型依赖。
8. **semantic cache 端口抽象**：将 semantic cache 相关代码通过端口抽象收口到 application 层。
9. **handler.go 最终瘦身**：将 Retrieve 函数剩余的编排逻辑（release/experiment decision、evidence gate、annotation）迁入 application。
10. **删除旧包**：在上述步骤完成后，依次删除 phase3、phase3admin、experiment、release、governance 旧包。

## 5. 第二轮成果总结

| 维度 | 第二轮前 | 第二轮后 |
| --- | --- | --- |
| Retrieval application | RetrieveCoreService 休眠未接线 | RetrieveExecutor 活跃，handler 搜索逻辑通过 adapter 调用 |
| Evaluation 反向依赖 | model 包直接 import milvus/evaluation | model 包使用本地类型，handler 使用 domain 类型 |
| Governance application | 全部休眠，handler 直接调旧包 | 5 个 application 服务激活，7 个 handler 通过 application 编排 |
| KB/Document handler | 部分内联编排 | 7 个函数迁移到 application，actorScope helper 收敛 |
| DDD 进度 | 30%-40% | 60%-70% |
