# DDD 重构多 Agent 并发执行步骤（Codex 修订版）

> 版本：v1-codex  
> 日期：2026-07-04  
> 状态：建议执行版  
> 适用分支：dev  
> 基准说明：所有代码事实必须以 `dev` 分支为准；所有任务必须优先读取 `*-codex.md`、迁移执行约束、迁移测试清单。

---

## 1. 总览

### 1.1 执行原则

本计划用于调度多个 Agent 并发执行 DDD 第一轮迁移。

核心原则：

1. 只执行各上下文 `*-codex.md` 中定义的第一轮范围。
2. 不按原始实施计划扩大范围。
3. 不做强制大预处理拆分。
4. 不改 HTTP API 契约。
5. 不改数据库表结构或 migration。
6. 不删除已有测试。
7. 每个 Agent 必须读取本上下文的执行约束和测试清单。
8. 每一波合并前必须完成上下文测试，合并后必须完成全量后端测试。

### 1.2 Agent 角色

| Agent 角色 | 职责 | 触发时机 |
|---|---|---|
| 开发 Agent | 按本上下文 `*-codex.md`、执行约束、测试清单修改代码 | 每个上下文独立执行 |
| 合规检测 Agent | 检查依赖方向、函数长度、注释、API 兼容、测试结果 | 每波合并前后执行 |
| 集成 Agent | 合并 worktree 分支、解决冲突、执行全量回归 | 每波开发完成后执行 |

### 1.3 分波策略

```text
第 0 阶段：基线准备（单 Agent / 人工）
  - 确保 dev 分支代码、计划文档、测试基线可用
  - 不做大规模预处理拆分

第一波（可并行）
  - Agent-Eval: Evaluation 第一轮迁移
  - Agent-Doc:  Document 第一轮迁移

第二波（可并行，依赖第一波合并）
  - Agent-Ret: Retrieval 第一轮迁移
  - Agent-Gov: Governance 第一轮迁移

第三波（单独执行）
  - Agent-KB: KB 第一轮迁移
```

### 1.4 为什么不做强制预处理

原计划要求先拆：

1. `api/ragrouter/register.go`
2. `api/handler/kb/handler.go`
3. `internal/milvus/init.go`

Codex 修订版取消强制预处理，原因是：

1. 各上下文 `*-codex.md` 已明确第一轮只做小切片迁移。
2. 大规模机械拆分会制造额外冲突和行为回归风险。
3. Retrieval 第一轮不能统一三入口。
4. Governance 第一轮不能删除 `/phase4/acceptance` 或重命名 phase wire value。
5. KB 第一轮不能重组路由或一次性拆完 `handler.go`。

如果后续确实需要拆共享文件，必须另开“机械拆分专项”，只移动代码、不改逻辑，并单独回归。

---

## 2. 第 0 阶段：基线准备

### 2.1 确认分支

所有执行必须基于 `dev`。

```powershell
git fetch origin
git switch dev
git status --short --branch
```

要求：

1. 当前分支是 `dev`。
2. 工作区没有与迁移无关的未提交改动。
3. 如果文档不在 `dev` 中，需要先保证每个 worktree 能读取 `gaoerDocs/dev-ddd-refactor/`。

### 2.2 注意 gaoerDocs 被忽略

当前 `.gitignore` 忽略 `gaoerDocs/`。因此多 worktree 执行前必须二选一：

方案 A：强制加入文档到 Git。

```powershell
git add -f gaoerDocs/dev-ddd-refactor
git commit -m "docs: 补充 DDD 迁移计划与执行护栏"
```

方案 B：每个 worktree 创建后手动复制 `gaoerDocs/dev-ddd-refactor/`。

建议使用方案 A，避免 Agent 在 worktree 中读不到任务文档。

### 2.3 基线测试

```powershell
cd backend
go test ./internal/contexts/evaluation/...
go test ./internal/contexts/document/...
go test ./internal/contexts/retrieval/...
go test ./internal/contexts/kb/...
go test ./internal/contexts/governance/...
go test ./api/handler/kb/...
go test ./internal/rag/...
go test ./internal/ragqueue/...
go test ./internal/mcp/...
go build ./...
```

要求：

1. 记录基线通过项。
2. 如果基线已有失败，先记录失败原因。
3. 不得在基线未知的情况下开始并发开发。

---

## 3. Worktree 创建规范

不能让多个 worktree 同时 checkout 同一个 `dev` 分支。必须为每个 Agent 创建独立分支：

```powershell
cd H:\GYT-CODE\rag-retrievalOps
git worktree add -b ddd-eval H:\GYT-CODE\rag-retrievalOps-ddd-eval dev
git worktree add -b ddd-doc  H:\GYT-CODE\rag-retrievalOps-ddd-doc  dev
git worktree add -b ddd-ret  H:\GYT-CODE\rag-retrievalOps-ddd-ret  dev
git worktree add -b ddd-gov  H:\GYT-CODE\rag-retrievalOps-ddd-gov  dev
git worktree add -b ddd-kb   H:\GYT-CODE\rag-retrievalOps-ddd-kb   dev
```

如果分批创建，只创建当前波次需要的 worktree。

---

## 4. 第一波：Evaluation + Document

### 4.1 Agent-Eval 指令

worktree：

```text
H:\GYT-CODE\rag-retrievalOps-ddd-eval
```

必须阅读：

1. `gaoerDocs/dev-ddd-refactor/00-Evaluation上下文DDD迁移实施计划-codex.md`
2. `gaoerDocs/dev-ddd-refactor/00-Evaluation迁移执行约束.md`
3. `gaoerDocs/dev-ddd-refactor/00-Evaluation迁移测试清单.md`
4. `gaoerDocs/28-DDD重构设计与分支集成方案.md`

硬性规则：

1. 只处理 HTTP Evaluation 主链路。
2. 不处理 `cmd/retrieval-eval` CLI 去重。
3. 不修改 HTTP API。
4. 不修改数据库表结构。
5. 不删除已有测试。
6. domain 不依赖 GORM、Hertz、Milvus、Redis。
7. 每阶段按测试清单执行。

最终测试：

```powershell
cd backend
go test ./internal/contexts/evaluation/...
go test ./internal/milvus/evaluation/...
go test ./internal/service/kb/...
go test ./api/handler/kb -run Eval
go test ./api/handler/kb/...
go build ./...
```

提交格式：

```text
feat(evaluation): DDD 第一轮迁移
```

### 4.2 Agent-Doc 指令

worktree：

```text
H:\GYT-CODE\rag-retrievalOps-ddd-doc
```

必须阅读：

1. `gaoerDocs/dev-ddd-refactor/01-Document上下文DDD迁移实施计划-codex.md`
2. `gaoerDocs/dev-ddd-refactor/01-Document迁移执行约束.md`
3. `gaoerDocs/dev-ddd-refactor/01-Document迁移测试清单.md`
4. `gaoerDocs/28-DDD重构设计与分支集成方案.md`

硬性规则：

1. 不改变 `UploadDocument` 异步队列语义。
2. 不合并 `chunking` 与 `splitter`。
3. 不合并 parser client 与 sidecar server adapter。
4. 不让 Eino schema 进入 domain。
5. cleaner 默认关闭时不得改变内容和入库结果。
6. 不修改 HTTP API。
7. 不修改数据库结构。

最终测试：

```powershell
cd backend
go test ./internal/contexts/document/...
go test ./internal/documentparser/...
go test ./internal/milvus/chunking/... ./internal/milvus/splitter/... ./internal/milvus/chunkmeta/...
go test ./internal/parserprovider/...
go test ./internal/cleaner/...
go test ./internal/ragqueue/...
go test ./api/handler/kb/...
go build ./...
```

提交格式：

```text
feat(document): DDD 第一轮迁移
```

### 4.3 第一波合并

```powershell
cd H:\GYT-CODE\rag-retrievalOps
git switch dev
git merge ddd-eval
git merge ddd-doc
cd backend
go test ./internal/contexts/evaluation/...
go test ./internal/contexts/document/...
go test ./api/handler/kb/...
go test ./internal/ragqueue/...
go build ./...
```

合并要求：

1. 如果 Evaluation 已经完成，可跳过 `ddd-eval`。
2. 冲突优先保留 API 和数据库兼容。
3. 任一上下文测试失败，不进入第二波。

---

## 5. 第二波：Retrieval + Governance

### 5.1 前提

1. 第一波已合并到 `dev`。
2. 第一波测试和合规检测通过。
3. `/v1/retrieve`、MCP、Governance 路由基线已记录。

### 5.2 Agent-Ret 指令

worktree：

```text
H:\GYT-CODE\rag-retrievalOps-ddd-ret
```

必须阅读：

1. `gaoerDocs/dev-ddd-refactor/02-Retrieval上下文DDD迁移实施计划-codex.md`
2. `gaoerDocs/dev-ddd-refactor/02-Retrieval迁移执行约束.md`
3. `gaoerDocs/dev-ddd-refactor/02-Retrieval迁移测试清单.md`
4. `gaoerDocs/28-DDD重构设计与分支集成方案.md`

硬性规则：

1. 不统一 HTTP、legacy KB、MCP 三入口。
2. MCP 默认继续通过 HTTP client 调 `/v1/retrieve`。
3. 不改变 `/v1/retrieve` 实际 JSON。
4. 不移动 semantic cache 外层短路位置。
5. 不把 `schema.Document`、Milvus `entity`、`KBRetrieveLog` 放入 domain。
6. 不完整重写 HybridRetriever。
7. 不 per request 创建 Cross-Encoder gRPC 连接。

最终测试：

```powershell
cd backend
go test ./internal/contexts/retrieval/...
go test ./internal/milvus/retrieval/...
go test ./api/handler/kb -run Retrieve
go test ./api/handler/rag/...
go test ./internal/mcp/...
go test ./internal/cache/...
go build ./...
```

提交格式：

```text
feat(retrieval): DDD 第一轮迁移
```

### 5.3 Agent-Gov 指令

worktree：

```text
H:\GYT-CODE\rag-retrievalOps-ddd-gov
```

必须阅读：

1. `gaoerDocs/dev-ddd-refactor/04-Governance上下文DDD迁移实施计划-codex.md`
2. `gaoerDocs/dev-ddd-refactor/04-Governance迁移执行约束.md`
3. `gaoerDocs/dev-ddd-refactor/04-Governance迁移测试清单.md`
4. `gaoerDocs/28-DDD重构设计与分支集成方案.md`

硬性规则：

1. 不删除 `/phase4/acceptance`。
2. 不重命名 `phase3/phase3admin` 包。
3. 不修改 `phase1/phase2` 等 wire value。
4. 不修改 YAML、env、snapshot schema。
5. 不把 config mutation 和 Milvus reconfigure 放入 domain。
6. 不把索引构建、健康检查、报表、审计采集放入 Governance。
7. 保持 retrieve 主链路中的 release/experiment/strategy flag 行为不变。

最终测试：

```powershell
cd backend
go test ./internal/contexts/governance/...
go test ./internal/rag/...
go test ./internal/config/...
go test ./api/handler/kb/...
go test ./api/handler/kb -run Retrieve
go build ./...
```

提交格式：

```text
feat(governance): DDD 第一轮迁移
```

### 5.4 第二波合并

```powershell
cd H:\GYT-CODE\rag-retrievalOps
git switch dev
git merge ddd-ret
git merge ddd-gov
cd backend
go test ./internal/contexts/retrieval/...
go test ./internal/contexts/governance/...
go test ./api/handler/kb/...
go test ./internal/mcp/...
go test ./internal/rag/...
go test ./...
go build ./...
```

合并要求：

1. Retrieval 不能破坏 MCP HTTP client 拓扑。
2. Governance 不能删除 phase4 路由。
3. 任一主链路回归失败，不进入 KB。

---

## 6. 第三波：KB 单独执行

### 6.1 前提

1. 第一波和第二波已合并到 `dev`。
2. Evaluation、Document、Retrieval、Governance 的测试清单均通过或已记录既有失败。
3. KB 迁移前再次冻结 `/api/kb` 与 `/api/admin/kb` 路由。

### 6.2 Agent-KB 指令

worktree：

```text
H:\GYT-CODE\rag-retrievalOps-ddd-kb
```

必须阅读：

1. `gaoerDocs/dev-ddd-refactor/03-KB上下文DDD迁移实施计划-codex.md`
2. `gaoerDocs/dev-ddd-refactor/03-KB迁移执行约束.md`
3. `gaoerDocs/dev-ddd-refactor/03-KB迁移测试清单.md`
4. `gaoerDocs/28-DDD重构设计与分支集成方案.md`

硬性规则：

1. 不重组路由注册。
2. 不一次性拆完 `handler.go`。
3. 不把 index lifecycle 纳入 KB 第一轮。
4. 不给 `kb_index_registry` 引入 `kb_id` 语义。
5. 保留 tenant legacy fallback。
6. 保留 collection lazy assign 和 config fallback。
7. 保留 upload/job 状态机和 publish failure compensation。
8. 保留 adminOnly 路由 gating。

最终测试：

```powershell
cd backend
go test ./internal/contexts/kb/...
go test ./api/handler/kb/...
go test ./internal/model/...
go test ./internal/ragqueue/...
go test ./internal/milvus/...
go test ./...
go build ./...
```

提交格式：

```text
feat(kb): DDD 第一轮迁移
```

### 6.3 第三波合并

```powershell
cd H:\GYT-CODE\rag-retrievalOps
git switch dev
git merge ddd-kb
cd backend
go test ./internal/contexts/kb/...
go test ./api/handler/kb/...
go test ./internal/model/...
go test ./internal/ragqueue/...
go test ./...
go build ./...
```

---

## 7. 合规检测规则

### 7.1 通用检查

| 检查项 | 要求 |
|---|---|
| domain 依赖方向 | 不依赖 GORM、Hertz、Milvus SDK、Redis、gRPC、config.Global |
| application 依赖方向 | 不直接处理 Hertz 请求对象，不直接依赖 GORM/Milvus/Redis SDK |
| GORM tag | 不出现在 domain |
| HTTP API | 路由、method、请求参数、响应结构不变 |
| DB schema | migration 和表结构不变 |
| 测试 | 不删除已有测试，不用 build 替代 test |
| 注释 | 新增注释使用中文，技术术语可保留英文 |

### 7.2 上下文专项检查

| 上下文 | 专项检查 |
|---|---|
| Evaluation | 不处理 CLI 去重；状态仍为 `pending/running/succeeded/failed/canceled` |
| Document | 上传异步语义不变；cleaner disabled 不改变内容；domain 不含 Eino schema |
| Retrieval | `/v1/retrieve` JSON 不变；MCP 仍走 HTTP client；semantic cache 位置不变 |
| Governance | `/phase4/acceptance` 不删除；phase wire value 不变；config mutation 不进 domain |
| KB | tenant fallback 不变；collection binding 不变；job 状态机不变 |

### 7.3 合规检测输出模板

```text
检查范围：
基准分支：
检查命令：

| 检查项 | 状态 | 违规详情 |
|---|---|---|
| domain 依赖方向 | PASS/FAIL | ... |
| HTTP API 兼容 | PASS/FAIL | ... |
| 测试清单 | PASS/FAIL | ... |

结论：
是否允许合并：
后续技术债：
```

---

## 8. 冲突解决原则

1. 优先保留 HTTP API 兼容。
2. 优先保留数据库结构兼容。
3. 优先保留已上线行为。
4. 冲突涉及多个上下文时，不在当前 Agent 中擅自扩大范围。
5. 不确定时保留旧路径 wrapper，并记录后续技术债。
6. 禁止为解决冲突删除测试。

---

## 9. Worktree 清理

合并完成且验证通过后：

```powershell
git worktree remove H:\GYT-CODE\rag-retrievalOps-ddd-eval
git worktree remove H:\GYT-CODE\rag-retrievalOps-ddd-doc
git worktree remove H:\GYT-CODE\rag-retrievalOps-ddd-ret
git worktree remove H:\GYT-CODE\rag-retrievalOps-ddd-gov
git worktree remove H:\GYT-CODE\rag-retrievalOps-ddd-kb

git branch -d ddd-eval
git branch -d ddd-doc
git branch -d ddd-ret
git branch -d ddd-gov
git branch -d ddd-kb
```

如果某分支未合并，不得删除。

---

## 10. 禁止事项

1. 禁止直接按原始 `00-04` 实施计划执行，必须使用 `*-codex.md`。
2. 禁止跳过迁移执行约束和迁移测试清单。
3. 禁止强制大预处理拆分作为并发前置条件。
4. 禁止多个 worktree checkout 同一个 `dev` 分支。
5. 禁止所有上下文同时并发。
6. 禁止跨上下文扩大修改范围。
7. 禁止只跑 `go build` 不跑 `go test`。
8. 禁止修改 HTTP API 契约。
9. 禁止修改数据库结构。
10. 禁止删除已有测试。
