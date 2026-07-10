---
paths:
  - internal/service/**/*.go
  - internal/contexts/*/application/**/*.go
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
- `internal/contexts/*/domain`：DDD 领域契约（仅 application 层）
- 标准库、第三方库（gorm、redis 等）

### 禁止依赖
- `api/handler`：HTTP 层--Service 不得感知 HTTP
- `api/response`：响应封装--Service 返回业务 error，不返回 HTTP 响应
- `github.com/cloudwego/hertz`：HTTP 框架--Service 不得依赖 Web 框架
- `internal/milvus`：核心检索领域--如需调用检索，通过接口抽象解耦

> 遗留说明：`internal/ragplatform/` 为 DDD 改造前的旧结构，已被 `internal/contexts/` 取代，
> 新代码不得在 `internal/ragplatform/` 下新增文件，存量文件按迭代计划逐步迁移或删除。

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
