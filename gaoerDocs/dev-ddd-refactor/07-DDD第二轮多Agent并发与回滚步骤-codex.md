# DDD 第二轮多 Agent 并发与回滚步骤（Codex）

> 状态：第二轮执行步骤  
> 适用范围：第二轮多 Agent / worktree / 合并 / 回滚  
> 配套文档：`07-DDD第二轮重构实施计划-codex.md`、`07-DDD第二轮重构执行约束-codex.md`、`07-DDD第二轮重构测试清单-codex.md`

## 1. 总原则

1. 所有 worktree 必须从最新 `dev` 创建独立分支。
2. 不允许多个 worktree checkout 同一个 `dev` 分支。
3. Wave 1 必须串行完成并合并后，才允许 Wave 2 / Wave 3a / Wave 4 受控并行。
4. 每个波次合并前必须完成本波测试清单。
5. 每个波次合并后必须在 `dev` 执行全量后端测试。
6. 每个波次合并后创建轻量 tag，便于定位和回滚。
7. 回滚优先使用 `git revert` 合并提交，不使用 `git reset --hard`。

## 2. 分支命名

| 波次 | 分支名 | worktree 目录建议 |
| --- | --- | --- |
| Wave 0 | `ddd-r2-baseline` | `../rag-retrievalOps-r2-baseline` |
| Wave 1 | `ddd-r2-retrieval` | `../rag-retrievalOps-r2-retrieval` |
| Wave 2 | `ddd-r2-evaluation` | `../rag-retrievalOps-r2-evaluation` |
| Wave 3a | `ddd-r2-governance-a` | `../rag-retrievalOps-r2-governance-a` |
| Wave 3b | `ddd-r2-governance-b` | `../rag-retrievalOps-r2-governance-b` |
| Wave 4a | `ddd-r2-kb` | `../rag-retrievalOps-r2-kb` |
| Wave 4b | `ddd-r2-document` | `../rag-retrievalOps-r2-document` |
| Wave 5 | `ddd-r2-cleanup-inventory` | `../rag-retrievalOps-r2-cleanup-inventory` |

## 3. Worktree 创建

示例：

```powershell
git switch dev
git status --short --branch
git worktree add -b ddd-r2-retrieval ..\rag-retrievalOps-r2-retrieval dev
```

创建后必须复制或准备本地 `.env`，但不得提交真实密钥。

## 4. 执行顺序

### 4.1 Wave 0

1. 在主工作区或 `ddd-r2-baseline` 执行。
2. 处理 `backend/config.yaml` 未提交改动归属。
3. 记录 baseline smoke 输出。
4. 不做业务重构。

合并要求：

1. 如果只产出文档，可直接合并。
2. 如果修复配置文件，必须单独提交。

Tag：

```powershell
git tag r2-wave0-baseline
```

### 4.2 Wave 1

1. 从 Wave 0 后的最新 `dev` 创建 `ddd-r2-retrieval`。
2. 只修改 Retrieval 范围。
3. 按 R1-R7 分步提交。
4. 合并前跑 Wave 1 全量测试。

合并后在 `dev` 执行：

```powershell
go test ./...
go build ./...
docker compose config --quiet
```

Tag：

```powershell
git tag r2-wave1-done
```

### 4.3 Wave 2 / Wave 3a / Wave 4 并行窗口

允许并行条件：

1. Wave 1 已合并。
2. `r2-wave1-done` 已创建。
3. 每个分支从 Wave 1 后的最新 `dev` 创建。
4. 函数范围互斥。

推荐并行：

1. Wave 2 Evaluation。
2. Wave 3a Governance flags/gate/phase4。
3. Wave 4a KB 或 Wave 4b Document。

禁止并行：

1. Wave 2 与 Wave 3b 同时改 `handler_strategy_insights.go`。
2. Wave 1 与 Wave 4 同时改 `handler.go`。
3. 两个 Agent 同时改同一个 handler 函数。

### 4.4 Wave 3b

Wave 3b 必须在 Wave 2 和 Wave 3a 合并后执行。

原因：

1. `handler_strategy_insights.go` 同时受 Evaluation 和 Governance 影响。
2. reports / audit / vector contract 涉及多个旧包。

### 4.5 Wave 5

Wave 5 必须在所有代码迁移波次合并后执行。

Wave 5 只产出清单，不删除旧包。

## 5. 合并流程

每个波次合并前：

1. 确认分支基于正确 `dev`。
2. 确认只修改允许范围。
3. 执行本波测试清单。
4. 记录 smoke 输出。
5. 记录回滚方式。

合并后：

1. 切回 `dev`。
2. 执行 `go test ./...`。
3. 执行 `go build ./...`。
4. 如涉及 API 行为，执行 Docker smoke。
5. 创建 tag。

## 6. 回滚策略

### 6.1 首选回滚

如果某波次合并后发现 P0/P1：

1. 停止后续波次合并。
2. 保留失败现场日志。
3. 使用 `git revert <merge_commit>` 回滚该波次。
4. 回滚后执行 `go test ./...` 和 `go build ./...`。
5. Docker smoke 确认恢复。

### 6.2 代码路径回切

如果新 application 路径失败但旧路径仍可用：

1. handler 临时切回旧调用路径。
2. 保留新 application 代码但不接流量。
3. 增加测试覆盖失败场景。
4. 后续修复后再重新切换。

### 6.3 禁止回滚方式

1. 禁止未沟通直接 `git reset --hard`。
2. 禁止删除用户未提交改动。
3. 禁止为回滚删除测试。
4. 禁止回滚时顺手重构无关代码。

## 7. 冲突解决规则

1. 先确认冲突函数归属哪个波次。
2. 以已合并 `dev` 的业务行为为准。
3. 不用“保留两份逻辑”解决冲突。
4. 不为解决冲突修改 API 契约。
5. 冲突解决后必须重跑相关测试。

## 8. Agent 汇报模板

每个 Agent 完成时必须汇报：

```markdown
## 波次

- 分支：
- 基于 commit：
- 修改范围：

## 修改摘要

- ...

## 回滚方式

- 合并提交：
- 旧路径是否保留：
- 如何切回：

## 测试

| 命令 | 结果 | 备注 |
| --- | --- | --- |

## Smoke

| Endpoint | Status | 关键字段 | Baseline diff |
| --- | --- | --- | --- |

## 风险

- P0/P1/P2/P3：
- 后续事项：
```

## 9. Worktree 清理

合并并验证通过后：

```powershell
git worktree remove ..\rag-retrievalOps-r2-retrieval
git branch -d ddd-r2-retrieval
```

如果分支尚未合并，不得删除 worktree。

