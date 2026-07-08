# DDD 第二轮重构实施计划（Codex）

> 状态：第二轮实施计划  
> 基准分支：`dev`  
> 基准验收：`06-第一轮DDD重构集中验收报告-codex.md`  
> 适用范围：第一轮 DDD 重构验收通过后的主链路纵切、兼容层收敛和 handler 瘦身  
> 计划原则：以真实业务主链路迁入新边界为主，不以机械拆文件或大规模删除旧包为目标

## 1. 背景与结论

第一轮 DDD 重构已经通过集中验收：

1. `go test ./...` 和 `go build ./...` 通过。
2. Docker Compose 核心服务 healthy。
3. KB、Document、Retrieval、Evaluation、Governance 的 API smoke test 通过。
4. `domain/application/infrastructure/interfaces` 的基本目录和边界已经建立。
5. 当前遗留问题主要为 P3 环境类问题，不阻塞第二轮。

第一轮完成后，系统已经从“无清晰上下文边界”进入“DDD 骨架可运行”的状态。但当前仍有几个关键问题：

1. Retrieval 主链路仍主要由 `api/handler/kb/handler.go` 编排。
2. `contexts/retrieval/application` 仍偏向 facade 骨架，没有完整接管 retrieve 用例。
3. Evaluation 仍存在 `internal/model`、`internal/service/kb`、strategy insights 对旧 `internal/milvus/evaluation` 的直接依赖。
4. Governance handler 仍散落调用 `internal/rag/phase3`、`phase3admin`、`experiment`、`governance` 等旧包。
5. 旧包 `internal/milvus/*`、`internal/rag/*` 仍混合承担领域语义、基础设施实现和兼容入口。

第二轮的主要任务，是把第一轮建立的新边界接入真实业务流量，使核心用例从 handler/旧包编排逐步迁入 contexts。

## 2. 第二轮目标

第二轮目标不是继续铺目录，而是解决“DDD 边界存在但主链路未真正迁入”的问题。

### 2.1 总体目标

1. Retrieval 主链路由 `contexts/retrieval/application` 接管主要用例编排。
2. Evaluation 新上下文成为评估语义和评估报告处理的主要来源。
3. Governance 新上下文通过 application 和 infrastructure adapter 收口旧 `phase3/phase3admin/experiment/release` 能力。
4. KB 和 Document handler 继续瘦身，更多用例表达下沉到 application。
5. 旧包从“业务中心”退为 infrastructure adapter、兼容壳或待清理对象。
6. 第二轮结束后形成第三轮旧包删除和模块边界硬约束清单。

### 2.2 进度预期

第一轮完成后，DDD 重构进度约为 30%-40%：

1. 上下文目录已经建立。
2. 部分 domain/application 服务可用。
3. 旧入口兼容，系统可运行。
4. 但主链路仍有大量旧位置编排。

第二轮完成后，DDD 重构进度目标推进到 60%-70%：

1. Retrieval、Evaluation、Governance 三条高价值主链路进入 contexts。
2. handler 不再是主要业务编排中心。
3. 旧包职责被明确标记为 adapter、兼容层、基础设施或待迁移对象。
4. 第三轮可以安全进入旧包删除、命名统一、依赖方向硬约束和模块收口。

## 3. 非目标

第二轮禁止把以下事项纳入范围：

1. 不修改 HTTP API 契约。
2. 不修改数据库表结构、migration 或线上数据格式。
3. 不引入新的外部服务或新基础设施依赖。
4. 不直接删除仍被主链路使用的 `internal/milvus/*`、`internal/rag/*`、`internal/ragqueue/*`。
5. 不为了瘦 handler 做纯机械拆文件。
6. 不把所有上下文同时并发推进。
7. 不重写检索、评估、治理算法本身。
8. 不改变 phase wire value，例如 `phase1`、`phase2`、`phase2_baseline`。
9. 不移除 tenant legacy fallback、dev admin bypass、legacy app id 等兼容语义。
10. 不用 `go build` 替代 `go test`。

## 4. 总体策略

第二轮采用“主链路纵切优先”的策略。

推荐顺序：

1. 第 0 波：二轮基线冻结。
2. 第 1 波：Retrieval 主链路纵切。
3. 第 2 波：Evaluation 反向依赖清理。
4. 第 3 波：Governance 防腐层收敛。
5. 第 4 波：KB / Document 收尾瘦身。
6. 第 5 波：兼容层清理清单和第三轮输入。

选择该顺序的原因：

1. Retrieval 是 RAG 平台最核心的运行链路，收益最高。
2. Evaluation 依赖 Retrieval 结果和报告结构，应在 Retrieval 边界初步稳定后处理。
3. Governance 依赖 retrieve audit、experiment、release、strategy flags，应在前两者稳定后收口。
4. KB / Document 第一轮已经完成较多下沉，第二轮作为收尾更稳。
5. 旧包清理必须建立在引用关系收敛之后，不能先删。

## 5. 第 0 波：二轮基线冻结

### 5.1 目标

冻结第二轮执行前的可运行基线，避免把第一轮验收后的环境变化误判为第二轮回归。

### 5.2 范围

1. 记录当前 `dev` 分支 commit。
2. 记录工作区变更，尤其是 `backend/config.yaml`。
3. 冻结第一轮验收报告中的 Docker、API smoke、全量测试结论。
4. 确认 `.env` 来源和不会提交真实密钥。
5. 冻结以下接口契约：
   - `/api/kb/*`
   - `/api/admin/kb/*`
   - `/api/handler/rag/*`
   - MCP retrieve 入口
   - Evaluation datasets/runs/reports
   - Governance gates/flags/release endpoints

### 5.3 建议命令

```powershell
git status --short --branch
git log --oneline -8
go test ./...
go build ./...
docker compose config --quiet
docker compose ps
```

### 5.4 交付物

1. 第二轮基线记录。
2. 当前环境差异记录。
3. 第二轮测试清单。

### 5.5 通过标准

1. `go test ./...` 通过。
2. `go build ./...` 通过。
3. Docker Compose 配置可解析。
4. 没有 P0/P1 基线问题。

## 6. 第 1 波：Retrieval 主链路纵切

### 6.1 目标

让 `Retrieve` handler 的主要业务编排迁入 `contexts/retrieval/application`。

第一轮中 `RetrieveCoreService` 仍是 facade 骨架，第二轮需要将它推进为真正的用例服务。旧 `internal/milvus/retrieval` 暂时保留，但应退到 infrastructure adapter。

### 6.2 迁移对象

重点文件：

```text
backend/api/handler/kb/handler.go
backend/api/handler/kb/retrieval_debug_trace_v2.go
backend/api/handler/kb/handler_refusal.go
backend/api/handler/kb/semantic_cache_l*.go
backend/api/handler/kb/embedding_cache_l*.go
backend/internal/contexts/retrieval/application
backend/internal/contexts/retrieval/domain
backend/internal/contexts/retrieval/infrastructure
backend/internal/milvus/retrieval
```

### 6.3 迁移内容

1. 扩展 `contexts/retrieval/application.RetrieveCoreService`。
2. 将 retrieve 请求校验、query normalize、topK 选择、release decision、experiment decision 的编排逐步迁入 application。
3. 将 `internal/milvus/retrieval` 的检索能力通过 infrastructure adapter 暴露给 application。
4. 保留 semantic cache 当前外层短路位置，第一步只抽象端口，不一次性重写缓存链路。
5. 保留 debug trace 响应结构，先把 trace 数据组装逻辑从 handler 移到 application 或专门 assembler。
6. handler 保留：
   - HTTP bind
   - auth / actor 获取
   - application 调用
   - response mapping
   - 兼容错误码转换

### 6.4 禁止事项

1. 禁止改变 `/api/kb/retrieve` 和 `/api/admin/kb/retrieve` 请求响应结构。
2. 禁止删除 `internal/milvus/retrieval`。
3. 禁止在 domain 层引入 config、Milvus SDK、Redis SDK、Hertz。
4. 禁止一次性重写 semantic cache、audit、debug trace、release、experiment 全部逻辑。
5. 禁止降低 retrieve audit 字段完整性。

### 6.5 验收命令

```powershell
go test ./internal/contexts/retrieval/...
go test ./internal/milvus/retrieval/...
go test ./api/handler/kb -run Retrieve
go test ./api/handler/rag/...
go test ./internal/mcp/...
go test ./internal/cache/...
go test ./...
go build ./...
```

### 6.6 Docker smoke test

至少覆盖：

1. `GET /api/admin/kb/retrieve/audit`
2. 一次真实 retrieve 请求。
3. 一次 debug trace 查询。
4. Metrics overview 中 retrieve 指标仍可返回。

### 6.7 通过标准

1. `Retrieve` handler 的主编排明显减少。
2. `contexts/retrieval/application` 承担 retrieve 用例主入口。
3. 旧检索实现只通过 adapter 被调用。
4. API 契约、audit、debug trace、MCP retrieve 不回归。

## 7. 第 2 波：Evaluation 反向依赖清理

### 7.1 目标

让 `contexts/evaluation` 成为评估领域语义和评估报告处理的主要来源，减少旧 `internal/milvus/evaluation` 的中心地位。

### 7.2 迁移对象

重点文件：

```text
backend/internal/model/kb_eval_case.go
backend/internal/model/kb_eval_run.go
backend/internal/service/kb/eval_execution.go
backend/api/handler/kb/handler_eval_*.go
backend/api/handler/kb/handler_strategy_insights.go
backend/internal/contexts/evaluation
backend/internal/milvus/evaluation
```

### 7.3 迁移内容

1. 将 model 中需要序列化、Scan、Value 的评估值对象从旧 evaluation 包依赖中解耦。
2. 将 `internal/service/kb/eval_execution.go` 的评估执行编排迁入 `contexts/evaluation/application`。
3. 将 report load、report render、profile resolve 等评估语义迁入 evaluation application 或 infrastructure query service。
4. `handler_strategy_insights.go` 不再直接读取旧 evaluation 包的核心语义；可以先通过 evaluation query service 访问。
5. 保留旧 `internal/milvus/evaluation` 为兼容壳，直到引用关系完全收敛。

### 7.4 禁止事项

1. 禁止修改 eval datasets/runs/reports API 契约。
2. 禁止修改评估运行状态 wire value。
3. 禁止改变既有报告 JSON / Markdown 格式。
4. 禁止删除旧 evaluation 测试。
5. 禁止把 GORM 或 HTTP 类型带入 evaluation domain。

### 7.5 验收命令

```powershell
go test ./internal/contexts/evaluation/...
go test ./internal/milvus/evaluation/...
go test ./internal/service/kb/...
go test ./internal/model/...
go test ./api/handler/kb -run Eval
go test ./api/handler/kb/...
go test ./...
go build ./...
```

### 7.6 Docker smoke test

至少覆盖：

1. `GET /api/admin/kb/eval/datasets`
2. `GET /api/admin/kb/eval/runs`
3. 如果测试数据可用，创建一次小规模 eval run。
4. Strategy insights 中依赖 eval report 的端点仍返回兼容结构。

### 7.7 通过标准

1. `internal/model` 不再直接依赖 `internal/milvus/evaluation`。
2. `internal/service/kb/eval_execution.go` 不再是评估业务编排中心，或已退化为兼容 wrapper。
3. evaluation application 能表达评估执行、报告读取和报告渲染用例。
4. 旧 evaluation 包进入第三轮删除候选清单。

## 8. 第 3 波：Governance 防腐层收敛

### 8.1 目标

将 governance 相关 handler 对 `phase3`、`phase3admin`、`experiment`、`release`、`governance` 旧包的直接调用收口到 `contexts/governance/application` 和 infrastructure adapter。

### 8.2 迁移对象

重点文件：

```text
backend/api/handler/kb/handler_strategy.go
backend/api/handler/kb/handler_strategy_insights.go
backend/api/handler/kb/handler_governance_gate.go
backend/api/handler/kb/handler_experiment.go
backend/api/handler/kb/handler_reports_contract.go
backend/api/handler/kb/handler_audit.go
backend/api/handler/kb/handler_vector_contract.go
backend/api/handler/kb/handler_phase4_acceptance.go
backend/internal/contexts/governance
backend/internal/rag/phase3
backend/internal/rag/phase3admin
backend/internal/rag/experiment
backend/internal/rag/release
backend/internal/rag/governance
```

### 8.3 迁移内容

1. 在 `contexts/governance/application` 中建立 strategy flag、rollback、gate、release summary、operation list 等用例服务。
2. 在 infrastructure 中建立对 `phase3/phase3admin/experiment/release` 的 adapter。
3. handler 只依赖 governance application，不直接依赖旧 phase 包。
4. 保留 phase4 acceptance 兼容模式。
5. 将 no-data / DAO-error / 数据源为空等历史兼容语义放在 domain/application 中明确表达。

### 8.4 禁止事项

1. 禁止修改 phase wire value。
2. 禁止改变 strategy flags、gates、release endpoints 的响应结构。
3. 禁止暗示内存态已经解决多实例持久化问题。
4. 禁止把 retrieve 实现、索引构建、报表生成塞进 governance。
5. 禁止删除 `handler_phase4_acceptance.go` 或相关路由。

### 8.5 验收命令

```powershell
go test ./internal/contexts/governance/...
go test ./internal/rag/...
go test ./internal/config/...
go test ./api/handler/kb -run Governance
go test ./api/handler/kb/...
go test ./...
go build ./...
```

### 8.6 Docker smoke test

至少覆盖：

1. `GET /api/admin/kb/governance/gates`
2. `GET /api/admin/kb/governance/gate`
3. `GET /api/admin/kb/strategy/flags`
4. release status / summary / rollback / activate 相关端点，如当前环境已开放。

### 8.7 通过标准

1. governance handler 对 `phase3admin` 的直接依赖明显减少，理想状态为清零。
2. 旧 phase/experiment/release 包主要通过 adapter 被调用。
3. wire value、兼容语义、phase4 acceptance 不回归。
4. Governance 的 domain/application 可以独立测试关键规则。

## 9. 第 4 波：KB / Document 收尾瘦身

### 9.1 目标

继续减少 `api/handler/kb/handler.go` 对 KB 和 Document 用例的直接编排，让 handler 更接近 HTTP adapter。

### 9.2 迁移对象

重点文件：

```text
backend/api/handler/kb/handler.go
backend/api/handler/kb/knowledge_base_binding.go
backend/internal/contexts/kb
backend/internal/contexts/document
backend/internal/ragqueue
```

### 9.3 迁移内容

1. 将 KB CRUD、document list、job list、get job、retry job、cancel job、delete document 的用例进一步收口到 KB / Document application。
2. 保留 tenant legacy fallback，并确保它继续由 domain/application 表达。
3. ragqueue 继续通过 infrastructure adapter 接入。
4. 将 handler 中的重复参数解析、actor scope 创建、错误转换收敛为适配层 helper。
5. 如果要拆文件，只拆已经稳定下沉后的 handler adapter，不做纯搬运。

### 9.4 禁止事项

1. 禁止修改上传、文档列表、任务列表、任务重试、任务取消、文档删除的 API 契约。
2. 禁止删除 tenant legacy fallback。
3. 禁止把 ragqueue 真实实现移入 domain。
4. 禁止改数据库结构。
5. 禁止一次性重写上传链路。

### 9.5 验收命令

```powershell
go test ./internal/contexts/kb/...
go test ./internal/contexts/document/...
go test ./internal/ragqueue/...
go test ./api/handler/kb/...
go test ./...
go build ./...
```

### 9.6 Docker smoke test

至少覆盖：

1. `GET /api/admin/kb/bases`
2. `GET /api/admin/kb/dashboard/stats`
3. `GET /api/admin/kb/documents?kb_id=<id>`
4. ingest job 查询。
5. 如果环境允许，执行一次小文档上传或 retry/cancel 的非破坏性验证。

### 9.7 通过标准

1. KB / Document handler 只负责 HTTP 适配。
2. tenant legacy fallback 测试仍通过。
3. ragqueue 协作不回归。
4. `handler.go` 体积和业务编排复杂度明显下降。

## 10. 第 5 波：兼容层清理清单

### 10.1 目标

第二轮不以大规模删除旧包为目标，但必须输出可执行的第三轮清理清单。

### 10.2 清单分类

对以下包做分类：

```text
backend/internal/milvus/evaluation
backend/internal/milvus/retrieval
backend/internal/rag/phase3
backend/internal/rag/phase3admin
backend/internal/rag/experiment
backend/internal/rag/release
backend/internal/rag/governance
backend/internal/ragqueue
backend/internal/service/kb
```

分类结果必须包含：

1. 仍是真实 infrastructure 实现。
2. 只剩兼容 wrapper。
3. 仍被 handler 直接引用。
4. 仍被 model/config/test 合理引用。
5. 可在第三轮删除。
6. 需要先做 adapter 替代后再删除。

### 10.3 建议命令

```powershell
rg -n "internal/(milvus/evaluation|milvus/retrieval|service/kb|rag/phase3|rag/phase3admin|rag/governance|rag/experiment|rag/release|ragqueue)" backend --glob "*.go"
rg -n "config.Global|app.RequestContext|gorm|redis|milvus" backend/internal/contexts/*/domain backend/internal/contexts/*/application --glob "*.go"
```

### 10.4 交付物

1. `08-DDD第三轮旧包清理候选清单-codex.md`
2. 第三轮建议顺序。
3. 不可删除原因列表。

## 11. 第二轮测试总清单

每一波完成后至少执行对应包测试和全量构建。每两波完成后执行一次全量测试。

最终验收必须执行：

```powershell
go test ./internal/contexts/evaluation/...
go test ./internal/contexts/document/...
go test ./internal/contexts/retrieval/...
go test ./internal/contexts/kb/...
go test ./internal/contexts/governance/...
go test ./api/handler/kb/...
go test ./internal/milvus/evaluation/...
go test ./internal/milvus/retrieval/...
go test ./internal/rag/...
go test ./internal/ragqueue/...
go test ./internal/mcp/...
go test ./...
go build ./...
```

Docker 最终验收：

```powershell
docker compose config --quiet
docker compose up -d mysql redis milvus rag-server rag-admin
docker compose ps
```

API smoke test 至少覆盖：

1. KB bases / dashboard / documents。
2. Document list / ingest job。
3. Retrieval audit / retrieve / debug trace。
4. Evaluation datasets / runs。
5. Governance gates / gate / strategy flags。
6. Metrics overview。

## 12. 第二轮通过标准

第二轮通过必须同时满足：

1. `go test ./...` 通过。
2. `go build ./...` 通过。
3. Docker 核心服务 healthy。
4. 五个上下文 API smoke test 通过。
5. Retrieval 主链路由 `contexts/retrieval/application` 承担主要编排。
6. `internal/model` 不再直接依赖 `internal/milvus/evaluation`。
7. Governance handler 对 `phase3admin` 等旧包直接依赖明显减少，且有清晰 adapter。
8. KB / Document handler 进一步瘦身，tenant legacy fallback 不回归。
9. 没有 P0/P1 未关闭问题。
10. 产出第三轮旧包清理候选清单。

## 13. 问题分级

| 级别 | 定义 | 是否阻塞 |
| --- | --- | --- |
| P0 | 编译失败、服务无法启动、核心 API 契约破坏、数据结构不兼容 | 是 |
| P1 | retrieve、ingest、eval、governance 主链路失败 | 是 |
| P2 | 非核心链路失败、可降级外部依赖不可用、测试数据不足 | 视情况 |
| P3 | 文档偏差、日志噪声、局部重复代码、开发体验问题 | 否 |

## 14. 多 Agent 执行建议

第二轮可以使用多 Agent，但不建议五个上下文同时并发。

建议并发方式：

1. 第 0 波单 Agent 执行。
2. 第 1 波 Retrieval 单独执行。
3. 第 2 波 Evaluation 单独执行，或在 Retrieval 验收后开始。
4. 第 3 波 Governance 单独执行。
5. 第 4 波 KB / Document 可拆成两个 Agent，但必须共享 handler 契约冻结清单。
6. 第 5 波由集成 Agent 统一整理。

每个 Agent 必须阅读：

1. 本文档。
2. `06-第一轮DDD重构集中验收报告-codex.md`。
3. 对应上下文第一轮 `*-codex.md`。
4. 对应迁移执行约束和测试清单。

## 15. Codex 执行提示词模板

### 15.1 Retrieval Agent

```text
你将在 dev 分支执行 DDD 第二轮 Retrieval 主链路纵切。

执行前必须阅读：
1. gaoerDocs/dev-ddd-refactor/07-DDD第二轮重构实施计划-codex.md
2. gaoerDocs/dev-ddd-refactor/06-第一轮DDD重构集中验收报告-codex.md
3. gaoerDocs/dev-ddd-refactor/02-Retrieval上下文DDD迁移实施计划-codex.md
4. gaoerDocs/dev-ddd-refactor/02-Retrieval迁移执行约束.md
5. gaoerDocs/dev-ddd-refactor/02-Retrieval迁移测试清单.md

目标：
- 让 contexts/retrieval/application 接管 retrieve 主用例编排。
- handler 只保留 HTTP 适配、auth、bind、response mapping。
- internal/milvus/retrieval 暂时作为 infrastructure adapter 保留。

禁止：
- 修改 HTTP API 契约。
- 修改数据库结构。
- 删除 internal/milvus/retrieval。
- 重写 semantic cache、audit、debug trace 全链路。

最终测试：
go test ./internal/contexts/retrieval/...
go test ./internal/milvus/retrieval/...
go test ./api/handler/kb -run Retrieve
go test ./api/handler/rag/...
go test ./internal/mcp/...
go test ./...
go build ./...
```

### 15.2 Evaluation Agent

```text
你将在 dev 分支执行 DDD 第二轮 Evaluation 反向依赖清理。

执行前必须阅读：
1. gaoerDocs/dev-ddd-refactor/07-DDD第二轮重构实施计划-codex.md
2. gaoerDocs/dev-ddd-refactor/06-第一轮DDD重构集中验收报告-codex.md
3. gaoerDocs/dev-ddd-refactor/00-Evaluation上下文DDD迁移实施计划-codex.md
4. gaoerDocs/dev-ddd-refactor/00-Evaluation迁移执行约束.md
5. gaoerDocs/dev-ddd-refactor/00-Evaluation迁移测试清单.md

目标：
- internal/model 不再直接依赖 internal/milvus/evaluation。
- eval execution 编排迁入 contexts/evaluation/application。
- strategy insights 通过 evaluation query service 获取报告语义。

禁止：
- 修改 eval API 契约。
- 修改状态 wire value。
- 改变报告 JSON / Markdown 格式。
- 删除旧 evaluation 测试。

最终测试：
go test ./internal/contexts/evaluation/...
go test ./internal/milvus/evaluation/...
go test ./internal/service/kb/...
go test ./internal/model/...
go test ./api/handler/kb -run Eval
go test ./...
go build ./...
```

### 15.3 Governance Agent

```text
你将在 dev 分支执行 DDD 第二轮 Governance 防腐层收敛。

执行前必须阅读：
1. gaoerDocs/dev-ddd-refactor/07-DDD第二轮重构实施计划-codex.md
2. gaoerDocs/dev-ddd-refactor/06-第一轮DDD重构集中验收报告-codex.md
3. gaoerDocs/dev-ddd-refactor/04-Governance上下文DDD迁移实施计划-codex.md
4. gaoerDocs/dev-ddd-refactor/04-Governance迁移执行约束.md
5. gaoerDocs/dev-ddd-refactor/04-Governance迁移测试清单.md

目标：
- handler 不再直接散落调用 phase3/phase3admin/experiment/release。
- governance application 承接 flags、gate、release、rollback、operation list 用例。
- infrastructure adapter 对接旧包。

禁止：
- 修改 phase wire value。
- 修改 governance API 响应结构。
- 删除 phase4 acceptance 路由。
- 暗示内存态解决多实例持久化。

最终测试：
go test ./internal/contexts/governance/...
go test ./internal/rag/...
go test ./internal/config/...
go test ./api/handler/kb -run Governance
go test ./...
go build ./...
```

### 15.4 KB / Document Agent

```text
你将在 dev 分支执行 DDD 第二轮 KB / Document handler 收尾瘦身。

执行前必须阅读：
1. gaoerDocs/dev-ddd-refactor/07-DDD第二轮重构实施计划-codex.md
2. gaoerDocs/dev-ddd-refactor/06-第一轮DDD重构集中验收报告-codex.md
3. gaoerDocs/dev-ddd-refactor/01-Document上下文DDD迁移实施计划-codex.md
4. gaoerDocs/dev-ddd-refactor/03-KB上下文DDD迁移实施计划-codex.md
5. gaoerDocs/dev-ddd-refactor/01-Document迁移执行约束.md
6. gaoerDocs/dev-ddd-refactor/03-KB迁移执行约束.md
7. gaoerDocs/dev-ddd-refactor/01-Document迁移测试清单.md
8. gaoerDocs/dev-ddd-refactor/03-KB迁移测试清单.md

目标：
- KB CRUD、document list、job list、retry/cancel/delete 等用例进一步进入 application。
- handler 只保留 HTTP 适配。
- tenant legacy fallback 不回归。

禁止：
- 修改上传、文档、任务 API 契约。
- 删除 tenant legacy fallback。
- 把 ragqueue 实现移入 domain。
- 改数据库结构。

最终测试：
go test ./internal/contexts/kb/...
go test ./internal/contexts/document/...
go test ./internal/ragqueue/...
go test ./api/handler/kb/...
go test ./...
go build ./...
```

## 16. 最终结论

第二轮的核心价值，是让第一轮建立的 DDD 骨架开始承接真实主链路。

完成第二轮后，系统应达到：

1. Retrieval 主链路不再以 handler 为业务中心。
2. Evaluation 不再以旧 `internal/milvus/evaluation` 为语义中心。
3. Governance 不再由 handler 直接散落操作旧 phase 包。
4. KB / Document handler 明显变薄。
5. 旧包清理路径清晰。

此时 DDD 重构可以从第一轮后的 30%-40% 推进到 60%-70%，并具备进入第三轮“旧包删除、依赖方向硬约束、模块命名统一”的条件。

