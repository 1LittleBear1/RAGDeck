# Document 上下文 DDD 迁移实施计划（Codex 修订版）

> 版本：v1-codex  
> 日期：2026-07-03  
> 状态：可作为第一轮执行计划  
> 适用分支：dev  
> 基准说明：计划文档来自当前工作区，代码事实必须以 `dev` 分支为准。

---

## 1. 第一轮目标

Document 上下文第一轮迁移只做“行为不变的边界建立与薄切迁移”：

1. 在 dev 已有 `backend/internal/contexts/document/` 骨架内补充领域类型、端口和适配器说明。
2. 抽取不改变行为的纯类型、纯规范化规则和可安全包裹的切分端口。
3. 保持上传接口“创建文档和 Job 后发布队列消息”的异步语义不变。
4. 保持 `ragqueue` 消费、重试、暂停、补偿扫描、metrics、Redis ack 行为不变。
5. 不合并 `chunking` 与 `splitter` 两套切分实现。
6. 不合并 `documentparser.HTTPProvider` 与 `parserprovider.DoclingClient`。
7. 不强制接入 cleaner；`enable_cleaning: false` 时不得改变解析、切分、入库结果。

---

## 2. dev 分支事实

1. `backend/internal/contexts/document/{domain,application,infrastructure,interfaces}/doc.go` 已存在，不是从零创建目录。
2. `UploadDocument` 当前负责鉴权、租户隔离、文件校验、去重、OSS 保存、事务创建 `KBDocument`/`KBIngestJob`，然后发布 `ragqueue.PublishKnowledgeIngest`。
3. 真正解析、切分、入库发生在 `backend/internal/ragqueue/consumer.go`。
4. `chunking.Strategy` 当前返回 `*schema.Document`，并依赖 `documentparser.NormalizedDocument`。
5. `chunking` 与 `splitter` 在 dev 上仍是双入口：consumer 使用 chunking，`MarkdownImporter` 使用 splitter。
6. `documentparser.HTTPProvider` 是主服务调用 parser sidecar 的客户端；`parserprovider` 是 sidecar 服务端和 Docling 客户端，不是简单重复实现。
7. `backend/internal/cleaner/` 已存在，但当前主要由测试、demo 和配置引用，尚未成为默认入库链路。

---

## 3. 第一轮包含范围

### 3.1 domain

允许新增：

1. `DocumentChunk`、`ChunkMetadata`、`NormalizedDocumentView` 等领域自有类型。
2. 不依赖 Eino/Milvus/Hertz/GORM 的纯规则。
3. `ChunkingPolicy`、`DocumentNormalizer`、`MetadataPolicy` 等接口。

禁止第一轮直接迁入：

1. 返回 `*schema.Document` 的 `chunking.Strategy` 原实现。
2. 直接依赖 `documentparser.NormalizedDocument` 的实现细节。
3. 直接依赖 splitter、Milvus manager、config.Global、文件系统、metrics/log 的代码。

### 3.2 application

允许新增：

1. `IngestDocumentService`：由 queue consumer 调用，编排解析、切分、索引写入。
2. `UploadCommandService`：可选，只封装“上传校验、去重、创建 doc/job、发布消息”，但不得同步入库。
3. `JobStatePort`、`DocumentStatusPort`、`CollectionResolverPort`、`IndexerPort`、`MetricsPort` 等端口。

禁止第一轮：

1. 让 `UploadDocument` 直接执行完整入库。
2. 改变 `pending -> processing -> completed/failed/dead/retrying` 状态机。
3. 改变 retry backoff、补偿扫描、暂停开关、ack 语义。

### 3.3 infrastructure

允许：

1. 包装现有 `documentparser.HTTPProvider`。
2. 包装现有 `parserprovider` sidecar 调用边界。
3. 包装现有 chunking/splitter 为 application 端口实现。
4. 包装 cleaner 为 shadow-mode adapter。

禁止第一轮：

1. 合并 parser provider 两套角色。
2. 合并 splitter/chunking 算法。
3. cleaner 默认参与改写或拒绝入库。

---

## 4. 修订后的迁移步骤

### 步骤 1：确认 dev 骨架与边界规则

1. 复查 `backend/internal/contexts/document/*/doc.go`。
2. 补充 domain 禁止依赖清单：GORM、Hertz、Milvus SDK、Redis、Eino schema、config、OS 文件 I/O、metrics/log。
3. 记录当前上传、队列、解析、切分、入库链路。

验证：

```powershell
cd backend
go test ./internal/documentparser/...
go test ./internal/milvus/chunking/... ./internal/milvus/splitter/... ./internal/milvus/chunkmeta/...
go test ./internal/ragqueue/...
go build ./...
```

### 步骤 2：定义 Document 领域自有类型

1. 新增 `contexts/document/domain/chunk.go`。
2. 新增 `contexts/document/domain/metadata.go`。
3. 新增 `contexts/document/domain/ports.go`。
4. 不迁移 `schema.Document` 到 domain。

验证：

```powershell
cd backend
go test ./internal/contexts/document/domain/...
go build ./...
```

### 步骤 3：建立 application 端口和服务骨架

1. 新增 `IngestDocumentService` 服务骨架，由 consumer 调用。
2. 抽象解析、切分、索引、状态更新、metrics 端口。
3. 保留现有 consumer 主流程，只在局部可控点委托 application。

验证：

```powershell
cd backend
go test ./internal/contexts/document/application/...
go test ./internal/ragqueue/...
go build ./...
```

### 步骤 4：用 infrastructure 适配现有实现

1. 用 adapter 包装现有 parser client。
2. 用 adapter 包装现有 chunking/splitter，不改算法。
3. 用 adapter 包装 indexer 写入。
4. cleaner 只允许 shadow report，不改变内容和拒绝结果。

验证：

```powershell
cd backend
go test ./internal/contexts/document/infrastructure/...
go test ./internal/documentparser/...
go test ./internal/parserprovider/...
go test ./internal/cleaner/...
go build ./...
```

### 步骤 5：最小接入 queue consumer

1. 只在 `ragqueue` 中替换可控的解析/切分/索引编排点。
2. 保留 claim、pause、retry、failure classify、ack、metrics 语义。
3. 不改 HTTP 上传返回结构。

验证：

```powershell
cd backend
go test ./internal/ragqueue/...
go test ./api/handler/kb/...
go test ./...
go build ./...
```

---

## 5. 后续迭代

以下内容不进入第一轮：

1. 合并 `chunking` 与 `splitter`。
2. 合并 parser client 与 sidecar server adapter。
3. 语义切分重构。
4. cleaner 默认开启或参与拒绝入库。
5. 改造 `UploadDocument` 为同步入库。
6. 重写文件存储、OSS、Milvus manager。

---

## 6. 最终验收

第一轮完成后至少执行：

```powershell
cd backend
go test ./internal/contexts/document/...
go test ./internal/documentparser/...
go test ./internal/milvus/chunking/... ./internal/milvus/splitter/... ./internal/milvus/chunkmeta/...
go test ./internal/parserprovider/...
go test ./internal/cleaner/...
go test ./internal/ragqueue/...
go test ./api/handler/kb/...
go test ./...
go build ./...
```

验收必须说明：

1. 上传接口是否仍返回 `document_id/job_id/status=pending`。
2. 队列消费状态机是否不变。
3. cleaner 默认关闭是否不改变内容。
4. chunk golden 是否无非预期差异。
5. 是否修改 HTTP API 或数据库结构。
