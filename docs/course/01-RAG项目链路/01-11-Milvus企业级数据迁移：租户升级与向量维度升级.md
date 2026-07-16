# 01-11 Milvus 企业级数据迁移：小租户升级大租户与向量维度升级

> **项目代码导航（DDD 重构后）**：迁移期间的文档重建应沿 `backend/internal/contexts/document/application/ingest_service.go` → `infrastructure/indexer_adapter.go` → `backend/internal/milvus/storage/indexer.go` 理解；切读验证沿 `backend/internal/contexts/retrieval/application/retrieve_executor.go` → 检索适配器 → `backend/internal/milvus/retrieval/*`。这是迁移设计阅读图，不代表仓库已经实现完整的双写迁移控制器。

```mermaid
flowchart LR
  A["旧 Collection"] --> B["回填/双写（ proposed design ）"] --> C["新 Collection"]
  D["Document 入库适配器"] --> C
  E["RetrieveExecutor 影子读验证"] --> C
  E --> A
```

这一节讲两个企业级 RAG 平台里一定会遇到的问题：

```text
问题 1：小租户原来在共享 Collection 里，后来变成大客户，要迁到独立 Database 或独立 Collection，怎么迁？

问题 2：用户的 embedding 模型升级了，向量维度从 1024 变成 2560，旧 Collection 不能继续用，怎么迁？
```

先给结论：

```text
Milvus 迁移不要理解成简单 copy table。
企业级稳定方案通常是：

建新目标 -> 回填历史数据 -> 双写增量 -> 校验 -> 影子读 -> 灰度切流 -> 保留回滚 -> 延迟下线旧 Collection。
```

如果类比 MySQL：

```text
MySQL 在线改表：
  建影子表 -> 拷贝历史数据 -> 同步增量 -> 校验 -> rename / 切路由 -> 回滚窗口

Milvus 迁移：
  建新 Collection/Database -> 回填向量数据或重新向量化 -> 双写增量 -> 校验召回 -> 切 alias / 切租户路由 -> 回滚窗口
```

但有一个关键差异：

```text
如果只是租户从共享池迁到独立库，并且 embedding 模型和维度不变，可以搬已有向量。
如果是 embedding 模型或维度升级，不能直接搬旧 vector，必须从原始 chunk 重新生成新 vector。
```

官方资料可以参考：

| 主题 | 官方文档 |
|---|---|
| Milvus Backup/Restore | https://milvus.io/docs/milvus_backup_overview.md |
| Bulk Import | https://milvus.io/docs/import-data.md |
| Collection Alias | https://milvus.io/docs/manage-aliases.md |
| Collection 概念与 Alias | https://milvus.io/docs/manage-collections.md |
| Insert / Upsert / Delete | https://milvus.io/docs/insert-update-delete.md |

## 1. 学完这一节你应该能看懂什么

| 能力 | 你会理解 |
|---|---|
| 小租户升级大租户怎么迁 | 从共享 Collection 迁到独立 Database/Collection 的完整流程 |
| embedding 维度升级怎么迁 | 为什么不能直接复制旧 vector，必须重新向量化 |
| 企业级迁移为什么要双写 | 历史数据回填期间，新上传和删除不能丢 |
| 为什么要影子读 | 切流前先验证新索引召回质量 |
| 为什么要保留旧 Collection | 灰度后发现问题可以快速回滚 |
| MySQL 迁移经验怎么迁移到 Milvus | 影子表、增量同步、校验、切换、回滚的对应关系 |
| Milvus Backup、Bulk Import、Alias 分别适合什么场景 | 工具能力和边界 |

## 2. 先用业务场景讲清楚它为什么存在

### 2.1 场景一：小租户升级成大客户

一开始租户 A 是普通客户：

```text
Database: shared_saas_pool
  Collection: shared_docs_bge_dim1024
    tenant_id = 1001
    tenant_id = 1002
    tenant_id = 1003
```

后来租户 A 变成金融大客户，提出要求：

```text
1. 数据必须独立隔离。
2. 要有独立备份和恢复。
3. 删除时要能给删除证明。
4. 检索延迟不能被其他租户影响。
5. 后续索引参数要单独调。
```

这时继续把它放在共享 Collection 里就不合适了。

目标结构可能变成：

```text
Database: tenant_1001_dedicated
  Collection: knowledge_bge_dim1024_v1
```

迁移问题是：

```text
历史向量怎么搬过去？
迁移期间用户还在上传新文档怎么办？
老数据删除怎么办？
什么时候切到新库？
切错了怎么回滚？
```

### 2.2 场景二：embedding 模型维度升级

原来用 1024 维模型：

```text
Collection: knowledge_bge_dim1024_v1
  vector dim = 1024
```

后来升级成 2560 维模型：

```text
Collection: knowledge_doubao_dim2560_v2
  vector dim = 2560
```

这个迁移不能直接把旧 Collection 里的 `vector` 复制过去。

原因很硬：

```text
旧 vector 是 1024 个数字。
新 Collection 要求 2560 个数字。
维度不匹配，写不进去。
```

更重要的是：

```text
即使两个模型维度一样，只要模型不同，也不能简单认为旧向量可复用。
不同模型产生的是不同向量空间。
```

所以模型升级迁移的正确思路是：

```text
从原始文档 chunk 重新调用新 embedding 模型，生成新 vector，再写入新 Collection。
```

## 3. 先补齐必须懂的基础概念

### 3.1 Milvus 不是业务数据源，文档系统才是源头

企业级 RAG 平台一定要有这个原则：

```text
Milvus 是检索索引，不应该是唯一数据源。
```

真正的源头应该是：

```text
对象存储：原始文件
关系型数据库：文档记录、chunk 记录、权限、租户、知识库
消息队列：入库任务和增量事件
Milvus：向量索引和可检索字段
```

为什么？

因为迁移、重建索引、模型升级时，你经常需要重新生成向量。

如果你只依赖 Milvus：

```text
旧 Collection 里只有旧 vector 和一部分 content。
新模型需要重新 embedding，但原始清洗文本、chunk 版本、metadata 可能不完整。
```

企业级做法：

```text
文档和 chunk 是 source of truth。
Milvus Collection 是可以重建的索引副本。
```

### 3.2 同维度搬迁 vs 变维度重建

迁移先分两类：

| 类型 | 是否能复用旧 vector | 典型场景 | 推荐方式 |
|---|---|---|---|
| 同模型同维度迁移 | 可以 | 小租户从共享池迁到独立库 | 复制向量或从 chunk 重建都可以 |
| 同模型同维度但换库换集合 | 可以 | Collection 拆分、租户隔离升级 | Query 导出 + Bulk Import / Insert |
| 换模型但维度相同 | 不建议 | bge 1024 换另一个 1024 模型 | 从 chunk 重新 embedding |
| 换模型且维度不同 | 不可以 | 1024 升 2560 | 必须重新 embedding |

一句话：

```text
只要 embedding 模型变了，就优先按“重建索引”处理。
只要向量维度变了，就必须建新 Collection。
```

### 3.3 全量回填、增量同步、双写

这三个词像 MySQL 迁移里的经典套路。

全量回填：

```text
把迁移开始前已有的数据，从旧位置搬到新位置。
```

增量同步：

```text
迁移期间新上传、更新、删除的数据，也要同步到新位置。
```

双写：

```text
迁移期间一份写入同时写旧 Collection 和新 Collection。
```

企业级迁移通常不是停机迁移，而是：

```text
全量回填 + 增量双写 + 校验 + 切流
```

### 3.4 影子读

影子读就是：

```text
线上用户仍然用旧 Collection 返回结果。
系统后台同时用新 Collection 查一遍，但不返回给用户。
然后比较新旧结果质量、延迟、命中率、错误率。
```

它解决的是：

```text
新 Collection 数据量看起来对了，但召回质量到底行不行？
新模型返回结果是不是更好？
新索引参数有没有问题？
```

### 3.5 Alias 和路由表

Milvus Collection Alias 是一个可变的 Collection 名字。

例如：

```text
Alias: tenant_1001_active_docs
  -> Collection: tenant_1001_docs_v1
```

切换时改成：

```text
Alias: tenant_1001_active_docs
  -> Collection: tenant_1001_docs_v2
```

官方文档说明，Alias 可以让应用和具体物理 Collection 名解耦，适合无中断更新、A/B 测试等生产操作。

但如果你从一个 Database 迁到另一个 Database，除了 Alias，还需要应用层路由表：

```text
tenant_id -> milvus_database -> active_collection_or_alias
```

因为租户在哪个 Database，通常是你的控制平面决定的。

## 4. 总体架构：企业级迁移控制平面

一个成熟方案不要只写脚本直接搬数据，而应该有迁移控制平面。

```mermaid
flowchart TD
  A[租户路由表] --> B[读写请求路由]
  C[迁移任务表] --> D[迁移 Worker]
  E[文档与 chunk 源数据] --> D
  F[旧 Milvus Collection] --> D
  D --> G[新 Milvus Database/Collection]
  H[增量事件队列] --> D
  D --> I[校验与指标]
  I --> J[灰度切流]
  J --> A
```

核心表或配置可以这样设计：

| 名称 | 作用 |
|---|---|
| `tenant_vector_binding` | 租户当前读写指向哪个 Database / Collection / Alias |
| `collection_registry` | 记录每个 Collection 的模型、维度、索引版本、状态 |
| `migration_job` | 记录迁移任务状态、进度、错误、回滚点 |
| `migration_cursor` | 记录全量回填进度和增量水位 |
| `migration_validation` | 记录数量校验、抽样校验、召回对比 |
| `vector_write_events` | 记录上传、更新、删除等增量事件 |

迁移不是一个命令，而是一套状态机。

## 5. 方案一：小租户升级大租户怎么迁

### 5.1 迁移目标

从共享池：

```text
Database: shared_saas_pool
  Collection: shared_docs_bge_dim1024
    tenant_id = 1001
```

迁到独立库：

```text
Database: tenant_1001_dedicated
  Collection: docs_bge_dim1024_v1
```

前提：

```text
embedding 模型不变。
向量维度不变。
只是物理隔离层级升级。
```

### 5.2 推荐流程图

```mermaid
flowchart TD
  A[创建迁移任务] --> B[冻结目标 schema 和索引参数]
  B --> C[创建独立 Database 和目标 Collection]
  C --> D[全量回填 tenant_id=1001 历史数据]
  D --> E[开启双写或消费增量事件]
  E --> F[追平增量水位]
  F --> G[数量校验和抽样校验]
  G --> H[影子读对比旧新检索结果]
  H --> I{校验通过?}
  I -->|否| J[暂停切流并修复]
  I -->|是| K[灰度切租户路由]
  K --> L[监控错误率和延迟]
  L --> M[保留旧数据回滚窗口]
  M --> N[下线旧共享数据]
```

### 5.3 步骤一：创建目标 Database 和 Collection

不要直接边迁边决定 schema。

先把这些固定下来：

```text
Database: tenant_1001_dedicated
Collection: docs_bge_dim1024_v1
vector dim: 1024
metric type: COSINE
index type: HNSW / AUTOINDEX
fields: id, vector, content, tenant_id, kb_id, doc_id, chunk_id, metadata
```

关键要求：

```text
新 Collection 的 schema 必须能承载旧数据。
主键策略必须和旧数据兼容。
metadata 字段必须保留 tenant_id、kb_id、doc_id、chunk_id。
```

### 5.4 步骤二：全量回填历史数据

同维度迁移有两种方式。

方式 A：从旧 Milvus 查询 tenant 数据，再写入新 Milvus。

```text
old collection query:
  tenant_id == 1001

for each batch:
  读取 id、vector、content、metadata
  写入 target collection
```

适合：

```text
数据量中等
需要简单可控
不想搭导出文件链路
```

方式 B：从源 chunk 表或对象存储重建。

```text
读取 chunk 源数据
如果保存了旧 vector，就直接写旧 vector
如果没有保存旧 vector，就重新调用同一个 embedding 模型生成
写入 target collection
```

适合：

```text
你把源数据管理得很好
希望顺便修复旧 metadata
希望迁移逻辑更可审计
```

方式 C：导出成文件后用 Bulk Import。

Milvus 官方 Bulk Import 支持把准备好的文件导入 Collection，适合大批量数据导入。官方文档强调，导入前需要先准备数据文件并创建好目标 Collection。

适合：

```text
数据量很大
希望批量导入效率更高
可以接受离线准备 parquet/json 等文件
```

企业级更推荐：

```text
小中规模：批量 Query + Insert/Upsert。
大规模：源数据导出到对象存储 + Bulk Import。
```

### 5.5 步骤三：处理迁移期间的增量

这是迁移最容易出事故的地方。

迁移期间用户还可能：

```text
上传新文档
删除文档
重新解析文档
修改知识库权限
触发索引重建
```

成熟方案有两种。

方案 A：双写。

```mermaid
flowchart TD
  A[用户上传文档] --> B[生成 chunk 和 vector]
  B --> C[写旧 Collection]
  B --> D[写新 Collection]
  C --> E[旧线上读继续可用]
  D --> F[新目标持续追平]
```

优点：

```text
切换前新旧基本一致。
逻辑直接。
```

缺点：

```text
写入链路变复杂。
新 Collection 异常时要决定是否影响主流程。
```

方案 B：事件队列同步。

```mermaid
flowchart TD
  A[用户上传/删除/更新] --> B[旧链路正常写入]
  B --> C[写入 vector_write_events]
  C --> D[迁移 Worker 消费事件]
  D --> E[同步到新 Collection]
```

优点：

```text
不强耦合主写入链路。
失败可重试。
```

缺点：

```text
要维护事件幂等和水位。
切流前必须确认增量追平。
```

企业级更常见的是：

```text
主链路记录可靠事件。
迁移 Worker 消费事件。
关键客户切流窗口前短暂开启强双写或写入冻结。
```

### 5.6 步骤四：删除和更新不能漏

只同步新增是不够的。

必须同步：

| 事件 | 新 Collection 怎么处理 |
|---|---|
| 新增 chunk | insert / upsert |
| 删除文档 | delete by doc_id / chunk_id |
| 删除知识库 | 删除目标 Collection 或按 kb_id 删除 |
| 重建文档 | 先删旧 chunk，再写新 chunk |
| 权限变化 | 不一定改 Milvus，但要改权限服务和缓存 |

这里推荐用幂等事件：

```json
{
  "event_id": "evt_001",
  "tenant_id": 1001,
  "event_type": "delete_document",
  "doc_id": 9001,
  "version": 17,
  "created_at": "2026-06-27T10:00:00Z"
}
```

幂等的意思是：

```text
同一个事件执行一次和执行多次，最终结果一样。
```

没有幂等，迁移 Worker 重试时容易写重复、删错或状态错乱。

### 5.7 步骤五：校验

不要只看“导入成功”。

至少做五类校验：

| 校验 | 怎么做 |
|---|---|
| 数量校验 | old tenant chunk count == new chunk count |
| 主键校验 | 抽样检查 chunk_id 是否一致 |
| metadata 校验 | tenant_id、kb_id、doc_id 是否一致 |
| 删除校验 | 已删除文档在新 Collection 不可查 |
| 检索校验 | 固定 query 的 TopK 结果相似或符合预期 |

注意：

```text
同模型同维度迁移，检索结果应该非常接近。
如果只是换 Database/Collection，结果差异太大通常说明漏数据、索引没建好、metric 不一致或加载状态异常。
```

### 5.8 步骤六：灰度切流

不要一次性全切。

推荐：

```text
1% 请求读新 Collection
10% 请求读新 Collection
50% 请求读新 Collection
100% 租户读新 Collection
```

或者按用户：

```text
内部账号 -> 测试账号 -> 管理员 -> 全租户
```

路由表从：

```text
tenant_id=1001 -> shared_saas_pool.shared_docs_bge_dim1024
```

切到：

```text
tenant_id=1001 -> tenant_1001_dedicated.docs_bge_dim1024_v1
```

如果在同一个 Database 内切 Collection，也可以用 Alias：

```text
tenant_1001_active_docs -> docs_bge_dim1024_v1
```

切换到：

```text
tenant_1001_active_docs -> docs_bge_dim1024_v2
```

### 5.9 步骤七：保留回滚窗口

切流后不要立刻删旧数据。

至少保留：

```text
24 小时
3 天
7 天
或按客户合同要求
```

保留期间：

```text
旧 Collection 只读或继续同步关键增量
新 Collection 作为主读写
监控召回质量、错误率、延迟、用户反馈
```

如果发现问题：

```text
把 tenant 路由切回旧 Collection。
```

这就是企业级迁移的底气。

## 6. 方案二：embedding 模型和维度升级怎么迁

### 6.1 为什么不能直接搬旧 Collection

假设旧 Collection：

```text
Collection: docs_bge_dim1024_v1
vector dim = 1024
```

新 Collection：

```text
Collection: docs_doubao_dim2560_v2
vector dim = 2560
```

旧 vector 是：

```text
[0.1, 0.2, ...] 共 1024 个数字
```

新 Collection 要求：

```text
共 2560 个数字
```

所以：

```text
旧 vector 不能写入新 Collection。
```

正确方式：

```text
读取原始 chunk 文本 -> 调用新 embedding 模型 -> 生成 2560 维 vector -> 写入新 Collection。
```

### 6.2 模型升级流程图

```mermaid
flowchart TD
  A[确定新模型和新维度] --> B[创建新 Collection]
  B --> C[从 chunk 源数据读取文本]
  C --> D[调用新 embedding 模型重新向量化]
  D --> E[写入新 Collection]
  E --> F[增量文档双写旧模型和新模型]
  F --> G[构建索引并加载]
  G --> H[影子读对比召回质量]
  H --> I{质量和稳定性通过?}
  I -->|否| J[继续调参或回滚]
  I -->|是| K[灰度切换检索策略]
  K --> L[保留旧 Collection 回滚]
```

### 6.3 新模型迁移不是数据搬家，是索引重建

这句话很重要：

```text
模型升级不是 migration old vectors。
模型升级是 rebuild vector index from source chunks。
```

因此源数据必须包含：

| 数据 | 为什么需要 |
|---|---|
| chunk 原文 | 新模型 embedding 的输入 |
| chunk_id | 保持结果可追踪 |
| tenant_id | 保持租户隔离 |
| kb_id | 保持知识库过滤 |
| doc_id | 删除、重建、引用定位 |
| chunking_version | 判断切块策略是否也变化 |
| metadata | 引用、页码、标题、权限和排障 |

如果你只有旧 Milvus Collection，而且旧 Collection 的 `content` 被截断或 metadata 不完整，那么升级会很痛苦。

这就是为什么企业级平台要保存文档处理链路的中间产物。

### 6.4 双模型双写

模型升级期间，新上传文档怎么办？

推荐：

```text
新文档同时生成旧模型向量和新模型向量。
旧向量写旧 Collection。
新向量写新 Collection。
```

图示：

```mermaid
flowchart TD
  A[新上传文档] --> B[切 chunk]
  B --> C[旧 embedding 模型]
  B --> D[新 embedding 模型]
  C --> E[旧 Collection]
  D --> F[新 Collection]
```

为什么要双写？

```text
切流前线上仍用旧 Collection。
新 Collection 也要持续追平，否则一切流就少数据。
```

如果新模型成本很高，可以退一步：

```text
线上继续旧模型。
新模型异步队列生成。
切流前检查新模型队列全部追平。
```

### 6.5 影子读怎么做

模型升级不是只看数量。

新模型可能：

```text
召回更准
召回更差
召回风格变了
更偏长文本
更偏关键词
延迟更高
成本更高
```

影子读可以这样做：

```text
线上用户问 query。
旧 Collection 返回结果给用户。
后台同时查新 Collection。
记录两边 TopK、分数、延迟、是否命中标准答案。
```

指标：

| 指标 | 解释 |
|---|---|
| Recall@K | 标准答案片段是否被召回 |
| MRR | 正确片段排得是否靠前 |
| TopK overlap | 新旧结果重合度 |
| latency p95 | 延迟是否可接受 |
| empty rate | 空结果比例是否升高 |
| cost per query | 新模型成本是否可接受 |

如果没有标准答案集，也至少做：

```text
固定问题集 + 人工抽样评估 + 线上影子对比
```

### 6.6 切换方式

模型升级切换最好不要只改 Collection 名。

建议切的是“检索策略版本”：

```text
strategy_v1:
  model = bge
  dim = 1024
  collection = docs_bge_dim1024_v1

strategy_v2:
  model = doubao
  dim = 2560
  collection = docs_doubao_dim2560_v2
```

灰度：

```text
1% query -> strategy_v2
10% query -> strategy_v2
50% query -> strategy_v2
100% query -> strategy_v2
```

这样好处是：

```text
回滚时切回 strategy_v1。
日志、缓存、评测都能按 strategy_version 区分。
```

### 6.7 缓存也要迁移或失效

如果你有语义缓存，模型升级时要小心。

旧缓存 key 可能包含：

```text
tenant_id
kb_ids
query
strategy_version
```

模型升级后：

```text
strategy_version 必须变化。
```

否则可能出现：

```text
新模型检索策略，却命中旧模型时代的缓存结果。
```

企业级做法：

```text
缓存 key 包含 strategy_version / model_version / collection_version。
切新模型时不要复用旧缓存。
```

## 7. 三种迁移工具怎么选

### 7.1 Query + Insert / Upsert

适合：

```text
数据量不太大
需要按 tenant_id 精确过滤
需要一边迁移一边做校验
```

优点：

```text
简单、可控、容易做断点续传。
```

缺点：

```text
大量数据时速度可能不如 Bulk Import。
```

### 7.2 Bulk Import

Milvus 官方 Bulk Import 用于把准备好的数据文件导入 Collection。

适合：

```text
大批量导入
离线回填
从对象存储准备 parquet/json 文件
```

注意：

```text
导入前必须创建好目标 Collection schema。
文件里的 vector 维度必须匹配目标 Collection。
```

模型升级场景下：

```text
先用新模型生成新 vector 文件，再 Bulk Import。
```

### 7.3 Milvus Backup / Restore

Milvus Backup 可以备份和恢复 Milvus 数据。官方文档说明它会处理 collection metadata、segments 和数据，并支持 CLI 和 API。

适合：

```text
灾备
环境迁移
整 Collection 迁移
同版本或兼容版本之间恢复
```

不适合直接解决：

```text
只迁一个 tenant_id 子集
embedding 维度升级
需要重新 embedding 的迁移
```

因为 Backup/Restore 更像“搬现有 Collection”，不是“按租户筛选并重建新向量空间”。

### 7.4 Collection Alias

Alias 适合切换读写目标：

```text
active_docs -> docs_v1
active_docs -> docs_v2
```

优点：

```text
应用代码可以长期访问 alias，不直接写死物理 Collection 名。
切换时改 alias 指向即可。
```

限制：

```text
Alias 是 Collection 层抽象。
如果涉及不同 Database 或不同租户路由，仍然需要应用层 routing table。
```

## 8. 迁移状态机

企业级迁移一定要有状态。

```mermaid
stateDiagram-v2
  [*] --> Planned
  Planned --> Preparing
  Preparing --> Backfilling
  Backfilling --> CatchingUp
  CatchingUp --> Validating
  Validating --> ShadowReading
  ShadowReading --> CuttingOver
  CuttingOver --> Monitoring
  Monitoring --> Completed
  Monitoring --> RolledBack
  Validating --> Failed
  Backfilling --> Failed
  CatchingUp --> Failed
  Failed --> Backfilling
  RolledBack --> [*]
  Completed --> [*]
```

状态解释：

| 状态 | 含义 |
|---|---|
| `Planned` | 任务已创建，还没动数据 |
| `Preparing` | 创建目标库、目标集合、索引配置 |
| `Backfilling` | 回填历史数据 |
| `CatchingUp` | 消费增量事件，追平水位 |
| `Validating` | 数量、metadata、检索质量校验 |
| `ShadowReading` | 新目标影子读，不影响线上结果 |
| `CuttingOver` | 灰度或全量切换读写路由 |
| `Monitoring` | 切换后观察 |
| `Completed` | 迁移完成，旧数据进入下线流程 |
| `RolledBack` | 已回滚到旧目标 |
| `Failed` | 迁移失败，等待修复或重试 |

## 9. 企业级稳定性原则

### 9.1 不要原地改，永远建新目标

不要试图把旧 Collection 原地改成新维度。

正确方式：

```text
旧 Collection 保留。
新 Collection 重建。
流量切换。
保留回滚。
```

这就是 Blue-Green 思路：

```text
Blue = 旧 Collection
Green = 新 Collection
```

### 9.2 所有写入事件必须可重放

迁移期间 Worker 可能失败。

所以事件要能重放：

```text
上传文档事件
删除文档事件
重建文档事件
更新 metadata 事件
```

每个事件要有：

```text
event_id
tenant_id
kb_id
doc_id
operation
version
created_at
```

### 9.3 写入要幂等

推荐主键稳定：

```text
chunk_id = tenant_id + kb_id + doc_id + chunk_index + chunk_version
```

这样重复写入不会产生多份不可控数据。

如果 chunk 重建了：

```text
chunk_version 变化。
旧 version 删除或标记失效。
新 version 写入。
```

### 9.4 删除要有 tombstone

迁移期间最怕：

```text
全量回填正在搬旧文档。
用户刚刚删除了这个文档。
回填 Worker 又把它写到新 Collection。
```

解决方式：

```text
删除事件要写 tombstone。
回填写入前检查文档当前版本和删除状态。
增量同步时删除事件必须能覆盖旧写入。
```

### 9.5 校验要分层

不要只做 count。

分层校验：

```text
L1 数量：chunk 数一致。
L2 主键：chunk_id 集合一致。
L3 metadata：tenant_id、kb_id、doc_id 一致。
L4 检索：固定 query 的结果可解释。
L5 业务：真实用户影子读指标正常。
```

### 9.6 切换要可灰度

一键全切风险大。

推荐：

```text
按租户灰度
按用户灰度
按请求百分比灰度
按知识库灰度
```

### 9.7 回滚要先设计好

不要等出事故才想怎么回滚。

回滚方案：

```text
租户升级迁移：
  路由表切回旧 Database/Collection。

模型升级迁移：
  strategy_version 切回旧模型和旧 Collection。

Alias 切换：
  alias 指回旧 Collection。
```

回滚前提：

```text
旧 Collection 没删。
旧链路还可读。
必要时旧链路仍能写或能补齐增量。
```

## 10. 两类迁移的推荐方案对比

| 场景 | 推荐方案 | 是否要重新 embedding | 切换方式 |
|---|---|---:|---|
| 小租户迁独立 Database，同模型同维度 | Query+Insert 或 Bulk Import + 增量同步 | 否 | 租户路由表 |
| 小租户迁独立 Collection，同 Database | Query+Insert 或 Bulk Import + Alias | 否 | Collection Alias |
| 大客户整库迁移到新 Milvus 实例 | Milvus Backup/Restore 或离线导入 | 否，除非模型变 | 实例/DB 路由 |
| embedding 维度升级 | 从 chunk 源数据重新向量化 | 是 | 策略版本 + Alias |
| embedding 模型变但维度不变 | 推荐重新向量化 | 是 | 策略版本 |
| chunking 策略升级 | 重新切 chunk + 重新向量化 | 是 | 新索引版本 |

## 11. 像 MySQL 一样怎么类比

| MySQL 在线迁移 | Milvus 企业迁移 |
|---|---|
| 建影子表 | 建新 Collection |
| 拷贝历史行 | 回填历史 chunk/vector |
| binlog 同步增量 | 消息队列/事件表同步新增、删除、更新 |
| checksum 校验 | count、chunk_id、metadata、召回质量校验 |
| rename table / 切路由 | 改 Alias / 改租户路由 / 改策略版本 |
| 保留旧表 | 保留旧 Collection |
| 回滚 rename | Alias 指回旧 Collection / 路由切回旧目标 |

最大差异：

```text
MySQL 行数据通常可以原样复制。
Milvus 如果换 embedding 模型或维度，vector 不能原样复制，必须重新生成。
```

## 12. 常见坑

| 坑 | 后果 | 正确做法 |
|---|---|---|
| 直接删旧 Collection | 无法回滚 | 保留回滚窗口 |
| 只回填历史，不处理增量 | 切流后少数据 | 双写或事件同步 |
| 只同步新增，不同步删除 | 已删除文档又出现 | tombstone + delete 事件 |
| 维度升级时复制旧 vector | 写入失败或语义空间错误 | 重新 embedding |
| 没有校验召回质量 | 新索引能查但结果差 | 影子读和评测集 |
| 前端传租户迁移参数 | 越权或误迁 | 控制平面服务端决策 |
| 缓存没区分策略版本 | 新策略命中旧缓存 | cache key 加 model/strategy/collection version |
| 切换不灰度 | 故障影响全量用户 | 分批切流 |
| 没有迁移状态机 | 失败后不知道进度 | job + cursor + validation |

## 13. 推荐的最小企业级流程

如果你要在面试或方案设计里讲成熟稳定方案，可以用这套：

```text
1. 把文档 chunk 和 metadata 作为 source of truth，Milvus 只作为可重建索引。
2. 创建目标 Database/Collection，schema、维度、索引参数先冻结。
3. 全量回填历史数据。
4. 迁移期间通过事件队列或双写同步新增、更新、删除。
5. 增量追平后做数量、主键、metadata、删除和召回质量校验。
6. 开启影子读，对比新旧 Collection 的召回、延迟、错误率。
7. 通过 Alias、租户路由表或策略版本做灰度切流。
8. 保留旧 Collection 和旧策略作为回滚窗口。
9. 观察稳定后，归档备份并下线旧 Collection。
```

## 14. 面试表达模板

### 14.1 小租户升级大租户怎么说

```text
如果小租户从共享 Collection 升级成大客户，我不会直接停机搬数据。
我会采用类似 MySQL 在线迁移的影子索引方案：

先创建独立 Database 和目标 Collection；
然后按 tenant_id 回填历史 chunk 和 vector；
迁移期间通过双写或事件队列同步新增、删除、更新；
等增量水位追平后做 count、chunk_id、metadata 和检索质量校验；
再做影子读，对比新旧 Collection 的召回和延迟；
最后通过租户路由表灰度切到独立 Database。

切流后旧 Collection 保留一段回滚窗口，如果新库异常，可以把租户路由切回共享池。
```

### 14.2 embedding 维度升级怎么说

```text
如果 embedding 模型维度升级，我不会复制旧向量。
因为 Milvus Collection 的 vector 字段维度固定，1024 维向量不能写到 2560 维 Collection。
即使两个模型维度一样，只要模型变了，也应该认为向量空间变了。

成熟做法是新建 Collection，用新模型从原始 chunk 文本重新生成 embedding。
历史数据通过回填重建，新上传数据在迁移期间双写旧模型和新模型。
新 Collection 建好索引后做影子读和评测，通过后按策略版本灰度切流。
旧 Collection 保留回滚窗口。
```

### 14.3 有没有企业级成熟方案怎么说

```text
有，核心不是某一个命令，而是一套在线迁移流程。
它和 MySQL 在线迁移很像：影子表、全量拷贝、增量同步、校验、灰度切换、回滚。

Milvus 里对应的是：影子 Collection、历史回填、双写或事件同步、召回质量校验、Alias 或路由切换、旧 Collection 回滚。

工具层面可以结合 Milvus Backup/Restore、Bulk Import、Collection Alias；
但模型维度升级这种场景，本质是重建向量索引，必须从源 chunk 重新 embedding。
```

## 15. 本节总结和练习

三个要点：

1. 小租户升级大租户，本质是隔离层级迁移，可以在同模型同维度下搬向量，但仍要做全量、增量、校验、切流、回滚。
2. embedding 模型或维度升级，本质是向量索引重建，不能直接搬旧 vector，必须从 chunk 源数据重新向量化。
3. 企业级稳定迁移靠流程：新建目标、回填、双写、校验、影子读、灰度切流、保留回滚。

练习：

1. 设计一个 `migration_job` 表，列出状态、进度、水位、错误、回滚目标。
2. 画出一个租户从 `shared_saas_pool` 迁到 `tenant_dedicated_db` 的路由切换图。
3. 设计一个模型从 1024 维升级到 2560 维的双写流程。
4. 写一份校验清单，至少包含 count、chunk_id、metadata、delete tombstone、Recall@K。
5. 思考：如果迁移期间用户删除文档，而全量回填刚好正在搬这个文档，你会怎么避免它在新 Collection 复活？

