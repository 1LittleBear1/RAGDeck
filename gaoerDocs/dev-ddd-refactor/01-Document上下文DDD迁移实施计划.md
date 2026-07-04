# Document 上下文 DDD 迁移实施计划

> 版本：v1
> 日期：2026-06-30
> 状态：待评审
> 分支：dev
> 依赖：[28-DDD重构设计与分支集成方案.md](../28-DDD重构设计与分支集成方案.md)
> 迁移顺序：第 2 步（Evaluation 之后）

---

## 1. 迁移目标

将 Document（文档处理）上下文从当前混合架构迁移到 DDD 分层结构。

Document 上下文涵盖：文档解析、切分策略、chunk 元数据、导入解析流程、数据清洗。

### 1.1 验收标准

1. 文档解析与切分相关测试通过。
2. 入库链路行为不变。
3. 数据清洗管道默认关闭状态不被破坏（`enable_cleaning: false`）。
4. domain 层不依赖 GORM、Hertz、Milvus SDK、Redis。
5. 每步完成后 `go build ./...` 通过。

---

## 2. 当前代码分析

### 2.1 文件清单与规模

| 模块 | 文件数 | 总行数 | 当前位置 |
|---|---|---|---|
| 文档解析核心 | 8 + 1 子包 | ~1552 | `internal/documentparser/` |
| 切分策略 | 7 | ~1438 | `internal/milvus/chunking/` |
| 递归切分器 | 5 | ~1188 | `internal/milvus/splitter/` |
| chunk 元数据 | 2 | ~261 | `internal/milvus/chunkmeta/` |
| Docling 适配器 | 2 | ~1021 | `internal/parserprovider/` |
| 消息队列与入库编排 | 3 | ~1258 | `internal/ragqueue/` |
| 数据清洗 | 11 | ~2000 | `internal/cleaner/` |
| 导入器 | 1 | 535 | `internal/milvus/importer.go` |
| 文档元数据 | 1 | 283 | `internal/milvus/document_metadata.go` |
| 初始化 | 1 | 390 | `internal/milvus/init.go`（切分策略装配部分） |
| **合计** | **~42** | **~8927** | |

### 2.2 核心发现

1. **领域逻辑高度纯净**：切分策略、元数据规则、清洗规则、规范化规则都是纯函数式逻辑，不依赖外部 SDK。
2. **两套切分系统并存且重复**：`chunking/`（Strategy 模式）和 `splitter/`（eino recursive），父子块元数据计算逻辑高度重复。
3. **cleaner 是死代码**：~2000 行清洗代码未接入入库流程，仅在测试中调用。
4. **ragqueue/consumer.go 是 God Object**：798 行，同时承担应用编排、领域逻辑和基础设施调用，直接依赖 8 个内部包。
5. **document_metadata.go 反向依赖 Retrieval**：import `milvus/retrieval` 获取 `DocumentLanguage`/`DocumentCategory`。
6. **documentparser 与 parserprovider 接口重叠**：两套 Provider 接口和 HTTP 适配器实现高度相似。

### 2.3 主要边界问题

| 问题 | 说明 |
|---|---|
| 领域逻辑被困在 milvus/ 包下 | chunking/splitter/chunkmeta 全部位于 `internal/milvus/`，但包含纯领域逻辑 |
| ragqueue/consumer.go 混合三种角色 | 应用编排 + 领域逻辑（重试策略）+ 基础设施调用（文件/Milvus/GORM） |
| sidecar 文件 I/O 混在 domain 包 | `documentparser/sidecar.go` 执行 `os.WriteFile`，与 types.go 同包 |
| 全局单例 | `milvus.GetMilvusManager()`、`config.Global`、`ragqueue.GetMessageQueue()` 无法注入 mock |
| parserprovider 与 documentparser 重复 | 两套 Provider 接口 + HTTP 适配器 |

---

## 3. 迁移步骤

### 步骤 1：domain 层 — 核心领域类型与解析规则

**目标**：将纯领域类型和逻辑迁入 `contexts/document/domain/`。

**操作**：

1. 创建 `contexts/document/domain/types.go`，从 `documentparser/types.go` 迁入：
   - `NormalizedDocument`、`NormalizedBlock`、`NormalizedTable`、`ParseQuality`
   - `ExtractorInfo`、`CanonicalizationInfo`、`ProviderError`
   - `Validate()`、`NormalizeFileType()`、`IsLocalType()`、`IsProviderType()`
2. 创建 `contexts/document/domain/local_parser.go`，从 `documentparser/local.go` 迁入：
   - `NormalizeLocal()`、`NormalizeMarkdownPipeTables()`
3. 创建 `contexts/document/domain/canonical.go`，从 `documentparser/canonical/normalizer.go` 迁入：
   - `Normalize()` 规范化规则链
4. 创建 `contexts/document/domain/html_leadin.go`，从 `documentparser/html_leadin.go` 迁入：
   - `RestoreHTMLLeadInBeforeFirstHeading()`
5. 创建 `contexts/document/domain/provenance.go`，从 `documentparser/provenance.go` 迁入：
   - `AnnotateChunksWithProvenance()`（需通过接口隔离 eino schema 依赖）
6. 创建 `contexts/document/domain/provider.go`，定义 Provider 接口：
   ```go
   type Provider interface {
       Parse(ctx context.Context, req ProviderRequest) (*NormalizedDocument, error)
   }
   ```

**验证**：
- `go build ./internal/contexts/document/domain/...` 通过
- domain 包不 import GORM/Hertz/Milvus/Redis

### 步骤 2：domain 层 — 切分策略与元数据规则

**目标**：将切分策略和 chunk 元数据规则迁入 domain。

**操作**：

1. 创建 `contexts/document/domain/chunking/`，从 `milvus/chunking/` 迁入全部 7 个文件：
   - `strategy.go`（Strategy 接口 + Request）
   - `router.go`（StrategyRouter + Matcher 函数）
   - `helpers.go`（chunk 元数据计算工具）
   - `markdown_strategy.go`（Markdown 标题结构切分）
   - `structure_strategy.go`（NormalizedBlock 窗口切分）
   - `table_strategy.go`（表格独立 chunk）
   - `ocr_strategy.go`（OCR 置信度标注）
2. 创建 `contexts/document/domain/chunkmeta/`，从 `milvus/chunkmeta/` 迁入全部 2 个文件：
   - `chunkmeta.go`（元数据 key 常量 + 默认策略选择）
   - `contextual.go`（嵌入内容构建规则）
3. 从 `milvus/splitter/parent_child.go` 提取父子块规则，合并到 `chunking/helpers.go`（消除与 `finalizeChunks` 的重复）。
4. 从 `milvus/splitter/semantic.go` 提取语义切分算法，迁入 `contexts/document/domain/semantic_split.go`（Embedder 通过接口注入）。
5. 从 `milvus/document_metadata.go` 迁入 `DocumentMetadata` 结构体，解除对 `milvus/retrieval` 的依赖（`DocumentLanguage`/`DocumentCategory` 定义到 domain 或 shared kernel）。

**验证**：
- `go build ./internal/contexts/document/domain/...` 通过
- 不再 import `internal/milvus/`

### 步骤 3：domain 层 — 数据清洗规则

**目标**：将清洗规则迁入 domain。

**操作**：

1. 创建 `contexts/document/domain/cleaner/`，从 `internal/cleaner/` 迁入领域逻辑：
   - `cleaner.go`（Cleaner 接口 + CleanOptions + CleanReport）
   - `default_cleaner.go`、`markdown_cleaner.go`、`pdf_cleaner.go`
   - `dedup.go`（SimHash 指纹 + 去重检查）
   - `pii.go`（PII 脱敏规则）
   - `quality.go`（四维度文档质量评分）
   - `common.go`、`patterns.go`
2. 创建 `contexts/document/application/clean_pipeline.go`，从 `cleaner/pipeline.go` 迁入编排逻辑：
   - `Pipeline` 编排器

**验证**：
- `go build ./internal/contexts/document/domain/cleaner/...` 通过

### 步骤 4：application 层 — 入库编排

**目标**：将 ragqueue/consumer.go 的编排逻辑提取到 application 层。

**操作**：

1. 创建 `contexts/document/application/ingest_service.go`：
   ```go
   type IngestService struct {
       provider     domain.Provider
       normalizer   domain.Normalizer
       chunkRouter  domain.chunking.Strategy
       chunkMeta    domain.chunkmeta.Preparer
       indexer      domain.Indexer          // 新接口
       docRepo      domain.DocumentRepo     // 新接口
       jobRepo      domain.JobRepo          // 新接口
       cleaner      *cleaner.Pipeline       // 可选
       reportStore  domain.SidecarStore     // 新接口
   }

   func (s *IngestService) IngestDocument(ctx context.Context, payload IngestPayload) error
   ```
2. 从 `ragqueue/consumer.go` 的 `ingestKnowledgeDocument()` 提取编排逻辑。
3. 从 `ragqueue/consumer.go` 的 `extractNormalizedKnowledgeDocument()` 提取解析编排。
4. 创建 `contexts/document/application/retry_policy.go`，从 consumer.go 提取重试策略和错误分类。

**验证**：
- `go build ./internal/contexts/document/application/...` 通过
- application 层不直接依赖 GORM/Milvus SDK

### 步骤 5：infrastructure 层 — 适配器实现

**目标**：实现 domain 定义的接口。

**操作**：

1. 创建 `contexts/document/infrastructure/http_provider.go`，从 `documentparser/http_provider.go` 迁入 HTTP 解析适配器。
2. 创建 `contexts/document/infrastructure/docling_provider.go`，从 `parserprovider/docling.go` 迁入 Docling HTTP 客户端（合并 documentparser.HTTPProvider 和 parserprovider.DoclingClient 的重复逻辑）。
3. 创建 `contexts/document/infrastructure/sidecar_store.go`，从 `documentparser/sidecar.go` 迁入文件 I/O。
4. 创建 `contexts/document/infrastructure/indexer_adapter.go`，封装 Milvus IndexerService 的 Store 调用。
5. 创建 `contexts/document/infrastructure/document_repo.go`，用 GORM 实现 DocumentRepo 接口。
6. 创建 `contexts/document/infrastructure/job_repo.go`，用 GORM 实现 JobRepo 接口。
7. 创建 `contexts/document/infrastructure/parser_sidecar_server.go`，从 `parserprovider/server.go` 迁入 HTTP sidecar 服务。

**验证**：
- `go build ./internal/contexts/document/infrastructure/...` 通过

### 步骤 6：适配器层与清理

**目标**：Handler 变薄，更新路由，清理旧代码。

**操作**：

1. 修改 `api/handler/kb/handler.go` 的 `UploadDocument`，改为调用 `application.IngestService`。
2. 修改 `ragqueue/consumer.go`，改为调用 `application.IngestService.IngestDocument()`，consumer 只负责消息收发。
3. 将 cleaner 接入入库流程（在 `canonical.Normalize()` 之后插入 `cleaner.Pipeline.Run()`，受 `enable_cleaning` 配置控制）。
4. 更新 `milvus/init.go` 的切分策略装配，引用新的 domain 包。
5. 更新所有测试 import 路径。

**验证**：
```powershell
cd backend
go test ./internal/contexts/document/...
go test ./internal/ragqueue/...
go test ./api/handler/kb/...
go build ./...
```

---

## 4. 文件迁移映射

### 4.1 目标文件结构

```text
backend/internal/contexts/document/
├── domain/
│   ├── doc.go
│   ├── types.go                    (从 documentparser/types.go)
│   ├── local_parser.go             (从 documentparser/local.go)
│   ├── canonical.go                (从 documentparser/canonical/normalizer.go)
│   ├── html_leadin.go             (从 documentparser/html_leadin.go)
│   ├── provenance.go              (从 documentparser/provenance.go)
│   ├── provider.go                (Provider 接口)
│   ├── document_metadata.go       (从 milvus/document_metadata.go，解除 retrieval 依赖)
│   ├── semantic_split.go          (从 milvus/splitter/semantic.go)
│   ├── chunking/
│   │   ├── strategy.go            (从 milvus/chunking/strategy.go)
│   │   ├── router.go              (从 milvus/chunking/router.go)
│   │   ├── helpers.go             (从 milvus/chunking/helpers.go + splitter/parent_child.go 合并)
│   │   ├── markdown_strategy.go   (从 milvus/chunking/markdown_strategy.go)
│   │   ├── structure_strategy.go  (从 milvus/chunking/structure_strategy.go)
│   │   ├── table_strategy.go      (从 milvus/chunking/table_strategy.go)
│   │   └── ocr_strategy.go        (从 milvus/chunking/ocr_strategy.go)
│   ├── chunkmeta/
│   │   ├── chunkmeta.go           (从 milvus/chunkmeta/chunkmeta.go)
│   │   └── contextual.go          (从 milvus/chunkmeta/contextual.go)
│   └── cleaner/
│       ├── cleaner.go             (从 internal/cleaner/cleaner.go)
│       ├── default_cleaner.go
│       ├── markdown_cleaner.go
│       ├── pdf_cleaner.go
│       ├── dedup.go
│       ├── pii.go
│       ├── quality.go
│       ├── common.go
│       └── patterns.go
├── application/
│   ├── doc.go
│   ├── ingest_service.go          (从 ragqueue/consumer.go 编排逻辑提取)
│   ├── retry_policy.go            (从 ragqueue/consumer.go 重试逻辑提取)
│   └── clean_pipeline.go          (从 internal/cleaner/pipeline.go)
├── infrastructure/
│   ├── doc.go
│   ├── http_provider.go           (从 documentparser/http_provider.go)
│   ├── docling_provider.go        (从 parserprovider/docling.go，合并重复)
│   ├── sidecar_store.go           (从 documentparser/sidecar.go)
│   ├── indexer_adapter.go         (封装 Milvus IndexerService)
│   ├── document_repo.go           (GORM 实现)
│   ├── job_repo.go                (GORM 实现)
│   └── parser_sidecar_server.go   (从 parserprovider/server.go)
└── interfaces/
    ├── doc.go
    └── dto.go                     (上传请求/响应 DTO)
```

### 4.2 关键去重操作

| 重复项 | 合并策略 |
|---|---|
| `chunking/helpers.go` vs `splitter/parent_child.go` | 以 chunking 为主系统，合并父子块逻辑 |
| `documentparser.HTTPProvider` vs `parserprovider.DoclingClient` | 统一为一个 HTTP 适配器 |
| `documentparser.Provider` vs `parserprovider.Parser` | 统一为一个 Provider 接口 |

---

## 5. 风险与应对

### 5.1 两套切分系统统一

**风险**：`chunking/` 和 `splitter/` 被不同入口使用（`MarkdownImporter` 用 splitter，consumer 用 chunking），统一后可能改变切分行为。

**应对**：
- 第一阶段保持两套并存，只迁移位置不改逻辑。
- 第二阶段以 `chunking` 为主系统，`splitter` 的父子块和语义切分逻辑合并进去。
- 通过测试对比切分结果，确保行为一致。

### 5.2 cleaner 接入风险

**风险**：cleaner 当前是死代码，接入后可能影响入库性能或产生意外行为。

**应对**：
- 保持 `enable_cleaning: false` 默认关闭。
- 接入时在 `canonical.Normalize()` 之后、`chunking.Split()` 之前插入。
- 先通过测试验证清洗规则不破坏文档内容。

### 5.3 eino schema 依赖

**风险**：`provenance.go` 和 `chunkmeta/contextual.go` 依赖 `eino/schema.Document`，domain 层不应直接依赖第三方库。

**应对**：
- 定义 domain 自有的 `Chunk` 接口或结构体。
- 在 infrastructure 层做 `eino/schema.Document` ↔ domain Chunk 的转换。

---

## 6. 实施顺序

```text
步骤 1: domain 核心类型与解析规则
    ↓ 验证: go build + domain 单测
步骤 2: domain 切分策略与元数据规则
    ↓ 验证: go build + chunking/chunkmeta 单测
步骤 3: domain 数据清洗规则
    ↓ 验证: go build + cleaner 单测
步骤 4: application 入库编排
    ↓ 验证: go build + application 单测
步骤 5: infrastructure 适配器实现
    ↓ 验证: go build + integration 测试
步骤 6: 适配器层与清理
    ↓ 验证: 全量测试 + 入库链路回归
```

---

## 7. 禁止事项

1. 不在 domain 层引入 GORM、Hertz、Milvus、Redis。
2. 不删除已有测试。
3. 不修改 HTTP API 契约。
4. 不修改数据库表结构。
5. 不在迁移过程中改变切分行为（先迁移位置，后统一逻辑）。
6. 不强制接入 cleaner（保持默认关闭）。
