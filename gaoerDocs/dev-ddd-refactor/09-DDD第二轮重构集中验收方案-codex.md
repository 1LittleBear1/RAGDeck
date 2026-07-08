# DDD 第二轮重构集中验收方案（Codex）
> 状态：集中验收方案  
> 适用分支：`dev`  
> 基准日期：2026-07-07  
> 适用范围：第二轮 DDD 重构全部波次合并后的集中验收

## 1. 验收目标

第二轮验收不是重新评审计划，而是确认第二轮代码合并后是否真正达到以下目标：

1. Retrieval 主链路已经由 `contexts/retrieval/application` 承接主要用例编排。
2. Evaluation 不再以旧 `internal/milvus/evaluation` 作为领域语义中心。
3. Governance handler 对 `phase3/phase3admin/experiment/release/governance` 等旧包的直接依赖已经明显收敛。
4. KB / Document handler 进一步瘦身，tenant legacy fallback、ragqueue 协作和 API 契约不回归。
5. 旧包没有被冒进删除，第三轮旧包清理候选清单已经基于真实引用关系形成。
6. `go test ./...`、`go build ./...`、Docker 核心服务、API smoke test 均通过。
7. 没有 P0/P1 阻塞问题；P2/P3 问题有归因、处置建议和后续归属。

第二轮通过后，DDD 重构进度应从第一轮后的 30%-40% 推进到 60%-70%。

## 2. 前置输入

集中验收前必须阅读：

```text
gaoerDocs/dev-ddd-refactor/07-DDD第二轮重构实施计划-codex.md
gaoerDocs/dev-ddd-refactor/07-DDD第二轮重构实施计划评审修订补充-codex.md
gaoerDocs/dev-ddd-refactor/07-DDD第二轮重构执行约束-codex.md
gaoerDocs/dev-ddd-refactor/07-DDD第二轮重构测试清单-codex.md
gaoerDocs/dev-ddd-refactor/07-DDD第二轮多Agent并发与回滚步骤-codex.md
gaoerDocs/dev-ddd-refactor/08-DDD第三轮旧包清理候选清单-codex.md
```

## 3. 验收原则

1. 以当前 `dev` 分支实际代码为准，不以计划中的预期状态替代代码事实。
2. 先冻结交付基线，再执行测试；工作区存在未提交改动时必须记录归属。
3. 不用 `go build` 替代 `go test`。
4. 不用单元测试通过替代 Docker 真实部署验证。
5. 不用 API 状态码通过替代 response shape 兼容验证。
6. 外部 embedding、LLM、parser、reranker 服务不可用时必须记录归因，不直接等同 DDD 失败。
7. 集中验收期间不继续做重构；只允许修复环境配置、测试数据和明确阻塞缺陷。
8. 如修复阻塞缺陷，必须重新执行受影响阶段和最终回归。

## 4. 阶段一：交付基线冻结

### 4.1 Git 状态

执行：

```powershell
git status --short --branch
git log --oneline -12
```

验收要求：

1. 当前分支必须为 `dev`，或明确说明实际验收分支。
2. 最近提交中应包含第二轮合并记录或第二轮交付基线说明。
3. 若 `git status` 存在 modified / untracked 文件，必须逐项归类：第二轮代码交付、第二轮文档交付、环境配置、本次验收无关改动。
4. 未归类的改动不得进入验收结论。

### 4.2 文档完整性

必须确认第二轮计划、评审修订补充、执行约束、测试清单、多 Agent 回滚步骤、第三轮候选清单均存在。`08-DDD第三轮旧包清理候选清单-codex.md` 必须是第二轮完成后的实际扫描结果，不应只是模板。

### 4.3 环境与配置冻结

执行：

```powershell
Get-ChildItem -Force | Where-Object { $_.Name -like '.env*' } | Select-Object Name,Length,LastWriteTime
docker compose config --quiet
```

验收要求：`.env` 来源必须记录；`backend/config.yaml` 如有改动，必须确认是否属于第二轮交付或环境修复；Compose 配置必须可解析。

## 5. 阶段二：静态 DDD 边界检查

### 5.1 domain 纯净性

```powershell
rg -n "gorm|hertz|app\.RequestContext|config\.Global|redis|milvus" backend/internal/contexts/*/domain --glob "*.go"
```

不得出现 GORM、Hertz、Milvus SDK、Redis SDK、全局 config 或 HTTP 请求对象的真实依赖。注释或业务字段名命中需记录为非违规。

### 5.2 application 边界

```powershell
rg -n "app\.RequestContext|ShouldBind|JSON\(|gorm\.DB|config\.Global" backend/internal/contexts/*/application --glob "*.go"
```

application 层可以编排 use case，但不得绑定 Hertz handler 类型，不应承担 HTTP bind / JSON response。

### 5.3 旧包引用扫描

```powershell
rg -n "internal/(milvus/evaluation|milvus/retrieval|service/kb|rag/phase3|rag/phase3admin|rag/governance|rag/experiment|rag/release|ragqueue)" backend --glob "*.go"
```

验收要求：

1. `internal/milvus/evaluation` 不应再被 `internal/model` 直接 import。
2. `internal/service/kb` 若只剩休眠兼容代码，必须进入第三轮低风险删除候选。
3. `internal/milvus/retrieval` 可继续作为真实 infrastructure，但 handler 对其直接依赖必须有合理解释。
4. `phase3/phase3admin/experiment/release/governance` 的 handler 直接依赖应明显收敛，并与 `08` 清单一致。
## 6. 阶段三：第二轮成果专项验收

### 6.1 Retrieval 主链路

重点检查：

1. `backend/internal/contexts/retrieval/application/retrieve_executor.go`
2. `backend/internal/contexts/retrieval/infrastructure/retriever_adapter.go`
3. `backend/internal/contexts/retrieval/infrastructure/hybrid_retriever_adapter.go`
4. `backend/api/handler/kb/handler.go` 中 Retrieve 相关函数。

执行：

```powershell
go test ./internal/contexts/retrieval/...
go test ./internal/milvus/retrieval/...
go test ./api/handler/kb -run Retrieve
go test ./api/handler/rag/...
go test ./internal/mcp/...
go test ./internal/cache/...
```

验收要求：`contexts/retrieval/application` 存在真实 retrieve 用例入口，不只是 facade；handler 主要保留 HTTP bind、auth、application 调用、response mapping；semantic cache、audit、debug trace、MCP retrieve 不回归。

### 6.2 Evaluation 反向依赖清理

重点检查：

1. `backend/internal/model/kb_eval_case.go`
2. `backend/internal/model/kb_eval_run.go`
3. `backend/internal/service/kb/eval_execution.go`
4. `backend/internal/contexts/evaluation/*`
5. `backend/api/handler/kb/handler_eval_*.go`
6. `backend/api/handler/kb/handler_strategy_insights.go`

执行：

```powershell
go test ./internal/contexts/evaluation/...
go test ./internal/milvus/evaluation/...
go test ./internal/service/kb/...
go test ./internal/model/...
go test ./api/handler/kb -run Eval
```

验收要求：`internal/model` 不再直接 import `internal/milvus/evaluation`；评估状态 wire value 保持 `pending/running/succeeded/failed/canceled`；eval datasets/runs/reports API 和报告 JSON / Markdown 格式不变。

### 6.3 Governance 防腐层收敛

重点检查：

1. `backend/internal/contexts/governance/application/*`
2. `backend/internal/contexts/governance/infrastructure/factory.go`
3. `backend/internal/contexts/governance/infrastructure/experiment_adapter.go`
4. `backend/api/handler/kb/handler_strategy.go`
5. `backend/api/handler/kb/handler_governance_gate.go`
6. `backend/api/handler/kb/handler_phase4_acceptance.go`
7. `backend/api/handler/kb/handler_experiment.go`
8. `backend/api/handler/kb/handler_reports_contract.go`
9. `backend/api/handler/kb/handler_audit.go`
10. `backend/api/handler/kb/handler_vector_contract.go`
11. `backend/api/handler/kb/handler_strategy_insights.go`

执行：

```powershell
go test ./internal/contexts/governance/...
go test ./internal/rag/...
go test ./internal/config/...
go test ./api/handler/kb -run Governance
```

验收要求：strategy flags、gate、phase4 acceptance、experiment、reports、audit、vector contract 相关 handler 通过 governance application 或 adapter 收口；phase wire value 不变；phase4 acceptance 路由和兼容语义保留。

### 6.4 KB / Document handler 瘦身

重点检查：

1. `backend/api/handler/kb/handler.go`
2. `backend/api/handler/kb/knowledge_base_binding.go`
3. `backend/internal/contexts/kb/*`
4. `backend/internal/contexts/document/*`
5. `backend/internal/ragqueue/*`

执行：

```powershell
go test ./internal/contexts/kb/...
go test ./internal/contexts/document/...
go test ./internal/ragqueue/...
go test ./api/handler/kb/...
```

验收要求：KB CRUD、document list、job list/get/retry/cancel、delete document 等用例进一步进入 application；tenant legacy fallback 不回归；ragqueue 仍作为 infrastructure 协作，不进入 domain；上传、文档、任务 API 契约不变。

### 6.5 第三轮旧包清理候选清单

检查 `08-DDD第三轮旧包清理候选清单-codex.md`：必须包含可删除候选、必须保留 infrastructure、需补 adapter、不可删除原因；每个候选包必须有当前引用方和删除前置条件；清单内容应能由旧包引用扫描命令验证。

## 7. 阶段四：全量自动化测试

执行：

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
go test ./internal/model/...
go test ./internal/service/kb/...
go test ./...
go build ./...
```

验收要求：所有命令必须记录 PASS / FAIL / SKIP；`go test ./...` 和 `go build ./...` 必须执行并通过；如果单包测试通过但全量失败，以全量失败为准。

## 8. 阶段五：Docker 真实部署验收

### 8.1 Compose 配置

```powershell
docker compose config --quiet
```

Compose 配置必须可解析；`.env` 缺失或配置错误必须先修复或记录为环境阻塞。

### 8.2 核心服务启动

```powershell
docker compose up -d mysql redis milvus rag-server rag-admin
docker compose ps
```

验收要求：mysql、redis、milvus、rag-server、rag-admin 应健康或可访问；rag-server 日志无 panic/fatal/持续重启。

### 8.3 可选完整链路服务

```powershell
docker compose --profile parser up -d docling-serve parser-provider
docker compose up -d rag-mcp-server cross-encoder
docker compose ps
```

可选服务失败不直接阻塞 DDD 验收，但必须说明是否影响 ingest/retrieve/eval smoke。若第二轮改动涉及 MCP retrieve，则 rag-mcp-server 必须纳入验收。

## 9. 阶段六：API smoke test 与 baseline diff

### 9.1 健康检查

| Endpoint | 期望 |
| --- | --- |
| `GET http://localhost:8899/healthz` | HTTP 200，返回健康状态。 |
| `GET http://localhost:3003` | HTTP 200 或可访问管理台页面。 |

### 9.2 KB / Document

| Endpoint | 期望 |
| --- | --- |
| `GET /api/admin/kb/bases` | HTTP 200，知识库列表结构不变。 |
| `GET /api/admin/kb/dashboard/stats` | HTTP 200，统计字段存在。 |
| `GET /api/admin/kb/documents?kb_id=<id>` | HTTP 200，文档列表结构不变。 |
| ingest job 查询 | HTTP 200，任务结构不变。 |

### 9.3 Retrieval

| Endpoint | 期望 |
| --- | --- |
| `GET /api/admin/kb/retrieve/audit` | HTTP 200，列表或空列表结构不变。 |
| retrieve 请求 | HTTP 200，包含结果数组、request_id、状态字段。 |
| debug trace 查询 | HTTP 200 或历史 not found 语义；有 request_id 时结构字段不缺失。 |
| `GET /api/admin/kb/metrics/overview` | HTTP 200，retrieve 指标字段存在。 |

### 9.4 Evaluation

| Endpoint | 期望 |
| --- | --- |
| `GET /api/admin/kb/eval/datasets` | HTTP 200，datasets 列表结构不变。 |
| `GET /api/admin/kb/eval/runs` | HTTP 200，runs 列表结构不变。 |
| eval report / strategy insights 相关端点 | HTTP 200 或历史空数据语义，response shape 不变。 |

### 9.5 Governance

| Endpoint | 期望 |
| --- | --- |
| `GET /api/admin/kb/governance/gates` | HTTP 200，gates 结构存在。 |
| `GET /api/admin/kb/governance/gate` | HTTP 200，gate 结构存在。 |
| `GET /api/admin/kb/strategy/flags` | HTTP 200，flags 结构存在。 |
| phase4 acceptance endpoint | HTTP 200，兼容字段存在。 |
| release status / summary / rollback / activate | 如环境开放，HTTP 200 且 response shape 不变。 |

### 9.6 baseline diff 要求

每个 smoke test 至少记录请求方法与 URL、HTTP status、响应顶层字段、关键业务字段、与第一轮验收或 Wave 0 baseline 的结构差异、差异是否被授权。未经授权的 response shape 变化视为 P1。

## 10. 阶段七：并发与回滚结果核对

检查第二轮开发是否满足：

1. Wave 1 串行完成后再允许 Wave 2 / Wave 3a / Wave 4 受控并行。
2. Wave 3b 在 Wave 2 和 Wave 3a 后执行。
3. Wave 1 和 Wave 4 未同时修改 `handler.go` 的同一区域。
4. Wave 2 和 Wave 3b 未同时修改 `handler_strategy_insights.go` 的同一区域。
5. 每个波次有可说明的回滚方式。
6. 未使用 `git reset --hard` 或删除测试作为回滚方式。

如果实际开发过程未完整记录上述事项，集中验收报告必须补记事实和风险。

## 11. 阶段八：验收结论分级

### 11.1 问题分级

| 级别 | 定义 | 是否阻塞通过 |
| --- | --- | --- |
| P0 | 编译失败、服务无法启动、核心 API 契约破坏、数据库结构不兼容、数据破坏风险 | 是 |
| P1 | retrieve、ingest、eval、governance 主链路失败；domain 引入基础设施依赖；response shape 未授权变化 | 是 |
| P2 | 非核心链路失败、可降级外部依赖不可用、测试数据不足、旧包引用收敛不彻底但有清单 | 视情况 |
| P3 | 文档偏差、日志噪声、局部重复、开发体验问题、环境配置提示不足 | 否 |

### 11.2 通过条件

第二轮集中验收通过必须满足：

1. `go test ./...` 通过。
2. `go build ./...` 通过。
3. Docker Compose 配置可解析。
4. Docker 核心服务启动并可访问。
5. KB、Document、Retrieval、Evaluation、Governance、Metrics smoke test 通过。
6. DDD domain/application 边界无 P0/P1 违规。
7. 第二轮五类成果专项验收通过或仅存在已归因 P2/P3。
8. `08-DDD第三轮旧包清理候选清单-codex.md` 可作为第三轮输入。
9. 没有未关闭 P0/P1。

### 11.3 禁止通过条件

出现以下任一情况，不得宣布第二轮通过：

1. 未执行 `go test ./...`。
2. 未执行 `go build ./...`。
3. Docker 核心服务无法启动且未明确归因。
4. HTTP API 请求参数、状态码语义或响应结构发生未授权变化。
5. 数据库结构或 migration 被修改且无明确批准。
6. domain 层引入 GORM、Hertz、Milvus、Redis、全局 config 或 HTTP 请求对象。
7. 新路径无法回切旧路径，且没有降级说明。
8. `08` 第三轮候选清单与实际引用扫描明显不符。
9. 存在 P0/P1 未关闭问题。

## 12. 验收报告模板

建议将结果写入：

```text
gaoerDocs/dev-ddd-refactor/09-DDD第二轮重构集中验收报告-codex.md
```

模板：

```markdown
# DDD 第二轮重构集中验收报告（Codex）
> 执行日期：2026-07-07  
> 分支：dev  
> 提交：<commit>  
> 执行人：<name>

## 1. 总结

- 结论：PASS / FAIL / CONDITIONAL PASS
- 是否允许进入第三轮：是 / 否 / 有条件
- 阻塞问题：无 / 列表

## 2. Git 与环境

| 项目 | 结果 |
| --- | --- |
| git status |  |
| 最近提交 |  |
| Go |  |
| Node |  |
| Docker |  |
| .env 来源 |  |
| config.yaml 状态 |  |

## 3. DDD 边界检查

| 检查项 | 结果 | 说明 |
| --- | --- | --- |
| domain 纯净性 |  |  |
| application 边界 |  |  |
| 旧包引用扫描 |  |  |

## 4. 第二轮成果专项验收

| 领域 | 结果 | 说明 |
| --- | --- | --- |
| Retrieval |  |  |
| Evaluation |  |  |
| Governance |  |  |
| KB / Document |  |  |
| 第三轮清单 |  |  |

## 5. 自动化测试

| 命令 | 结果 | 备注 |
| --- | --- | --- |
| go test ./... |  |  |
| go build ./... |  |  |

## 6. Docker 验收

| 服务 | 状态 | 备注 |
| --- | --- | --- |
| mysql |  |  |
| redis |  |  |
| milvus |  |  |
| rag-server |  |  |
| rag-admin |  |  |

## 7. API Smoke Test

| 领域 | Endpoint | Status | Baseline diff | 结果 |
| --- | --- | --- | --- | --- |

## 8. 问题清单

| 级别 | 问题 | 归因 | 是否阻塞 | 处理建议 |
| --- | --- | --- | --- | --- |

## 9. 第三轮建议

- 是否按 `08-DDD第三轮旧包清理候选清单-codex.md` 进入第三轮。
- 第三轮前必须先处理的问题。
```

## 13. 最终建议

建议先执行阶段一到阶段三，确认交付基线和 DDD 边界没有 P0/P1，再执行全量测试和 Docker smoke。若阶段一发现当前工作区仍有未提交第二轮代码，验收报告必须明确“本次验收基线包含未提交工作区改动”，否则测试结果不具备可复现性。
