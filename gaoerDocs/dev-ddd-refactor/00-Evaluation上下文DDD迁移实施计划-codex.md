# Evaluation 上下文 DDD 迁移实施计划

> 版本：v1
> 日期：2026-06-30
> 状态：Codex 修订版
> 分支：dev
> 依赖：[28-DDD重构设计与分支集成方案.md](../28-DDD重构设计与分支集成方案.md)

---

## 1. 迁移目标

将 Evaluation（评估）上下文从当前混合架构迁移到 DDD 分层结构，作为项目的第一个 DDD 样板。

Evaluation 上下文相对独立，与其他上下文耦合较少，适合作为 DDD 迁移的切入点。

### 1.1 验收标准

1. 评估相关测试全部通过。
2. 评估 API 请求和响应保持兼容（HTTP 路由、参数、响应结构不变）。
3. Handler 只做参数解析和响应转换，不承载业务规则。
4. domain 层不依赖 GORM、Hertz、Milvus、Redis。
5. 每个迁移步骤完成后，至少完成对应包测试、Evaluation Handler 测试和 `go build ./...`，不能只用编译结果替代行为回归。
6. 第一轮迁移只覆盖 HTTP Evaluation 主链路；CLI 去重、跨模块策略洞察解耦作为后续小迭代处理。

---

## 2. 当前代码分析

### 2.1 文件清单

#### Handler 层（当前在 `api/handler/kb/`）

| 文件 | 行数 | 职责 | 迁移目标 |
|---|---|---|---|
| `handler_eval_dataset.go` | 635 | 评估数据集/用例 CRUD、导入/导出、校验 | DTO + HTTP 适配 → `adapters/http/`；编排逻辑 → `application` |
| `handler_eval_run.go` | 318 | 评估运行 CRUD + 异步执行编排 | DTO + HTTP 适配 → `adapters/http/`；编排逻辑 → `application` |
| `handler_eval_report.go` | 351 | 评估报告查看、失败用例分析、导出 | DTO + HTTP 适配 → `adapters/http/`；编排逻辑 → `application` |
| `handler_eval_dataset_test.go` | ~100 | Dataset 流程测试 | 迁移后更新 import |
| `handler_eval_run_test.go` | ~145 | Run 生命周期测试 | 迁移后更新 import |
| `handler_eval_report_test.go` | ~110 | Report 端点测试 | 迁移后更新 import |

#### 引擎层（当前在 `internal/milvus/evaluation/`）

| 文件 | 行数 | 职责 | 迁移目标 |
|---|---|---|---|
| `types.go` | 354 | 核心领域类型（DatasetCase、StrategyProfile、QueryMetrics、Report 等） | → `domain`（直接迁移，无外部依赖） |
| `runner.go` | 317 | 评估运行器（Runner、Searcher 接口、Run 方法） | → `domain`（纯领域逻辑，通过 Searcher 接口依赖倒置） |
| `metrics.go` | 439 | 指标计算（Recall/MRR/NDCG/Citation 等） | → `domain`（纯计算函数） |
| `gate.go` | 222 | 质量门评估逻辑 | → `domain`（纯领域规则） |
| `profiles.go` | 103 | 默认策略配置 | → `domain`（领域默认配置） |
| `io.go` | 244 | 文件 I/O（数据集/配置/报告加载与保存） | → `infrastructure`（文件系统依赖） |
| `*_test.go` | 4 个 | 单元测试 | 迁移后更新 import |

#### 服务层（当前在 `internal/service/kb/`）

| 文件 | 行数 | 职责 | 迁移目标 |
|---|---|---|---|
| `eval_execution.go` | 392 | EvalRunExecutor 接口 + retrievalSearcher 适配器 | 接口 → `application`；适配器 → `infrastructure` |

#### 模型层（当前在 `internal/model/`）

| 文件 | 行数 | 职责 | 迁移目标 |
|---|---|---|---|
| `kb_eval_run.go` | 190 | KBEvalRun GORM 模型 + DAO | 实体去 GORM tag → `domain`；DAO → `infrastructure/persistence` |
| `kb_eval_dataset.go` | 139 | KBEvalDataset GORM 模型 + DAO | 同上 |
| `kb_eval_case.go` | 363 | KBEvalCase GORM 模型 + DAO + 自定义类型 | 同上 |

#### CLI（当前在 `cmd/retrieval-eval/`，第一轮暂不迁移）

| 文件 | 行数 | 职责 | 迁移目标 |
|---|---|---|---|
| `main.go` | 456 | 独立 CLI 工具，重复了 retrievalSearcher 逻辑 | 第一轮保持现状；HTTP Evaluation 链路稳定后，再单独复用 `infrastructure` 中的 Searcher 适配器 |

#### 跨模块引用

| 文件 | 引用方式 | 处理策略 |
|---|---|---|
| `handler_strategy_insights.go` | 直接读取评估报告文件 + 查 KBEvalRun 表 | 通过 application 层接口解耦 |
| `api/ragrouter/register.go` | 注册 13 条 eval 路由 | 保持不变，路由注册指向新的 Handler |

### 2.2 当前主要问题

1. **领域逻辑泄漏到 Handler**：`classifyFailureReason`、`resolveRunProfileName`、`validateEvalCaseAgainstDataset` 等纯领域规则写在 HTTP handler 中。
2. **Model 层反向依赖 Evaluation 引擎**：`kb_eval_run.go` 和 `kb_eval_case.go` 的自定义类型直接 import `internal/milvus/evaluation` 实现 GORM 的 `Value()/Scan()`。
3. **Handler 直接操作基础设施**：`findExistingRetrieveLogs` 直接调用 `model.GetDB()`；`loadEvalReport` 直接调用 `os.ReadFile`。
4. **代码重复**：`retrievalSearcher` + `buildSearcher` 在 service 和 CLI 中重复实现；第一轮只处理 HTTP Evaluation 链路，CLI 去重作为后续任务。
5. **全局可变状态**：`evalRunExecutor`、`listStrategyEvalRuns` 等包级变量缺乏依赖注入。

---

## 3. 迁移步骤

### 步骤 1：在 domain 层建立核心领域模型

**目标**：将纯领域类型和领域逻辑迁入 `contexts/evaluation/domain/`。

**操作**：

1. 创建 `contexts/evaluation/domain/types.go`，从 `internal/milvus/evaluation/types.go` 迁入所有核心类型：
   - `CitationTarget`、`DatasetCase`、`StrategyProfile`、`SearchOutcome`
   - `QueryMetrics`、`AggregateMetrics`、`StrategyResult`、`StrategyDelta`
   - `ComparisonSummary`、`GateThresholds`、`GateCheck`、`GateResult`、`Report`
2. 创建 `contexts/evaluation/domain/metrics.go`，从 `internal/milvus/evaluation/metrics.go` 迁入：
   - `ComputeRecallAtK`、`ComputeMRR`、`ComputeNDCG`（首字母大写，导出）
   - `ComputeCitationAccuracy`、`ComputeCitationPrecision`、`ComputeCitationRecall`
   - `AggregateQueryMetrics`、统计工具函数
3. 创建 `contexts/evaluation/domain/gate.go`，从 `internal/milvus/evaluation/gate.go` 迁入：
   - `DefaultGateThresholds`、`EvaluateGate`、`GateResult.Error`
4. 创建 `contexts/evaluation/domain/profiles.go`，从 `internal/milvus/evaluation/profiles.go` 迁入：
   - `DefaultProfiles`
5. 创建 `contexts/evaluation/domain/runner.go`，从 `internal/milvus/evaluation/runner.go` 迁入：
   - `Searcher` 接口、`SearcherFactory` 类型、`Runner` 结构体、`Run` 方法
   - `buildContribution`、`buildComparison`、`expectsRefusal` 等辅助函数

**验证**：

- `go build ./internal/contexts/evaluation/domain/...` 通过。
- `go test ./internal/contexts/evaluation/domain/...` 通过。
- domain 包不 import 任何外部框架（GORM、Hertz、Milvus、Redis）。
- 原有 `internal/milvus/evaluation/` 的测试通过（暂不删除原文件）。

**依赖规则检查**：

```go
// 只允许以下 import：
import (
    "context"
    "fmt"
    "math"
    "sort"
    "strings"
    "time"
)
```

### 步骤 2：在 domain 层定义仓储接口

**目标**：定义 Evaluation 上下文所需的仓储接口，实现依赖倒置。

**操作**：

1. 创建 `contexts/evaluation/domain/repository.go`，定义接口：

```go
// EvalRunRepository 评估运行仓储接口
type EvalRunRepository interface {
    Create(ctx context.Context, run *EvalRun) error
    GetByRunID(ctx context.Context, runID string) (*EvalRun, error)
    ListWithFilter(ctx context.Context, filter EvalRunFilter) ([]*EvalRun, error)
    MarkRunning(ctx context.Context, runID string, startedAt time.Time) error
    MarkSucceeded(ctx context.Context, runID string, reportPath string, finishedAt time.Time) error
    MarkFailed(ctx context.Context, runID string, errorMsg string, finishedAt time.Time) error
    UpdateProgress(ctx context.Context, runID string, progress EvalRunProgress) error
}

// EvalDatasetRepository 评估数据集仓储接口
type EvalDatasetRepository interface {
    Create(ctx context.Context, dataset *EvalDataset) error
    GetByID(ctx context.Context, id uint64) (*EvalDataset, error)
    ListWithFilter(ctx context.Context, filter EvalDatasetFilter) ([]*EvalDataset, error)
    UpdateMetadata(ctx context.Context, id uint64, metadata EvalDatasetMetadata) error
    MarkValidated(ctx context.Context, id uint64, caseCount int) error
    UpdateCaseCount(ctx context.Context, id uint64, count int) error
}

// EvalCaseRepository 评估用例仓储接口
type EvalCaseRepository interface {
    Create(ctx context.Context, evalCase *EvalCase) error
    GetByID(ctx context.Context, id uint64) (*EvalCase, error)
    ListAllByDatasetID(ctx context.Context, datasetID uint64) ([]*EvalCase, error)
    CountByDatasetID(ctx context.Context, datasetID uint64) (int64, error)
    ExistsByDatasetIDAndCaseKey(ctx context.Context, datasetID uint64, caseKey string) (bool, error)
}

// EvalReportStore 评估报告存储接口（文件系统抽象）
type EvalReportStore interface {
    Save(ctx context.Context, runID string, report *Report) error
    Load(ctx context.Context, runID string) (*Report, error)
}
```

> 注意：domain 仓储接口禁止使用 `map[string]interface{}` 作为更新参数。更新意图必须用业务语义方法或 domain 值对象表达，避免把 GORM/DAO 风格泄漏到领域层。

2. 创建 `contexts/evaluation/domain/entities.go`，定义纯领域实体（不带 GORM tag）：

```go
// EvalRun 评估运行实体
type EvalRun struct {
    RunID        string
    DatasetID    uint64
    Status       string
    ProfileName  string
    // ... 其他字段，不带 gorm tag
}

// EvalRunProgress 表达评估运行进度，不包含数据库字段名。
type EvalRunProgress struct {
    Progress     int
    CaseTotal    int
    CaseFinished int
}

// EvalDatasetMetadata 表达数据集可编辑元信息，不包含 GORM 更新字段。
type EvalDatasetMetadata struct {
    Name        string
    Description string
    Status      string
}

// EvalDataset 评估数据集实体
type EvalDataset struct {
    ID          uint64
    Name        string
    Description string
    KbID        *uint64
    CaseCount   int
    Status      string
}

// EvalCase 评估用例实体
type EvalCase struct {
    ID          uint64
    DatasetID   uint64
    CaseKey     string
    Input       string
    // ... 其他字段
}
```

**验证**：

- `go build ./internal/contexts/evaluation/domain/...` 通过。
- `go test ./internal/contexts/evaluation/domain/...` 通过。
- 仓储接口只依赖 domain 类型，不依赖外部框架。

### 步骤 3：在 application 层建立用例编排

**目标**：将评估运行的编排逻辑从 Handler 迁入 application 层。

**操作**：

1. 创建 `contexts/evaluation/application/eval_run_service.go`：

```go
// EvalRunService 评估运行应用服务
type EvalRunService struct {
    runRepo     domain.EvalRunRepository
    datasetRepo domain.EvalDatasetRepository
    caseRepo    domain.EvalCaseRepository
    reportStore domain.EvalReportStore
    executor    domain.EvalRunExecutor  // Searcher 的工厂
}

// CreateAndExecuteRun 创建并执行评估运行（替代 handler 中的 executeEvalRun）
func (s *EvalRunService) CreateAndExecuteRun(ctx context.Context, req CreateRunRequest) (*domain.EvalRun, error) {
    // 1. 校验数据集存在
    // 2. 创建 EvalRun 记录（状态 = pending）
    // 3. 启动异步执行
    // 4. 返回创建的 EvalRun
}

// ExecuteRun 执行评估运行的核心编排（替代 handler 中的 executeEvalRun 函数）
func (s *EvalRunService) ExecuteRun(ctx context.Context, runID string) error {
    // 1. 更新状态为 running
    // 2. 加载用例
    // 3. 调用 executor 执行
    // 4. 保存报告
    // 5. 更新状态为 succeeded/failed
}
```

2. 创建 `contexts/evaluation/application/eval_dataset_service.go`：

```go
// EvalDatasetService 评估数据集应用服务
type EvalDatasetService struct {
    datasetRepo domain.EvalDatasetRepository
    caseRepo    domain.EvalCaseRepository
}

// CreateDataset 创建数据集
// ImportCases 批量导入用例（替代 handler 中的循环逻辑）
// ExportCases 导出用例
// ValidateDataset 校验数据集（替代 handler 中的 ValidateEvalDataset）
```

3. 创建 `contexts/evaluation/application/eval_report_service.go`：

```go
// EvalReportService 评估报告应用服务
type EvalReportService struct {
    runRepo     domain.EvalRunRepository
    reportStore domain.EvalReportStore
}

// GetReport 获取评估报告
// ListFailureCases 获取失败用例列表（替代 handler 中的 ListEvalFailureCases）
// ExportReport 导出报告
```

**验证**：

- `go build ./internal/contexts/evaluation/application/...` 通过。
- `go test ./internal/contexts/evaluation/application/...` 通过。
- application 层只依赖 domain 层和 domain 定义的接口。
- 不直接依赖 GORM、Hertz、Milvus、文件系统。

### 步骤 4：在 infrastructure 层实现基础设施

**目标**：实现 domain 定义的接口，连接 GORM、文件系统、Milvus。

**操作**：

1. 创建 `contexts/evaluation/infrastructure/persistence/`：

```go
// eval_run_repo.go - GORM 实现 domain.EvalRunRepository
// eval_dataset_repo.go - GORM 实现 domain.EvalDatasetRepository
// eval_case_repo.go - GORM 实现 domain.EvalCaseRepository
// models.go - GORM 模型定义（带 gorm tag），仅在 infrastructure 内部使用
// mapper.go - GORM 模型 ↔ domain 实体的转换
```

2. 创建 `contexts/evaluation/infrastructure/report_store.go`：

```go
// 文件系统实现 domain.EvalReportStore
// 替代 evaluation/io.go 中的文件读写逻辑
```

3. 创建 `contexts/evaluation/infrastructure/searcher_adapter.go`：

```go
// retrievalSearcher 实现 domain.Searcher 接口
// 第一轮只承接 HTTP Evaluation 执行链路中的 retrievalSearcher 适配能力
// cmd/retrieval-eval/main.go 的 CLI 去重放入后续迭代，避免扩大首轮迁移范围
```

**验证**：

- `go build ./internal/contexts/evaluation/infrastructure/...` 通过。
- `go test ./internal/contexts/evaluation/infrastructure/...` 通过。
- infrastructure 层实现了 domain 定义的所有接口。
- GORM 模型和 domain 实体之间的映射正确。

### 步骤 5：适配器层（HTTP Handler 变薄）

**目标**：将现有 HTTP Handler 变为纯适配器，只做参数解析和响应转换。

**操作**：

1. 创建 `contexts/evaluation/interfaces/dto.go`，定义请求/响应 DTO：

```go
// CreateEvalRunRequest 创建评估运行请求
// EvalRunListResponse 评估运行列表响应
// CreateEvalDatasetRequest 创建数据集请求
// EvalReportResponse 评估报告响应
// ... 等
```

2. 创建 `contexts/evaluation/interfaces/converter.go`，DTO ↔ domain 类型转换。

3. 修改现有 `api/handler/kb/handler_eval_*.go`，使其变薄：

```go
// 修改前：handler 中包含业务编排逻辑
func CreateEvalRun(ctx context.Context, c *app.RequestContext) {
    // 解析请求
    // 直接调用 model/DAO
    // 直接启动 goroutine
    // 直接操作文件系统
}

// 修改后：handler 只做适配
func (h *EvalHandler) CreateEvalRun(ctx context.Context, c *app.RequestContext) {
    // 1. 解析请求到 DTO
    // 2. 转换为 application 层参数
    // 3. 调用 application 服务
    // 4. 转换结果为响应 DTO
    // 5. 返回 JSON
}
```

**验证**：

- HTTP 路由不变。
- HTTP 请求参数不变。
- HTTP 响应结构不变。
- `go test ./api/handler/kb -run Eval` 通过。
- 前端评估页面功能正常。

### 步骤 6：清理与测试

**目标**：清理旧代码、更新测试、消除重复。

**操作**：

1. 更新 `internal/milvus/evaluation/` 中的文件，改为引用 `contexts/evaluation/domain/` 的类型（临时兼容，后续删除）。
2. 更新 `internal/model/kb_eval_*.go`，移除对 `evaluation` 包的反向依赖。
3. 更新所有测试文件的 import 路径。
4. 保留 `cmd/retrieval-eval/main.go` 现状，仅记录后续去重任务。
5. `handler_strategy_insights.go` 第一轮只在必要时接入只读 application 接口；如果会扩大改动范围，则记录为第二轮任务。

**验证**：

```powershell
cd backend
go test ./internal/contexts/evaluation/...
go test ./api/handler/kb -run Eval
go test ./internal/milvus/evaluation/...
go test ./internal/service/kb/...
go test ./api/handler/kb/...
go test ./...
go build ./...
```

---

## 4. 文件迁移映射

### 4.1 目标文件结构

```text
backend/internal/contexts/evaluation/
├── domain/
│   ├── doc.go              (已有)
│   ├── types.go            (从 milvus/evaluation/types.go 迁入)
│   ├── entities.go         (新建，纯领域实体)
│   ├── metrics.go          (从 milvus/evaluation/metrics.go 迁入)
│   ├── gate.go             (从 milvus/evaluation/gate.go 迁入)
│   ├── profiles.go         (从 milvus/evaluation/profiles.go 迁入)
│   ├── runner.go           (从 milvus/evaluation/runner.go 迁入)
│   └── repository.go       (新建，仓储接口)
├── application/
│   ├── doc.go              (已有)
│   ├── eval_run_service.go (新建，从 handler_eval_run.go 编排逻辑提取)
│   ├── eval_dataset_service.go (新建，从 handler_eval_dataset.go 编排逻辑提取)
│   └── eval_report_service.go  (新建，从 handler_eval_report.go 编排逻辑提取)
├── infrastructure/
│   ├── doc.go              (已有)
│   ├── persistence/
│   │   ├── models.go       (从 model/kb_eval_*.go 的 GORM 模型提取)
│   │   ├── mapper.go       (新建，GORM ↔ domain 映射)
│   │   ├── eval_run_repo.go    (从 model/kb_eval_run.go DAO 提取)
│   │   ├── eval_dataset_repo.go (从 model/kb_eval_dataset.go DAO 提取)
│   │   └── eval_case_repo.go   (从 model/kb_eval_case.go DAO 提取)
│   ├── report_store.go     (从 milvus/evaluation/io.go 迁入)
│   └── searcher_adapter.go (从 service/kb/eval_execution.go 适配器提取)
└── interfaces/
    ├── doc.go              (已有)
    ├── dto.go              (从 handler_eval_*.go 的请求/响应结构体提取)
    └── converter.go        (新建，DTO ↔ domain 转换)
```

### 4.2 旧代码处理策略

| 旧文件 | 处理方式 |
|---|---|
| `internal/milvus/evaluation/types.go` | 迁移后改为 `import contexts/evaluation/domain`，标记为 deprecated |
| `internal/milvus/evaluation/runner.go` | 同上 |
| `internal/milvus/evaluation/metrics.go` | 同上 |
| `internal/milvus/evaluation/gate.go` | 同上 |
| `internal/milvus/evaluation/profiles.go` | 同上 |
| `internal/milvus/evaluation/io.go` | 拆分：`RenderMarkdownReport` 可入 domain，文件 I/O 入 infrastructure |
| `internal/model/kb_eval_*.go` | GORM 模型移入 infrastructure/persistence；DAO 移入 infrastructure；旧文件改为 wrapper |
| `internal/service/kb/eval_execution.go` | 接口移入 domain；实现移入 infrastructure；旧文件改为 wrapper |
| `api/handler/kb/handler_eval_*.go` | DTO 移入 interfaces；编排逻辑移入 application；handler 变为纯适配器 |
| `cmd/retrieval-eval/main.go` | 第一轮保持现状；第二轮复用 infrastructure 中的 Searcher 适配器，消除重复 |

---

## 5. 风险与应对

### 5.1 Model 层反向依赖

**风险**：`kb_eval_run.go` 和 `kb_eval_case.go` 的自定义类型（`EvalStrategyProfileList`、`EvalGateThresholds`、`CitationTargetList`）import `internal/milvus/evaluation` 实现 GORM 的 `Value()/Scan()`。

**应对**：
- 在 `infrastructure/persistence/models.go` 中定义 GORM 专用的自定义类型。
- 使用 `mapper.go` 实现 GORM 模型和 domain 实体之间的转换。
- 不在 domain 层使用任何 GORM tag 或 GORM 接口。

### 5.2 Handler 中的领域逻辑

**风险**：`classifyFailureReason`、`resolveRunProfileName`、`validateEvalCaseAgainstDataset` 等纯领域规则写在 HTTP handler 中。

**应对**：
- 将这些函数提取到 domain 层作为领域服务或实体方法。
- Handler 只做参数解析和响应转换。

### 5.3 异步执行无生命周期管理

**风险**：当前 `go executeEvalRun(run.RunID)` 直接在 handler 中启动 goroutine。

**应对**：
- 第一阶段保持 goroutine 方式，但移入 application 层；状态名称必须沿用现有模型的 `pending`、`running`、`succeeded`、`failed`、`canceled`。
- 后续可引入任务队列（`adapters/queue`）替代。

### 5.4 跨模块耦合

**风险**：`handler_strategy_insights.go` 直接读取评估报告文件。

**应对**：
- 通过 `EvalReportService` 接口提供报告读取能力。
- `handler_strategy_insights.go` 通过 application 层接口获取数据。

---

## 6. 实施顺序

按以下顺序执行，每步完成后验证编译和测试：

```text
步骤 1: domain 核心模型
    ↓ 验证: go test ./internal/contexts/evaluation/domain/... + go build ./...
步骤 2: domain 仓储接口
    ↓ 验证: go test ./internal/contexts/evaluation/domain/... + go build ./...
步骤 3: application 用例编排
    ↓ 验证: go test ./internal/contexts/evaluation/application/... + go build ./...
步骤 4: infrastructure 基础设施实现
    ↓ 验证: go test ./internal/contexts/evaluation/infrastructure/... + go test ./internal/service/kb/... + go build ./...
步骤 5: adapters 层（Handler 变薄）
    ↓ 验证: go test ./api/handler/kb -run Eval + API 兼容性 + go build ./...
步骤 6: 清理与测试
    ↓ 验证: go test ./internal/contexts/evaluation/... + go test ./api/handler/kb -run Eval + go test ./...
```

---

## 7. 禁止事项

1. 不在 domain 层引入 GORM、Hertz、Milvus、Redis。
2. 不删除已有测试。
3. 不修改 HTTP API 契约。
4. 不修改数据库表结构。
5. 不一次性删除旧代码，先建立新路径再废弃旧路径。
6. 不在迁移过程中引入新依赖。

---

## 8. 最终结论

Evaluation 上下文是 DDD 迁移的第一个样板，其核心领域逻辑（types/runner/metrics/gate）已经高度纯净，迁移难度较低。

主要工作量在于：
1. 将 Handler 中的编排逻辑提取到 application 层。
2. 解决 Model 层对 evaluation 包的反向依赖。
3. 第一轮只复用 HTTP Evaluation 执行链路中的 Searcher 适配能力；CLI 去重单独排入第二轮。

预计产出：
- 20+ 个新文件（domain/application/infrastructure/interfaces）
- 6 个 Handler 文件变薄
- 3 个 Model 文件拆分
- 记录 1 处后续代码去重任务（CLI Searcher 复用）
