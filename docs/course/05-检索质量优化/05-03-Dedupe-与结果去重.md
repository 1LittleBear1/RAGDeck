# 05-03 Dedupe 与结果去重

> **DDD 重构导航**：线上去重仍在 `backend/internal/milvus/retrieval/dedupe.go`，由 `RetrieveExecutor` 经 `HybridRetrieverAdapter` 间接触发；领域候选结构见 `backend/internal/contexts/retrieval/domain/candidate.go`，目标用例中的去重位置见 `application/retrieve_core_service.go`，但它不是当前 HTTP 主链。

```mermaid
flowchart LR
  A["多路候选"] --> B["Fusion"] --> C["Dedupe"] --> D["唯一候选"] --> E["Rerank"]
```

这一节讲检索质量里很容易被低估的一步：去重。混合检索会让同一个证据被 Dense、Sparse、表格块、父子块等多种路径命中。如果不去重，用户会看到重复证据；如果去重过度，又可能把真正有差异的上下文删掉。

## 1. 学完这一节你应该能看懂什么

| 能力 | 对应项目文件 |
|---|---|
| 看懂融合结果如何按 key 去重 | `backend/internal/milvus/retrieval/dedupe.go` |
| 看懂去重如何合并路由贡献 | `backend/internal/milvus/retrieval/dedupe.go` |
| 看懂表格块和大段落重复如何处理 | `backend/internal/milvus/retrieval/dedupe.go` |
| 看懂融合去重测试 | `backend/internal/milvus/retrieval/fusion_test.go` |
| 看懂父子块回填后的二次去重 | `backend/internal/milvus/retrieval/parent_child.go` |

## 2. 先用业务场景讲清楚它为什么存在

同一个“JVM GC 调优参数表”可能被三种方式召回：

1. Dense 认为它和问题语义相近。
2. Sparse 命中了 `G1`、`Pause`、`Heap` 等关键词。
3. 表格切块策略单独召回了表格行，同时普通段落块也覆盖这段内容。

如果直接返回，用户会看到重复内容，LLM 的上下文窗口也会被浪费。更严重的是，重复证据会让模型误以为某个观点被多份资料支持，实际只是同一资料重复出现。

## 3. 先补齐必须懂的基础概念

Dedupe（去重）就是把“同一证据”的多条候选合成一条。

去重粒度有三种常见选择：

1. chunk 粒度：`document_id + chunk_id`，最精确。
2. document 粒度：只看 `document_id`，容易去重过度。
3. content hash 粒度：按内容文本去重，适合没有稳定 ID 的历史数据。

本项目优先用 chunk 级 key。这样同一文档的不同片段可以同时存在，同一片段的多路命中会合并。

## 4. 本项目真实功能链路总览

### 4.1 去重架构图

```mermaid
flowchart TD
  A["FusedDocument 列表"] --> B["buildDedupeKey"]
  B --> C{"key 是否已存在"}
  C -->|否| D["保存当前候选"]
  C -->|是| E["合并 route_contrib/raw_scores/ranks"]
  E --> F["保留更高融合分候选正文"]
  D --> G["表格与段落包含关系去重"]
  F --> G
  G --> H["按 score 重新排序"]
```

### 4.2 去重在检索流水线中的位置

```mermaid
flowchart LR
  A["Dense/Sparse 召回"] --> B["Fusion"]
  B --> C["Dedupe"]
  C --> D["标题加权"]
  D --> E["Rerank"]
  E --> F["Parent-Child 回填"]
```

去重必须在 Fusion 之后，因为它要合并多路贡献；也必须在 Rerank 之前，因为重排不应该在重复候选上浪费时间。

## 5. 本项目核心代码精读

文件：`backend/internal/milvus/retrieval/dedupe.go`

```go
// DeduplicateFusedDocuments 位于 Fusion 之后、Rerank 之前。
// 它的职责不是简单删除重复项，而是把同一 chunk 的多路证据合并成一条可解释结果。
func DeduplicateFusedDocuments(candidates []*FusedDocument) []*schema.Document {
	if len(candidates) == 0 {
		return []*schema.Document{}
	}

	bestByKey := make(map[string]*dedupedItem, len(candidates))
	for _, candidate := range candidates {
		if candidate == nil || candidate.Doc == nil || candidate.Key == "" {
			continue
		}

		existing, ok := bestByKey[candidate.Key]
		if !ok {
			// 第一次看到这个 key，先保存候选副本。
			// 下游会修改 metadata，所以这里不能直接复用原对象。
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

		// 同一证据被多路召回时，贡献信息必须合并。
		// 如果只保留最高分候选，前端就无法解释“Dense 和 Sparse 都命中过”。
		mergeFloatMaps(existing.contrib, candidate.RouteContrib)
		mergeFloatMaps(existing.rawScores, candidate.RouteRawScores)
		mergeIntMaps(existing.routeRanks, candidate.RouteRanks)
		mergeFloatMaps(existing.rrfContrib, candidate.RouteRRFContrib)

		// 正文和主 route 保留更高融合分的版本。
		// 这能避免低分路由覆盖高分路由的 source metadata。
		if candidate.Score > existing.score {
			existing.doc = cloneDocumentWithMetadata(candidate.Doc)
			existing.score = candidate.Score
			existing.primaryRoute = candidate.PrimaryRoute
			existing.fusionStrategy = candidate.FusionStrategy
		}
	}

	out := make([]*schema.Document, 0, len(bestByKey))
	for _, item := range bestByKey {
		annotateDedupedDocument(item.doc, item.score, item.primaryRoute, item.fusionStrategy, item.contrib, item.rawScores, item.routeRanks, item.rrfContrib)
		out = append(out, item.doc)
	}
	out = removeContainedSectionDuplicates(out)

	sort.SliceStable(out, func(i, j int) bool {
		left := readDocScore(out[i])
		right := readDocScore(out[j])
		if nearlyEqual(left, right) {
			return buildDedupeKey(out[i]) < buildDedupeKey(out[j])
		}
		return left > right
	})
	return out
}
```

真实代码里还有 `removeContainedSectionDuplicates`，专门处理表格块和大段落包含关系。这个逻辑很项目化：因为表格切块会让“表格本身”和“包含表格的段落”同时被召回。

## 6. 专业字段和设计细节拆解

| 概念 | 中文解释 | 项目里的落点 |
|---|---|---|
| 去重 key | 判断两条候选是否同一证据的身份 | `buildDedupeKey` |
| `route_contrib` | 去重后保留多路贡献 | `annotateDedupedDocument` |
| `route_raw_scores` | 保存每一路原始分 | 排障和策略对比 |
| 表格包含去重 | 表格块优先于包含它的大段落 | `removeContainedSectionDuplicates` |
| parent 回填去重 | 多个 child 回填到同一 parent 后再合并 | `deduplicateFilledParentResults` |

常见误解是“去重越狠越好”。在 RAG 里，过度去重会让同一文档的不同证据被删掉，回答会缺上下文；去重不足会浪费 token 并放大重复证据。

## 7. 当时 AI 为什么可能会这样设计

先按 chunk key 去重，是为了保护证据粒度；保留 route 贡献，是为了让 Fusion 的可解释性不丢；表格专门去重，是因为项目已经支持 table-aware chunking，真实业务里表格重复很常见。

把去重放在 Rerank 前，是为了减少重排候选数量，降低延迟和成本。把父子块回填后的去重单独放在 `parent_child.go`，是因为那时去重粒度已经从 child 变成 parent。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

```text
请阅读 `backend/internal/milvus/retrieval/dedupe.go` 和 `fusion_test.go`。
我要增加 content_hash 作为兜底去重 key。
请先分析：
1. 当前 `buildDedupeKey` 的优先级；
2. content_hash 应该排在哪个优先级；
3. 会不会误删同文档不同 chunk；
4. `route_contrib`、`route_raw_scores` 是否仍然保留；
5. 需要新增哪些单测。
```

## 9. 如何检查 AI 写得对不对

| 检查项 | 为什么重要 |
|---|---|
| 是否按 chunk 优先去重 | 防止同文档不同证据被误删 |
| 是否合并多路贡献 | 防止 Fusion 可解释信息丢失 |
| 是否复制 metadata 后再修改 | 防止候选对象互相污染 |
| 是否保留更高分候选正文 | 防止低质量路由覆盖高质量候选 |
| 是否覆盖表格重复场景 | 表格是项目真实切块类型 |
| 是否有过度去重测试 | 防止召回证据不足 |

## 10. 常见问题和排障方法

现象：召回候选很多，最终只剩几条。  
看 `DedupeDebugInfo.BeforeCount` 和 `AfterCount`，再检查 key 是否过粗。

现象：同一内容仍然重复出现。  
检查候选是否缺少 `document_id` 或 `chunk_id`，导致无法稳定生成 key。

现象：表格答案重复带有 Rows 明细。  
看 `chunking_unit` 是否为 `table`，以及 `trimLegacyTableRowsDuplication` 是否在父子块回填后生效。

## 11. 本节总结和练习

三个要点：

1. 去重是证据治理，不只是数组去重。
2. 去重要合并多路贡献，不能丢解释字段。
3. 去重粒度必须服务 RAG 上下文，而不是追求最少条数。

练习：

1. 阅读 `dedupe.go`，整理 `buildDedupeKey` 的字段优先级。
2. 构造两条同 `document_id + chunk_id` 但 route 不同的候选，推演去重后 metadata。
3. 让 AI 增加 content hash 兜底方案，再用本节检查表审查风险。
