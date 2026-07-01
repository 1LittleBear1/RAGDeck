---
paths:
  - internal/repository/**/*.go
  - internal/ragplatform/repository/**/*.go
---

# Repository 层开发规则（数据访问层）

## 职责
封装数据访问细节：GORM 操作、Redis 操作、Milvus 存储。
向上提供数据 CRUD 接口，向下屏蔽存储实现。

## 依赖约束（强制，新代码必须遵守）

### 允许依赖
- `internal/model`：数据模型
- `internal/errors`：错误封装
- `gorm.io/gorm`、`github.com/redis/go-redis` 等存储客户端
- 标准库

### 禁止依赖
- `internal/service` / `internal/ragplatform/application`：上层服务
- `api/*`：HTTP 层
- `internal/milvus/retrieval`：检索逻辑（存储层不碰业务检索）

## 代码规范
- 一个表对应一个 Repository 结构体
- 构造函数注入 `*gorm.DB`
- 不返回 `*gorm.DB` 给上层，封装成业务 error
- 文件名：`<业务>_repository.go`
