---
paths:
  - internal/milvus/**/*.go
---

# Milvus 核心检索领域开发规则

## 职责
RAG 检索核心：向量检索、重排、融合、切分、评测、存储索引。
是项目的核心领域，独立于 Web 层。

## 依赖约束（强制，新代码必须遵守）

### 允许依赖
- `internal/config`：配置
- `internal/errors`：错误封装
- `internal/observability`：可观测性
- `internal/cache`：语义缓存
- Milvus SDK、Embedding 客户端等
- 标准库

### 禁止依赖（核心隔离原则）
- `api/*`：HTTP 层——检索核心不感知 Web
- `internal/service` / `internal/ragplatform/application`：上层服务
- `internal/repository`：数据访问——如需持久化，通过接口抽象

## 设计原则
- 对外通过接口暴露能力，不暴露内部实现
- 检索策略可插拔（fusion/reranker/rewrite 各自独立）
- 不得在检索核心里直接操作 MySQL（通过接口解耦）
