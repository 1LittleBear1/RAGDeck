# Evaluation 迁移测试清单

> 版本：v1  
> 日期：2026-07-03  
> 状态：测试护栏  
> 适用分支：dev  
> 关联计划：[00-Evaluation上下文DDD迁移实施计划-codex.md](./00-Evaluation上下文DDD迁移实施计划-codex.md)  
> 关联约束：[01-Evaluation迁移执行约束.md](./01-Evaluation迁移执行约束.md)

---

## 1. 使用方式

本清单用于 Evaluation 上下文第一轮 DDD 迁移的阶段验收。

每完成一个阶段，执行者必须：

1. 运行该阶段对应测试命令。
2. 记录测试结果。
3. 如果测试失败，记录失败原因和处理方式。
4. 如果因为环境问题无法执行，记录缺失的依赖或外部服务。
5. 不得用 `go build` 替代 `go test`。

---

## 2. 前置检查

### 2.1 分支检查

```powershell
git status --short --branch
```

验收要求：

1. 当前分支应为 `dev`。
2. 工作区中不能有与本次迁移无关的未提交改动。
3. 如果存在他人改动，先记录，不得覆盖。

### 2.2 基线测试

在开始迁移前先执行：

```powershell
cd backend
go test ./internal/milvus/evaluation/...
go test ./api/handler/kb -run Eval
go test ./internal/service/kb/...
go build ./...
```

验收要求：

1. 记录迁移前基线结果。
2. 如果基线已有失败，先判断是否与本次迁移相关。
3. 不得在基线未知的情况下开始大规模移动代码。

---

## 3. 阶段测试

### 3.1 阶段一：domain 核心模型

适用修改：

1. `contexts/evaluation/domain/types.go`
2. `contexts/evaluation/domain/metrics.go`
3. `contexts/evaluation/domain/gate.go`
4. `contexts/evaluation/domain/profiles.go`
5. `contexts/evaluation/domain/runner.go`

测试命令：

```powershell
cd backend
go test ./internal/contexts/evaluation/domain/...
go test ./internal/milvus/evaluation/...
go build ./...
```

验收要求：

1. domain 包测试通过。
2. 旧 `internal/milvus/evaluation` 兼容测试通过。
3. domain 包不得依赖 GORM、Hertz、Milvus、Redis。

依赖检查建议：

```powershell
go list -deps ./internal/contexts/evaluation/domain/...
```

人工确认不得出现：

```text
gorm.io/
github.com/cloudwego/hertz
github.com/milvus-io/
github.com/redis/
```

### 3.2 阶段二：domain 仓储接口

适用修改：

1. `contexts/evaluation/domain/repository.go`
2. `contexts/evaluation/domain/entities.go`
3. domain 层状态、进度、数据集元信息等值对象。

测试命令：

```powershell
cd backend
go test ./internal/contexts/evaluation/domain/...
go build ./...
```

验收要求：

1. 仓储接口只依赖 domain 类型。
2. 仓储接口不得出现 `map[string]interface{}` 更新参数。
3. 运行状态必须沿用 `pending/running/succeeded/failed/canceled`。
4. 不得出现 `completed` 状态。

### 3.3 阶段三：application 用例编排

适用修改：

1. `contexts/evaluation/application/eval_run_service.go`
2. `contexts/evaluation/application/eval_dataset_service.go`
3. `contexts/evaluation/application/eval_report_service.go`

测试命令：

```powershell
cd backend
go test ./internal/contexts/evaluation/application/...
go test ./internal/contexts/evaluation/domain/...
go build ./...
```

验收要求：

1. application 层不依赖 Hertz 请求对象。
2. application 层不直接依赖 GORM、Milvus、Redis。
3. application 层不直接读写报告文件。
4. 异步执行可以暂时保留 goroutine，但入口必须从 handler 下沉到 application 服务。

### 3.4 阶段四：infrastructure 实现

适用修改：

1. `contexts/evaluation/infrastructure/persistence/`
2. `contexts/evaluation/infrastructure/report_store.go`
3. `contexts/evaluation/infrastructure/searcher_adapter.go`
4. `internal/model/kb_eval_*.go` 的兼容 wrapper 或反向依赖移除。
5. `internal/service/kb/eval_execution.go` 中 HTTP 主链路所需适配。

测试命令：

```powershell
cd backend
go test ./internal/contexts/evaluation/infrastructure/...
go test ./internal/contexts/evaluation/...
go test ./internal/service/kb/...
go build ./...
```

验收要求：

1. GORM 模型只能出现在 infrastructure 或旧兼容层。
2. domain 实体不得带 GORM tag。
3. GORM 模型与 domain 实体 mapper 必须有测试或明确覆盖。
4. 报告文件读写必须通过 `EvalReportStore` 抽象。
5. 第一轮不得修改 `cmd/retrieval-eval/main.go`。

### 3.5 阶段五：Handler 变薄

适用修改：

1. `api/handler/kb/handler_eval_dataset.go`
2. `api/handler/kb/handler_eval_run.go`
3. `api/handler/kb/handler_eval_report.go`
4. 对应测试文件。

测试命令：

```powershell
cd backend
go test ./api/handler/kb -run Eval
go test ./api/handler/kb/...
go test ./internal/contexts/evaluation/...
go build ./...
```

验收要求：

1. HTTP 路由不变。
2. HTTP 请求参数不变。
3. HTTP 响应结构不变。
4. Handler 不直接调用 `model.GetDB()`。
5. Handler 不直接读取或写入评估报告文件。
6. Handler 不再承载评估指标、质量门、用例校验等核心业务规则。

### 3.6 阶段六：清理与兼容验证

适用修改：

1. 旧 `internal/milvus/evaluation` 包兼容转发。
2. 旧 `internal/model/kb_eval_*.go` 兼容 wrapper。
3. 测试 import 更新。
4. 后续技术债记录。

测试命令：

```powershell
cd backend
go test ./internal/contexts/evaluation/...
go test ./internal/milvus/evaluation/...
go test ./internal/service/kb/...
go test ./api/handler/kb -run Eval
go test ./api/handler/kb/...
go test ./...
go build ./...
```

验收要求：

1. 新旧路径短期兼容。
2. 没有删除已有测试。
3. 没有引入 API 契约变化。
4. 没有引入数据库结构变化。
5. CLI 去重、策略洞察解耦等非本轮任务已记录为后续项。

---

## 4. API 兼容检查

迁移完成后，应人工确认以下 Evaluation API 行为不变：

1. 创建评估数据集。
2. 查询评估数据集列表。
3. 导入评估用例。
4. 导出评估用例。
5. 校验评估数据集。
6. 创建评估运行。
7. 查询评估运行列表。
8. 查询评估运行详情。
9. 查询评估报告。
10. 查询失败用例。
11. 导出评估报告。

如果项目已有对应 handler 测试，以测试为准；如果没有，应至少补充最小用例或记录人工回归结果。

---

## 5. 禁止通过条件

出现以下任一情况，本轮迁移不得标记完成：

1. `go test ./api/handler/kb -run Eval` 失败且未解释。
2. `go test ./internal/contexts/evaluation/...` 失败且未解释。
3. `go test ./...` 失败且未区分是否为既有问题。
4. HTTP 路由、请求参数或响应结构发生未评审变更。
5. 数据库表结构或 migration 发生未评审变更。
6. domain 层依赖 GORM、Hertz、Milvus 或 Redis。
7. 第一轮修改了 `cmd/retrieval-eval/main.go` 的核心逻辑。
8. 删除已有测试以换取通过。

---

## 6. 测试记录模板

每个阶段完成后，建议按以下格式记录：

```text
阶段：
修改范围：
执行命令：
测试结果：
失败项：
失败原因：
处理方式：
是否改变 HTTP API：
是否改变数据库结构：
后续技术债：
```

---

## 7. 最终验收命令

第一轮 Evaluation 迁移完成后，至少执行：

```powershell
cd backend
go test ./internal/contexts/evaluation/...
go test ./internal/milvus/evaluation/...
go test ./internal/service/kb/...
go test ./api/handler/kb -run Eval
go test ./api/handler/kb/...
go test ./...
go build ./...
```

最终结论必须明确写出：

1. 通过的命令。
2. 失败的命令。
3. 失败是否为既有问题。
4. 是否改变 API。
5. 是否改变数据库结构。
6. 是否遗留后续任务。
