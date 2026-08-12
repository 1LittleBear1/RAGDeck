---
paths:
  - internal/ragplatform/domain/**/*.go
---

# Domain 层开发规则（DDD 领域层，按现状宽松约束）

## 当前状态
本层目前为空壳占位阶段（仅有 KBContract、RetrieveContract 等接口定义）。
待 DDD 改造推进后再收紧约束，现阶段保持宽松。

## 职责（目标状态）
定义领域契约（接口）、领域对象、领域事件。
是整个 DDD 分层中最纯净的一层，不依赖任何基础设施。

## 当前约束（宽松）

### 允许依赖
- Go 标准库
- 自身包内的其他类型

### 建议避免（现阶段不强制，改造后转为强制）
- `internal/repository`：数据访问——Domain 定义接口，不依赖实现
- `internal/model`：GORM 模型——Domain 用自己的领域类型，不混用 ORM 模型
- `internal/service` / `internal/ragplatform/application`：上层服务
- `api/*`：HTTP 层
- `gorm.io/gorm`、`github.com/cloudwego/hertz` 等任何框架

> 注：待 application 层充实、DDD 改造正式启动后，本文件将升级为"零容忍"强制约束。

## 设计原则（目标状态）
- 只定义接口和纯数据结构，不写实现逻辑
- 领域类型不带 ORM tag（不写 `gorm:"column:xxx"`）
- 接口方法命名用业务语言，不用技术语言（用 `GrantAccess` 不用 `InsertPermission`）
