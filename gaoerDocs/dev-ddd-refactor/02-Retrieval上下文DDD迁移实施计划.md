# Retrieval 上下文 DDD 迁移实施计划

> 版本：v1
> 日期：2026-06-30
> 状态：待评审
> 分支：dev
> 依赖：[28-DDD重构设计与分支集成方案.md](../28-DDD重构设计与分支集成方案.md)
> 迁移顺序：第 3 步（Document 之后）

---

## 1. 迁移目标

将 Retrieval（检索）上下文从当前混合架构迁移到 DDD 分层结构。

Retrieval 上下文涵盖：混合检索、融合、重排、证据门控、查询改写、Cross-Encoder。

### 1.1 验收标准

1. 检索相关单测通过。
2. MCP 检索调用兼容。
3. 关键检索策略结果不劣化。
4. HTTP API 路由和响应结构不变。
5. domain 层不依赖 GORM、Hertz、Milvus SDK、Redis。

---

## 2. 当前代码分析

### 2.1 文件清单与规模

| 模块 | 文件数 | 总行数 | 当前位置 |
|---|---|---|---|
| 检索引擎核心 | 21 | ~5500+ | `internal/milvus/retrieval/` |
| HTTP 检索入口 | 1 | ~800 | `api/handler/rag/retrieve.go` |
| KB Handler 检索编排 | 1（handler.go 相关段） | ~800 | `api/handler/kb/handler.go` Retrieve 函数 |
| MCP 检索入口 | 1 | ~200 | `internal/mcp/handler/retrieve.go` |
| DDD 骨架（空壳） | 3 | ~40 | `internal/ragplatform/` |
| Cross-Encoder | 若干 | ~800+ | `internal/milvus/retrieval/` 中 |
| **合计** | **~28** | **~8000+** | |

### 2.2 核心发现

1. **12/21 个文件是纯领域逻辑**：零基础设施依赖，但全部放在 `milvus/retrieval` 包中。
2. **HybridRetriever 是 God Object**：440 行方法编排 14 个阶段。
3. **三个入口各自编排检索流程**：KB handler / 评估工具 / MCP，无统一 application 服务。
4. **Cross-Encoder 的 gRPC 依赖混入领域包**。
5. **domain 契约反向依赖 application 层**：`ragplatform/domain/retrieve_contract.go` import `ragplatform/application`。
6. **`ragplatform/` 与 `contexts/retrieval/` 双轨空壳**。

### 2.3 主要边界问题

| 问题 | 说明 |
|---|---|
| 领域逻辑困在 milvus/ 包下 | 12 个纯逻辑文件放在 `internal/milvus/retrieval/`，包名暗示基础设施绑定 |
| HybridRetriever 过载 | 440 行方法内联 14 个阶段：查询改写→稀疏搜索→密集搜索→融合→去重→重排→证据门控→引用检查→… |
| 三入口无统一服务 | KB handler、MCP handler、评估 CLI 各自编排，逻辑重复 |
| Cross-Encoder gRPC 混入 | reranker 依赖 gRPC 客户端，应在 infrastructure 层 |
| KBRetrieveLog 上帝结构体 | 80+ 字段混合 KB/Retrieval/Cache/Citation/Experiment/Release/Cost/Audit 上下文 |

---

## 3. 迁移步骤

### 步骤 1：domain 层 — 检索领域模型与接口

**目标**：将纯领域类型和接口迁入 `contexts/retrieval/domain/`。

**操作**：

1. 创建 `contexts/retrieval/domain/types.go`，从 `milvus/retrieval/` 迁入核心类型：
   - `RetrieveOptions`、`SearchResult`、`CandidateDoc`
   - `DocumentLanguage`、`DocumentCategory`（从 document_metadata 解除的依赖）
   - `FusionResult`、`RerankResult`、`CitationCheck`
2. 创建 `contexts/retrieval/domain/interfaces.go`，定义核心接口：
   ```go
   type Searcher interface {
       Search(ctx context.Context, query string, opts SearchOptions) (*SearchResult, error)
   }

   type Fusioner interface {
       Fuse(ctx context.Context, results []SearchResult) (*FusionResult, error)
   }

   type Reranker interface {
       Rerank(ctx context.Context, query string, docs []CandidateDoc) ([]RerankResult, error)
   }

   type EvidenceGate interface {
       Evaluate(ctx context.Context, query string, docs []CandidateDoc) (*GateResult, error)
   }

   type QueryRewriter interface {
       Rewrite(ctx context.Context, query string) ([]string, error)
   }
   ```
3. 从 `milvus/retrieval/` 迁入纯领域逻辑文件：
   - `fusion.go`（RRF 融合算法）
   - `dedupe.go`（去重规则）
   - `filter.go`（过滤规则）
   - `metadata.go`（元数据处理）
   - `title_boost.go`（标题加权规则）
   - `topk_policy.go`（TopK 策略规则）
   - `citation_consistency.go`（引用一致性检查）
   - `evidence_gate.go`（证据门控规则）
   - `rewrite.go`（查询改写规则，非 LLM 部分）
   - `converter.go`（类型转换，纯函数）

**验证**：
- `go build ./internal/contexts/retrieval/domain/...` 通过
- domain 包不 import Milvus SDK / GORM / Hertz

### 步骤 2：domain 层 — 检索 Pipeline 规则

**目标**：将 HybridRetriever 的编排逻辑提取为 domain 级 Pipeline 定义。

**操作**：

1. 创建 `contexts/retrieval/domain/pipeline.go`，定义检索 Pipeline 的领域模型：
   ```go
   type PipelineStage string
   const (
       StageQueryRewrite   PipelineStage = "query_rewrite"
       StageSparseSearch   PipelineStage = "sparse_search"
       StageDenseSearch    PipelineStage = "dense_search"
       StageFusion         PipelineStage = "fusion"
       StageDedupe         PipelineStage = "dedupe"
       StageRerank         PipelineStage = "rerank"
       StageEvidenceGate   PipelineStage = "evidence_gate"
       StageCitationCheck  PipelineStage = "citation_check"
       StageTopKPolicy     PipelineStage = "topk_policy"
   )

   type Pipeline struct {
       stages []PipelineStage
       config PipelineConfig
   }

   type PipelineConfig struct {
       EnableRerank        bool
       EnableEvidenceGate  bool
       EnableCitationCheck bool
       EnableQueryRewrite  bool
       TopK                int
       // ...
   }
   ```
2. 创建 `contexts/retrieval/domain/pipeline_builder.go`，从 `hybrid_search.go` 提取 Pipeline 构建逻辑（纯配置，不含执行）。

**验证**：
- `go build ./internal/contexts/retrieval/domain/...` 通过

### 步骤 3：application 层 — 检索编排服务

**目标**：建立统一的检索应用服务，替代三入口各自编排。

**操作**：

1. 创建 `contexts/retrieval/application/retrieve_service.go`：
   ```go
   type RetrieveService struct {
       searcher      domain.Searcher
       fusioner      domain.Fusioner
       reranker      domain.Reranker
       evidenceGate  domain.EvidenceGate
       queryRewriter domain.QueryRewriter
       logRepo       domain.RetrieveLogRepository
   }

   // Retrieve 统一检索入口（替代 KB handler / MCP / CLI 各自编排）
   func (s *RetrieveService) Retrieve(ctx context.Context, req RetrieveRequest) (*RetrieveResponse, error)
   ```
2. 从 `api/handler/kb/handler.go` 的 `Retrieve` 函数提取编排逻辑（~800 行），按 Pipeline 阶段拆分为多个方法。
3. 从 `api/handler/rag/retrieve.go` 提取 MCP/直接检索入口的编排逻辑。
4. 创建 `contexts/retrieval/application/debug_trace.go`，从 `milvus/retrieval/debug_trace.go` 迁入调试追踪编排。

**验证**：
- `go build ./internal/contexts/retrieval/application/...` 通过
- application 层不直接依赖 Milvus SDK / GORM

### 步骤 4：infrastructure 层 — Milvus 适配器

**目标**：将 Milvus SDK 依赖隔离到 infrastructure。

**操作**：

1. 创建 `contexts/retrieval/infrastructure/milvus_searcher.go`，实现 `domain.Searcher`：
   - 封装 `hybrid_search.go` 中的 Milvus 查询逻辑
   - 封装 `sparse_search.go`、`sparse_inverted_index.go`
2. 创建 `contexts/retrieval/infrastructure/cross_encoder_reranker.go`，实现 `domain.Reranker`：
   - 从 `milvus/retrieval/reranker.go` 提取 Cross-Encoder gRPC 调用
   - 从 `milvus/retrieval/` 提取 JaccardReranker / ConfigurableReranker
3. 创建 `contexts/retrieval/infrastructure/retrieve_log_repo.go`，用 GORM 实现 `domain.RetrieveLogRepository`。
4. 创建 `contexts/retrieval/infrastructure/controlled_query_rewriter.go`，实现 `domain.QueryRewriter`（LLM 调用部分）。

**验证**：
- `go build ./internal/contexts/retrieval/infrastructure/...` 通过
- Milvus SDK 仅在 infrastructure 层出现

### 步骤 5：适配器层与入口统一

**目标**：三个检索入口统一调用 application 服务。

**操作**：

1. 修改 `api/handler/kb/handler.go` 的 `Retrieve`，改为调用 `application.RetrieveService.Retrieve()`。
2. 修改 `api/handler/rag/retrieve.go`，改为调用同一个 `RetrieveService`。
3. 修改 `internal/mcp/handler/retrieve.go`，改为调用同一个 `RetrieveService`。
4. 更新 `api/ragrouter/register.go` 的检索路由注册。
5. 更新 `internal/service/kb/eval_execution.go` 的 `retrievalSearcher`，改为调用 `RetrieveService`。

**验证**：
```powershell
cd backend
go test ./internal/contexts/retrieval/...
go test ./api/handler/kb/...
go test ./api/handler/rag/...
go test ./internal/mcp/...
go build ./...
```

### 步骤 6：清理与去重

**目标**：消除重复代码，清理旧路径。

**操作**：

1. 删除 `internal/ragplatform/domain/retrieve_contract.go` 对 `ragplatform/application` 的反向依赖。
2. 将 `internal/ragplatform/` 的内容合并到 `contexts/retrieval/`，废弃 ragplatform 目录。
3. 消除 `cmd/retrieval-eval/main.go` 中重复的 `buildSearcher` 逻辑。
4. 更新所有测试 import 路径。

---

## 4. 文件迁移映射

### 4.1 目标文件结构

```text
backend/internal/contexts/retrieval/
├── domain/
│   ├── doc.go
│   ├── types.go                    (核心类型)
│   ├── interfaces.go               (Searcher/Fusioner/Reranker/EvidenceGate/QueryRewriter 接口)
│   ├── pipeline.go                 (Pipeline 模型与配置)
│   ├── pipeline_builder.go         (Pipeline 构建)
│   ├── fusion.go                   (从 milvus/retrieval/fusion.go)
│   ├── dedupe.go                   (从 milvus/retrieval/dedupe.go)
│   ├── filter.go                   (从 milvus/retrieval/filter.go)
│   ├── metadata.go                 (从 milvus/retrieval/metadata.go)
│   ├── title_boost.go              (从 milvus/retrieval/title_boost.go)
│   ├── topk_policy.go              (从 milvus/retrieval/topk_policy.go)
│   ├── citation_consistency.go     (从 milvus/retrieval/citation_consistency.go)
│   ├── evidence_gate.go            (从 milvus/retrieval/evidence_gate.go)
│   ├── rewrite.go                  (从 milvus/retrieval/rewrite.go 非LLM部分)
│   ├── rewrite_sources.go          (从 milvus/retrieval/rewrite_sources.go)
│   ├── converter.go                (从 milvus/retrieval/converter.go)
│   └── repository.go               (RetrieveLogRepository 接口)
├── application/
│   ├── doc.go
│   ├── retrieve_service.go         (统一检索服务)
│   ├── debug_trace.go              (调试追踪编排)
│   └── dto.go                      (检索请求/响应 DTO)
├── infrastructure/
│   ├── doc.go
│   ├── milvus_searcher.go          (Milvus 向量查询适配)
│   ├── sparse_searcher.go          (稀疏检索适配)
│   ├── cross_encoder_reranker.go   (Cross-Encoder gRPC 适配)
│   ├── jaccard_reranker.go         (Jaccard 重排)
│   ├── configurable_reranker.go    (可配置重排)
│   ├── controlled_query_rewriter.go (LLM 查询改写适配)
│   ├── retrieve_log_repo.go        (GORM 实现)
│   └── parent_child.go             (父子块检索适配)
└── interfaces/
    ├── doc.go
    └── dto.go
```

---

## 5. 风险与应对

### 5.1 HybridRetriever 拆分

**风险**：440 行方法拆分后可能改变检索行为。

**应对**：
- 先提取 Pipeline 定义和配置，不改执行逻辑。
- 逐步将各阶段从方法内联改为接口调用。
- 通过评估测试对比检索结果。

### 5.2 三入口统一

**风险**：KB handler 的 Retrieve 函数内联了缓存、实验、发布、成本追踪等跨上下文逻辑。

**应对**：
- `RetrieveService.Retrieve()` 只负责检索编排。
- 缓存、实验、发布、成本追踪通过 application 层的 hook 或 decorator 模式注入。
- 不在第一阶段处理这些横切关注点。

### 5.3 Cross-Encoder gRPC

**风险**：Cross-Encoder 依赖外部 gRPC 服务，迁移时连接管理需要保持。

**应对**：
- gRPC 连接初始化移入 infrastructure 层。
- domain 层只定义 Reranker 接口。

---

## 6. 实施顺序

```text
步骤 1: domain 核心类型与接口
    ↓ 验证: go build + domain 单测
步骤 2: domain Pipeline 规则
    ↓ 验证: go build + pipeline 单测
步骤 3: application 检索编排服务
    ↓ 验证: go build + application 单测
步骤 4: infrastructure Milvus 适配器
    ↓ 验证: go build + integration 测试
步骤 5: 适配器层与入口统一
    ↓ 验证: 三入口测试 + API 兼容性
步骤 6: 清理与去重
    ↓ 验证: 全量测试 + 检索回归
```

---

## 7. 禁止事项

1. 不在 domain 层引入 Milvus SDK、GORM、Hertz、gRPC。
2. 不删除已有测试。
3. 不修改 HTTP API 契约。
4. 不在第一阶段处理缓存、实验、发布等横切关注点。
5. 不一次性拆完 HybridRetriever，逐步迁移。
