# DDD 第三轮多 Agent 并发与回滚步骤（Codex）

> 状态：第三轮执行步骤
> 适用范围：第三轮多 Agent / worktree / 合并 / 回滚
> 配套文档：`10-第三轮DDD迭代完成计划评审修订补充-codex.md`、`10-第三轮DDD迭代完成执行约束-codex.md`、`10-第三轮DDD迭代完成测试清单-codex.md`
> 执行方：AI Agent（必须严格按本文件顺序与规则执行）

## 1. 总原则

1. 所有 worktree 必须从最新 `dev` 创建独立分支。
2. 不允许多个 worktree checkout 同一个 `dev` 分支。
3. Wave 1 必须串行完成并合并后，才允许后续波次受控并行。
4. 每个波次合并前必须完成本波测试清单。
5. 每个波次合并后必须在 `dev` 执行全量后端测试。
6. 每个波次合并后创建轻量 tag，便于定位和回滚。
7. 回滚优先使用 `git revert` 合并提交，不使用 `git reset --hard`。
8. 旧包删除与引用切换不得在同一提交。
9. 所有命令在仓库根目录或 `backend/` 目录下执行（测试命令在 `backend/` 下）。

## 2. 波次依赖与并行关系

```
Wave 1（串行，必须先完成）
  ├── Wave 2a（依赖 Wave 1）
  │     ├── Wave 2b（依赖 Wave 2a，串行）
  │     └── Wave 3a（依赖 Wave 2a，可与 Wave 2b 并行）
  │           ├── Wave 3b（依赖 Wave 3a，串行）
  │           └── Wave 4（依赖 Wave 3a，可与 Wave 3b 并行）
  └── Wave 5a（依赖 Wave 1，可与 Wave 2a 并行）
        └── Wave 5b（依赖 Wave 5a，串行）
              └── Wave 5c（依赖 Wave 5a、5b，串行）
                    ├── Wave 5 收尾（依赖 5c，删除旧包）
                    └── Wave 6（依赖 Wave 5c，可与 Wave 4 并行）
                          └── Wave 7（依赖 Wave 5c、6，串行）
                                └── Wave 8a（依赖 Wave 7，可并行）
                                      └── Wave 8 终验（依赖全部）
```

### 2.1 允许并行窗口

| 并行组 | 条件 | 禁止冲突 |
| --- | --- | --- |
| Wave 2b + Wave 3a | Wave 2a 已合并 | 无文件冲突（2b 改 governance/infrastructure，3a 改 config.go/phase3admin） |
| Wave 3b + Wave 4 | Wave 3a 已合并 | 无文件冲突（3b 删 phase3，4 改 handler_strategy_insights） |
| Wave 5a + Wave 2a | Wave 1 已合并 | handler.go 不重叠（5a 改 924 行，2a 改 36 行 import） |
| Wave 6 + Wave 4 | Wave 5c 已合并 | 无文件冲突 |

### 2.2 禁止并行

1. Wave 5a、5b、7 任意两者同时改 `handler.go`。
2. Wave 4 与任何其他波次同时改 `handler_strategy_insights.go`。
3. Wave 3a 与 Wave 3b 同时（3a 切换引用，3b 删包，必须串行）。
4. 两个 Agent 同时改同一个 handler 函数。

## 3. 分支命名

| 波次 | 分支名 | worktree 目录建议 |
| --- | --- | --- |
| Wave 1 | `ddd-r3-wave1-dormant` | `../rag-retrievalOps-r3-wave1` |
| Wave 2a | `ddd-r3-wave2a-gov-const` | `../rag-retrievalOps-r3-wave2a` |
| Wave 2b | `ddd-r3-wave2b-compensation` | `../rag-retrievalOps-r3-wave2b` |
| Wave 3a | `ddd-r3-wave3a-phase3-refs` | `../rag-retrievalOps-r3-wave3a` |
| Wave 3b | `ddd-r3-wave3b-phase3-delete` | `../rag-retrievalOps-r3-wave3b` |
| Wave 4 | `ddd-r3-wave4-phase3admin` | `../rag-retrievalOps-r3-wave4` |
| Wave 5a | `ddd-r3-wave5a-experiment` | `../rag-retrievalOps-r3-wave5a` |
| Wave 5b | `ddd-r3-wave5b-release` | `../rag-retrievalOps-r3-wave5b` |
| Wave 5c | `ddd-r3-wave5c-semantic-cache` | `../rag-retrievalOps-r3-wave5c` |
| Wave 5 收尾 | `ddd-r3-wave5-cleanup` | `../rag-retrievalOps-r3-wave5-cleanup` |
| Wave 6 | `ddd-r3-wave6-shared-types` | `../rag-retrievalOps-r3-wave6` |
| Wave 7 | `ddd-r3-wave7-handler-slim` | `../rag-retrievalOps-r3-wave7` |
| Wave 8a | `ddd-r3-wave8a-mcp-test` | `../rag-retrievalOps-r3-wave8a` |
| Wave 8 | `ddd-r3-wave8-final` | `../rag-retrievalOps-r3-wave8` |

## 4. Worktree 创建

示例（以 Wave 1 为例）：

```powershell
git switch dev
git pull
git status --short --branch
git worktree add -b ddd-r3-wave1-dormant ..\rag-retrievalOps-r3-wave1 dev
```

创建后必须复制或准备本地 `.env`，但不得提交真实密钥。

## 5. 执行顺序

### 5.1 Wave 1（串行，必须先完成）

1. 从最新 `dev` 创建 `ddd-r3-wave1-dormant`。
2. 删除 `eval_execution.go` + `internal/milvus/evaluation`。
3. 处置 `kb_eval_case.go` / `kb_eval_run.go` 归属。
4. 执行 Wave 1 测试清单。
5. 合并到 `dev`。

合并后在 `dev` 执行：

```powershell
go test ./...
go build ./...
```

Tag：

```powershell
git tag r3-wave1-done
```

### 5.2 Wave 2a + Wave 5a 并行窗口

允许条件：Wave 1 已合并，`r3-wave1-done` 已创建。

并行：

1. Wave 2a（governance 常量迁移）。
2. Wave 5a（experiment 收口）。

冲突控制：

- Wave 2a 改 `handler.go:36` import 行与 `EnqueueCompensation` 调用点。
- Wave 5a 改 `handler.go:35` import 行与 924 行 `experiment.Decide` 调用。
- 两波次改 `handler.go` 不同区域，但合并时可能冲突；合并第二个波次时以已合并 `dev` 为准 rebase。

各自合并后打 tag：`r3-wave2a-done`、`r3-wave5a-done`。

### 5.3 Wave 2b + Wave 3a 并行窗口

允许条件：Wave 2a 已合并。

并行：

1. Wave 2b（补偿队列迁移）。
2. Wave 3a（phase3 引用方切换，含 config.go）。

无文件冲突。各自合并后打 tag：`r3-wave2b-done`、`r3-wave3a-done`。

### 5.4 Wave 3b + Wave 4 并行窗口

允许条件：Wave 3a 已合并。

并行：

1. Wave 3b（phase3 路由常量迁移 + 删除 phase3）。
2. Wave 4（phase3admin 收口）。

无文件冲突。各自合并后打 tag：`r3-wave3b-done`、`r3-wave4-done`。

### 5.5 Wave 5b（串行）

允许条件：Wave 5a 已合并。

1. 迁移 release handler 编排到 governance application。
2. 切换 `handler.go:907`、191、3702-3850。
3. 合并后打 tag：`r3-wave5b-done`。

### 5.6 Wave 5c（串行）

允许条件：Wave 5a、5b 已合并。

1. semantic cache 端口抽象，按 l2 → l3 → l5 → l6 顺序。
2. 合并后打 tag：`r3-wave5c-done`。

### 5.7 Wave 5 收尾 + Wave 6 并行窗口

允许条件：Wave 5c 已合并。

并行：

1. Wave 5 收尾（删除 experiment / release 旧包）。
2. Wave 6（检索共享类型提取）。

注意：Wave 5 收尾删除旧包前必须确认无引用；Wave 6 不依赖旧包删除。各自合并后打 tag：`r3-wave5-cleanup-done`、`r3-wave6-done`。

### 5.8 Wave 7（串行）

允许条件：Wave 5c、Wave 6 已合并。

1. handler.go 最终瘦身。
2. 合并后打 tag：`r3-wave7-done`。

### 5.9 Wave 8a（可并行）

允许条件：Wave 7 已合并。

1. rag-mcp-server 测试门控评估。
2. 合并后打 tag：`r3-wave8a-done`。

### 5.10 Wave 8 终验（串行）

允许条件：全部波次已合并。

1. 执行 Wave 8 测试清单全量验证。
2. 输出第三轮验收报告。
3. 打 tag：`r3-wave8-done`、`ddd-r3-complete`。

## 6. 合并流程

每个波次合并前：

1. 确认分支基于正确 `dev`（`git log --oneline -5` 确认 base commit）。
2. 确认只修改允许范围（对照执行约束）。
3. 执行本波测试清单。
4. 记录 smoke 输出（涉及 API 行为时）。
5. 记录旧包直引扫描结果（切换前后对比）。
6. 记录回滚方式。

合并后：

1. 切回 `dev`。
2. 执行 `go test ./...`。
3. 执行 `go build ./...`。
4. 如涉及 API 行为，执行 Docker smoke。
5. 创建 tag。

## 7. 回滚策略

### 7.1 首选回滚（波次级）

如果某波次合并后发现 P0/P1：

1. 停止后续波次合并。
2. 保留失败现场日志。
3. 使用 `git revert <merge_commit>` 回滚该波次。
4. 回滚后执行 `go test ./...` 和 `go build ./...`。
5. Docker smoke 确认恢复。

### 7.2 代码路径回切

如果新 application 路径失败但旧路径仍可用（适用于 Wave 5a/5b/5c）：

1. handler 临时切回旧调用路径（旧包尚未删除）。
2. 保留新 application 代码但不接流量。
3. 增加测试覆盖失败场景。
4. 后续修复后再重新切换。

注意：Wave 5 收尾删除旧包后此策略失效，因此删除前必须充分验证。

### 7.3 旧包删除回滚

如果 Wave 3b / Wave 4 / Wave 5 收尾删除旧包后发现回归：

1. `git revert` 删除提交（恢复旧包文件）。
2. 旧包恢复后引用方仍指向新路径，需确认是否要一并 revert 切换提交。
3. 不允许只恢复旧包而不恢复切换，否则编译失败。

### 7.4 禁止回滚方式

1. 禁止未沟通直接 `git reset --hard`。
2. 禁止删除用户未提交改动。
3. 禁止为回滚删除测试。
4. 禁止回滚时顺手重构无关代码。
5. 禁止 `git push --force` 到 `dev`。

## 8. 冲突解决规则

1. 先确认冲突文件归属哪个波次。
2. 以已合并 `dev` 的业务行为为准。
3. 不用"保留两份逻辑"解决冲突。
4. 不为解决冲突修改 API 契约。
5. 冲突解决后必须重跑相关测试。
6. `handler.go` 冲突时，按行号区域判断归属（5a: 924 附近；5b: 907/3700-3850；7: 其余编排），不得跨区域合并。

## 9. Agent 汇报模板

每个 Agent 完成时必须汇报：

```markdown
## 波次

- 波次名称：
- 分支：
- 基于 commit：
- 修改范围（文件 + 函数）：

## 修改摘要

- ...

## 旧包引用切换

| 旧包 | 切换前 import 数 | 切换后 import 数 |
| --- | --- | --- |

## 回滚方式

- 合并提交：
- tag：
- 旧路径是否保留：
- 如何切回：

## 测试

| 命令 | 结果 | 备注 |
| --- | --- | --- |

## Smoke（涉及 API 行为时）

| Endpoint | Status | 关键字段 | Baseline diff |
| --- | --- | --- | --- |

## 风险

- P0/P1/P2/P3：
- 后续事项：
```

## 10. Worktree 清理

合并并验证通过后：

```powershell
git worktree remove ..\rag-retrievalOps-r3-wave1
git branch -d ddd-r3-wave1-dormant
```

如果分支尚未合并，不得删除 worktree。

## 11. 终验通过后的清理

Wave 8 终验通过后：

1. 确认所有 tag 已创建（`r3-wave1-done` ... `r3-wave8-done`、`ddd-r3-complete`）。
2. 清理所有已合并的 worktree。
3. 输出第三轮验收报告（参考 `09-DDD第二轮重构集中验收报告-codex.md` 格式）。
4. 在验收报告中显式说明：
   - 旧包直引归零验证结果。
   - domain purity 扫描结果（按修正基线）。
   - `GET /api/admin/kb/documents` 无参 400 为"已知契约限制，非回归"。
   - `cmd/rag-mcp-server` 测试门控评估结论。
   - 第二轮验收报告 §8 的 P2/P3 项处置情况。

## 12. AI Agent 执行检查清单

每个 Agent 开始执行前必须逐条确认：

1. 已阅读评审修订补充计划 §4 事实性纠正。
2. 已阅读执行约束本波次章节。
3. 已阅读测试清单本波次章节。
4. 已确认本波次允许修改范围与禁止范围。
5. 已从最新 `dev` 创建独立 worktree。
6. 已记录基线（旧包直引扫描 + smoke baseline，如涉及 API）。
7. 已确认前置依赖波次已合并（查 tag 是否存在）。

任一条未确认，不得开始代码改动。
