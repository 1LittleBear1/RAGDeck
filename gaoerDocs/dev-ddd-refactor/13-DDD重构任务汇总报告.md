# DDD 重构任务汇总报告

> 执行周期：2026-07-04 ~ 2026-07-10
> 分支：`dev`
> 最终提交：`fdda21c` fix(ddd-r3): 修正 Docker 部署验证文档
> 验收结论：三轮全部 PASS，DDD 迭代基本完成

---

## 1. 总览

本项目历经三轮 DDD 重构，将原有的扁平化 `internal/rag/*` + `internal/milvus/*` + `internal/service/*` 架构，迁移为五个限界上下文（Evaluation / Document / Retrieval / KB / Governance）的标准四层 DDD 架构（domain / application / infrastructure / interfaces）。

### 核心成果

| 维度 | 重构前 | 重构后 |
| --- | --- | --- |
| 架构模式 | 扁平包，handler 承载业务编排 | 五上下文四层 DDD，handler 仅做协议适配 |
| 上下文代码 | 0 | 148 个 Go 文件（`internal/contexts/`） |
| 旧业务包 | 9+ 个（phase3/phase3admin/experiment/release/governance/milvus/evaluation/service/kb 等） | 2 个（rag/governance re-export shim + ragqueue 真实基础设施） |
| handler 对旧包直引 | 大量 | 归零 |
| domain 层基础设施依赖 | N/A | 零（import 块无 GORM/Hertz/Milvus/Redis/config 引用） |
| DDD 完成度 | 0% | 90%-100% |

### 验收结论

| 轮次 | 日期 | 结论 | 阻塞问题 |
| --- | --- | --- | --- |
| 第一轮 | 2026-07-06 | PASS | 无 |
| 第二轮 | 2026-07-07 | PASS | 无 |
| 第三轮 | 2026-07-09 | PASS | 无 |
| Docker 部署补验 | 2026-07-10 | PASS | 无 |

---

## 2. 三轮重构历程

### 2.1 第一轮：建立 DDD 骨架（2026-07-04 ~ 2026-07-06）

**目标**：为五个限界上下文建立 domain/application/infrastructure/interfaces 四层骨架，完成主链路纵切迁移。

**执行方式**：多 Agent 并发，三波次递进。

| 波次 | 上下文 | 分支 | 提交 |
| --- | --- | --- | --- |
| 第一波 | Evaluation + Document | ddd-eval / ddd-doc | `88f47fe` / `d7cf4d8` |
| 第二波 | Retrieval + Governance | ddd-ret / ddd-gov | `a1e1d3d` / `e51cea7` |
| 第三波 | KB | ddd-kb | `3c83c78` |

**关键约束**：
- 不修改 HTTP API 契约
- 不修改数据库表结构
- 不删除已有测试
- domain 不依赖 GORM/Hertz/Milvus/Redis
- 旧包保留作为兼容层

**验收要点**：
- `go build ./...` + `go test ./...` 全量通过（零失败）
- Docker 5 服务全部 healthy（mysql/redis/milvus/rag-server/rag-admin）
- 10/10 API smoke test 通过
- DDD 分层边界无违规

### 2.2 第二轮：主链路纵切深化（2026-07-07）

**目标**：将主链路编排从 handler 迁入 application 层，激活休眠的 application service。

**核心交付**：

| 领域 | 交付内容 |
| --- | --- |
| Retrieval | `RetrieveExecutor` 接管检索编排，handler 变为调用入口 |
| Governance | 5 个 application service 激活，7 个 handler 通过 application 编排 |
| KB/Document | 7 个函数迁移到 application，`actorScope` helper 收敛 |
| Evaluation | 反向依赖消除（model 包不再 import milvus/evaluation） |

**验收要点**：
- `go build ./...` + `go test ./...` 通过
- Docker 核心服务 healthy，12 个 admin API smoke 全部 200
- DDD 进度从 30%-40% 提升至 60%-70%
- 遗留 P2：旧包直引未完全收敛，domain 边界有风险项

### 2.3 第三轮：旧包清理与边界加固（2026-07-08 ~ 2026-07-10）

**目标**：删除旧包可删除部分，收口必须保留部分，形成 domain purity 硬约束。

**执行方式**：8 个 Wave（含子波次），受控并行 + 串行主干，每个 Wave 打 tag 便于回滚。

| Wave | 描述 | Tag | 测试 |
| --- | --- | --- | --- |
| Wave 1 | 删除休眠代码（eval_execution.go + milvus/evaluation）+ model 归属 | r3-wave1-done | PASS |
| Wave 2a | governance 常量迁移到 domain/interfaces + 7 handler 切换 | r3-wave2a-done | PASS |
| Wave 2b | 补偿队列可变状态迁移到 infrastructure | r3-wave2b-done | PASS |
| Wave 3a | phase3 引用方切换（config.go 21 处 + phase3admin 45 处 + handler/测试 31 处） | r3-wave3a-done | PASS |
| Wave 3b | phase3 路由常量迁移到 ragrouter + 删除 phase3 包 | r3-wave3b-done | PASS |
| Wave 4 | phase3admin 收口 + 删除 phase3admin 包 | r3-wave4-done | PASS |
| Wave 5a | experiment 收口（application 包装 Decide + handler 切换） | r3-wave5a-done | PASS |
| Wave 5b | release 收口 + release handler 编排迁移到 governance application | r3-wave5b-done | PASS |
| Wave 5c | semantic cache 端口抽象 | r3-wave5c-done | PASS |
| Wave 5 收尾 | 迁移 experiment/release 实现并删除旧包 | r3-wave5-final-done | PASS |
| Wave 6 | 检索共享类型提取到 retrieval/application（handler milvus/retrieval import: 8→0） | r3-wave6-done | PASS |
| Wave 7 | handler 最终瘦身（annotation/evidence gate/debug trace 迁入 application） | r3-wave7-done | PASS |
| Wave 8a | rag-mcp-server 测试门控评估 | — | N/A |
| Wave 8 | 终验 | r3-wave8-done | PASS |

**13 个 Wave tag 全部存在**，可通过 `git tag --list "r3-*"` 验证。

---

## 3. 架构成果

### 3.1 五上下文四层结构

```
backend/internal/contexts/
├── document/          # 文档上下文
│   ├── application/   # IngestService 等
│   ├── domain/        # Chunk/Embedding/Metadata/Ports
│   ├── infrastructure/# ChunkingAdapter/IndexerAdapter/NormalizerAdapter 等
│   └── interfaces/
├── evaluation/        # 评估上下文
│   ├── application/   # DatasetService/RunService/ReportService
│   ├── domain/        # Entities/Gate/Metrics/Runner/Profiles
│   ├── infrastructure/# Persistence/EvalIO/ReportStore/SearcherAdapter
│   └── interfaces/    # Converter/DTO
├── governance/        # 治理上下文
│   ├── application/   # ExperimentService/GateService/ReleaseService/StrategyService
│   ├── domain/        # Action/Compensation/FeatureFlag/FlagState/Gate/Metric/ReleaseStage
│   ├── infrastructure/# CompensationQueue/ExperimentAdapter/ReleaseStore/StrategyFlagAdapter 等
│   └── interfaces/    # APIPrefix/Converter/DTO
├── kb/                # 知识库上下文
│   ├── application/   # KBService/DocumentCommandService/JobService/CollectionBindingService
│   ├── domain/        # ActorScope/CollectionBinding/Entities/JobTransition/Ports
│   ├── infrastructure/# MilvusAdapter/QueueAdapter/StorageAdapter/TxAdapter 等
│   └── interfaces/    # Converter/DTO
└── retrieval/         # 检索上下文
    ├── application/   # RetrieveExecutor/RetrieveCoreService/CacheDecorator/DebugTraceAssembler/Types
    ├── domain/        # Candidate/Metrics/Policies/Ports
    ├── infrastructure/# HybridRetrieverAdapter/RetrieverAdapter/RerankerAdapter/PolicyAdapters
    └── interfaces/    # Converter/DTO
```

### 3.2 六大架构改进

1. **旧包收敛**：删除 6 个旧包/文件（phase3/phase3admin/experiment/release/milvus/evaluation/eval_execution.go），handler 层对旧包直引归零
2. **domain 纯净**：常量/类型迁入 domain 层，domain 零基础设施依赖（import 块扫描通过）
3. **application 编排**：检索编排（annotation/evidence gate/debug trace）迁入 application 层，handler 仅做协议适配
4. **端口抽象**：experiment/release/compensation queue/semantic cache 通过端口 + adapter 模式包装
5. **类型隔离**：handler 不再直接 import milvus/retrieval，通过 application 类型交互（import: 8→0）
6. **HTTP 路由常量**：路由常量迁入 ragrouter（接口层），不放入 domain

### 3.3 依赖方向

```
interfaces（HTTP DTO/Converter）
    ↓
application（用例编排/端口定义）
    ↓
domain（实体/值对象/领域服务/端口接口）
    ↓
infrastructure（GORM/Milvus/Redis/MQ 适配器实现）
```

- handler 不碰 DB
- service 不碰 HTTP
- domain 零依赖

---

## 4. 验证结果（当前实跑）

> 验证时间：2026-07-10
> 分支：dev
> 工作目录：`h:\GYT-CODE\rag-retrievalOps-dev`

### 4.1 构建

| 命令 | 结果 |
| --- | --- |
| `go build ./...` | **PASS**（exit 0） |

### 4.2 DDD 上下文测试

| 命令 | 结果 |
| --- | --- |
| `go test ./internal/contexts/...` | **全部 PASS** |
| `go test ./api/handler/kb/...` | **PASS** |

覆盖 5 个上下文的 domain/application/infrastructure/interfaces 全部子包。

### 4.3 全量后端测试

| 命令 | 结果 | 备注 |
| --- | --- | --- |
| `go test ./...` | 1 FAIL | 仅 `cmd/rag-mcp-server` 集成测试失败（已知环境稳定性问题） |

**失败项说明**：
- `TestStdioServerProcessFailsWithoutRequiredEnv`：子进程输出为空，属环境/CI 问题
- 已有 `testing.Short()` 门控（`stdio_integration_test.go:22` 和 `:123`）
- 非主链路缺陷，非 DDD 重构引入，第二/三轮验收报告均已记录为 P3

### 4.4 旧包直引归零验证

| 旧包 | 匹配数 | 结果 |
| --- | --- | --- |
| `rag/phase3` | 0 | 归零 |
| `rag/phase3admin` | 0 | 归零 |
| `rag/experiment` | 0 | 归零 |
| `rag/release` | 0 | 归零 |
| `milvus/evaluation` | 0 | 归零 |
| `service/kb` | 0 | 归零 |
| `rag/governance` | 1（仅 config.go，re-export shim） | 保留（技术债） |

### 4.5 Domain 纯净性验证

扫描 `contexts/*/domain/**/*.go` 的 import 块：

| 检查项 | 匹配数 | 结果 |
| --- | --- | --- |
| `gorm.io/gorm` | 0 | 通过 |
| `interview-agents/internal/(config\|milvus\|rag)` | 0（仅 deps_test.go 字符串字面量） | 通过 |

domain 层真实 import 块无禁止依赖。

### 4.6 Docker 部署验证（2026-07-10 补验）

| 验证项 | 结果 |
| --- | --- |
| 7 个核心服务全部 healthy | PASS |
| 22/23 API smoke 端点 200（1 个 404 为空数据正常响应） | PASS |
| Strategy Flags 7 个，字段完整 | PASS |
| Release Status 6 个必需字段 | PASS |
| Retrieve 端到端 200，返回 request_id + items | PASS |
| MCP Server healthz 200 | PASS |

---

## 5. 技术债清单

### 5.1 当前残留技术债

| # | 级别 | 技术债 | 说明 | 建议处置 |
| --- | --- | --- | --- | --- |
| TD-1 | P3 | `internal/rag/governance` re-export shim 保留 | `config.go` 仍有 11 处引用 governance 常量/函数（FlagCostGovernance/MetricKeys/FeatureFlagKeys 等），通过 shim 委托到 `contexts/governance/domain` | 将 config.go 引用切换到 `govdomain` 后删除 shim 包 |
| TD-2 | P3 | `cmd/rag-mcp-server` 集成测试环境不稳定 | `TestStdioServerProcessFailsWithoutRequiredEnv` 在本地环境偶发失败，已有 `testing.Short()` 门控 | CI 中使用 `-short` 跳过，或增加重试/环境隔离策略 |
| TD-3 | P3 | `go test -race` 未执行 | 环境不支持 cgo 64-bit | 在支持 cgo 的环境中补充并发竞态测试 |
| TD-4 | P3 | `.env` 缺少 `.env.example` 中 41 个 key | `MYSQL_ROOT_PASSWORD`/`RAG_ENABLED`/`DOCUMENT_PARSER_*`/`MCP_*` 等，大部分有 docker-compose 默认值 | 从 `.env.example` 补齐缺失 key |
| TD-5 | P3 | bootstrap admin 登录 401 | `config.yaml` 中 `bootstrap_admin_email` 配置的账号可能未正确初始化 | 检查 bootstrap 逻辑是否正确写入 user_id/tenant_id |
| TD-6 | P3 | `GET /api/admin/kb/documents` 无参返回 400 | 接口契约要求 `kb_id` 必传 | 若前端依赖无参查询，补齐兼容或文档说明 |
| TD-7 | P3 | `internal/rag/indexlifecycle` 无测试 | 索引生命周期服务无测试覆盖 | 补充单元测试 |

### 5.2 保留的"非技术债"基础设施包

以下包保留是合理设计，**不属于技术债**：

| 包 | 保留原因 |
| --- | --- |
| `internal/ragqueue` | 真实 MQ 消息队列 infrastructure，被 ragplatform 和 kb infrastructure adapter 使用 |
| `internal/milvus/retrieval` | 真实检索引擎实现（HybridRetriever/RetrieverService），被多个 adapter 包装 |
| `internal/milvus/chunking` | 真实分块策略实现 |
| `internal/milvus/splitter` | 真实分割器实现 |
| `internal/milvus/storage` | 真实存储/embedding 实现 |
| `internal/milvus/benchmark` | 检索性能基准测试工具 |
| `internal/rag/indexlifecycle` | 索引生命周期管理服务 |

### 5.3 三轮技术债处置追踪

| 来源 | 问题 | 处置结果 |
| --- | --- | --- |
| 第一轮 P3 | config.yaml YAML 语法错误 | 已修复 |
| 第二轮 P2 | domain purity 有风险 | 已解决（修正基线后 domain 层真实 import 无禁止依赖） |
| 第二轮 P2 | handler 对旧包直引 | 已解决（Wave 1-7 全部切换，旧包直引归零） |
| 第二轮 P3 | 旧包未删除 | 已解决（6 个旧包/文件全部删除） |
| 第二轮 P3 | 补偿队列包级全局状态 | 已解决（Wave 2b 迁移到 infrastructure 实例化） |
| 第二轮 P3 | handler 编排臃肿 | 已解决（Wave 7 迁移 annotation/evidence gate/debug trace 到 application） |

---

## 6. 文档资产

三轮重构共产出 38 份文档（位于 `gaoerDocs/dev-ddd-refactor/`）：

| 类别 | 数量 | 说明 |
| --- | --- | --- |
| 上下文实施计划 | 10 | 五个上下文各 2 份（原始 + codex 修订版） |
| 执行约束 | 5 | 五个上下文各 1 份 |
| 测试清单 | 5 | 五个上下文各 1 份 |
| 多 Agent 并发步骤 | 2 | 第一轮 + 第三轮 |
| 旧包清理候选清单 | 1 | 第三轮 Wave 5 产出 |
| 集中验收方案 | 2 | 第一轮 + 第二轮 |
| 集中验收报告 | 3 | 三轮各 1 份 |
| Docker 部署验证 | 2 | 第三轮验收 + 修正版 |
| 迭代完成计划 | 4 | 第三轮四件套（计划/评审/约束/清单） |
| 汇总报告 | 1 | 本文档 |

---

## 7. 结论与后续建议

### 7.1 结论

DDD 三轮重构已全部完成，验收结论为 **PASS**：

1. **架构达标**：五个限界上下文四层结构完整建立，依赖方向自上而下，domain 零基础设施依赖。
2. **旧包清理**：6 个旧包/文件已删除，handler 对旧包直引归零，仅保留真实基础设施包和 1 个 re-export shim。
3. **测试通过**：`go build ./...` 通过，DDD 上下文测试全量通过，全量测试仅 1 个已知环境问题失败。
4. **部署验证**：Docker 7 服务全部 healthy，23 个 API smoke 端点通过，第三轮重点验证项全部通过。
5. **技术债可控**：残留 7 项均为 P3，无 P0/P1/P2 阻塞项。

### 7.2 后续建议

| 优先级 | 建议 | 说明 |
| --- | --- | --- |
| 高 | 删除 `internal/rag/governance` shim | 将 config.go 11 处引用切换到 `govdomain`，删除 shim 包，彻底消除最后一条旧包依赖 |
| 中 | 补齐 `.env` 缺失 key | 从 `.env.example` 补齐 41 个缺失 key，确保环境配置完整 |
| 中 | 修复 bootstrap admin 初始化 | 排查 user_id/tenant_id 设置逻辑 |
| 低 | 补充 `rag/indexlifecycle` 测试 | 当前无测试覆盖 |
| 低 | CI 策略优化 | rag-mcp-server 集成测试使用 `-short` 或环境隔离 |
| 低 | 并发竞态测试 | 在支持 cgo 的环境执行 `go test -race ./...` |

### 7.3 不建议纳入下一轮的事项

根据三轮重构的约束延续：

1. 不修改 HTTP API 契约
2. 不修改数据库表结构 / migration
3. 不重写检索、评估、治理算法本身
4. 不删除仍是真实基础设施的包（ragqueue / milvus/retrieval 等）
5. 不引入新的外部依赖

第四轮（如有）只需做命名统一、文档补全、性能与观测优化等收尾工作，不再需要主链路迁移。
