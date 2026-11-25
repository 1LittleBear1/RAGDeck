# RAGDeck 2026 技术方向、GraphRAG 方案与现状缺陷审计

> 文档类型：技术调研 + 架构决策基线 + 分阶段实施路线图  
> 调研日期：2026-07-11  
> 代码基线：`b249d42`  
> 项目：由 `rag-retrievalOps` 重构而来的 DDD 版 `RAGDeck`  
> 适用对象：项目负责人、架构评审、后端/检索工程、QA、SRE、开源维护者

---

## 1. 文档定位

本文档解决四个问题：

1. 当前项目真实具备哪些能力，哪些旧结论已经过时。
2. 当前代码还存在哪些缺陷，尤其是语义缓存为什么存在设计问题。
3. 2025-2026 年值得跟进的 RAG 与知识图谱方向有哪些，RAGDeck 应增加哪些图谱。
4. 如何在现有 Go + Hertz + Eino + MySQL + Redis + Milvus + DDD 架构下分阶段落地，并通过 Gate 控制质量、延迟、成本和风险。

本文档与已有文档的关系：

1. `docs/rag-platform-master-roadmap.md` 仍是历史 Phase 0-4 的平台总路线。
2. `docs/rag-market-research.md` 是 2026-06-21 的市场调研，但其中“Cross-Encoder 尚未成为线上主能力”等判断已被当前代码更新覆盖。
3. `gaoerDocs/dev-ddd-refactor/13-DDD重构任务汇总报告.md` 是 DDD 重构验收记录；本文进一步审计“骨架存在”与“业务是否真正迁入四层”的差距。
4. 本文新增的 `F0-F4` 表示 **DDD 重构后的未来演进阶段**，不与历史 Phase 0-4 混用。

### 1.1 调研方法

结论分为三类：

1. **已证实缺陷**：可由当前代码、配置、测试或调用关系直接证明。
2. **高风险设计**：当前未必已经在线造成事故，但结构上缺少必要保护。
3. **未来能力建议**：来自最新一手资料，并结合项目现状形成的选型判断。

外部资料优先采用官方文档、官方仓库、论文主页；版本和活跃度以 2026-07-11 可见信息为准。外部项目自己的性能数字只视为候选证据，不能替代 RAGDeck 自己的评测。

### 1.2 本文不做的事情

1. 不直接修改数据库表结构或 `migrations/`。
2. 不直接引入 Neo4j、FalkorDB、GraphRAG 等新依赖。
3. 不把某个外部 GraphRAG 框架直接定为生产主链路。
4. 不把开源项目 README 中的自报指标当作 RAGDeck 上线依据。
5. 不在缺少真实评测集时承诺固定收益百分比。

---

## 2. 结论先看

### 2.1 一句话判断

RAGDeck 已有较强的文档处理、混合检索、Cross-Encoder 重排、评测和治理基础，但当前最需要的不是继续堆功能，而是先补齐 **权限闭环、缓存正确性、API 契约、DDD 真正落地和持续集成**；完成这些基础后，再以“证据图 -> 领域知识图 -> 社区层级图 -> 时序图”的顺序建设 GraphRAG。

### 2.2 优先级结论

| 优先级 | 方向 | 结论 |
| --- | --- | --- |
| P0 | 检索权限与默认安全配置 | 先修，属于上线阻断项 |
| P0 | 语义缓存主动失效与正确性 Gate | 先降级到影子/精确缓存，再重做 |
| P1 | 语义缓存从 handler 迁入 Retrieval application | DDD 收口的首个样板任务 |
| P1 | API 契约、CI、错误处理、测试稳定性 | 建立持续演进基线 |
| P1 | Milvus 2.4 -> 2.6 受控升级评估 | 为原生 BM25、混合检索和新索引能力做准备 |
| P2 | 证据/溯源图 + 领域实体关系图试点 | GraphRAG 的第一批正式能力 |
| P2 | Lazy/Local GraphRAG + 向量融合 | 先验证多跳与全局问题收益 |
| P3 | 社区层级图、时序图、HippoRAG/PPR 实验 | 在图质量和评测基线稳定后推进 |
| P3 | 多模态布局图、页面级 Multi-Vector | 面向复杂 PDF、表格、扫描件 |
| P4 | Agent 记忆图、图谱治理和规模化 | 与企业知识图隔离，单独治理 |

### 2.3 关于“应该加哪些图谱”的直接答案

RAGDeck 不应只加一张笼统的“知识图谱”，而应按用途拆成六类：

1. **证据/溯源图（P0，必须）**  
   `KnowledgeBase -> Document -> Chunk -> Claim -> Entity/Relation`，保证任何图结论都能回到原文证据。
2. **领域实体关系图（P1，必须）**  
   表达组织、产品、制度、流程、系统、人物、事件之间的领域关系，是多跳检索基础。
3. **社区层级图（P1-P2）**  
   对实体图做社区发现和分层摘要，用于“全局主题、主要矛盾、整体影响”类问题。
4. **时序事件图（P2）**  
   为事实增加 `valid_from/valid_to/asserted_at`，解决制度版本、人员变化、产品演进和冲突事实。
5. **多模态布局图（P3）**  
   表达页面、段落、表格、图片、公式及其引用关系，用于复杂 PDF 和页面级检索。
6. **Agent 记忆图（P3-P4，可选）**  
   表达用户交互、任务、偏好和历史事实；必须与企业知识图分库存储，并有独立隐私、TTL 和删除策略。

不建议把 Agent 记忆直接写入企业知识图，也不建议先做没有证据边的“实体关系漂亮图”。

---

## 3. 当前能力基线（以代码为准）

### 3.1 已具备且可继续复用的能力

| 能力层 | 当前事实 | 判断 |
| --- | --- | --- |
| 文档解析 | Docling HTTP provider、OCR、sidecar、标准化文档 | 图谱抽取有可靠输入基础 |
| 文档切分 | Markdown/结构/表格/OCR 感知切分、Parent-Child 元数据 | 高于基础 RAG |
| 向量检索 | Milvus、Dense 检索、过滤、Collection 绑定 | 保留为主要局部召回引擎 |
| 稀疏检索 | 自建 sparse/BM25、Dense + Sparse 混合检索 | 可用，但应评估向 Milvus 原生 BM25 收敛 |
| 融合 | RRF/MinMax、dedupe、动态 TopK | 可作为图召回融合底座 |
| 重排 | Cross-Encoder gRPC 服务，失败降级 Jaccard | 旧调研“未形成主能力”已过时 |
| 证据安全 | Evidence Gate、Citation Consistency、拒答结构 | 可扩展到图路径和图证据 |
| 评测治理 | dataset/run/report、baseline/candidate、Gate、灰度、回滚 | GraphRAG 最有价值的现成底座 |
| 多租户 | JWT、API Key、tenant/KB permission 基础模型 | 有模型基础，但检索执行仍有缺口 |
| DDD | Document/Evaluation/Retrieval/KB/Governance 五上下文四层骨架 | 已建立骨架，尚未完全迁移业务 |

### 3.2 当前运行基线

1. `go test -short ./...`：通过。
2. `go test ./...`：失败，`cmd/rag-mcp-server` 的 `TestStdioServerProcessListsAndCallsRetrieveKnowledge` 在连接阶段超时。
3. 前端 `npm test`：未能启动，因为工作区未安装 `vitest`/前端依赖；这不是用例失败，但说明当前仓库不能在全新环境中直接完成前端验证。
4. 仓库未发现 Codeup/GitHub 等 CI pipeline 文件。

因此，当前可用基线应写成：

`后端 short 模式全量通过；完整集成测试存在稳定性失败；前端与 CI 尚无可复现闭环。`

---

## 4. 当前缺陷与风险审计

### 4.1 总表

| ID | 级别 | 状态 | 问题 | 主要后果 |
| --- | --- | --- | --- | --- |
| SEC-01 | P0 | 已证实 | legacy KB Retrieve 只按全局 active KB 过滤，没有在核心 handler 内按 actor/tenant 再授权 | 认证用户可能跨租户读取 KB |
| SEC-02 | P0 | 已证实 | API Key 的 `Permissions` 被解析但 Retrieve 不校验 `retrieve` 权限 | Key 权限配置形同虚设 |
| SEC-03 | P0 | 已证实 | 跟踪的 `config.yaml` 默认开启 dev admin bypass、bootstrap，并使用可预测凭据 | 配置误带到可访问环境时产生接管风险 |
| CACHE-01 | P0 | 已证实 | 知识库缓存失效函数没有生产调用点 | 删除、重建或更新后可能继续返回旧结果 |
| CACHE-02 | P0 | 已证实 | scope 缺少内容版本、Collection/索引版本、embedding/rerank 版本、filter/ACL 指纹 | 跨版本、跨过滤条件污染 |
| CACHE-03 | P1 | 已证实 | 候选是最近 N 条，不是语义近邻 | 命中率随 scope 数据量和写入顺序失真 |
| CACHE-04 | P1 | 已证实 | Redis 多步写删非原子，Touch 只续 entry TTL | 孤儿 entry、过期索引、不可达热点条目 |
| CACHE-05 | P1 | 已证实 | false-hit Gate 不验证语义/答案等价性 | Gate 可能“通过但实际错命中” |
| CACHE-06 | P1 | 已证实 | Gate 忽略日志查询错误，`rollbackReady` 硬编码为 true | 观测失败也可能显示 Passed |
| CACHE-07 | P1 | 已证实 | handler 中实际缓存逻辑与 DDD `CacheDecorator` 双轨并存 | 架构漂移、重复维护、迁移难 |
| API-01 | P0/P1 | 已证实 | `/v1/retrieve` 声明 `strategy_profile`、`metadata_filter`，核心 `retrieveRequest` 不接收也不执行 | 对外契约静默失效，缓存键也无法覆盖这些输入 |
| ARCH-01 | P1 | 已证实 | `kb/handler.go` 约 3955 行并直接事务、DAO、Redis | 与“Handler 不碰 DB”及 DDD 验收口径不一致 |
| ARCH-02 | P1 | 已证实 | 多个 handler 直接查询日志、成本、审计、评测 DAO | 上下文边界未真正收口 |
| REL-01 | P1 | 已证实 | 完整后端测试失败，前端依赖未安装，CI 缺失 | 无法形成可重复发布 Gate |
| REL-02 | P1 | 已证实 | 生产代码多处用 `_` 忽略 error | 与项目规范冲突，失败可能静默 |
| OPS-01 | P1 | 已证实 | Docker 使用 `latest` 标签；Milvus 固定在 2.4.23 | 构建不可复现，向量基础设施明显落后当前稳定线 |
| RET-01 | P2 | 已证实 | Cross-Encoder 观测模型名固定为 `cross-encoder-v1`，忽略真实配置 | 无法按真实模型做收益归因和回滚 |
| DOC-01 | P2 | 已证实 | 旧市场调研与当前代码不一致 | 路线决策可能基于过时事实 |

### 4.2 P0 安全缺陷

#### 4.2.1 legacy KB Retrieve 缺少统一授权

证据链：

1. `backend/api/handler/kb/handler.go` 的 `Retrieve` 调用 `KBKnowledgeBaseDao.ListIDsByStatus(active)`，得到全局 active KB。
2. `resolveRetrieveKBIDs` 只判断请求 ID 是否在全局 active 集合中。
3. 核心 handler 没有调用 `isKnowledgeBaseAccessibleToActor`、tenant repository 或 `KBPermissionService`。
4. `/v1/retrieve` 外层 handler 会预先授权，但 `/api/kb/retrieve` 与 `/api/admin/kb/retrieve` 直接进入核心 handler，安全语义不一致。

处置建议：

1. 权限校验下沉为 Retrieval application 的强制前置端口，不能依赖某个 HTTP wrapper 记得调用。
2. 输入改为 `AuthorizedRetrieveScope`，只有授权服务能构造。
3. 所有入口（v1、legacy、MCP、SDK）复用同一授权用例。
4. 增加跨租户、同租户无权限、API Key 权限不足、缓存命中后权限变化四类测试。

#### 4.2.2 API Key 权限未参与 Retrieve 决策

`auth.Identity.Permissions` 在 API Key 解析时被赋值，但当前检索授权只检查 tenant-KB permission，没有检查 Key 自身是否含 `retrieve`。应建立双重约束：

`identity capability ∩ tenant resource permission ∩ request scope`

任何一项不满足都不得进入缓存查找或检索。

#### 4.2.3 不安全默认配置

`backend/config.yaml` 当前默认：

1. `environment: dev`
2. `dev_admin_bypass_enabled: true`
3. `bootstrap_enabled: true`
4. 可预测的 JWT/管理员示例值
5. `enable_semantic_cache: true`

建议：

1. 跟踪配置只保留 fail-closed 默认值。
2. bypass 只能由显式环境变量开启，并在非 loopback 监听或非 dev 环境直接拒绝启动。
3. bootstrap 密码必须首次启动随机生成或强制由 `.env` 提供。
4. 启动日志只能输出“已配置/未配置”，不得输出密钥值。

---

## 5. 语义缓存专项审计

### 5.1 当前真实链路

```mermaid
flowchart LR
    A["HTTP handler: kb.Retrieve"] --> B["trySemanticCacheHit"]
    B --> C["生成 query embedding"]
    C --> D["Redis ZSET 取最近 N 个 entry"]
    D --> E["应用层逐条余弦比较"]
    E -->|命中| F["直接返回历史 retrieveResponse"]
    E -->|未命中| G["RetrieveExecutor.ExecuteSearch"]
    G --> H["异步 backfillSemanticCache"]
    H --> I["Redis entry + scope ZSET + KB index"]
```

当前 DDD 中虽有 `CachePort` 和 `CacheDecorator`，但主链路仍由 handler 中的 L2/L3 文件实现；装饰器注释也明确写着“仅作为设计存在”。

### 5.2 为什么当前候选算法有根本缺陷

`Store.GetCandidates` 的行为是：

1. 按 scope 找 ZSET。
2. 按 `created_at` 倒序取 `max_candidates`。
3. 拉取这些 entry 的完整 embedding 和 payload。
4. 在 Go 内存中算余弦相似度。

这不是语义近邻检索，而是“最近窗口内暴力比较”。当一个 scope 有 200 条，`max_candidates=20` 时，前 180 条即使与当前问题完全等价也没有机会参与匹配。其结果是：

1. 热点写入顺序决定命中率。
2. 调大候选数会线性增加 Redis 网络、JSON 解码和余弦计算。
3. 多实例无法形成稳定的 ANN 索引。
4. hit rate 变化无法解释为真实 query 分布变化还是窗口偏差。

### 5.3 一致性和 TTL 缺陷

#### 5.3.1 写入非原子

一次 `Put` 至少包含：

1. `SET entry`
2. `ZADD scope`
3. `EXPIRE scope`
4. 对每个 KB 执行 `SADD index` 与 `EXPIRE index`
5. 可能执行超量裁剪与 `DEL`

中间任一步失败都会留下半完成状态。应使用 Lua 或事务脚本，将 entry、索引、TTL 和裁剪作为一个原子操作，或改为有明确补偿/清扫器的两阶段协议。

#### 5.3.2 Touch 造成 TTL 漂移

命中时 `Touch` 只重写 entry 并延长 entry TTL，不延长 scope ZSET 和 KB 反向索引 TTL。结果可能是：

1. 热点 entry 仍存在，但 scope 索引已过期，entry 永远不可达。
2. KB 变更时反向索引已过期，主动失效找不到该 entry。
3. Redis 内存存在无法统计和清理的孤儿数据。

#### 5.3.3 过期 member 不清理

entry key 到期后，ZSET member 仍可能存在。`GetCandidates` 遇到 `redis.Nil` 只跳过，不从 ZSET 删除，也不会向后补取更多候选。最近窗口被过期 member 占满时，会出现“缓存明明有有效条目却一直 miss”。

### 5.4 主动失效没有闭环

`scheduleSemanticCacheInvalidation` 和 `DeleteByKnowledgeBase` 有实现与单测，但生产代码中没有调用 `scheduleSemanticCacheInvalidation`。因此文档中的“知识库变化后主动失效”目前不是事实。

必须覆盖的失效事件包括：

1. 文档上传成功并切换到新索引。
2. 文档删除、KB 删除或禁用。
3. Collection active/candidate 切换与回滚。
4. embedding 模型、切分版本、reranker、rewrite、fusion 策略变更。
5. KB 权限、租户权限、API Key 能力变化。
6. metadata filter 语义变化。

推荐使用“版本指纹使旧数据自然不可命中 + 事件驱动异步物理清理”的双保险，而不是只依赖主动删除。

### 5.5 当前 false-hit 与 Gate 不可信

当前 `falseHitCount` 只在以下情况累加：

1. 命中后 `routes != semantic_cache`
2. 命中成功但 `final_count == 0`

它没有验证：

1. 新 query 与缓存 query 是否同意图。
2. 在当前知识版本上重新检索是否仍得到等价证据。
3. 返回 chunk、引用和排序是否仍满足当前策略。
4. 用户反馈或后续追问是否表明错命中。

此外，日志/成本查询 error 被 `_` 忽略，`rollbackReady` 固定为 true，`passed` 也没有要求最小样本量。因此 Gate 更像展示页，不是发布门禁。

### 5.6 语义缓存 V2 目标

#### 5.6.1 分层设计

| 层 | 名称 | 行为 | 风险 |
| --- | --- | --- | --- |
| C0 | Exact Cache | 标准化 query + 完整 scope 指纹精确命中 | 最低，可优先全量 |
| C1 | Semantic Candidate Index | 用真正 ANN 找 topN 相似历史 query | 只生成候选，不直接返回 |
| C2 | Equivalence Guard | 规则/轻模型判断意图、实体、时间、否定、数量约束是否等价 | 决定能否复用 |
| C3 | Retrieval Result Cache | 缓存证据集合、分数和引用，不缓存最终答案 | 默认语义复用层 |
| C4 | Answer Cache | 仅静态 FAQ、无权限变化、无实时性要求的白名单场景 | 默认关闭 |

#### 5.6.2 完整 scope 指纹

至少包含：

```text
tenant_id
subject_permission_version / acl_digest
sorted_kb_ids
kb_content_version[]
collection_version
index_schema_version
chunking_version
embedding_model + embedding_dimension
retriever_version
fusion_strategy
reranker_model + reranker_version
rewrite_strategy
query_type
metadata_filter_digest
locale
top_k
result_contract_version
```

只要其中一项改变，旧 entry 就不能命中。

#### 5.6.3 决策流程

```mermaid
flowchart TD
    A["AuthorizedRetrieveScope"] --> B{"C0 精确命中?"}
    B -->|是| C["校验 generation/ACL/TTL"]
    C -->|通过| D["返回缓存证据"]
    B -->|否| E["C1 ANN 取语义候选"]
    E --> F["C2 等价性保护: 实体/时间/否定/数字/过滤"]
    F -->|低风险通过| G["抽样回放或直接返回 C3"]
    F -->|高风险/不确定| H["走正常检索"]
    H --> I["安全结果异步回填"]
    G --> J["记录 served_hit 与质量反馈"]
```

#### 5.6.4 后端选择

1. 当前 `redis:7-alpine` 没有 Redis Search 向量索引，不能把“升级算法”伪装成在现有 Redis 上继续扫列表。
2. V2 候选索引有两个可行试点：
   - 使用现有 Milvus 建独立 `semantic_cache_query` collection，Redis 只存 payload/TTL。
   - 受控引入带向量索引的 Redis Stack/托管 LangCache；后者在 2026-07-11 仍处 preview，不应直接成为默认依赖。[S8]
3. 第一版推荐 **Milvus ANN + Redis payload**，因为不新增数据库类型；但必须处理双写一致性、TTL 清扫和 Collection 生命周期。
4. 无论后端如何，`CachePort` 必须保持稳定，不能让 Retrieval domain 依赖 Milvus/Redis 类型。

#### 5.6.5 Cache V2 Gate

| 指标 | 初始 Gate |
| --- | --- |
| `cache_exact_false_hit_rate` | 0 |
| `cache_semantic_false_hit_rate` | 关键集为 0；普通集经人工/回放采样后 < 0.5% |
| `cache_stale_hit_count` | 0 |
| `cache_acl_reject_count` | 可观测；任何越权 served hit 为 0 容忍 |
| `cache_invalidation_lag_p95` | < 60 秒，最终按业务新鲜度收紧 |
| `cache_lookup_p95_ms` | 不高于正常检索 P95 的 20%，且有绝对上限 |
| `cache_orphan_entry_count` | 0 或有自动清扫并持续下降 |
| `cache_sampled_replay_agreement` | >= 99.5%，关键问法 100% |
| 最小样本 | 每个策略/租户层至少达到评审定义的最小量后才允许 Passed |

阈值是首版工程保护值，必须用真实数据校准；不得用“命中率高”替代“命中正确”。

---

## 6. DDD 重构后的真实缺口

### 6.1 骨架完成，不等于迁移完成

DDD 验收已经完成五个上下文的四层目录和一批 application service，这是重要成果。但代码事实同时表明：

1. `backend/api/handler/kb/handler.go` 仍约 3955 行。
2. handler 直接调用 `repository.GetDB().Transaction`。
3. handler 直接调用文档、任务、检索日志、成本、审计 DAO。
4. 语义缓存读写、Gate、报告仍在 handler 包。
5. public RAG handler 自行初始化 repository/service 全局变量。

因此更准确的完成度表述是：

`上下文骨架与部分主编排已完成；handler、持久化查询、缓存和治理报告仍需纵向迁移。`

### 6.2 推荐收口顺序

1. Retrieval：权限 scope + semantic cache + retrieve use case。
2. KB/Document：所有写操作发布一致的内容版本事件。
3. Evaluation：Gate 查询错误必须显式失败，禁止忽略。
4. Governance：灰度/回滚 readiness 必须来自真实演练记录。
5. Interfaces：HTTP handler 只做 bind、auth context、DTO 转换和 response。

### 6.3 新增 KnowledgeGraph 限界上下文

建议增加第六个上下文：

```text
backend/internal/contexts/knowledgegraph/
├── domain/
│   ├── entity.go
│   ├── relation.go
│   ├── claim.go
│   ├── evidence_ref.go
│   ├── graph_version.go
│   ├── ontology.go
│   └── ports.go
├── application/
│   ├── ingest_graph_service.go
│   ├── resolve_entity_service.go
│   ├── query_graph_service.go
│   ├── rebuild_graph_service.go
│   └── evaluate_graph_service.go
├── infrastructure/
│   ├── graph_store_adapter.go
│   ├── extraction_adapter.go
│   ├── embedding_anchor_adapter.go
│   ├── queue_consumer.go
│   └── persistence/
└── interfaces/
    ├── dto.go
    └── converter.go
```

依赖规则：

1. Retrieval domain 只依赖 `GraphRetrieverPort`，不依赖 Neo4j/Cypher。
2. Document/KB 不直接调用图数据库，只发布领域事件。
3. KnowledgeGraph application 消费事件并维护图版本。
4. Governance 管理图策略开关、灰度与回滚，不执行图查询。
5. Evaluation 通过只读端口读取图检索结果和指标。

---

## 7. 2025-2026 GraphRAG 与前沿 RAG 调研

### 7.1 当前主流路线不再只有“实体图 + 向量检索”

截至 2026-07，GraphRAG 已形成五类路线：

1. **层级社区型**：Microsoft GraphRAG，支持 Local、Global、DRIFT、Basic 四类查询。[S1][S2]
2. **低成本延迟建图型**：LazyGraphRAG，推迟 LLM 使用，用概念共现和迭代加深控制成本。[S3]
3. **图记忆/PPR 型**：HippoRAG 2，用知识图和 Personalized PageRank 增强多跳、sense-making 与持续学习。[S4]
4. **轻量双层检索型**：LightRAG，项目在 2026 年仍高频发布，并扩展了多模态、RAGAS、Langfuse、reranker 和多后端。[S5]
5. **时序 Context Graph 型**：Graphiti，强调增量更新、事实有效期、provenance 和 agent memory。[S6]

这意味着 RAGDeck 的目标不应是复制某个框架，而应建立可插拔能力：

`evidence graph + local traversal + global community + temporal validity + vector fusion`

### 7.2 重点项目的最新状态与借鉴

| 项目 | 2026-07 可见状态 | 借鉴点 | 不直接照搬的原因 |
| --- | --- | --- | --- |
| Microsoft GraphRAG | v3.1.0，2026-05-28 | Local/Global/DRIFT/Basic、社区层级、prompt tuning | 全量 LLM 建图和摘要成本高，版本有 breaking changes |
| LazyGraphRAG | 官方研究与产品集成说明 | 低索引成本、按 relevance budget 控制质量/成本 | 官方数字需在本项目复测；实现生态不如主 GraphRAG 完整 |
| HippoRAG 2 | ICML 2025，主仓库持续维护 | PPR、多跳关联、长期记忆、Milvus 后端实验 | Python/GPU/模型依赖重，生产工程需自建治理 |
| LightRAG | v1.5.4，2026-06-24 | 双层检索、增量删除、RAGAS/Langfuse、多模态趋势 | 代码体量和变化速度大，不宜嵌进 Go domain |
| Graphiti | v0.29.2，2026-06-08 | 时序事实、增量更新、provenance、Neo4j/FalkorDB | 定位偏 agent context graph，企业 KB 需额外权限和版本治理 |
| Neo4j GraphRAG Python | v1.18.0，2026-06-24 | 官方 retriever、vector + graph traversal、KG pipeline | KG builder 的 experimental 能力官方明确不建议直接生产依赖 |
| FalkorDB | v4.18.11，2026-06-24 | OpenCypher、低延迟、Go client、Graphiti 支持 | SSPLv1，开源分发和云服务场景需许可证评审 |
| Milvus | v2.6.19，2026-06-26 | 当前稳定线；原生 BM25/混合检索能力明显增强 | 项目仍在 2.4.23，不能无评测跨版本升级 |

### 7.3 对 RAGDeck 最关键的三个研究结论

#### 7.3.1 Basic/Vector RAG 仍必须保留

Microsoft GraphRAG 官方仍把 Basic Search 作为正式查询模式，说明图不是向量检索替代品。[S1] 对 RAGDeck 应采取路由而不是替换：

1. 事实定位、相似问法：Dense/Sparse/Hybrid。
2. 实体关系、多跳：Graph Local/PPR。
3. 全局主题、整体影响：Community Global/Lazy。
4. 复杂探索：DRIFT/Agentic，但必须有预算和最大步数。

#### 7.3.2 全量 GraphRAG 不应作为第一步

LazyGraphRAG 的官方研究报告强调：通过延迟 LLM 使用，可以显著降低索引成本，并在 local/global 问题上保持有竞争力的质量。[S3] 这些数字不能直接外推到 RAGDeck，但足以支持一个架构判断：

`第一版先做证据图 + 局部遍历 + 延迟摘要，不先给所有社区生成永久摘要。`

#### 7.3.3 时序和 provenance 是未来图谱的必需字段

Graphiti 把事实有效期、历史版本和 episode provenance 作为一等模型。[S6] 对企业知识库而言，这比“多存几个实体”更重要：制度、人员、价格、版本、系统依赖都会变化；没有时间和来源的关系无法治理。

---

## 8. 图数据库与技术选型 ADR

### 8.1 推荐决定

#### ADR-GRAPH-001：先选 Neo4j 做试点，所有访问经过端口

**决定**：

1. Neo4j Community 作为首个 Docker profile 试点。
2. Retrieval/KnowledgeGraph domain 只看到 `GraphStorePort` / `GraphRetrieverPort`。
3. FalkorDB 作为低延迟和 Graphiti 兼容的备选适配器。
4. 生产采用哪种数据库，必须在 POC 后重新评审性能、运维、许可证和 HA。

**理由**：

1. Neo4j 的 Cypher、图算法、可视化、文档和 GraphRAG 生态最完整。
2. Neo4j 官方 GraphRAG Python 包已有 vector、hybrid、graph traversal 和 KG pipeline。[S7]
3. Graphiti 当前优先支持 Neo4j/FalkorDB，并明确 Kuzu 上游不维护。[S6]

**许可证说明**：

Neo4j server 与 FalkorDB 的许可证不同，尤其 FalkorDB 为 SSPLv1。[S9] 是否随开源项目分发、是否用于托管服务，需要单独法律/合规评审；本文不构成法律意见。

#### ADR-GRAPH-002：不采用 Kuzu

Graphiti 当前文档已将 Kuzu 标为 deprecated，原因是上游项目不维护，并建议优先 Neo4j 或 FalkorDB。[S6] 因此即使 Kuzu 嵌入式体验轻量，也不应成为新项目长期依赖。

#### ADR-GRAPH-003：MySQL 不作为长期图遍历引擎

MySQL 可以存图构建任务、版本、审计、outbox 和统计，但不建议用三张关系表长期承担多跳遍历、社区发现和 PPR。旧调研中“先在 MySQL 建 entity/relation/doc_entity_map”的方案适合演示，不适合作为未来主架构。

#### ADR-GRAPH-004：Python 侧车负责算法试验，Go 负责平台契约

建议新增可选 `graph-worker`/`graph-service`：

1. Python 生态负责实体抽取、entity resolution、community/PPR、外部框架实验。
2. Go application 负责授权、任务编排、版本、策略、超时、降级、日志和对外 API。
3. 两者通过版本化 gRPC/JSON 契约通信。
4. 外部框架对象不得穿透到 Go domain。

已有 Cross-Encoder 与 Docling 侧车说明这种部署形态与当前项目并不冲突。

### 8.2 不建议的方案

1. 直接把 LightRAG/Microsoft GraphRAG 当成整个后端。
2. 让 Go handler 直接拼 Cypher。
3. 用图数据库替换 Milvus。
4. 将所有 chunk、图、缓存都塞进一个存储系统以追求“组件少”。
5. 第一版就做自动本体推演、全量社区摘要、Agent 自主写图。

---

## 9. GraphRAG 目标架构

```mermaid
flowchart TB
    subgraph Ingest["Document / KB 上下文"]
        A["NormalizedDocument + Chunk + Provenance"]
        B["DocumentIndexed / Deleted / Reindexed"]
    end

    subgraph KG["KnowledgeGraph 上下文"]
        C["Extraction + Entity Resolution"]
        D["Evidence/Domain/Temporal Graph"]
        E["Community/PPR/Graph Query"]
    end

    subgraph Retrieval["Retrieval 上下文"]
        F["Query Router"]
        G["Dense + Sparse"]
        H["Graph Local / Global / Temporal"]
        I["Fusion + Rerank + Evidence Gate"]
    end

    subgraph Stores["基础设施"]
        M[("Milvus")]
        N[("Graph DB")]
        R[("Redis")]
        Q[("MySQL")]
    end

    A --> B --> C --> D
    D --> N
    A --> M
    F --> G --> M
    F --> H --> E --> N
    G --> I
    H --> I
    I --> R
    B --> Q
```

### 9.1 查询路由

建议定义四档：

1. `fast`：精确缓存/向量混合检索，不走图。
2. `balanced`：向量 + Graph Local，统一重排。
3. `deep`：查询分解 + Local/PPR + community evidence。
4. `global`：Lazy/Community Global，只允许全局型问题进入。

路由输入至少包括：

1. query complexity
2. entity count
3. multi-hop likelihood
4. global/local classification
5. freshness requirement
6. tenant budget
7. latency SLO

任何分类器失败都降级到 `balanced` 或现有 Hybrid，不能把 Agentic 路线变成不可控主链路。

### 9.2 图召回与向量召回融合

不要直接比较 Milvus cosine 与图路径分数。统一转换为贡献信号：

1. Dense rank
2. Sparse rank
3. Graph seed similarity
4. path/PPR score
5. evidence confidence
6. freshness score
7. provenance coverage

第一版使用 RRF 融合最稳妥；有足够样本后再训练 learning-to-rank。最终候选仍经过 Cross-Encoder 和 Evidence Gate。

---

## 10. 图数据契约

### 10.1 核心节点

| 节点 | 必备字段 |
| --- | --- |
| `KnowledgeBase` | `tenant_id`, `kb_id`, `content_version` |
| `Document` | `document_id`, `checksum`, `parser_version`, `status` |
| `Chunk` | `chunk_id`, `document_id`, `chunking_version`, `text_hash`, `page/offset` |
| `Claim` | `claim_id`, `normalized_text`, `confidence`, `polarity` |
| `Entity` | `entity_id`, `canonical_name`, `type`, `ontology_version` |
| `Event` | `event_id`, `event_type`, `occurred_at` |
| `Community` | `community_id`, `level`, `summary_version` |
| `Episode` | `source_type`, `source_id`, `ingested_at`, `raw_hash` |

### 10.2 核心关系

1. `DOCUMENT_CONTAINS_CHUNK`
2. `CHUNK_SUPPORTS_CLAIM`
3. `CLAIM_MENTIONS_ENTITY`
4. `ENTITY_RELATES_TO_ENTITY`
5. `CLAIM_CONTRADICTS_CLAIM`
6. `ENTITY_BELONGS_TO_COMMUNITY`
7. `EVENT_AFFECTS_ENTITY`
8. `DERIVED_FROM_EPISODE`

每一条业务关系必须含：

```text
tenant_id
kb_id
graph_version
ontology_version
extractor_version
confidence
evidence_chunk_ids[]
asserted_at
valid_from
valid_to
status
```

### 10.3 实体消歧原则

1. 先规则、词典和唯一标识，再 embedding/LLM。
2. 不确定实体保留 `candidate` 状态，不自动合并。
3. 合并必须保留 alias、source、merge reason 和可逆操作日志。
4. tenant 间默认禁止实体合并。
5. 任何图查询结果必须返回 evidence chunk，禁止只返回裸路径。

### 10.4 增量更新和删除

1. 文档更新产生新 `content_version` 和 `graph_version`。
2. 新版本建完并通过 Gate 后原子切换 active graph version。
3. 删除文档先逻辑失效相关 evidence，再异步回收无证据实体/关系。
4. 同一事实被多个文档支持时，删除一个来源不能删除仍有其他证据的事实。
5. 所有消费者必须幂等，事件至少一次投递时不能重复建边。

---

## 11. 评测体系

### 11.1 必须先建的评测集

| 子集 | 示例类型 | 目标 |
| --- | --- | --- |
| `local_fact` | 某制度发布日期、某产品属性 | 保证图不伤害简单问题 |
| `multi_hop` | A 依赖 B，B 属于 C，A 受谁影响 | 验证路径召回 |
| `global_theme` | 全库主要风险/主题/变化 | 验证社区与 Lazy Global |
| `temporal` | 当前/过去某时间的负责人或规则 | 验证有效期 |
| `conflict` | 两文档事实冲突 | 验证来源和拒答 |
| `acl_freshness` | 权限变化、文档删除、索引切换 | 验证安全与失效 |
| `multimodal` | 表格、图片、页面关系 | 为后期布局图准备 |
| `cache_equivalence` | 否定、数字、时间、实体相近但答案不同 | 专门打击语义误命中 |

### 11.2 图构建指标

1. Entity Precision/Recall/F1
2. Relation Precision/Recall/F1
3. Entity linking accuracy
4. Evidence coverage
5. Orphan entity/relation rate
6. Contradiction detection precision
7. Temporal validity accuracy
8. Incremental update lag
9. Cost per 1,000 chunks

### 11.3 检索与答案指标

1. Recall@K、MRR、nDCG@10
2. Multi-hop Path Recall/Precision
3. Answer EM/F1
4. Citation Precision、Citation Coverage
5. Faithfulness/groundedness
6. Global comprehensiveness/diversity
7. Refusal precision/recall
8. P50/P95/P99 latency
9. token/query、cost/query
10. graph route rate 与 graph contribution rate

### 11.4 首版上线 Gate

1. `local_fact` 相比现有 Hybrid 的 nDCG@10 不下降超过 1 个百分点。
2. `multi_hop` Recall@10 至少提升 10 个百分点，或达到评审指定的业务绝对值。
3. Citation Precision 不下降，关键场景 unsupported answer 为 0。
4. 所有图结果 100% 可回到 chunk/document。
5. 跨租户、删除、权限变化、版本切换测试 100% 通过。
6. `balanced` P95 增量受预算控制；超时自动降级且成功率不下降。
7. 建图成本、查询成本和存储增长有可见面板。

---

## 12. 除 GraphRAG 外的未来技术方向

### 12.1 Milvus 与 Hybrid Search 升级

项目 Docker 仍使用 Milvus 2.4.23，而官方 2026-06 最新稳定发布为 2.6.19。[S10] 当前官方文档已将原始文本 -> analyzer -> 内置 BM25 -> sparse index -> hybrid search 作为正式能力。[S11]

建议：

1. 先做 2.4 -> 2.6 兼容性实验，不直接改生产。
2. 比较自建 sparse 与原生 BM25 的召回、中文 analyzer、索引体积和维护成本。
3. SDK、Attu、server 版本按官方兼容矩阵一起升级。
4. 保留 collection shadow build、双读对比和一键回滚。

### 12.2 Contextual / Proposition / Multi-Vector

1. 继续强化当前结构感知 chunk，不回退到纯固定长度。
2. 为 chunk 增加受控 `context_summary`，同时进入 dense 与 sparse 文本。
3. 高事实密度知识库实验 proposition index。
4. 复杂 PDF 使用页面图像/布局向量作为独立路线，不替换文本路线。
5. Multi-Vector/ColBERT 只在 retrieval-lab 中试验，先证明高价值场景收益。

### 12.3 Adaptive / Agentic Retrieval

1. 先做确定性的 query router 和预算控制。
2. 再做可回放的 plan：rewrite、decompose、retrieve、graph expand、rerank、verify。
3. 每一步必须有最大次数、超时、token budget 和 fallback。
4. Agent 不能直接写 active graph；写入必须经过提取、验证、版本和审核流程。

### 12.4 可观测性标准

OpenTelemetry 已将 GenAI spans/metrics/events/MCP 语义约定迁移到独立仓库，当前仓库仍在快速演进且尚无正式 release。[S12] 建议：

1. 内部先冻结 `rag.trace.v1`，包含 retrieve/cache/graph/rerank/evidence/cost。
2. 建一个 OTel 映射层，避免 domain 字段直接跟随外部实验规范变化。
3. trace 默认不记录原始敏感 query/文档内容，只记录 hash、长度、模型和受控采样。

---

## 13. Future Phase 0-4 实施路线

### Future Phase 0（F0）：安全与真实基线

**目标**：在继续增加智能能力前，确保检索不会越权、契约不会静默失效、基线可重复验证。

#### 必须完成

1. 把所有 Retrieve 入口统一到授权用例。
2. 校验 API Key `retrieve` 权限。
3. 修正 `strategy_profile`、`metadata_filter`：要么实现，要么从公开契约删除并版本化。
4. 默认关闭 dev bypass、bootstrap 固定密码和 semantic cache served hit。
5. 建立 Codeup CI：Go short/full 分层、前端 test/build、secret scan、依赖/镜像检查。
6. 冻结 baseline 数据集和当前指标。

#### 明确不做

1. 不加图数据库。
2. 不做完整 GraphRAG。
3. 不升级 Milvus 生产版本。

#### Gate

1. 跨租户/跨权限用例全部通过。
2. 对外 API 字段都有可执行语义和契约测试。
3. `go test -short ./...`、前端 test/build 在干净 CI 环境通过。
4. full 集成测试失败被修复或通过明确、可观测的独立 integration job 管理。
5. 默认配置 fail-closed。

#### 回滚

授权收口通过旧/新用例双跑日志验证，但不允许以回滚为由恢复越权路径；API 变更通过版本或 feature flag 回退。

### Future Phase 1（F1）：Cache V2 与 DDD 收口

**目标**：把语义缓存从“高风险 handler 短路”改造成 Retrieval application 的可验证策略。

#### 必须完成

1. CachePort 接管主链路，删除双轨实现和测试专用旧 `pkg/cache` 路径。
2. 先上线 C0 Exact Cache。
3. 引入完整 scope/version/ACL/filter 指纹。
4. 接入 Document/KB/Collection/permission 失效事件。
5. 使用原子脚本或明确补偿协议维护 Redis 索引。
6. 建 semantic candidate shadow，未通过等价 Gate 前不 served hit。
7. Gate 查询错误即 Gate 失败，rollback readiness 来自真实演练。

#### Gate

1. stale hit、ACL served hit、关键集 false hit 均为 0。
2. 缓存关闭时与 baseline 结果一致。
3. Cache application/domain 不 import Redis/Milvus/Hertz/GORM。
4. handler 不再编排缓存读写。
5. 失效延迟、孤儿条目、内存占用有面板和告警。

#### 回滚

独立开关：`cache_exact_enabled`、`cache_semantic_candidate_enabled`、`cache_semantic_serve_enabled`。任何异常先关 served hit，保留 shadow 数据排查。

### Future Phase 2（F2）：证据图与 Graph Local POC

**目标**：用一个高价值知识库证明图能提升多跳检索，同时保持证据和权限闭环。

#### 必须完成

1. 冻结 ontology v1、图契约和 graph version。
2. 增加 KnowledgeGraph 上下文骨架。
3. Neo4j Docker profile 与 GraphStorePort 适配器。
4. 建 `Document/Chunk/Claim/Entity/Relation/Evidence` 图。
5. 实体消歧、置信度、不确定状态和删除语义。
6. Graph Local/PPR shadow retrieval。
7. 构建 `multi_hop/conflict/acl_freshness` 评测集。

#### 明确不做

1. 不生成全库永久社区摘要。
2. 不让 Agent 自主写 active graph。
3. 不全量知识库建图。

#### Gate

1. 图构建质量达到第 11 节指标要求。
2. multi-hop 有明确收益，local_fact 无明显回归。
3. 所有图答案有 chunk provenance。
4. 图服务故障时现有 Hybrid 自动接管。
5. 图数据库许可证、备份、恢复、容量和安全完成评审。

#### 回滚

关闭 `enable_graph_retrieval` 即回到现有 Hybrid；图构建任务和图存储可保留，不参与请求。

### Future Phase 3（F3）：Hybrid GraphRAG、社区、时序与多模态

**目标**：从单一 Local 图检索升级为可路由的复杂问题系统。

#### 必须完成

1. `fast/balanced/deep/global` 路由。
2. Lazy/Community Global 查询。
3. 图召回 + Dense + Sparse 的 RRF/重排融合。
4. Temporal validity 与 conflict resolution。
5. 高价值 PDF 的布局图/页面级 Multi-Vector 实验。
6. query budget、最大 hop、最大社区、超时和降级。

#### Gate

1. global/multi-hop/temporal 三类评测分别通过。
2. 贡献分析能解释图路线带来的候选和答案变化。
3. P95、token、cost/query 在不同 route 下可控。
4. 任一高级路线都能独立关闭。

#### 回滚

按 route 关闭，不整体回滚；Community/Temporal/Multimodal 各有独立 flag 和策略版本。

### Future Phase 4（F4）：治理、Agent 记忆与规模化

**目标**：让图谱和高级检索成为可持续运营的平台能力。

#### 必须完成

1. ontology/version 生命周期、审批、diff 和回滚。
2. 图数据质量面板、漂移检测、孤儿/冲突治理。
3. 增量重建、备份恢复、容量规划和成本归因。
4. Agent memory 单独上下文/图空间、独立隐私和删除策略。
5. 失败样本自动回流评测集，但进入 active dataset 前需审核。
6. OTel GenAI/MCP 映射层和跨服务 trace。

#### Gate

1. 图构建、发布、回滚、删除、审计全链路可演练。
2. tenant 级成本、容量、质量和 SLO 可见。
3. Agent memory 与 enterprise KG 的数据边界通过安全评审。
4. 月度回归与版本升级流程固化。

---

## 14. 推荐执行节奏与首批任务

### 14.1 执行顺序

```text
F0 安全/基线
  -> F1 Cache V2/DDD
  -> F2 Evidence Graph/Local POC
  -> F3 Hybrid/Global/Temporal/Multimodal
  -> F4 Governance/Agent Memory
```

F0 与 F1 通过前，不建议合并 GraphRAG 主链路 PR。F2 的数据契约、评测集和 GraphStorePort 可以提前设计，但不得绕过 Gate 提前放量。

### 14.2 第一批可立即创建的任务

| 任务 | 内容 | 产物 |
| --- | --- | --- |
| SEC-001 | 统一所有 Retrieve 的授权 scope | application 用例 + 跨租户测试 |
| SEC-002 | API Key capability enforcement | `retrieve` 权限契约测试 |
| API-001 | 决定并实现/移除 metadata_filter、strategy_profile | v1 契约 ADR |
| CACHE-001 | semantic served hit 切 shadow，保留 C0 exact | 开关、日志、回归报告 |
| CACHE-002 | 建立失效事件矩阵 | 事件契约 + 失效测试 |
| CACHE-003 | CachePort 接管主链路设计 | Retrieval DDD 详细路线 |
| CI-001 | Codeup pipeline | clean checkout 可重复验证 |
| ERR-001 | 清理生产代码 `_` 忽略 error | 违规清单 + 分批修复 |
| GRAPH-000 | Graph POC ADR | DB/许可证/服务边界/成本评审 |
| GRAPH-001 | 图评测集 v0 | 50-100 条多跳/全局/时序/冲突样本 |
| MILVUS-001 | 2.6 shadow upgrade spike | 兼容性、BM25、性能与回滚报告 |

### 14.3 协作与合并规则

1. API/事件/图 schema 先冻结，代码再并行。
2. 安全修复与缓存修复不能被 GraphRAG PR 混改。
3. 新依赖必须先通过 ADR，说明许可证、镜像、资源、备份和回滚。
4. 每个 PR 必须包含测试证据和 feature flag。
5. 只允许通过 Gate 的 candidate 晋升为 default。

---

## 15. 风险清单

| 风险 | 概率 | 影响 | 控制 |
| --- | --- | --- | --- |
| 图抽取幻觉 | 高 | 高 | schema-first、置信度、evidence、人工黄金集 |
| 实体误合并 | 中高 | 高 | candidate 状态、可逆 merge、tenant 隔离 |
| 全量建图成本失控 | 高 | 高 | Lazy/Local first、预算、按 KB 白名单 |
| 图查询拖慢主链路 | 中 | 高 | route timeout、并行召回、Hybrid fallback |
| 新鲜度/删除不一致 | 中高 | 高 | version fingerprint、事件、幂等、失效 Gate |
| Graph DB 锁定 | 中 | 中高 | GraphStorePort、标准契约、双适配器 POC |
| 许可证不适配开源/云 | 中 | 高 | 合规评审，不默认打包争议依赖 |
| 框架高速变化 | 高 | 中 | Python 侧车、版本锁定、契约隔离 |
| 评测被 LLM judge 偏差污染 | 中 | 中高 | 人工黄金集 + 检索指标 + 多 judge 抽样 |
| Agent 污染企业知识图 | 中 | 高 | memory graph 分离、写入审批、TTL/删除 |

---

## 16. 阶段验收模板

每个 F 阶段结束必须填写：

1. 本阶段 must-do 完成情况。
2. baseline vs candidate 离线指标。
3. latency、token、cost、存储增长快照。
4. 权限、删除、新鲜度专项结果。
5. feature flag、灰度比例与回滚演练结果。
6. 新增依赖、许可证与镜像版本。
7. 未解决风险、owner 和截止条件。
8. 是否允许进入下一阶段：是/否。

没有真实样本量、日志查询失败或回滚未演练时，一律不能写 `Passed=true`。

---

## 17. 仓库证据索引

| ID | 证据 |
| --- | --- |
| R1 | `backend/api/handler/kb/handler.go`：Retrieve、全局 active KB、缓存短路、DAO/事务调用 |
| R2 | `backend/api/handler/rag/retrieve.go`：public API 授权、API Key Permissions 解析、公开 request 字段 |
| R3 | `backend/api/handler/kb/semantic_cache_l2.go`：候选窗口、相似度与 scope |
| R4 | `backend/api/handler/kb/semantic_cache_l3.go`：异步回填与未接入的 invalidation helper |
| R5 | `backend/internal/cache/semantic/store.go`：Redis 多步协议、TTL、ZSET 候选 |
| R6 | `backend/internal/contexts/retrieval/application/cache_decorator.go`：DDD 装饰器仍为设计状态 |
| R7 | `backend/api/handler/kb/semantic_cache_l5.go`：false-hit、忽略查询 error、固定 rollbackReady |
| R8 | `backend/pkg/cache/semantic_cache.go`：测试专用旧实现与 `KEYS` 路径 |
| R9 | `backend/internal/milvus/retrieval/cross_encoder_reranker.go`：Cross-Encoder 与固定观测版本 |
| R10 | `backend/config.yaml`、`docker-compose.yml`：默认开关、镜像和 Milvus 版本 |
| R11 | `gaoerDocs/dev-ddd-refactor/13-DDD重构任务汇总报告.md`：DDD 骨架与历史验收口径 |

---

## 18. 外部一手资料

> 以下链接访问日期均为 2026-07-11。

1. **[S1] Microsoft GraphRAG 官方文档**：层级知识图、Local/Global/DRIFT/Basic 查询模式  
   <https://microsoft.github.io/graphrag/>
2. **[S2] Microsoft GraphRAG Releases**：最新可见 `v3.1.0`（2026-05-28）  
   <https://github.com/microsoft/graphrag/releases>
3. **[S3] Microsoft Research LazyGraphRAG**：低索引成本、延迟 LLM 使用、cost-quality budget  
   <https://www.microsoft.com/en-us/research/blog/lazygraphrag-setting-a-new-standard-for-quality-and-cost/>
4. **[S4] HippoRAG 2 / ICML 2025**：知识图 + Personalized PageRank、multi-hop、sense-making、continual learning  
   <https://github.com/OSU-NLP-Group/HippoRAG>  
   <https://arxiv.org/abs/2502.14802>
5. **[S5] LightRAG 官方仓库**：最新可见 `v1.5.4`（2026-06-24），含 2026 多模态/切分/角色模型更新  
   <https://github.com/HKUDS/LightRAG>
6. **[S6] Graphiti 官方仓库**：最新可见 `v0.29.2`（2026-06-08），时序 context graph、增量更新、provenance；Kuzu deprecated 说明  
   <https://github.com/getzep/graphiti>
7. **[S7] Neo4j GraphRAG Python 官方仓库**：最新可见 `1.18.0`（2026-06-24），retriever、vector、KG pipeline 及 experimental 警告  
   <https://github.com/neo4j/neo4j-graphrag-python>
8. **[S8] Redis LangCache 官方文档**：semantic cache 的 threshold/TTL/eviction/monitoring，当前为 preview  
   <https://redis.io/docs/latest/develop/ai/context-engine/langcache/>
9. **[S9] FalkorDB 官方仓库**：最新可见 `v4.18.11`（2026-06-24），OpenCypher、Go client、SSPLv1  
   <https://github.com/FalkorDB/FalkorDB>
10. **[S10] Milvus 官方仓库**：最新可见 `v2.6.19`（2026-06-26）  
    <https://github.com/milvus-io/milvus>
11. **[S11] Milvus Full Text Search 官方文档**：内置 BM25、analyzer、sparse index、hybrid search  
    <https://milvus.io/docs/full-text-search.md>
12. **[S12] OpenTelemetry GenAI Semantic Conventions**：GenAI/MCP spans、metrics、events 已迁移到独立仓库，当前无正式 release  
    <https://github.com/open-telemetry/semantic-conventions-genai>

---

## 19. 最终建议

未来一年最合理的主线不是“马上做一个 GraphRAG 页面”，而是：

1. 先把检索权限和 Cache V2 做正确。
2. 用 CachePort 收口完成一次真正的 DDD 纵向迁移。
3. 建立证据图和图评测集，再选择图数据库。
4. 以 Lazy/Local GraphRAG 做小范围 POC，证明多跳和全局问题收益。
5. 保留 Milvus Hybrid 主链路，图召回作为可解释、可降级的新 route。
6. 图质量稳定后再做社区、时序、多模态和 Agent memory。

项目的长期差异化不应只是“支持 GraphRAG”，而应是：

`权限安全 + 证据可追溯 + 图向量混合检索 + 评测驱动发布 + 可灰度可回滚的 RetrievalOps。`
