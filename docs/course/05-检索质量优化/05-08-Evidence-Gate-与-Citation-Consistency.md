# 05-08 Evidence Gate 与 Citation Consistency

> **DDD 重构导航**：线上实现仍在 `backend/internal/milvus/retrieval/evidence_gate.go`、`citation_consistency.go`，由 `RetrieveExecutor` 经 `HybridRetrieverAdapter` 间接调用；DDD 契约见 `backend/internal/contexts/retrieval/domain/policies.go`、`ports.go`。`RetrieveCoreService` 展示目标顺序，但当前不是 HTTP 主链。

```mermaid
flowchart LR
  A["候选证据"] --> B["Citation Check"] --> C["Evidence Gate"] -->|"通过"| D["返回证据"]
  C -->|"不足"| E["拒答/降级"]
```

这一节讲证据门禁和引用一致性。企业知识问答不是“有结果就回答”，而是要判断证据是否足够、引用是否能支撑问题里的主张。Evidence Gate 负责“能不能答”，Citation Consistency 负责“引用支不支持”。

## 1. 学完这一节你应该能看懂什么

| 能力 | 对应项目文件 |
|---|---|
| 看懂证据门禁配置和拒答原因 | `backend/internal/milvus/retrieval/evidence_gate.go` |
| 看懂引用一致性检查结构 | `backend/internal/milvus/retrieval/citation_consistency.go` |
| 看懂主检索链路如何调用门禁 | `backend/internal/milvus/retrieval/hybrid_search.go` |
| 看懂门禁和引用测试 | `backend/internal/milvus/retrieval/evidence_gate_test.go`、`citation_consistency_test.go` |
| 对照拒答模板教程 | `backend/docs/rag/kb-l4-evidence-refusal-standard-template-implementation-tutorial.md` |
| 对照引用一致性教程 | `backend/docs/rag/kb-l5-citation-consistency-implementation-tutorial.md` |

## 2. 先用业务场景讲清楚它为什么存在

用户问：“我们公司的报销制度里，海外差旅每天补贴是多少？”

如果知识库里没有海外差旅制度，普通 RAG 可能仍然从“国内差旅标准”里拼出一个答案。这就是幻觉风险。

Evidence Gate 会在弱证据时拒答；Citation Consistency 会检查返回证据是否真的支持 query 中的关键主张。对企业场景来说，拒答比编一个错答案更安全。

## 3. 先补齐必须懂的基础概念

Evidence Gate（证据门禁）是回答前的质量闸门。它看命中数、最高重排分、证据密度、引用覆盖、矛盾证据和知识库范围。

Citation Consistency（引用一致性）是检查 query 中的 claim 是否能被检索片段支持。项目里是启发式实现：抽取 claim，计算 claim 和文档内容的覆盖分。

拒答原因不是错误码，而是业务解释。例如 `No-Retrieval-Hit` 表示没有证据，`Low-Rerank-Confidence` 表示证据弱，`Insufficient-Citation-Coverage` 表示引用覆盖不足。

## 4. 本项目真实功能链路总览

### 4.1 证据治理架构图

```mermaid
flowchart TD
  A["Rerank/TopK 后证据"] --> B["CitationConsistencyChecker"]
  B --> C["写入 citation_support_score"]
  C --> D["EvaluateEvidenceGate"]
  D --> E{"是否拒答"}
  E -->|是| F["返回 refusal reason"]
  E -->|否| G["返回证据结果"]
```

### 4.2 Evidence Gate 判断流程

```mermaid
flowchart TD
  A["输入 query/docs/metrics"] --> B{"门禁是否开启"}
  B -->|否| C["disabled"]
  B -->|是| D{"docs 是否为空"}
  D -->|是| E["No-Retrieval-Hit"]
  D -->|否| F["计算 max rerank score"]
  F --> G["计算 evidence density"]
  G --> H["检查矛盾证据和越界"]
  H --> I["检查引用覆盖"]
  I --> J["pass 或 refused"]
```

## 5. 本项目核心代码精读

文件：`backend/internal/milvus/retrieval/evidence_gate.go`

```go
// EvaluateEvidenceGate 是回答前的证据闸门。
// 它不负责召回，也不负责生成答案，只决定“当前证据是否足够支持回答”。
func EvaluateEvidenceGate(query string, docs []*schema.Document, metrics SearchMetrics, cfg EvidenceGateConfig) EvidenceGateOutcome {
	if !cfg.Enabled {
		return EvidenceGateOutcome{Result: EvidenceGateResultDisabled}
	}

	thresholds, err := resolveEvidenceThresholds(strings.TrimSpace(query), cfg)
	if err != nil {
		// 配置错误时降级放行，但要记录错误。
		// 这样不会因为阈值配置坏掉导致全站不可答，同时排障能看到原因。
		return EvidenceGateOutcome{
			Result: EvidenceGateResultDegradedPass,
			Error:  err.Error(),
		}
	}

	if len(docs) == 0 {
		return EvidenceGateOutcome{
			Result:        EvidenceGateResultRefused,
			RefusalReason: RefusalReasonNoRetrievalHit,
		}
	}

	citationSupportScore, citationSupported, citationChecked, unsupportedClaimCount := resolveCitationSupport(metrics, docs)
	maxRerankScore := computeMaxEvidenceScore(docs)
	evidenceDensity := metrics.EvidenceDensity
	if evidenceDensity <= 0 {
		evidenceDensity = computeFallbackEvidenceDensity(docs, thresholds.MinRerankScore)
	}

	if maxRerankScore < thresholds.MinRerankScore || evidenceDensity < thresholds.MinEvidenceDensity {
		return EvidenceGateOutcome{
			Result:               EvidenceGateResultRefused,
			RefusalReason:        RefusalReasonLowRerankConfidence,
			CitationSupportScore: citationSupportScore,
		}
	}

	if citationChecked && (!citationSupported || unsupportedClaimCount > 0) {
		return EvidenceGateOutcome{
			Result:               EvidenceGateResultRefused,
			RefusalReason:        RefusalReasonInsufficientCitationCover,
			CitationSupportScore: citationSupportScore,
		}
	}

	return EvidenceGateOutcome{Result: EvidenceGateResultPass, CitationSupportScore: citationSupportScore}
}
```

这段代码最重要的是“配置错误降级放行”和“证据弱拒答”的区别。前者是系统保护，后者是质量保护。

## 6. 专业字段和设计细节拆解

| 字段 | 含义 | 用途 |
|---|---|---|
| `MinRerankScore` | 最低强证据分数 | 防止低相关证据回答 |
| `MinEvidenceDensity` | 强证据占比 | 防止只有一条孤证 |
| `MinCitationCoverage` | 引用覆盖阈值 | 防止引用不支撑 |
| `CitationSupportScore` | 引用支持分 | Evidence Gate 读取 |
| `UnsupportedClaims` | 未被证据支持的主张 | 拒答解释和排障 |
| `EvidenceGateResult` | pass/refused/disabled/degraded_pass | API 和日志展示 |
| `RefusalReason` | 拒答原因 | 用户提示和运营分析 |

引用一致性不是事实验证模型，它只是用当前检索到的证据判断“是否支持”。如果证据库本身缺资料，应该拒答或提示缺证据。

## 7. 当时 AI 为什么可能会这样设计

门禁和引用检查分开，是为了职责清楚：引用检查产出支持度信号，门禁综合多个信号做最终决策。

阈值会根据 query 敏感度做轻微调整，是因为短问题、对比问题、解释型问题更容易被弱证据误导。配置错误降级放行，是为了避免治理模块本身成为全站故障点。

## 8. 如何让 AI 在本项目里复现或扩展这个功能

```text
请阅读 `backend/internal/milvus/retrieval/evidence_gate.go` 和 `citation_consistency.go`。
我要增加一个“高风险业务问题必须至少 2 条引用支持”的规则。
请先输出：
1. 应该放在 Citation Check 还是 Evidence Gate；
2. 如何识别高风险 query；
3. 需要新增哪些 refusal reason；
4. 对现有 metrics/API 是否兼容；
5. 需要哪些单测和回滚策略。
```

## 9. 如何检查 AI 写得对不对

| 检查项 | 为什么重要 |
|---|---|
| 是否区分门禁和引用检查职责 | 防止逻辑混乱 |
| 是否保留 `degraded_pass` | 配置错误不能全站拒答 |
| 是否写清拒答原因 | 用户和运营需要解释 |
| 是否使用 rerank 分而不是原始召回分 | 门禁要基于精排后的信号 |
| 是否检查空结果 | 无证据必须拒答 |
| 是否有边界测试 | 阈值逻辑容易误伤 |

## 10. 常见问题和排障方法

现象：明明有结果却拒答。  
看 `RefusalReason`。如果是低置信度，检查 `rerank_score` 和 evidence density；如果是引用覆盖不足，看 `UnsupportedClaims`。

现象：配置后大量 degraded pass。  
检查阈值是否为 0 或超过 1，`resolveEvidenceThresholds` 会把非法配置变成错误。

现象：引用检查误判。  
检查 claim 抽取是否过碎、文档是否缺关键实体、阈值是否过高。

## 11. 本节总结和练习

三个要点：

1. Evidence Gate 决定能不能答，Citation Check 决定引用能不能支撑。
2. 弱证据拒答是企业 RAG 的安全能力。
3. 门禁必须可解释、可降级、可测试。

练习：

1. 阅读 `evidence_gate.go`，列出所有 `RefusalReason*`。
2. 阅读 `citation_consistency_test.go`，找出 unsupported claim 的测试。
3. 让 AI 设计一个高风险问题门禁规则，再用本节检查表审查。
