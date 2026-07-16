# 01-09 企业级多租户 Milvus 分库分表策略：Database、Collection、Partition 怎么选

> **DDD 重构导航**：HTTP 权限与知识库目标解析仍在 `backend/api/handler/kb/handler.go`，随后由 `backend/internal/contexts/retrieval/application/retrieve_executor.go` 为每个目标构造 `kb_id` 过滤并经适配器检索。`backend/internal/milvus/kb_collection_binding.go`、`retrieval/filter.go` 仍是实际基础设施；`RetrieveCoreService` 当前不是 HTTP 主链。

```mermaid
flowchart LR
  A["租户与知识库权限"] --> B["Collection 目标分组"] --> C["RetrieveExecutor"] --> D["KB Filter"] --> E["Milvus 检索"]
```

这一节专门回答一个面试里很容易被追问的问题：

```text
如果 RAG 平台是企业级 B2B SaaS，Milvus 到底怎么分库分表？
每个租户一个 Database，还是多个租户共享一个 Collection？
共享以后怎么防止互相越权？
```

先给结论：

```text
不要死记“每个租户一个库”或者“所有租户一张表”。
企业级方案通常是混合隔离：

大客户、强合规客户：租户级 Database 隔离。
普通长尾租户：共享 Database，按 Collection、Partition Key、metadata filter 做逻辑隔离。
知识库特别大、模型维度不同、索引版本不同：单独拆 Collection。
```

这不是为了把架构讲复杂，而是因为向量数据库和关系型数据库的“分库分表”关注点不完全一样。关系型数据库主要考虑数据量、并发、事务、冷热数据；向量数据库还要额外考虑 embedding 维度、索引参数、相似度检索范围、召回质量和跨租户数据泄漏风险。

## 1. 学完这一节你应该能看懂什么

| 能力 | 对应项目文件 |
|---|---|
| 看懂当前项目 Milvus 连接时只配置一个 Database | `backend/internal/milvus/init.go`、`backend/config.rag.example.yaml` |
| 看懂当前项目如何按知识库绑定 Collection | `backend/internal/milvus/kb_collection_binding.go`、`backend/api/handler/kb/knowledge_base_binding.go` |
| 看懂检索时如何用 `kb_id` 构造 Milvus 过滤表达式 | `backend/api/handler/kb/handler.go` |
| 看懂底层检索选项已经预留 `TenantID` 和 `AllowedKBIDs` | `backend/internal/milvus/retrieval/options.go` |
| 看懂如何把 `tenant_id` 和 `kb_id` 组合成强制过滤条件 | `backend/internal/milvus/retrieval/filter.go` |
| 能在面试里讲清楚 Database、Collection、Partition、Partition Key、metadata filter 的取舍 | 本节第 3、6、11 节 |
| 能判断什么是大租户、中小租户、长尾租户 | 本节第 6.1 节 |
| 能解释共享 Collection 怎么避免互相侵权 | 本节第 6.4、10 节 |

## 2. 先用业务场景讲清楚它为什么存在

假设你做的是一个企业知识库 RAG SaaS。

平台上有三类客户：

```text
客户 A：大型金融机构
要求：数据强隔离、独立备份、独立删除、审计严格、不能和其他客户共用底层存储边界。

客户 B：中型软件公司
要求：有租户权限、知识库权限、检索不能串库，但不一定要求底层物理完全隔离。

客户 C：大量小团队
要求：成本低、开通快、用量不大，主要靠应用层权限和检索过滤保证隔离。
```

如果你简单地把所有客户都放进一个 Collection：

```text
Milvus Database: default
  Collection: documents
    tenant_id=1 的金融资料
    tenant_id=2 的公司手册
    tenant_id=3 的小团队 FAQ
```

短期能跑，但会有几个隐患：

1. 权限风险：只要检索过滤漏掉 `tenant_id`，就可能搜到别人的文档片段。
2. 删除风险：大客户要求删除全量向量数据时，只能按表达式删除，失败和残留都更难证明。
3. 备份风险：客户 A 只想备份自己的数据，但共享 Collection 让备份边界变模糊。
4. 索引风险：某个大客户数据量巨大，需要单独调 HNSW 或 AUTOINDEX 参数，共享 Collection 很难精细调优。
5. 维度风险：不同 embedding 模型输出维度不同，不能混进同一个 vector 字段。

如果你反过来让每个租户都单独一个 Database：

```text
tenant_1 一个 Database
tenant_2 一个 Database
tenant_3 一个 Database
一直到 tenant_50000
```

隔离很好，但也会出现管理成本：

1. 租户数量太多时，Database 管理、初始化、迁移、监控、巡检都变重。
2. 小租户数据很少，独占 Database 可能浪费资源。
3. 运维操作变复杂，比如批量升级索引、统计容量、扫描健康状态。

所以企业级 B2B SaaS 更常见的回答是：

```text
按租户等级做混合隔离。
强隔离租户走 Database。
普通租户共享 Database，再用 Collection、Partition Key、metadata filter 做隔离。
```

## 3. 先补齐必须懂的基础概念

### 3.1 Milvus Database：租户级大边界

Milvus Database 可以理解成 Collection 上面的逻辑命名空间。

类比关系型数据库：

```text
MySQL database/schema
  table_a
  table_b

Milvus database
  collection_a
  collection_b
```

在多租户场景里，Database 适合放在比较粗的隔离层：

```text
tenant_enterprise_a
tenant_enterprise_b
shared_saas_pool_01
```

它适合解决：

1. 大客户隔离。
2. 独立备份和恢复。
3. 独立删除证明。
4. 独立容量统计。
5. 独立迁移和灰度。

当前项目里已经有 `DatabaseName` 配置，但默认是一个固定库：

```yaml
Milvus:
  # 当前项目默认连接一个 Milvus Database。
  # 这更像“单库多 Collection”的课程项目起点，还不是“每个租户动态选 Database”的完整 SaaS 方案。
  DatabaseName: "default"

  # 默认 Collection 会在启动期按 embedding 维度被解析和修正。
  CollectionName: "documents"
```

对应连接代码在 `backend/internal/milvus/init.go`：

```go
milvusClient, err := client.NewClient(connectCtx, client.Config{
	Address:  cfg.Milvus.Address,
	Username: cfg.Milvus.Username,
	Password: cfg.Milvus.Password,

	// 这是 Milvus 客户端连接时选中的 Database。
	// 当前项目从配置读取一个固定值，所以它不是按请求租户动态切换 Database。
	// 如果未来要做大客户独立 Database，需要在租户路由层决定使用哪个 Database 或哪个连接池。
	DBName: cfg.Milvus.DatabaseName,
})
```

### 3.2 Milvus Collection：向量库里的“表”

Collection 可以先理解成向量数据库里的一张表。

当前项目的 Collection schema 大致是：

```text
id       chunk 唯一 ID
vector   chunk 的 embedding 向量
content  chunk 原文
metadata 文档、知识库、租户、来源等元数据
```

Collection 最重要的约束是：

```text
vector 字段的维度固定。
768 维 Collection 不能写 1024 维向量。
```

所以 Collection 不只是业务上的“表”，还是向量空间和索引生命周期的边界。

适合单独拆 Collection 的情况：

1. 不同 embedding 模型或不同向量维度。
2. 不同知识库需要独立删除、重建、切换索引。
3. 某个知识库数据量特别大，需要单独调索引参数。
4. 新旧索引版本需要灰度和回滚。
5. 大客户在同一个 Database 里还想按业务域进一步隔离。

当前项目默认每个知识库一个 Collection：

```go
func DefaultKnowledgeBaseCollectionName(kbID uint64) string {
	if kbID == 0 {
		return "kb_unknown_docs"
	}

	// 知识库 3 默认绑定到 kb_3_docs。
	// 这个名字让入库、检索、删除和排障都能围绕同一个物理 Collection 做一致性检查。
	return fmt.Sprintf("kb_%d_docs", kbID)
}
```

### 3.3 Partition：Collection 里面的分区

Partition 是 Collection 内部的分区。

你可以理解成：

```text
Collection: shared_docs
  Partition: tenant_1
  Partition: tenant_2
  Partition: tenant_3
```

它适合数据结构完全一致、但想缩小检索范围的场景。

不过 Partition 不应该被当成所有问题的答案。因为租户特别多时，如果手工为每个租户创建一个 Partition，也会变成管理负担。

### 3.4 Partition Key：大量租户共享 Collection 时的路由键

Partition Key 是把某个标量字段作为分区路由键。

例如：

```text
tenant_id 作为 Partition Key
```

检索时只查 `tenant_id = 1001` 相关的数据范围，而不是在整个共享 Collection 里扫。

这适合：

1. 租户数量多。
2. 大多数租户数据量不大。
3. schema 一致。
4. 不想为每个租户建单独 Database 或 Collection。
5. 需要比纯 metadata filter 更稳定的检索范围控制。

### 3.5 metadata filter：最轻量的逻辑隔离

metadata filter 是在检索时带过滤表达式。

例如：

```text
metadata['tenant_id'] == 12 && metadata['kb_id'] in [3, 5, 8]
```

当前项目已经有类似能力：

```go
func BuildFilterExpr(opts *RetrieveOptions) string {
	if opts == nil {
		return ""
	}

	conditions := make([]string, 0, 6)

	// 租户过滤是共享 Collection 场景的第一道检索边界。
	// 如果多个租户共用同一个 Collection，这个条件不能依赖调用方自觉传入，而应该成为服务端强制契约。
	if opts.TenantID > 0 {
		conditions = append(conditions, fmt.Sprintf("metadata['tenant_id'] == %d", opts.TenantID))
	}

	// 知识库过滤是第二道边界。
	// 它限制“这个租户下允许查哪些知识库”，避免用户查到同租户内未授权知识库。
	if kbExpr := buildAllowedKBIDsExpr(opts.AllowedKBIDs); kbExpr != "" {
		conditions = append(conditions, kbExpr)
	}

	// 业务范围过滤用于区分全局知识库、个人知识库、共享知识库等检索范围。
	// 如果缺少 scope，缓存和检索结果都可能被错误复用。
	if opts.KBScope != "" {
		conditions = append(conditions, fmt.Sprintf("metadata[\"kb_scope\"] == '%s'", opts.KBScope))
	}

	// 单知识库检索时进一步收窄范围。
	// 如果这里和 AllowedKBIDs 不一致，应该在上层做参数校验，避免表达式互相打架。
	if opts.ActiveGlobalKBID > 0 {
		conditions = append(conditions, fmt.Sprintf("metadata[\"kb_id\"] == %d", opts.ActiveGlobalKBID))
	}

	if opts.Language != "" {
		conditions = append(conditions, fmt.Sprintf("metadata['language'] == '%s'", string(opts.Language)))
	}
	if opts.Category != "" {
		conditions = append(conditions, fmt.Sprintf("metadata['category'] == '%s'", string(opts.Category)))
	}

	baseExpr := strings.Join(conditions, " && ")
	customExpr := strings.TrimSpace(opts.Expr)
	switch {
	case baseExpr == "":
		return customExpr
	case customExpr == "":
		return baseExpr
	default:
		// 自定义表达式不能覆盖基础隔离条件，只能和基础条件做 AND。
		// 这是共享 Collection 防串权的关键：业务筛选可以叠加，但不能绕过租户和知识库边界。
		return fmt.Sprintf("(%s) && (%s)", baseExpr, customExpr)
	}
}
```

metadata filter 很灵活，但它有一个面试里必须说清楚的缺点：

```text
它是逻辑隔离，不是强物理隔离。
如果调用链漏传 tenant_id，或者写入 metadata 错误，就有串权风险。
```

所以共享 Collection 一定要配套权限校验、强制表达式构造、测试和审计。

## 4. 本项目真实功能链路总览

### 4.1 当前项目的 Milvus 隔离结构

当前项目更接近：

```text
一个 Milvus Database + 多个知识库 Collection
```

```mermaid
flowchart TD
  A[配置 Milvus.DatabaseName=default] --> B[InitMilvusManager 连接 Milvus]
  B --> C[启动期解析默认知识库 Collection]
  D[KBKnowledgeBase] --> E[vector_collection 字段]
  E --> F[kb_1_docs]
  E --> G[kb_2_docs]
  E --> H[kb_3_docs]
  F --> I[入库写入指定 Collection]
  G --> I
  H --> I
  F --> J[检索按 Collection 分组]
  G --> J
  H --> J
```

也就是说，现在项目里的“分表”主要是 Collection 级别：

```text
知识库 1 -> kb_1_docs
知识库 2 -> kb_2_docs
知识库 3 -> kb_3_docs
```

它不是：

```text
租户 1 -> Milvus Database tenant_1
租户 2 -> Milvus Database tenant_2
```

这点面试时不能说错。

### 4.2 企业级 SaaS 的推荐混合隔离结构

企业级版本可以演进为：

```mermaid
flowchart TD
  A[请求进入 RAG API] --> B[认证得到 tenant_id]
  B --> C{租户等级}
  C -->|大客户/强合规| D[路由到租户独立 Database]
  C -->|普通长尾租户| E[路由到 shared_saas Database]
  D --> F[按知识库/模型/索引版本选择 Collection]
  E --> G[共享 Collection 或共享知识库 Collection]
  G --> H[强制 tenant_id + kb_id 过滤]
  F --> I[Milvus 检索]
  H --> I
  I --> J[返回证据片段]
```

可以落成这样的命名：

```text
Database: tenant_finance_a
  Collection: kb_1001_bge_m3_dim1024_v1
  Collection: kb_1002_bge_m3_dim1024_v1
  Collection: kb_1001_doubao_dim2560_v2

Database: shared_saas_pool_01
  Collection: knowledge_bge_m3_dim1024_v1
    tenant_id = 2001
    tenant_id = 2002
    tenant_id = 2003
```

### 4.3 共享 Collection 的检索边界

共享 Collection 不是“大家混在一起随便搜”，而是每次检索必须带强制边界：

```mermaid
flowchart TD
  A[用户问题] --> B[认证中间件解析 tenant_id]
  B --> C[查询用户可访问的 kb_id 列表]
  C --> D[构造 Milvus 表达式]
  D --> E[metadata tenant_id 等于当前租户]
  D --> F[metadata kb_id 属于授权知识库]
  D --> G[叠加语言/分类/业务过滤]
  E --> H[Milvus Search]
  F --> H
  G --> H
  H --> I[只返回授权范围内 chunk]
```

健康的共享 Collection 检索表达式应该像这样：

```text
metadata['tenant_id'] == 12 && metadata['kb_id'] in [101, 102]
```

危险表达式是：

```text
metadata['kb_id'] == 101
```

如果 `kb_id` 在全局唯一，风险小一点；如果 `kb_id` 不是全局唯一，或者未来迁移导入出了重复，就有串权风险。

更危险的是：

```text
空表达式
```

这意味着在共享 Collection 里做全局相似度检索。

## 5. 本项目核心代码精读

### 5.1 连接 Milvus 时只使用一个配置 Database

文件：`backend/internal/milvus/init.go`

```go
milvusClient, err := client.NewClient(connectCtx, client.Config{
	Address:  cfg.Milvus.Address,
	Username: cfg.Milvus.Username,
	Password: cfg.Milvus.Password,

	// 当前项目启动时只选择一个 Milvus Database。
	// 这说明项目现状是“单 Database 多 Collection”，不是“每个租户一个 Database”。
	// 面试时可以说：当前项目保留了 DatabaseName 配置，但租户级动态路由还需要扩展。
	DBName: cfg.Milvus.DatabaseName,
})
```

这段代码的含义：

| 点 | 解释 |
|---|---|
| 输入 | `cfg.Milvus.DatabaseName` |
| 输出 | 连接到指定 Milvus Database 的客户端 |
| 当前能力 | 固定连接一个 Database |
| 企业扩展 | 根据 `tenant_id` 选择不同 Database 或不同 Milvus 连接池 |

### 5.2 当前项目按知识库生成默认 Collection

文件：`backend/internal/milvus/kb_collection_binding.go`

```go
func DefaultKnowledgeBaseCollectionName(kbID uint64) string {
	if kbID == 0 {
		return "kb_unknown_docs"
	}

	// 这是当前项目的知识库级物理隔离边界。
	// 入库和检索都应该围绕同一个 vector_collection，否则会出现“写入成功但检索不到”。
	return fmt.Sprintf("kb_%d_docs", kbID)
}
```

这个设计适合课程项目和中小规模平台：

```text
知识库 A 一个 Collection
知识库 B 一个 Collection
删除知识库时可以更明确地处理对应 Collection
索引重建时也可以围绕某个知识库独立做
```

但如果租户非常多、每个租户又有很多小知识库，全部独立 Collection 可能导致 Collection 数量膨胀。这时要考虑共享 Collection 或分池策略。

### 5.3 当前项目把知识库和 Collection 绑定到数据库字段

文件：`backend/api/handler/kb/knowledge_base_binding.go`

```go
func ensureKnowledgeBaseCollectionAssigned(kb *model.KBKnowledgeBase) (string, error) {
	if kb == nil {
		return "", fmt.Errorf("knowledge base is nil")
	}

	collection := strings.TrimSpace(kb.VectorCollection)
	if collection != "" {
		// 已有绑定就直接复用。
		// 这能避免运行期配置变化导致老知识库突然查到另一个 Collection。
		return collection, nil
	}

	collection = milvus.DefaultKnowledgeBaseCollectionName(kb.ID)
	if err := model.KBKnowledgeBaseDao.UpdateByID(kb.ID, map[string]interface{}{
		// vector_collection 是“业务知识库 -> Milvus 物理 Collection”的一致性锚点。
		// 如果不落库，异步入库、检索、删除可能各自算出不同目标。
		"vector_collection": collection,
	}); err != nil {
		return "", err
	}
	kb.VectorCollection = collection
	return collection, nil
}
```

这段代码解决的是：

```text
旧知识库没有 vector_collection 怎么办？
第一次用到它时懒分配一个默认 Collection，并写回数据库。
```

面试里可以说：

```text
我不会只把 Collection 写在配置里，因为配置变了会影响运行期默认值。
我会把知识库到物理 Collection 的映射持久化，保证入库、检索、删除使用同一个目标。
```

### 5.4 当前项目检索时按 Collection 分组

文件：`backend/api/handler/kb/knowledge_base_binding.go`

```go
func buildKnowledgeBaseRetrieveTargets(kbIDs []uint64) ([]kbRetrieveTarget, string, error) {
	if len(kbIDs) == 0 {
		return nil, "", nil
	}

	kbs, err := model.KBKnowledgeBaseDao.ListByIDs(kbIDs)
	if err != nil {
		return nil, "", err
	}

	byID := make(map[uint64]*model.KBKnowledgeBase, len(kbs))
	for _, kb := range kbs {
		if kb != nil {
			byID[kb.ID] = kb
		}
	}

	targets := make([]kbRetrieveTarget, 0)
	byCollection := make(map[string]int)
	collections := make([]string, 0)
	for _, kbID := range kbIDs {
		kb := byID[kbID]
		if kb == nil {
			continue
		}
		collection, err := ensureKnowledgeBaseCollectionAssigned(kb)
		if err != nil {
			return nil, "", err
		}

		// 多个知识库可能绑定同一个 Collection。
		// 分组后一次查这个 Collection，再用 kb_id 表达式限制范围，可以减少重复检索。
		if index, ok := byCollection[collection]; ok {
			targets[index].KBIDs = append(targets[index].KBIDs, kbID)
			continue
		}
		byCollection[collection] = len(targets)
		targets = append(targets, kbRetrieveTarget{
			Collection: collection,
			KBIDs:      []uint64{kbID},
		})
		collections = append(collections, collection)
	}

	if len(targets) == 0 {
		return nil, "", nil
	}

	label := targets[0].Collection
	if len(collections) > 1 {
		label = "multi:" + strings.Join(collections, ",")
	}
	return targets, label, nil
}
```

这个函数体现了一个很好的工程意识：

```text
跨知识库检索时，不假设所有知识库都在同一个 Collection。
而是先按 Collection 分组，分别查，再合并结果。
```

### 5.5 当前项目知识库过滤主要依赖 `kb_id`

文件：`backend/api/handler/kb/handler.go`

```go
func buildKBFilterExpr(kbIDs []uint64) string {
	if len(kbIDs) == 0 {
		return ""
	}
	if len(kbIDs) == 1 {
		// 当前知识库检索链路主要用 kb_id 限制 Milvus 命中范围。
		// 如果未来多个租户共享同一个 Collection，建议再强制加 tenant_id。
		return fmt.Sprintf("metadata['kb_id'] == %d", kbIDs[0])
	}

	conditions := make([]string, 0, len(kbIDs))
	for _, id := range kbIDs {
		if id == 0 {
			continue
		}
		conditions = append(conditions, fmt.Sprintf("metadata['kb_id'] == %d", id))
	}
	if len(conditions) == 0 {
		return ""
	}
	return "(" + strings.Join(conditions, " || ") + ")"
}
```

这段代码在当前项目里是合理的，因为项目倾向于每个知识库一个 Collection。

但如果要支持“多个租户共享一个 Collection”，更安全的表达式应该是：

```text
metadata['tenant_id'] == 当前租户 && metadata['kb_id'] in 当前用户授权知识库列表
```

也就是说，企业升级点不是推翻这段代码，而是把租户边界纳入强制过滤契约。

## 6. 专业字段和设计细节拆解

### 6.1 什么是大租户、中小租户、长尾租户

面试时不要用“感觉很大”来区分租户。要用可观测指标。

| 维度 | 大租户/强隔离租户 | 中型租户 | 小租户/长尾租户 |
|---|---|---|---|
| 合规要求 | 金融、政企、医疗、法务，要求强隔离和审计 | 有企业权限和审计，但不要求物理独占 | 主要要求基础权限隔离 |
| 数据规模 | 百万级到千万级 chunk，或持续高速增长 | 十万到百万级 chunk | 几百到几万 chunk |
| QPS | 高并发，业务关键路径依赖 RAG | 中等并发 | 低频使用 |
| SLA | 有明确 SLA、专属保障、故障影响大 | 有可用性要求 | 尽量可用，成本敏感 |
| 运维需求 | 独立备份、恢复、迁移、删除证明 | 需要容量统计和索引重建 | 共享运维即可 |
| 索引需求 | 可能要独立索引参数和灰度策略 | 偶尔需要单独优化 | 通用策略即可 |
| 付费等级 | 高客单价，值得用资源换隔离 | 标准企业套餐 | 免费、试用、低价套餐 |

可以把租户分级做成策略表：

```text
Tier 0：监管/合规/战略大客户
  独立 Milvus Database，必要时独立 Milvus 集群。

Tier 1：大客户
  独立 Milvus Database，共享集群。

Tier 2：中型客户
  共享 Database，按知识库或业务域拆 Collection。

Tier 3：小客户/长尾客户
  共享 Database + 共享 Collection，用 Partition Key 和 metadata filter 隔离。
```

注意：这些阈值不是死的。真实公司会根据成本、SLA、行业要求和平台规模调整。

### 6.2 Database 级隔离什么时候用

适合 Database 级隔离的信号：

1. 客户合同写明数据隔离要求。
2. 客户要求独立备份和恢复。
3. 客户要求删除证明，不能只说“我按表达式删了”。
4. 客户数据量或 QPS 足够大，会影响共享池。
5. 客户需要独立索引升级窗口。
6. 客户所在行业对数据边界敏感。

一句话：

```text
Database 是租户级大边界，用来解决隔离、合规、运维和生命周期问题。
```

### 6.3 Collection 级隔离什么时候用

适合 Collection 级隔离的信号：

1. embedding 模型不同。
2. embedding 维度不同。
3. 索引版本不同。
4. 知识库特别大。
5. 知识库需要独立重建和回滚。
6. 删除知识库时希望直接处理物理集合。

一句话：

```text
Collection 是向量 schema、索引、知识库生命周期的边界。
```

面试里一定要讲这句话：

```text
向量库分表不能只按业务分，还要按 vector schema 分。
只要 embedding 维度不同，就不能混在同一个 Collection。
```

### 6.4 共享 Collection 怎么防止互相侵权

共享 Collection 的核心不是“大家放在一起”，而是“共享物理存储，强制逻辑边界”。

至少要有五层保护：

| 层级 | 做什么 | 为什么 |
|---|---|---|
| 认证层 | 从 JWT/API Key 得到 `tenant_id` | 不信任前端传来的租户 ID |
| 权限层 | 查当前用户可访问哪些 `kb_id` | 防止同租户内越权访问知识库 |
| 写入层 | 每个 chunk 的 metadata 必须写入 `tenant_id` 和 `kb_id` | 检索过滤依赖这些字段 |
| 检索层 | 服务端强制拼接 `tenant_id` 和 `kb_id` 表达式 | 防止调用方漏传或绕过 |
| 测试/审计层 | 构造跨租户数据，验证永远搜不出来 | 防止后续改代码破坏隔离 |

共享 Collection 的健康写入元数据应该像这样：

```json
{
  "tenant_id": 12,
  "kb_id": 101,
  "document_id": 9001,
  "chunk_id": "doc-9001-chunk-0001",
  "file_name": "security-handbook.md"
}
```

健康检索条件应该像这样：

```text
metadata['tenant_id'] == 12 && metadata['kb_id'] in [101, 102]
```

不要让客户端直接传完整表达式：

```text
错误做法：
前端传 expr = "metadata['tenant_id'] == 12"

正确做法：
后端从认证态拿 tenant_id，从权限服务拿 allowed_kb_ids，然后后端自己拼表达式。
```

原因很简单：

```text
租户隔离条件是安全边界，不是普通查询参数。
```

### 6.5 中小租户共享 Collection 怎么设计

一个可落地的共享设计：

```text
Database: shared_saas_pool_01
  Collection: knowledge_bge_m3_dim1024_v1
    Partition Key: tenant_id
    metadata:
      tenant_id
      kb_id
      document_id
      chunk_id
      source
      language
      category
```

检索流程：

```text
1. 用户请求进入。
2. 后端认证得到 tenant_id。
3. 权限服务查出 allowed_kb_ids。
4. 路由服务判断该租户属于 shared_saas_pool_01。
5. 检索服务选择 Collection knowledge_bge_m3_dim1024_v1。
6. 构造表达式 tenant_id + allowed_kb_ids。
7. Milvus 搜索。
8. 返回前再次保留来源信息，方便审计。
```

这样共享的不是权限，而是底层物理集合。

```text
租户 A 和租户 B 可以在同一个 Collection 里，
但每次检索都必须被 tenant_id 和 kb_id 限制。
```

### 6.6 什么时候不能共享 Collection

以下情况不建议共享：

1. 客户合规要求不允许。
2. 数据量太大，影响其他租户检索延迟。
3. 需要独立索引参数。
4. 需要独立备份恢复。
5. 需要独立删除证明。
6. embedding 维度不同。
7. 召回质量明显被其他租户数据分布干扰。
8. 团队没有把 `tenant_id` 过滤做成强制契约。

特别是最后一点：

```text
如果隔离条件还靠业务调用方自觉传参数，那不要共享 Collection。
```

## 7. 当时 AI 为什么可能会这样设计

当前项目采用“一个 Database + 多知识库 Collection”的设计，可能是因为：

1. 项目重点是教学和 RAG 链路闭环，先保证入库、检索、删除和排障容易理解。
2. 每个知识库一个 `vector_collection`，比一上来做租户 Database 路由更直观。
3. Collection 绑定能解决“写入 Collection 和检索 Collection 不一致”的常见问题。
4. embedding 维度变化时，可以通过新 Collection 隔离旧向量空间。
5. 跨知识库检索可以按 Collection 分组，兼容未来多个知识库共享 Collection。
6. 配置里保留 `DatabaseName`，为后续多 Database 演进留下入口。

如果从企业级 SaaS 角度复盘，当前项目还可以继续增强：

1. 增加租户到 Milvus Database 的路由表。
2. 增加租户等级字段，例如 `isolation_tier`。
3. 对共享 Collection 强制写入和过滤 `tenant_id`。
4. 检索链路把 `TenantID` 从认证态传到 `RetrieveOptions`。
5. 增加跨租户隔离测试。
6. 增加 Collection/Database 容量巡检和迁移工具。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

### 8.1 让 AI 先读当前项目，不要直接改

```text
请先阅读当前项目的 Milvus Collection 绑定和检索过滤实现，不要改代码。

重点看：
1. backend/internal/milvus/init.go
2. backend/internal/milvus/kb_collection_binding.go
3. backend/api/handler/kb/knowledge_base_binding.go
4. backend/api/handler/kb/handler.go 的 buildKBFilterExpr
5. backend/internal/milvus/retrieval/options.go
6. backend/internal/milvus/retrieval/filter.go

请输出：
当前项目是 Database 级隔离、Collection 级隔离，还是 metadata filter 级隔离？
哪些地方已经支持 tenant_id？
哪些地方还没有把 tenant_id 作为强制检索边界？
如果要支持多个租户共享 Collection，最小改动点是什么？
```

### 8.2 让 AI 设计租户隔离策略表

```text
请为当前 RAG 项目设计一个 tenant isolation policy。

要求：
1. 支持 ENTERPRISE_DEDICATED、STANDARD_COLLECTION、SHARED_PARTITION 三种等级。
2. 每种等级说明 Milvus Database、Collection、Partition Key、metadata filter 怎么使用。
3. 说明租户从共享池迁移到独立 Database 的流程。
4. 说明检索时如何从 tenant_id 路由到目标 Database 和 Collection。
5. 说明如何做回滚和审计。

先输出设计文档，不要改代码。
```

### 8.3 让 AI 实现共享 Collection 的强制过滤

```text
请在当前项目中实现共享 Collection 场景下的强制租户过滤。

约束：
1. tenant_id 必须从认证上下文获取，不能信任前端请求体。
2. 检索表达式必须包含 tenant_id。
3. allowed_kb_ids 必须来自权限服务或数据库查询结果。
4. 自定义 Expr 只能追加，不能覆盖 tenant_id 和 kb_id 边界。
5. 添加跨租户隔离测试：同一个 Collection 中放入两个租户的数据，租户 A 查询不能命中租户 B。

请先列出涉及文件和测试方案，再实现。
```

### 8.4 让 AI 评审方案是否会串权

```text
请以安全评审的角度检查当前 RAG 检索链路是否存在跨租户串权风险。

重点检查：
1. tenant_id 是否来自认证态。
2. chunk metadata 是否写入 tenant_id 和 kb_id。
3. Milvus 检索表达式是否强制包含 tenant_id。
4. 用户可访问的 kb_id 是否由服务端计算。
5. 自定义过滤表达式是否可能绕过基础隔离条件。
6. 语义缓存 key 是否包含 tenant_id、kb_ids、strategy_version、query_type。
7. 测试是否覆盖跨租户数据混放场景。

请按严重程度输出问题清单、文件位置、修复建议和需要补的测试。
```

## 9. 如何检查 AI 写得对不对

| 检查项 | 为什么重要 |
|---|---|
| 是否区分 Database、Collection、Partition、Partition Key、metadata filter | 防止把关系型数据库分库分表硬套到向量库 |
| 是否说明 embedding 维度不同必须分 Collection | 这是向量库 schema 的硬约束 |
| 是否说明当前项目主要是 Collection 级隔离 | 防止面试时夸大项目能力 |
| 是否把 `vector_collection` 当成入库和检索一致性锚点 | 这是当前项目的核心设计 |
| 是否把 `tenant_id` 作为共享 Collection 的强制过滤条件 | 这是防串权关键 |
| 是否说明 `kb_id` 只能解决知识库范围，不等价于完整租户隔离 | 防止同租户和跨租户边界混淆 |
| 是否禁止前端直接决定安全表达式 | 安全边界必须由服务端构造 |
| 是否有跨租户隔离测试 | 没有测试的隔离策略不可靠 |
| 是否考虑大客户独立备份、删除、审计 | 这是 B2B SaaS 的真实诉求 |
| 是否考虑 Collection 数量膨胀 | 每个知识库都拆 Collection 不是无限可扩展 |
| 是否有迁移策略 | 租户会从小客户升级成大客户 |
| 是否有回滚和审计 | 企业级变更必须可追踪 |

## 10. 常见问题和排障方法

| 现象 | 可能原因 | 查看位置 | 修复成功的样子 |
|---|---|---|---|
| 租户 A 搜到了租户 B 的内容 | 共享 Collection 检索缺少 `tenant_id` 过滤 | `BuildFilterExpr`、检索 options、请求日志 | Milvus 表达式包含 `metadata['tenant_id'] == 当前租户` |
| 用户搜到了同租户内未授权知识库 | 只过滤了 `tenant_id`，没有过滤授权 `kb_id` | 权限服务、`AllowedKBIDs`、`buildKBFilterExpr` | 表达式包含 `kb_id in 授权列表` |
| 入库成功但检索不到 | 写入和检索使用了不同 Collection | `vector_collection`、Consumer payload、检索 target | 写入 Collection 和检索 Collection 一致 |
| 换 embedding 模型后写入失败 | Collection vector 维度不匹配 | `collection_resolver.go`、Milvus schema | 使用新的维度隔离 Collection |
| Collection 数量越来越多，运维困难 | 每个小知识库都独立 Collection | Collection 列表、知识库数量 | 小租户迁入共享 Collection 或分池 |
| 大客户要求删除证明很难做 | 数据和其他租户混在共享 Collection | 租户隔离策略、删除日志 | 大客户使用独立 Database 或独立 Collection |
| 检索延迟被某个租户拖慢 | 大租户和小租户共享索引 | per-tenant QPS、Collection metrics | 大租户迁出共享池 |
| 缓存返回了别的租户结果 | 缓存 key 没有包含 `tenant_id` 或 `kb_ids` | 语义缓存 key 构造 | scope key 包含租户和知识库范围 |

共享 Collection 的最低验收标准：

```text
1. 写入 metadata 必须有 tenant_id。
2. 写入 metadata 必须有 kb_id。
3. 检索表达式必须包含 tenant_id。
4. 检索表达式必须包含授权 kb_id。
5. 自定义过滤只能做 AND 追加。
6. 测试必须证明跨租户数据搜不出来。
```

## 11. 面试中怎么说

### 11.1 简洁版回答

```text
我不会简单地说每个租户一个库，或者所有租户一个 Collection。
在 Milvus 里我会按隔离等级做混合设计。

大客户、强合规客户用独立 Database，因为他们需要独立备份、删除、审计、容量和故障边界。
普通中小租户可以共享 Database，甚至共享 Collection，但必须用 tenant_id 作为 Partition Key 或强制 metadata filter。
知识库特别大、embedding 维度不同、索引版本不同的时候，我会单独拆 Collection。

所以 Database 解决租户级隔离，Collection 解决向量 schema、知识库和索引生命周期，Partition Key 和 filter 解决共享场景下的检索范围控制。
```

### 11.2 面试官追问：你怎么判断大租户和中小租户

可以这样回答：

```text
我会用合规要求、数据量、QPS、SLA、备份恢复要求、删除证明要求和付费等级来判断。

比如金融、医疗、政企这类强合规客户，即使数据量暂时不大，也可能要独立 Database。
如果某个客户 chunk 数达到百万级、QPS 很高，或者需要单独索引参数，也应该从共享池迁出。
普通小团队数据量小、QPS 低、没有强合规要求，就可以放在共享 Database 或共享 Collection 里，用 tenant_id 和 kb_id 做强制隔离。
```

### 11.3 面试官追问：中小租户共享 Collection 不会串权吗

可以这样回答：

```text
共享 Collection 不是共享权限。
我会把 tenant_id 和 kb_id 写进每条 chunk 的 metadata。
检索时 tenant_id 从认证上下文拿，allowed_kb_ids 从权限服务查，后端强制拼成 Milvus 过滤表达式。
自定义业务过滤只能和基础隔离条件做 AND，不能覆盖基础条件。

同时我会加跨租户隔离测试：同一个 Collection 里放租户 A 和租户 B 的数据，租户 A 无论怎么问都不能命中租户 B 的 chunk。
如果团队还没有做到强制 tenant_id 过滤和隔离测试，我不会建议共享 Collection。
```

### 11.4 面试官追问：为什么不所有租户都独立 Database

可以这样回答：

```text
因为隔离越强，管理成本越高。
如果平台有几万小租户，每个租户都独立 Database，会带来初始化、迁移、监控、备份、容量巡检和连接管理成本。
小租户数据量和 QPS 都不高，用共享池更经济。

但是共享不是无边界共享，必须通过 Partition Key、tenant_id filter、kb_id filter、权限服务和测试保证隔离。
大客户则用独立 Database，因为它的合规和运维收益大于资源成本。
```

### 11.5 面试官追问：Collection 按什么拆

可以这样回答：

```text
Collection 首先要按向量 schema 拆。
只要 embedding 模型或维度不同，就不能放在同一个 Collection，因为 Milvus vector 字段维度固定。

其次按知识库规模、索引参数和生命周期拆。
比如某个知识库很大，需要单独重建索引、单独灰度、单独回滚，就给它独立 Collection。
如果多个小知识库 schema 一样、规模小、隔离要求低，也可以共享 Collection，用 tenant_id 和 kb_id 过滤。
```

### 11.6 结合当前项目怎么说

你可以这样说：

```text
我当前项目里主要做的是 Collection 级隔离。
Milvus Database 配置默认是 default，每个知识库通过 vector_collection 绑定自己的 Collection，例如 kb_3_docs。
入库时按这个 Collection 写入，检索时按 Collection 分组，再用 kb_id 表达式限制知识库范围。

如果把这个项目升级成企业级 B2B SaaS，我会加一层 tenant isolation policy。
大客户路由到独立 Milvus Database；普通租户进入 shared_saas_pool。
共享池里再根据规模选择按知识库拆 Collection，或者多个小知识库共享 Collection。
共享 Collection 的前提是强制 tenant_id + kb_id 过滤，并补跨租户隔离测试。
```

## 12. 参考资料

Milvus 官方文档可以重点看这几类：

| 主题 | 链接 |
|---|---|
| 管理 Database | https://milvus.io/docs/manage_databases.md |
| 管理 Collection | https://milvus.io/docs/manage-collections.md |
| 多租户策略 | https://milvus.io/docs/multi_tenancy.md |
| Partition Key | https://milvus.io/docs/partition_key.md |

## 13. 本节总结和练习

三个要点：

1. Database 是租户级大边界，适合大客户、强合规、独立备份和删除证明。
2. Collection 是向量 schema、知识库、索引版本和生命周期边界，embedding 维度不同必须拆。
3. 共享 Collection 可以服务中小租户，但必须强制 `tenant_id + kb_id` 过滤，并用测试证明不会串权。

练习：

1. 阅读 `backend/internal/milvus/init.go`，说明当前项目为什么不是动态多 Database 架构。
2. 阅读 `backend/api/handler/kb/knowledge_base_binding.go`，画出知识库到 Collection 的绑定关系。
3. 阅读 `backend/internal/milvus/retrieval/filter.go`，说明 `TenantID` 和 `AllowedKBIDs` 分别解决什么隔离问题。
4. 设计一个 `tenant_isolation_policy` 表，字段至少包含 `tenant_id`、`tier`、`milvus_database`、`collection_policy`、`partition_key_enabled`、`migration_status`。
5. 让 AI 检查当前项目共享 Collection 场景下还缺哪些强制隔离测试，再逐条验证它有没有读对代码。
