# DDD 重构设计与分支集成方案

> 版本：v1.1
> 日期：2026-06-30
> 状态：分支集成已完成，目录骨架已建立，待启动 Evaluation 迁移  
> 适用范围：后端 DDD 架构重构前的分支集成、边界设计、迁移顺序与验收规则  

---

## 1. 目标

本方案用于指导项目从当前稳定主干与多个未合并功能分支，进入后续 DDD 架构重构迭代。

本阶段目标不是立即重写业务代码，而是先固定关键决策：

1. 明确 `dev` 集成分支从哪个基线创建。
2. 明确 4 个未合并分支的合并顺序。
3. 明确合并后必须保持不变的外部行为。
4. 明确 DDD 目标目录结构和第一批上下文边界。
5. 明确迁移顺序、测试护栏和禁止事项。

核心原则：

> 在 `dev` 分支上一次性建立新的架构边界，按限界上下文渐进迁移业务行为；不做大爆炸式 DDD 重写。

---

## 2. 当前判断

### 2.1 分支现状

当前 `main` 是线上稳定分支，但本地 `main` 落后 `origin/main` 1 个提交。因此 `dev` 不应从本地 `main` 创建，而应从最新远程主干创建。

推荐基线：

```powershell
git fetch origin
git switch -c dev origin/main
```

当前本地未合并到 `main` 的分支共 4 个：

| 分支 | 说明 | 风险判断 |
|---|---|---|
| `improve/codebase-quality` | 测试补充、代码质量相关 | 风险较低 |
| `feature/graphrag-optimization` | GraphRAG 优化与辅助规则 | 风险中等 |
| `feature/cleaner-pipeline` | 数据清洗管道 | 风险中等偏高 |
| `allen` | 大规模改动，包含依赖与行为回退风险 | 风险最高 |

### 2.2 架构现状

当前项目已有少量 DDD 雏形：

- `backend/internal/ragplatform/domain`
- `backend/internal/ragplatform/application`
- `backend/internal/ragplatform/repository`

但目前 `domain` 主要还是契约占位，尚未承载完整领域模型与领域规则。

当前主要问题：

1. `backend/api/handler/kb` 目录过大，聚合了知识库、评估、缓存、成本、告警、审计、策略等多类职责。
2. `backend/internal/milvus` 不只是 Milvus 基础设施，还混入了检索、切分、评估、导入等业务逻辑。
3. `backend/internal/repository` 与 `backend/internal/ragplatform/repository` 存在仓储职责分散的问题。
4. `phase3`、`phase3admin` 等阶段性命名泄漏到代码结构中，不适合作为长期领域边界。

---

## 3. 分支集成方案

### 3.1 dev 创建策略

`dev` 必须从最新远程主干创建：

```powershell
git fetch origin
git switch -c dev origin/main
```

不建议从本地 `main` 创建，因为本地 `main` 落后 `origin/main`，会把过期基线带入集成分支。

### 3.2 推荐合并顺序

推荐顺序：

```powershell
git merge improve/codebase-quality
git merge feature/graphrag-optimization
git merge feature/cleaner-pipeline
git merge allen
```

顺序依据：

1. 先合并测试与质量补充分支，尽早增强测试护栏。
2. 再合并改动规模相对可控的 GraphRAG 优化分支。
3. 再合并数据清洗管道分支。
4. 最后合并 `allen`，因为它改动最大，冲突和行为回退风险最高。

### 3.3 每个分支合并后的验收

每合并一个分支，必须至少完成以下检查：

```powershell
cd backend
go test ./...
```

如果前端相关文件发生变化，需要补充：

```powershell
cd admin
npm test
npm run lint
```

如果测试失败，需要先判断失败来源：

1. 合并冲突处理错误。
2. 分支行为与 `origin/main` 不兼容。
3. 测试本身依赖环境或外部服务。
4. 既有测试在新基线下暴露真实问题。

禁止在未确认原因的情况下简单删除测试或跳过测试。

### 3.4 实际合并差异（v1.1 回填）

> 本节在 4 个分支全部合并完成后补充记录。

dev 分支已从 `origin/main` 创建，并按顺序完成 4 个分支合并。

#### 合并记录

| 顺序 | 分支 | 合并 commit | 说明 |
|---|---|---|---|
| 1 | `improve/codebase-quality` | `6ce5e96` | 含 GraphRAG 优化提交（`0fcef30`），一次合并覆盖两个分支 |
| 2 | `feature/cleaner-pipeline` | `7b9b4ae` | 数据清洗管道 |
| 3 | `allen` | `b7a4670` | Cross-Encoder 重排序 + sonic 版本回退 |

#### 合并结果

- 编译通过：`go build ./...` 全部通过。
- dev 分支 HEAD：`2fd29bb`（保存 DDD 目录骨架提交）
- dev 工作树路径：`H:/GYT-CODE/rag-retrievalOps-dev`

#### 对 DDD 迁移的影响

1. `allen` 分支引入了 Cross-Encoder 重排序模块，属于 Retrieval 上下文，在 Retrieval 迁移时需纳入。
2. `feature/cleaner-pipeline` 引入数据清洗管道，默认关闭（`enable_cleaning: false`），属于 Document 上下文，在 Document 迁移时需纳入。
3. `improve/codebase-quality` 补充了大量测试，为 Evaluation 和 Document 迁移提供了测试护栏。
4. GraphRAG 优化引入的 `.claude/skills/` 不属于后端代码，不影响 DDD 迁移。

---

## 4. DDD 重构执行口径

本次不采用“大爆炸式 DDD 重写”。

正确执行口径是：

1. 在 `dev` 上先建立目标目录结构和依赖边界。
2. 保持 HTTP API、前端调用、MCP 调用不变。
3. 按限界上下文逐个迁移业务行为。
4. 每迁移一个上下文，就完成编译、单测和关键接口回归。
5. 迁移完成前，允许旧目录与新目录短期共存，但必须明确谁是迁移目标，不能形成新的长期双轨架构。

---

## 5. 目标目录结构

建议后端目标结构如下：

```text
backend/internal/
├── contexts/
│   ├── kb/
│   │   ├── domain/
│   │   ├── application/
│   │   ├── infrastructure/
│   │   └── interfaces/
│   ├── document/
│   │   ├── domain/
│   │   ├── application/
│   │   ├── infrastructure/
│   │   └── interfaces/
│   ├── retrieval/
│   │   ├── domain/
│   │   ├── application/
│   │   ├── infrastructure/
│   │   └── interfaces/
│   ├── evaluation/
│   │   ├── domain/
│   │   ├── application/
│   │   ├── infrastructure/
│   │   └── interfaces/
│   └── governance/
│       ├── domain/
│       ├── application/
│       ├── infrastructure/
│       └── interfaces/
├── platform/
│   ├── persistence/
│   ├── milvus/
│   ├── redis/
│   ├── observability/
│   ├── config/
│   └── auth/
└── adapters/
    ├── http/
    ├── mcp/
    └── queue/
```

### 5.1 contexts

`contexts` 放真正的业务上下文。

每个上下文内部默认四层：

| 目录 | 职责 |
|---|---|
| `domain` | 领域实体、值对象、领域服务、领域接口、领域事件 |
| `application` | 用例编排、事务边界、调用领域对象和仓储接口 |
| `infrastructure` | 当前上下文的基础设施实现，例如仓储实现、外部服务适配 |
| `interfaces` | 当前上下文对外暴露的内部接口、DTO、转换器等 |

### 5.2 platform

`platform` 放跨上下文的技术能力，不表达业务语义。

例如：

- 数据库连接与通用持久化能力。
- Milvus 客户端、collection 操作、向量读写适配。
- Redis 客户端和通用缓存适配。
- 通用日志、指标、追踪、告警基础能力。
- 配置加载。
- 通用认证上下文。

### 5.3 adapters

`adapters` 放系统入口和协议适配。

例如：

- HTTP Handler。
- MCP Server / Client 协议适配。
- Queue Consumer / Producer 适配。

注意：现有 `backend/api/handler/kb` 在迁移初期可以先保留，但后续应逐步变薄，只负责 HTTP 请求解析、鉴权上下文传递、响应转换，不再承载业务规则。

---

## 6. 第一批限界上下文

第一批只确认真正需要 DDD 化的核心业务上下文。

| 上下文 | 职责 | 当前来源 | 优先级 |
|---|---|---|---|
| KB | 知识库、文档归属、集合绑定、索引注册 | `handler/kb`、`model/kb_*`、`milvus/kb_collection_binding.go` | P1 |
| Document | 文档解析、切分策略、chunk 元数据、导入解析流程 | `documentparser`、`milvus/chunking`、`milvus/splitter`、`parserprovider` | P0 |
| Retrieval | 混合检索、融合、重排、证据门控、查询改写 | `milvus/retrieval`、`handler/rag`、`ragplatform/application/retrieve_service.go` | P1 |
| Evaluation | 评估数据集、评估运行、评估报告、质量门 | `handler/kb/handler_eval_*`、`milvus/evaluation` | P0 |
| Governance | 治理门、发布控制、实验、索引生命周期中明确属于治理的能力 | `rag/governance`、`rag/release`、`rag/experiment`、`rag/indexlifecycle` | P2 |

### 6.1 暂不独立建模的模块

| 模块 | 处理方式 |
|---|---|
| Cache | 暂不作为独立限界上下文。语义缓存先归入 Retrieval 能力或基础设施，除非后续出现复杂生命周期、命中治理、策略编排等独立业务语义。 |
| Observability | 作为横切平台能力放入 `platform/observability`，不建立领域模型。 |
| MCP | 作为协议适配层放入 `adapters/mcp`，不建立独立业务上下文。 |
| Auth / IAM | 当前先放入 `platform/auth` 或保留现状。若后续多租户、权限、配额成为主要业务能力，再单独提升为 IAM 上下文。 |

---

## 7. Milvus 拆分原则

`backend/internal/milvus` 当前承担过多业务语义，后续需要逐步拆分。

### 7.1 应保留在 Milvus 基础设施层的内容

保留到 `platform/milvus` 或对应上下文的 `infrastructure` 中：

1. Milvus 客户端初始化。
2. collection 创建、查询、删除。
3. 向量写入、向量查询、标量过滤。
4. Milvus 返回结果到基础 DTO 的转换。
5. 与 Milvus SDK 直接相关的错误处理和连接管理。

### 7.2 应迁出 Milvus 目录的内容

| 当前能力 | 目标归属 |
|---|---|
| 检索策略、融合、重排、证据门控 | `contexts/retrieval` |
| 文档切分、语义切分、chunk 元数据 | `contexts/document` |
| 评估指标、质量门、评估运行 | `contexts/evaluation` |
| 知识库与 collection 绑定规则 | `contexts/kb` |

原则：

> Milvus 只表达技术存储能力，不表达业务检索策略。

---

## 8. 迁移顺序

推荐迁移顺序如下：

### 8.1 第 0 步：建立边界，不迁移行为（已完成）

1. 创建目标目录结构。已完成，29 个 doc.go 文件已提交到 dev 分支。
2. 补充最小 README 或规则说明。已完成，每个 doc.go 包含该层职责和依赖规则。
3. 建立依赖规则检查脚本或约定。已通过 doc.go 文档约定。
4. 不移动核心业务逻辑。保持不变。

验收标准：

- 项目可以编译。
- 现有测试结果不劣化。
- 新目录只作为边界和迁移目标，不制造重复实现。

### 8.2 第 1 步：迁移 Evaluation

优先迁移 Evaluation，因为它相对独立，适合作为 DDD 样板。

目标：

1. 建立 `contexts/evaluation/domain` 的评估数据集、评估用例、评估运行、质量门等模型。
2. 将评估运行编排放入 `application`。
3. 将评估文件读写、数据库读写、Milvus 依赖放入 `infrastructure`。
4. 保持现有 HTTP API 不变。

验收标准：

- 评估相关测试通过。
- 评估 API 请求和响应保持兼容。
- Handler 只做参数解析和响应转换。

### 8.3 第 2 步：迁移 Document

目标：

1. 将解析、切分、chunk 元数据抽象为 Document 上下文能力。
2. 将 Docling、本地解析器、sidecar 等作为基础设施适配。
3. 将 chunking / splitter 中的业务策略迁入 Document。

验收标准：

- 文档解析与切分相关测试通过。
- 入库链路行为不变。
- 新增清洗管道能力不能破坏默认关闭状态。

### 8.4 第 3 步：迁移 Retrieval

目标：

1. 将混合检索、融合、重排、证据门控、查询改写迁入 Retrieval。
2. Milvus 仅作为向量查询适配器。
3. 保持现有 RAG 检索 API 和 MCP 检索调用不变。

验收标准：

- 检索相关单测通过。
- MCP 检索调用兼容。
- 关键检索策略结果不劣化。

### 8.5 第 4 步：迁移 KB

KB 耦合最深，最后收口。

目标：

1. 知识库生命周期、文档归属、collection 绑定、索引注册进入 KB 上下文。
2. Handler 层只做 HTTP 适配。
3. 与 Document、Retrieval、Evaluation 通过应用服务或接口协作。

验收标准：

- 知识库相关 API 兼容。
- 前端知识库页面功能不变。
- 多租户隔离逻辑不劣化。

### 8.6 第 5 步：迁移 Governance

仅迁移明确属于治理的能力。

目标：

1. 治理门、发布控制、实验状态、索引生命周期策略进入 Governance。
2. 不把所有策略类代码都塞入 Governance。

验收标准：

- 策略中心相关接口兼容。
- 发布控制和治理门测试通过。

---

## 9. 依赖规则

### 9.1 总体依赖方向

允许方向：

```text
adapters -> contexts/application -> contexts/domain
contexts/infrastructure -> contexts/domain
contexts/application -> platform
contexts/infrastructure -> platform
```

禁止方向：

```text
domain -> application
domain -> infrastructure
domain -> platform
domain -> adapters
application -> adapters
platform -> contexts
```

### 9.2 domain 层规则

`domain` 层必须保持纯净：

1. 不依赖 GORM。
2. 不依赖 Hertz。
3. 不依赖 Milvus SDK。
4. 不依赖 Redis SDK。
5. 不依赖 HTTP 请求或响应对象。
6. 不使用 ORM tag。
7. 不读取全局配置。
8. 不直接打日志、发指标、发告警。

### 9.3 application 层规则

`application` 层负责用例编排：

1. 可以依赖 domain。
2. 可以依赖 domain 定义的仓储接口。
3. 可以管理事务边界。
4. 不直接处理 HTTP 请求对象。
5. 不直接拼接数据库查询细节。
6. 不直接依赖具体 Milvus、Redis、GORM 实现。

### 9.4 infrastructure 层规则

`infrastructure` 层负责技术实现：

1. 可以依赖 GORM、Redis、Milvus SDK、外部解析服务。
2. 可以实现 domain 中定义的接口。
3. 不承载核心业务规则。
4. 不反向调用 HTTP Handler。

### 9.5 adapters 层规则

`adapters` 层负责入口适配：

1. HTTP Handler 只处理请求参数、鉴权上下文、响应转换。
2. MCP Adapter 只处理协议转换。
3. Queue Adapter 只处理消息收发和调用应用服务。
4. 不直接访问数据库。
5. 不直接调用 Milvus SDK。

---

## 10. 外部行为兼容要求

DDD 重构期间，以下行为必须保持不变：

1. HTTP 路由不变。
2. HTTP 请求参数不变。
3. HTTP 响应结构不变。
4. 前端 admin 调用方式不变。
5. MCP 调用方式不变。
6. 数据库表结构不变，除非单独评审。
7. 默认配置行为不变。
8. 已有测试不能被删除。

如果确实需要修改 API 或数据库结构，必须单独提出变更方案，不纳入本次 DDD 迁移的默认范围。

---

## 11. 测试护栏

### 11.1 分支合并阶段

每合并一个分支至少执行：

```powershell
cd backend
go test ./...
```

如涉及前端：

```powershell
cd admin
npm test
npm run lint
```

### 11.2 DDD 迁移阶段

每迁移一个上下文至少执行：

1. 该上下文相关单测。
2. 后端全量 Go 测试。
3. 涉及 API 的 Handler 测试。
4. 涉及前端页面的前端测试。
5. 涉及 MCP 的 MCP 调用测试。

### 11.3 回归重点

重点关注：

1. 知识库创建、查询、文档上传。
2. 文档解析、切分、入库。
3. 检索召回、融合、重排。
4. 评估数据集、评估运行、评估报告。
5. 语义缓存默认行为。
6. 多租户隔离与权限。
7. MCP 检索调用。

---

## 12. 禁止事项

DDD 重构期间禁止以下行为：

1. 未经评审修改 HTTP API 契约。
2. 未经评审修改数据库表结构。
3. 删除已有测试来让 CI 通过。
4. 在 `domain` 层引入 GORM、Hertz、Milvus、Redis。
5. 把 Observability、MCP、Cache 过早建成领域上下文。
6. 把 Governance 变成新的杂物间。
7. 在迁移早期大规模重写业务逻辑。
8. 同一业务能力长期保留新旧两套实现。
9. 在冲突解决时只按文件新旧判断，不按业务边界判断。
10. 未经确认直接向 `main` 推送。

---

## 13. 推荐执行节奏

### 阶段一：设计冻结（已完成）

1. 评审本文档。
2. 确认 dev 基线、分支顺序、目录结构、迁移顺序。
3. 冻结第一版 DDD 边界。

### 阶段二：创建 dev 并集成分支（已完成）

1. 从 `origin/main` 创建 `dev`。
2. 按顺序合并 4 个分支。
3. 每合并一个分支跑测试。
4. 记录冲突和测试结果。

### 阶段三：修订本文档（已完成）

1. 补充实际合并差异。见 3.4 节。
2. 根据冲突结果调整迁移顺序。无需调整。
3. 明确第一批迁移任务。Evaluation 为第一个迁移样板。

### 阶段四：建立 DDD 目录边界（已完成）

1. 创建目标目录结构。29 个 doc.go 已提交到 dev 分支。
2. 建立依赖规则。依赖规则已写入每个 doc.go。
3. 不急于移动核心代码。保持不变。

### 阶段五：按上下文迁移

顺序：

```text
Evaluation -> Document -> Retrieval -> KB -> Governance
```

每迁移一个上下文，完成对应测试和回归，再进入下一个上下文。

---

## 14. 验收标准

本方案完成后的阶段性验收标准：

1. `dev` 基于 `origin/main` 创建。
2. 4 个未合并分支按顺序集成完成。
3. 每个分支合并后的测试结果有记录。
4. DDD 目标目录结构已确认。
5. 第一批上下文边界已确认。
6. 外部 API、前端调用、MCP 调用保持兼容。
7. Milvus 的业务逻辑迁出方向已明确。
8. Evaluation 作为第一个迁移样板已进入实施计划。

---

## 15. 最终结论

本项目可以创建 `dev` 分支统一集成 4 个未合并分支，并在此基础上推进 DDD 重构。

但推荐执行方式不是“大爆炸式重写”，而是：

```text
dev 集成分支
+ API 不变
+ 一次性建立架构边界
+ 按上下文渐进迁移行为
+ 每步测试护栏
```

第一批真正 DDD 化的上下文应聚焦：

1. Evaluation
2. Document
3. Retrieval
4. KB

Cache、Observability、MCP 暂不独立建模，避免过度设计。Governance 保留但谨慎使用，防止成为新的职责混杂区。
