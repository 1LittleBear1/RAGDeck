# Retrieval 上下文 DDD 迁移实施计划（Codex 修订版）

> 版本：v1-codex  
> 日期：2026-07-03  
> 状态：可作为第一轮执行计划  
> 适用分支：dev  
> 基准说明：计划文档来自当前工作区，代码事实必须以 `dev` 分支为准。

---

## 1. 第一轮目标

Retrieval 第一轮不做三入口统一，不重写 HybridRetriever，不改变 MCP 调用拓扑。

第一轮只做：

1. 建立 `contexts/retrieval` 的领域类型和端口边界。
2. 明确 `/v1/retrieve`、legacy KB retrieve、MCP tool、semantic cache 的现有契约。
3. 抽取不依赖 Milvus/Eino/GORM/Hertz 的纯策略函数候选。
4. 保留现有 `kb.Retrieve` 入口链路、semantic cache 短路、日志、成本、审计、metrics 行为。
5. 为后续拆分 HybridRetriever 建立测试护栏。

---

## 2. dev 分支事实

1. `/v1/retrieve` 的 handler 主要做认证/授权，然后委托 `kb.Retrieve`。
2. 实际 wire response 来自 legacy `retrieveResponse`，字段为 `request_id/items/evidence_gate_result/citation_check/refusal`。
3. MCP handler 默认通过 HTTP client 调 `/v1/retrieve`，并保留 Authorization 透传、错误映射、structured output 和 readable text。
4. legacy KB retrieve 未传 `kb_id/kb_ids` 时会检索所有 active KB；MCP 要求必须传 `kb_id` 或 `kb_ids`。
5. semantic cache 在真正检索前短路命中，命中时也写日志、成本、metrics；未命中后异步回填。
6. `SearchResult` 当前持有 `[]*schema.Document`，相关文件仍依赖 Milvus SDK/Eino。
7. `KBRetrieveLog` 混合检索、缓存、成本、审计、租户、API key、source API 等平台字段，不应直接进入 retrieval domain。

---

## 3. 第一轮包含范围

### 3.1 domain

允许新增：

1. `CandidateDoc`、`RetrieveIntent`、`RetrieveDecision` 等不依赖 Eino/Milvus 的类型。
2. `FusionPolicy`、`TopKPolicy`、`EvidencePolicy` 等纯规则接口。
3. 不触碰 wire response 的内部值对象。

禁止第一轮直接迁入：

1. `SearchResult` 原结构体。
2. `converter.go` 中依赖 Milvus `entity` 的转换。
3. `search.go` 中依赖 Eino retriever/Milvus SDK 的类型。
4. `KBRetrieveLog`。

### 3.2 application

允许：

1. 建立 `RetrieveCoreService` 骨架。
2. 输出 `RetrieveOutcome + Metrics + Events`，由 adapter/decorator 持久化日志和成本。
3. 设计 semantic cache decorator 的位置。

禁止第一轮：

1. 将 MCP handler 改为直连 application。
2. 直接替换 legacy `kb.Retrieve` 全链路。
3. 移除 semantic cache 外层短路。
4. 改变无 KB 参数时 legacy 检索所有 active KB 的语义。

### 3.3 infrastructure

允许：

1. 用 adapter 包装现有 `milvus/retrieval` 实现。
2. 将 Milvus/Eino schema 转换集中到 mapper。
3. 保持 Cross-Encoder 连接生命周期，不做 per request 创建。

---

## 4. 修订后的迁移步骤

### 步骤 1：冻结外部契约

1. 记录 `/v1/retrieve` 实际响应字段。
2. 记录 legacy `/api/admin/kb/retrieve` 响应字段。
3. 记录 MCP `retrieve_knowledge` structured output 和错误映射。
4. 记录 semantic cache payload、scope、top_k 精确匹配规则。

验证：

```powershell
cd backend
go test ./api/handler/rag/...
go test ./api/handler/kb -run Retrieve
go test ./internal/mcp/...
go build ./...
```

### 步骤 2：定义 domain 自有类型

1. 新增 `contexts/retrieval/domain/candidate.go`。
2. 新增 `contexts/retrieval/domain/policies.go`。
3. 新增 `contexts/retrieval/domain/metrics.go`，只放不依赖平台模型的摘要类型。
4. 不迁移 `schema.Document` 和 Milvus `entity`。

验证：

```powershell
cd backend
go test ./internal/contexts/retrieval/domain/...
go build ./...
```

### 步骤 3：建立 application façade，不切入口

1. 新增 `contexts/retrieval/application/retrieve_core_service.go` 骨架。
2. 将现有 `kb.Retrieve` 看作 compatibility adapter，暂不移除。
3. 设计 semantic cache decorator，但第一轮只保留旧链路行为。

验证：

```powershell
cd backend
go test ./internal/contexts/retrieval/application/...
go test ./api/handler/kb -run Retrieve
go build ./...
```

### 步骤 4：包装现有检索实现

1. 用 infrastructure adapter 包装现有 dense/hybrid 检索。
2. 保持 parent-child、fusion、rerank、evidence gate、citation check、debug trace 原行为。
3. Cross-Encoder 连接复用和 fallback 行为不变。

验证：

```powershell
cd backend
go test ./internal/milvus/retrieval/...
go test ./internal/contexts/retrieval/infrastructure/...
go build ./...
```

### 步骤 5：只做可回滚的最小接入

1. 如需接入 application，先在 legacy `kb.Retrieve` 内部局部委托，不改变 handler 调用链。
2. MCP 继续通过 HTTP client 调 `/v1/retrieve`。
3. 日志、成本、审计、cache 保持原位置。

验证：

```powershell
cd backend
go test ./api/handler/kb -run Retrieve
go test ./api/handler/rag/...
go test ./internal/mcp/...
go test ./internal/cache/...
go test ./...
go build ./...
```

---

## 5. 后续迭代

以下内容不进入第一轮：

1. MCP 直连 application。
2. 三入口统一替换。
3. 完整拆分 `HybridRetriever`。
4. 改变 `/v1/retrieve` 响应字段。
5. 改变 semantic cache scope、命中、回填策略。
6. 将 `KBRetrieveLog` 放入 retrieval domain。

---

## 6. 最终验收

```powershell
cd backend
go test ./internal/contexts/retrieval/...
go test ./internal/milvus/retrieval/...
go test ./api/handler/kb -run Retrieve
go test ./api/handler/rag/...
go test ./internal/mcp/...
go test ./internal/cache/...
go test ./...
go build ./...
```

验收必须说明：

1. `/v1/retrieve` 实际 JSON 是否不变。
2. MCP 是否仍走 HTTP client。
3. semantic cache 命中和回填位置是否不变。
4. legacy 无 KB 参数行为是否不变。
5. 是否修改 HTTP API 或数据库结构。
