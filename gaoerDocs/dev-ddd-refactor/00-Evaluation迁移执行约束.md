# Evaluation 迁移执行约束

> 版本：v1  
> 日期：2026-07-03  
> 状态：执行护栏  
> 适用分支：dev  
> 关联计划：[00-Evaluation上下文DDD迁移实施计划-codex.md](./00-Evaluation上下文DDD迁移实施计划-codex.md)

---

## 1. 执行目标

本文件用于约束 Evaluation 上下文第一轮 DDD 迁移的执行范围，避免在代码修改过程中扩大重构边界。

第一轮迁移只解决一件事：

> 将 HTTP Evaluation 主链路中的领域模型、用例编排、基础设施适配逐步迁入 `backend/internal/contexts/evaluation/`，同时保持现有外部行为不变。

---

## 2. 必须遵守

1. 必须基于 `dev` 分支执行代码修改。
2. 修改前先确认工作区状态，不能覆盖他人未提交改动。
3. 必须先阅读 `00-Evaluation上下文DDD迁移实施计划-codex.md`。
4. 第一轮只处理 HTTP Evaluation 主链路。
5. 每一步迁移必须保持现有 HTTP 路由、请求参数、响应结构不变。
6. 每一步迁移必须保持数据库表结构不变。
7. 每一步迁移必须保留已有测试，不得通过删除或跳过测试来让验证通过。
8. domain 层必须保持纯净，不得依赖 GORM、Hertz、Milvus、Redis、全局配置、HTTP 请求对象。
9. application 层负责用例编排，不直接处理 Hertz 请求对象，不直接拼接数据库查询细节。
10. infrastructure 层负责 GORM、文件系统、Milvus、Redis 等技术实现，不承载核心业务规则。
11. handler 只做参数解析、鉴权上下文传递、调用 application 服务、响应转换。
12. 每完成一个阶段，必须执行对应测试，并记录通过、失败或无法执行的原因。

---

## 3. 禁止事项

1. 禁止修改 HTTP API 契约。
2. 禁止修改数据库表结构、migration 或线上数据格式。
3. 禁止删除已有测试。
4. 禁止在 domain 层引入 GORM tag、Hertz 类型、Milvus SDK、Redis SDK。
5. 禁止把 `cmd/retrieval-eval` CLI 去重纳入第一轮迁移。
6. 禁止把 Document、Retrieval、KB、Governance 上下文纳入本轮迁移。
7. 禁止在迁移早期大规模重写业务逻辑。
8. 禁止长期保留同一业务能力的新旧两套实现。
9. 禁止用 `map[string]interface{}` 作为 domain 仓储接口的更新参数。
10. 禁止为了让编译通过而把旧依赖直接搬进新 domain 包。

---

## 4. 第一轮范围

### 4.1 包含

1. `backend/internal/milvus/evaluation/` 中相对纯净的 Evaluation 类型、指标、质量门、运行器逻辑。
2. `backend/api/handler/kb/handler_eval_dataset.go` 中的评估数据集 HTTP 适配和可抽取编排逻辑。
3. `backend/api/handler/kb/handler_eval_run.go` 中的评估运行 HTTP 适配和可抽取编排逻辑。
4. `backend/api/handler/kb/handler_eval_report.go` 中的评估报告 HTTP 适配和可抽取编排逻辑。
5. `backend/internal/model/kb_eval_*.go` 中对 `internal/milvus/evaluation` 的反向依赖治理。
6. `backend/internal/service/kb/eval_execution.go` 中服务于 HTTP Evaluation 主链路的执行器适配。

### 4.2 不包含

1. `cmd/retrieval-eval/main.go` 的 CLI 去重。
2. `handler_strategy_insights.go` 的大范围重构。
3. Document、Retrieval、KB、Governance 上下文迁移。
4. 新任务队列、异步调度框架、后台 worker 重构。
5. 新数据库表、新 migration、新配置中心。
6. 前端页面改造。

---

## 5. 状态兼容

评估运行状态必须沿用现有模型语义：

```text
pending
running
succeeded
failed
canceled
```

不得引入 `completed` 替代 `succeeded`。

---

## 6. 分层边界

### 6.1 domain

允许：

1. Go 标准库。
2. Evaluation 领域实体、值对象、领域服务、领域接口。
3. 纯计算逻辑，例如指标计算、质量门判断、报告结果聚合。

禁止：

1. GORM、Hertz、Milvus、Redis。
2. ORM tag。
3. HTTP 请求或响应对象。
4. 文件系统读写。
5. 全局配置读取。
6. 日志、指标、告警的直接发送。

### 6.2 application

允许：

1. 调用 domain 类型和 domain 接口。
2. 编排创建数据集、导入用例、创建评估运行、执行评估、读取报告等用例。
3. 管理事务边界和异步执行入口。

禁止：

1. 直接依赖 Hertz 请求对象。
2. 直接依赖 GORM、Milvus、Redis 的具体实现。
3. 直接读写报告文件。
4. 承载 HTTP 响应格式转换。

### 6.3 infrastructure

允许：

1. 实现 domain 定义的仓储接口。
2. 使用 GORM 模型和 mapper。
3. 使用文件系统实现报告存取。
4. 使用 Milvus/Retrieval 适配器实现 Searcher。

禁止：

1. 反向调用 handler。
2. 把核心业务规则写进 GORM 模型。
3. 绕过 domain/application 直接暴露给 HTTP handler 使用。

### 6.4 handler

允许：

1. 解析 HTTP 参数。
2. 获取鉴权和租户上下文。
3. 调用 application 服务。
4. 将 application 结果转换为原有响应结构。

禁止：

1. 直接调用 `model.GetDB()`。
2. 直接调用 `os.ReadFile` 或 `os.WriteFile` 读取评估报告。
3. 直接启动评估执行细节。
4. 写评估指标、质量门、用例校验等领域规则。

---

## 7. 推荐执行顺序

1. 迁移 domain 纯类型和纯计算逻辑。
2. 定义 domain 仓储接口和用例所需值对象。
3. 建立 application 服务骨架。
4. 建立 infrastructure 仓储、报告存储、Searcher 适配。
5. 逐步瘦身 `handler_eval_*`。
6. 保留旧包兼容层，确认测试后再清理可安全废弃的旧路径。

---

## 8. 每步交付要求

每完成一个阶段，提交或汇报时必须说明：

1. 本阶段修改了哪些文件。
2. 是否改变 HTTP API 契约。
3. 是否改变数据库结构。
4. 是否新增或调整测试。
5. 已执行哪些测试命令。
6. 哪些测试失败，以及失败原因。
7. 是否存在后续技术债记录。

---

## 9. Codex 执行提示词

新开 Codex 任务时，可直接使用以下约束：

```text
请基于 gaoerDocs/dev-ddd-refactor/00-Evaluation上下文DDD迁移实施计划-codex.md 执行第一轮 Evaluation 上下文 DDD 迁移。

执行前必须阅读：
1. gaoerDocs/dev-ddd-refactor/00-Evaluation上下文DDD迁移实施计划-codex.md
2. gaoerDocs/dev-ddd-refactor/01-Evaluation迁移执行约束.md
3. gaoerDocs/dev-ddd-refactor/02-Evaluation迁移测试清单.md

严格限制范围：
- 只处理 HTTP Evaluation 主链路
- 不处理 cmd/retrieval-eval CLI 去重
- 不改 HTTP API
- 不改数据库表结构
- 不删除已有测试
- 不扩大到 Document/Retrieval/KB/Governance
- 每完成一个阶段跑对应测试并汇报结果
```
