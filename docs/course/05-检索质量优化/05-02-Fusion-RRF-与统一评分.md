# 05-02 Fusion、RRF 与统一评分

> **DDD 重构导航**：当前主链经 `RetrieveExecutor`、`HybridRetrieverAdapter` 调用 `backend/internal/milvus/retrieval/fusion.go`；DDD 策略契约和适配器分别在 `backend/internal/contexts/retrieval/domain/policies.go` 与 `infrastructure/policy_adapters.go`。`RetrieveCoreService` 当前不是 HTTP 主链。

```mermaid
flowchart LR
  A["RetrieveExecutor"] --> B["HybridRetrieverAdapter"] --> C["Dense/Sparse 候选"] --> D["Fusion"] --> E["Dedupe"]
```

这一节讲混合检索里的“合并候选”问题。Dense 分数、Sparse 分数、Rerank 分数不是同一种东西，不能直接相加或直接排序。本项目用 `fusion.go` 把多路候选转换成统一主分，并保留每一路贡献，方便前端解释、策略对比和线上排障。

## 1. 学完这一节你应该能看懂什么

| 能力 | 对应项目文件 |
|---|---|
| 看懂 MinMax 融合和 RRF 融合入口 | `backend/internal/milvus/retrieval/fusion.go` |
| 看懂融合结果如何进入去重 | `backend/internal/milvus/retrieval/dedupe.go` |
| 看懂混合检索里何时调用融合 | `backend/internal/milvus/retrieval/hybrid_search.go` |
| 看懂融合算法单测 | `backend/internal/milvus/retrieval/fusion_test.go` |
| 对照 RRF 任务设计 | `docs/docs_teach/TASK-004-rrf-fusion.md` |
| 对照 L2 实现教程 | `backend/docs/rag/kb-l2-fusion-dedupe-unified-scoring-implementation-tutorial.md` |

## 2. 先用业务场景讲清楚它为什么存在

Dense 返回文档 A，分数是 0.92；Sparse 返回文档 B，BM25 分数是 13.5。谁更相关？

不能直接比较。Dense 分数通常是相似度，Sparse 分数来自词频、逆文档频率和文档长度。把 13.5 和 0.92 放在一起排序，会让 Sparse 天然“赢”。所以系统必须先做统一评分。

统一评分还要服务两个业务需求：

1. 前端能解释“这条证据主要来自 Dense 还是 Sparse”。
2. 策略中心能比较 `minmax_v1` 和 `rrf_v1` 哪个更适合当前知识库。

## 3. 先补齐必须懂的基础概念

Fusion（融合）就是把多路召回候选合成一个候选列表。它解决“不同路由分数不可比”的问题。

MinMax 归一化，是把每一路自己的分数缩放到 0 到 1，再乘以路由权重。例如 Dense 权重 0.7、Sparse 权重 0.3。

RRF（Reciprocal Rank Fusion，倒数排名融合）不看原始分数，只看排名。公式可以理解为：排名越靠前，贡献越大；多路都靠前，总分会叠加。它适合不同路由分数非常不可比的阶段。

统一评分不是最终答案质量分。它只是“多路候选进入下一阶段的主分”，后面还有 Dedupe、Rerank、TopK 和证据门禁。

## 4. 本项目真实功能链路总览

### 4.1 融合架构图

```mermaid
flowchart TD
  A["Dense 候选"] --> C["FuseRouteCandidates"]
  B["Sparse 候选"] --> C
  C --> D{"fusion_strategy"}
  D -->|minmax_v1| E["按路由归一化后加权"]
  D -->|rrf_v1| F["按路由排名计算倒数分"]
  E --> G["FusedDocument 列表"]
  F --> G
  G --> H["Dedupe 去重合并贡献"]
```

### 4.2 数据流图

```mermaid
flowchart TD
  A["Document + 原始 route_score"] --> B["读取 route"]
  B --> C["生成 dedupe key"]
  C --> D["计算 normalized 或 rrf score"]
  D --> E["写入 fusion_score / route_contrib"]
  E --> F["按统一分排序"]
  F --> G["交给 DeduplicateFusedDocuments"]
```

## 5. 本项目核心代码精读

文件：`backend/internal/milvus/retrieval/fusion.go`

```go
// FuseRouteCandidates 是 Dense/Sparse 召回后的第一个统一入口。
// 它只负责把不同路由候选转成可比较的 FusedDocument；
// 如果在这里顺手做去重或重排，后面的 Debug Trace 会失去阶段边界。
func FuseRouteCandidates(denseDocs, sparseDocs []*schema.Document, cfg FusionConfig) []*FusedDocument {
	switch strings.TrimSpace(strings.ToLower(cfg.FusionStrategy)) {
	case "", "minmax_v1":
		// MinMax 适合原始分数本身有区分度的场景。
		// 下游会读取 `fusion_strategy=minmax_v1` 来解释分数来源。
		return fuseMinMaxCandidates(denseDocs, sparseDocs, cfg)
	case "rrf_v1":
		// RRF 适合不同路由分数不可比，或者想更重视“多路都靠前”的候选。
		// 如果误用原始分数，BM25 和向量相似度会互相污染。
		return fuseRRFCandidates(denseDocs, sparseDocs, cfg)
	default:
		// 未知策略回退到 MinMax，保证线上配置错误时仍可返回结果。
		// 这种回退要配合日志和评测，不能长期静默存在。
		return fuseMinMaxCandidates(denseDocs, sparseDocs, cfg)
	}
}
```

`FusedDocument` 里最重要的不是 `Score` 一个字段，而是这些伴随信息：`PrimaryRoute`、`RouteContrib`、`RouteRawScores`、`RouteRanks`、`RouteRRFContrib`。它们会在去重时合并，最终进入 source/debug 信息。

## 6. 专业字段和设计细节拆解

| 字段 | 含义 | 常见误解 |
|---|---|---|
| `FusionStrategy` | 当前使用的融合算法版本 | 不是 Rerank 版本 |
| `Score` | 融合阶段统一主分 | 不是最终答案置信度 |
| `RouteContrib` | 每一路贡献了多少融合分 | 不是原始分 |
| `RouteRawScores` | 每一路原始分 | 不能直接跨路由比较 |
| `RouteRanks` | RRF 使用的路由内排名 | MinMax 下可能为空 |
| `SourceCollection` | 候选来自哪个 Collection | 跨知识库检索排障会用 |

RRF 中的 `K` 默认是 60。它的作用是平滑排名差距，避免第一名相对第二名过度碾压。调小 `K` 会更激进，调大 `K` 会更平滑。

## 7. 当时 AI 为什么可能会这样设计

这套设计把“候选召回”和“候选合并”拆开，方便单独替换算法。`FusionConfig` 同时保留 MinMax 和 RRF，是为了让 Phase 2 可以先用简单归一化稳定上线，再用 RRF 做评测对比。

保留原始分和贡献分，是为了避免“统一评分”变成黑盒。上线后如果用户问“为什么这条排第一”，系统可以解释它来自 Dense 还是 Sparse，甚至能看每一路原始分和排名。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

```text
请阅读 `backend/internal/milvus/retrieval/fusion.go` 和 `fusion_test.go`。
我想新增一个 `weighted_rrf_v2` 融合策略。
请先输出设计，不要改代码：
1. 新策略和 `rrf_v1` 的差异；
2. `FusionConfig` 是否需要新字段；
3. `FusedDocument` 哪些字段必须继续保留；
4. Dedupe 和 Debug Trace 是否要改；
5. 单测应覆盖哪些边界。
```

## 9. 如何检查 AI 写得对不对

| 检查项 | 为什么重要 |
|---|---|
| 未直接比较 Dense 和 Sparse 原始分 | 防止量纲污染 |
| 未删除 `RouteRawScores` | 排障需要看原始信号 |
| 未删除 `RouteContrib` | 前端解释和贡献统计依赖 |
| 未把去重逻辑塞进 Fusion | 阶段边界会混乱 |
| 未改变未知策略的回退行为而不加测试 | 配置错误会影响线上可用性 |
| RRF 排名从 1 开始 | 公式和测试都依赖这个约定 |

## 10. 常见问题和排障方法

现象：Sparse 原始分很高但最终排不靠前。  
先看 `fusion_strategy`。如果是 MinMax，Sparse 只在自己的路由内归一化后再乘权重；如果是 RRF，看它在 Sparse 路由内排名。

现象：两路都命中的文档融合分看起来没有相加。  
这通常要到 Dedupe 阶段看合并后的 `route_contrib`，Fusion 阶段仍可能是一条路由一条候选。

现象：更换 RRF 后评测波动大。  
检查 `RRFK` 和 Dense/Sparse 权重，尤其是小样本知识库里排名差距会被放大。

## 11. 本节总结和练习

三个要点：

1. Fusion 解决多路分数不可比，不解决最终相关性。
2. RRF 更看重路由内排名和多路共识。
3. 统一评分必须保留可解释字段，否则线上排障会断线。

练习：

1. 阅读 `fusion.go`，比较 `fuseMinMaxCandidates` 和 `fuseRRFCandidates` 的输出字段。
2. 阅读 `fusion_test.go`，找出测试如何证明 RRF 会奖励多路命中。
3. 让 AI 设计一个 `weighted_rrf_v2`，然后用本节检查表审查它有没有破坏字段契约。
