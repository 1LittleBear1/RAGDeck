# 01-06 Fusion、Dedupe、Rerank：项目功能精读

这一节不讲"融合和重排有什么区别"这种泛泛的概念。目标是：**读懂当前项目里多路召回结果怎么融合、怎么去重、怎么重排，以及为什么这三步要按这个顺序执行**。

很多同学第一次看这块代码会有一堆疑问：

- Dense 分数是向量相似度，Sparse 分数是 BM25 分数，量纲都不一样，怎么合并？
- 同一个文档被 Dense 和 Sparse 两路都召回了，最终结果里会出现两次吗？
- 融合已经排过序了，为什么还要 Rerank？两者到底谁管排序？
- `FusedDocument` 里的 `RouteContrib`、`RouteRawScores`、`RouteRanks` 都是干什么的？
- Rerank 失败了怎么办？整个检索就失败了吗？
- 项目里既有 `applyTitleMatchBoost`（标题加权）又有 `Rerank`（重排），它们谁先执行？

这一节就围绕这些问题展开。读完以后，你应该能画出标准检索流水线的完整流程，并且知道排序问题应该在哪一层处理。

> **DDD 重构导航**：HTTP 链路由 `RetrieveExecutor` 经 `HybridRetrieverAdapter` 进入 `backend/internal/milvus/retrieval/hybrid_search.go`；运行实现仍在 `fusion.go`、`dedupe.go`、`reranker.go`。DDD 契约见 `backend/internal/contexts/retrieval/domain/policies.go`、`ports.go`。`RetrieveCoreService` 不是当前 HTTP 主链。

```mermaid
flowchart LR
  A["RetrieveExecutor"] --> B["HybridRetrieverAdapter"] --> C["召回"] --> D["Fusion"] --> E["Dedupe"] --> F["Rerank"]
  G["DDD 策略与端口"] -. "约束/适配" .-> D
```

## 1. 学完这一节你应该能看懂什么

学完这一节，你应该能看懂以下项目内容：

| 能力 | 对应项目文件 |
|---|---|
| 多路结果融合策略（MinMax 归一化与 RRF） | `backend/internal/milvus/retrieval/fusion.go` |
| 融合后去重与路由贡献合并 | `backend/internal/milvus/retrieval/dedupe.go` |
| Rerank 接口定义与 Jaccard 实现 | `backend/internal/milvus/retrieval/reranker.go` |
| Rerank 降级与超时回退 | `backend/internal/milvus/retrieval/reranker.go` 的 `ConfigurableReranker` |
| 标题匹配加权 | `backend/internal/milvus/retrieval/title_boost.go` |
| 分数悬崖截断（Score Cliff Guard） | `backend/internal/milvus/retrieval/topk_policy.go` |
| Rerank 单测（源契约、降级、表格优先） | `backend/internal/milvus/retrieval/reranker_test.go` |
| 混合检索编排（融合→去重→重排的调用顺序） | `backend/internal/milvus/retrieval/hybrid_search.go` |
| Cross-Encoder 重排序任务设计 | `docs/00-计划文档-docs_teach/TASK-002-cross-encoder-rerank.md` |
| RRF 融合算法任务设计 | `docs/00-计划文档-docs_teach/TASK-004-rrf-fusion.md` |

## 2. 先用业务场景讲清楚它为什么存在

假设用户问了一个问题，Dense 和 Sparse 两路召回各自返回了 10 条候选。现在面临三个问题：

```text
问题 1：两路分数不可比
Dense 返回的文档 A，分数 0.95（余弦相似度）。
Sparse 返回的文档 B，分数 12.3（BM25 分数）。
这两个分数根本不在一个量纲上，不能直接比大小。
如果直接按原始分数排序，BM25 的 12.3 会碾压所有 Dense 分数，
导致最终结果几乎全是 Sparse 的文档。

问题 2：同一文档被两路重复命中
文档 C 既被 Dense 召回了（因为语义相近），
又被 Sparse 召回了（因为包含关键词）。
如果不去重，文档 C 会在最终结果里出现两次，
既浪费上下文窗口，又让用户看到重复内容。

问题 3：召回排好了，但不一定准
Dense 按向量相似度排好了序，Sparse 按 BM25 排好了序，
融合后也有了一个统一分数。
但"分数高"不等于"对用户这个问题最相关"。
比如文档 D 分数很高，但它讲的是一个泛泛的概述，
而文档 E 分数稍低，但直接回答了用户的具体问题。
召回阶段的排序是"粗排"，需要一个更精细的"精排"来纠正顺序。
```

这三个问题分别对应三个处理步骤：

| 步骤 | 解决的问题 | 项目文件 |
|---|---|---|
| 融合（Fusion） | 两路分数量纲不同，不能直接比 | `backend/internal/milvus/retrieval/fusion.go` |
| 去重（Dedupe） | 同一文档被多路重复命中 | `backend/internal/milvus/retrieval/dedupe.go` |
| 重排（Rerank） | 召回排序是粗排，需要精排纠正顺序 | `backend/internal/milvus/retrieval/reranker.go` |

如果只有融合没有去重，用户会看到重复内容。如果只有去重没有重排，召回阶段排错的顺序会一直带到最终结果。所以这三步缺一不可，而且必须按"融合 → 去重 → 重排"的顺序执行。

## 3. 先补齐必须懂的基础概念

### 3.1 Fusion（融合）

Fusion（融合）= 把 Dense 和 Sparse 两路结果合并成一个统一排序列表。

难点在于：Dense 分数是向量相似度（比如 0 到 1 的余弦相似度），Sparse 分数是 BM25 分数（可能是 0 到几十），两者量纲不同，不能直接比大小。

本项目实现了两种融合策略：

| 策略 | 代码常量 | 原理 | 适合场景 |
|---|---|---|---|
| MinMax 归一化 | `minmax_v1` | 把每路分数缩放到 0-1，再按权重加权 | 分数区分度好，想保留绝对分数差异 |
| RRF（倒数排名融合） | `rrf_v1` | 不看绝对分数，只看排名，按 `1/(K+rank)` 打分 | 分数区分度差，或不同 route 分数完全不可比 |

### 3.2 RRF（Reciprocal Rank Fusion）

RRF（倒数排名融合）= 一种不看绝对分数、只看排名的融合方法。

公式是：`score = weight * 1/(K + rank)`，其中 `K` 是平滑常数（项目默认 60），`rank` 是文档在某一路的排名。

举个例子：

```text
文档 A 在 Dense 排第 1（rank=1），在 Sparse 没出现。
文档 B 在 Dense 排第 5（rank=5），在 Sparse 排第 2（rank=2）。

用 RRF（K=60）：
文档 A 的 RRF 分数 = 0.7 * 1/(60+1) = 0.01148
文档 B 的 RRF 分数 = 0.7 * 1/(60+5) + 0.3 * 1/(60+2) = 0.01077 + 0.00484 = 0.01561

结果：文档 B 排在文档 A 前面，因为 B 被两路都命中了。
```

RRF 的核心思想是：一个文档如果在多路召回里都排名靠前，它比只在一路排名靠前的文档更值得信赖。

### 3.3 Dedupe（去重）

Dedupe（去重）= 把多路召回里重复命中的同一文档合并成一条。

去重的关键是"怎么判断两条结果是同一文档"。本项目用的去重 key 是：

```text
优先级 1：metadata["document_id"] + metadata["chunk_id"]
优先级 2：metadata["document_id"]
优先级 3：doc.ID
优先级 4：pseudo ID（用 content 兜底）
```

如果同一文档被 Dense 和 Sparse 都命中了，去重后会合并两路的路由贡献信息（`route_contrib`），保留分数更高的一份。

### 3.4 Rerank（重排）

Rerank（重排）= 对融合去重后的候选池，用更精细的方法重新比较和排序。

融合阶段的排序基于"分数"，但分数高不等于最相关。Rerank 会引入额外的信号来纠正顺序。

本项目当前的重排实现是 `JaccardReranker`（Jaccard 相似度重排器），它混合了两个信号：

1. 原始分数（融合后的分数）：权重 0.7
2. 词法匹配分数（query 和文档内容的词重叠度）：权重 0.3

项目还设计了 `ConfigurableReranker`（可配置重排器），支持主重排器超时或出错时自动降级到备用重排器，为未来接入 Cross-Encoder 模型重排留了接口。

### 3.5 Fusion 和 Rerank 的职责区别

这是最容易混淆的概念，用一张表讲清楚：

| 维度 | Fusion（融合） | Rerank（重排） |
|---|---|---|
| 解决什么问题 | 多路分数量纲不同，合并成一个列表 | 合并后的排序不够准，需要精排 |
| 输入 | 多路独立的结果列表（Dense 一组、Sparse 一组） | 一个已合并去重的候选池 |
| 输出 | 统一分数的候选列表 | 重新排序后的候选列表 |
| 比较粒度 | 路由级（Dense vs Sparse 的分数怎么加权） | 文档级（每个文档和 query 的精细相关性） |
| 执行顺序 | 先执行 | 后执行 |
| 代码位置 | `backend/internal/milvus/retrieval/fusion.go` | `backend/internal/milvus/retrieval/reranker.go` |

一句话总结：**融合解决"多路怎么合"，重排解决"合完怎么排"**。

### 3.6 Score Cliff（分数悬崖）

Score Cliff（分数悬崖）= 当排名第一的文档分数远高于后面的文档时，说明后面的文档相关性骤降，应该被截断。

比如：

```text
排名 1: 分数 0.92
排名 2: 分数 0.88
排名 3: 分数 0.41  ← 这里出现"悬崖"，分数突然掉了一半
排名 4: 分数 0.38
```

项目在 `backend/internal/milvus/retrieval/topk_policy.go` 的 `ApplyScoreCliffGuard` 里实现了这个逻辑：当排名第一的文档分数 ≥ 0.55 且 query 是短精确查询时，用 `max(topScore*0.72, topScore-0.18)` 作为截断线，把低于截断线的文档砍掉。

### 3.7 route_contrib（路由贡献）

route_contrib（路由贡献）= 记录一条最终结果分别由哪些路由贡献了多少分。

比如一个文档同时被 Dense 和 Sparse 命中：

```json
{
  "dense": 0.65,
  "sparse": 0.30
}
```

这让后面统计 `DenseContribution`（Dense 贡献数）和 `SparseContribution`（Sparse 贡献数）成为可能，能知道最终结果里有多少条主要来自 Dense、多少条主要来自 Sparse。

## 4. 本项目真实功能链路总览

### 4.1 标准检索流水线全景

```mermaid
flowchart TD
  A[Dense 召回结果] --> F[FuseRouteCandidates 融合]
  B[Sparse 召回结果] --> F
  F --> G[FusedDocument 列表 统一分数]
  G --> D[DeduplicateFusedDocuments 去重]
  D --> H[去重后文档列表]
  H --> T[applyTitleMatchBoost 标题加权]
  T --> R[Reranker.Rerank 重排]
  R --> I[重排后文档列表]
  I --> S[ApplyScoreCliffGuard 分数悬崖截断]
  S --> P[ParentChild 父子回填]
  P --> B2[ApplyTokenBudgetGuard token 预算截断]
  B2 --> C[CitationConsistency 引用一致性检查]
  C --> E[EvidenceGate 证据门禁]
  E --> Z[最终结果]
```

### 4.2 链路 A：融合阶段

```mermaid
flowchart TD
  A["denseDocs 10条"] --> B{"FusionStrategy?"}
  C["sparseDocs 8条"] --> B
  B -->|minmax_v1 默认| D["fuseMinMaxCandidates"]
  B -->|rrf_v1| E["fuseRRFCandidates"]
  D --> D1["每路分数 MinMax 归一化到 0-1"]
  D1 --> D2["归一化分数 * 路由权重"]
  D2 --> D3["排序: 加权分数降序"]
  E --> E1["每路按原始分数排名"]
  E1 --> E2["RRF 分数 = weight * 1/(K + rank)"]
  E2 --> E3["排序: RRF 分数降序"]
  D3 --> F["FusedDocument 列表"]
  E3 --> F
```

融合阶段的入口是 `FuseRouteCandidates`，在 `backend/internal/milvus/retrieval/fusion.go`。它根据 `FusionStrategy` 配置选择 MinMax 或 RRF。

输入是两组独立的文档列表（Dense 一组、Sparse 一组），输出是 `[]*FusedDocument`，每个 `FusedDocument` 带统一分数和路由贡献信息。

### 4.3 链路 B：去重阶段

```mermaid
flowchart TD
  A[FusedDocument 列表 可能含重复] --> B[DeduplicateFusedDocuments]
  B --> C[按 document_id + chunk_id 构建去重 key]
  C --> D{同一 key 出现多次?}
  D -->|是| E[合并 route_contrib / route_raw_scores / route_ranks]
  E --> F[保留分数更高的一份]
  D -->|否| G[直接保留]
  F --> H[removeContainedSectionDuplicates 表格子段去重]
  G --> H
  H --> I[按分数降序排序]
  I --> J[去重后文档列表]
```

去重阶段的入口是 `DeduplicateFusedDocuments`，在 `backend/internal/milvus/retrieval/dedupe.go`。

### 4.4 链路 C：重排阶段

```mermaid
flowchart TD
  A[去重 + 标题加权后的文档列表] --> B[HybridRetriever 调用 Reranker.Rerank]
  B --> C{Reranker 类型?}
  C -->|ConfigurableReranker| D[先跑 primary 重排器]
  D --> E{primary 成功?}
  E -->|成功| F[返回 primary 结果]
  E -->|超时/出错| G[降级到 fallback 重排器]
  G --> H[标记 Fallback=true, Reason=timeout/error]
  C -->|JaccardReranker 直接| I[计算 query 和每篇文档的词法匹配分]
  I --> J[finalScore = 原始分×0.7 + 词法分×0.3]
  J --> K[按 finalScore 降序排序]
  K --> L[截断到 TopK]
  F --> M[重排后文档列表]
  H --> M
  L --> M
```

重排阶段的入口在 `backend/internal/milvus/retrieval/hybrid_search.go` 的 `SearchWithRequestAndMetrics` 里，调用 `h.reranker.Rerank(ctx, req.OriginalQuery, merged)`。

## 5. 本项目核心代码精读

### 5.1 融合：`fuseMinMaxCandidates`

文件：`backend/internal/milvus/retrieval/fusion.go`

这段代码解决的问题是：Dense 分数（向量相似度）和 Sparse 分数（BM25）量纲不同，怎么合并成一个统一排序列表。

```go
// fuseMinMaxCandidates 用 MinMax 归一化策略融合 Dense 和 Sparse 两路候选。
// 输入：两路各自的文档列表和融合配置；输出：带统一分数的 FusedDocument 列表。
// 核心思路：每路分数先按 (score-min)/(max-min) 缩放到 0-1，再乘以路由权重，让两路分数可直接比较。
func fuseMinMaxCandidates(denseDocs, sparseDocs []*schema.Document, cfg FusionConfig) []*FusedDocument {
	// 先归一化权重配置：补齐默认值并保证 DenseWeight+SparseWeight=1，避免加权后分数膨胀。
	cfg = normalizeFusionConfig(cfg)
	// 把 Dense / Sparse 两路打包成统一结构，循环处理时无需为每路写重复代码。
	inputs := []struct {
		route  string
		weight float64
		docs   []*schema.Document
	}{
		{route: routeDense, weight: cfg.DenseWeight, docs: denseDocs},
		{route: routeSparse, weight: cfg.SparseWeight, docs: sparseDocs},
	}

	// 预分配容量，两路文档总数就是融合结果的上限。
	results := make([]*FusedDocument, 0, len(denseDocs)+len(sparseDocs))
	for _, input := range inputs {
		// 第一步：收集该路所有文档的原始分数，用于后面算 min/max。
		rawScores := collectRouteScores(input.docs, input.route)
		// 第二步：算出该路分数的 min 和 max，作为归一化的基准。
		stats := buildScoreStats(rawScores)
		for _, doc := range input.docs {
			// 防御性检查：跳过空指针，避免后续读取元数据时 panic。
			if doc == nil {
				continue
			}
			// 构建去重 key（document_id:chunk_id），空 key 说明文档元数据缺失，无法参与融合。
			key := buildDedupeKey(doc)
			if key == "" {
				continue
			}

			// 第三步：读取该文档在本路的原始分数，再归一化到 0-1。
			rawScore := readRouteScore(doc, input.route)
			normalizedScore := normalizeRouteScore(rawScore, stats)
			// 归一化分数乘以路由权重，得到统一分数，两路结果可直接比大小。
			weightedScore := normalizedScore * input.weight
```

这段代码对每路做三件事：

1. `collectRouteScores`：收集该路所有文档的原始分数。
2. `buildScoreStats`：算出该路分数的 min 和 max。
3. `normalizeRouteScore`：把每个分数缩放到 0-1：`(score - min) / (max - min)`。

归一化后乘以路由权重（默认 Dense 0.7、Sparse 0.3），得到统一分数。这样两路结果就可以直接比较了。

归一化函数的实现：

```go
// normalizeRouteScore 把单个分数按 MinMax 方式缩放到 0-1。
// 输入：原始分数和该路分数的 min/max 统计；输出：0-1 之间的归一化分数。
// 特殊处理 max<=min 的情况，避免除零。
func normalizeRouteScore(score float64, stats scoreStats) float64 {
	// 边界处理：当该路所有文档分数相同（max==min）时，除法会除零。
	// 此时归一化无意义，直接按"有分数给 1、无分数给 0"返回。
	if stats.max <= stats.min {
		if score <= 0 {
			return 0
		}
		return 1
	}
	// 标准 MinMax 归一化：(score - min) / (max - min)。
	normalized := (score - stats.min) / (stats.max - stats.min)
	// 防御性钳位：浮点误差可能导致结果略超 0-1 范围，强制钳位保证安全。
	if normalized < 0 {
		return 0
	}
	if normalized > 1 {
		return 1
	}
	return normalized
}
```

注意 `stats.max <= stats.min` 的边界处理：如果该路所有文档分数相同（比如 Sparse 只命中一个文档），归一化没有意义，直接返回 1（有分数）或 0（无分数），避免除零。

### 5.2 融合：`fuseRRFCandidates`

文件：`backend/internal/milvus/retrieval/fusion.go`

RRF 不看绝对分数，只看排名：

```go
// fuseRRFCandidates 用 RRF（倒数排名融合）策略合并 Dense 和 Sparse 两路候选。
// 输入：两路文档列表和 RRF 配置；输出：带统一 RRF 分数的 FusedDocument 列表。
// 核心思路：不看绝对分数，只看排名，用 weight * 1/(K+rank) 计算分数，适合分数量纲完全不可比的场景。
func fuseRRFCandidates(denseDocs, sparseDocs []*schema.Document, cfg FusionConfig) []*FusedDocument {
	// 归一化 RRF 配置：补齐默认 K=60 和默认权重。
	cfg = normalizeRRFConfig(cfg)
	// 把 Dense / Sparse 两路打包成统一结构，和 MinMax 策略保持一致的循环结构。
	inputs := []struct {
		route  string
		weight float64
		docs   []*schema.Document
	}{
		{route: routeDense, weight: cfg.RRFDenseWeight, docs: denseDocs},
		{route: routeSparse, weight: cfg.RRFSparseWeight, docs: sparseDocs},
	}

	results := make([]*FusedDocument, 0, len(denseDocs)+len(sparseDocs))
	for _, input := range inputs {
		// 复制一份文档切片再排序，避免修改调用方传入的原始切片。
		rankedDocs := append([]*schema.Document(nil), input.docs...)
		// 按原始分数降序排序得到排名；RRF 只看排名不看绝对分数。
		sort.SliceStable(rankedDocs, func(i, j int) bool {
			left := readRouteScore(rankedDocs[i], input.route)
			right := readRouteScore(rankedDocs[j], input.route)
			// 分数近似相等时按去重 key 排序，保证结果稳定可复现。
			if nearlyEqual(left, right) {
				return buildDedupeKey(rankedDocs[i]) < buildDedupeKey(rankedDocs[j])
			}
			return left > right
		})
		for idx, doc := range rankedDocs {
			// 读取原始分数仅用于记录到元数据，RRF 分数本身不依赖绝对分数。
			rawScore := readRouteScore(doc, input.route)
			// 排名从 1 开始（idx 从 0 开始，所以 +1）。
			routeRank := idx + 1
			// RRF 公式：分数 = 权重 × 1/(K+rank)。K=60 是平滑常数，值越大不同排名间分差越小。
			rrfScore := input.weight * (1.0 / float64(cfg.RRFK+routeRank))
```

RRF 先按原始分数排序得到排名（`routeRank = idx + 1`），再用 `1/(K+rank)` 计算分数。`K=60` 是平滑常数，值越大，不同排名之间的分数差异越小。

分数相同时按 `buildDedupeKey` 排序，保证结果稳定可复现。

### 5.3 去重：`DeduplicateFusedDocuments`

文件：`backend/internal/milvus/retrieval/dedupe.go`

这段代码解决的问题是：同一文档被 Dense 和 Sparse 两路命中后，在融合列表里出现两次，需要合并成一条。

```go
// DeduplicateFusedDocuments 按去重 key 合并多路重复命中的文档，保留分数最高的一份并合并路由贡献。
// 输入：融合后的 FusedDocument 列表（可能含重复）；输出：去重后的 schema.Document 列表。
func DeduplicateFusedDocuments(candidates []*FusedDocument) []*schema.Document {
	// 防御性检查：空列表直接返回空切片，避免后续逻辑处理空集合。
	if len(candidates) == 0 {
		return []*schema.Document{}
	}

	// dedupedItem 是去重过程中暂存单条文档所有信息的内部结构。
	type dedupedItem struct {
		key            string            // 去重 key（document_id:chunk_id 等）
		doc            *schema.Document  // 文档对象（克隆后的，不修改原对象）
		score          float64           // 融合后的统一分数
		primaryRoute   string            // 主要来源路由（dense 或 sparse）
		fusionStrategy string            // 使用的融合策略（minmax_v1 或 rrf_v1）
		contrib        map[string]float64 // 各路由贡献分，如 {dense:0.65, sparse:0.30}
		rawScores      map[string]float64 // 各路由原始分数
		routeRanks     map[string]int    // 各路由排名（RRF 专用）
		rrfContrib     map[string]float64 // 各路由 RRF 贡献分
	}

	// 用 map 按 key 去重，value 指向当前最优（分数最高）的那条。
	bestByKey := make(map[string]*dedupedItem, len(candidates))
	for _, candidate := range candidates {
		// 防御性检查：跳过空候选或缺少文档/key 的无效项。
		if candidate == nil || candidate.Doc == nil || candidate.Key == "" {
			continue
		}

		existing, ok := bestByKey[candidate.Key]
		if !ok {
			// 第一次遇到此 key：克隆文档并存入所有信息，作为该 key 的当前最优。
			bestByKey[candidate.Key] = &dedupedItem{
				key:            candidate.Key,
				doc:            cloneDocumentWithMetadata(candidate.Doc),
				score:          candidate.Score,
				primaryRoute:   candidate.PrimaryRoute,
				fusionStrategy: candidate.FusionStrategy,
				contrib:        copyFloatMap(candidate.RouteContrib),
				rawScores:      copyFloatMap(candidate.RouteRawScores),
				routeRanks:     copyIntMap(candidate.RouteRanks),
				rrfContrib:     copyFloatMap(candidate.RouteRRFContrib),
			}
			continue
		}

		// 再次遇到同一 key：合并两路的路由贡献信息（取较大值而非累加，避免分数膨胀）。
		mergeFloatMaps(existing.contrib, candidate.RouteContrib)
		mergeFloatMaps(existing.rawScores, candidate.RouteRawScores)
		// 排名取较小值（排名数字越小越靠前越优）。
		mergeIntMaps(existing.routeRanks, candidate.RouteRanks)
		mergeFloatMaps(existing.rrfContrib, candidate.RouteRRFContrib)

		// 比较分数：新候选分数更高则替换文档和分数；分数相等时按 key 排序保持稳定可复现。
		if candidate.Score > existing.score || (nearlyEqual(candidate.Score, existing.score) && candidate.Key < existing.key) {
			existing.doc = cloneDocumentWithMetadata(candidate.Doc)
			existing.score = candidate.Score
			existing.primaryRoute = candidate.PrimaryRoute
			existing.fusionStrategy = candidate.FusionStrategy
		}
	}
```

去重逻辑分两步：

1. **第一次遇到某 key**：直接存入 `bestByKey`，保留该候选的文档、分数、路由贡献。
2. **再次遇到同一 key**：合并路由贡献信息（`mergeFloatMaps` / `mergeIntMaps`），然后比较分数。如果新候选分数更高，替换文档和分数；如果分数相同，按 key 排序保持稳定。

`mergeFloatMaps` 的实现是取较大值：

```go
// mergeFloatMaps 把 input 里的值合并到 target，取较大值而非累加。
// 输入：目标 map 和来源 map；因为融合阶段已经按权重加权过，再累加会导致分数膨胀。
func mergeFloatMaps(target, input map[string]float64) {
	// 防御性检查：target 为空或 input 为空时无需操作。
	if target == nil || len(input) == 0 {
		return
	}
	for key, value := range input {
		// 取较大值：保留两路中分数更高的那份贡献，不重复计算。
		if value > target[key] {
			target[key] = value
		}
	}
}
```

这意味着如果 Dense 给了 0.65、Sparse 给了 0.30，`route_contrib` 会记成 `{dense: 0.65, sparse: 0.30}`，而不是加起来。

### 5.4 重排：`JaccardReranker.Rerank`

文件：`backend/internal/milvus/retrieval/reranker.go`

这段代码解决的问题是：融合去重后的排序基于"分数"，但分数高不等于最相关，需要用词法匹配信号来纠正顺序。

```go
// Rerank 对融合去重后的候选文档做词法匹配重排，混合原始分数和词法匹配分。
// 输入：上下文、query 文本、候选文档列表；输出：重排后的文档列表和可观测元数据。
func (r *JaccardReranker) Rerank(ctx context.Context, query string, docs []*schema.Document) (*RerankResult, error) {
	// 记录重排起始时间，用于计算延迟。
	start := time.Now()
	// 防御性检查：候选为空时直接返回空结果，不报错（空候选不是错误）。
	if len(docs) == 0 {
		return &RerankResult{
			Documents:  []*schema.Document{},
			Model:      r.config.ModelName,
			Version:    r.config.Version,
			Latency:    time.Since(start),
			CandidateN: 0,
		}, nil
	}

	// 把 query 切成 token 集合，后面和每个文档做词法匹配。
	queryTokens := tokenize(query)
	type scoredDoc struct {
		doc   *schema.Document
		score float64
	}

	scoredDocs := make([]scoredDoc, 0, len(docs))
	// 记录重排前每条文档的排名（按入参顺序），用于事后对比重排前后名次变化。
	preRanks := make(map[string]int, len(docs))
	for idx, doc := range docs {
		if doc != nil {
			preRanks[doc.ID] = idx + 1
		}
	}
	for _, doc := range docs {
		// 把文档内容切成 token 集合，计算和 query 的词法匹配分。
		contentTokens := tokenize(doc.Content)
		lexicalScore := calculateLexicalRerankScore(queryTokens, contentTokens)

		// 读取融合后的原始分数；如果缺失（<=0），给个中性默认值 0.5，避免词法分权重被放大。
		originalScore := readDocScore(doc)
		if originalScore <= 0 {
			originalScore = 0.5
		}

		// 重排公式：最终分 = 原始分×权重 + 词法分×(1-权重)。默认权重 0.7，即原始分占 70%。
		finalScore := (originalScore * r.config.OriginalScoreWeight) + (lexicalScore * (1 - r.config.OriginalScoreWeight))
```

重排公式是：

```text
finalScore = 原始分数 × 0.7 + 词法匹配分 × 0.3
```

词法匹配分由 `calculateLexicalRerankScore` 计算，它取 Jaccard 相似度和 query 覆盖率的较大值：

```go
// calculateLexicalRerankScore 计算 query 和文档内容的词法匹配分。
// 输入：query 的 token 集合和文档内容的 token 集合；输出：0-1 之间的匹配分。
// 取 Jaccard 相似度和 query 覆盖率的较大值，保证 query 词全覆盖时即使文档很长也能拿高分。
func calculateLexicalRerankScore(queryTokens, contentTokens map[string]struct{}) float64 {
	// Jaccard 相似度：交集/并集，对长文档不利（分母大）。
	jaccardScore := calculateJaccardSimilarity(queryTokens, contentTokens)
	// Query 覆盖率：query 里有几个词出现在文档里，占 query 总词数的比例。
	coverageScore := calculateQueryCoverage(queryTokens, contentTokens)
	// 取较大值：如果 query 词全部命中（覆盖率=1），即使文档很长导致 Jaccard 很低，也应给高分。
	if coverageScore > jaccardScore {
		return coverageScore
	}
	return jaccardScore
}
```

- **Jaccard 相似度**：query 词集和文档词集的交集除以并集。
- **Query 覆盖率**：query 里有几个词出现在文档里，占 query 总词数的比例。

取较大值是因为：如果 query 的词全部出现在文档里（覆盖率=1），即使文档很长导致 Jaccard 很低，也应该给高分。

重排后还会标注丰富的元数据：

```go
// annotateRerankMetadata 给文档标注重排相关的元数据，供 Debug Trace 排障使用。
// 输入：文档、重排分数、模型版本、延迟、重排前后排名；这些字段写入 doc.MetaData。
func annotateRerankMetadata(doc *schema.Document, score float64, version string, latencyMS int64, preRank, postRank int) {
	// 防御性检查：空文档无法标注。
	if doc == nil {
		return
	}
	// 防御性检查：确保 MetaData 已初始化，避免写入 nil map panic。
	if doc.MetaData == nil {
		doc.MetaData = make(map[string]interface{})
	}

	// 读取重排前的原始分数，用于计算 score_delta。
	originalScore := readDocScore(doc)
	// 以下字段供 Debug Trace 使用，能追踪每条文档在重排阶段的变化轨迹。
	doc.MetaData["rerank_score"] = score                // 重排后最终分数
	doc.MetaData["rerank_version"] = version            // 重排器版本，区分不同算法
	doc.MetaData["rerank_latency_ms"] = latencyMS       // 重排耗时（毫秒）
	doc.MetaData["pre_rerank_rank"] = preRank           // 重排前排名
	doc.MetaData["post_rerank_rank"] = postRank         // 重排后排名
	doc.MetaData["original_score"] = originalScore      // 重排前原始分数
	doc.MetaData["score_delta"] = score - originalScore // 分数变化量，正值=提分，负值=降分
```

`pre_rerank_rank` 和 `post_rerank_rank` 让你能看到每条文档在重排前后的排名变化，`score_delta` 能看到分数调整幅度。这些字段在 Debug Trace 里非常有用。

### 5.5 重排降级：`ConfigurableReranker`

文件：`backend/internal/milvus/retrieval/reranker.go`

这段代码解决的问题是：如果未来接入了 Cross-Encoder 模型重排，模型可能超时或出错，不能让重排失败拖垮整个检索链路。

```go
// Rerank 先跑主重排器，超时或出错时自动降级到备用重排器，保证重排失败不拖垮整个检索链路。
// 输入：上下文、query、候选文档；输出：重排结果（可能带 Fallback=true 标记）。
func (r *ConfigurableReranker) Rerank(ctx context.Context, query string, docs []*schema.Document) (*RerankResult, error) {
	// 防御性检查：候选为空时直接返回空结果，不报错（空候选不是错误）。
	if len(docs) == 0 {
		return &RerankResult{
			Documents:  []*schema.Document{},
			Model:      r.modelName,
			Version:    r.modelName,
			CandidateN: 0,
		}, nil
	}

	// 降级第一层：主重排器未配置（primary==nil）。
	if r.primary == nil {
		// 主备都没有则报错，说明重排器根本没初始化。
		if r.fallback == nil {
			return nil, fmt.Errorf("reranker is not configured")
		}
		// 只有备用重排器时，直接用备用，并标记降级原因。
		result, err := r.fallback.Rerank(ctx, query, docs)
		if err != nil {
			return nil, err
		}
		result.Fallback = true
		if strings.TrimSpace(result.Reason) == "" {
			result.Reason = "primary_unavailable"
		}
		return result, nil
	}

	// 降级第二层：主重排器已配置，给它设一个超时上下文。
	runCtx := ctx
	var cancel context.CancelFunc
	if r.timeout > 0 {
		// 用 WithTimeout 控制主重排器最长执行时间，超时后 runCtx 会触发 DeadlineExceeded。
		runCtx, cancel = context.WithTimeout(ctx, r.timeout)
		defer cancel()
	}

	// 先尝试主重排器（未来可能是 Cross-Encoder 模型）。
	result, err := r.primary.Rerank(runCtx, query, docs)
	if err == nil {
		// 主重排器成功，直接返回，不标记降级。
		return result, nil
	}

	// 主重排器失败且没有备用，直接返回错误。
	if r.fallback == nil {
		return nil, err
	}

	// 降级第三层：主重排器超时或出错，降级到备用重排器（Jaccard）。
	// 注意这里用原始 ctx 而非 runCtx，避免主重排器的超时影响备用重排器。
	fallbackResult, fallbackErr := r.fallback(ctx, query, docs)
	if fallbackErr != nil {
		// 主备都失败，把两个错误都返回，方便排障。
		return nil, fmt.Errorf("primary rerank failed: %w; fallback rerank failed: %v", err, fallbackErr)
	}
	// 标记降级并记录原因（timeout/canceled/error），线上排障能快速定位。
	fallbackResult.Fallback = true
	fallbackResult.Reason = classifyRerankFallbackReason(runCtx, err)
	return fallbackResult, nil
}
```

降级逻辑分三层：

1. **主重排器为 nil**：直接用备用重排器，标记 `Fallback=true`、`Reason="primary_unavailable"`。
2. **主重排器超时**：`context.WithTimeout` 控制超时，超时后 `ctx.Err() == context.DeadlineExceeded`，降级到备用。
3. **主重排器出错**：降级到备用，`Reason` 标记为 `"error"`。

`classifyRerankFallbackReason` 区分超时、取消和普通错误：

```go
// classifyRerankFallbackReason 根据上下文错误类型判断降级原因，返回可读的字符串标签。
// 输入：带超时的上下文和主重排器的错误；输出："timeout"/"canceled"/"error"/""。
func classifyRerankFallbackReason(ctx context.Context, err error) string {
	// 没有错误说明没发生降级，返回空字符串。
	if err == nil {
		return ""
	}
	// 上下文超时（DeadlineExceeded）：主重排器执行时间超过配置的 timeout。
	if ctx != nil && ctx.Err() == context.DeadlineExceeded {
		return "timeout"
	}
	// 上下文被取消（Canceled）：上游主动取消了请求。
	if ctx != nil && ctx.Err() == context.Canceled {
		return "canceled"
	}
	// 其他错误统一标记为 error。
	return "error"
}
```

这让线上排障时能快速判断"重排降级是因为模型超时还是模型报错"。

### 5.6 标题加权：`applyTitleMatchBoost`

文件：`backend/internal/milvus/retrieval/title_boost.go`

这段代码解决的问题是：当 query 是短精确查询（比如 "GMP 调度模型"）且文档的标题恰好匹配时，应该给这个文档加分。

```go
// applyTitleMatchBoost 对短精确查询且标题匹配的文档做加分，在重排之前执行（粗调分数）。
// 输入：query 文本和候选文档列表；输出：加分并重新排序后的文档列表。
func applyTitleMatchBoost(query string, docs []*schema.Document) []*schema.Document {
	// 前置条件 1：文档数 <= 1 时无需加权排序，直接返回。
	if len(docs) <= 1 {
		return docs
	}
	// 归一化 query（去空格标点转小写），用于和标题做匹配。
	normalizedQuery := normalizeTitleMatchText(query)
	// 前置条件 2：query 归一化后不足 3 个字符，太短不触发加权，避免误匹配。
	if len([]rune(normalizedQuery)) < 3 {
		return docs
	}
	// 前置条件 3：只有短精确查询（<=12 字符且 <=3 个词）才触发，长查询不触发避免误加权。
	if !isShortPreciseQuery(query) {
		return docs
	}

	// 遍历每个文档，计算标题匹配加分并写入元数据。
	for _, doc := range docs {
		boost, reason := computeTitleMatchBoost(normalizedQuery, doc)
		// boost<=0 说明标题不匹配，跳过该文档。
		if boost <= 0 {
			continue
		}
		applyTitleBoostMetadata(doc, boost, reason)
	}

	// 加分后按分数降序重新排序；分数相等时按去重 key 排序保证稳定可复现。
	sort.SliceStable(docs, func(i, j int) bool {
		left := readDocScore(docs[i])
		right := readDocScore(docs[j])
		if nearlyEqual(left, right) {
			return buildDedupeKey(docs[i]) < buildDedupeKey(docs[j])
		}
		return left > right
	})
	return docs
}
```

加权分档：

| 匹配类型 | 加分 | 含义 |
|---|---|---|
| `section_title_exact` | 0.40 | 文档标题和 query 完全一致 |
| `hierarchy_path_exact` | 0.40 | 文档层级路径和 query 完全一致 |
| `hierarchy_path_contains` | 0.35 | 层级路径包含 query |
| `section_title_contains` | 0.30 | 文档标题包含 query |

注意三个前置条件：文档数 > 1、query 归一化后 ≥ 3 字符、query 是短精确查询（≤ 12 字符且 ≤ 3 个词）。这避免了长 query 误触发标题加权。

标题加权在重排**之前**执行（在 `hybrid_search.go` 里 `applyTitleMatchBoost` 在 `Rerank` 之前调用），因为标题加权是"锦上添花"的粗调，重排才是"精调"。

## 6. 专业字段和设计细节拆解

### 6.1 `FusedDocument` 的字段含义

`FusedDocument` 是融合阶段的输出结构，在 `backend/internal/milvus/retrieval/fusion.go` 定义：

| 字段 | 含义 |
|---|---|
| `Doc` | 原始文档（克隆后的，不修改原对象） |
| `Key` | 去重 key（`document_id:chunk_id`） |
| `Score` | 融合后的统一分数 |
| `PrimaryRoute` | 主要来源路由（`dense` 或 `sparse`） |
| `FusionStrategy` | 使用的融合策略（`minmax_v1` 或 `rrf_v1`） |
| `RouteContrib` | 各路由的贡献分 map，如 `{dense: 0.65, sparse: 0.30}` |
| `RouteRawScores` | 各路由的原始分数 map |
| `RouteRanks` | 各路由的排名 map（RRF 专用） |
| `RouteRRFContrib` | 各路由的 RRF 贡献分 map |
| `Contributions` | 详细的贡献分解列表 |
| `SourceCollection` | 来源 Collection 名 |

### 6.2 `normalizeFusionConfig` 权重归一化

```go
// normalizeFusionConfig 归一化 MinMax 融合的权重配置，补齐默认值并保证两路权重之和为 1。
// 输入：可能不完整的 FusionConfig；输出：权重合法的 FusionConfig。
func normalizeFusionConfig(cfg FusionConfig) FusionConfig {
	// Dense 权重缺失或非法时用默认值 0.7。
	if cfg.DenseWeight <= 0 {
		cfg.DenseWeight = 0.7
	}
	// Sparse 权重缺失或非法时用默认值 0.3。
	if cfg.SparseWeight <= 0 {
		cfg.SparseWeight = 0.3
	}
	total := cfg.DenseWeight + cfg.SparseWeight
	// 防御性检查：两路权重都为 0 时返回硬编码默认值，避免下面除零。
	if total <= 0 {
		return FusionConfig{DenseWeight: 0.7, SparseWeight: 0.3}
	}
	// 归一化：即使用户配了 7:3 也会变成 0.7:0.3，保证加权后分数不超合理范围。
	cfg.DenseWeight = cfg.DenseWeight / total
	cfg.SparseWeight = cfg.SparseWeight / total
	return cfg
}
```

即使用户配了 `DenseWeight=7, SparseWeight=3`，也会被归一化成 `0.7, 0.3`。这保证加权后分数不会超出合理范围。

### 6.3 `RRFK = 60` 为什么是这个值

`RRFK` 是 RRF 公式里的平滑常数。`K` 越大，不同排名之间的分数差异越小。

`K=60` 是 RRF 论文里的推荐值，也是工业界常用值。项目在 `NewHybridRetriever` 里设置了默认值：

```go
	// RRFK 是 RRF 公式的平滑常数，<=0 时用论文推荐默认值 60。
	// K 越大不同排名间分差越小，60 是 RRF 论文和工业界的常用值。
	if config.RRFK <= 0 {
		config.RRFK = 60
	}
```

### 6.4 `OriginalScoreWeight = 0.7` 的含义

在 `JaccardReranker` 里，`OriginalScoreWeight = 0.7` 表示重排分数里 70% 来自融合后的原始分数，30% 来自词法匹配分。

这个权重设计的意图是：融合分数已经包含了 Dense 和 Sparse 的信号，是主要依据；词法匹配是补充信号，用来纠正"分数高但词不匹配"的情况。

### 6.5 `removeContainedSectionDuplicates` 表格子段去重

在 `backend/internal/milvus/retrieval/dedupe.go` 里，去重后还有一个额外的 `removeContainedSectionDuplicates` 步骤：

```go
// removeContainedSectionDuplicates 做表格子段去重：
// 如果表格 chunk 和普通文本 chunk 来自同一文档，且普通 chunk 内容是表格内容的子集，
// 去掉普通 chunk 保留信息更完整的表格 chunk，避免给 LLM 重复内容浪费上下文窗口。
out = removeContainedSectionDuplicates(out)
```

它解决的问题是：如果一个表格 chunk 和一个普通文本 chunk 来自同一文档，且普通文本 chunk 的内容是表格内容的子集，应该去掉普通文本 chunk，保留信息更完整的表格 chunk。

判断逻辑是：如果表格 chunk 有 `child_start_offset` / `child_end_offset`，且普通 chunk 的范围包含表格范围，或者普通 chunk 的内容和表格内容有 ≥ 4 个 token 重叠，就去掉普通 chunk。

### 6.6 `pre_rerank_rank` 和 `post_rerank_rank`

重排后每条文档都会标注这两个字段：

| 字段 | 含义 |
|---|---|
| `pre_rerank_rank` | 重排前的排名 |
| `post_rerank_rank` | 重排后的排名 |

如果 `pre_rerank_rank=5` 但 `post_rerank_rank=1`，说明重排把第 5 名提到了第 1 名。这在 Debug Trace 里非常有用，能直观看到重排的效果。

### 6.7 `score_delta` 分数变化量

```go
// score_delta 记录重排后分数减去重排前分数的差值：正值=重排提分，负值=重排降分。
// 配合 pre_rerank_rank 和 post_rerank_rank 能完整追踪一条文档在重排阶段的变化轨迹。
doc.MetaData["score_delta"] = score - originalScore
```

`score_delta` 是重排后分数减去重排前分数。正值表示重排提分了，负值表示降分了。配合 `pre_rerank_rank` 和 `post_rerank_rank`，能完整追踪一条文档在重排阶段的变化轨迹。

## 7. 当时 AI 为什么可能会这样设计

### 7.1 为什么融合默认用 MinMax 而不是 RRF

MinMax 归一化保留了绝对分数差异信息：一个 Dense 分数 0.95 的文档比 0.60 的文档明显更相关，归一化后差异仍在。

RRF 只看排名，不看分数差异：排名第 1 和第 2 的文档，即使分数差很大，RRF 给的分差也很小。

在项目早期，Dense 分数的区分度通常还不错，MinMax 能利用这个信息。RRF 更适合分数区分度差、或者不同 route 分数完全不可比的场景。

项目两种策略都实现了，默认用 `minmax_v1`，可以通过配置切换到 `rrf_v1`，方便后续用评测对比。

### 7.2 为什么去重时合并路由贡献而不是只保留一个

因为最终结果的 `route_contrib` 要回答"这条结果是被 Dense 还是 Sparse 召回的，各贡献了多少"。如果只保留一个路由的信息，就无法知道这条结果是否被两路同时命中。

`mergeFloatMaps` 取较大值而不是累加，是因为融合阶段已经按权重加权过了，再累加会导致分数膨胀。

### 7.3 为什么 Rerank 放在融合去重之后而不是各路内部

因为 Rerank 的目标是对"统一候选池"重新比较。如果在各 route 内部先 Rerank：

1. Dense 内部得到一个排序。
2. Sparse 内部得到一个排序。
3. 但两者之间仍然没有统一比较标准。

所以正确顺序是：先多路召回 → 再统一融合 → 再去重 → 再统一 Rerank → 最后截断。这正是标准混合检索流水线的核心次序。

### 7.4 为什么 Rerank 要做降级设计

因为重排不是检索的必需环节（没有重排，融合去重后的结果也能用），但重排失败不应该拖垮整个检索链路。

`ConfigurableReranker` 的设计让主重排器（未来可能是 Cross-Encoder 模型）超时或出错时，自动降级到 Jaccard 备用重排器。这样即使模型服务挂了，检索仍然能返回结果，只是排序精度降低。

### 7.5 为什么标题加权在重排之前

因为标题加权是"加分"操作（`boost` 叠加到原始分数上），而重排是"重新计算分数"操作。如果重排在前、标题加权在后，重排已经按词法匹配重排过了，标题加权再改分会导致排序混乱。

正确顺序是：先标题加权（粗调分数）→ 再重排（精调排序）。重排时会读取已经加权后的分数作为 `originalScore`。

### 7.6 为什么 `tokenize` 要处理中文二元组

在 `JaccardReranker` 的 `tokenize` 函数里，对中文做了二元组处理：

```go
case unicode.Is(unicode.Han, r):
    // 遇到汉字：先把之前累积的英文/数字 token 落盘，因为汉字和英文的分词逻辑不同。
    flush()
    // 单字也作为一个 token（如"调"），保证单字级别的匹配能力。
    token := strings.ToLower(string(r))
    tokens[token] = struct{}{}
    if previousHan != 0 {
        // 中文二元组：把前一个汉字和当前汉字组成一个 token（如"调度"）。
        // 因为中文没有空格分词，单字太宽泛（"调度"和"调节"共用"调"字），二元组让匹配更精确。
        tokens[strings.ToLower(string([]rune{previousHan, r}))] = struct{}{}
    }
    // 记住当前汉字，供下一个汉字组成二元组。
    previousHan = r
```

因为中文不像英文那样有天然空格分词，单字匹配太宽泛（"调度" 的 "调" 和 "调节" 的 "调" 是同一个字），所以加了二元组（"调度" 作为一个整体 token），让词法匹配更精确。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

### 8.1 让 AI 先读懂当前实现

```text
请你先阅读当前项目里的融合、去重、重排相关代码。请先不要改代码。

重点文件包括但不限于：
1. backend/internal/milvus/retrieval/fusion.go（融合策略 MinMax 和 RRF）
2. backend/internal/milvus/retrieval/dedupe.go（去重与路由贡献合并）
3. backend/internal/milvus/retrieval/reranker.go（Rerank 接口与 Jaccard 实现）
4. backend/internal/milvus/retrieval/title_boost.go（标题加权）
5. backend/internal/milvus/retrieval/topk_policy.go（分数悬崖截断）
6. backend/internal/milvus/retrieval/hybrid_search.go（编排：融合→去重→重排的调用顺序）

请输出：
1. 融合阶段 MinMax 和 RRF 两种策略的输入输出和区别。
2. 去重时 route_contrib 是怎么合并的，为什么取较大值而不是累加。
3. Rerank 的公式是什么，OriginalScoreWeight 和词法匹配各占多少。
4. ConfigurableReranker 的降级逻辑，什么情况下会降级。
5. 标题加权为什么在重排之前执行。
6. ApplyScoreCliffGuard 在什么条件下触发，截断线怎么算。
7. 你认为最容易出问题的地方。
```

### 8.2 让 AI 设计融合策略调优方案

```text
我想在当前项目中对比 MinMax 和 RRF 两种融合策略的效果。

请先基于现有 fusion.go 设计对比方案，不要直接写代码。

要求：
1. 先说明两种策略当前默认参数（DenseWeight、SparseWeight、RRFK）。
2. 设计一组对照实验：只切换 FusionStrategy，其他参数不变。
3. 说明需要观察哪些指标（Recall@K、MRR、nDCG、P95）。
4. 说明如何用项目的评测框架跑对比。
5. 说明切换策略后可能导致什么副作用。
6. 输出需要修改的配置、测试点、回滚方案。
```

### 8.3 让 AI 扩展 Cross-Encoder 重排

```text
我想在当前项目的 Rerank 层接入 Cross-Encoder 模型重排，替代当前的 JaccardReranker。

请先基于现有 reranker.go 的 ConfigurableReranker 和 Reranker 接口设计扩展方案，不要直接写代码。

要求：
1. 不破坏现有 Reranker 接口定义。
2. 新的 Cross-Encoder 重排器必须实现 Reranker 接口。
3. 必须作为 ConfigurableReranker 的 primary，JaccardReranker 作为 fallback。
4. 必须设置超时时间，超时后降级到 Jaccard。
5. 必须标注 rerank_model、rerank_version、rerank_latency_ms、fallback 等元数据。
6. 必须有 feature flag 控制是否启用 Cross-Encoder。
7. 输出需要修改的文件、关键函数、测试点、回滚方案。
```

### 8.4 让 AI 审查融合去重重排链路的安全性

```text
请审查当前项目的融合、去重、重排链路是否存在以下风险：

1. MinMax 归一化在 max <= min 时是否正确处理（不会除零）。
2. RRF 在某路为空列表时是否正确处理。
3. 去重 key 在文档没有 document_id 时是否稳定（pseudo ID 兜底）。
4. route_contrib 合并时是否可能丢失某路的贡献信息。
5. JaccardReranker 在 query 或文档内容为空时是否会 panic。
6. ConfigurableReranker 降级时是否正确标记 Fallback 和 Reason。
7. 标题加权的 boost 上限是否正确（不超过 1）。
8. ApplyScoreCliffGuard 是否只在短精确查询时触发。

请按"风险点、当前代码是否已处理、建议补充测试"三列输出。
```

### 8.5 让 AI 补测试

```text
请为当前项目的融合、去重、重排链路补充测试。

要求覆盖：
1. MinMax 融合：归一化后分数在 0-1 范围内，加权后排序正确。
2. RRF 融合：两路都命中的文档 RRF 分数高于只命中一路的。
3. 去重：同一文档被两路命中时只保留一份，route_contrib 合并正确。
4. 去重：表格子段去重在表格 chunk 和普通 chunk 内容重叠时生效。
5. JaccardReranker：词法匹配分高的文档排名上升。
6. JaccardReranker：空 query 或空文档时不 panic。
7. ConfigurableReranker：primary 出错时降级到 fallback，标记 Fallback=true。
8. ConfigurableReranker：primary 超时时 Reason="timeout"。
9. applyTitleMatchBoost：短精确查询且标题匹配时加分。
10. applyTitleMatchBoost：长查询不触发标题加权。

请先列测试清单，再说明每个测试应该放在哪个 package。
```

## 9. 如何检查 AI 写得对不对

以后让 AI 改这块功能，可以按下面清单审查。

| 检查项 | 为什么重要 |
|---|---|
| MinMax 归一化在 max <= min 时是否避免除零 | 防止单文档路由出现 NaN 或 panic |
| RRF 在某路为空列表时是否正确处理 | 防止空路由导致分数异常 |
| 融合后分数是否经过权重归一化（DenseWeight + SparseWeight = 1） | 防止加权后分数超出合理范围 |
| 去重 key 在没有 document_id 时是否用 pseudo ID 兜底 | 防止同一 chunk 无法去重 |
| route_contrib 合并时是否取较大值而不是累加 | 防止分数膨胀 |
| 表格子段去重是否只在同文档内生效 | 防止误删不同文档的内容 |
| JaccardReranker 在空 query 或空文档时是否安全返回 | 防止 panic |
| ConfigurableReranker 降级时是否标记 Fallback 和 Reason | 排障时能判断降级原因 |
| 标题加权 boost 后分数是否超过 1 | 防止分数溢出 |
| 标题加权是否只在短精确查询时触发 | 防止长 query 误触发 |
| 重排顺序是否在融合去重之后 | 保证对统一候选池精排 |
| pre_rerank_rank 和 post_rerank_rank 是否正确标注 | Debug Trace 排障前提 |
| ApplyScoreCliffGuard 是否只在短精确查询时触发 | 防止长 query 误截断 |
| 分数悬崖截断线 max(topScore*0.72, topScore-0.18) 是否合理 | 防止截断过狠或过松 |
| 融合→去重→重排的执行顺序是否正确 | 标准流水线的核心约束 |

## 10. 常见问题和排障方法

### 10.1 融合后排序异常，Sparse 结果全部排在前面

症状：开启混合检索后，最终结果几乎全是 Sparse 的文档，Dense 的文档排不上来。

可能原因：

1. **Sparse 分数量纲远大于 Dense**：BM25 分数可能是 0 到几十，Dense 余弦相似度是 0 到 1。如果融合策略没做归一化，Sparse 的 12.3 会碾压所有 Dense 分数。
2. **FusionStrategy 配置错误**：检查配置里 `FusionStrategy` 是不是 `minmax_v1`，如果是空字符串也会走 MinMax，但最好显式配置。
3. **权重配置不合理**：`SparseWeight` 设得太高。

排查方法：

1. 看 Debug Trace 里 `Fusion.Before` 和 `Fusion.After`，确认融合前后的分数和排序。
2. 检查 `FusionStrategy` 配置值。
3. 检查 `DenseWeight` 和 `SparseWeight` 是否被正确归一化。
4. 确认 `normalizeRouteScore` 是否把每路分数缩放到了 0-1。

### 10.2 去重后结果数量异常减少

症状：Dense 召回 10 条，Sparse 召回 8 条，融合后 18 条，但去重后只剩 5 条。

可能原因：

1. **两路命中了大量相同文档**：这是正常现象，说明两路在某些 query 上高度重叠。
2. **去重 key 不稳定**：如果文档没有 `document_id` + `chunk_id`，pseudo ID 会退化成 `content`，而 Dense 和 Sparse 返回的 content 可能有微小差异（比如空格），导致同一文档被识别成两个 key——这会导致去重失效（结果偏多），而不是偏少。
3. **表格子段去重误删**：`removeContainedSectionDuplicates` 可能误判普通 chunk 和表格 chunk 的内容重叠，删掉了不该删的文档。

排查方法：

1. 看 Debug Trace 里 `Dedupe.BeforeCount` 和 `Dedupe.AfterCount`，确认去重比例。
2. 看 `Dedupe.Removed` 列表，检查被去重的文档 key 和原因。
3. 如果 `Removed` 里有非表格文档被删，检查 `removeContainedSectionDuplicates` 的判断逻辑。
4. 确认文档入库时是否正确写入了 `document_id` 和 `chunk_id` 元数据。

### 10.3 重排后好的结果被排到后面

症状：融合去重后排在第 1 的文档，重排后掉到了第 5。

可能原因：

1. **OriginalScoreWeight 太低**：如果 `OriginalScoreWeight = 0.3`，重排分数主要靠词法匹配，融合分数的信号被弱化。
2. **词法匹配不准**：Jaccard 相似度对长文档不利（分母大），可能把长文档的词法分压低。
3. **query 和文档用词差异大**：query 用的是口语化表达，文档用的是专业术语，词法匹配分很低。

排查方法：

1. 看 Debug Trace 里 `Rerank.Before` 和 `Rerank.After`，确认重排前后的排名变化。
2. 检查 `pre_rerank_rank` 和 `post_rerank_rank` 差异最大的文档。
3. 看 `score_delta`，确认是原始分被压低还是词法分太低。
4. 考虑调高 `OriginalScoreWeight`（比如从 0.7 调到 0.8）。
5. 考虑接入 Cross-Encoder 模型重排，替代 Jaccard 的词法匹配。

### 10.4 Rerank 降级频繁

症状：Debug Trace 里 `Rerank.Fallback = true`，`Rerank.Reason = "timeout"` 频繁出现。

可能原因：

1. **主重排器（如果接了 Cross-Encoder）超时**：模型推理延迟超过配置的 `timeout`。
2. **主重排器服务不可用**：模型服务挂了或网络不通。
3. **超时配置太短**：`timeout` 设得太小，正常推理都来不及。

排查方法：

1. 看 `Rerank.Reason`，区分是 `timeout`、`error` 还是 `primary_unavailable`。
2. 如果是 `timeout`，检查模型服务的 P95 延迟，适当调大 `timeout`。
3. 如果是 `error`，看日志里的 `rerank_error` 字段，确认具体报错。
4. 如果频繁降级，考虑暂时关闭主重排器，只用 Jaccard fallback，等模型服务稳定后再开。

### 10.5 分数悬崖截断过狠

症状：短精确查询时，最终结果只剩 1-2 条，本来应该有更多相关结果。

可能原因：

1. **Score Cliff 触发条件满足但截断线太低**：`scoreCliffKeepCutoff = max(topScore*0.72, topScore-0.18)`，如果 topScore=0.56，截断线 = max(0.403, 0.38) = 0.403，可能把 0.40 的相关文档砍掉。
2. **第一名分数偏高导致截断线偏高**：如果第一名分数 0.95，截断线 = max(0.684, 0.77) = 0.77，只有分数 ≥ 0.77 的文档能保留。

排查方法：

1. 确认 query 是否是短精确查询（≤ 12 字符且 ≤ 3 个词），只有短精确查询才触发 Score Cliff。
2. 看 `TruncateReason` 是否为 `score_cliff`。
3. 看 `TopKDecision.DecisionReason` 里是否有 `score_cliff`。
4. 如果截断过狠，考虑调整 `scoreCliffKeepCutoff` 的系数（比如从 0.72 调到 0.60）。

## 11. 本节总结和练习

这一节真正要记住的是三句话：

1. **融合解决"多路怎么合"，重排解决"合完怎么排"**。融合把 Dense 和 Sparse 两路量纲不同的分数统一到一个排序列表；重排对统一候选池用更精细的方法重新排序。两者职责不同，必须按"融合 → 去重 → 重排"的顺序执行。
2. **去重不只删重复，还要合并路由贡献**。同一文档被两路命中时，去重会合并 `route_contrib`、`route_raw_scores`、`route_ranks`，保留分数更高的一份。这让最终结果能回答"这条结果是被 Dense 还是 Sparse 召回的，各贡献了多少"。
3. **重排必须有降级设计**。`ConfigurableReranker` 支持主重排器超时或出错时自动降级到 Jaccard 备用重排器。重排不是检索的必需环节，重排失败不应该拖垮整个检索链路。

练习题：

1. 用自己的话解释：为什么不能在 Dense 和 Sparse 各路内部先做 Rerank，再合并？正确顺序是什么？
2. 找到 `backend/internal/milvus/retrieval/fusion.go` 的 `normalizeRouteScore`，解释当某路所有文档分数相同（`max == min`）时返回什么，为什么不能直接用 `(score - min) / (max - min)`。
3. 找到 `backend/internal/milvus/retrieval/dedupe.go` 的 `DeduplicateFusedDocuments`，解释 `mergeFloatMaps` 为什么取较大值而不是累加。
4. 找到 `backend/internal/milvus/retrieval/reranker.go` 的 `JaccardReranker.Rerank`，写出重排公式，解释 `OriginalScoreWeight = 0.7` 意味着什么。
5. 找到 `backend/internal/milvus/retrieval/reranker.go` 的 `ConfigurableReranker.Rerank`，画出降级流程图，解释什么条件下会降级、降级后标记什么字段。
6. 找到 `backend/internal/milvus/retrieval/topk_policy.go` 的 `ApplyScoreCliffGuard`，解释触发条件（短精确查询 + 第一名分数 ≥ 0.55 + 精确匹配）和截断线计算公式。
7. 让 AI 根据第 8.3 节提示词为本项目设计 Cross-Encoder 重排接入方案，然后你自己检查 AI 是否正确处理了：Reranker 接口实现、ConfigurableReranker 降级、超时设置、feature flag 开关、元数据标注、回滚方案这六个点。
