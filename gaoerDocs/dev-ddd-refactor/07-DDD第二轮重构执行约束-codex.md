# DDD 第二轮重构执行约束（Codex）

> 状态：第二轮执行护栏  
> 适用分支：`dev`  
> 配套计划：`07-DDD第二轮重构实施计划-codex.md`、`07-DDD第二轮重构实施计划评审修订补充-codex.md`

## 1. 执行目标

本文件约束第二轮 DDD 重构的执行边界。第二轮的目标是让第一轮建立的 contexts 承接真实主链路，而不是扩大功能范围、改变契约或删除仍在使用的旧包。

## 2. 必须遵守

1. 必须基于 `dev` 分支或从最新 `dev` 创建的独立 worktree 分支执行。
2. 执行前必须阅读第二轮计划、评审修订补充、测试清单、多 Agent 与回滚步骤。
3. 每个波次必须先记录基线，再修改代码。
4. 每个波次必须明确本次允许修改的函数范围。
5. 每个波次合并前必须完成本波测试清单。
6. 每个波次合并后必须运行全量后端测试，或记录无法执行原因。
7. 所有 HTTP API 请求参数、响应结构、状态码语义必须保持兼容。
8. 数据库表结构、migration、线上数据格式不得修改。
9. domain 层不得依赖 GORM、Hertz、Milvus SDK、Redis SDK、全局 config、HTTP 请求对象。
10. application 层负责用例编排，不得直接绑定 Hertz handler。
11. infrastructure 层负责旧包 adapter、数据库、Milvus、Redis、parser、外部服务对接。
12. 旧包暂时保留，作为回滚路径和 infrastructure adapter 来源。
13. 不得删除既有测试，不得通过跳过测试让验证通过。
14. 不得用 `go build` 替代 `go test`。
15. `backend/config.yaml` 和 `.env` 差异必须在 Wave 0 记录清楚。

## 3. 禁止事项

1. 禁止修改 HTTP API 契约。
2. 禁止修改数据库结构或 migration。
3. 禁止引入新的外部服务依赖。
4. 禁止在同一提交中同时切换新路径并删除旧路径。
5. 禁止大规模机械拆分 `handler.go` 后再夹带业务改动。
6. 禁止所有上下文同时并发。
7. 禁止 Wave 1 和 Wave 4 同时修改 `handler.go`。
8. 禁止 Wave 2 和 Wave 3b 同时修改 `handler_strategy_insights.go`。
9. 禁止把 retrieve 实现、索引构建、报表生成塞入 Governance。
10. 禁止改变 phase wire value，例如 `phase1`、`phase2`、`phase2_baseline`。
11. 禁止删除 tenant legacy fallback、dev admin bypass、legacy app id 兼容语义。
12. 禁止把 `internal/milvus/retrieval`、`internal/milvus/evaluation` 直接删掉。

## 4. Wave 0 约束

1. 必须先处理 `backend/config.yaml` 未提交改动归属。
2. 必须确认 `.env` 不提交真实密钥。
3. 必须记录 Wave 0 smoke baseline 输出。
4. Wave 0 不做业务代码重构。

## 5. Wave 1 Retrieval 约束

允许范围：

1. `handler.go` 中 Retrieve 相关函数。
2. `retrieval_debug_trace_v2.go`。
3. `handler_refusal.go`。
4. `contexts/retrieval/*`。
5. 必要的 `internal/milvus/retrieval` adapter。

禁止范围：

1. 不改 KB CRUD、Document job、Evaluation、Governance unrelated handler。
2. 不重写 semantic cache 策略。
3. 不改 `/api/kb/retrieve` 和 `/api/admin/kb/retrieve` response shape。
4. 不删除旧 retriever。

## 6. Wave 2 Evaluation 约束

允许范围：

1. `contexts/evaluation/*`。
2. `internal/model/kb_eval_case.go`、`kb_eval_run.go` 的评估值对象依赖清理。
3. `internal/service/kb/eval_execution.go` 的兼容 wrapper 退化。
4. `handler_eval_*.go`。
5. `handler_strategy_insights.go` 中 eval report 读取相关部分。

禁止范围：

1. 不修改 eval API 契约。
2. 不修改状态 wire value。
3. 不改变报告 JSON / Markdown 格式。
4. 不删除旧 evaluation 测试。

## 7. Wave 3 Governance 约束

Wave 3 必须拆为 3a 和 3b。

Wave 3a 只处理：

1. strategy flags。
2. governance gate。
3. phase4 acceptance。

Wave 3b 只处理：

1. experiment。
2. reports contract。
3. audit。
4. vector contract。
5. strategy insights 中 governance 相关部分。

禁止范围：

1. 不修改 phase wire value。
2. 不改变 gates/flags/release response shape。
3. 不删除 phase4 acceptance 路由。
4. 不暗示内存态解决多实例持久化。

## 8. Wave 4 KB / Document 约束

允许范围：

1. KB CRUD。
2. document list。
3. job list / get / retry / cancel。
4. delete document。
5. `contexts/kb/*`、`contexts/document/*`。
6. `ragqueue` adapter。

禁止范围：

1. 不改上传、文档、任务 API 契约。
2. 不删除 tenant legacy fallback。
3. 不把 ragqueue 实现移入 domain。
4. 不与 Wave 1 同时改 `handler.go`。

## 9. Wave 5 约束

Wave 5 只产出清单，不执行删除。

必须输出：

1. 可删除候选。
2. 仍是真实 infrastructure 的包。
3. 只剩 wrapper 的包。
4. 仍被 handler/model/config/test 引用的包。
5. 删除前置条件。
6. 第三轮建议顺序。

## 10. 每波交付要求

每个波次提交或汇报时必须说明：

1. 修改文件。
2. 修改函数范围。
3. 新路径和旧路径的关系。
4. 回滚方式。
5. 已执行测试命令。
6. Docker smoke 结果。
7. 未执行项目和原因。
8. 是否出现 P0/P1/P2/P3 问题。

