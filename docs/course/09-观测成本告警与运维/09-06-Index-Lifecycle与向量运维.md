# 09-06 Index Lifecycle 与向量运维

这一节讲向量索引的生命周期。企业 RAG 平台不能在生产 Collection 上随手改索引参数；它需要注册、构建候选、健康检查、切换、回滚和审计。

## 1. 学完这一节你应该能看懂什么

| 能力 | 对应项目文件 |
|---|---|
| 看懂索引注册、候选构建、健康检查、切换、回滚 | `backend/internal/rag/indexlifecycle/service.go` |
| 看懂 Admin 索引运维 API | `backend/api/handler/kb/handler_index_lifecycle.go` |
| 看懂向量运维页面 | `admin/src/components/admin/vector-ops-page.tsx` |
| 知道索引 profile 如何来自 benchmark | `backend/internal/milvus/benchmark/profiles.go` |
| 能参考运维任务文档设计验收 | `docs/docs_teach/TASK-018-index-lifecycle-ops.md` |
| 能理解切换保护开关 | `config.Global.RAG.FeatureFlags.EnableCollectionSwitchGuard` |

## 2. 先用业务场景讲清楚它为什么存在

检索慢了，团队想把 Milvus 索引从 baseline 调成 high recall 或 low latency。危险做法是直接改线上 Collection 参数。这样一旦 recall 下降、P95 变高或维度配置不匹配，线上检索会立刻受影响。

Index Lifecycle 的做法是：

1. 当前线上索引作为 active。
2. 新参数构建 candidate。
3. 健康检查确认 collection、维度、MetricType、load 状态。
4. 人工或流程切换 active。
5. 如果异常，回滚到 rollback 版本。
6. 所有操作写审计和 operation log。

## 3. 先补齐必须懂的基础概念

| 概念 | 通俗解释 | 项目里的字段 |
|---|---|---|
| Active Index | 当前线上使用的索引版本 | `collection_role=active` |
| Candidate Index | 待验证的新索引版本 | `collection_role=candidate` |
| Rollback Index | 可回退版本 | `collection_role=rollback` |
| Index Registry | 索引版本登记表 | `KBIndexRegistry` |
| Operation Log | 索引操作记录 | `KBIndexOperationLog` |
| Health Check | 切换前后检查 | `HealthReport` |
| Collection Switch Guard | 切换保护开关 | `EnableCollectionSwitchGuard` |

这里的“索引版本”不是 Git 版本，而是向量数据库 Collection/索引配置在运维意义上的版本。

## 4. 本项目真实功能链路总览

### 4.0 DDD 重构后的索引运维边界

旧的 `internal/rag/indexlifecycle/service.go` 仍负责索引构建、健康检查等 Index Ops 能力；DDD Governance 新增的是“是否允许切换、执行 active 切换、回滚”的应用编排。源码注释明确说明 `IndexSwitchGovernanceService` 不直接执行 Milvus reconfigure。

| 责任 | 当前代码 |
|---|---|
| 构建/检查等 Index Ops | `backend/internal/rag/indexlifecycle/service.go` |
| 切换治理应用服务 | `backend/internal/contexts/governance/application/index_switch_service.go` |
| 切换领域端口/结果 | `backend/internal/contexts/governance/domain/ports.go`、`release_stage.go` |
| 旧实现适配 | `backend/internal/contexts/governance/infrastructure/index_switch_adapter.go` |
| 服务组装 | `backend/internal/contexts/governance/infrastructure/factory.go` |
| 当前 HTTP 接线 | `backend/api/handler/kb/handler_vector_contract.go`、`handler_index_lifecycle.go` |

```mermaid
flowchart TD
  A[Index Ops 构建候选索引] --> B[健康检查]
  B --> C[Handler 发起切换]
  C --> D[IndexSwitchGovernanceService]
  D --> E[CanSwitch / reason 校验]
  E --> F[IndexSwitchAdapter]
  F --> G[现有 active 切换实现]
  G --异常或回退--> H[RollbackActive]
```

阅读顺序：`handler_vector_contract.go` 的切换调用点 → `application/index_switch_service.go` → `domain/ports.go` → `infrastructure/index_switch_adapter.go` → `rag/indexlifecycle/service.go`。AI 修改时要验证 reason、operator、审计、可切换条件和回滚路径；不要声称 Governance 服务负责索引构建或 Milvus 参数重配。

### 4.1 架构图

```mermaid
flowchart TD
  Admin[VectorOpsPage] --> API[handler_index_lifecycle.go]
  API --> Service[indexlifecycle service]
  Service --> Registry[KBIndexRegistry]
  Service --> Log[KBIndexOperationLog]
  Service --> Milvus[Milvus Manager]
  Service --> Bench[benchmark Profile]
  API --> Audit[KBAuditEvent]
```

### 4.2 主流程图

```mermaid
flowchart TD
  A[注册当前配置] --> B[active 版本]
  B --> C[构建 candidate]
  C --> D[健康检查]
  D --> E{检查通过}
  E -->|否| F[保持 active 不变]
  E -->|是| G[切换 active]
  G --> H[旧 active 变 rollback]
  H --> I{线上异常}
  I -->|是| J[RollbackActive]
  I -->|否| K[保留新 active]
```

## 5. 本项目核心代码精读

文件：`backend/internal/rag/indexlifecycle/service.go`

```go
func SwitchActive(ctx context.Context, cfg *config.Config, indexVersion string, operatorID uint, reason string) (SwitchResult, error) {
	if !cfg.RAG.FeatureFlags.EnableCollectionSwitchGuard {
		// 这是高风险运维动作的保护开关。
		// 如果没有显式开启，任何代码路径都不能切换线上 collection。
		return SwitchResult{}, fmt.Errorf("collection switch guard is disabled")
	}
	record, err := model.KBIndexRegistryDao.GetByVersion(indexVersion)
	if err != nil {
		return SwitchResult{}, err
	}
	active, _ := model.KBIndexRegistryDao.GetByRole(model.CollectionRoleActive)
	if active != nil && active.IndexVersion == record.IndexVersion {
		return SwitchResult{ActiveIndexVersion: record.IndexVersion, PreviousIndexVersion: record.IndexVersion, SwitchedAt: time.Now().UTC()}, nil
	}
	if active != nil {
		// 旧 active 不能直接丢弃，而是标成 rollback。
		// 下游回滚接口依赖这个角色找到可恢复版本。
		active.CollectionRole = model.CollectionRoleRollback
		active.BuildStatus = model.IndexBuildStatusRolledBack
		_ = model.KBIndexRegistryDao.Save(active)
	}
	record.CollectionRole = model.CollectionRoleActive
	record.BuildStatus = model.IndexBuildStatusSwitched
	if err := model.KBIndexRegistryDao.Save(record); err != nil {
		return SwitchResult{}, err
	}
	cfg.Milvus.Collections["knowledge"] = record.CollectionName
	if err := milvus.ReconfigureGlobalManager(ctx, cfg); err != nil {
		return SwitchResult{}, err
	}
	_ = model.KBIndexOperationLogDao.Create(&model.KBIndexOperationLog{
		IndexVersion:    record.IndexVersion,
		CollectionName:  record.CollectionName,
		Operation:       "switch_active",
		FromRole:        roleString(active),
		ToRole:          string(model.CollectionRoleActive),
		OperatorID:      operatorID,
		OperationReason: reason,
		RollbackTarget:  fallbackIndexVersion(active),
	})
	return SwitchResult{
		ActiveIndexVersion:   record.IndexVersion,
		PreviousIndexVersion: fallbackIndexVersion(active),
		SwitchedAt:           time.Now().UTC(),
	}, nil
}
```

文件：`backend/internal/rag/indexlifecycle/service.go`

```go
func HealthCheck(ctx context.Context, cfg *config.Config, indexVersion string) (HealthReport, error) {
	record, err := model.KBIndexRegistryDao.GetByVersion(indexVersion)
	if err != nil {
		return HealthReport{}, err
	}
	manager, err := milvus.GetMilvusManager()
	if err != nil {
		return HealthReport{}, err
	}
	report := HealthReport{
		IndexVersion:    record.IndexVersion,
		CollectionName:  record.CollectionName,
		CollectionRole:  string(record.CollectionRole),
		// 维度和 MetricType 是向量检索硬契约。
		// 维度不匹配会导致写入或搜索失败，MetricType 不一致会导致相似度含义变化。
		DimensionMatch:  record.EmbeddingDimension == cfg.Embedding.Dimensions,
		MetricTypeMatch: record.MetricType == cfg.Milvus.MetricType,
		CheckedAt:       time.Now().UTC(),
	}
	report.CollectionExists, report.LoadHealthy, report.QuerySmokeHealthy, report.Message = inspectCollection(ctx, manager.GetClient(), record.CollectionName)
	if report.CollectionExists && report.DimensionMatch && report.MetricTypeMatch && report.LoadHealthy {
		report.QuerySmokeHealthy = true
	}
	_ = model.KBIndexOperationLogDao.Create(&model.KBIndexOperationLog{
		IndexVersion:    record.IndexVersion,
		CollectionName:  record.CollectionName,
		Operation:       "health_check",
		ToRole:          string(record.CollectionRole),
		HealthStatus:    report.Message,
		OperationReason: "manual_health_check",
	})
	return report, nil
}
```

## 6. 专业字段和设计细节拆解

| 字段 | 含义 | 运维意义 |
|---|---|---|
| `index_version` | 索引版本 ID | 切换、回滚、审计的主键 |
| `collection_name` | Milvus Collection | 实际检索数据位置 |
| `collection_role` | active/candidate/rollback | 生命周期状态 |
| `embedding_dimension` | 向量维度 | 必须匹配当前 embedding 模型 |
| `metric_type` | COSINE/IP/L2 等 | 相似度语义 |
| `index_type` | HNSW/IVF_FLAT 等 | 性能与召回特征 |
| `build_status` | building/ready/switched/failed | 是否允许切换 |
| `operation_reason` | 操作原因 | 审计和复盘 |

索引生命周期最重要的不变量：线上 active 必须随时有可回滚目标，切换前必须确认维度和 MetricType。

## 7. 当时 AI 为什么可能会这样设计

这个模块引入 registry 和 operation log，是为了把“改索引参数”变成可治理的运维流程。`SwitchActive` 里显式检查 feature flag，说明切换 Collection 被视为高风险操作。把旧 active 改成 rollback，则让回滚路径变成代码可执行，而不是依赖人工记忆。

当前 `inspectCollection` 还比较轻量，生产可以继续扩展 schema 检查、索引加载状态、smoke query 和 benchmark 对比。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

读代码 prompt：

```text
请阅读 `backend/internal/rag/indexlifecycle/service.go`、`backend/api/handler/kb/handler_index_lifecycle.go`、`admin/src/components/admin/vector-ops-page.tsx`。
请输出：
1. Index Registry 的状态机。
2. active/candidate/rollback 三种 role 如何变化。
3. 健康检查当前覆盖哪些项，缺哪些项。
4. 切换和回滚如何写 operation log 与 audit event。
5. 如果要接入 benchmark 结果作为切换门禁，应该怎么设计。
```

扩展 prompt：

```text
请为 Index Lifecycle 增加切换前 benchmark gate。
要求：
- 不破坏现有 register/build/health/switch/rollback API。
- candidate 必须有最近一次 benchmark report。
- P95 不能超过 active 20%，Recall@K 不能低于 active。
- gate 失败时返回清晰错误并写 operation log。
- 补充 handler 测试和 service 测试。
```

## 9. 如何检查 AI 写得对不对

| 检查项 | 为什么重要 |
|---|---|
| 切换是否受 feature flag 保护 | 防止误操作线上 collection |
| 旧 active 是否成为 rollback | 回滚路径依赖它 |
| 维度和 MetricType 是否检查 | 向量检索硬契约 |
| 操作是否写 log 和 audit | 运维动作必须可追踪 |
| 回滚是否真正调用 `SwitchActive` | 保持状态流一致 |
| Admin 页面是否展示 active/candidate | 人要能看懂当前状态 |

## 10. 常见问题和排障方法

| 症状 | 可能原因 | 查看位置 | 修复成功 |
|---|---|---|---|
| 切换接口报 guard disabled | 未开启切换保护开关 | config feature flag | 显式开启后可切换 |
| 健康检查失败 | Collection 不存在或维度不匹配 | `HealthCheck` 返回 | 报告显示 healthy |
| 回滚失败 | 没有 rollback 角色记录 | registry 表 | 旧 active 被记录为 rollback |
| Admin 页面无数据 | 未注册当前配置 | `RegisterIndexFromConfig` | registry 出现 active |
| 切换后检索异常 | 未做 benchmark/smoke | operation log、metrics | 回滚并补 gate |

## 11. 本节总结和练习

三个要点：

1. 向量索引参数变更必须走生命周期，不要直接改线上 Collection。
2. active/candidate/rollback 是向量运维的核心状态机。
3. 切换前要看健康检查和 benchmark，切换后要有回滚和审计。

练习：

1. 画出 `SwitchActive` 的状态变化图。
2. 在 Admin 页面找到 Health、Activate、Rollback 对应的 API。
3. 让 AI 设计“切换前 benchmark gate”，你检查它是否覆盖维度、MetricType、P95、Recall 和回滚。

