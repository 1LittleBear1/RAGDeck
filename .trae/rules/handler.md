---
paths:
  - api/handler/**/*.go
---

# Handler 层开发规则（api/handler/）

## 职责
Handler 层只负责：解析 HTTP 请求 → 调用 Service/Application 层 → 组装响应。
不承载任何业务逻辑。

## 依赖约束（强制，新代码必须遵守）

### 允许依赖
- `api/response`：统一响应封装
- `api/router/middleware`：中间件
- `internal/service`：传统业务服务层
- `internal/ragplatform/application`：DDD 应用服务层
- `internal/ragplatform/domain`：DDD 领域契约（接口类型、DTO 定义）
- `internal/auth`：认证（鉴权上下文提取）
- `internal/errors`：错误封装（错误码定义）
- `github.com/cloudwego/hertz/pkg/app`：HTTP 框架
- 标准库（context、fmt、time 等）

### 禁止依赖（违反必须重构）
- `internal/repository`：数据访问层——必须通过 Service 间接调用
- `internal/model`：数据模型——Handler 不应直接操作 GORM 模型，用 DTO 隔离
- `internal/milvus`：核心检索领域——必须通过 Service 间接调用
- `internal/config`：配置层——通过依赖注入获取，不直接读配置

> 存量说明：部分历史 handler 文件直接 import repository/model，已标记为技术债，后续迭代时渐进重构。新代码不得延续此违规模式。

## 代码规范

### 请求/响应隔离
- 请求参数用独立的 `xxxRequest` 结构体，打 `json` tag
- 响应数据用独立的 `xxxResponse` 结构体，打 `json` tag
- 禁止把 `internal/model` 的 GORM 模型直接作为响应返回

### 错误处理
- 调用 Service 后必须检查 error，不得忽略
- 用 `response` 包统一错误码，不要直接 `c.JSON(500, ...)`
- error 必须 wrap 上下文：`fmt.Errorf("查询告警失败: %w", err)`

### 命名
- 文件名：`handler_<业务>.go`，如 `handler_alerts.go`
- 函数名：动词开头，如 `ListAlerts`、`CreateKB`、`UpdateStrategy`
- 测试文件：`handler_<业务>_test.go`，与源文件同目录

### 注释（中文）
- 每个 handler 函数必须注释说明：处理什么请求、调用哪个 Service、返回什么
- 行内注释用中文，技术术语可保留英文
