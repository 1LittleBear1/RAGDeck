# Governance 上下文 DDD 迁移实施计划（Codex 修订版）

> 版本：v1-codex  
> 日期：2026-07-03  
> 状态：可作为第一轮执行计划  
> 适用分支：dev  
> 基准说明：计划文档来自当前工作区，代码事实必须以 `dev` 分支为准。

---

## 1. 第一轮目标

Governance 第一轮只做“Governance Gate L1 + 兼容 wrapper”，不删除路由、不重命名对外值、不迁移整个策略中心。

第一轮目标：

1. 在 dev 已有 `backend/internal/contexts/governance/` 骨架内补充纯规则和端口。
2. 抽取治理门纯规则，保留 `/governance/gates`、`/governance/gate`、`/governance/gates/check`、`/phase4/acceptance` 路由。
3. `phase3/phase3admin/release/experiment/indexlifecycle` 旧包继续可编译。
4. 只用 wrapper 或 anti-corruption adapter 包裹旧能力。
5. 不修改 YAML、env、snapshot schema、JSON wire value。

---

## 2. dev 分支事实

1. `backend/internal/contexts/governance/{domain,application,infrastructure,interfaces}/doc.go` 已存在。
2. `phase3admin.UpdateFlag` 会修改 config 并触发 Milvus reconfigure；不能直接进入 domain。
3. `/phase4/acceptance` 在 `ragrouter/register.go` 中仍注册，不能直接删除。
4. `phase3/phase4` 命名也存在于 `internal/config` 的结构、snapshot、digest 中。
5. `experiment.Decide` 与 `release.Decide` 参与主检索链路，并影响 semantic cache strategy version。
6. `indexlifecycle.SwitchActive` 会先改 DB role，再改 `cfg.Milvus.Collections` 并重配 Milvus，有一致性窗口。
7. Governance gate 与 Phase4 acceptance 并非完全重复：gate 包含成本、审计、索引、实验、发布；phase4 acceptance 只覆盖部分门且错误处理不同。

---

## 3. 第一轮包含范围

### 3.1 domain

允许：

1. `GateInput`、`GateDecision`、`GateResult`、`GateEvaluator`。
2. 纯阈值规则和 no-data/partial-data/DAO-error 语义。
3. `FlagState`、状态迁移、回滚变更计算的纯函数。

禁止：

1. `*config.Config`。
2. Milvus reconfigure。
3. GORM、Hertz、Redis、config.Global。
4. 检索策略实现、索引构建、报表生成、审计采集。

### 3.2 application

允许：

1. `GateService` 聚合治理门数据。
2. `StrategyGovernanceService` 只做决策编排，不直接改 config。
3. `IndexSwitchGovernanceService` 只做 can switch/approve/rollback 编排。

禁止第一轮：

1. 改包名删除 `phase3/phase3admin`。
2. 删除 phase4 acceptance handler。
3. 修改 release/experiment 对外 JSON 值。
4. 暗示内存态已经持久化解决。

### 3.3 infrastructure

允许：

1. 旧包 wrapper。
2. config mutation adapter。
3. Milvus reconfigure adapter。
4. 内存 repo 兼容现状。

---

## 4. 修订后的迁移步骤

### 步骤 1：冻结路由和 wire value

1. 记录 `/strategy/*`、`/experiments/*`、`/index-lifecycle/*`、`/vector/*`、`/governance/gates`、`/governance/gate`、`/phase4/acceptance`。
2. 记录 `phase1/phase2` 等 JSON value，不改对外值。
3. 记录 config snapshot/digest 中的 phase 字段。

验证：

```powershell
cd backend
go test ./api/handler/kb/...
go test ./internal/config/...
go build ./...
```

### 步骤 2：抽取 GateEvaluator

1. 在 `contexts/governance/domain` 新增纯门禁规则。
2. 明确 no-data、partial-data、DAO-error 的兼容语义。
3. 不直接复用 `gateRecorder` 作为最终规则。

验证：

```powershell
cd backend
go test ./internal/contexts/governance/domain/...
go test ./api/handler/kb -run Governance
go build ./...
```

### 步骤 3：建立 GateService 和 wrapper

1. `GetGovernanceGate` 转调 `GateService`。
2. `CheckGovernanceGates` 保持 target_type/target_id 回显和当前作用域语义。
3. `/phase4/acceptance` 保留兼容 handler，可内部复用新规则但响应字段不变。

验证：

```powershell
cd backend
go test ./internal/contexts/governance/application/...
go test ./api/handler/kb/...
go build ./...
```

### 步骤 4：为 strategy/experiment/release/index switch 建防腐端口

1. 只定义端口和 wrapper，不迁移执行逻辑。
2. `phase3admin` config mutation 和 Milvus reconfigure 留在 infrastructure adapter。
3. `indexlifecycle` Register/Build/HealthCheck 属 Index Ops，不进 Governance 首轮。

验证：

```powershell
cd backend
go test ./internal/rag/...
go test ./internal/contexts/governance/...
go test ./internal/config/...
go build ./...
```

### 步骤 5：补失败和主链路回归

1. strategy rollback reconfigure 失败不污染状态。
2. index switch DB/Milvus 任一步失败可恢复或记录补偿。
3. retrieve 主链路 release/experiment/strategy flag/semantic cache strategy version 不变。

验证：

```powershell
cd backend
go test ./internal/rag/...
go test ./api/handler/kb/...
go test ./...
go build ./...
```

---

## 5. 后续迭代

以下内容不进入第一轮：

1. 删除 `/phase4/acceptance`。
2. 重命名 `phase3/phase3admin` 包。
3. 修改 YAML/env/snapshot schema 中的 phase 字段。
4. 把 index build/health check 放进 Governance。
5. 将内存态仓储替换为真正持久化。
6. 改变 release/experiment 决策 wire value。

---

## 6. 最终验收

```powershell
cd backend
go test ./internal/contexts/governance/...
go test ./internal/rag/...
go test ./internal/config/...
go test ./api/handler/kb/...
go test ./...
go build ./...
```

验收必须说明：

1. `/phase4/acceptance` 是否仍可用。
2. strategy/experiment/index/governance 路由是否不变。
3. phase JSON value 和配置字段是否不变。
4. retrieve 主链路 release/experiment 是否不变。
5. 是否修改 HTTP API 或数据库结构。
