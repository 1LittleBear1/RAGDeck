# 01-10 Milvus 四层结构：Database、Collection、Partition 与 Partition Key

> **项目代码导航（DDD 重构后）**：概念落地时，入库 Collection 由 `backend/internal/contexts/document/application/ingest_service.go` 通过领域端口解析，检索 Collection 目标由 `backend/internal/contexts/retrieval/application/retrieve_executor.go` 执行；实际 Milvus 结构与过滤仍由 `backend/internal/milvus/*` 承担。

```mermaid
flowchart LR
  A["Database"] --> B["Collection"] --> C["Partition/Partition Key"] --> D["带 tenant_id、kb_id 的实体"]
  E["Document 入库"] --> B
  F["RetrieveExecutor"] --> B
```

这一节不讲项目代码，只讲概念。

你现在的疑问非常典型：

```text
Milvus 是不是像 MySQL？
Database 我能理解，里面放 Collection，就像 MySQL database 里面放 table。
那 Collection 里面是不是有很多字段？
不同用户、不同 chunk 是不是都放在同一个 Collection 里，然后靠某个字段区分？
这个字段是不是 Partition Key？
如果这么做，会不会有问题？
Milvus 是不是已经帮我解决好了？
```

先给一句话结论：

```text
Milvus 可以类比 MySQL，但不能完全等同 MySQL。

Database 像库。
Collection 像表。
Field 像列。
Entity 像行。
Partition 像表内分区。
Partition Key 像“分区路由字段”，不是表 ID，也不是租户权限本身。
```

再补一句最重要的：

```text
Partition Key 可以帮你缩小搜索范围、提升检索效率；
但它不能自动替你完成租户权限隔离。
安全隔离仍然要靠认证、权限、tenant_id 过滤、kb_id 过滤、测试和审计。
```

官方资料可以参考：

| 主题 | 官方文档 |
|---|---|
| Database | https://milvus.io/docs/manage_databases.md |
| Collection | https://milvus.io/docs/manage-collections.md |
| Schema | https://milvus.io/docs/schema.md |
| Partition | https://milvus.io/docs/manage-partitions.md |
| Partition Key | https://milvus.io/docs/partition_key.md |

## 1. 先用一张图看四层关系

```mermaid
flowchart TD
  A[Milvus 实例或集群] --> B[Database: default]
  A --> C[Database: tenant_enterprise_a]
  B --> D[Collection: shared_docs]
  B --> E[Collection: product_docs]
  C --> F[Collection: legal_docs]
  D --> G[Partition: _default]
  D --> H[Partition: p0]
  D --> I[Partition: p1]
  D --> J[Partition: p2]
  D --> K[Fields: id, vector, content, tenant_id, kb_id]
  H --> L[Entity: chunk 记录]
  I --> M[Entity: chunk 记录]
  J --> N[Entity: chunk 记录]
```

可以这样记：

```text
Milvus
  Database
    Collection
      Partition
        Entity
          Field
```

但注意，`Field` 是 Collection 的 schema 定义，不是 Partition 下面才有字段。所有 Partition 共享同一个 Collection schema。

也就是说：

```text
一个 Collection 有一套字段定义。
这个 Collection 里面的所有 Partition 都使用这套字段定义。
```

## 2. 用 MySQL 类比 Milvus

### 2.1 大致类比

| MySQL | Milvus | 人话解释 |
|---|---|---|
| MySQL Server | Milvus 实例或集群 | 整个数据库服务 |
| Database / Schema | Database | 库，用来组织 Collection |
| Table | Collection | 表，用来存向量和标量字段 |
| Column | Field | 字段，例如 `id`、`vector`、`tenant_id` |
| Row | Entity | 一条记录，例如一个 chunk |
| Index | Vector Index / Scalar Index | 加速检索 |
| Table Partition | Partition | Collection 内部的数据子集 |
| Partition Key | Partition Key | 决定实体进入哪个分区的字段 |

这个类比能帮助入门，但不要完全照搬。

### 2.2 不能完全照搬的地方

MySQL 里你经常关心：

```text
主键查询
范围查询
事务
JOIN
B+Tree 索引
```

Milvus 里你更关心：

```text
向量维度
向量索引
相似度搜索
TopK
metadata 过滤
Collection 是否 loaded
Partition 是否能缩小搜索范围
```

最关键差异是：

```text
MySQL 常见查询：where id = 1
Milvus 常见查询：给我一个 query vector，找最相似的 TopK 个 chunk
```

所以 Milvus 的分库分表不只是为了存得下，还要让相似度检索更快、更准、更安全。

## 3. Database：库，负责大边界组织

Milvus 官方说 Database 是 Collection 上面的一层，用来更有效地管理和组织数据，并支持多租户。

你可以把它理解成：

```text
Database = 一批 Collection 的命名空间
```

例子：

```text
Database: default
  Collection: shared_docs
  Collection: faq_docs

Database: tenant_bank_a
  Collection: internal_policy_docs
  Collection: legal_contract_docs

Database: tenant_hospital_b
  Collection: medical_manual_docs
  Collection: operation_docs
```

Database 适合解决粗粒度隔离：

1. 不同大客户隔离。
2. 不同业务线隔离。
3. 不同环境隔离，例如 dev、test、prod。
4. 独立备份、恢复、删除。
5. 独立容量和资源管理。

类比 MySQL：

```text
CREATE DATABASE tenant_bank_a;
USE tenant_bank_a;
```

Milvus 里也可以创建和使用不同 Database，但具体 API 会随 SDK 版本不同。

面试里可以这样说：

```text
Database 是 Collection 之上的逻辑组织层。
如果是强隔离租户，我会倾向于给它独立 Database；
如果是大量普通小租户，我不一定每个租户一个 Database，因为管理成本会变高。
```

## 4. Collection：表，负责向量 schema 和索引边界

Collection 最像 MySQL 里的表。

一个典型 RAG Collection 可以这样理解：

```text
Collection: shared_docs

字段：
id          chunk 主键
vector      chunk 的向量
content     chunk 原文
tenant_id   租户 ID
kb_id       知识库 ID
doc_id      文档 ID
chunk_id    chunk ID
metadata    其他元数据
```

用表格表示：

| id | vector | content | tenant_id | kb_id | doc_id | chunk_id |
|---|---|---|---:|---:|---:|---|
| 1 | `[0.12, ...]` | 第一段内容 | 1001 | 20 | 9001 | c001 |
| 2 | `[0.33, ...]` | 第二段内容 | 1001 | 20 | 9001 | c002 |
| 3 | `[0.81, ...]` | 另一家公司内容 | 2002 | 31 | 8001 | c001 |

### 4.1 Collection 里面确实有字段

是的，你的理解对：

```text
Collection 里有很多字段。
```

字段分几类：

| 字段类型 | 例子 | 作用 |
|---|---|---|
| 主键字段 | `id` | 唯一标识一条实体 |
| 向量字段 | `vector` | 做相似度搜索 |
| 普通标量字段 | `tenant_id`、`kb_id`、`doc_id` | 过滤、分区、权限边界 |
| 文本字段 | `content` | 存 chunk 原文 |
| JSON 字段 | `metadata` | 存来源、页码、标题等复杂元数据 |

### 4.2 Collection 最重要的硬约束：向量维度固定

比如你建 Collection 时定义：

```text
vector: FloatVector, dim = 1024
```

那这个 Collection 只能写 1024 维向量。

不能写：

```text
768 维向量
1536 维向量
2560 维向量
```

所以 Collection 不只是“表”，还是向量空间的边界。

可以这样记：

```text
同一个 Collection 里的向量，应该来自同一种 embedding 维度。
```

如果你换了 embedding 模型，维度变了，通常就要新建 Collection。

## 5. Entity：一条数据，通常对应一个 chunk

Milvus 里一条记录通常叫 Entity。

在 RAG 场景里，一条 Entity 通常对应一个文档片段，也就是 chunk。

例如一篇文档：

```text
文档：公司安全手册.pdf
```

切成 3 个 chunk：

```text
chunk 1: 密码策略
chunk 2: VPN 使用规范
chunk 3: 数据外发审批
```

写进 Milvus 后，大致就是 3 条 Entity：

| id | vector | content | tenant_id | kb_id | doc_id | chunk_id |
|---|---|---|---:|---:|---:|---|
| 1 | 向量 1 | 密码策略 | 1001 | 20 | 9001 | c001 |
| 2 | 向量 2 | VPN 使用规范 | 1001 | 20 | 9001 | c002 |
| 3 | 向量 3 | 数据外发审批 | 1001 | 20 | 9001 | c003 |

所以你问的“不同 chunk 的分片”要稍微纠正一下：

```text
chunk 本身不是 Partition。
chunk 是一条数据。
Partition 是 Collection 内部的一组数据范围。
Partition Key 决定 chunk 这条数据应该被路由到哪个 Partition。
```

## 6. Partition：Collection 里的数据子集

Partition 是 Collection 内部的一个数据子集。

官方文档里也强调：

```text
Partition 共享父 Collection 的 schema，但只包含 Collection 的一部分数据。
```

类比 MySQL：

```text
一张订单表 orders
按照月份分区：
  orders_2026_01
  orders_2026_02
  orders_2026_03
```

Milvus 里可以是：

```text
Collection: shared_docs
  Partition: tenant_group_0
  Partition: tenant_group_1
  Partition: tenant_group_2
```

### 6.1 没有手动建 Partition 时会怎样

创建 Collection 时，Milvus 会有默认分区，例如 `_default`。

如果你不额外创建 Partition：

```text
所有数据进默认 Partition。
搜索也在默认 Partition 上进行。
```

### 6.2 手动 Partition 怎么用

你可以手动创建 Partition：

```text
Collection: shared_docs
  Partition: tenant_1001
  Partition: tenant_1002
  Partition: tenant_1003
```

然后写入时自己决定：

```text
tenant_id = 1001 的数据写入 tenant_1001
tenant_id = 1002 的数据写入 tenant_1002
```

检索时指定 Partition：

```text
只查 tenant_1001 这个 Partition
```

这样可以避免全 Collection 搜索。

### 6.3 手动 Partition 的问题

手动 Partition 有管理成本。

例如你有 10 万个租户：

```text
tenant_1
tenant_2
tenant_3
...
tenant_100000
```

如果你给每个租户手动创建一个 Partition，会遇到几个问题：

1. Partition 数量限制。
2. 创建、删除、加载、释放 Partition 的管理复杂度。
3. 小租户很多，每个 Partition 数据很少，资源利用不一定好。
4. 租户增长太快，运维复杂。

Milvus 官方文档也提到，手动管理 Partition 时，一个 Collection 最多可以创建 1024 个 Partition。这个限制会让“每个租户一个手动 Partition”不适合超大量租户。

这就是 Partition Key 出现的原因。

## 7. Partition Key：分区路由字段

Partition Key 是这一节最容易误解的概念。

它不是：

```text
表 ID
租户权限
主键
Collection 名
Partition 名
```

它是：

```text
Collection 里的某个标量字段，被指定为“分区路由字段”。
```

比如：

```text
tenant_id 是 Partition Key
```

意思是：

```text
Milvus 会根据每条数据的 tenant_id 值，把这条数据路由到某个内部 Partition。
```

### 7.1 Partition Key 的工作方式

概念上可以这样理解：

```mermaid
flowchart TD
  A[插入一条 chunk] --> B[读取字段 tenant_id]
  B --> C[对 tenant_id 做 hash]
  C --> D[根据 hash 结果选择目标 Partition]
  D --> E[写入对应 Partition]
```

比如：

```text
Collection: shared_docs
Partition Key: tenant_id
num_partitions: 16
```

当插入数据：

```text
tenant_id = 1001
```

Milvus 大致会做：

```text
hash(1001) % 16 = 某个分区编号
```

然后把这条数据写到对应 Partition。

官方文档也说明，Partition Key 会根据实体里的 Partition Key 字段值计算 hash，再根据分区数量得到目标分区。

### 7.2 Partition Key 不是“一个租户一个 Partition”

这是非常重要的点。

很多同学会误以为：

```text
tenant_id = 1001 -> Partition tenant_1001
tenant_id = 1002 -> Partition tenant_1002
```

这更像手动 Partition。

Partition Key 不是这个意思。

Partition Key 更像：

```text
tenant_id = 1001 -> hash 后落到 p3
tenant_id = 1002 -> hash 后落到 p7
tenant_id = 1003 -> hash 后落到 p3
tenant_id = 1004 -> hash 后落到 p12
```

如果 `num_partitions = 16`，而你有 10 万个租户，那么必然是：

```text
很多租户共享同一个物理 Partition。
```

所以 Partition Key 的本质是：

```text
用有限数量的 Partition 承载大量 key 值。
```

它不是给每个租户创建一个独立的小表。

### 7.3 检索时 Partition Key 怎么缩小范围

如果没有 Partition Key：

```mermaid
flowchart TD
  A[query vector] --> B[Collection: shared_docs]
  B --> C[扫描相关索引范围]
  C --> D[再用 tenant_id filter 过滤]
  D --> E[返回 TopK]
```

如果启用 Partition Key，并且检索表达式里带了 Partition Key 条件：

```text
tenant_id == 1001
```

Milvus 就可以先根据 `1001` 定位相关 Partition，再缩小搜索范围：

```mermaid
flowchart TD
  A[query vector] --> B[读取过滤条件 tenant_id=1001]
  B --> C[根据 Partition Key 定位相关 Partition]
  C --> D[只在相关 Partition 中做向量搜索]
  D --> E[叠加其他 metadata filter]
  E --> F[返回 TopK]
```

这就是你说的：

```text
检索时只查 tenant_id = 1001 相关的数据范围，
而不是在整个共享 Collection 里扫。
```

这个理解是对的。

但要补一句：

```text
前提是你的查询过滤条件里真的带了 Partition Key 字段。
```

如果你启用了 Partition Key，但查询时没有带：

```text
tenant_id == 1001
```

那它就很难帮你缩小到某个租户相关范围。

## 8. 那“用户、chunk、字段、Partition Key”的关系到底是什么

用一个完整例子讲。

假设你有一个共享 Collection：

```text
Collection: shared_rag_chunks
```

schema 是：

| 字段 | 类型 | 作用 |
|---|---|---|
| `id` | 主键 | 唯一标识 chunk |
| `vector` | FloatVector | 存 chunk 向量 |
| `content` | VarChar | 存 chunk 原文 |
| `tenant_id` | Int64 / VarChar | 标识租户 |
| `kb_id` | Int64 / VarChar | 标识知识库 |
| `doc_id` | Int64 / VarChar | 标识文档 |
| `chunk_no` | Int64 | 第几个 chunk |

其中：

```text
tenant_id 被设置为 Partition Key
```

现在有两家客户：

```text
租户 1001：金融公司
租户 2002：教育公司
```

写入的数据：

| id | tenant_id | kb_id | doc_id | chunk_no | content |
|---|---:|---:|---:|---:|---|
| c1 | 1001 | 10 | 900 | 1 | 金融风控制度第一段 |
| c2 | 1001 | 10 | 900 | 2 | 金融风控制度第二段 |
| c3 | 2002 | 88 | 300 | 1 | Java 课程第一段 |
| c4 | 2002 | 88 | 300 | 2 | Java 课程第二段 |

Milvus 会根据 `tenant_id` 把这些实体路由到内部 Partition。

检索时，租户 1001 的用户问：

```text
风控审批流程是什么？
```

检索条件应该是：

```text
tenant_id == 1001 && kb_id in [10]
```

这时：

1. `tenant_id == 1001` 帮 Milvus 缩小 Partition 搜索范围。
2. `kb_id in [10]` 限制只能查该用户有权限的知识库。
3. `vector` 负责语义相似度搜索。
4. `content` 是最后返回给大模型的证据正文。

所以你的理解可以修正成：

```text
不同用户、不同知识库、不同 chunk 可以放在同一个 Collection 里。
它们通过字段区分，例如 tenant_id、kb_id、doc_id、chunk_id。
如果 tenant_id 被设置成 Partition Key，Milvus 会用它做分区路由。
但 Partition Key 不是唯一的隔离手段，检索时仍然必须显式过滤 tenant_id 和 kb_id。
```

## 9. 这样做会不会有问题

会有问题，也有好处。

关键看你怎么用。

### 9.1 好处

共享 Collection + Partition Key 的好处：

1. 不需要每个小租户一个 Collection。
2. 不需要每个小租户一个手动 Partition。
3. Collection 数量更可控。
4. 租户很多时更容易管理。
5. 检索时带 Partition Key 条件，可以缩小搜索范围。
6. 适合大量中小租户共享一套 schema。

可以理解成：

```text
它用“字段路由 + 有限分区”解决了“租户很多但不想建很多 Collection/Partition”的问题。
```

### 9.2 风险一：它不是权限系统

Partition Key 不等于权限。

即使 `tenant_id` 是 Partition Key，你也不能省略权限控制。

错误理解：

```text
我设置了 tenant_id 为 Partition Key，所以租户之间天然安全隔离。
```

正确理解：

```text
Partition Key 主要是搜索优化和数据分布机制。
安全隔离要靠服务端强制 tenant_id filter、kb_id filter、认证和权限系统。
```

危险查询：

```text
只传 query vector，不带 tenant_id 条件
```

健康查询：

```text
query vector + tenant_id == 当前租户 + kb_id in 当前用户可访问知识库
```

### 9.3 风险二：Partition Key 字段必须写对

如果写入数据时 `tenant_id` 错了，就会出大问题。

比如租户 1001 的数据被写成：

```text
tenant_id = 2002
```

那它可能被路由到 2002 相关的数据范围，权限和检索都会变得危险。

所以写入时要保证：

```text
tenant_id 来自认证态或可信服务端上下文。
不要相信前端上传的 tenant_id。
```

### 9.4 风险三：热门租户可能造成热点

如果某个租户非常大：

```text
租户 1001 有 2 亿个 chunk
其他租户只有几千个 chunk
```

即使有 Partition Key，租户 1001 的查询压力仍然可能很大。

这种租户不适合长期放在共享 Collection。

更好的方式是：

```text
大租户迁到独立 Database 或独立 Collection。
```

### 9.5 风险四：字段过滤会影响召回和性能

向量检索和标量过滤组合时，要考虑：

1. 过滤条件太宽，会搜太多无关数据。
2. 过滤条件太窄，可能召回不到足够候选。
3. TopK、索引参数、过滤表达式会共同影响性能。
4. Partition 数量设置不合理，会影响查询和管理。

所以数据库帮你做了一部分优化，但不是完全不用设计。

## 10. Milvus 帮你解决了什么，没有解决什么

### 10.1 Milvus 帮你解决的

Milvus 能帮你：

1. 管理 Database、Collection、Partition。
2. 存储向量和标量字段。
3. 建向量索引。
4. 做近似最近邻搜索。
5. 根据 Partition Key 把实体路由到内部 Partition。
6. 在查询带 Partition Key 条件时缩小搜索范围。
7. 用 metadata filter 过滤标量字段。

### 10.2 Milvus 没有自动替你解决的

Milvus 不会自动知道：

1. 当前用户属于哪个租户。
2. 当前用户能访问哪些知识库。
3. 前端传来的 `tenant_id` 是否可信。
4. 这个租户是否应该独立 Database。
5. 某个大租户是否已经影响共享池性能。
6. embedding 模型升级后旧数据如何迁移。
7. 检索结果是否符合业务权限。

这些是应用系统要做的。

所以正确架构是：

```mermaid
flowchart TD
  A[用户请求] --> B[认证服务识别 tenant_id]
  B --> C[权限服务计算 allowed_kb_ids]
  C --> D[路由策略选择 Database 和 Collection]
  D --> E[构造强制过滤条件]
  E --> F[Milvus 使用 Partition Key 缩小搜索范围]
  F --> G[返回候选 chunk]
  G --> H[应用层再次组装和审计结果]
```

## 11. Manual Partition 和 Partition Key 的区别

| 对比项 | 手动 Partition | Partition Key |
|---|---|---|
| 谁决定数据进哪个分区 | 应用自己指定 Partition 名 | Milvus 根据字段值 hash 路由 |
| 是否适合大量租户 | 不太适合，数量和管理压力大 | 更适合大量 key 值共享有限分区 |
| 是否一个租户一个分区 | 可以这么设计，但有数量限制 | 通常不是，一个分区可能有多个租户 |
| 查询时怎么缩小范围 | 指定 partition names | 过滤条件包含 Partition Key 字段 |
| 管理复杂度 | 应用需要管理分区生命周期 | Milvus 管理底层分区 |
| 典型场景 | 少量明确业务分区，例如年份、区域 | 多租户、用户 ID、组织 ID 等高基数字段 |

图示：

```mermaid
flowchart LR
  subgraph 手动Partition
    A1[tenant_1001] --> A2[Partition tenant_1001]
    A3[tenant_1002] --> A4[Partition tenant_1002]
    A5[应用负责创建和指定]
  end

  subgraph PartitionKey
    B1[tenant_id=1001] --> B2[hash]
    B3[tenant_id=1002] --> B2
    B4[tenant_id=1003] --> B2
    B2 --> B5[p0/p1/p2...]
    B6[Milvus负责路由]
  end
```

## 12. 什么时候用 Database、Collection、Partition、Partition Key

### 12.1 用 Database 的场景

用 Database 隔离：

```text
大客户
强合规客户
需要独立备份恢复
需要独立删除证明
需要独立资源和运维边界
```

例子：

```text
Database: tenant_bank_a
Database: tenant_hospital_b
Database: shared_saas_pool
```

### 12.2 用 Collection 的场景

用 Collection 隔离：

```text
不同 embedding 维度
不同 embedding 模型
不同索引版本
不同大知识库
不同业务域
需要独立重建和回滚的索引
```

例子：

```text
Collection: kb_1001_bge_dim1024
Collection: kb_1001_doubao_dim2560
Collection: shared_docs_bge_dim1024_v1
```

### 12.3 用手动 Partition 的场景

用手动 Partition：

```text
分区数量不多
分区边界很稳定
你希望应用明确控制写入哪个分区
```

例子：

```text
Partition: year_2025
Partition: year_2026
Partition: region_cn
Partition: region_us
```

### 12.4 用 Partition Key 的场景

用 Partition Key：

```text
租户很多
用户很多
组织很多
它们共享同一套 Collection schema
你经常按 tenant_id / user_id / org_id 过滤检索
你不想手动管理海量 Partition
```

例子：

```text
Partition Key: tenant_id
Partition Key: org_id
Partition Key: user_id
```

## 13. 用一个完整多租户 RAG 例子串起来

假设你做一个企业知识库 SaaS。

### 13.1 大客户

大客户 A：

```text
Database: tenant_big_bank
  Collection: policy_docs_bge_dim1024
  Collection: contract_docs_bge_dim1024
  Collection: policy_docs_doubao_dim2560
```

特点：

1. 独立 Database。
2. 不和其他租户混。
3. Collection 按知识库、模型、维度拆。
4. 方便独立备份、删除、审计、索引升级。

### 13.2 中小租户

中小租户共享池：

```text
Database: shared_saas_pool
  Collection: shared_docs_bge_dim1024
    Partition Key: tenant_id
```

Collection 字段：

| 字段 | 作用 |
|---|---|
| `id` | chunk 主键 |
| `vector` | 1024 维向量 |
| `content` | chunk 原文 |
| `tenant_id` | 租户隔离和 Partition Key |
| `kb_id` | 知识库过滤 |
| `doc_id` | 文档追踪 |
| `chunk_id` | chunk 追踪 |

检索时：

```text
tenant_id == 当前租户
kb_id in 当前用户可访问知识库
```

这样：

1. `tenant_id` 让 Partition Key 发挥作用，缩小搜索范围。
2. `kb_id` 防止同一租户内跨知识库越权。
3. 权限服务决定 `allowed_kb_ids`，不是前端决定。
4. Milvus 负责向量召回，应用负责权限边界。

## 14. 你最关心的问题逐条回答

### 14.1 Database 我能理解，它里面是放表的吗

可以这样理解。

```text
Milvus Database 里面放 Collection。
Collection 类似 MySQL 的表。
```

但 Milvus 的 Collection 不是普通二维表，它有向量字段和向量索引。

### 14.2 Collection 里面是不是有很多字段

是。

Collection 有 schema，schema 里定义很多字段：

```text
id
vector
content
tenant_id
kb_id
metadata
```

其中 `vector` 是做相似度搜索的核心字段。

### 14.3 不同用户、不同 chunk 是不是放在一个 Collection 里，通过字段区分

可以这么做，但不是必须。

有两种常见设计：

```text
设计 A：大客户或大知识库单独 Collection。
设计 B：中小租户共享 Collection，用 tenant_id、kb_id 字段区分。
```

如果共享 Collection，就必须有：

```text
tenant_id
kb_id
doc_id
chunk_id
```

这些字段用来过滤、审计和排障。

### 14.4 那个字段就是 Partition Key 吗

不一定。

`tenant_id` 可以只是普通字段，也可以被设置成 Partition Key。

区别是：

```text
普通 tenant_id 字段：
  可以用来过滤。

Partition Key tenant_id：
  既可以用来过滤，又能让 Milvus 根据它做分区路由和搜索范围缩小。
```

所以更准确地说：

```text
Partition Key 是某个字段的一种特殊角色。
```

不是所有字段都是 Partition Key。

### 14.5 这么做会不会有问题

会有潜在问题。

主要风险：

1. 漏传 `tenant_id` 过滤，可能跨租户检索。
2. 写入时 `tenant_id` 写错，数据归属错误。
3. 大租户放共享 Collection，影响小租户性能。
4. 不同 embedding 维度混入同 Collection，直接不兼容。
5. 只靠 Partition Key，以为它等于权限系统。

### 14.6 数据库是不是已经帮我把这些问题解决好了

Milvus 帮你解决的是：

```text
向量存储
向量索引
相似度搜索
Partition Key 路由
metadata 过滤
```

Milvus 没有自动替你解决的是：

```text
谁是当前租户
谁有权限访问哪些知识库
tenant_id 是否可信
什么时候该迁移大租户
检索结果是否越权
```

所以答案是：

```text
数据库解决底层存储和检索效率问题；
应用系统解决租户权限和业务安全问题。
```

## 15. 面试表达模板

如果面试官问：

```text
Milvus 里的 Database、Collection、Partition、Partition Key 怎么理解？
```

你可以这样答：

```text
我会把 Milvus Database 类比成 MySQL 的 database，Collection 类比成 table，Field 类比成 column，Entity 类比成 row。
但 Milvus 的 Collection 里有向量字段和向量索引，所以它不只是普通表，还是向量 schema 和索引生命周期的边界。

Partition 是 Collection 内部的数据子集，所有 Partition 共享同一套 Collection schema。
Partition Key 是 Collection 中某个标量字段的特殊角色，比如 tenant_id。Milvus 可以根据这个字段值把数据 hash 到内部 Partition。

检索时如果带上 tenant_id 过滤，Milvus 可以利用 Partition Key 缩小搜索范围，避免在整个共享 Collection 里搜。
但 Partition Key 主要是性能和数据分布优化，不等于权限系统。多租户场景下仍然必须由服务端强制拼 tenant_id 和 kb_id 过滤，并结合认证、权限和测试防止串权。
```

如果面试官继续问：

```text
那不同租户的数据是不是都可以放在一个 Collection？
```

你可以答：

```text
中小租户可以共享 Collection，前提是 schema 相同、embedding 维度相同、隔离要求不高，并且检索链路强制 tenant_id 和 kb_id 过滤。

但大客户、强合规客户、大数据量客户，或者需要独立备份、删除、审计、索引参数的客户，我会拆到独立 Database 或独立 Collection。
所以我不会一刀切，而是按租户等级、数据量、合规要求和索引生命周期做混合隔离。
```

## 16. 最后用一句话记住

```text
Database 管大边界。
Collection 管向量表和向量 schema。
Partition 管 Collection 内部的数据子集。
Partition Key 管数据按哪个字段路由到分区。

Partition Key 能帮你少搜一些数据，但不能替你判断用户有没有权限。
```

