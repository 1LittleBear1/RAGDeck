# Governance 上下文 DDD 迁移实施计划

> 版本：v1
> 日期：2026-06-30
> 状态：待评审
> 分支：dev
> 依赖：[28-DDD重构设计与分支集成方案.md](../28-DDD重构设计与分支集成方案.md)
> 迁移顺序：第 5 步（最后，需谨慎防止变成新杂物间）

---

## 1. 迁移目标

将 Governance（治理）上下文从当前混合架构迁移到 DDD 分层结构。

Governance 上下文只包含**对"变更"进行受控管理和门控**的能力：门禁聚合判断、发布灰度控制、实验 A/B 分流、策略 Flag 管控、索引切换守卫。

### 1.1 治理的核心语义

- 变更是否允许上线（门禁）
- 变更上线的节奏（灰度/实验）
- 变更异常时的回退（回滚）
- 变更的版本追踪与审计（版本/操作记录）

### 1.2 不包含

- 变更本身的实现（检索策略实现、索引构建实现）
- 变更效果的度量数据采集（成本追踪、审计事件）
- 数据的报表呈现（周报）
- 证据拒绝门（属于 Retrieval 检索质量门控）

### 1.3 验收标准

1. 策略中心相关接口兼容。
2. 发布控制和治理门测试通过。
3. domain 层不依赖 GORM、Hertz、Milvus SDK、Redis。
4. governance.go 杂物间被拆解，常量按上下文分发。
5. phase3/phase3admin 阶段性命名消除。

---

## 2. 当前代码分析

### 2.1 文件清单

| 模块 | 文件 | 行数 | 当前位置 |
|---|---|---|---|
| 治理常量+补偿队列 | governance.go | 180 | `internal/rag/governance/` |
| 发布控制 | controller.go | 252 | `internal/rag/release/` |
| 实验平台 | state.go | 594 | `internal/rag/experiment/` |
| 索引生命周期 | service.go | 254 | `internal/rag/indexlifecycle/` |
| 策略契约 | contract.go | 83 | `internal/rag/phase3/` |
| 策略管控 | state.go | 541 | `internal/rag/phase3admin/` |
| 治理门 Handler | handler_governance_gate.go | ~150 | `api/handler/kb/` |
| 策略 Handler | handler_strategy.go + handler_strategy_insights.go | ~800 | `api/handler/kb/` |
| 索引 Handler | handler_index_lifecycle.go + handler_vector_contract.go | ~600 | `api/handler/kb/` |
| 实验 Handler | handler_experiment.go | ~200 | `api/handler/kb/` |
| 验收 Handler | handler_phase4_acceptance.go | ~150 | `api/handler/kb/` |
| 报告 Handler | handler_reports_contract.go | ~300 | `api/handler/kb/` |
| **合计** | **~14** | **~4100** | |

### 2.2 核心发现

1. **governance.go 是"杂物间"**：180 行中没有任何治理领域逻辑，只是按 phase4 阶段打包的常量集合 + 一个补偿队列。包含：
   - 11 个跨上下文的特性开关常量
   - 7 个指标常量（应属 Observability）
   - 19 个动作常量（应属 Audit）
   - 6 个 API 前缀常量（应属路由层）
   - `TraceContext`（应属 Shared Kernel）
   - `CompensationTask`（应属 Infrastructure）

2. **门禁规则散落在 Handler**：`handler_governance_gate.go` 硬编码了成本阈值（<25）、审计覆盖率（>=0.6）、索引健康分（>=0.5）等治理领域核心规则。

3. **phase3/phase3admin 阶段性命名**：`phase3` 是"检索策略特性开关契约"，`phase3admin` 是"策略 Flag 状态管理"，命名不表达业务含义。

4. **内存态全局变量**：experiment、release、phase3admin 都用 `map + mutex` 管理状态，无法持久化、无法多实例。

5. **indexlifecycle 几乎没有 domain 层**：整个文件是 infrastructure 代码伪装成 service，唯一属于治理的是 `SwitchActive` 中的 guard 检查。

6. **handler_phase4_acceptance.go 重复实现门禁计算**：与 `handler_governance_gate.go` 的逻辑重复。

7. **handler_refusal.go 不属于治理**：证据拒绝门是检索质量门控。

### 2.3 真正的治理能力 vs 不该放入 Governance

| 能力 | 当前位置 | 归属 | 理由 |
|---|---|---|---|
| 治理门聚合判断 | handler_governance_gate.go | **Governance** | 核心治理能力 |
| 门禁规则（阈值） | 散落在 handler | **Governance domain** | 治理领域规则 |
| 发布灰度控制 | release/controller.go | **Governance** | 变更治理 |
| 运行时覆盖/回滚 | release/controller.go | **Governance** | 变更治理 |
| 实验 A/B 分流 | experiment/state.go | **Governance** | 变更治理 |
| 实验回滚 | experiment/state.go | **Governance** | 变更治理 |
| 策略 Flag 管控 | phase3admin/state.go | **Governance** | 变更治理 |
| 策略回滚 | phase3admin/state.go | **Governance** | 变更治理 |
| Collection 切换守卫 | indexlifecycle SwitchActive | **Governance** | 变更治理 |
| 证据拒绝门 | handler_refusal.go | **Retrieval** | 检索质量 |
| 引用一致性 | phase3.FlagCitationConsistency | **Retrieval** | 检索质量 |
| 周报生成 | handler_reports_contract.go | **Reporting** | 报表聚合 |
| Phase4 验收 | handler_phase4_acceptance.go | **删除/归档** | 阶段性产物 |
| 索引注册/构建/健康检查 | indexlifecycle Register/Build/HealthCheck | **Index Ops** | 运维能力 |
| Action* 常量 | governance.go | **Audit** | 审计动作枚举 |
| TraceContext | governance.go | **Shared Kernel** | 跨上下文追踪 |
| CompensationTask | governance.go | **Infrastructure** | 通用补偿组件 |

---

## 3. 迁移步骤

### 步骤 1：拆解 governance.go 杂物间

**目标**：将 governance.go 按上下文分发常量，提取共享类型。

**操作**：

1. 将 `Action*` 常量移到 Audit 上下文的 domain（或 `platform/audit`）。
2. 将 `Metric*` 常量移到 `platform/observability`。
3. 将 `*APIPrefix` 常量移到路由注册层。
4. 将 `Flag*` 常量按归属分发到各上下文：
   - `FlagExperimentPlatform` → Governance domain（实验）
   - `FlagIndexLifecycle` → Governance domain（索引治理）
   - `FlagCollectionSwitchGuard` → Governance domain（切换守卫）
   - `FlagParentChildRetrieval`、`FlagStrategicTopK`、`FlagEvidenceRefusal` → Retrieval domain
   - `FlagCitationConsistency` → Retrieval domain
   - `FlagCostGovernance`、`FlagAuditTrail` → 各自上下文
5. 将 `TraceContext` 移到 `platform/shared/` 或 `contexts/shared/`。
6. 将 `CompensationTask` + 内存队列移到 `platform/compensation/`，抽象为接口。
7. 删除 `phase4FeatureFlags`/`phase4MetricKeys` 阶段性聚合切片。

**验证**：
- `go build ./...` 通过
- `governance` 包不再存在或仅保留治理 domain 类型

### 步骤 2：domain 层 — 门禁规则与治理模型

**目标**：将散落在 Handler 的门禁规则提取为 domain service。

**操作**：

1. 创建 `contexts/governance/domain/gate.go`：
   ```go
   type GateDimension string
   const (
       GateCost       GateDimension = "cost"
       GateAudit      GateDimension = "audit"
       GateIndex      GateDimension = "index"
       GateExperiment GateDimension = "experiment"
       GateRelease    GateDimension = "release"
   )

   type GateRule struct {
       Dimension GateDimension
       Threshold float64
       Evaluate  func(metrics GateMetrics) bool
   }

   type GateResult struct {
       Dimension  GateDimension
       Passed     bool
       Detail     string
       Threshold  float64
       Actual     float64
   }

   type GateEvaluator struct {
       rules []GateRule
   }

   func (e *GateEvaluator) Evaluate(ctx context.Context, metrics GateMetrics) []GateResult
   ```
2. 从 `handler_governance_gate.go` 提取门禁阈值规则：
   - 成本门禁：`latestCostPer1K < 25`
   - 审计门禁：`auditCoverageRate >= 0.6`
   - 索引门禁：`collectionHealthScore >= 0.5`
   - 实验门禁：`errorRateDelta > 0.2`
   - 发布门禁：`!rollbackRecommended`
3. 创建 `contexts/governance/domain/release.go`，从 `release/controller.go` 提取纯逻辑：
   - `Decision`、`RuntimeOverride` 模型
   - `Decide()`、`evaluateStage()`、`matchesStableBucket()` 纯函数
   - 重命名 `StrategyPhase1`→`StrategyBaseline`，`StrategyPhase2`→`StrategyCandidate`
4. 创建 `contexts/governance/domain/experiment.go`，从 `experiment/state.go` 提取纯逻辑：
   - `ConfigRecord`、`Override`、`Decision`、`Summary` 模型
   - `decideOne()`、`validateRecord()`、`matchesBucket()` 纯函数
5. 创建 `contexts/governance/domain/strategy.go`，从 `phase3admin/state.go` 提取纯逻辑：
   - `FlagState`、`VersionRecord` 模型
   - `buildRollbackChanges()`、`isHighRiskFlag()`、`resolveStatus()` 纯函数
   - 重命名 `phase3` → `strategy`，`phase3admin` → `strategyadmin`
6. 创建 `contexts/governance/domain/index_governance.go`，从 `indexlifecycle/service.go` 提取治理规则：
   - `CollectionRole` 转换规则（active→rollback, candidate→active）
   - switch guard 策略

**验证**：
- `go build ./internal/contexts/governance/domain/...` 通过
- domain 层不依赖 config.Global / GORM / Milvus

### 步骤 3：application 层 — 治理用例编排

**目标**：将各治理模块的编排逻辑提取到 application 层。

**操作**：

1. 创建 `contexts/governance/application/gate_service.go`：
   ```go
   type GateService struct {
       evaluator    *domain.GateEvaluator
       costRepo     CostMetricsRepository
       auditRepo    AuditMetricsRepository
       indexRepo    IndexHealthRepository
       experimentSvc *ExperimentService
       releaseSvc   *ReleaseService
   }

   func (s *GateService) EvaluateGate(ctx context.Context, kbID uint64) (*GateSummary, error)
   ```
2. 创建 `contexts/governance/application/release_service.go`，从 `release/controller.go` 提取：
   - `SetRuntimeOverride`/`ClearRuntimeOverride`（注入 repo 替代全局变量）
   - `RollbackPlan`/`StagePlan`
3. 创建 `contexts/governance/application/experiment_service.go`，从 `experiment/state.go` 提取：
   - `Save`/`Rollback`/`BuildSummary`（拆分职责，注入 repo）
4. 创建 `contexts/governance/application/strategy_service.go`，从 `phase3admin/state.go` 提取：
   - `UpdateFlag`/`Rollback`（拆分胖函数，注入 repo + event publisher）
5. 创建 `contexts/governance/application/index_switch_service.go`，从 `indexlifecycle/service.go` 提取：
   - `SwitchActiveIndex`/`RollbackActiveIndex`（编排 domain 规则 + infra）

**验证**：
- `go build ./internal/contexts/governance/application/...` 通过

### 步骤 4：infrastructure 层 — 状态持久化与适配

**目标**：实现 Repository 接口，替代全局 map+mutex。

**操作**：

1. 创建 `contexts/governance/infrastructure/experiment_repo.go`，内存实现 `ExperimentRepository`（替代包级 `experiments` map）。
2. 创建 `contexts/governance/infrastructure/runtime_override_repo.go`，内存实现 `RuntimeOverrideRepository`。
3. 创建 `contexts/governance/infrastructure/strategy_flag_repo.go`，内存实现 `StrategyFlagRepository`。
4. 创建 `contexts/governance/infrastructure/index_registry_repo.go`，GORM 实现（从 `model/kb_index_registry.go` DAO 提取）。
5. 创建 `contexts/governance/infrastructure/milvus_index_adapter.go`，封装 Milvus collection 重配置。
6. 创建 `contexts/governance/infrastructure/compensation_queue.go`，从 `governance.go` 迁入补偿队列实现。

**验证**：
- `go build ./internal/contexts/governance/infrastructure/...` 通过

### 步骤 5：适配器层与清理

**目标**：Handler 变薄，消除重复，清理阶段性产物。

**操作**：

1. 修改 `handler_governance_gate.go`，改为调用 `application.GateService`，不再硬编码阈值。
2. 修改 `handler_strategy.go` 和 `handler_strategy_insights.go`，改为调用 `application.StrategyService`。
   - 将 `handler_strategy_insights.go` 的 650 行计算逻辑提取到 application/domain service。
3. 修改 `handler_index_lifecycle.go` 和 `handler_vector_contract.go`，改为调用 `application.IndexSwitchService`。
4. 修改 `handler_experiment.go`，改为调用 `application.ExperimentService`。
5. 删除 `handler_phase4_acceptance.go`（阶段性产物，其 `gateRecorder` 重复逻辑已合并到 `GateEvaluator`）。
6. 将 `handler_refusal.go` 移到 Retrieval 上下文的 handler。
7. 将 `handler_reports_contract.go` 移到独立的 Reporting handler。
8. 重命名 `phase3` → `strategy`，`phase3admin` → `strategyadmin`（或合并到 governance domain）。
9. 更新所有测试 import 路径。

**验证**：
```powershell
cd backend
go test ./internal/contexts/governance/...
go test ./api/handler/kb/...
go build ./...
```

---

## 4. 文件迁移映射

### 4.1 目标文件结构

```text
backend/internal/contexts/governance/
├── domain/
│   ├── doc.go
│   ├── gate.go                    (门禁规则 + GateEvaluator)
│   ├── release.go                 (发布决策模型 + Decide 纯函数)
│   ├── experiment.go              (实验模型 + Decide 纯函数)
│   ├── strategy.go                (策略 Flag 模型 + 回滚规则)
│   ├── index_governance.go        (Collection 角色转换 + switch guard)
│   └── repository.go              (仓储接口)
├── application/
│   ├── doc.go
│   ├── gate_service.go            (门禁聚合用例)
│   ├── release_service.go         (发布控制用例)
│   ├── experiment_service.go      (实验管理用例)
│   ├── strategy_service.go        (策略管控用例)
│   └── index_switch_service.go    (索引切换用例)
├── infrastructure/
│   ├── doc.go
│   ├── experiment_repo.go         (内存实现)
│   ├── runtime_override_repo.go   (内存实现)
│   ├── strategy_flag_repo.go      (内存实现)
│   ├── index_registry_repo.go     (GORM 实现)
│   ├── milvus_index_adapter.go    (Milvus 适配)
│   └── compensation_queue.go      (补偿队列实现)
└── interfaces/
    ├── doc.go
    └── dto.go                     (治理相关 DTO)
```

### 4.2 常量分发映射

| 常量 | 当前位置 | 目标位置 |
|---|---|---|
| `ActionKBCreate` 等 19 个 | governance.go | Audit 上下文 domain |
| `MetricQualityScore` 等 7 个 | governance.go | `platform/observability` |
| `CostAPIPrefix` 等 6 个 | governance.go | 路由注册层 |
| `FlagExperimentPlatform` | governance.go | Governance domain |
| `FlagIndexLifecycle` | governance.go | Governance domain |
| `FlagCollectionSwitchGuard` | governance.go | Governance domain |
| `FlagParentChildRetrieval` | phase3/contract.go | Retrieval domain |
| `FlagStrategicTopK` | phase3/contract.go | Retrieval domain |
| `FlagEvidenceRefusal` | phase3/contract.go | Retrieval domain |
| `FlagCitationConsistency` | phase3/contract.go | Retrieval domain |
| `FlagCostGovernance` | governance.go | Cost 上下文 domain |
| `FlagAuditTrail` | governance.go | Audit 上下文 domain |
| `TraceContext` | governance.go | `platform/shared` |
| `CompensationTask` | governance.go | `platform/compensation` |
| `phase4FeatureFlags` | governance.go | 删除 |
| `phase4MetricKeys` | governance.go | 删除 |

### 4.3 阶段性命名重命名

| 当前命名 | 目标命名 | 语义 |
|---|---|---|
| `phase3`（包名） | `strategy` | 策略特性开关契约 |
| `phase3admin`（包名） | 合并到 `governance.domain.strategy` | 策略 Flag 管控 |
| `StrategyPhase1` | `StrategyBaseline` | 基线策略 |
| `StrategyPhase2` | `StrategyCandidate` | 候选策略 |
| `StagePhase1` | `StageBaseline` | 基线阶段 |
| `handler_phase4_acceptance.go` | 删除 | 阶段性产物 |

---

## 5. 风险与应对

### 5.1 governance.go 拆分影响面大

**风险**：governance.go 被几乎所有 handler 引用，拆分后 import 路径变更面广。

**应对**：
- 先建立目标位置，保留 governance.go 作为临时 re-export wrapper。
- 逐步将引用方改为新路径。
- 最后删除 governance.go。

### 5.2 内存态 → Repository 接口

**风险**：experiment/release/phase3admin 用 `map+mutex` 管理状态，改为 Repository 后行为可能变化。

**应对**：
- Repository 的内存实现完全复用现有 map+mutex 逻辑。
- 只改变调用方式（全局变量 → 注入接口），不改存储逻辑。
- 后续可替换为持久化实现（Redis/DB）。

### 5.3 防止 Governance 变成新杂物间

**风险**：如果把所有"策略类代码"都塞进去，Governance 会变成新的垃圾箱。

**应对**：
- 严格按"对变更进行受控管理和门控"的语义界定边界。
- 检索策略本身（融合算法、重排规则）属于 Retrieval，不进 Governance。
- 索引构建/健康检查属于 Index Ops，不进 Governance。
- 周报属于 Reporting，不进 Governance。
- 每次新增代码到 Governance 时，问："这是在管控变更吗？"

---

## 6. 实施顺序

```text
步骤 1: 拆解 governance.go 杂物间
    ↓ 验证: go build（常量分发后编译通过）
步骤 2: domain 门禁规则与治理模型
    ↓ 验证: go build + domain 单测
步骤 3: application 治理用例编排
    ↓ 验证: go build + application 单测
步骤 4: infrastructure 状态持久化与适配
    ↓ 验证: go build + integration 测试
步骤 5: 适配器层与清理
    ↓ 验证: 全量测试 + 策略中心回归
```

---

## 7. 禁止事项

1. 不在 domain 层引入 GORM、Hertz、Milvus、Redis、config.Global。
2. 不删除已有测试。
3. 不修改 HTTP API 契约。
4. 不把检索策略、索引构建、周报生成放入 Governance。
5. 不保留 phase3/phase3admin/phase4 等阶段性命名。
6. 不让 Governance 成为新的杂物间——每次新增代码时必须验证"这是在管控变更吗"。
