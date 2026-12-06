# 05-04 Rerank：从 Jaccard 到 Cross-Encoder

> **DDD 重构导航**：当前 HTTP 主链由 `RetrieveExecutor` 经 `HybridRetrieverAdapter` 进入 `backend/internal/milvus/retrieval/reranker.go`；DDD 端口与适配器在 `backend/internal/contexts/retrieval/domain/ports.go`、`infrastructure/reranker_adapter.go`。`RetrieveCoreService.rerank` 是目标编排，不代表已接管 HTTP。

```mermaid
flowchart LR
  A["召回候选"] --> B["RerankerPort 边界"] --> C["RerankerAdapter"] --> D["Milvus Reranker"] --> E["重排结果"]
```

这一节讲 Rerank（重排）。召回和融合解决“候选有没有进来”，Rerank 解决“进来的候选顺序准不准”。本项目当前实现是轻量的 `JaccardReranker`，同时通过 `ConfigurableReranker` 预留了未来接入 Cross-Encoder 的主/备降级接口。

## 1. 学完这一节你应该能看懂什么

| 能力 | 对应项目文件 |
|---|---|
| 看懂 Reranker 接口和结果结构 | `backend/internal/milvus/retrieval/reranker.go` |
| 看懂 Jaccard 重排如何混合原始分和词法匹配 | `backend/internal/milvus/retrieval/reranker.go` |
| 看懂主重排器失败时如何 fallback | `backend/internal/milvus/retrieval/reranker.go` |
| 看懂重排元数据如何写回 source | `backend/internal/milvus/retrieval/reranker.go` |
| 看懂重排单测 | `backend/internal/milvus/retrieval/reranker_test.go` |
| 对照 Cross-Encoder 任务设计 | `docs/docs_teach/TASK-002-cross-encoder-rerank.md` |

## 2. 先用业务场景讲清楚它为什么存在

用户问：“G1 垃圾回收如何控制停顿时间？”

召回阶段可能拿到这些候选：

1. “G1 是一种面向服务端的垃圾回收器。”
2. “可以通过 `MaxGCPauseMillis` 设置目标停顿时间。”
3. “CMS 和 G1 的区别。”

第一条语义相近，分数可能很高，但第二条更直接回答问题。Rerank 的价值就是在候选池里重新比较“哪条证据最能回答当前 query”。

## 3. 先补齐必须懂的基础概念

Rerank（重排）是候选召回后的精排。它的输入是已经融合、去重后的文档列表，输出是重新排序后的列表。

Jaccard 相似度，是两个词集合的交集除以并集。本项目不是只用 Jaccard，而是把原始融合分和词法匹配分混合：默认原始分权重 0.7，词法分权重 0.3。

Cross-Encoder 是更强的重排模型。它通常把 query 和 document 拼在一起输入模型，直接输出相关性分数。它效果更好，但成本和延迟更高，所以需要超时、降级、feature flag 和指标。

## 4. 本项目真实功能链路总览

### 4.1 Rerank 架构图

```mermaid
flowchart TD
  A["融合去重后的候选"] --> B["ConfigurableReranker"]
  B --> C{"primary 是否可用"}
  C -->|可用| D["主重排器"]
  C -->|不可用| E["fallback 重排器"]
  D -->|失败/超时| E
  D --> F["RerankResult"]
  E --> F
  F --> G["写入 rerank_score / pre_rank / post_rank"]
```

### 4.2 Jaccard 重排流程

```mermaid
flowchart TD
  A["query"] --> B["tokenize"]
  C["doc content"] --> D["tokenize"]
  B --> E["计算词法匹配分"]
  D --> E
  F["原始 fusion score"] --> G["加权混合"]
  E --> G
  G --> H["按 rerank_score 排序"]
  H --> I["截取 reranker TopK"]
```

## 5. 本项目核心代码精读

文件：`backend/internal/milvus/retrieval/reranker.go`

```go
// Reranker 是检索候选精排的统一接口。
// 未来接 Cross-Encoder 时，只要实现这个接口，就能复用主链路的 fallback、指标和 source 注解。
type Reranker interface {
	Rerank(ctx context.Context, query string, docs []*schema.Document) (*RerankResult, error)
}

// Rerank 先运行主重排器，失败后回退到 fallback。
// 这个边界很重要：模型重排可能超时，但检索接口不能因为精排失败就完全不可用。
func (r *ConfigurableReranker) Rerank(ctx context.Context, query string, docs []*schema.Document) (*RerankResult, error) {
	if len(docs) == 0 {
		return &RerankResult{
			Documents:  []*schema.Document{},
			Model:      r.modelName,
			Version:    r.modelName,
			CandidateN: 0,
		}, nil
	}

	if r.primary == nil {
		if r.fallback == nil {
			return nil, fmt.Errorf("reranker is not configured")
		}
		result, err := r.fallback.Rerank(ctx, query, docs)
		if err != nil {
			return nil, err
		}
		result.Fallback = true
		result.Reason = "primary_unavailable"
		return result, nil
	}

	runCtx := ctx
	var cancel context.CancelFunc
	if r.timeout > 0 {
		runCtx, cancel = context.WithTimeout(ctx, r.timeout)
		defer cancel()
	}

	result, err := r.primary.Rerank(runCtx, query, docs)
	if err == nil {
		return result, nil
	}

	fallbackResult, fallbackErr := r.fallback.Rerank(ctx, query, docs)
	if fallbackErr != nil {
		return nil, fmt.Errorf("primary rerank failed: %w; fallback rerank failed: %v", err, fallbackErr)
	}
	fallbackResult.Fallback = true
	fallbackResult.Reason = classifyRerankFallbackReason(runCtx, err)
	return fallbackResult, nil
}
```

最关键的设计是：Rerank 失败可以降级，但不能悄悄抹掉。`Fallback`、`Reason`、`Latency`、`CandidateN` 都要进入指标和调试信息。

## 6. 专业字段和设计细节拆解

| 字段 | 含义 | 下游用途 |
|---|---|---|
| `rerank_score` | 重排后的主分 | TopK、Evidence Gate |
| `original_score` | 重排前分数 | 看重排改动幅度 |
| `score_delta` | 重排前后差值 | 分析模型是否过度调整 |
| `pre_rerank_rank` | 重排前排名 | 调试排序变化 |
| `post_rerank_rank` | 重排后排名 | 前端和日志展示 |
| `rerank_latency_ms` | 重排耗时 | 成本和性能治理 |
| `Fallback` | 是否走了备用重排器 | 灰度与降级排障 |

不要把 Fusion 和 Rerank 混成一个阶段。Fusion 是“多路怎么合”，Rerank 是“合完后谁更相关”。

## 7. 当时 AI 为什么可能会这样设计

用 Jaccard 作为默认实现，是为了在没有模型服务时也能有稳定、可测试、低成本的重排能力。加 `ConfigurableReranker` 是为了未来接 Cross-Encoder 时不重写主链路。

保留 `pre_rerank_rank` 和 `post_rerank_rank`，是因为重排最容易引发“为什么第一名变了”的问题。没有排名变化记录，就无法评估重排到底帮了忙还是添了乱。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

```text
请阅读 `backend/internal/milvus/retrieval/reranker.go` 和 `reranker_test.go`。
我要接入 Cross-Encoder 作为 primary reranker，Jaccard 作为 fallback。
请先输出：
1. 新 reranker 如何实现 `Reranker` 接口；
2. 超时和 fallback 如何保留；
3. metadata/source 里哪些字段不能少；
4. 需要哪些 feature flag 和指标；
5. 单测如何模拟 timeout、error、成功三种情况。
```

## 9. 如何检查 AI 写得对不对

| 检查项 | 为什么重要 |
|---|---|
| 是否实现统一 `Reranker` 接口 | 保持主链路可替换 |
| 是否设置超时 | 模型重排不能拖垮在线请求 |
| 是否 fallback 到 Jaccard | 保证可用性 |
| 是否写回 `rerank_score` | Evidence Gate 依赖它 |
| 是否保留 pre/post rank | 排序变化需要可解释 |
| 是否有失败和超时单测 | 防止灰度时不可控 |

## 10. 常见问题和排障方法

现象：Rerank 后结果更差。  
看 `score_delta` 和 pre/post rank，判断是否把直接答案降到了后面。

现象：接口偶发变慢。  
看 `rerank_latency_ms` 和 fallback reason。如果是 Cross-Encoder，需要检查 timeout 和候选数。

现象：Evidence Gate 拒答变多。  
检查 `rerank_score` 是否整体偏低，门禁阈值是否适配当前重排器分数范围。

## 11. 本节总结和练习

三个要点：

1. Rerank 是精排，不是召回。
2. 模型重排必须有超时和 fallback。
3. 排序变化必须可解释，否则上线后很难评估质量。

练习：

1. 阅读 `reranker.go`，画出 `ConfigurableReranker` 的 fallback 流程。
2. 阅读 `reranker_test.go`，找出项目如何验证 source metadata。
3. 让 AI 设计 Cross-Encoder 接入方案，再按本节检查表审查。
