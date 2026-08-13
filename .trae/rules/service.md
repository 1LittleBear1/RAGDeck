---
paths:
  - internal/service/**/*.go
  - internal/ragplatform/application/**/*.go
---

# Service / Application 层开发规则

## 职责
承载业务逻辑：参数校验、业务规则编排、调用 Repository 持久化、跨模块协调。
是 Handler 和 Repository 之间的唯一桥梁。

## 依赖约束（强制，新代码必须遵守）

### 允许依赖
- `internal/repository`：数据访问层
- `internal/model`：数据模型
- `internal/errors`：错误封装
- `internal/cache`：缓存层
- `internal/config`：配置层（读取业务配置）
- `internal/observability`：可观测性（打点、trace）
- `internal/auth`：认证（权限校验）
- `internal/quota`：配额检查
- `internal/alert`：告警上报
- `internal/storage`：文件存储
- `internal/ragqueue` / `internal/ragplatform/mq`：消息队列
- `internal/rag`：RAG 编排（治理、发布控制）
- `internal/documentparser`：文档解析
- `internal/ragplatform/domain`：DDD 领域契约（仅 application 层）
- 标准库、第三方库（gorm、redis 等）

### 禁止依赖
- `api/handler`：HTTP 层——Service 不得感知 HTTP
- `api/response`：响应封装——Service 返回业务 error，不返回 HTTP 响应
- `github.com/cloudwego/hertz`：HTTP 框架——Service 不得依赖 Web 框架
- `internal/milvus`：核心检索领域——如需调用检索，通过接口抽象解耦

> 存量说明：`internal/ragplatform/application/` 目前为空壳占位阶段，按现状宽松约束，待 DDD 改造推进后再收紧。

## 代码规范

### 构造函数注入
- 用构造函数注入 Repository 依赖，不用全局变量
- 示例：`func NewKBPermissionService(repo *repository.XxxRepo) *KBPermissionService`

### 事务边界
- 事务在 Service 层开启和提交，不泄漏到 Handler
- 用 `repo.WithTx(ctx, func(tx) {...})` 模式

### 错误处理
- 用 `internal/errors` 包封装错误，区分业务错误和系统错误
- error 必须 wrap 上下文，不得直接 return 原始 error

### 命名
- 结构体：`XxxService`，如 `KBPermissionService`
- 方法：动词 + 业务对象，如 `GrantPermission`、`ListByTenant`
- 文件名：`<业务>_service.go`
