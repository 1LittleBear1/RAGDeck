# DDD 重构多 Agent 并发执行步骤

> 版本：v1
> 日期：2026-06-30
> 状态：待执行
> 依赖：[28-DDD重构设计与分支集成方案.md](../28-DDD重构设计与分支集成方案.md)、[dev-ddd-refactor/](.) 各上下文迁移计划

---

## 1. 总览

### 1.1 执行模型

使用两类 Agent 协作：

| Agent 角色 | 职责 | 触发时机 |
|---|---|---|
| **开发 Agent** | 按迁移计划编写代码、迁移逻辑、自测试 | 每个上下文一个 Agent |
| **合规检测 Agent** | 检查代码规范：函数长度、中文注释、依赖方向、DDD 分层规则 | 每个开发 Agent 完成后触发 |

### 1.2 分波策略

由于 5 个上下文存在共享文件交叉，不能全并行。分三波执行：

```text
第一波（可并行，交叉少）
├── Agent-Eval:     Evaluation 上下文迁移
└── Agent-Doc:      Document 上下文迁移

    ↓ 第一波合并到 dev 后

第二波（可并行，依赖第一波）
├── Agent-Ret:      Retrieval 上下文迁移
└── Agent-Gov:      Governance 上下文迁移

    ↓ 第二波合并到 dev 后

第三波（单独执行）
└── Agent-KB:       KB 上下文迁移
```

### 1.3 共享文件冲突矩阵

| 共享文件 | 涉及上下文 | 预处理策略 |
|---|---|---|
| `api/ragrouter/register.go` | 全部 5 个 | 预处理：拆分为按上下文独立文件 |
| `api/handler/kb/handler.go` | KB + Retrieval + Governance | 预处理：按功能拆分为独立文件 |
| `internal/milvus/init.go` | Document + Retrieval + KB | 预处理：拆分装配函数 |
| `internal/milvus/document_metadata.go` | Document + Retrieval | 第一波 Document 处理，第二波 Retrieval 依赖 |
| `internal/model/kb_retrieve_log.go` | Retrieval + KB + Evaluation | 不拆结构体，各上下文通过视图接口访问 |
| `internal/service/kb/eval_execution.go` | Evaluation + Retrieval | 第一波 Evaluation 处理，第二波 Retrieval 依赖 |

---

## 2. 预处理阶段（人工或单 Agent 执行）

> 目标：在 dev 上做一次预处理提交，拆分共享文件，为并发创造条件。
> 执行者：人工或单个 Agent（不在并发阶段做）。
> 前提：Codex 已完成 Evaluation 迁移并合并到 dev。

### 步骤 P1：拆分路由注册文件

**文件**：`api/ragrouter/register.go`

**操作**：

将单一的 `registerKBGroup` 函数拆分为按上下文独立的注册文件：

```text
api/ragrouter/
├── register.go              (保留入口函数，调用各子注册函数)
├── register_kb.go           (KB/Document/Job 路由)
├── register_eval.go         (Evaluation 路由)
├── register_retrieval.go    (Retrieval 路由)
├── register_governance.go   (治理/策略/实验/索引路由)
├── register_cache.go        (语义缓存路由)
├── register_cost.go         (成本路由)
├── register_audit.go        (审计路由)
└── register_alerts.go       (告警路由)
```

**规则**：
- 每个文件只注册自己上下文的路由。
- `register.go` 只做入口调度，调用各子函数。
- 不改变任何路由路径和 HTTP method。

**验证**：
```powershell
cd backend
go build ./...
go test ./api/ragrouter/...
```

### 步骤 P2：拆分 handler.go 上帝文件

**文件**：`api/handler/kb/handler.go`（4023+ 行）

**操作**：

按功能模块拆分为独立文件，不改逻辑，只移动代码：

```text
api/handler/kb/
├── handler.go                    (保留共享工具函数，缩减到 <500 行)
├── handler_kb_crud.go            (CreateKnowledgeBase/ListKnowledgeBases/DeleteKB)
├── handler_kb_document.go        (UploadDocument/ListDocuments/DeleteDocument)
├── handler_kb_job.go             (ListJobs/GetJob/RetryJob/CancelJob)
├── handler_kb_retrieve.go        (Retrieve 函数及相关辅助)
├── handler_kb_ingest_control.go  (PauseIngest/ResumeIngest/GetIngestStatus)
├── handler_kb_logs.go            (GetRetrieveAuditLog/GetRetrieveDebugView 等)
├── handler_kb_dashboard.go       (GetDashboardStats)
├── handler_kb_release.go         (GetReleaseStatus/RollbackRelease 等)
├── handler_kb_shared.go          (mustKnowledgeBaseExist/getCurrentTenantID/getPagination 等工具函数)
```

**规则**：
- 纯文件移动，不改函数签名和逻辑。
- 每个 `handler_*.go` 文件只包含一个功能模块的 handler 函数。
- 共享工具函数移到 `handler_kb_shared.go`。
- `handler.go` 最终只保留 package 声明和必要的 import。

**验证**：
```powershell
cd backend
go build ./...
go test ./api/handler/kb/...
```

### 步骤 P3：拆分 milvus/init.go 装配函数

**文件**：`internal/milvus/init.go`

**操作**：

将 `MilvusManager` 的初始化按领域拆分：

```text
internal/milvus/
├── init.go                   (保留 MilvusManager 结构体和 GetMilvusManager)
├── init_document.go          (Splitter/ChunkingStrategy 装配)
├── init_retrieval.go         (Retriever/HybridRetriever/Reranker 装配)
├── init_storage.go           (EmbeddingService/IndexerService 装配)
```

**验证**：
```powershell
cd backend
go build ./...
```

### 步骤 P4：提交预处理结果

```powershell
cd H:\GYT-CODE\rag-retrievalOps-dev
git add -A
git commit -m "refactor: 预处理共享文件拆分，为 DDD 并发迁移创造条件

- 拆分 register.go 为按上下文独立注册文件
- 拆分 handler.go 为按功能模块独立文件
- 拆分 init.go 为按领域装配函数
"
```

---

## 3. 第一波：Evaluation + Document 并发

### 3.1 创建 worktree

```powershell
cd H:\GYT-CODE\rag-retrievalOps-dev
git worktree add H:\GYT-CODE\rag-retrievalOps-ddd-eval  dev
git worktree add H:\GYT-CODE\rag-retrievalOps-ddd-doc   dev
```

### 3.2 Agent-Eval 开发指令

> 前提：如果 Codex 已完成 Evaluation 迁移并合并到 dev，则此 Agent 跳过。
> 如果 Codex 未完成，则按以下指令执行。

**worktree**：`H:\GYT-CODE\rag-retrievalOps-ddd-eval`

**任务文档**：`gaoerDocs/dev-ddd-refactor/00-Evaluation上下文DDD迁移实施计划.md`

**Agent 指令模板**：

```text
你是一个 DDD 重构开发 Agent。你的任务是在 worktree H:\GYT-CODE\rag-retrievalOps-ddd-eval 中执行 Evaluation 上下文的 DDD 迁移。

请阅读以下文档并严格按照步骤执行：
1. gaoerDocs/dev-ddd-refactor/00-Evaluation上下文DDD迁移实施计划.md
2. gaoerDocs/28-DDD重构设计与分支集成方案.md（第 9 节依赖规则）

执行规则：
- 只修改 contexts/evaluation/ 目录下的文件和对应的旧代码文件
- 不修改 api/ragrouter/register.go（已预处理，路由注册在 register_eval.go 中）
- 不修改 api/handler/kb/handler.go（已预处理，eval handler 已在独立文件中）
- 不修改其他上下文（document/retrieval/kb/governance）的代码
- 每完成一个步骤执行 go build ./... 验证编译
- 全部完成后执行 go test ./internal/contexts/evaluation/... 和 go test ./api/handler/kb/...
- 所有注释必须使用中文
- 单个函数不超过 80 行
- domain 层不依赖 GORM/Hertz/Milvus/Redis

完成后提交到当前分支，提交信息格式：
feat(evaluation): DDD 迁移步骤 {N} - {步骤描述}
```

### 3.3 Agent-Doc 开发指令

**worktree**：`H:\GYT-CODE\rag-retrievalOps-ddd-doc`

**任务文档**：`gaoerDocs/dev-ddd-refactor/01-Document上下文DDD迁移实施计划.md`

**Agent 指令模板**：

```text
你是一个 DDD 重构开发 Agent。你的任务是在 worktree H:\GYT-CODE\rag-retrievalOps-ddc-doc 中执行 Document 上下文的 DDD 迁移。

请阅读以下文档并严格按照步骤执行：
1. gaoerDocs/dev-ddd-refactor/01-Document上下文DDD迁移实施计划.md
2. gaoerDocs/28-DDD重构设计与分支集成方案.md（第 9 节依赖规则）

执行规则：
- 只修改 contexts/document/ 目录下的文件和对应的旧代码文件
- 不修改 api/ragrouter/register.go（已预处理）
- 不修改 api/handler/kb/handler.go（已预处理）
- 不修改其他上下文（evaluation/retrieval/kb/governance）的代码
- 不修改 internal/milvus/init.go（已预处理，装配在 init_document.go 中）
- 每完成一个步骤执行 go build ./... 验证编译
- 全部完成后执行 go test ./internal/contexts/document/... 和 go test ./internal/ragqueue/...
- 所有注释必须使用中文
- 单个函数不超过 80 行
- domain 层不依赖 GORM/Hertz/Milvus/Redis
- cleaner 接入入库流程时必须保持 enable_cleaning: false 默认关闭

完成后提交到当前分支，提交信息格式：
feat(document): DDD 迁移步骤 {N} - {步骤描述}
```

### 3.4 第一波合并

两个 Agent 都完成后，依次合并到 dev：

```powershell
cd H:\GYT-CODE\rag-retrievalOps-dev

# 合并 Evaluation（如果 Codex 未做）
git merge dev-eval  # 或直接 cherry-pick / merge worktree 分支

# 合并 Document
git merge dev-doc

# 解决冲突（主要在 register_eval.go / register_kb.go 等已拆分文件）
# 冲突应该很少，因为预处理已拆分

# 验证
cd backend
go build ./...
go test ./...
```

### 3.5 合规检测（第一波）

合并后触发合规检测 Agent：

**Agent 指令模板**：

```text
你是一个代码合规检测 Agent。你的任务是检查 dev 分支中 contexts/evaluation/ 和 contexts/document/ 目录的代码是否符合 DDD 规范。

检查项目（逐条报告 PASS/FAIL）：

1. 依赖方向检查
   - domain 层是否 import 了以下包（应为 FAIL）：
     * gorm.io/gorm
     * github.com/cloudwego/hertz
     * milvus-sdk-go
     * github.com/redis/go-redis
     * internal/contexts/*/application
     * internal/contexts/*/infrastructure
     * internal/platform/*
   - 检查方法：读取每个 domain/*.go 文件的 import 块

2. 函数长度检查
   - 遍历所有 .go 文件，检查是否有超过 80 行的函数
   - 报告文件名、函数名、行数

3. 注释语言检查
   - 遍历所有 .go 文件的注释（// 和 /* */）
   - 检查是否包含非中文注释（英文技术术语如 API/HTTP/JSON 允许）
   - 报告文件名、行号、违规注释内容

4. GORM tag 检查
   - domain 层文件不应包含 gorm:" tag
   - 检查方法：grep 'gorm:' contexts/*/domain/*.go

5. 全局变量检查
   - domain 和 application 层不应使用包级 var 做可变状态
   - 检查方法：grep '^var ' contexts/*/domain/*.go contexts/*/application/*.go

6. 提交信息检查
   - 检查最近提交是否符合 Conventional Commits 格式
   - git log --oneline -20

输出格式：
| 检查项 | 状态 | 违规详情 |
|---|---|---|
| 依赖方向 | PASS/FAIL | ... |
| 函数长度 | PASS/FAIL | ... |
| ... | ... | ... |

如果有 FAIL 项，列出具体需要修复的文件和行号。
```

---

## 4. 第二波：Retrieval + Governance 并发

### 4.1 前提

- 第一波已合并到 dev
- 合规检测通过（或已知技术债）

### 4.2 创建 worktree

```powershell
cd H:\GYT-CODE\rag-retrievalOps-dev
git worktree add H:\GYT-CODE\rag-retrievalOps-ddd-ret  dev
git worktree add H:\GYT-CODE\rag-retrievalOps-ddd-gov   dev
```

### 4.3 Agent-Ret 开发指令

**worktree**：`H:\GYT-CODE\rag-retrievalOps-ddd-ret`

**任务文档**：`gaoerDocs/dev-ddd-refactor/02-Retrieval上下文DDD迁移实施计划.md`

**Agent 指令模板**：

```text
你是一个 DDD 重构开发 Agent。你的任务是在 worktree H:\GYT-CODE\rag-retrievalOps-ddd-ret 中执行 Retrieval 上下文的 DDD 迁移。

请阅读以下文档并严格按照步骤执行：
1. gaoerDocs/dev-ddd-refactor/02-Retrieval上下文DDD迁移实施计划.md
2. gaoerDocs/28-DDD重构设计与分支集成方案.md（第 9 节依赖规则）

执行规则：
- 只修改 contexts/retrieval/ 目录下的文件和对应的旧代码文件
- 可修改 api/handler/kb/handler_kb_retrieve.go（预处理已拆分）
- 可修改 api/handler/rag/retrieve.go
- 可修改 internal/mcp/handler/retrieve.go
- 可修改 internal/milvus/init_retrieval.go（预处理已拆分）
- 不修改其他上下文的代码
- 可依赖第一波已迁移的 contexts/evaluation/ 和 contexts/document/ 的 domain 类型
- 每完成一个步骤执行 go build ./... 验证编译
- 全部完成后执行 go test ./internal/contexts/retrieval/... 和 go test ./api/handler/rag/...
- 所有注释必须使用中文
- 单个函数不超过 80 行
- domain 层不依赖 GORM/Hertz/Milvus/Redis/gRPC
- HybridRetriever 拆分时逐步迁移，不一次性重写
- 三入口统一调用 RetrieveService

完成后提交到当前分支，提交信息格式：
feat(retrieval): DDD 迁移步骤 {N} - {步骤描述}
```

### 4.4 Agent-Gov 开发指令

**worktree**：`H:\GYT-CODE\rag-retrievalOps-ddd-gov`

**任务文档**：`gaoerDocs/dev-ddd-refactor/04-Governance上下文DDD迁移实施计划.md`

**Agent 指令模板**：

```text
你是一个 DDD 重构开发 Agent。你的任务是在 worktree H:\GYT-CODE\rag-retrievalOps-ddd-gov 中执行 Governance 上下文的 DDD 迁移。

请阅读以下文档并严格按照步骤执行：
1. gaoerDocs/dev-ddd-refactor/04-Governance上下文DDD迁移实施计划.md
2. gaoerDocs/28-DDD重构设计与分支集成方案.md（第 9 节依赖规则）

执行规则：
- 只修改 contexts/governance/ 目录下的文件和对应的旧代码文件
- 可修改 api/handler/kb/ 下的治理相关 handler 文件
- 可修改 internal/rag/ 下的 governance/release/experiment/indexlifecycle/phase3/phase3admin
- 不修改 api/ragrouter/register.go（已预处理，治理路由在 register_governance.go 中）
- 不修改其他上下文的代码
- 拆解 governance.go 杂物间时常量按上下文分发，Action* 移到审计域，Metric* 移到可观测性域
- 重命名 phase3 → strategy，phase3admin 合并到 governance.domain.strategy
- 删除 handler_phase4_acceptance.go（阶段性产物，门禁逻辑已合并到 GateEvaluator）
- 将 handler_refusal.go 移到 Retrieval 上下文（但不要修改 Retrieval 的其他代码）
- 每完成一个步骤执行 go build ./... 验证编译
- 全部完成后执行 go test ./internal/contexts/governance/...
- 所有注释必须使用中文
- 单个函数不超过 80 行
- domain 层不依赖 GORM/Hertz/Milvus/Redis/config.Global
- 每次新增代码到 Governance 时验证"这是在管控变更吗"

完成后提交到当前分支，提交信息格式：
feat(governance): DDD 迁移步骤 {N} - {步骤描述}
```

### 4.5 第二波合并

```powershell
cd H:\GYT-CODE\rag-retrievalOps-dev

# 先合并 Retrieval（Governance 的 handler_refusal.go 迁移依赖 Retrieval 已就位）
git merge dev-ret

# 再合并 Governance
git merge dev-gov

# 验证
cd backend
go build ./...
go test ./...
```

### 4.6 合规检测（第二波）

与第一波相同的合规检测指令，检查范围改为 `contexts/retrieval/` 和 `contexts/governance/`。

---

## 5. 第三波：KB 单独执行

### 5.1 前提

- 第二波已合并到 dev
- 合规检测通过

### 5.2 创建 worktree

```powershell
cd H:\GYT-CODE\rag-retrievalOps-dev
git worktree add H:\GYT-CODE\rag-retrievalOps-ddd-kb  dev
```

### 5.3 Agent-KB 开发指令

**worktree**：`H:\GYT-CODE\rag-retrievalOps-ddd-kb`

**任务文档**：`gaoerDocs/dev-ddd-refactor/03-KB上下文DDD迁移实施计划.md`

**Agent 指令模板**：

```text
你是一个 DDD 重构开发 Agent。你的任务是在 worktree H:\GYT-CODE\rag-retrievalOps-ddd-kb 中执行 KB 上下文的 DDD 迁移。

请阅读以下文档并严格按照步骤执行：
1. gaoerDocs/dev-ddd-refactor/03-KB上下文DDD迁移实施计划.md
2. gaoerDocs/28-DDD重构设计与分支集成方案.md（第 9 节依赖规则）

执行规则：
- 只修改 contexts/kb/ 目录下的文件和对应的旧代码文件
- 可修改 api/handler/kb/ 下的 KB 相关 handler 文件（预处理已拆分）
- 可修改 internal/milvus/init.go 和 init_storage.go
- 可修改 internal/ragqueue/consumer.go
- 不修改其他上下文的代码
- 可依赖前两波已迁移的 contexts/evaluation/、contexts/document/、contexts/retrieval/、contexts/governance/ 的 domain 类型
- 拆分 handler.go 时按模块逐个提取，每提取一个模块就验证编译
- 不拆分 KBRetrieveLog 结构体（保持数据库兼容）
- Active Record Dao 迁移为 DI 仓储时，保留旧 Dao 作为临时 wrapper
- 每完成一个步骤执行 go build ./... 验证编译
- 全部完成后执行 go test ./internal/contexts/kb/... 和 go test ./api/handler/kb/...
- 所有注释必须使用中文
- 单个函数不超过 80 行
- domain 层不依赖 GORM/Hertz/Milvus/Redis

完成后提交到当前分支，提交信息格式：
feat(kb): DDD 迁移步骤 {N} - {步骤描述}
```

### 5.4 第三波合并

```powershell
cd H:\GYT-CODE\rag-retrievalOps-dev
git merge dev-kb

# 最终验证
cd backend
go build ./...
go test ./...
```

### 5.5 合规检测（最终）

对全部 5 个上下文执行完整合规检测。

---

## 6. 合规检测规则详解

### 6.1 检查清单

| # | 检查项 | 检查方法 | 违规处理 |
|---|---|---|---|
| 1 | **domain 依赖方向** | 读取 `contexts/*/domain/**/*.go` 的 import 块，禁止出现 gorm/hertz/milvus-sdk/redis/内部 application/infrastructure/platform | FAIL，列出文件和违规 import |
| 2 | **application 依赖方向** | 读取 `contexts/*/application/**/*.go`，禁止出现 gorm/hertz/milvus-sdk/redis 的直接 import | FAIL |
| 3 | **函数长度** | 遍历所有 .go 文件，解析函数体行数，超过 80 行报告 | WARN，列出文件、函数名、行数 |
| 4 | **注释语言** | 检查 // 和 /* */ 注释是否为中文（英文技术术语允许：API/HTTP/JSON/SDK/GORM/Milvus/Redis 等） | FAIL，列出文件和行号 |
| 5 | **GORM tag 在 domain** | grep `gorm:` in `contexts/*/domain/**/*.go` | FAIL |
| 6 | **全局可变状态** | grep `^var ` in `contexts/*/domain/**/*.go` 和 `contexts/*/application/**/*.go`（const 和 类型声明除外） | WARN |
| 7 | **提交信息格式** | `git log --oneline -20`，检查是否符合 `feat({ctx}):` / `fix({ctx}):` / `refactor({ctx}):` 格式 | WARN |
| 8 | **测试覆盖** | 检查每个迁移步骤是否有对应测试文件 | WARN |
| 9 | **旧代码清理** | 检查 `internal/milvus/evaluation/`、`internal/milvus/chunking/` 等旧路径是否已标记 deprecated 或删除 | WARN |
| 10 | **HTTP API 兼容** | 对比迁移前后的路由注册，确保路由路径和 method 不变 | FAIL |

### 6.2 自动化检查脚本（建议）

合规检测 Agent 可使用以下命令辅助检查：

```powershell
# 1. domain 层依赖检查
# 检查 domain 层是否引入了禁止的包
Select-String -Path "backend\internal\contexts\*\domain\**\*.go" -Pattern "gorm.io/gorm|cloudwego/hertz|milvus-sdk-go|go-redis" | ForEach-Object { "$($_.Path):$($_.LineNumber): $($_.Line)" }

# 2. GORM tag 检查
Select-String -Path "backend\internal\contexts\*\domain\**\*.go" -Pattern 'gorm:"' | ForEach-Object { "$($_.Path):$($_.LineNumber): $($_.Line)" }

# 3. 全局变量检查
Select-String -Path "backend\internal\contexts\*\domain\**\*.go" -Pattern '^var\s+\w' | ForEach-Object { "$($_.Path):$($_.LineNumber): $($_.Line)" }

# 4. 函数长度检查（需要 Go 工具或脚本辅助）
# 可使用 golangci-lint 或自定义脚本

# 5. 注释语言检查
# 可使用自定义脚本或 grep 非中文注释
```

---

## 7. Worktree 管理规范

### 7.1 命名规范

```text
H:\GYT-CODE\rag-retrievalOps-ddd-{ctx}
```

| worktree 路径 | 分支 | 上下文 |
|---|---|---|
| `rag-retrievalOps-ddd-eval` | `ddd-eval` | Evaluation |
| `rag-retrievalOps-ddd-doc` | `ddd-doc` | Document |
| `rag-retrievalOps-ddd-ret` | `ddd-ret` | Retrieval |
| `rag-retrievalOps-ddd-gov` | `ddd-gov` | Governance |
| `rag-retrievalOps-ddd-kb` | `ddd-kb` | KB |

### 7.2 生命周期

```text
创建 → Agent 开发 → 自测试 → 合并到 dev → 清理 worktree

# 清理已合并的 worktree
git worktree remove H:\GYT-CODE\rag-retrievalOps-ddd-eval
git branch -d ddd-eval
```

### 7.3 冲突解决原则

1. **路由注册冲突**：各上下文只改自己的 `register_{ctx}.go`，不应冲突。
2. **handler.go 冲突**：预处理后各上下文只改自己的 `handler_kb_{module}.go`，不应冲突。
3. **init.go 冲突**：预处理后各上下文只改自己的 `init_{domain}.go`，不应冲突。
4. **旧代码文件冲突**：如果两个上下文同时修改同一个旧文件（如 `document_metadata.go`），后合并方需适配前合并方的变更。
5. **冲突解决优先级**：保留符合 DDD 依赖规则的一方；不确定时不删除功能代码，标记 TODO。

---

## 8. 完整执行时间线

```text
阶段 0：预处理（单人）
  P1 拆分 register.go
  P2 拆分 handler.go
  P3 拆分 init.go
  P4 提交预处理结果
  ↓

阶段 1：第一波并发
  Agent-Eval (Evaluation) ─┐
                            ├── 并行开发 + 自测试
  Agent-Doc (Document) ────┘
  ↓
  合并到 dev → 合规检测
  ↓

阶段 2：第二波并发
  Agent-Ret (Retrieval) ──┐
                           ├── 并行开发 + 自测试
  Agent-Gov (Governance) ─┘
  ↓
  合并到 dev → 合规检测
  ↓

阶段 3：第三波单独
  Agent-KB (KB) ── 单独开发 + 自测试
  ↓
  合并到 dev → 最终合规检测
  ↓

阶段 4：全量回归
  go build ./...
  go test ./...
  前端功能验证
  MCP 调用验证
  ↓
  完成
```

---

## 9. Agent 指令模板汇总

### 9.1 开发 Agent 通用模板

```text
你是一个 DDD 重构开发 Agent。

## 工作目录
{worktree_path}

## 任务文档
{migration_plan_path}

## 执行步骤
1. 阅读任务文档，理解迁移步骤
2. 阅读依赖规则文档（28-DDD重构设计与分支集成方案.md 第 9 节）
3. 按步骤执行迁移，每步完成后验证编译
4. 全部完成后执行测试
5. 提交代码

## 硬性规则
- 只修改本上下文的代码
- 不修改其他上下文的代码
- 不修改共享文件（除非文档明确允许）
- 每步 go build ./... 必须通过
- 所有注释使用中文
- 单个函数不超过 80 行
- domain 层零框架依赖
- 不删除已有测试
- 不修改 HTTP API 契约
- 不修改数据库表结构

## 提交格式
feat({context}): DDD 迁移步骤 {N} - {步骤描述}
```

### 9.2 合规检测 Agent 通用模板

```text
你是一个代码合规检测 Agent。

## 检查范围
{contexts_paths}

## 检查项目
1. domain 依赖方向（禁止 gorm/hertz/milvus/redis）
2. application 依赖方向（禁止 gorm/hertz/milvus/redis 直接 import）
3. 函数长度（不超过 80 行）
4. 注释语言（必须中文，技术术语允许英文）
5. GORM tag 不在 domain 层
6. 全局可变状态（domain/application 层不使用包级 var）
7. 提交信息格式（Conventional Commits）
8. 测试覆盖
9. 旧代码清理状态
10. HTTP API 兼容性

## 输出格式
| 检查项 | 状态 | 违规详情 |
|---|---|---|
| ... | PASS/FAIL/WARN | ... |

## 违规处理
- FAIL 项必须修复后才能合并
- WARN 项记录为技术债，可在后续迭代处理
```

---

## 10. 禁止事项

1. **不跳过预处理**：预处理阶段必须先完成，否则并发冲突不可控。
2. **不跨上下文修改**：每个 Agent 只改自己上下文的代码，共享文件通过预处理隔离。
3. **不跳过合规检测**：每波合并后必须执行合规检测，FAIL 项必须修复。
4. **不并行全部 5 个**：必须按三波分批，避免共享文件的三方冲突。
5. **不删除测试来通过 CI**：测试失败时先分析原因，不简单删除或跳过。
6. **不在迁移过程中修改 API 契约**：HTTP 路由、参数、响应结构必须保持不变。
7. **不在 domain 层引入框架**：GORM、Hertz、Milvus、Redis、gRPC 不得出现在 domain 层。
8. **不保留 phase3/phase3admin/phase4 命名**：阶段性命名必须在 Governance 迁移中消除。
