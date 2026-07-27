---
paths:
  - internal/contexts/*/domain/**/*.go
---

# Domain 层开发规则（DDD 领域层，强制约束）

## 当前状态
DDD 改造已落地。各限界上下文（document / evaluation / governance / kb / retrieval）
的 domain 层均已包含领域实体、值对象、端口接口和领域策略，并配套单元测试。

## 职责
定义领域契约（端口接口）、领域对象、领域事件和领域策略。
是整个 DDD 分层中最纯净的一层，不依赖任何基础设施。

## 依赖约束（强制，违反必须重构）

### 允许依赖
- Go 标准库
- 自身包内的其他类型

### 禁止依赖（违反必须重构）
- `internal/repository`：数据访问--Domain 定义接口，不依赖实现
- `internal/model`：GORM 模型--Domain 用自己的领域类型，不混用 ORM 模型
- `internal/service` / `internal/contexts/*/application`：上层服务
- `api/*`：HTTP 层
- `gorm.io/gorm`、`github.com/cloudwego/hertz` 等任何框架

## 设计原则
- 只定义接口和纯数据结构，不写基础设施实现逻辑
- 领域类型不带 ORM tag（不写 `gorm:"column:xxx"`）
- 接口方法命名用业务语言，不用技术语言（用 `GrantAccess` 不用 `InsertPermission`）
