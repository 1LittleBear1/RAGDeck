# RAG 编排层开发规则（internal/rag/）

## 职责
RAG 平台业务编排：特性开关（governance）、灰度发布（release）、实验平台（experiment）、
索引生命周期管理（indexlifecycle）、阶段 3 契约（phase3）。
是检索核心（milvus）和上层服务（service）之间的编排层。

## 与 milvus 层的区别
- `internal/milvus/`：检索核心，负责向量检索、重排、融合、切分、评测（技术导向）
- `internal/rag/`：业务编排，负责特性开关、灰度发布、实验管理（业务导向）

## 依赖约束（强制，新代码必须遵守）

### 允许依赖
- `internal/milvus`：检索核心（调用检索能力）
- `internal/config`：配置层
- `internal/errors`：错误封装
- `internal/observability`：可观测性
- `internal/model`：数据模型（读取策略配置等）
- 标准库

### 禁止依赖（违反必须重构）
- `api/*`：HTTP 层——编排层不感知 Web
- `internal/service` / `internal/ragplatform/application`：上层服务——编排层不被 service 直接调用时才允许，若 service 需要编排能力，通过接口抽象
- `internal/repository`：数据访问——如需持久化，通过接口抽象或由 service 传入

## 代码规范
- 特性开关用常量定义：`FlagXxx = "RAG_ENABLE_XXX"`
- 灰度发布控制器用状态机模式，状态变更需加锁
- 编排逻辑不直接操作 HTTP 请求/响应
- 文件名：`<功能>.go`，如 `governance.go`、`controller.go`、`state.go`
