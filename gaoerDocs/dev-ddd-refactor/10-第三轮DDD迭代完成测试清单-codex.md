# DDD 第三轮迭代完成测试清单（Codex）

> 状态：第三轮测试护栏
> 适用范围：第三轮全部波次（Wave 1 ~ Wave 8）
> 配套文档：`10-第三轮DDD迭代完成计划评审修订补充-codex.md`、`10-第三轮DDD迭代完成执行约束-codex.md`、`10-第三轮多Agent并发与回滚步骤-codex.md`
> 执行方：AI Agent（每条命令必须实际执行并记录输出，不得跳过）

## 1. 使用方式

每个波次必须按本清单执行测试并记录结果。测试结果必须写入对应波次验收记录，不得只在终端口头确认。

每条测试记录至少包含：

1. 命令。
2. 执行时间。
3. PASS / FAIL / SKIP。
4. 失败摘要。
5. 失败归因（代码回归 / 环境问题 / 测试数据不足 / 外部依赖）。
6. 是否阻塞合并。

所有命令在 `backend/` 目录下执行（除非另注）。

## 2. Wave 0 基线测试

执行前基线冻结：

```powershell
git status --short --branch
git log --oneline -8
go test ./...
go build ./...
docker compose config --quiet
```

验收要求：

1. `dev` 分支第二轮交付已合并，无未提交主链路改动。
2. 全量后端测试通过（含重跑容错，`cmd/rag-mcp-server` 偶发波动可重跑一次）。
3. 记录 API smoke baseline 输出（KB/Document/Retrieval/Evaluation/Governance 各至少一个端点）。
4. 记录旧包直引基线（供终验对比）：

```powershell
rg -n "internal/rag/(phase3|phase3admin|experiment|release|governance)" backend/api/handler/kb --glob "*.go"
rg -n "internal/rag/phase3" backend/internal/config --glob "*.go"
rg -n '"gorm.io/gorm"|"interview-agents/internal/(config|milvus|rag)' backend/internal/contexts/*/domain --glob "*.go"
```

## 3. Wave 1 休眠代码删除测试

### 3.1 前置核验

```powershell
rg -n "EvalExecutionService" backend --glob "*.go"
rg -n "milvus/evaluation" backend --glob "*.go"
```

验收要求：`EvalExecutionService` 零外部调用方；`milvus/evaluation` 仅被 `eval_execution.go` 引用（docs 目录的 markdown 引用不计）。

### 3.2 删除后测试

```powershell
go build ./internal/... ./api/...
go test ./internal/contexts/evaluation/...
go test ./internal/model/...
go test ./api/handler/kb -run Eval
go test ./...
go build ./...
```

### 3.3 Docker smoke

| Endpoint | 期望 |
| --- | --- |
| `GET /api/admin/kb/eval/datasets` | HTTP 200，datasets 列表结构不变。 |
| `GET /api/admin/kb/eval/runs` | HTTP 200，runs 列表结构不变。 |

验收要求：

1. `eval_execution.go` 与 `internal/milvus/evaluation` 已删除。
2. `kb_eval_case.go` / `kb_eval_run.go` 归属已明确（迁移或保留原因已记录）。
3. evaluation API response shape 不变。

## 4. Wave 2a governance 常量迁移测试

```powershell
go test ./internal/contexts/governance/...
go test ./api/handler/kb -run "Audit|Alerts|Strategy|Vector|Index"
go test ./api/handler/kb/...
go build ./...
```

### 4.1 Docker smoke

| Endpoint | 期望 |
| --- | --- |
| `GET /api/admin/kb/audit` | HTTP 200，audit 列表结构不变。 |
| `GET /api/admin/kb/alerts` | HTTP 200，alerts 结构不变。 |
| `GET /api/admin/kb/strategy/flags` | HTTP 200，flags 结构不变。 |
| `GET /api/admin/kb/vector/...` | HTTP 200，vector contract 结构不变。 |

验收要求：

1. 7 个 handler 文件不再 import `internal/rag/governance`。
2. action/metric/flag 常量已迁入 `contexts/governance/domain`。
3. API prefix 常量已迁入 `contexts/governance/interfaces`（不得在 domain）。

## 5. Wave 2b 补偿队列迁移测试

```powershell
go test ./internal/contexts/governance/... -run Compensation -race
go test ./internal/contexts/governance/...
go test ./api/handler/kb -run "Audit|Compensation"
go build ./...
```

验收要求：

1. 补偿队列已迁移为 `infrastructure` 层 struct 字段（路径 A），不再使用包级全局状态。
2. `-race` 并发测试通过。
3. `EnqueueCompensation` / `SnapshotCompensationTasks` / `ResetCompensationTasks` 行为不变。

## 6. Wave 3a phase3 引用方切换测试

### 6.1 config.go 重点验证

```powershell
go build ./internal/config/...
go test ./internal/config/...
```

### 6.2 全量验证

```powershell
go test ./internal/rag/phase3admin/...
go test ./api/ragrouter/...
go test ./api/handler/kb -run "Strategy|Insights"
go build ./...
```

验收要求：

1. `internal/config/config.go` 的 58 处 phase3 引用已全部切换为 `contexts/governance/domain` 常量。
2. `phase3admin/state.go` 内部对 phase3 的依赖已切换。
3. config↔flag 映射行为不变（config_rag_test 通过）。

## 7. Wave 3b phase3 删除测试

### 7.1 删除前引用扫描

```powershell
rg -n "internal/rag/phase3" backend --glob "*.go"
```

验收要求：除 phase3 包自身外无任何 import（docs markdown 不计）。

### 7.2 删除后测试

```powershell
go build ./...
go test ./...
```

### 7.3 路由常量验证

| Endpoint | 期望 |
| --- | --- |
| `GET /api/admin/kb/retrieve/audit/:request_id/debug` | HTTP 200 或 404，路由仍可解析。 |
| `GET /api/admin/kb/strategy/...` | HTTP 200，strategy 路由仍可解析。 |

验收要求：

1. `internal/rag/phase3` 已删除。
2. HTTP 路由常量已迁入 `api/ragrouter` 或 `contexts/governance/interfaces`（**不得在 domain**）。
3. `rg "rag/phase3" backend` 无匹配。

## 8. Wave 4 phase3admin 收口测试

```powershell
go test ./api/handler/kb -run "StrategyInsights|Strategy"
go test ./api/handler/kb/...
go test ./internal/contexts/governance/...
go build ./...
```

### 8.1 删除前引用扫描

```powershell
rg -n "internal/rag/phase3admin" backend --glob "*.go"
```

验收要求：除 phase3admin 包自身外，仅 `strategy_flag_adapter.go` 引用。

### 8.2 Docker smoke

| Endpoint | 期望 |
| --- | --- |
| `GET /api/admin/kb/strategy/flags` | HTTP 200，flags 结构不变。 |
| `GET /api/admin/kb/strategy/versions` | HTTP 200，versions 结构不变。 |
| strategy insights 端点 | HTTP 200，GetVersion 路径返回与 baseline 一致。 |

验收要求：

1. `handler_strategy_insights.go` 两处 `phase3admin.GetVersion` 直调已改为通过 `StrategyGovernanceService.GetVersion`。
2. `internal/rag/phase3admin` 已删除。

## 9. Wave 5a experiment 收口测试

```powershell
go test ./internal/contexts/retrieval/...
go test ./api/handler/kb -run Retrieve
go test ./api/handler/kb -run Experiment
go test ./api/handler/kb/...
go build ./...
```

### 9.1 Docker smoke + baseline diff

| Endpoint | 期望 |
| --- | --- |
| retrieve 请求 | HTTP 200，request_id / items / 状态字段不变。 |
| `GET /api/admin/kb/retrieve/audit` | HTTP 200，audit 结构不变。 |
| experiment 相关端点 | HTTP 200 或历史空数据语义。 |

验收要求：

1. `handler.go:924` `experiment.Decide` 直调已切换为 application 端口。
2. `knowledge_base_binding.go` 对 experiment 的引用已切换。
3. `handler_experiment_test.go` 不再直调 `experiment.Decide`。
4. retrieve audit baseline diff 无业务字段偏移。

## 10. Wave 5b release 收口测试

```powershell
go test ./internal/contexts/governance/...
go test ./api/handler/kb -run "Release|Retrieve"
go test ./api/handler/kb/...
go build ./...
```

### 10.1 Docker smoke（三接口必测）

| Endpoint | 期望 |
| --- | --- |
| `GET /api/admin/kb/release/status` | HTTP 200，release status 结构不变。 |
| `POST /api/admin/kb/release/rollback` | HTTP 200，rollback 结果结构不变。 |
| `POST /api/admin/kb/release/activate` | HTTP 200，activate 结果结构不变。 |
| retrieve 请求 | HTTP 200，release decision 字段不变。 |

验收要求：

1. `handler.go:907` `release.Decide` 直调已切换。
2. `handler.go:3702-3850` release handler 编排已迁入 governance application。
3. `handler.go:191` `release.RuntimeOverride` 类型引用已切换。
4. 三接口 response shape 与 baseline 一致。

## 11. Wave 5c semantic cache 端口抽象测试

### 11.1 逐文件验证（l2 → l3 → l5 → l6）

每切换一个文件后执行：

```powershell
go test ./api/handler/kb -run SemanticCache
go build ./...
```

### 11.2 全量验证

```powershell
go test ./api/handler/kb -run SemanticCache
go test ./api/handler/kb/...
go test ./internal/contexts/retrieval/...
go build ./...
```

### 11.3 Docker smoke

| Endpoint | 期望 |
| --- | --- |
| retrieve 请求（命中缓存） | HTTP 200，semantic_cache_hit=true，items 不变。 |
| retrieve 请求（未命中缓存） | HTTP 200，semantic_cache_hit=false，items 不变。 |

验收要求：

1. `semantic_cache_l2/l3/l5/l6` 四源文件不再 import `internal/rag/experiment` 或 `internal/rag/release`。
2. 对应测试文件已同步切换。
3. 缓存命中 / 未命中 / 回填行为不变。

## 12. Wave 5 收尾：删除 experiment / release 测试

### 12.1 删除前引用扫描

```powershell
rg -n "internal/rag/experiment" backend --glob "*.go"
rg -n "internal/rag/release" backend --glob "*.go"
```

验收要求：除 experiment / release 包自身外，仅对应 adapter 引用。

### 12.2 删除后测试

```powershell
go build ./...
go test ./...
rg "rag/experiment|rag/release" backend/api
```

验收要求：

1. `internal/rag/experiment`、`internal/rag/release` 已删除。
2. `rg "rag/experiment|rag/release" backend/api` 无匹配。

## 13. Wave 6 检索共享类型提取测试

```powershell
go test ./internal/contexts/retrieval/...
go test ./api/handler/kb -run Retrieve
go vet ./api/handler/kb
go build ./...
```

### 13.1 import 数对比

```powershell
rg -n "internal/milvus/retrieval" backend/api/handler/kb --glob "*.go"
```

验收要求：

1. `SearchMetrics`/`SearchResult`/`DebugTrace` 类型已定义在 `contexts/retrieval/application`。
2. handler 通过 `application/interfaces` 引用，对 `internal/milvus/retrieval` 的 import 数较 Wave 0 基线下降。
3. 未新建跨上下文 shared 包。

## 14. Wave 7 handler 最终瘦身测试

```powershell
go test ./api/handler/kb/...
go test ./internal/contexts/retrieval/...
go test ./...
go build ./...
```

### 14.1 Docker smoke

| Endpoint | 期望 |
| --- | --- |
| retrieve 请求 | HTTP 200，完整 response shape 不变。 |
| `GET /api/admin/kb/retrieve/audit` | HTTP 200，audit 结构不变。 |
| debug trace 查询 | HTTP 200 或 404，trace 字段不缺失。 |
| `GET /api/admin/kb/metrics/overview` | HTTP 200，metrics 字段不变。 |

验收要求：

1. annotation、evidence gate、debug trace 组装已迁入 `contexts/retrieval/application`。
2. handler 仅保留 HTTP 协议适配与 response mapping。
3. retrieve smoke 不回归。

## 15. Wave 8a rag-mcp-server 测试门控评估

```powershell
go test ./cmd/rag-mcp-server/... -short
go test ./cmd/rag-mcp-server/...
```

验收要求：

1. 评估是否加 `-tags=integration` 构建标签或环境变量门控，避免默认 `go test ./...` 触发重集成测试。
2. 此项不作为主链路阻塞项，但必须输出评估结论。

## 16. Wave 8 终验测试

### 16.1 全量编译与测试

```powershell
go build ./...
go test ./...
```

### 16.2 旧包直引归零验证

```powershell
rg -n "internal/rag/phase3" backend/api/handler/kb --glob "*.go"
rg -n "internal/rag/phase3admin" backend/api/handler/kb --glob "*.go"
rg -n "internal/rag/experiment" backend/api/handler/kb --glob "*.go"
rg -n "internal/rag/release" backend/api/handler/kb --glob "*.go"
rg -n "internal/rag/governance" backend/api/handler/kb --glob "*.go"
rg -n "internal/rag/phase3" backend/internal/config --glob "*.go"
rg -n '"gorm.io/gorm"|"interview-agents/internal/(config|milvus|rag)' backend/internal/contexts/*/domain --glob "*.go"
```

验收要求：以上 7 条命令全部无匹配（旧包直引归零，domain 纯净）。

### 16.3 旧包删除确认

```powershell
# 确认已删除
Test-Path backend/internal/rag/phase3
Test-Path backend/internal/rag/phase3admin
Test-Path backend/internal/rag/experiment
Test-Path backend/internal/rag/release
Test-Path backend/internal/rag/governance
Test-Path backend/internal/milvus/evaluation
Test-Path backend/internal/service/kb/eval_execution.go
```

验收要求：以上全部返回 False（已删除）。`internal/ragqueue` 保留（True）。

### 16.4 Docker 核心服务

```powershell
docker compose config --quiet
docker compose up -d mysql redis milvus rag-server rag-admin
docker compose ps
```

验收要求：mysql / redis / milvus / rag-server / rag-admin 全部 healthy。

### 16.5 API smoke 全覆盖

| 领域 | Endpoint | 期望 |
| --- | --- | --- |
| Health | `GET /healthz` | 200，`status` 字段。 |
| KB | `GET /api/admin/kb/bases` | 200，`code/message/data`。 |
| KB | `GET /api/admin/kb/dashboard/stats` | 200，统计字段不变。 |
| Document | `GET /api/admin/kb/documents?kb_id=1` | 200，文档列表结构不变。 |
| Retrieval | `GET /api/admin/kb/retrieve/audit` | 200，audit 结构不变。 |
| Retrieval | `GET /api/admin/kb/metrics/overview` | 200，metrics 字段不变。 |
| Evaluation | `GET /api/admin/kb/eval/datasets` | 200，datasets 结构不变。 |
| Evaluation | `GET /api/admin/kb/eval/runs` | 200，runs 结构不变。 |
| Governance | `GET /api/admin/kb/governance/gates` | 200，gates 结构不变。 |
| Governance | `GET /api/admin/kb/governance/gate` | 200，gate 结构不变。 |
| Governance | `GET /api/admin/kb/strategy/flags` | 200，flags 结构不变。 |
| Governance | `GET /api/admin/kb/phase4/acceptance` | 200，兼容字段不变。 |

验收要求：全部 200，response shape 与 Wave 0 baseline 对比无未授权结构性变化。

## 17. 禁止通过条件

出现以下情况不得宣告第三轮通过：

1. 未执行 `go test ./...`。
2. 未执行 `go build ./...`。
3. 旧包直引归零验证任一条有匹配。
4. Docker Compose 无法解析或核心服务不 healthy。
5. API response shape 出现未授权变更。
6. domain 层（`contexts/*/domain`）引入基础设施依赖（gorm/config/milvus/rag）。
7. 旧包删除与引用切换在同一提交。
8. HTTP 路由常量被放入 domain 层。
9. P0/P1 问题未关闭。
10. 第二轮验收报告 §8 的 P2/P3 项未逐条归属或关闭。
11. `internal/ragqueue` 被误删。
