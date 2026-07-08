# DDD 第二轮重构实施计划评审修订补充（Codex）

> 状态：评审修订补充  
> 主计划：`07-DDD第二轮重构实施计划-codex.md`  
> 评审输入：第二轮重构实施计划评审报告  
> 用途：补齐主计划中缺失的波次并发关系、回滚机制、第一轮后续迭代对齐、冲突控制和第三轮清单模板

## 1. 修订结论

评审结论成立：第二轮主计划方向正确，但执行细节不足。正式执行第二轮时，必须将主计划与以下配套文档一起使用：

```text
gaoerDocs/dev-ddd-refactor/07-DDD第二轮重构实施计划-codex.md
gaoerDocs/dev-ddd-refactor/07-DDD第二轮重构实施计划评审修订补充-codex.md
gaoerDocs/dev-ddd-refactor/07-DDD第二轮重构执行约束-codex.md
gaoerDocs/dev-ddd-refactor/07-DDD第二轮重构测试清单-codex.md
gaoerDocs/dev-ddd-refactor/07-DDD第二轮多Agent并发与回滚步骤-codex.md
```

第二轮不再只是一份计划文档，而是恢复为“计划 + 执行约束 + 测试清单 + 并发/回滚步骤”的执行包。

## 2. 修订后的波次关系

第二轮仍以 Retrieval 为第一主链路，但在 Wave 1 验收后允许受控并行。

| 波次 | 内容 | 并行关系 | 说明 |
| --- | --- | --- | --- |
| Wave 0 | 基线冻结 | 串行 | 必须先处理 `backend/config.yaml` 和 `.env` 差异，确保基线干净。 |
| Wave 1 | Retrieval 主链路纵切 | 串行 | 最高风险波次，必须先完成并合并。 |
| Wave 2 | Evaluation 反向依赖清理 | 可与 Wave 3a 并行 | 必须基于 Wave 1 合并后的 `dev` 创建分支。 |
| Wave 3a | Governance flags + gate + phase4 acceptance | 可与 Wave 2 并行 | 不碰 experiment、reports、audit、vector contract。 |
| Wave 3b | Governance experiment + reports + audit + vector contract | Wave 3a 和 Wave 2 后执行 | 避免 `handler_strategy_insights.go` 与 Evaluation 同时大改。 |
| Wave 4 | KB / Document 收尾瘦身 | 可与 Wave 2 或 Wave 3a 并行 | 仅在函数范围冻结后并行；涉及 `handler.go` 时必须避开 Wave 1。 |
| Wave 5 | 兼容层清理清单 | 串行 | 基于所有波次合并后的最终引用关系整理。 |

如果无法保证函数范围互斥，必须串行执行。

## 3. 第一轮后续迭代项对齐

第二轮不覆盖第一轮所有后续迭代项。以下为显式归属，避免第三轮规划遗漏。

| 后续迭代项 | 第二轮归属 | 说明 |
| --- | --- | --- |
| Retrieval 主链路进入 application | 覆盖 | Wave 1 核心目标。 |
| MCP 直连 retrieval application | 部分覆盖 | 第二轮只保证 MCP retrieve 不回归；直连替换进入第三轮。 |
| 三入口统一替换 | 推迟 | 需要 Retrieval 主链路稳定后处理，建议第三轮专项。 |
| 完整拆分 HybridRetriever | 推迟 | 第二轮只通过 adapter 包住旧实现。 |
| 改变 `/v1/retrieve` 响应字段 | 不纳入 | 第二轮禁止修改 API 契约。 |
| 改变 semantic cache 策略 | 不纳入 | 第二轮只抽象端口和保护回归，不重写策略。 |
| 将 `KBRetrieveLog` 放入 domain | 推迟 | 第二轮保护 audit 结构，第三轮再决定日志模型归属。 |
| Evaluation 旧包降级为兼容层 | 覆盖 | Wave 2 核心目标。 |
| Governance phase3/phase3admin 防腐 | 覆盖 | Wave 3a/3b 核心目标。 |
| KB / Document handler 继续瘦身 | 覆盖 | Wave 4 核心目标。 |

## 4. 高冲突文件控制

第二轮中 `handler.go` 与 `handler_strategy_insights.go` 是最高冲突风险文件。

| 文件 | 涉及波次 | 控制策略 |
| --- | --- | --- |
| `api/handler/kb/handler.go` | Wave 1、Wave 4 | Wave 1 只改 Retrieve 相关函数；Wave 4 必须基于 Wave 1 合并后的 `dev` 开分支，或只改 KB/Document 函数范围。 |
| `api/handler/kb/handler_strategy_insights.go` | Wave 2、Wave 3b | Wave 2 优先处理 eval report 读取；Wave 3b 在 Wave 2 合并后处理 governance insight 部分。 |
| `api/handler/kb/retrieval_debug_trace_v2.go` | Wave 1 | 不与其他波次并行修改。 |
| `api/handler/kb/handler_vector_contract.go` | Wave 3b | 不与 Wave 2 并行修改。 |
| `api/handler/kb/knowledge_base_binding.go` | Wave 4 | 可与 Wave 2/3a 并行，但不得修改 Retrieval 函数。 |

## 5. Wave 1 函数级步骤要求

Retrieval 主链路纵切必须拆为可独立验证的步骤。

| 步骤 | 目标 | 主要函数/文件 | 验证 |
| --- | --- | --- | --- |
| R1 | 冻结 Retrieve 输入输出契约 | `Retrieve`、retrieve request/response DTO | handler retrieve 测试和 smoke baseline。 |
| R2 | 建立 application 输入输出模型 | `contexts/retrieval/application` | application 单元测试。 |
| R3 | 将请求校验、actor、kb scope 组装移入 use case | `handler.go` Retrieve 相关 helper | `go test ./api/handler/kb -run Retrieve`。 |
| R4 | 将 release / experiment decision 编排包入 application | retrieval application + infrastructure adapters | retrieve audit 字段对比。 |
| R5 | 将 retriever 调用通过 infrastructure adapter 收口 | `contexts/retrieval/infrastructure`、`internal/milvus/retrieval` | retrieval 包测试 + smoke retrieve。 |
| R6 | 将 debug trace / audit 组装从 handler 剥离到 assembler | `retrieval_debug_trace_v2.go`、application assembler | debug trace 基线 diff。 |
| R7 | handler 只保留 HTTP 适配和 response mapping | `handler.go` | `go test ./...`、Docker smoke。 |

R1-R3 完成前不得删除旧路径。R4-R7 每一步都必须可回切到旧 handler 编排。

## 6. Wave 3 拆分

Governance 拆为两个子波次，降低一次性修改 8 个 handler 文件的风险。

### 6.1 Wave 3a

范围：

1. strategy flags
2. governance gate
3. phase4 acceptance

重点文件：

```text
backend/api/handler/kb/handler_strategy.go
backend/api/handler/kb/handler_governance_gate.go
backend/api/handler/kb/handler_phase4_acceptance.go
backend/internal/contexts/governance
backend/internal/rag/phase3
backend/internal/rag/phase3admin
```

### 6.2 Wave 3b

范围：

1. experiment
2. reports contract
3. audit
4. vector contract
5. strategy insights 中 governance 相关部分

重点文件：

```text
backend/api/handler/kb/handler_experiment.go
backend/api/handler/kb/handler_reports_contract.go
backend/api/handler/kb/handler_audit.go
backend/api/handler/kb/handler_vector_contract.go
backend/api/handler/kb/handler_strategy_insights.go
backend/internal/contexts/governance
backend/internal/rag/experiment
backend/internal/rag/release
backend/internal/rag/governance
```

Wave 3b 必须在 Wave 2 和 Wave 3a 合并后执行。

## 7. 回滚与灰度原则

第二轮默认不新增 feature flag。默认回滚机制是：

1. 旧包暂时保留。
2. 新 application 路径失败时，handler 可回切旧调用路径。
3. 每个波次使用独立分支，合并提交可整体 revert。
4. 每个波次合并后创建轻量 tag，例如 `r2-wave1-done`。
5. 不允许在同一提交中同时删除旧路径和切换新路径。

如果某波次确实需要运行时灰度，必须优先使用现有配置或 feature flags，不新增外部依赖。

## 8. Docker Smoke 标准

每个 smoke test 必须记录：

| 字段 | 要求 |
| --- | --- |
| Method | GET / POST / PUT / DELETE |
| URL | 完整 endpoint |
| Status | 期望 HTTP status code，通常为 200 |
| Response shape | 必须断言关键字段存在 |
| Baseline diff | 与 Wave 0 输出对比，不允许结构性缺失 |
| 失败归因 | 代码回归 / 环境问题 / 测试数据不足 / 外部依赖 |

不允许只记录“接口能访问”，必须至少记录 status code 和关键字段。

## 9. Wave 5 清单模板

Wave 5 产出的 `08-DDD第三轮旧包清理候选清单-codex.md` 必须使用以下模板。

```markdown
# DDD 第三轮旧包清理候选清单（Codex）

## 1. 总结

- 可删除候选：
- 需保留 infrastructure：
- 需先补 adapter：
- 不建议第三轮处理：

## 2. 包级清单

| 包/文件 | 当前职责 | 当前引用方 | 第二轮后状态 | 第三轮动作 | 删除前置条件 | 风险等级 |
| --- | --- | --- | --- | --- | --- | --- |

## 3. 不可删除原因

| 包/文件 | 原因 | 解除条件 |
| --- | --- | --- |

## 4. 建议第三轮顺序

1. ...
```

第三轮不得仅凭“看起来不用了”删除旧包，必须以引用扫描和测试结果为依据。

