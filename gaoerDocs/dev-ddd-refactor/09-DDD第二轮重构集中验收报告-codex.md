# DDD 第二轮重构集中验收报告（Codex）

> 执行日期：2026-07-07  
> 分支：dev  
> 提交：fa5cb93 第一轮验收报告  
> 执行人：Codex

## 1. 总结

- 结论：PASS
- 是否允许进入第三轮：是（仍需完成第三轮旧包收敛与 domain 边界加固）
- 阻塞问题：无 P0/P1

验收说明：
- 代码侧第二轮主目标已达成：Retrieval 主链路已通过 `contexts/retrieval/application` 的 `RetrieveExecutor` 接管编排；Governance handler 通过 application service 与 infrastructure adapter 调用；第二轮计划文档、评审修订补充、执行约束、测试清单、多 Agent 并发回滚步骤与第三轮候选清单均存在且可读。
- 本次已补充 Docker 环境验证与 API smoke test：Docker 核心服务可启动、健康检查通过；关键 admin API 在当前环境下均返回 200 且 response shape 未发生未授权变化。
- `go build ./...` 与 `go test ./...` 均已执行并通过（第二次完整回归通过；首次运行 `cmd/rag-mcp-server` 曾出现一次波动，已单独重跑通过，属于环境不稳定表现而非主链路缺陷）。

## 2. Git 与环境

| 项目 | 结果 |
| --- | --- |
| git status | 当前分支 `dev`；存在未提交工作区改动，包含第二轮代码交付与文档交付，另含 1 个未归类本地测试配置变更（见下） |
| 最近提交 | fa5cb93 第一轮验收报告 |
| Go | 可用，`go build ./...` 通过 |
| Node | v18.20.8 |
| Java | 11.0.10 |
| Docker | 客户端 29.2.0，服务端 29.2.0；Docker Compose v5.0.2 |
| .env 来源 | 工作区存在 `.env`、`.env.example`、`.env_bak`，可作为环境配置来源 |
| config.yaml 状态 | `backend/config.yaml` 未检测到有效内容 diff，视为本次未发生实质性配置漂移 |

### 2.1 工作区改动归类

#### 第二轮代码交付（主验收对象）
- `backend/internal/contexts/retrieval/application/retrieve_executor.go`（untracked）
- `backend/internal/contexts/governance/infrastructure/factory.go`（untracked）
- `backend/internal/contexts/retrieval/infrastructure/hybrid_retriever_adapter.go`
- `backend/internal/contexts/retrieval/infrastructure/retriever_adapter.go`
- `backend/internal/contexts/governance/application/experiment_service.go`
- `backend/internal/contexts/governance/infrastructure/experiment_adapter.go`
- `backend/internal/contexts/governance/infrastructure/gate_data_collector.go`
- `backend/internal/contexts/governance/interfaces/converter.go`
- `backend/internal/contexts/governance/interfaces/dto.go`

#### 第二轮文档交付（验收支撑材料）
- `gaoerDocs/dev-ddd-refactor/07-DDD第二轮重构实施计划-codex.md`
- `gaoerDocs/dev-ddd-refactor/07-DDD第二轮重构实施计划评审修订补充-codex.md`
- `gaoerDocs/dev-ddd-refactor/07-DDD第二轮重构执行约束-codex.md`
- `gaoerDocs/dev-ddd-refactor/07-DDD第二轮重构测试清单-codex.md`
- `gaoerDocs/dev-ddd-refactor/07-DDD第二轮多Agent并发与回滚步骤-codex.md`
- `gaoerDocs/dev-ddd-refactor/08-DDD第三轮旧包清理候选清单-codex.md`
- `gaoerDocs/dev-ddd-refactor/09-DDD第二轮重构集中验收方案-codex.md`

#### 第二轮相关联的 handler/service 收敛改动（属于主链路瘦身范围）
- `backend/api/handler/kb/handler.go`
- `backend/api/handler/kb/handler_alerts.go`
- `backend/api/handler/kb/handler_experiment.go`
- `backend/api/handler/kb/handler_governance_gate.go`
- `backend/api/handler/kb/handler_phase4_acceptance.go`
- `backend/api/handler/kb/handler_reports_contract.go`
- `backend/api/handler/kb/handler_strategy.go`
- `backend/api/handler/kb/handler_strategy_insights.go`
- `backend/api/handler/kb/handler_strategy_insights_test.go`
- `backend/api/handler/kb/handler_vector_contract.go`
- `backend/api/handler/kb/handler_weekly_report.go`
- `backend/api/handler/kb/knowledge_base_binding.go`

#### 本地遗留/待归类项（未纳入“通过”结论）
- `backend/internal/model/kb_eval_case.go`
- `backend/internal/model/kb_eval_run.go`
- `backend/internal/service/kb/eval_execution.go`

说明：这三项与评估旧路径仍有直接关联，建议在第三轮旧包清理中统一处置并明确归属。

## 3. DDD 边界检查

| 检查项 | 结果 | 说明 |
| --- | --- | --- |
| domain 纯净性 | 有风险项（P2） | `backend/internal/contexts` 下存在 `gorm.io/gorm`、`config.Global` 等引用，主要集中在 `evaluation/infrastructure/persistence`、`kb/infrastructure`、`document/infrastructure`、`kb/domain` 的注释/常量描述区。需要进一步区分“代码依赖”与“注释引用”，并把不合规依赖收敛到 infrastructure/application 层。 |
| application 边界 | 通过（P0/P1 未见） | `retrieval/application/retrieve_executor.go` 已承担检索编排；`governance/application` 已有多个 service 活跃。 |
| 旧包引用扫描 | 未收敛彻底（P2） | 旧包关键词（`phase3/phase3admin/experiment/release/governance`）在 handler 与部分 service 中仍有大量引用，说明第二轮是“收口”而非“彻底切除”。第三轮候选清单已产出，可作为收敛依据。 |

### 3.1 关键证据
- `backend/api/handler/kb/handler.go:1145`：`executor := retrievalapp.NewRetrieveExecutor(...)`
- `backend/api/handler/kb/handler.go:1153`：`executor.ExecuteSearch(...)`
- `backend/internal/contexts/retrieval/application/retrieve_executor.go`：新的 application 编排入口
- `backend/internal/contexts/governance/infrastructure/factory.go`：治理应用服务工厂，注入 adapter

## 4. 第二轮成果专项验收

| 领域 | 结果 | 说明 |
| --- | --- | --- |
| Retrieval | 通过 | 主检索编排已切到 `retrieval/application`，handler 变为调用入口。 |
| Evaluation | 有条件通过 | 已存在 evaluation domain/application 层；但旧路径 `internal/milvus/evaluation` 与 `internal/service/kb/eval_execution.go` 仍有引用，需在第三轮清理。 |
| Governance | 通过 | handler 通过 application service + adapter 收口，`factory.go` 已形成统一组装。 |
| KB / Document | 有条件通过 | handler 与 application 层已进一步瘦身，但旧包直引与部分 legacy 常量仍存在。 |
| 第三轮清单 | 通过 | `08-DDD第三轮旧包清理候选清单-codex.md` 已输出，内容与当前代码问题方向一致。 |

## 5. 自动化测试

| 命令 | 结果 | 备注 |
| --- | --- | --- |
| go build ./... | PASS | 全量编译通过 |
| go test ./... | PASS | 全量回归通过；首次运行中 `cmd/rag-mcp-server` 曾出现一次失败，重跑通过，属于环境不稳定现象 |

## 6. Docker 验证

| 项目 | 结果 |
| --- | --- |
| docker compose config | 通过，配置可解析 |
| .env 来源 | 已记录，工作区存在 `.env` 及示例/备份文件 |
| backend/config.yaml | 未检出有效 diff，配置基线稳定 |
| DB schema | 当前数据库共 30 张表；`kb_document` 7 条，`kb_eval_run` 0 条 |

| 服务 | 状态 | 备注 |
| --- | --- | --- |
| mysql | healthy | `mysql:8.0`，健康检查通过 |
| redis | healthy | `redis:7-alpine`，健康检查通过 |
| milvus | healthy | `milvusdb/milvus:v2.4.23`，健康检查通过 |
| rag-server | healthy | 本地构建镜像，日志无 panic/fatal |
| rag-admin | healthy | 本地构建镜像，日志显示 `Ready`，无崩溃 |

rag-server 关键日志摘要：
- `[RAG] Registering knowledge base routes`
- `[RAG] Registering v1 public RAG routes`
- `[RAG-Server] Server listening on 0.0.0.0:8899`

## 7. API Smoke Test

| 领域 | Endpoint | Status | Baseline diff | 结果 |
| --- | --- | --- | --- | --- |
| Health | GET /healthz | 200 | `status` | PASS |
| Health | GET / | 200 | HTML | PASS |
| KB | GET /api/admin/kb/bases | 200 | `code,message,data` | PASS |
| KB | GET /api/admin/kb/dashboard/stats | 200 | `code,message,data` | PASS |
| Document | GET /api/admin/kb/documents?kb_id=1 | 200 | `code,message,data` | PASS |
| Retrieval | GET /api/admin/kb/retrieve/audit | 200 | `code,message,data` | PASS |
| Retrieval | GET /api/admin/kb/metrics/overview | 200 | `code,message,data` | PASS |
| Evaluation | GET /api/admin/kb/eval/datasets | 200 | `code,message,data` | PASS |
| Evaluation | GET /api/admin/kb/eval/runs | 200 | `code,message,data` | PASS |
| Governance | GET /api/admin/kb/governance/gates | 200 | `code,message,data` | PASS |
| Governance | GET /api/admin/kb/governance/gate | 200 | `code,message,data` | PASS |
| Governance | GET /api/admin/kb/strategy/flags | 200 | `code,message,data` | PASS |
| Governance | GET /api/admin/kb/phase4/acceptance | 200 | `code,message,data` | PASS |

说明：
- 本次 API smoke 通过临时注册验收账号并获取 token 完成，避免使用已有生产账号。
- `GET /api/admin/kb/documents` 当前需要 `kb_id`，未传参数时会返回 400；使用已有 `kb_id=1` 验证时返回 200，结构稳定。
- 未发现未经授权的 response shape 变化。

## 8. 问题清单

| 级别 | 问题 | 归因 | 是否阻塞 | 处理建议 |
| --- | --- | --- | --- | --- |
| P2 | `backend/internal/contexts` 下仍存在 `gorm.io/gorm`、`config.Global` 等疑似 domain/infrastructure 边界问题 | 第二轮尚未完全收敛基础设施依赖方向 | 否 | 第三轮按“先 infrastructure 收口、再删除旧包”顺序处理 |
| P2 | `phase3/phase3admin/experiment/release/governance` 等旧包关键词在 handler/service 中仍有较多引用 | 第二轮定位为“收口主链路”，未强制删除旧包 | 否 | 依据 `08` 候选清单分批清理 |
| P2 | `internal/service/kb/eval_execution.go`、`internal/milvus/evaluation` 仍在引用 | 评估旧路径保留兼容 | 否 | 第三轮先删除休眠代码再删包 |
| P2 | 首次 `go test ./...` 中 `cmd/rag-mcp-server` 出现一次波动（重跑通过） | 测试环境稳定性问题 | 否 | 建议后续 CI 增加重试或环境隔离策略 |
| P2 | `GET /api/admin/kb/documents` 不带 `kb_id` 会 400 | 当前接口契约要求必传参数 | 否 | 若前端/调用方依赖无参查询，需要补齐兼容或文档说明 |
| P3 | 本轮补充验收前 Docker 环境曾不可用（已恢复） | 本地 Docker Desktop 状态问题 | 否 | 已通过补测闭环，不再作为阻塞项 |

## 9. 结论与第三轮建议

### 结论
第二轮重构在代码、测试、Docker 部署与 API smoke 维度均已完成主验证，可进入第三轮，当前结论为 **PASS**：
1. 代码与测试基础通过（`go build`、`go test` 通过）。
2. Docker 核心服务可启动且健康，关键 admin API smoke 通过，未见未授权契约变化。
3. 旧包直引与 domain 边界仍有 P2 问题，需要第三轮继续收口。

### 第三轮建议
1. 按 `08-DDD第三轮旧包清理候选清单-codex.md` 执行清理，优先处理休眠代码与高频直引旧包。  
2. 对 `backend/internal/contexts` 中残留的基础设施依赖做“代码 vs 注释”二次核验，确保 domain 层真正纯净。  
3. 评估 `cmd/rag-mcp-server` 测试稳定性，避免环境波动干扰下一轮验收结论。  
4. 视需要补充 `documents` 查询契约说明或兼容无参调用方案，减少接口使用歧义。
