# KB 上下文 DDD 迁移实施计划

> 版本：v1
> 日期：2026-06-30
> 状态：待评审
> 分支：dev
> 依赖：[28-DDD重构设计与分支集成方案.md](../28-DDD重构设计与分支集成方案.md)
> 迁移顺序：第 4 步（Retrieval 之后，耦合最深，最后收口）

---

## 1. 迁移目标

将 KB（知识库）上下文从当前混合架构迁移到 DDD 分层结构。

KB 上下文涵盖：知识库管理、文档归属、集合绑定、索引注册、摄入 Job 管理、摄入管道编排。

### 1.1 验收标准

1. 知识库相关 API 兼容。
2. 前端知识库页面功能不变。
3. 多租户隔离逻辑不劣化。
4. domain 层不依赖 GORM、Hertz、Milvus SDK、Redis。
5. handler.go 从 4000+ 行缩减到纯 HTTP 适配。

---

## 2. 当前代码分析

### 2.1 核心问题：handler.go 是上帝文件

`api/handler/kb/handler.go` 是整个项目最大的问题文件：

| 指标 | 数值 |
|---|---|
| 行数 | 4023+ 行（130KB+） |
| 函数数 | 104 个 |
| 涵盖上下文 | 至少 7 个（KB、Retrieval、Cache、Cost、Audit、Release、Observability） |
| 直接依赖 | 20+ 个包（含 GORM、Hertz、Milvus、config.Global、全局 Dao） |

### 2.2 handler.go 功能模块分类

| 模块 | 行数范围 | 所属上下文 | 处理方式 |
|---|---|---|---|
| KB 管理（CRUD） | ~600 行 | **KB** | 迁入 KB application |
| 文档管理（上传/删除/列表） | ~600 行 | **KB** | 迁入 KB application |
| Job 管理（列表/重试/取消） | ~400 行 | **KB** | 迁入 KB application |
| 检索编排 | ~800 行 | Retrieval | 已在 Retrieval 迁移中处理 |
| 日志与可观测性 | ~500 行 | Observability | 迁入 platform/observability |
| 发布管理 | ~200 行 | Governance | 已在 Governance 迁移中处理 |
| 摄入控制 | ~100 行 | **KB** | 迁入 KB application |
| 仪表盘 | ~100 行 | 跨上下文聚合 | 迁入独立 handler |
| 工具函数 | ~700 行 | Shared Kernel | 迁入 platform/shared |

### 2.3 其他关键问题

| 问题 | 说明 |
|---|---|
| api/handler/kb/ 是"垃圾箱包" | 40+ 文件涵盖 11 个上下文，全部挂在 `/api/kb` 路由下 |
| Model 层 Active Record 模式 | 全局 Dao 变量 + `getDB()` 无法注入 mock |
| 两套仓储模式并存 | `model` 包 Dao（主流）vs `repository` 包 DI（少数），方向正确但不一致 |
| ragplatform DDD 骨架是空壳 | `kb_service.go`、`kb_contract.go`、`kb_repository.go` 全部为空 |
| MilvusManager 全局单例 | 上帝对象聚合 7 个服务，无法注入 mock |
| KBRetrieveLog 上帝结构体 | 80+ 字段混合 8 个上下文 |
| 摄入管道逻辑错位 | 核心管道在 `ragqueue/consumer.go`，应在 KB application 层 |
| 集合绑定逻辑分散 | handler 层写入 DB + milvus 层命名规则 + milvus 层维度探测 |
| DocumentMetadata 反向依赖 | `milvus/document_metadata.go` 携带 KBID 等 KB 领域字段 |
| 租户隔离逻辑散落 | `applyActorIsolationScope` 等工具函数散落在 handler 中 |

---

## 3. 迁移步骤

### 步骤 1：domain 层 — KB 领域模型与接口

**目标**：建立 KB 上下文的核心领域模型。

**操作**：

1. 创建 `contexts/kb/domain/entities.go`，定义纯领域实体（不带 GORM tag）：
   ```go
   type KnowledgeBase struct {
       ID          uint64
       Name        string
       Description string
       TenantID    uint64
       Collection  string
       Status      string
   }

   type Document struct {
       ID          uint64
       KbID        uint64
       FileName    string
       FileSize    int64
       FileType    string
       Status      string
       ChunkCount  int
   }

   type IngestJob struct {
       ID          uint64
       DocumentID  uint64
       KbID        uint64
       Status      string
       RetryCount  int
   }

   type IndexRegistry struct {
       ID              uint64
       KbID            uint64
       CollectionName  string
       Role            string  // active / candidate / rollback
       Status          string
   }
   ```

2. 创建 `contexts/kb/domain/collection_binding.go`，定义集合绑定规则：
   ```go
   type CollectionBinding struct {
       KbID        uint64
       Collection  string
       VectorDim   int
   }

   // CollectionNamingPolicy 集合命名策略接口
   type CollectionNamingPolicy interface {
       Resolve(kbID uint64, vectorDim int) string
   }
   ```

3. 创建 `contexts/kb/domain/repository.go`，定义仓储接口：
   ```go
   type KnowledgeBaseRepository interface {
       Create(ctx context.Context, kb *KnowledgeBase) error
       GetByID(ctx context.Context, id uint64) (*KnowledgeBase, error)
       List(ctx context.Context, filter KBFilter) ([]*KnowledgeBase, error)
       Update(ctx context.Context, id uint64, updates map[string]interface{}) error
       Delete(ctx context.Context, id uint64) error
   }

   type DocumentRepository interface {
       Create(ctx context.Context, doc *Document) error
       GetByID(ctx context.Context, id uint64) (*Document, error)
       ListByKbID(ctx context.Context, kbID uint64, filter DocFilter) ([]*Document, error)
       UpdateStatus(ctx context.Context, id uint64, status string) error
       UpdateChunkCount(ctx context.Context, id uint64, count int) error
       Delete(ctx context.Context, id uint64) error
   }

   type IngestJobRepository interface {
       Create(ctx context.Context, job *IngestJob) error
       GetByID(ctx context.Context, id uint64) (*IngestJob, error)
       ClaimForProcessing(ctx context.Context, id uint64) (*IngestJob, error)
       UpdateStatus(ctx context.Context, id uint64, status string) error
       ListByKbID(ctx context.Context, kbID uint64) ([]*IngestJob, error)
   }
   ```

4. 创建 `contexts/kb/domain/access_policy.go`，定义租户隔离规则：
   ```go
   type Actor struct {
       UserID   uint64
       TenantID uint64
       Role     string
   }

   type AccessPolicy interface {
       CanAccess(actor Actor, kb *KnowledgeBase) bool
       ApplyScope(actor Actor, query KBQuery) KBQuery
   }
   ```

**验证**：
- `go build ./internal/contexts/kb/domain/...` 通过
- domain 包不 import GORM/Hertz/Milvus

### 步骤 2：application 层 — KB 管理服务

**目标**：将 handler.go 中真正属于 KB 的逻辑提取到 application 层。

**操作**：

1. 创建 `contexts/kb/application/kb_service.go`：
   ```go
   type KBService struct {
       kbRepo    domain.KnowledgeBaseRepository
       access    domain.AccessPolicy
       collPolicy domain.CollectionNamingPolicy
   }

   func (s *KBService) CreateKB(ctx context.Context, req CreateKBRequest) (*KnowledgeBase, error)
   func (s *KBService) ListKBs(ctx context.Context, actor domain.Actor) ([]*KnowledgeBase, error)
   func (s *KBService) DeleteKB(ctx context.Context, id uint64) error
   ```
   - 从 `handler.go` 的 `CreateKnowledgeBase`（321 行）提取编排逻辑。
   - 从 `handler.go` 的 `ListKnowledgeBases`（391 行）提取编排逻辑。

2. 创建 `contexts/kb/application/document_service.go`：
   ```go
   type DocumentService struct {
       docRepo   domain.DocumentRepository
       jobRepo   domain.IngestJobRepository
       kbRepo    domain.KnowledgeBaseRepository
       storage   domain.FileStorage       // OSS 抽象
       queue     domain.MessageQueue       // 消息发布抽象
   }

   func (s *DocumentService) UploadDocument(ctx context.Context, req UploadRequest) (*Document, error)
   func (s *DocumentService) ListDocuments(ctx context.Context, kbID uint64, filter DocFilter) ([]*Document, error)
   func (s *DocumentService) DeleteDocument(ctx context.Context, id uint64) error
   ```
   - 从 `handler.go` 的 `UploadDocument`（436 行）提取编排逻辑。

3. 创建 `contexts/kb/application/job_service.go`：
   ```go
   type JobService struct {
       jobRepo domain.IngestJobRepository
   }

   func (s *JobService) ListJobs(ctx context.Context, kbID uint64) ([]*IngestJob, error)
   func (s *JobService) RetryJob(ctx context.Context, id uint64) error
   func (s *JobService) CancelJob(ctx context.Context, id uint64) error
   ```

4. 创建 `contexts/kb/application/ingest_pipeline.go`：
   - 从 `ragqueue/consumer.go` 提取摄入管道编排（调用 Document 上下文的 IngestService）。
   - `ragqueue` 只保留消息收发，编排逻辑移入 KB application。

**验证**：
- `go build ./internal/contexts/kb/application/...` 通过

### 步骤 3：infrastructure 层 — GORM 仓储与 Milvus 适配

**目标**：实现 domain 定义的接口。

**操作**：

1. 创建 `contexts/kb/infrastructure/persistence/`：
   - `kb_repo.go`（GORM 实现 KnowledgeBaseRepository）
   - `document_repo.go`（GORM 实现 DocumentRepository）
   - `job_repo.go`（GORM 实现 IngestJobRepository）
   - `index_registry_repo.go`（GORM 实现 IndexRegistryRepository）
   - `models.go`（GORM 模型定义，带 gorm tag）
   - `mapper.go`（GORM 模型 ↔ domain 实体转换）
2. 创建 `contexts/kb/infrastructure/collection_policy.go`，从 `milvus/kb_collection_binding.go` 迁入命名规则。
3. 创建 `contexts/kb/infrastructure/collection_resolver.go`，从 `milvus/collection_resolver.go` 迁入维度探测。
4. 创建 `contexts/kb/infrastructure/oss_storage.go`，从 `storage/` 迁入 OSS 文件存储适配。
5. 创建 `contexts/kb/infrastructure/access_policy_impl.go`，实现租户隔离策略。

**验证**：
- `go build ./internal/contexts/kb/infrastructure/...` 通过

### 步骤 4：适配器层 — Handler 拆分与变薄

**目标**：拆分 handler.go 上帝文件，Handler 变为纯 HTTP 适配。

**操作**：

1. 创建 `api/handler/kb/handler_kb.go`，只包含 KB CRUD 的 HTTP 适配：
   - 调用 `application.KBService`
   - 只做请求解析和响应转换
2. 创建 `api/handler/kb/handler_document.go`，只包含文档管理的 HTTP 适配。
3. 创建 `api/handler/kb/handler_job.go`，只包含 Job 管理的 HTTP 适配。
4. 将检索编排相关函数移到 Retrieval 上下文的 handler（已在 Retrieval 迁移中处理）。
5. 将日志可观测性函数移到 `platform/observability` 的 handler。
6. 将发布管理函数移到 Governance 上下文的 handler。
7. 将仪表盘聚合函数移到独立的 `api/handler/dashboard/`。
8. 将工具函数（`mustKnowledgeBaseExist`、`getCurrentTenantID`、`getPagination` 等）移到 `platform/shared/` 或 `adapters/http/shared/`。
9. 最终删除或清空原始 `handler.go`。

**验证**：
- HTTP 路由不变
- HTTP 请求参数不变
- HTTP 响应结构不变
- 前端知识库页面功能正常

### 步骤 5：路由整理与清理

**目标**：整理路由注册，消除"垃圾箱包"。

**操作**：

1. 修改 `api/ragrouter/register.go`，按上下文拆分路由注册：
   - `registerKBGroup` 只注册 KB/Document/Job 路由
   - 评估路由指向 Evaluation handler
   - 治理路由指向 Governance handler
   - 成本/审计/告警路由指向各自 handler
2. 废弃 `internal/ragplatform/` 空壳目录（内容已合并到 `contexts/kb/`）。
3. 更新 `ragqueue/consumer.go`，只保留消息收发，编排调用 `application.IngestPipeline`。
4. 更新所有测试 import 路径。

**验证**：
```powershell
cd backend
go test ./internal/contexts/kb/...
go test ./api/handler/kb/...
go test ./internal/ragqueue/...
go build ./...
```

---

## 4. 文件迁移映射

### 4.1 目标文件结构

```text
backend/internal/contexts/kb/
├── domain/
│   ├── doc.go
│   ├── entities.go                 (KnowledgeBase/Document/IngestJob/IndexRegistry)
│   ├── collection_binding.go       (集合绑定规则 + 命名策略接口)
│   ├── access_policy.go            (租户隔离规则)
│   └── repository.go               (仓储接口)
├── application/
│   ├── doc.go
│   ├── kb_service.go               (KB CRUD 编排)
│   ├── document_service.go         (文档管理编排)
│   ├── job_service.go              (Job 管理编排)
│   └── ingest_pipeline.go          (摄入管道编排)
├── infrastructure/
│   ├── doc.go
│   ├── persistence/
│   │   ├── models.go               (GORM 模型)
│   │   ├── mapper.go               (GORM ↔ domain 映射)
│   │   ├── kb_repo.go
│   │   ├── document_repo.go
│   │   ├── job_repo.go
│   │   └── index_registry_repo.go
│   ├── collection_policy.go        (集合命名实现)
│   ├── collection_resolver.go      (维度探测实现)
│   ├── oss_storage.go              (OSS 文件存储适配)
│   └── access_policy_impl.go       (租户隔离实现)
└── interfaces/
    ├── doc.go
    └── dto.go                      (KB/Document/Job DTO)
```

### 4.2 handler.go 拆分映射

| 原 handler.go 函数 | 目标位置 |
|---|---|
| `CreateKnowledgeBase` / `ListKnowledgeBases` | `api/handler/kb/handler_kb.go` → `application.KBService` |
| `UploadDocument` / `ListDocuments` / `DeleteDocument` | `api/handler/kb/handler_document.go` → `application.DocumentService` |
| `ListJobs` / `GetJob` / `RetryJob` / `CancelJob` | `api/handler/kb/handler_job.go` → `application.JobService` |
| `Retrieve` | → Retrieval 上下文 `application.RetrieveService` |
| `GetRetrieveAuditLog` / `GetRetrieveDebugView` 等 | → `platform/observability` handler |
| `GetReleaseStatus` / `RollbackRelease` 等 | → Governance 上下文 handler |
| `PauseIngest` / `ResumeIngest` / `GetIngestStatus` | `api/handler/kb/handler_ingest.go` → `application.JobService` |
| `GetDashboardStats` | → `api/handler/dashboard/` |
| `mustKnowledgeBaseExist` / `getCurrentTenantID` 等 | → `adapters/http/shared/` |

---

## 5. 风险与应对

### 5.1 handler.go 拆分风险

**风险**：4000+ 行文件拆分可能遗漏依赖或改变行为。

**应对**：
- 按功能模块逐个提取，每提取一个模块就验证编译和测试。
- 先提取 KB/Document/Job（本上下文），再处理其他上下文的函数。
- 工具函数最后迁移，避免大量 import 变更。

### 5.2 Active Record → DI 仓储

**风险**：全局 Dao 变量改为 DI 仓储可能影响大量调用点。

**应对**：
- 仓储实现内部复用现有 Dao 逻辑，只是改变调用方式。
- 分批迁移：先 KB/Document/Job，后 IndexRegistry。
- 保留旧 Dao 作为临时 wrapper，逐步替换。

### 5.3 KBRetrieveLog 上帝结构体

**风险**：80+ 字段的结构体被多个上下文使用，拆分可能破坏兼容。

**应对**：
- 本次迁移不拆分 KBRetrieveLog 结构体（保持数据库不变）。
- 在 domain 层定义按上下文裁剪的视图接口。
- 后续可考虑通过 CQRS 拆分读写模型。

### 5.4 摄入管道跨上下文

**风险**：摄入管道同时调用 KB（Job 管理）和 Document（解析/切分/存储）。

**应对**：
- `application.IngestPipeline` 在 KB 上下文，负责 Job 状态管理。
- 调用 Document 上下文的 `application.IngestService` 执行解析和存储。
- 两个上下文通过 application 层接口协作，不跨层调用。

---

## 6. 实施顺序

```text
步骤 1: domain 领域模型与接口
    ↓ 验证: go build
步骤 2: application KB 管理服务
    ↓ 验证: go build + application 单测
步骤 3: infrastructure GORM 仓储与 Milvus 适配
    ↓ 验证: go build + integration 测试
步骤 4: Handler 拆分与变薄
    ↓ 验证: API 兼容性 + 前端功能
步骤 5: 路由整理与清理
    ↓ 验证: 全量测试 + 知识库回归
```

---

## 7. 禁止事项

1. 不在 domain 层引入 GORM、Hertz、Milvus、Redis。
2. 不删除已有测试。
3. 不修改 HTTP API 契约。
4. 不修改数据库表结构。
5. 不一次性拆完 handler.go（按模块逐个提取）。
6. 不拆分 KBRetrieveLog 结构体（保持数据库兼容）。
7. 不删除 `ragplatform/` 目录直到所有引用迁移完成。
