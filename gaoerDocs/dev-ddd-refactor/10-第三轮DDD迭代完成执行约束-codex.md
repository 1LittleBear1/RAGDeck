# DDD 第三轮迭代完成执行约束（Codex）

> 状态：第三轮执行护栏
> 适用分支：`dev`
> 配套计划：`10-第三轮DDD迭代完成计划评审修订补充-codex.md`、`10-第三轮DDD迭代完成测试清单-codex.md`、`10-第三轮多Agent并发与回滚步骤-codex.md`
> 执行方：AI Agent（必须在每次代码改动前阅读本文件，违反任一约束即终止并汇报）

## 1. 执行目标

本文件约束第三轮 DDD 重构的执行边界。第三轮的目标是彻底完成 DDD 迭代：删除旧包可删除部分，收口必须保留部分，形成 domain purity 硬约束。不是扩大功能范围、改变契约或引入新依赖。

## 2. 必须遵守

1. 必须基于 `dev` 分支或从最新 `dev` 创建的独立 worktree 分支执行。
2. 执行前必须阅读第三轮评审修订补充计划、测试清单、执行约束、多 Agent 与回滚步骤。
3. 执行前必须阅读评审修订补充 §4 的事实性纠正，不得按原主计划错误描述返工。
4. 每个波次必须先记录基线（旧包直引扫描 + smoke baseline），再修改代码。
5. 每个波次必须明确本次允许修改的文件与函数范围。
6. 每个波次合并前必须完成本波测试清单。
7. 每个波次合并后必须运行全量后端测试，或记录无法执行原因。
8. 所有 HTTP API 请求参数、响应结构、状态码语义必须保持兼容。
9. 数据库表结构、migration、线上数据格式不得修改。
10. domain 层（`contexts/*/domain`）不得依赖 GORM、Hertz、Milvus SDK、Redis SDK、全局 config、HTTP 请求对象、`internal/rag`、`internal/milvus`。
11. HTTP 路由常量不得放入 domain 层，只能放入 `interfaces` 层或 `api/ragrouter`。
12. application 层负责用例编排，不得直接绑定 Hertz handler。
13. infrastructure 层负责旧包 adapter、数据库、Milvus、Redis、parser、外部服务对接。
14. 旧包删除前，引用方必须全部切换完成；删除与切换不得在同一提交。
15. 不得删除既有测试，不得通过跳过测试让验证通过。
16. 不得用 `go build` 替代 `go test`。
17. 每个波次合并后创建轻量 tag（`r3-wave1-done` ... `r3-wave5c-done` 等）。
18. 补偿队列迁移必须选路径 A（infrastructure 实例化），不得保留包级全局状态。
19. 检索共享类型必须定义在 `contexts/retrieval/application`，不得新建跨上下文 shared 包。

## 3. 禁止事项

1. 禁止修改 HTTP API 契约。
2. 禁止修改数据库结构或 migration。
3. 禁止引入新的外部服务依赖或第三方库。
4. 禁止在同一提交中同时切换新路径并删除旧路径。
5. 禁止大规模机械拆分 `handler.go` 后再夹带业务改动。
6. 禁止所有波次同时并发；必须按依赖关系受控并行。
7. 禁止 Wave 5a、5b、7 同时修改 `handler.go`（三段不重叠，必须串行）。
8. 禁止 Wave 4 与其他波次同时修改 `handler_strategy_insights.go`。
9. 禁止 Wave 3a 与 phase3 删除（Wave 3b）在同一提交。
10. 禁止把 HTTP 路由常量（`RetrievalDebugRoute` 等）放入 `contexts/governance/domain`。
11. 禁止改变 phase wire value（`phase1`、`phase2`、`phase2_baseline`、`enabled`、`disabled`、`shadow`、`canary`、`rolling_back`、`error`）。
12. 禁止删除 tenant legacy fallback、dev admin bypass、legacy app id 兼容语义。
13. 禁止删除 `internal/ragqueue`（真实 MQ infrastructure）。
14. 禁止删除 `internal/milvus/retrieval`（真实检索引擎实现，被 adapter 包装）。
15. 禁止按第二轮验收报告的 domain purity 错误基线返工（实际 domain 已纯净，P2 为注释误报，见评审修订补充 §4.4）。
16. 禁止补偿队列常量与可变状态在同一 PR 迁移（Wave 2a 与 2b 必须分开）。
17. 禁止 semantic cache 四文件（l2/l3/l5/l6）拆到不同波次，必须 Wave 5c 同波次改。
18. 禁止测试文件（`*_test.go`）直调旧包未同步迁移。

## 4. Wave 1 约束

允许范围：

1. 删除 `internal/service/kb/eval_execution.go`。
2. 删除 `internal/milvus/evaluation` 包。
3. 处置 `internal/model/kb_eval_case.go`、`kb_eval_run.go` 归属。

禁止范围：

1. 不改 eval API 契约。
2. 不改 evaluation 报告 JSON / Markdown 格式。
3. 不删除旧 evaluation 测试（迁移到 `contexts/evaluation` 后保留）。
4. 两个 model 文件不得"既不迁移也不说明"，必须明确归属。

## 5. Wave 2a 约束

允许范围：

1. `contexts/governance/domain`（action/metric/flag 常量、`CompensationTask`/`TraceContext` 类型）。
2. `contexts/governance/interfaces`（API prefix 常量）。
3. 7 个 handler 文件的引用切换：`handler.go`、`handler_alerts.go`、`handler_audit.go`、`handler_experiment.go`、`handler_index_lifecycle.go`、`handler_strategy.go`、`handler_vector_contract.go`。
4. 对应测试文件。

禁止范围：

1. 不修改 API 契约。
2. 不改 action wire value。
3. API prefix 常量不得放入 domain。
4. 补偿队列可变状态不在本波次处理（属 Wave 2b）。

## 6. Wave 2b 约束

允许范围：

1. `contexts/governance/infrastructure`（补偿队列 struct 实例化）。
2. `contexts/governance/application` 或 adapter（`Enqueue`/`Snapshot`/`Reset` 暴露）。
3. `handler.go` 中 `EnqueueCompensation` 调用点切换。
4. 并发测试迁移。

禁止范围：

1. 不保留包级全局状态（必须路径 A 实例化）。
2. 不与 Wave 2a 同一 PR。
3. 不改变补偿任务的 ID 生成规则与 256 上限语义。

## 7. Wave 3a 约束

允许范围：

1. `internal/config/config.go` 与 `config_rag_test.go`（58 处 phase3 引用切换）。
2. `api/ragrouter/register.go`。
3. `handler_strategy_insights.go`、`handler_strategy_test.go`、`handler_strategy_insights_test.go`（phase3 常量引用切换）。
4. `internal/rag/phase3admin/state.go`（内部对 phase3 的依赖）。

禁止范围：

1. 不删除 `internal/rag/phase3` 包（属 Wave 3b）。
2. 不改 phase wire value。
3. config.go 独占修改，不与 phase3 删除同提交。
4. 不得边改边设计，必须先产出 58 处引用的逐处映射表。

## 8. Wave 3b 约束

允许范围：

1. phase3 HTTP 路由常量迁移到 `api/ragrouter` 或 `contexts/governance/interfaces`。
2. 删除 `internal/rag/phase3` 包。

禁止范围：

1. 路由常量不得放入 domain。
2. 删除前必须确认无任何引用（`rg "rag/phase3" backend` 仅 phase3 自身）。
3. 不与 Wave 3a 同提交。

## 9. Wave 4 约束

允许范围：

1. `handler_strategy_insights.go`（两处 `phase3admin.GetVersion` 直调切换）。
2. `handler_strategy_test.go`、`handler_strategy_insights_test.go`（phase3admin 类型引用切换）。
3. 删除 `internal/rag/phase3admin`（确认仅 adapter 引用后）。

禁止范围：

1. 不新增 `StrategyGovernanceService.GetVersion`（已存在于 `strategy_service.go:42`）。
2. 不与其他波次并行修改 `handler_strategy_insights.go`。
3. 不改变 GetVersion 返回值语义。

## 10. Wave 5a 约束

允许范围：

1. `contexts/retrieval/application`（experiment application 端口 + adapter）。
2. `handler.go` 中 `experiment.Decide` 调用点（924 行附近）与 `experiment.Group*` 常量引用（1182-1184 行）。
3. `knowledge_base_binding.go`。
4. `handler_experiment_test.go`。

禁止范围：

1. 不改 retrieve response shape。
2. 不改 experiment API 契约。
3. 不删除 `internal/rag/experiment`（属 Wave 5 收尾）。
4. semantic_cache_l2/l3 的 experiment 依赖不在本波次（属 Wave 5c）。

## 11. Wave 5b 约束

允许范围：

1. `contexts/governance/application`（release_service.go 扩展，包装 `release.Decide` + handler 编排）。
2. `handler.go` 中 release 相关：907 行 `release.Decide`、191 行 `release.RuntimeOverride`、3702-3850 行 release handler 编排。
3. 对应测试。

禁止范围：

1. 不改 GetReleaseStatus / RollbackRelease / ActivateRelease 三接口契约。
2. 不改 release stage / strategy wire value。
3. 不删除 `internal/rag/release`（属 Wave 5 收尾）。
4. semantic_cache_l2/l5/l6 的 release 依赖不在本波次（属 Wave 5c）。
5. 不与 Wave 5a 同提交改 `handler.go`（5a 改 924 行附近，5b 改 907/3700-3850 行，但必须串行合并）。

## 12. Wave 5c 约束

允许范围：

1. `contexts/retrieval/application`（semantic cache 端口定义）。
2. `semantic_cache_l2.go`、`semantic_cache_l3.go`、`semantic_cache_l5.go`、`semantic_cache_l6.go`。
3. 对应 4 个测试文件。

禁止范围：

1. 不重写 semantic cache 策略，只做端口抽象。
2. 不拆到不同波次，四文件必须同波次改。
3. 不改变缓存命中 / 未命中 / 回填行为。
4. 按 l2 → l3 → l5 → l6 顺序逐文件切换，每文件单独验证。

## 13. Wave 5 收尾约束

允许范围：

1. 删除 `internal/rag/experiment`。
2. 删除 `internal/rag/release`。

禁止范围：

1. 删除前必须确认两包仅被对应 adapter 引用。
2. 不与切换同提交。
3. 不删除仍被 adapter 引用的包。

## 14. Wave 6 约束

允许范围：

1. `contexts/retrieval/application`（`SearchMetrics`/`SearchResult`/`DebugTrace` 类型定义）。
2. handler 对 `internal/milvus/retrieval` 类型引用的切换。
3. adapter 类型转换。

禁止范围：

1. 不新建跨上下文 shared 包。
2. 不删除 `internal/milvus/retrieval`（真实引擎实现）。
3. 跨上下文需要这些类型时用 ACL，不共享。

## 15. Wave 7 约束

允许范围：

1. `handler.go` 中 Retrieve 剩余编排逻辑（annotation、evidence gate、debug trace 组装）。
2. `contexts/retrieval/application`（承接编排）。

禁止范围：

1. semantic cache 已在 Wave 5c 处理，本波次不再涉及。
2. 不改 retrieve response shape。
3. 不与 Wave 5b 同提交（必须基于 Wave 5c 合并后的 dev 开分支）。

## 16. Wave 8a 约束

允许范围：

1. `cmd/rag-mcp-server/stdio_integration_test.go` 门控评估。

禁止范围：

1. 不作为主链路阻塞项。
2. 不删除该测试。

## 17. Wave 8 约束

允许范围：

1. 执行全量验证。
2. 输出第三轮验收报告。

禁止范围：

1. 不在终验阶段做业务代码改动。
2. 不按错误 domain purity 基线返工（按评审修订补充 §4.4 修正后的基线）。

## 18. 每波交付要求

每个波次提交或汇报时必须说明：

1. 修改文件清单。
2. 修改函数范围。
3. 新路径和旧路径的关系。
4. 旧包引用切换情况（切换前后 import 数对比）。
5. 回滚方式。
6. 已执行测试命令及结果。
7. Docker smoke 结果（涉及 API 行为时）。
8. 未执行项目和原因。
9. 是否出现 P0/P1/P2/P3 问题。
10. tag 名称。
