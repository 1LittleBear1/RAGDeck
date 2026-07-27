# 第一轮 DDD 重构集中验收方案（Codex）

> 状态：验收方案  
> 适用分支：`dev`  
> 适用范围：第一轮 DDD 迁移合并后的集中验收  
> 关联文档：`00-04` 各上下文 `*-codex.md`、迁移执行约束、迁移测试清单，以及 `05-多Agent并发执行步骤-codex.md`

## 1. 验收目标

第一轮 DDD 重构已经将 Evaluation、Document、Retrieval、KB、Governance 五个上下文合并到 `dev`。本次验收的目标不是继续扩大重构范围，而是确认第一轮迁移在真实工程状态下可编译、可测试、可部署、可回归，并为第二轮计划提供事实依据。

验收完成后必须能回答以下问题：

1. 五个上下文的分层边界是否符合第一轮约束。
2. 旧入口、HTTP API、数据库结构和对外 wire value 是否保持兼容。
3. 单元测试、包级回归、全量后端测试是否通过，失败项是否有明确归因。
4. Docker Compose 环境是否能启动核心服务并完成主链路 smoke test。
5. 第二轮应该继续 DDD 深化，还是先处理测试、部署、兼容层清理等稳定性问题。

## 2. 验收原则

1. 只验收第一轮结果，不在本轮引入新的业务重构。
2. 不修改 HTTP API 契约，不修改数据库表结构，不修改线上数据格式。
3. 不通过删除、跳过、弱化测试来让验收通过。
4. `go build ./...` 不能替代 `go test`。
5. 真实部署验收中发现的问题必须记录，不允许用“本地单测通过”覆盖。
6. 所有失败项必须标记归因：第一轮回归、历史既有问题、环境缺失、外部依赖不可用、测试数据不足。
7. 第二轮计划必须基于本次验收结论，不在验收完成前继续扩大 DDD 迁移范围。

## 3. 验收产物

本方案执行后建议输出以下材料：

1. `06-第一轮DDD重构集中验收报告-codex.md`
   - 记录每项验收命令、执行时间、结果、失败原因和处理建议。
2. Docker 启动记录
   - `docker compose config` 结果。
   - 核心容器健康状态。
   - 关键 API smoke test 结果。
3. 问题清单
   - P0/P1/P2/P3 分级。
   - 是否阻塞第二轮计划。
4. 第二轮建议输入
   - 可继续深化的上下文。
   - 必须先修复的兼容、部署或测试问题。

## 4. 阶段一：基线与环境检查

### 4.1 Git 状态

执行：

```powershell
git status --short --branch
git log --oneline -8
```

验收要求：

1. 当前分支为 `dev`。
2. 第一轮相关提交已经合并到 `dev`。
3. 工作区未提交变更必须记录；如果与验收无关，不得在验收中回滚。

### 4.2 文档完整性

检查文件：

```text
gaoerDocs/dev-ddd-refactor/00-Evaluation上下文DDD迁移实施计划-codex.md
gaoerDocs/dev-ddd-refactor/01-Document上下文DDD迁移实施计划-codex.md
gaoerDocs/dev-ddd-refactor/02-Retrieval上下文DDD迁移实施计划-codex.md
gaoerDocs/dev-ddd-refactor/03-KB上下文DDD迁移实施计划-codex.md
gaoerDocs/dev-ddd-refactor/04-Governance上下文DDD迁移实施计划-codex.md
gaoerDocs/dev-ddd-refactor/00-Evaluation迁移执行约束.md
gaoerDocs/dev-ddd-refactor/01-Document迁移执行约束.md
gaoerDocs/dev-ddd-refactor/02-Retrieval迁移执行约束.md
gaoerDocs/dev-ddd-refactor/03-KB迁移执行约束.md
gaoerDocs/dev-ddd-refactor/04-Governance迁移执行约束.md
gaoerDocs/dev-ddd-refactor/00-Evaluation迁移测试清单.md
gaoerDocs/dev-ddd-refactor/01-Document迁移测试清单.md
gaoerDocs/dev-ddd-refactor/02-Retrieval迁移测试清单.md
gaoerDocs/dev-ddd-refactor/03-KB迁移测试清单.md
gaoerDocs/dev-ddd-refactor/04-Governance迁移测试清单.md
gaoerDocs/dev-ddd-refactor/05-多Agent并发执行步骤-codex.md
```

验收要求：

1. `*-codex.md` 是第一优先执行依据。
2. 每个上下文都有执行约束和测试清单。
3. 如果文档与代码事实冲突，以 `dev` 当前代码为准，并在报告中记录文档偏差。

### 4.3 Docker 环境准备

当前仓库根目录存在 `.env.example` 和 `.env_bak`，但 Docker Compose 默认引用 `.env`。验收前必须确认 `.env` 的来源和敏感信息处理方式。

执行：

```powershell
Get-ChildItem -Force | Where-Object { $_.Name -like '.env*' }
docker compose config --quiet
```

验收要求：

1. 如果缺少 `.env`，记录为环境准备问题，不直接判定业务代码失败。
2. `.env` 可以从 `.env.example` 复制后按本地真实依赖补齐，但不得提交真实密钥。
3. `docker compose config --quiet` 必须通过后，才能进入 Docker 启动验收。

## 5. 阶段二：DDD 分层边界检查

### 5.1 通用边界规则

检查五个上下文：

```text
backend/internal/contexts/evaluation
backend/internal/contexts/document
backend/internal/contexts/retrieval
backend/internal/contexts/kb
backend/internal/contexts/governance
```

验收要求：

1. `domain` 不依赖 GORM、Hertz、Milvus SDK、Redis SDK、全局配置、HTTP 请求对象。
2. `application` 编排用例，不直接持有 HTTP handler 逻辑。
3. `infrastructure` 承接数据库、Milvus、Redis、parser、外部服务等实现细节。
4. handler 层继续作为适配层，不重新承载已下沉的领域规则。
5. 旧包如 `internal/milvus/*`、`internal/rag/*`、`internal/ragqueue/*`、`api/handler/kb` 仍可编译，兼容入口未被强行删除。

建议检查命令：

```powershell
rg -n "gorm|hertz|app.RequestContext|milvus|redis|config.Global|\\*config.Config" backend/internal/contexts/*/domain
rg -n "map\\[string\\]interface\\{}|map\\[string\\]any" backend/internal/contexts/*/domain
rg -n "go .*\\(" backend/api/handler/kb backend/internal/contexts/*/application
```

通过标准：

1. 命中项需要人工判读；测试辅助代码或纯字符串不一定违规。
2. domain 仓储接口不得把基础设施更新语义泄漏为 `map[string]interface{}`。
3. Evaluation 异步执行入口应位于 application 服务，而不是 handler 直接启动核心业务 goroutine。

### 5.2 上下文专项检查

| 上下文 | 重点验收项 |
| --- | --- |
| Evaluation | 状态值沿用 `pending/running/succeeded/failed/canceled`；评估 runner、report、dataset 兼容旧入口；handler eval 测试通过。 |
| Document | ingest 用例边界清晰；parser、cleaner、chunking、ragqueue 兼容；上传与消费链路不改变 API。 |
| Retrieval | `/api/kb/retrieve`、`/api/admin/kb/retrieve`、`/api/handler/rag`、MCP 路径兼容；检索策略和 debug trace 不回退。 |
| KB | tenant 隔离、知识库生命周期、handler 契约、ragqueue 协作保持稳定；不把所有上下文重新塞回 KB。 |
| Governance | phase wire value、feature flags、gate/release/experiment/index switch 兼容；不得暗示内存态已解决多实例持久化。 |

## 6. 阶段三：自动化测试验收

### 6.1 上下文测试

按各测试清单执行最终测试，建议顺序如下。

Evaluation：

```powershell
go test ./internal/contexts/evaluation/...
go test ./internal/milvus/evaluation/...
go test ./internal/service/kb/...
go test ./api/handler/kb -run Eval
go test ./api/handler/kb/...
```

Document：

```powershell
go test ./internal/contexts/document/...
go test ./internal/documentparser/...
go test ./internal/milvus/chunking/... ./internal/milvus/splitter/... ./internal/milvus/chunkmeta/...
go test ./internal/parserprovider/...
go test ./internal/cleaner/...
go test ./internal/ragqueue/...
go test ./api/handler/kb/...
```

Retrieval：

```powershell
go test ./internal/contexts/retrieval/...
go test ./internal/milvus/retrieval/...
go test ./api/handler/kb -run Retrieve
go test ./api/handler/rag/...
go test ./internal/mcp/...
go test ./internal/cache/...
```

KB：

```powershell
go test ./internal/contexts/kb/...
go test ./api/handler/kb/...
go test ./internal/model/...
go test ./internal/ragqueue/...
go test ./internal/milvus/...
```

Governance：

```powershell
go test ./internal/contexts/governance/...
go test ./internal/rag/...
go test ./internal/config/...
go test ./api/handler/kb/...
go test ./api/handler/kb -run Retrieve
```

### 6.2 全量后端测试

执行：

```powershell
go test ./...
go build ./...
```

验收要求：

1. 全量测试通过则进入 Docker 验收。
2. 如果失败，必须记录失败包、失败用例、错误摘要和初步归因。
3. 与第一轮无关的历史失败可以登记为既有问题，但必须有证据支持。
4. 第一轮引入的失败必须在进入第二轮前修复。

### 6.3 前端与管理台回归

如果本地 Node 依赖可用，执行：

```powershell
cd admin
npm test -- --run
npm run build
```

验收要求：

1. 管理台构建不因 API 类型、路由或响应结构变化失败。
2. 与 RAG 管理、知识库、检索、评估、治理相关的页面测试通过。
3. 如果依赖缺失或环境不可用，记录为环境问题，不替代后端验收。

## 7. 阶段四：Docker 真实部署验收

### 7.1 Compose 配置验收

执行：

```powershell
docker compose config --quiet
docker compose config
```

验收要求：

1. Compose 文件可解析。
2. `.env`、端口、volume、网络配置明确。
3. `rag-server`、`mysql`、`redis`、`milvus`、`rag-admin` 是最低验收服务。
4. `parser-provider`、`docling-serve` 可按 parser profile 单独验收。
5. `cross-encoder` 如果缺少本地模型或镜像构建依赖，应记录为受限项，不阻塞基础 DDD 验收，但阻塞高级 rerank 实测。

### 7.2 核心服务启动

执行：

```powershell
docker compose up -d mysql redis milvus rag-server rag-admin
docker compose ps
docker compose logs --tail=200 rag-server
```

验收要求：

1. `mysql`、`redis`、`milvus` 健康检查通过。
2. `rag-server` 启动成功，未出现 migration、配置、依赖注入、路由注册 panic。
3. `rag-admin` 可启动并代理到 `rag-server`。
4. 服务启动失败时，优先区分配置问题、镜像构建问题、运行时业务回归。

### 7.3 可选完整链路启动

如需验收文档解析和高级 rerank：

```powershell
docker compose --profile parser up -d
docker compose up -d cross-encoder rag-mcp-server
docker compose ps
```

验收要求：

1. parser profile 可启动，`DOCUMENT_PARSER_ENDPOINT` 指向容器网络内的 parser-provider。
2. MCP server 健康检查通过。
3. cross-encoder 模型路径、构建依赖和健康检查结果记录清楚。

## 8. 阶段五：API 与业务 smoke test

### 8.1 健康检查

执行方式以当前服务实际路由为准，优先检查：

```powershell
curl http://localhost:8899/healthz
curl http://localhost:8898/healthz
curl http://localhost:3003
```

验收要求：

1. 后端健康检查成功。
2. 管理台首页可访问。
3. MCP 如启用，健康检查成功。

### 8.2 核心 API 契约

至少覆盖：

| 领域 | smoke test |
| --- | --- |
| KB | 创建或读取知识库、tenant 隔离检查、知识库详情接口。 |
| Document | 上传或导入测试文档，触发 ingest，确认 ragqueue 消费不 panic。 |
| Retrieval | 调用 `/api/kb/retrieve` 或 `/api/admin/kb/retrieve`，确认结果结构和 debug trace。 |
| Evaluation | 查询 datasets/runs，能创建或读取评估运行；如果测试数据可用，触发一次小规模 run。 |
| Governance | 查询 flags/gate/phase 相关接口，确认 wire value 未变化。 |

验收要求：

1. 请求参数和响应结构与第一轮前保持兼容。
2. 失败响应格式不因 handler 变薄而变化。
3. 审计日志、debug trace、metrics 相关字段未出现明显缺失。

## 9. 阶段六：验收结论分级

### 9.1 问题分级

| 级别 | 定义 | 处理方式 |
| --- | --- | --- |
| P0 | 服务无法编译、无法启动、核心 API 契约破坏、数据结构不兼容。 | 阻塞第二轮，立即修复。 |
| P1 | 主链路失败，如 ingest/retrieve/eval/gate 关键流程不可用。 | 阻塞第二轮，修复后重跑相关验收。 |
| P2 | 非核心链路失败、可降级外部依赖、测试数据不足导致无法完整验证。 | 可进入第二轮计划，但必须建跟踪项。 |
| P3 | 文档偏差、日志噪声、局部可观测性不足、开发体验问题。 | 不阻塞第二轮，但建议纳入整理清单。 |

### 9.2 通过条件

第一轮集中验收通过必须满足：

1. 五个上下文关键包测试通过，或失败项被证明为历史既有问题。
2. `go test ./...` 和 `go build ./...` 至少完成一次并记录结果。
3. Docker Compose 配置可解析。
4. 最低核心服务可启动：`mysql`、`redis`、`milvus`、`rag-server`、`rag-admin`。
5. Retrieval、Document ingest、Evaluation 查询、Governance flags/gate、KB tenant 隔离至少完成 smoke test 或记录明确阻塞原因。
6. 没有 P0/P1 未关闭问题。

### 9.3 禁止通过条件

出现以下情况不得宣告验收通过：

1. 未运行测试，仅凭编译通过。
2. 删除或跳过既有测试后通过。
3. Docker 无法解析或核心服务无法启动，且未给出明确环境归因。
4. HTTP API 契约、数据库结构或 wire value 被修改。
5. domain 层引入基础设施依赖且未整改。
6. 第一轮引入的 P0/P1 问题仍未修复。

## 10. 第二轮决策门槛

集中验收完成后，按以下规则决定下一步。

### 10.1 可以继续第二轮 DDD 深化

满足：

1. 无 P0/P1。
2. 全量后端测试和核心 Docker smoke test 通过。
3. 旧兼容入口风险清楚。
4. 第二轮范围可以基于问题清单明确拆分。

建议第二轮方向：

1. 清理可安全删除的旧兼容层。
2. 继续瘦身 handler。
3. 收敛跨上下文调用，补防腐层。
4. 将高价值领域规则从旧包迁入新上下文。

### 10.2 应先做稳定性专项

出现任一情况：

1. Docker 启动失败且原因涉及应用配置、初始化或依赖注入。
2. `go test ./...` 失败且无法证明是历史问题。
3. ingest/retrieve/eval 任一主链路 smoke test 不稳定。
4. 外部依赖、测试数据、`.env`、本地模型等环境问题使真实验收不可复现。

建议专项方向：

1. Docker 本地验收环境固化。
2. 测试数据和 smoke test 脚本化。
3. CI 测试分层。
4. 第一轮回归问题修复。

## 11. 建议执行顺序

1. 建立验收报告文件。
2. 执行 Git、文档、`.env`、Compose 配置检查。
3. 执行 DDD 边界静态检查。
4. 按上下文运行测试。
5. 运行全量 `go test ./...` 和 `go build ./...`。
6. 启动 Docker 最低核心服务。
7. 执行 API smoke test。
8. 整理 P0/P1/P2/P3 问题。
9. 给出第二轮计划建议。

## 12. 验收报告模板

```markdown
# 第一轮 DDD 重构集中验收报告（Codex）

> 执行日期：
> 分支：
> 提交：
> 执行人：

## 1. 总结

- 结论：PASS / CONDITIONAL PASS / FAIL
- 是否允许进入第二轮：
- 阻塞问题：

## 2. 环境

- OS：
- Go：
- Node：
- Docker：
- Compose：
- `.env` 来源：

## 3. 测试结果

| 项目 | 命令 | 结果 | 备注 |
| --- | --- | --- | --- |
| Evaluation | `go test ./internal/contexts/evaluation/...` |  |  |
| Document | `go test ./internal/contexts/document/...` |  |  |
| Retrieval | `go test ./internal/contexts/retrieval/...` |  |  |
| KB | `go test ./internal/contexts/kb/...` |  |  |
| Governance | `go test ./internal/contexts/governance/...` |  |  |
| 全量测试 | `go test ./...` |  |  |
| 全量构建 | `go build ./...` |  |  |

## 4. Docker 验收

| 项目 | 结果 | 备注 |
| --- | --- | --- |
| `docker compose config --quiet` |  |  |
| 核心服务启动 |  |  |
| `rag-server` logs |  |  |
| `rag-admin` 可访问 |  |  |

## 5. Smoke Test

| 领域 | 结果 | 备注 |
| --- | --- | --- |
| KB |  |  |
| Document |  |  |
| Retrieval |  |  |
| Evaluation |  |  |
| Governance |  |  |

## 6. 问题清单

| 级别 | 问题 | 归因 | 是否阻塞 | 建议 |
| --- | --- | --- | --- | --- |

## 7. 第二轮建议

- 建议路径：
- 先决条件：
- 不建议纳入第二轮的事项：
```

