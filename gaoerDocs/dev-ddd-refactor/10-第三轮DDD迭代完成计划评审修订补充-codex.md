# DDD 第三轮迭代完成计划（评审修订执行版）

> 状态：自包含执行文档（整合主计划原文 + 评审修订，原 `10-第三轮DDD迭代完成计划-codex.md` 已被本文取代，执行时只需阅读本文）
> 基准分支：`dev`
> 基准文件：`09-DDD第二轮重构集中验收报告-codex.md`、`08-DDD第三轮旧包清理候选清单-codex.md`
> 评审依据：对 `backend/` 当前 `dev` 分支代码的实地核验（2026-07-09）
> 适用范围：完成 DDD 最后一轮收口，目标是让系统从"主链路已迁入"进入"旧包可安全删除、边界可硬约束"的状态

## 1. 背景与目标

### 1.1 背景

第二轮已经完成主链路纵切：

- Retrieval 主链路已迁入 `contexts/retrieval/application`。
- Governance 已通过 `application + infrastructure adapter` 收口。
- Docker 核心服务、API smoke、`go build`、`go test` 均已通过。

但第二轮遗留的 DDD 问题仍然明确：

1. 仍有休眠代码和旧包引用未清干净。
2. handler 仍存在对 `phase3/phase3admin/experiment/release/governance` 等旧包的直引。
3. 检索链路仍直接依赖 `internal/milvus/retrieval` 的共享类型（如 `SearchMetrics/SearchResult`）。
4. 第二轮验收报告标注的"domain purity 有风险"经实地核验为注释误报（详见 §4.4）。

因此，第三轮目标不是"继续铺新骨架"，而是：

**彻底完成 DDD 迭代，删除旧包可删除部分，收口必须保留部分，并形成 domain purity 硬约束。**

### 1.2 必须达成目标

1. 删除第二轮已确认的休眠代码。
2. 删除仅被休眠代码引用的旧包。
3. 收敛 `phase3/phase3admin/experiment/release/governance` 的 handler 直引。
4. 补齐 application / adapter 接口，使旧包不再是业务主路径。
5. 完成 domain purity 核验，确认 `contexts/*/domain` 不引入基础设施依赖。
6. 最终通过 `go build`、`go test`、Docker 核心服务、API smoke 验收。

### 1.3 进度目标

第二轮完成后进度约为 60%-70%。第三轮完成后应达到 **90%-100%**，即：

- 旧包不再承担业务编排中心角色；
- 删除清单基本清零（除 `ragqueue` 等真实基础设施）；
- handler 只做协议适配，不再承载核心业务编排；
- domain 层具备可审计的纯业务语义边界。

## 2. 非目标

第三轮仍然不做以下事情：

1. 不修改 HTTP API 契约。
2. 不改数据库表结构 / migration。
3. 不重写检索、评估、治理算法本身。
4. 不删除仍是真实基础设施的包（如 `internal/ragqueue`）。
5. 不做"只删文件、不补接口"的机械清理。
6. 不引入新的外部依赖或基础设施组件。

## 3. 总体策略

采用"先删休眠 → 再迁常量/接口 → 再收口主链路 → 再删旧包"的策略。每个旧包的删除前置条件是"引用方已全部切换"，删除与切换不得在同一提交。

修订后的波次（原 8 个 Wave 拆为 13 个子波次，含依赖与并行关系）：

| 波次 | 内容 | 依赖 | 并行关系 | 修订点 |
| --- | --- | --- | --- | --- |
| Wave 1 | 休眠代码删除 + 两个 model 文件归属 | 无 | 串行 | 补 kb_eval_case.go / kb_eval_run.go 处置 |
| Wave 2a | governance action/metric/flag 常量 → domain；API prefix → interfaces | Wave 1 | 串行 | 枚举 7 个 handler |
| Wave 2b | 补偿队列可变状态 → infrastructure 实例化 | Wave 2a | 串行 | 单独子波次，配套并发测试 |
| Wave 3a | phase3 flag/status 引用方改用 governance/domain（含 config.go、ragrouter、handler、phase3admin、测试） | Wave 2a | 可与 Wave 2b 并行 | **补 config.go 58 处引用** |
| Wave 3b | phase3 HTTP 路由常量 → ragrouter/interfaces；删除 phase3 包 | Wave 3a | 串行 | 路由常量不进 domain |
| Wave 4 | handler_strategy_insights 改用 StrategyGovernanceService.GetVersion；删除 phase3admin 直引 | Wave 3a | 可与 Wave 3b 并行 | GetVersion 已存在，不重写 |
| Wave 5a | retrieval application 包装 experiment.Decide；切换 handler.go / knowledge_base_binding.go / 测试 | Wave 1 | 可与 Wave 2a 并行 | 补测试文件迁移 |
| Wave 5b | governance application 包装 release.Decide + 迁移 release handler 编排（handler.go 3700-3850） | Wave 5a | 串行 | 细化 release handler 大段编排 |
| Wave 5c | semantic cache 端口抽象（l2/l3/l5/l6 源文件 + 测试） | Wave 5a、5b | 串行 | 从原 Wave 7 前移，统一处理 |
| Wave 6 | 检索共享类型：定义在 retrieval/application/interfaces，handler 改引用，不新建 shared 包 | Wave 5c | 可与 Wave 4 并行 | 修正原 shared 包方案 |
| Wave 7 | handler.go 最终瘦身：annotation、evidence gate、debug trace 编排迁入 application | Wave 5c、6 | 串行 | 去掉已前移的 semantic cache |
| Wave 8a | rag-mcp-server 测试门控评估 | Wave 7 | 可并行 | 补第二轮 P2 |
| Wave 8 | 终验 | 全部 | 串行 | domain purity 基线按 §4.4 修正 |

## 4. 事实性纠正（执行前必读）

以下为原主计划中与代码现状不符的判断，已实地核验，执行时以本节为准。

### 4.1 Wave 3：phase3 常量"迁入 flag_state.go"大部分已完成

`contexts/governance/domain/flag_state.go` **已存在**，且已包含 phase3 的全部 flag 常量与 status 常量，仅命名前缀不同：

| phase3 (`contract.go`) | governance/domain (`flag_state.go`) | 值 |
| --- | --- | --- |
| `StatusEnabled` | `FlagStatusEnabled` | `"enabled"` |
| `StatusDisabled` | `FlagStatusDisabled` | `"disabled"` |
| `FlagParentChildRetrieval` | `FlagParentChildRetrieval` | `"RAG_ENABLE_PARENT_CHILD_RETRIEVAL"` |
| `StrategyTargetPhase2Baseline` | `StrategyTargetPhase2Baseline` | `"phase2_baseline"` |
| `ManagedFeatureFlags()` | `ManagedFeatureFlags()` | 同 |
| `IsManagedFeatureFlag()` | `IsManagedFeatureFlag()` | 同 |

phase3 中**未迁移**的常量是 HTTP 路由常量，不应进 governance domain：
- `RetrievalDebugRoute = "/retrieve/audit/:request_id/debug"`
- `LegacyRetrievalDebugRoute = "/retrieve/debug/:request_id"`
- `StrategyRoutePrefix = "/strategy"`

**执行要求**：
1. flag/status 常量迁移**已完成**，Wave 3a 真实工作是"更新引用方改用 `governance/domain` 常量"，而非"迁入"。
2. HTTP 路由常量迁入 `api/ragrouter` 或 `contexts/governance/interfaces`（属于接口层，不是 domain）。**禁止把 HTTP 路由常量放进 domain**，否则破坏 domain purity。

### 4.2 Wave 3 盲点：`internal/config/config.go` 深度依赖 phase3

[config.go:18](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/internal/config/config.go#L18) `import "interview-agents/internal/rag/phase3"`，且在 [config.go:323-329](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/internal/config/config.go#L323)、[335-347](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/internal/config/config.go#L335)、[395-407](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/internal/config/config.go#L395) 大量使用 `phase3.FlagParentChildRetrieval` 等 flag 常量做 config↔flag 映射。这是 phase3 被引用最深的点（共 58 处匹配）。

**执行要求**：Wave 3a **必须**包含"更新 `internal/config/config.go` 改用 `contexts/governance/domain` flag 常量"，且必须在删除 phase3 之前完成。否则编译直接失败。依赖方向：config 属于 infrastructure，依赖 governance/domain 合法（infrastructure → domain），不构成反向依赖。

### 4.3 Wave 4：`GetVersion` 已存在，真实工作是消除 handler 绕过 adapter

[strategy_service.go:42](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/internal/contexts/governance/application/strategy_service.go#L42) 已有：
```go
func (s *StrategyGovernanceService) GetVersion(ctx context.Context, versionID string) (domain.VersionRecord, bool, error)
```
且 [strategy_flag_adapter.go:55](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/internal/contexts/governance/infrastructure/strategy_flag_adapter.go#L55) adapter 已包装 `phase3admin.GetVersion`。

**真实问题**：[handler_strategy_insights.go:267](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler_strategy_insights.go#L267) 和 [:345](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler_strategy_insights.go#L345) **绕过 application service 与 adapter，直接调用** `phase3admin.GetVersion(&config.Global, versionID)`。

**执行要求**：Wave 4 改为"将 `handler_strategy_insights.go` 两处 `phase3admin.GetVersion` 直调改为通过 `StrategyGovernanceService.GetVersion` 调用"。**无需新增 application 方法**。同时该 handler 还 import 了 `rag/phase3`（[handler_strategy_insights.go:19](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler_strategy_insights.go#L19)），需一并切换。

### 4.4 Wave 8：domain purity 基线错误

对 `contexts/*/domain/**/*.go` 扫描 `"gorm.io/gorm"` 与 `"config"` 的真实 import，**结果为零**。第二轮验收报告中的 P2 "domain purity 有风险"实际是指：
- `evaluation/infrastructure/persistence`、`kb/infrastructure`、`document/infrastructure` 中的 gorm/config import —— 这些是 **infrastructure 层**，依赖 gorm/config **合法**，不是 domain purity 问题。
- [collection_binding.go:41,43](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/internal/contexts/kb/domain/collection_binding.go#L41) 中 `config.Global.Milvus...` 是**注释**，不是代码 import。

**执行要求**：Wave 8 的 domain purity 扫描明确：
1. 扫描范围：仅 `contexts/*/domain/**/*.go` 的 `import` 块，**排除注释**。
2. 合法依赖：domain 可依赖标准库与同一 bounded context 内的 domain 子包；禁止依赖 `gorm.io`、`config`、`internal/milvus`、`internal/rag`、`github.com/*`（除纯工具库）。
3. 第二轮验收报告的 P2 domain purity 项在第三轮验收时**降级或关闭**，避免按错误基线返工。

## 5. 执行清单（按波次，已含修订）

### 5.1 Wave 1：休眠代码删除 + model 文件归属

**前置核验（已确认）**：
- `EvalExecutionService` 零外部调用方（全量扫描无引用）。
- `internal/milvus/evaluation` 仅被 `eval_execution.go` 引用。

**任务**：
1. 删除 `internal/service/kb/eval_execution.go`。
2. 确认 `contexts/evaluation/domain` 类型完整，删除 `internal/milvus/evaluation` 包。
3. **（原计划遗漏，补齐）** 处置两个 model 文件归属：
   - [internal/model/kb_eval_case.go](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/internal/model/kb_eval_case.go)
   - [internal/model/kb_eval_run.go](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/internal/model/kb_eval_run.go)
   - 若 evaluation domain 已有对应类型，迁移引用方并删除；若仍是 GORM 持久化模型，迁移到 `contexts/evaluation/infrastructure/persistence` 或明确保留原因。不得"既不迁移也不说明"。

**验证**：`go build ./internal/... ./api/...` 通过，休眠文件删除后编译通过。

### 5.2 Wave 2a：governance 常量迁移

**现状**：`internal/rag/governance` 被 7 个 handler 文件直接 import：

| 文件 | 引用内容 |
| --- | --- |
| [handler.go:36](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler.go#L36) | `EnqueueCompensation` + 常量 |
| [handler_alerts.go:14](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler_alerts.go#L14) | action 常量 |
| [handler_audit.go:13](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler_audit.go#L13) | action 常量 |
| [handler_experiment.go:16](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler_experiment.go#L16) | 常量 |
| [handler_index_lifecycle.go:14](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler_index_lifecycle.go#L14) | 常量 |
| [handler_strategy.go:15](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler_strategy.go#L15) | 常量 |
| [handler_vector_contract.go:16](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler_vector_contract.go#L16) | 常量 |

**任务**：
1. 提取 `internal/rag/governance/governance.go` 中的三类内容，分别迁移：
   - action/metric/phase4-flag 常量 → `contexts/governance/domain`
   - API prefix 常量（`CostAPIPrefix` 等，6 个）→ `contexts/governance/interfaces`（HTTP 路由属接口层）
   - `CompensationTask`、`TraceContext` 类型 → `contexts/governance/domain`
2. 逐个切换上述 7 个 handler 文件的引用。
3. 更新对应测试文件（`handler_alerts_test.go` 等）。

**验证**：`go test ./internal/contexts/governance/... ./api/handler/kb -run "Audit|Alerts"` 通过，action 常量行为不回归。

### 5.3 Wave 2b：补偿队列可变状态迁移

**现状**：`governance.go` 的 `compensationTasks`/`compensationCounter`/`compensationMu` 是**带 mutex 的包级可变全局状态**，`EnqueueCompensation`/`SnapshotCompensationTasks`/`ResetCompensationTasks` 操作该状态。迁移风险高于常量迁移。

**任务**：
1. 采用**路径 A**：迁移为 `contexts/governance/infrastructure` 层 struct 字段，通过构造注入；保留单例语义但可测试。
2. 通过 adapter 暴露 `Enqueue`/`Snapshot`/`Reset` 操作。
3. 迁移 [governance_test.go:31](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/internal/rag/governance/governance_test.go#L31) 的并发测试到 infrastructure 层。
4. 切换 [handler.go](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler.go) 中 `EnqueueCompensation` 直调为通过 adapter 调用。

**禁止**：常量与队列同一 PR 一起搬（Wave 2a 与 2b 必须分开）。

**验证**：`go test ./internal/contexts/governance/...` 并发测试通过；`go test ./api/handler/kb -run "Compensation|Audit"` 不回归。

### 5.4 Wave 3a：phase3 引用方切换（含 config.go）

**现状**：phase3 被以下文件 import：
- [api/ragrouter/register.go:12](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/ragrouter/register.go#L12)
- [handler_strategy_insights.go:19](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler_strategy_insights.go#L19)
- [handler_strategy_test.go:10](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler_strategy_test.go#L10)
- [handler_strategy_insights_test.go:15](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler_strategy_insights_test.go#L15)
- [internal/rag/phase3admin/state.go:13](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/internal/rag/phase3admin/state.go#L13)
- [internal/config/config.go:18](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/internal/config/config.go#L18)（58 处引用，最深）
- [internal/config/config_rag_test.go:9](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/internal/config/config_rag_test.go#L9)

**任务**：
1. 将上述所有引用方改用 `contexts/governance/domain`（flag_state.go）的 flag/status 常量。
2. **重点**：`internal/config/config.go` 的 58 处引用必须逐处切换（config↔flag 映射、switch case 等），建议先产出逐处映射表再改。
3. `phase3admin/state.go` 内部对 phase3 的依赖一并切换。

**验证**：`go build ./internal/config/...` 通过，config.go 切换后编译通过。

### 5.5 Wave 3b：phase3 路由常量迁移 + 删除 phase3 包

**任务**：
1. 将 phase3 的 HTTP 路由常量（`RetrievalDebugRoute`/`LegacyRetrievalDebugRoute`/`StrategyRoutePrefix`）迁入 `api/ragrouter` 或 `contexts/governance/interfaces`。**禁止放入 domain**。
2. 更新 `api/ragrouter/register.go` 引用。
3. 确认 phase3 包无任何引用后，删除 `internal/rag/phase3`。

**验证**：`go build ./...` 通过 + `rg "rag/phase3" backend` 无匹配（phase3 删除后全量编译通过）。

### 5.6 Wave 4：phase3admin 收口

**任务**：
1. 将 [handler_strategy_insights.go:267](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler_strategy_insights.go#L267) 和 [:345](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler_strategy_insights.go#L345) 的 `phase3admin.GetVersion(&config.Global, versionID)` 直调改为通过 `StrategyGovernanceService.GetVersion` 调用（该方法已存在于 [strategy_service.go:42](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/internal/contexts/governance/application/strategy_service.go#L42)，**无需新增**）。
2. 切换 [handler_strategy_insights.go:19](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler_strategy_insights.go#L19) 对 `rag/phase3` 的 import。
3. 更新 [handler_strategy_test.go](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler_strategy_test.go) 和 [handler_strategy_insights_test.go](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler_strategy_insights_test.go) 中对 phase3admin 类型的引用（改用 governance/interfaces DTO）。
4. 确认 `phase3admin` 仅被 `strategy_flag_adapter.go` 引用后，删除 `internal/rag/phase3admin`。

**验证**：`go test ./api/handler/kb -run StrategyInsights` 通过，GetVersion 路径返回一致。

### 5.7 Wave 5a：experiment 收口

**现状**：`experiment` 被以下文件 import：
- [handler.go:35](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler.go#L35)（[handler.go:924](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler.go#L924) `experiment.Decide`，[handler.go:1182-1184](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler.go#L1182) `experiment.GroupCandidate/GroupShadow/GroupBaseline`）
- [knowledge_base_binding.go:19](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/knowledge_base_binding.go#L19)
- [handler_experiment_test.go:10](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler_experiment_test.go#L10)（[:88](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler_experiment_test.go#L88) 直调 `experiment.Decide`）
- semantic_cache_l2/l3（在 Wave 5c 处理）

**任务**：
1. 在 `contexts/retrieval/application` 包装 `experiment.Decide`（定义 application 端口 + adapter 调用 `internal/rag/experiment`）。
2. 切换 [handler.go:924](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler.go#L924) 和 [knowledge_base_binding.go](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/knowledge_base_binding.go) 的直调。
3. 切换 [handler_experiment_test.go:88](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler_experiment_test.go#L88) 改用 application 端口（或 mock）。

**验证**：`go test ./api/handler/kb -run Retrieve` 通过 + retrieve audit baseline diff 不变，experiment.Decide 包装后决策结果不变。

### 5.8 Wave 5b：release 收口 + release handler 迁移

**现状**：release 在 handler.go 占用不止 Decide 一处：
- [handler.go:907](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler.go#L907) `release.Decide`
- [handler.go:3702-3850](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler.go#L3702) 大段 release handler 编排（`GetRuntimeOverride`/`SetRuntimeOverride`/`ClearRuntimeOverride`/`NormalizeStage`/`StagePlan`/`RollbackPlan`/`StrategyPhase1`/`StrategyPhase2`），对应 GetReleaseStatus/RollbackRelease/ActivateRelease 三个接口。

**任务**：
1. 在 `contexts/governance/application`（release_service.go 已存在）包装 `release.Decide` 及 release handler 编排逻辑。
2. 迁移 [handler.go:3702-3850](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler.go#L3702) 的 release handler 编排到 governance application。
3. 切换 [handler.go:907](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler.go#L907) `release.Decide` 直调。
4. 切换 [handler.go:191](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/handler.go#L191) `release.RuntimeOverride` 类型引用。

**验证**：`go test ./api/handler/kb -run Release` 通过，GetReleaseStatus/Rollback/Activate 三接口契约不变（保留 smoke baseline diff）。

### 5.9 Wave 5c：semantic cache 端口抽象

**现状**：semantic cache 跨 4 源文件 + 4 测试文件依赖 experiment/release：

| 文件 | 依赖 |
| --- | --- |
| [semantic_cache_l2.go:16-17](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/semantic_cache_l2.go#L16) | experiment + release |
| [semantic_cache_l2_test.go:11-12](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/semantic_cache_l2_test.go#L11) | experiment + release |
| [semantic_cache_l3.go:15](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/semantic_cache_l3.go#L15) | experiment |
| [semantic_cache_l3_test.go:10](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/semantic_cache_l3_test.go#L10) | experiment |
| [semantic_cache_l5.go:12](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/semantic_cache_l5.go#L12) | release |
| [semantic_cache_l5_test.go:11](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/semantic_cache_l5_test.go#L11) | release |
| [semantic_cache_l6_test.go:11](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/api/handler/kb/semantic_cache_l6_test.go#L11) | release |

**任务**：
1. 在 `contexts/retrieval/application` 定义 semantic cache 端口（experiment decision / release decision 的 application 端口签名）。
2. 按 l2 → l3 → l5 → l6 顺序逐文件切换，每文件单独验证。
3. 同步切换对应测试文件。

**验证**：`go test ./api/handler/kb -run SemanticCache` 通过，缓存命中/未命中行为不变。

### 5.10 Wave 5 收尾：删除 experiment / release 旧包

**前置条件**：Wave 5a、5b、5c 全部完成且 `internal/rag/experiment`、`internal/rag/release` 无业务直引（仅 adapter 引用）。

**任务**：
1. 确认 `experiment` 仅被 retrieval application adapter 引用。
2. 确认 `release` 仅被 governance application adapter 引用。
3. 删除 `internal/rag/experiment`、`internal/rag/release`。

**验证**：`go build ./...` 通过 + `rg "rag/experiment|rag/release" backend/api` 无匹配。

### 5.11 Wave 6：检索共享类型提取

**架构原则**：不新建跨上下文 shared 包（与 DDD 限界上下文原则有张力）。

**任务**：
1. 将 `SearchMetrics`、`SearchResult`、`DebugTrace` 等类型定义在 `contexts/retrieval/application`（或 `domain` 视语义而定）。
2. handler 通过 `application/interfaces` 引用这些类型，不再直接 import `internal/milvus/retrieval`。
3. 若 evaluation/governance 上下文也需要这些类型，使用 ACL（防腐层）在各自上下文定义对应类型 + converter，不共享。
4. adapter 继续依赖 `internal/milvus/retrieval` 的真实类型，做 application 类型 ↔ 引擎类型转换。

**验证**：`go vet ./api/handler/kb` 通过 + handler 对 `milvus/retrieval` 的 import 数下降。

### 5.12 Wave 7：handler 最终瘦身

**任务**：
1. 将 `handler.go` 中 Retrieve 剩余编排逻辑（annotation、evidence gate、debug trace 组装）迁入 `contexts/retrieval/application`。
2. 这些依赖通过 application 接口访问，handler 仅保留 HTTP 协议适配与 response mapping。
3. 注意：semantic cache 已在 Wave 5c 处理，本 Wave 不再涉及。

**验证**：`go test ./api/handler/kb` 通过 + retrieve smoke 不回归。

### 5.13 Wave 8a：rag-mcp-server 测试门控评估

**现状**：[stdio_integration_test.go:22](file:///h:/GYT-CODE/rag-retrievalOps-dev/backend/cmd/rag-mcp-server/stdio_integration_test.go#L22) 已有 `testing.Short()` skip，但仍会编译二进制 + 拉起 stdio 子进程，属重集成测试，第二轮曾出现一次波动。

**任务**：评估是否加 `-tags=integration` 构建标签或环境变量门控，避免默认 `go test ./...` 触发。不作为主链路阻塞项。

### 5.14 Wave 8：终验

**任务**：
1. 执行 `go build ./...`。
2. 执行 `go test ./...`（含重跑容错）。
3. 执行 Docker 核心服务启动与健康检查。
4. 执行 API smoke test（KB/Document/Retrieval/Evaluation/Governance）。
5. 执行 domain purity 扫描（按 §4.4 修正后的基线，仅扫 `contexts/*/domain` import 块，排除注释）。
6. 输出第三轮验收报告，显式说明 `GET /api/admin/kb/documents` 无参 400 为"已知契约限制，非回归"。

## 6. 高冲突文件控制

沿用第二轮约定：

| 文件 | 涉及波次 | 控制策略 |
| --- | --- | --- |
| `api/handler/kb/handler.go` | Wave 5a、5b、7 | 三段不重叠：5a 改 924 行附近；5b 改 3700-3850；7 改其余编排。必须串行，每波次基于前一波次合并后的 dev 开分支 |
| `api/handler/kb/handler_strategy_insights.go` | Wave 4 | 不与其他波次并行修改 |
| `internal/config/config.go` | Wave 3a | 独占，避免与 phase3 删除同提交 |
| `semantic_cache_l*.go` | Wave 5c | 四文件同波次改，不拆 |

## 7. 回滚与验证机制

### 7.1 回滚原则

1. 每个波次独立分支，合并提交可整体 revert。
2. 旧包在对应 Wave 的"删除"步骤前必须保留，删除与切换不得同提交。
3. 每波次合并后打 tag：`r3-wave1-done` ... `r3-wave5c-done`。
4. Wave 3a/5a/5b 涉及主链路，必须有 smoke baseline diff，回滚判定以 baseline 偏移为准。
5. 不允许在同一提交中同时删除旧路径和切换新路径。

### 7.2 每波次验证检查点

| 波次 | 最小验证命令 | 必须断言 |
| --- | --- | --- |
| Wave 1 | `go build ./internal/... ./api/...` | 休眠文件删除后编译通过 |
| Wave 2a/2b | `go test ./internal/contexts/governance/... ./api/handler/kb -run "Audit\|Alerts"` | action 常量与补偿队列行为不回归 |
| Wave 3a | `go build ./internal/config/...` | config.go 切换后编译通过 |
| Wave 3b | `go build ./...` + phase3 包无引用扫描 | phase3 删除后全量编译通过 |
| Wave 4 | `go test ./api/handler/kb -run StrategyInsights` | GetVersion 路径返回一致 |
| Wave 5a | `go test ./api/handler/kb -run Retrieve` + retrieve audit baseline diff | experiment.Decide 包装后决策结果不变 |
| Wave 5b | `go test ./api/handler/kb -run Release` | release handler 迁移后接口契约不变 |
| Wave 5c | `go test ./api/handler/kb -run SemanticCache` | 缓存命中/未命中行为不变 |
| Wave 6 | `go vet ./api/handler/kb` + handler 对 milvus/retrieval import 计数 | import 数下降 |
| Wave 7 | `go test ./api/handler/kb` + retrieve smoke | handler 瘦身后主链路不回归 |

## 8. 验收标准（量化）

第三轮完成必须满足以下条件：

### 8.1 编译与测试

1. `go build ./...` 通过。
2. `go test ./...` 通过（含重跑容错）。
3. Docker 核心服务 healthy。
4. KB / Document / Retrieval / Evaluation / Governance API smoke 通过（200 + baseline 无结构性缺失）。

### 8.2 旧包直引归零（量化指标）

| 指标 | 第三轮结束目标 | 验证方式 |
| --- | --- | --- |
| `api/handler/kb` 对 `internal/rag/phase3` 的 import 数 | 0 | `rg "rag/phase3" backend/api/handler/kb` |
| `api/handler/kb` 对 `internal/rag/phase3admin` 的 import 数 | 0 | `rg "rag/phase3admin" backend/api/handler/kb` |
| `api/handler/kb` 对 `internal/rag/experiment` 的 import 数 | 0 | `rg "rag/experiment" backend/api/handler/kb` |
| `api/handler/kb` 对 `internal/rag/release` 的 import 数 | 0 | `rg "rag/release" backend/api/handler/kb` |
| `api/handler/kb` 对 `internal/rag/governance` 的 import 数 | 0 | `rg "rag/governance" backend/api/handler/kb` |
| `internal/config` 对 `internal/rag/phase3` 的 import 数 | 0 | `rg "rag/phase3" backend/internal/config` |
| `contexts/*/domain` 真实基础设施 import 数 | 0（仅扫 import 块，排除注释） | `rg '"gorm.io/gorm"\|"interview-agents/internal/(config\|milvus\|rag)' backend/internal/contexts/*/domain` |

### 8.3 旧包删除

已删除：`phase3`、`phase3admin`、`experiment`、`release`、`governance`、`milvus/evaluation`、`service/kb/eval_execution.go`。保留：`internal/ragqueue`（真实 MQ infrastructure）。

### 8.4 无未解释的 P0/P1 问题

第二轮验收报告 §8 的 P2/P3 项已逐条归属到第三轮 Wave 或显式关闭。

## 9. 风险与控制

| 风险 | 影响 | 控制手段 |
| --- | --- | --- |
| 旧包删除过早导致编译失败 | 高 | 先补接口/adapter，再删包；删除与切换不得同提交 |
| handler 行为变化导致 API 回归 | 高 | 保留 smoke test 与 baseline diff |
| `config.go` 对 phase3 的 58 处引用未先迁移即删 phase3 | 高（编译失败） | Wave 3a 必须先于 Wave 3b，且 config.go 独占修改 |
| 补偿队列可变全局状态迁移引入并发回归 | 中 | Wave 2b 单独子波次 + 并发测试，选路径 A 实例化 |
| semantic cache 跨 8 文件收口一次性改动过大 | 高 | Wave 5c 拆 l2→l3→l5→l6 顺序，每文件单独验证 |
| release handler 编排（3700-3850）迁移改变接口契约 | 高 | 保留 smoke baseline diff，GetReleaseStatus/Rollback/Activate 三接口必测 |
| 测试文件直调旧包未同步迁移 | 中 | 每波次检查清单含对应 `*_test.go` |
| domain purity 只看注释误判 | 中 | 按 §4.4 修正基线，区分"注释引用"与"真实 import" |
| semantic cache / debug trace 收口过快 | 中 | 先抽象端口，再迁移实现 |
| phase3 HTTP 路由常量误放入 domain | 中 | 路由常量强制进 interfaces/ragrouter，PR 评审检查 |
| 多人并行修改 handler.go | 中 | 第三轮仍建议波次串行主干 |
| rag-mcp-server 集成测试环境波动 | 低 | Wave 8a 评估门控，不作为主链路阻塞 |
| domain purity 按错误基线返工 | 低 | 按 §4.4 修正基线，仅扫 import 块 |

## 10. 推荐交付顺序

1. 先交付 Wave 1（低风险、快速见效）。
2. 再交付 Wave 2a、2b（常量收敛 + 补偿队列）。
3. 再交付 Wave 3a、3b（phase3 收口，含 config.go）、Wave 4（phase3admin 收口）。
4. 再交付 Wave 5a、5b、5c（experiment/release/semantic cache 收口）。
5. 再交付 Wave 6、7（类型提取与 handler 最终瘦身）。
6. 最后做 Wave 8a、8 集中终验。

## 11. 预期结果

第三轮完成后，系统应具备以下状态：

- DDD 迭代基本完成；
- 旧包仅保留真实基础设施（`internal/ragqueue`、`internal/milvus/retrieval` 作为引擎实现被 adapter 包装）；
- handler 不再是业务主编排中心，仅做协议适配；
- domain 层成为可审计的业务语义中心，import 块零基础设施依赖；
- 第四轮不再需要"主链路迁移"，只做命名统一、文档补全、性能与观测优化等收尾。

## 12. 执行前置条件

正式开始第三轮前，必须确认：

1. 工作区基线干净：当前 `dev` 分支第二轮交付已合并，无未提交主链路改动。
2. §4 的事实纠正已与团队对齐，避免执行时按原主计划错误描述返工。
3. Wave 3a 的 config.go 迁移方案已设计（58 处引用的逐处映射表），不得边改边设计。
4. Wave 5c 的 semantic cache 端口抽象接口已定义（experiment decision / release decision 的 application 端口签名）。
5. 第二轮验收报告 §8 的 P2/P3 项已逐条归属到第三轮 Wave 或显式关闭。
