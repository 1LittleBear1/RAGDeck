# 05-07 Parent-Child Retrieval

> **DDD 重构导航**：检索侧线上回填仍在 `backend/internal/milvus/retrieval/parent_child.go`；DDD 端口在 `backend/internal/contexts/retrieval/domain/ports.go`，策略适配器在 `infrastructure/policy_adapters.go`。父子元数据的入库来源应同时阅读 `backend/internal/contexts/document/application/ingest_service.go` 及其切块适配器。HTTP 主链仍走 `RetrieveExecutor`。

```mermaid
flowchart LR
  A["Document 切块元数据"] --> B["子块写入"] --> C["RetrieveExecutor 检索"] --> D["ParentChild 回填"] --> E["完整上下文"]
```

这一节讲父子块检索。小 chunk 更容易召回精确信号，但回答复杂问题时常常缺上下文；大 chunk 上下文完整，但召回不够精确。Parent-Child Retrieval 用 child 负责命中，用 parent 或 sibling window 负责补上下文。

## 1. 学完这一节你应该能看懂什么

| 能力 | 对应项目文件 |
|---|---|
| 看懂父子块回填配置 | `backend/internal/milvus/retrieval/parent_child.go` |
| 看懂 child 命中后如何查询 parent/sibling | `backend/internal/milvus/retrieval/parent_child.go` |
| 看懂父子块回填测试 | `backend/internal/milvus/retrieval/parent_child_test.go` |
| 看懂切块阶段父子协议 | `backend/internal/milvus/splitter/parent_child.go` |
| 看懂 source 元数据如何标记父子来源 | `backend/internal/milvus/retrieval/reranker.go` |
| 对照 Phase3 教程 | `backend/docs/rag/phase3-parent-child-metadata-and-splitting-protocol-implementation-tutorial.md` |

## 2. 先用业务场景讲清楚它为什么存在

用户问：“这份架构文档里限流和熔断是怎么配合的？”

召回命中的 child chunk 可能只是一句：“熔断器打开后请求会快速失败。”这句话很精确，但缺少前后文：限流在入口层，熔断在下游调用层，降级策略在哪里。

父子块回填会基于 child 的 `parent_id` 找回同一 parent 或相邻 sibling，把回答需要的上下文补上。

## 3. 先补齐必须懂的基础概念

child chunk 是较小的检索单元，适合精准命中。

parent chunk 是较大的上下文单元，适合回答时提供完整段落。

`parent_id` 是 child 指向 parent 的元数据。没有它，命中 child 后就无法知道要回填哪一段上下文。

`child_start_offset` 和 `child_end_offset` 描述 child 在 parent 中的位置。窗口回填会用它选择相邻片段。

## 4. 本项目真实功能链路总览

### 4.1 Parent-Child 架构图

```mermaid
flowchart TD
  A["Rerank 后 child 候选"] --> B["parentChildPostProcessor"]
  B --> C{"parent_child_available"}
  C -->|否| D["保留 child_only"]
  C -->|是| E["按 parent_id 查询候选"]
  E --> F["选择 parent/sibling/section window"]
  F --> G["构造 filled content"]
  G --> H["写入 parent_fill metadata"]
```

### 4.2 回填策略流程

```mermaid
flowchart TD
  A["命中 child"] --> B["读取 parent_id/document_id"]
  B --> C["构造 Milvus Query expr"]
  C --> D["取同 parent 候选"]
  D --> E{"候选是否足够"}
  E -->|不足| F["child_only fallback"]
  E -->|足够| G["按策略选择窗口"]
  G --> H{"是否超过 MaxTokens"}
  H -->|是| I["budget_limited"]
  H -->|否| J["parent_fill_applied"]
```

## 5. 本项目核心代码精读

文件：`backend/internal/milvus/retrieval/parent_child.go`

```go
// Fill 位于 Rerank 之后，负责把“命中的小片段”扩展成“可回答的大上下文”。
// 它不能发生在召回前，否则会让向量检索用大块文本匹配，降低精确度。
func (p *parentChildPostProcessor) Fill(ctx context.Context, docs []*schema.Document) ([]*schema.Document, ParentChildFillStats) {
	stats := ParentChildFillStats{
		Strategy: p.config.FillStrategy,
	}
	if p == nil || !p.config.Enabled || len(docs) == 0 {
		return docs, stats
	}

	filled := make([]*schema.Document, 0, len(docs))
	for _, doc := range docs {
		out, applied, tokens, reason, err := p.fillDocument(ctx, doc)
		if err != nil {
			// 父子块查询失败不能让检索整体失败。
			// 下游仍可使用 child 证据回答，同时通过 metadata 知道发生了 fallback。
			stats.FallbackCount++
			fallbackDoc := cloneDocumentWithMetadata(doc)
			annotateParentFillMetadata(fallbackDoc, parentFillStrategyChildOnly, 0, 0, readDocScore(doc), false, ParentFillReasonQueryFailed)
			filled = append(filled, fallbackDoc)
			continue
		}
		if applied {
			stats.FilledCount++
			stats.FilledTokens += tokens
			stats.Reason = reason
		}
		filled = append(filled, out)
	}

	// 多个 child 可能回填到同一个 parent。
	// 这里必须二次去重，否则上下文会重复挤占 token budget。
	return deduplicateFilledParentResults(filled), stats
}
```

这段代码说明了父子块的定位：它是后处理增强，不是基础召回替代。失败时保留 child，是为了保证检索结果仍可用。

## 6. 专业字段和设计细节拆解

| 字段 | 含义 | 作用 |
|---|---|---|
| `parent_child_available` | 这条 chunk 是否具备父子协议 | 决定能否回填 |
| `parent_id` | 父块标识 | 查询 parent/sibling |
| `child_start_offset` | child 起始位置 | 窗口选择 |
| `child_end_offset` | child 结束位置 | 窗口选择 |
| `parent_fill_applied` | 是否成功回填 | 前端和日志解释 |
| `parent_fill_reason` | 回填原因或失败原因 | 排障 |
| `MaxTokens` | 回填最大 token | 防止上下文过长 |

常见误解是“parent 越大越好”。实际上 parent 太大会挤掉其他证据，也会让回答模型关注点变散。

## 7. 当时 AI 为什么可能会这样设计

父子块后处理放在 Rerank 之后，是为了先确定最值得扩展的 child，再给它补上下文。这样比对所有召回候选都扩 parent 更省成本。

`FillStrategy` 支持多种策略，是因为不同文档结构需要不同回填方式：普通段落适合 section window，表格或层级文档可能需要 child first with parent summary。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

```text
请阅读 `backend/internal/milvus/retrieval/parent_child.go` 和 `backend/internal/milvus/splitter/parent_child.go`。
我要新增一种 `section_with_title_path` 回填策略。
请先输出：
1. 现有 parent/child metadata 协议；
2. 新策略需要读取哪些字段；
3. 如何控制 MaxTokens；
4. 回填失败时如何 fallback；
5. 需要新增哪些单测。
```

## 9. 如何检查 AI 写得对不对

| 检查项 | 为什么重要 |
|---|---|
| 是否没有破坏 child 精确召回 | 父子块不能替代召回粒度 |
| 是否检查 `parent_child_available` | 防止旧数据误回填 |
| 是否按 Collection 查询 | 防止跨知识库取 parent |
| 是否有 MaxTokens | 防止上下文爆炸 |
| 是否失败时保留 child | 保证可用性 |
| 是否二次去重 parent | 防止多个 child 重复扩同一 parent |

## 10. 常见问题和排障方法

现象：父子块没有生效。  
检查 `parent_child_available`、`parent_id` 和 feature flag 是否开启。

现象：返回内容很长。  
检查 `MaxTokens` 和 `parent_fill_strategy`，必要时从 parent_only 改成 section_window。

现象：多个结果内容一样。  
检查 `deduplicateFilledParentResults` 是否能生成稳定 parent key。

## 11. 本节总结和练习

三个要点：

1. child 负责命中，parent 负责上下文。
2. 父子块是后处理增强，失败要能 fallback。
3. parent 回填必须受 token budget 控制。

练习：

1. 阅读 `parent_child.go`，列出所有 `ParentFillReason*`。
2. 阅读 `parent_child_test.go`，找出回填和 fallback 的测试样例。
3. 让 AI 设计一个新的回填策略，再用本节检查表审查。
