# 01-07 Grounding、Citation 与拒答

> **DDD 重构导航**：领域边界位于 `backend/internal/contexts/retrieval/domain/policies.go`、`ports.go`。但当前 HTTP 主链仍是 `handler.go` → `RetrieveExecutor` → `HybridRetrieverAdapter` → `backend/internal/milvus/retrieval/evidence_gate.go`、`citation_consistency.go`。

```mermaid
flowchart LR
  A["HTTP 检索"] --> B["RetrieveExecutor"] --> C["HybridRetrieverAdapter"] --> D["引用一致性"] --> E["证据门禁/拒答"]
  F["DDD EvidencePolicy/CitationCheckerPort"] -. "迁移边界" .-> D
```

## 1. 学完这一节你应该能看懂什么

| 能力 | 对应项目文件 |
|---|---|
| 理解证据门禁（Evidence Gate）的判断逻辑 | `backend/internal/milvus/retrieval/evidence_gate.go` |
| 掌握引用一致性校验（Citation Consistency Check）的实现原理 | `backend/internal/milvus/retrieval/citation_consistency.go` |
| 看懂证据不足时的标准拒答流程和模板设计 | `backend/docs/rag/kb-l4-evidence-refusal-standard-template-implementation-tutorial.md` |
| 理解引用质量如何影响最终回答的可信度 | `backend/docs/rag/kb-l5-citation-consistency-implementation-tutorial.md` |
| 能独立调整拒答阈值和引用校验规则 | 上述所有文件 |
| 能基于现有能力扩展自定义拒答逻辑 | `backend/api/handler/kb/handler_refusal.go` |
| 能设计企业级RAG的幻觉防控体系 | 所有相关设计文档 |

## 2. 先用业务场景讲清楚它为什么存在

在企业级RAG落地过程中，我们遇到过三类非常典型的问题：

1. **幻觉问题**: 检索召回了一些弱相关文档，模型基于这些文档生成了看似合理但不符合事实的回答，导致用户不信任系统
   - 客服场景：用户问"这个产品支持7天无理由退货吗？"，检索到了旧版的售后政策，模型生成了错误的回答，导致用户投诉
   - 金融场景：用户问"这款理财产品的风险等级是多少？"，检索到了相似但不同产品的信息，模型给出了错误的风险提示，导致合规风险
   - 医疗场景：用户问"这种症状应该用什么药？"，检索到了相似病例的治疗方案，但忽略了用户的个体差异，模型给出了错误的用药建议

2. **信任问题**: 生成的回答没有明确的引用来源，用户不知道答案到底来自哪份材料，不敢用于正式场景
   - 内部知识库场景：员工查询公司制度，得到的回答没有注明来自哪份正式文件，不敢作为工作依据
   - 法律场景：律师查询法条解读，得到的回答没有注明对应的法条编号和版本，不敢用于案件处理
   - 教育场景：学生查询知识点，得到的回答没有注明对应的教材章节，不敢作为考试复习依据

3. **合规问题**: 当知识库没有对应答案时，系统硬编答案，可能违反企业知识管控要求，甚至带来法律风险
   - 政策问答场景：用户问"最新的税收政策是怎么规定的？"，知识库没有更新最新政策，模型编造了错误的政策内容，导致用户纳税错误
   - 产品手册场景：用户问"这款设备的最大承重是多少？"，知识库没有相关参数，模型编造了参数，导致用户使用时出现安全事故
   - 合规场景：用户问"这个业务需要哪些资质？"，知识库没有相关规定，模型编造了资质要求，导致用户业务开展受阻

这三个问题本质上都指向同一个核心：**RAG系统不能只追求"能回答"，更要追求"负责任地回答"**。

如果没有Grounding、Citation和拒答能力，企业级RAG就会变成"看起来有用，但不敢真用"的玩具：
- 客服场景下可能给出错误的产品信息，导致客诉
- 内部知识库场景下可能给出错误的制度说明，导致管理混乱
- 法律/合规场景下可能给出错误的条文解读，导致合规风险

本节要讲的这三套能力，就是专门解决这些问题的：
- **Grounding**: 确保所有回答都严格基于检索到的真实证据
- **Citation**: 给每个回答片段加上明确的来源引用，做到有据可查
- **拒答**: 当证据不足时，明确告诉用户"我回答不了"，而不是硬编答案

### 2.1 不同行业的要求差异
不同行业对这三套能力的要求等级是不一样的：
| 行业 | Grounding要求 | Citation要求 | 拒答要求 | 核心目标 |
|---|---|---|---|---|
| 通用客服 | ★★★☆☆ | ★★☆☆☆ | ★★★☆☆ | 降低客诉率 |
| 金融/法律 | ★★★★★ | ★★★★★ | ★★★★★ | 零合规风险 |
| 医疗/健康 | ★★★★★ | ★★★★☆ | ★★★★★ | 零医疗风险 |
| 内部知识库 | ★★★☆☆ | ★★★☆☆ | ★★☆☆☆ | 提高信息准确率 |
| 教育/培训 | ★★★★☆ | ★★★☆☆ | ★★★☆☆ | 确保知识正确性 |

本项目的实现是按照最高等级的金融/法律/医疗场景要求设计的，同时支持通过配置降低要求适配通用场景。

## 3. 先补齐必须懂的基础概念

### 3.1 Grounding（事实接地）
Grounding是指让大模型的生成结果严格锚定在检索到的真实证据上，不能凭空编造信息。简单来说就是"没有证据的话不说"。

在本项目中，Grounding的实现主要依赖证据门禁（Evidence Gate）机制，它会在模型生成之前就判断当前证据是否足够支撑回答。从技术实现上，Grounding分为两个层面：
1. **检索层Grounding**: 确保召回的文档都是和用户问题相关的，并且质量达标
2. **生成层Grounding**: 确保模型生成的每一句话都能在召回的文档中找到依据

本项目目前实现的是检索层Grounding，生成层Grounding可以基于检索层输出的引用信息进一步扩展。

### 3.2 Citation（引用标注）
Citation是指给生成的回答片段加上对应的来源信息，比如来自哪份文档、哪个章节、哪个片段，方便用户溯源验证。

本项目的Citation实现包括两个层面：
1. **引用定位信息**: 每个检索结果都带有`document_id`、`chunk_id`、`文件名`、`章节信息`等定位信息
2. **引用质量评估**: 引用一致性校验会判断每个引用是否真的能支撑用户的问题，给每个引用打上质量标签

一个完整的Citation信息示例：
```json
{
  "document_id": 123,
  "chunk_id": "chunk_456",
  "file_name": "2024年产品售后政策.pdf",
  "chapter": "第3章 退换货政策",
  "page": 15,
  "citation_supported": true,
  "citation_support_score": 0.92
}
```

### 3.3 拒答（Refusal）
拒答是指当证据不足、存在冲突或超出知识库范围时，系统明确拒绝回答，而不是生成不可靠的内容。

本项目的拒答不是简单返回"我不知道"，而是会返回结构化的拒答原因和改进建议，比如"当前知识库没有相关材料"、"证据存在冲突"等。拒答分为三个等级：
1. **严格拒答**: 完全没有相关证据，直接返回拒答
2. **降级回答**: 有部分证据但不够充分，返回回答同时提示用户"回答仅供参考"
3. **提示改进**: 证据不足但可以通过优化问题解决，返回拒答同时给出问题优化建议

### 3.4 核心指标解释
| 指标名 | 含义 | 取值范围 | 典型阈值 |
|---|---|---|---|
| 重排分数（Rerank Score） | 检索结果和用户问题的匹配度 | 0~1 | 0.55 |
| 证据密度（Evidence Density） | 高质量证据在候选集中的占比 | 0~1 | 0.2 |
| 引用支撑分数（Citation Support Score） | 引用对用户问题的支撑强度 | 0~1 | 0.5 |
| 未支撑声明数（Unsupported Claim Count） | 用户问题中没有被证据充分支撑的关键点数量 | >=0 | 0 |
| 查询覆盖率（Query Coverage） | 用户问题中的关键词被候选文档覆盖的比例 | 0~1 | 0.2 |

### 3.5 拒答原因枚举
本项目定义了标准化的拒答原因枚举，方便日志统计、前端展示和后续分析：
| 枚举值 | 中文含义 | 触发场景 |
|---|---|---|
| `NoRetrievalHit` | 未检索到可用证据 | 没有召回任何文档，或者召回的文档都被过滤掉了 |
| `LowRerankConfidence` | 候选证据置信度不足 | 最高分文档的重排分数低于阈值，或者证据密度低于阈值 |
| `InsufficientCitationCover` | 引用覆盖不足 | 引用支撑分数低于阈值，或者存在未被支撑的声明 |
| `ContradictoryEvidence` | 候选证据存在冲突 | 多个高分文档对同一个问题给出了相反的答案 |
| `OutOfKBScope` | 问题超出知识库范围 | 查询关键词覆盖率过低，且证据质量不足 |

## 4. 本项目真实功能链路总览

### 4.1 总执行链路
```mermaid
flowchart TD
    A[用户发起查询] --> B[混合检索召回候选文档]
    B --> C[重排和后处理]
    C --> D[引用一致性校验]
    D --> E{校验通过?}
    E -->|是| F[计算引用支撑分数]
    E -->|否| G[标记低质量引用]
    F --> H[证据门禁判断]
    G --> H
    H --> I{证据足够?}
    I -->|是| J[返回检索结果+引用信息]
    I -->|否| K[返回标准拒答模板+原因]
    J --> L[记录检索审计日志]
    K --> L
```

### 4.2 引用一致性校验子链路
```mermaid
flowchart TD
    A[输入查询和候选文档] --> B[抽取查询中的关键声明（Claim）]
    B --> C{有有效声明?}
    C -->|否| D[返回校验通过]
    C -->|是| E[遍历每个声明]
    E --> F[遍历每个文档计算匹配分数]
    F --> G[记录每个声明的最佳匹配分数]
    G --> H{所有声明分数>=阈值?}
    H -->|是| I[标记所有文档的引用质量]
    H -->|否| J[收集未支撑的声明列表]
    J --> I
    I --> K[返回校验结果和支撑分数]
    D --> K
```

### 4.3 证据门禁判断子链路
```mermaid
flowchart TD
    A[输入查询、文档、指标、配置] --> B{功能开启?}
    B -->|否| C[返回禁用状态]
    B -->|是| D[计算动态阈值]
    D --> E{有有效文档?}
    E -->|否| F[返回拒答：NoRetrievalHit]
    E -->|是| G[计算最大重排分数、证据密度、引用支撑分数]
    G --> H{有冲突证据?}
    H -->|是| I[返回拒答：ContradictoryEvidence]
    H -->|否| J{超出知识库范围?}
    J -->|是| K[返回拒答：OutOfKBScope]
    J -->|否| L{重排分数/证据密度达标?}
    L -->|否| M[返回拒答：LowRerankConfidence]
    L -->|是| N{引用覆盖率达标?}
    N -->|否| O[返回拒答：InsufficientCitationCover]
    N -->|是| P[返回通过]
```

### 4.4 拒答结果处理子链路
```mermaid
flowchart TD
    A[获取证据门禁结果] --> B{被拒答?}
    B -->|否| C[正常返回检索结果]
    B -->|是| D[根据拒答原因生成提示文案]
    D --> E[生成改进建议]
    E --> F[清空检索结果列表]
    F --> G[标记结果状态为"被过滤"]
    G --> H[记录拒答日志]
    H --> I[返回结构化拒答响应]
```

整个链路可以分成三个核心阶段：
1. **引用校验阶段**: 判断召回的文档是否真的能支撑用户的问题，给每个文档打上引用质量标签
2. **证据判断阶段**: 从整体上判断当前所有证据是否足够支撑可靠回答，包括检查重排分数、证据密度、引用覆盖率、是否有冲突等
3. **结果输出阶段**: 如果证据足够就返回带引用的结果，否则返回结构化拒答信息，同时完整记录所有审计字段

## 5. 本项目核心代码精读

### 5.1 证据门禁配置和基础结构
```go
package retrieval

import (
    "math"
    "sort"
    "strings"
    "unicode/utf8"

    "github.com/cloudwego/eino/schema"
)

// 证据门禁的四种结果状态。用字符串常量而不是 int 枚举，是为了日志可读、前端可直接展示、跨语言对接时不易出错。
const (
    EvidenceGateResultDisabled     = "disabled"      // 功能未开启，门禁完全放行
    EvidenceGateResultPass         = "pass"          // 证据充分，正常返回结果
    EvidenceGateResultRefused      = "refused"       // 证据不足或存在冲突，触发拒答
    EvidenceGateResultDegradedPass = "degraded_pass" // 门禁自身出错时的降级放行，保证主链路不被拖垮

    // 拒答原因枚举值，供 metrics、日志和前端统计使用。固定字符串避免硬编码不一致。
    RefusalReasonNoRetrievalHit            = "No-Retrieval-Hit"            // 没有召回任何文档
    RefusalReasonLowRerankConfidence       = "Low-Rerank-Confidence"       // 最高重排分数或证据密度不达标
    RefusalReasonInsufficientCitationCover = "Insufficient-Citation-Coverage" // 引用支撑分数不达标或存在未支撑声明
    RefusalReasonContradictoryEvidence     = "Contradictory-Evidence"      // 高分文档之间存在否定/矛盾
    RefusalReasonOutOfKBScope              = "Out-Of-KB-Scope"             // 查询关键词覆盖率过低且证据质量不足
    EmptyReasonEvidenceRefusal             = "Evidence-Refusal"            // 兜底的空原因标签，用于日志补位
)

// EvidenceGateConfig 证据门禁配置。由租户/全局配置加载，控制门禁是否启用以及各项阈值。
type EvidenceGateConfig struct {
    Enabled             bool    // 是否开启证据门禁；关闭时 EvaluateEvidenceGate 直接返回 disabled
    MinRerankScore      float64 // 最低重排分数阈值，单条文档最高分低于此值视为证据不够强
    MinEvidenceDensity  float64 // 最低证据密度阈值，高分文档在候选集中的占比低于此值视为证据稀疏
    MinCitationCoverage float64 // 最低引用覆盖率阈值，引用支撑分数低于此值视为引用质量不足
}

// EvidenceGateOutcome 证据门禁判断结果。会被检索层回传给 API 层决定是否走拒答流程。
type EvidenceGateOutcome struct {
    Result               string  // 判断结果：disabled/pass/refused/degraded_pass 之一
    RefusalReason        string  // 拒答原因枚举值，仅在 Result==refused 时有意义
    CitationSupportScore float64 // 引用支撑分数，供前端展示和日志记录
    Error                string  // 错误信息，仅在降级（degraded_pass）时填写，说明降级原因
}

// Refused 判断本次门禁结果是否为"被拒答"。
// 用 EqualFold 做大小写无关比较，并先 TrimSpace 去掉两端空白，避免上游传入带空格的结果值时误判。
func (o EvidenceGateOutcome) Refused() bool {
    return strings.EqualFold(strings.TrimSpace(o.Result), EvidenceGateResultRefused)
}
```
**设计说明**:
- 所有结果和原因都使用字符串常量，避免硬编码错误
- 提供`Refused()`工具方法，方便上层调用方快速判断是否被拒答
- 配置结构和结果结构分离，便于扩展和维护

### 5.2 证据门禁核心判断逻辑
```go
// EvaluateEvidenceGate 是证据门禁的主入口。
// 输入：用户查询 query、召回文档 docs、检索指标 metrics（含引用校验结果）、门禁配置 cfg。
// 输出：EvidenceGateOutcome，包含结果状态、拒答原因、引用支撑分数等。
// 判断顺序刻意安排为：先极端情况（无结果/冲突），再质量指标（重排/密度），最后引用质量，避免在极端情况下做无意义的计算。
func EvaluateEvidenceGate(query string, docs []*schema.Document, metrics SearchMetrics, cfg EvidenceGateConfig) EvidenceGateOutcome {
    // 1. 功能未开启时直接放行，避免线上灰度期间影响存量流量。
    if !cfg.Enabled {
        return EvidenceGateOutcome{Result: EvidenceGateResultDisabled}
    }

    // 2. 动态计算阈值：根据查询类型（宽泛/短/原因类）自动提高敏感度，降低这类查询的幻觉风险。
    //    如果配置本身非法（阈值<=0），降级为通过模式并带上错误信息，不让门禁故障拖垮主链路。
    thresholds, err := resolveEvidenceThresholds(query, cfg)
    if err != nil {
        return EvidenceGateOutcome{
            Result: EvidenceGateResultDegradedPass,
            Error:  err.Error(),
        }
    }

    // 3. 没有召回任何文档，直接拒答，后续指标计算无意义。
    if len(docs) == 0 {
        return EvidenceGateOutcome{
            Result:        EvidenceGateResultRefused,
            RefusalReason: RefusalReasonNoRetrievalHit,
        }
    }

    // 4. 统一计算三类核心指标：引用支撑分数、最大重排分数、证据密度。
    //    resolveCitationSupport 优先复用 metrics 里已有的引用校验结果，没有时再现场兜底计算。
    citationSupportScore, citationSupported, citationChecked, unsupportedClaimCount := resolveCitationSupport(metrics, docs)
    maxRerankScore := computeMaxEvidenceScore(docs)
    // 证据密度优先用检索阶段算好的值；若上游没算（<=0），用文档分数现场兜底，保证后续判断有数据可用。
    evidenceDensity := metrics.EvidenceDensity
    if evidenceDensity <= 0 {
        evidenceDensity = computeFallbackEvidenceDensity(docs, thresholds.MinRerankScore)
    }

    // 默认假设通过，下面逐条检查不通过条件并覆盖结果。
    outcome := EvidenceGateOutcome{
        Result:               EvidenceGateResultPass,
        CitationSupportScore: citationSupportScore,
    }

    // 5. 冲突检测优先：高分文档之间如果存在否定/矛盾，继续算其他指标没意义，直接拒答。
    if hasContradictoryEvidence(query, docs, thresholds.MinRerankScore) {
        outcome.Result = EvidenceGateResultRefused
        outcome.RefusalReason = RefusalReasonContradictoryEvidence
        return outcome
    }

    // 6. 超出知识库范围：查询关键词几乎没被文档覆盖，且证据质量本身也不够，判定为超纲。
    if isLikelyOutOfKBScope(query, docs, maxRerankScore, evidenceDensity, thresholds) {
        outcome.Result = EvidenceGateResultRefused
        outcome.RefusalReason = RefusalReasonOutOfKBScope
        return outcome
    }

    // 7. 质量不达标：最高重排分数或证据密度任一低于阈值，说明证据整体不够强。
    if maxRerankScore < thresholds.MinRerankScore || evidenceDensity < thresholds.MinEvidenceDensity {
        outcome.Result = EvidenceGateResultRefused
        outcome.RefusalReason = RefusalReasonLowRerankConfidence
        return outcome
    }

    // 8. 引用质量不达标：如果做过引用校验，检查是否有未支撑声明或整体不支撑。
    if citationChecked && (!citationSupported || unsupportedClaimCount > 0) {
        outcome.Result = EvidenceGateResultRefused
        outcome.RefusalReason = RefusalReasonInsufficientCitationCover
        return outcome
    }

    // 9. 引用支撑分数本身的阈值兜底：即使没做过 claim 级校验，支撑分数过低也要拒答。
    if citationSupportScore < thresholds.MinCitationCoverage {
        outcome.Result = EvidenceGateResultRefused
        outcome.RefusalReason = RefusalReasonInsufficientCitationCover
        return outcome
    }

    return outcome
}
```

**核心设计思路**:
- 优先级顺序：先判断极端情况（无结果、冲突），再判断质量指标（重排分数、证据密度），最后判断引用质量
- 动态阈值：会根据查询的类型（宽泛查询、短查询、why/how类查询）自动调整阈值敏感度
- 容错机制：如果阈值计算出错，会降级为通过模式，避免影响正常服务

### 5.3 动态阈值计算逻辑
```go
// evidenceThresholds 是门禁内部使用的动态阈值集合。
// 和 EvidenceGateConfig 的区别：config 是用户配置的原始阈值，这里是在原始阈值基础上乘以敏感度系数后的实际生效阈值。
type evidenceThresholds struct {
    MinRerankScore      float64 // 实际生效的最低重排分数阈值
    MinEvidenceDensity  float64 // 实际生效的最低证据密度阈值
    MinCitationCoverage float64 // 实际生效的最低引用覆盖率阈值
}

// resolveEvidenceThresholds 把用户配置的原始阈值转换成实际生效的动态阈值。
// 输入：用户查询 query（用于判断敏感度）、门禁配置 cfg。
// 输出：动态阈值 + 可能的配置错误。配置非法时返回错误，由调用方决定降级。
func resolveEvidenceThresholds(query string, cfg EvidenceGateConfig) (evidenceThresholds, error) {
    // 先把三个原始阈值 clamp 到 0~1，防止配置写错（比如负数或大于1）。
    minRerank := clampNormalizedRatio(cfg.MinRerankScore)
    minDensity := clampNormalizedRatio(cfg.MinEvidenceDensity)
    minCitation := clampNormalizedRatio(cfg.MinCitationCoverage)
    // 任何一个阈值<=0视为配置非法，直接报错让上层走降级，避免门禁形同虚设。
    if minRerank <= 0 || minDensity <= 0 || minCitation <= 0 {
        return evidenceThresholds{}, ErrInvalidEvidenceGateConfig
    }

    // 根据查询类型算出敏感度系数（>1表示需要更严格），再乘回每个阈值。
    multiplier := evidenceSensitivityMultiplier(query)
    return evidenceThresholds{
        MinRerankScore:      clampNormalizedRatio(minRerank * multiplier),
        MinEvidenceDensity:  clampNormalizedRatio(minDensity * multiplier),
        MinCitationCoverage: clampNormalizedRatio(minCitation * multiplier),
    }, nil
}

// evidenceSensitivityMultiplier 根据查询特征返回阈值放大系数。
// 宽泛/短/原因类查询更容易产生幻觉，所以系数>1表示需要更高的证据标准。
// 返回值范围 [1, 1.25]，上限1.25避免阈值被放大到无法通过的程度。
func evidenceSensitivityMultiplier(query string) float64 {
    trimmed := strings.TrimSpace(query)
    // 空查询不做任何放大，用默认阈值即可。
    if trimmed == "" {
        return 1
    }

    multiplier := 1.0
    // termCount 按空格切分的词数，用于判断是否短查询；runeCount 是 Unicode 字符数，对中文更准确。
    termCount := len(strings.Fields(trimmed))
    runeCount := utf8.RuneCountInString(trimmed)

    // 宽泛查询（如"这个产品好吗"）语义模糊，更容易产生主观编造，阈值提高12%。
    if isBroadQuery(trimmed) {
        multiplier += 0.12
    }
    // 短查询信息量少，匹配容易误命中，阈值提高5%。
    if runeCount <= 12 || termCount <= 2 {
        multiplier += 0.05
    }
    // 原因/对比类查询需要更强的证据支撑才能准确回答，阈值提高5%。
    if containsAnyFold(trimmed, "how", "why", "compare", "difference", "区别", "对比", "怎么", "如何", "为什么") {
        multiplier += 0.05
    }

    // 上限1.25：三个条件全命中也只到1.22，留一点余量，防止极端查询把阈值抬太高导致正常问题也被拒。
    return math.Min(multiplier, 1.25)
}

// clampNormalizedRatio 把任意浮点数限制在 [0,1] 区间。
// 阈值类配置必须是 0~1 的比值，这里做防御性裁剪，避免配置写错（如1.5或-0.3）导致后续比较逻辑异常。
func clampNormalizedRatio(value float64) float64 {
    switch {
    case value < 0:
        return 0
    case value > 1:
        return 1
    default:
        return value
    }
}
```
**设计说明**:
- 动态调整阈值的核心目的是针对不同类型的查询采用不同的证据标准
- 对容易产生幻觉的查询类型提高阈值，降低幻觉风险
- 所有阈值都会被clamp到0~1范围内，避免出现无效值

### 5.4 引用一致性校验核心结构
```go
package retrieval

import (
    "fmt"
    "sort"
    "strings"
    "time"
    "unicode"
    "unicode/utf8"

    "github.com/cloudwego/eino/schema"
)

// defaultCitationCheckThreshold 是引用支撑分数的默认阈值。
// 当 config.Threshold 配置非法（<=0 或 >1）时使用这个值兜底，保证校验逻辑不会因配置错误而失效。
const defaultCitationCheckThreshold = 0.7

// CitationConsistencyConfig 引用一致性校验配置。控制校验是否启用、阈值和规则版本。
type CitationConsistencyConfig struct {
    Enabled   bool    // 是否开启校验；关闭时 Check 直接返回空结果（视为通过）
    Threshold float64 // 支撑分数阈值，单个 claim 的最佳匹配分低于此值视为未支撑
    Version   string  // 校验规则版本号，用于灰度发布新规则和日志追溯，为空时 Check 会报错降级
}

// CitationConsistencyOutcome 校验结果。会被回传给证据门禁和检索层做后续判断。
type CitationConsistencyOutcome struct {
    Supported         bool          // 是否所有声明都被支撑（没有未支撑声明时为 true）
    SupportScore      float64       // 总体支撑分数（所有声明最佳分数的均值）
    UnsupportedClaims []string      // 未被支撑的声明列表，供前端展示和日志分析
    Version           string        // 校验规则版本，写入日志便于追溯
    Latency           time.Duration // 校验耗时，用于性能监控
    Error             string        // 错误信息，仅在配置非法降级时填写
}

// CitationConsistencyChecker 引用一致性校验器。
// 持有配置，提供 Check 方法对查询和候选文档做引用支撑打分。
type CitationConsistencyChecker struct {
    config CitationConsistencyConfig
}

// NewCitationConsistencyChecker 构造校验器。
// 输入：配置 config。如果 Threshold 非法（<=0 或 >1），自动回退到默认阈值 0.7，避免配置错误导致服务不可用。
// 输出：初始化好的校验器指针。
func NewCitationConsistencyChecker(config CitationConsistencyConfig) *CitationConsistencyChecker {
    // 防御性检查：阈值必须在 (0,1] 区间，否则用默认值兜底。
    if config.Threshold <= 0 || config.Threshold > 1 {
        config.Threshold = defaultCitationCheckThreshold
    }
    return &CitationConsistencyChecker{config: config}
}
```
**设计说明**:
- 引入版本号的目的是方便灰度发布新版本的校验规则，出现问题可以快速回滚
- 校验结果中包含耗时统计，方便性能监控和优化
- 构造函数会处理无效阈值，自动设置为默认值，避免配置错误导致服务不可用

### 5.5 引用一致性校验核心逻辑
```go
// Check 是引用一致性校验的主方法。
// 输入：用户查询 query、候选文档 docs。
// 输出：CitationConsistencyOutcome，包含总体支撑分数、未支撑声明列表、耗时等。
// 核心逻辑：把 query 拆成多个声明（claim），对每个声明在所有文档中找最佳匹配分，最终汇总成总体支撑分数。
func (c *CitationConsistencyChecker) Check(query string, docs []*schema.Document) CitationConsistencyOutcome {
    // 记录开始时间，用于计算校验耗时，方便性能监控。
    start := time.Now()
    // 防御性检查：校验器未初始化或功能未开启时，返回空结果（零值 Supported=false，但上游会视为未做校验）。
    if c == nil || !c.config.Enabled {
        return CitationConsistencyOutcome{}
    }
    // 版本号为空视为配置非法，返回 Supported=true（放行）并带错误信息，让上层感知但不阻塞主流程。
    if strings.TrimSpace(c.config.Version) == "" {
        return CitationConsistencyOutcome{
            Supported: true,
            Latency:   time.Since(start),
            Error:     ErrInvalidCitationConsistencyConfig.Error(),
        }
    }

    // 1. 从 query 中抽取关键声明（claim），每个 claim 是一个可独立匹配的语义单元。
    claims := extractCitationClaims(query)
    // 如果拆不出声明但 query 本身非空，把整个 query 作为唯一声明兜底，避免漏判。
    if len(claims) == 0 {
        trimmed := strings.TrimSpace(query)
        if trimmed != "" {
            claims = []string{trimmed}
        }
    }
    // query 完全为空时没有声明可校验，直接返回通过。
    if len(claims) == 0 {
        return CitationConsistencyOutcome{
            Supported: true,
            Version:   c.config.Version,
            Latency:   time.Since(start),
        }
    }

    // 2. 双重循环：外层遍历每个声明，内层遍历每个文档计算匹配分。
    //    docScores 记录每个文档在所有声明中的最高分（后续回注到文档元数据）。
    //    unsupportedClaims 收集低于阈值的声明。
    docScores := make([]float64, len(docs))
    unsupportedClaims := make([]string, 0, len(claims))
    totalScore := 0.0
    for _, claim := range claims {
        bestScore := 0.0
        for idx, doc := range docs {
            score := scoreCitationClaimAgainstDocument(claim, doc)
            // 记录该文档在所有声明中的最高分，用于后续标注引用质量。
            if score > docScores[idx] {
                docScores[idx] = score
            }
            // 记录当前声明在所有文档中的最高分，用于判断该声明是否被支撑。
            if score > bestScore {
                bestScore = score
            }
        }
        // 累加每个声明的最佳分，后面求均值得到总体支撑分数。
        totalScore += bestScore
        // 该声明在所有文档中的最高分仍低于阈值，视为未支撑。
        if bestScore < c.config.Threshold {
            unsupportedClaims = append(unsupportedClaims, claim)
        }
    }

    // 3. 总体支撑分数 = 所有声明最佳分的均值，反映 query 整体被文档支撑的程度。
    supportScore := 0.0
    if len(claims) > 0 {
        supportScore = totalScore / float64(len(claims))
    }

    // 4. 把每个文档的引用质量结果回注到元数据，供证据门禁、前端展示和日志使用。
    c.annotateDocuments(docs, docScores)

    return CitationConsistencyOutcome{
        Supported:         len(unsupportedClaims) == 0, // 没有未支撑声明才算通过
        SupportScore:      supportScore,
        UnsupportedClaims: unsupportedClaims,
        Version:           c.config.Version,
        Latency:           time.Since(start),
    }
}
```

**核心设计思路**:
- Claim拆分：把复杂的用户问题拆分成多个独立的关键点，分别做匹配
- 多维度打分：每个claim和文档的匹配分数由词项覆盖率、实体覆盖率、字符n-gram覆盖率加权组成
- 结果回注：把每个文档的引用质量结果写回元数据，方便后续证据门禁、前端展示和日志记录使用

### 5.6 Claim拆分和匹配逻辑
```go
// extractCitationClaims 从用户查询中抽取关键声明（claim）。
// 输入：原始查询 query。输出：去重后的声明列表（最多4个）。
// 目的是把自然语言问题拆成多个可独立匹配的语义单元，提高引用校验的准确率。
func extractCitationClaims(query string) []string {
    normalized := strings.TrimSpace(query)
    // 空查询没有声明可抽取。
    if normalized == "" {
        return nil
    }

    // 按换行符和标点符号拆分，把长问题切成多个短句。
    parts := strings.FieldsFunc(normalized, func(r rune) bool {
        return r == '\n' || r == '\r' || unicode.IsPunct(r)
    })
    claims := make([]string, 0, len(parts))
    // seen 用于按小写形式去重，避免相同声明重复参与打分。
    seen := make(map[string]struct{}, len(parts))
    for _, part := range parts {
        part = strings.TrimSpace(part)
        if part == "" {
            continue
        }
        // 拆分复合声明：包含 and/vs/对比 等连接词的短句再进一步拆开。
        for _, candidate := range splitCompositeClaim(part) {
            candidate = normalizeClaim(candidate)
            // 过滤掉太短或无意义的声明（如单个标点、停用词）。
            if !isMeaningfulClaim(candidate) {
                continue
            }
            key := strings.ToLower(candidate)
            // 跳过重复声明，避免同一语义单元被多次打分。
            if _, ok := seen[key]; ok {
                continue
            }
            seen[key] = struct{}{}
            claims = append(claims, candidate)
            // 最多取4个声明，平衡性能和效果——大部分用户问题的核心声明不超过4个。
            if len(claims) >= 4 {
                return claims
            }
        }
    }
    // 如果拆分后一个声明都没拿到，把整个 query 标准化后作为唯一声明返回，保证不漏判。
    if len(claims) == 0 {
        return []string{normalizeClaim(normalized)}
    }
    return claims
}

// splitCompositeClaim 拆分包含连接词的复合声明。
// 输入：单个短句 claim。输出：拆分后的候选声明列表。
// 只对长度>=12的短句做拆分，太短的短句不太可能是复合声明，避免误拆。
func splitCompositeClaim(claim string) []string {
    candidates := []string{claim}
    // 支持的连接词列表，覆盖中英文常见的对比/并列连接词。
    connectors := []string{" and ", " vs ", " versus ", " compare ", " 对比 ", " 以及 ", " 还有 "}
    // 逐个连接词尝试拆分：每轮用当前连接词切所有候选，结果进入下一轮。
    for _, connector := range connectors {
        next := make([]string, 0, len(candidates))
        for _, candidate := range candidates {
            // 短句不拆分，直接保留，避免把短词切碎导致匹配失效。
            if utf8.RuneCountInString(candidate) < 12 {
                next = append(next, candidate)
                continue
            }
            parts := strings.Split(candidate, connector)
            // 没切动说明不含该连接词，原样保留。
            if len(parts) == 1 {
                next = append(next, candidate)
                continue
            }
            // 切出来的非空部分加入候选，参与后续连接词的拆分。
            for _, part := range parts {
                part = strings.TrimSpace(part)
                if part != "" {
                    next = append(next, part)
                }
            }
        }
        candidates = next
    }
    return candidates
}

// normalizeClaim 标准化声明内容，去掉无意义的修饰，保留核心语义。
// 输入：原始声明 claim。输出：标准化后的声明。
// 移除疑问词前缀（如"什么是""how do"）是为了提高后续匹配的准确率，避免前缀干扰词项覆盖计算。
func normalizeClaim(claim string) string {
    claim = strings.TrimSpace(claim)
    // 去掉首尾的引号、括号等包裹符号。
    claim = strings.Trim(claim, `"'[](){}<>`)
    // 合并连续空白为单个空格，保证词项切分稳定。
    claim = strings.Join(strings.Fields(claim), " ")
    lower := strings.ToLower(claim)
    // 移除常见的疑问词前缀，这些前缀对匹配没有帮助反而会降低覆盖率。
    for _, prefix := range []string{
        "how does ", "how do ", "what is ", "what are ", "why does ", "why do ",
        "explain ", "describe ", "tell me ", "show me ", " 什么是 ", " 怎么 ", " 如何 ", " 为什么 "
    } {
        if strings.HasPrefix(lower, prefix) {
            claim = strings.TrimSpace(claim[len(prefix):])
            break
        }
    }
    return strings.TrimSpace(claim)
}
```
**设计说明**:
- Claim拆分的核心是把用户的自然语言问题转换成多个可以独立匹配的语义单元
- 移除疑问词前缀可以提高匹配的准确率，避免因为"什么是"、"如何"等前缀影响匹配结果
- 最多取4个声明是性能和效果的权衡，大部分用户问题的核心声明不会超过4个

### 5.7 引用支撑分数计算逻辑
```go
// scoreCitationClaimAgainstDocument 计算单个声明和单个文档的匹配分数。
// 输入：声明 claim、文档 doc。输出：0~1 的匹配分数，越高表示文档越能支撑该声明。
// 打分策略：先查完全包含（直接给高分），再用词项覆盖率(50%)+实体覆盖率(20%)+字符n-gram覆盖率(30%)加权。
func scoreCitationClaimAgainstDocument(claim string, doc *schema.Document) float64 {
    // 防御性检查：声明或文档为空时直接返回0，避免后续空指针或无效计算。
    if strings.TrimSpace(claim) == "" || doc == nil {
        return 0
    }
    content := strings.TrimSpace(doc.Content)
    if content == "" {
        return 0
    }

    // 标准化后做完全包含判断：如果文档正文（去掉空格标点后）完整包含声明，直接给0.98高分。
    // 这样可以优先处理最明确的匹配场景，避免后续加权计算把高分拉低。
    normalizedClaim := normalizeForComparison(claim)
    normalizedContent := normalizeForComparison(content)
    if normalizedClaim == "" || normalizedContent == "" {
        return 0
    }
    if strings.Contains(normalizedContent, normalizedClaim) {
        return 0.98
    }

    // 词项覆盖率：声明中的有效词项有多少出现在文档里。权重50%，是最主要的匹配信号。
    claimTokens := meaningfulTokens(claim)
    contentTokens := meaningfulTokens(content)
    lexicalCoverage := tokenCoverage(claimTokens, contentTokens)

    // 实体覆盖率：声明中的实体词（数字、专有名词等）有多少出现在文档里。权重20%，强化关键信息匹配。
    claimEntities := extractEntityTerms(claim)
    contentEntities := extractEntityTerms(content)
    entityCoverage := tokenCoverage(claimEntities, contentEntities)

    // 字符3-gram覆盖率：按3个字符一组比较，对中文和形态变化更鲁棒。权重30%，弥补词项切分的不足。
    charCoverage := characterNGramCoverage(normalizedClaim, normalizedContent, 3)
    
    // 三维度加权求和得到基础分。
    score := (lexicalCoverage * 0.5) + (entityCoverage * 0.2) + (charCoverage * 0.3)

    // 特殊情况加分：覆盖业务中常见的高匹配场景，保证这些场景能超过阈值。
    switch {
    // 声明的所有词项都在文档中出现，视为强匹配，至少给0.9。
    case lexicalCoverage >= 1 && len(claimTokens) > 0:
        score = maxCitationFloat64(score, 0.9)
    // 词项和实体覆盖率都>=0.8，视为较高匹配，至少给0.85。
    case lexicalCoverage >= 0.8 && entityCoverage >= 0.8:
        score = maxCitationFloat64(score, 0.85)
    // 所有实体都匹配上，视为关键信息命中，至少给0.82。
    case entityCoverage >= 1 && len(claimEntities) > 0:
        score = maxCitationFloat64(score, 0.82)
    }

    // 防御性裁剪：确保分数不超过1。
    if score > 1 {
        return 1
    }
    return score
}

// normalizeForComparison 标准化文本用于完全包含比较。
// 输入：原始文本。输出：全小写、去掉所有空格和标点的纯字符序列。
// 去掉空格和标点是为了让"支持 退货"和"支持退货"能匹配上，提高包含判断的召回率。
func normalizeForComparison(text string) string {
    var builder strings.Builder
    // 预分配容量，减少扩容开销。
    builder.Grow(len(text))
    for _, r := range strings.ToLower(text) {
        // 跳过空格和标点，只保留字母数字和中文等有效字符。
        if unicode.IsSpace(r) || unicode.IsPunct(r) {
            continue
        }
        builder.WriteRune(r)
    }
    return builder.String()
}
```
**设计说明**:
- 多维度加权打分的目的是提高匹配的准确率，避免单一维度的误判
- 完全包含的情况直接给高分，优先处理这种明确的匹配
- 特殊情况加分规则是基于业务经验的优化，覆盖一些常见的高匹配场景

### 5.8 API层拒答模板生成逻辑
```go
// buildStandardRefusalPayload 根据证据门禁结果构建标准拒答响应。
// 输入：证据门禁结果 outcome。输出：拒答载荷指针，未拒答时返回 nil。
// 放在 API 层而不是检索层，是为了把"面向用户的文案"和"底层算法判断"解耦，方便多语言和文案调整。
func buildStandardRefusalPayload(outcome retrieval.EvidenceGateOutcome) *refusalPayload {
    // 未被拒答时不需要生成拒答载荷，直接返回 nil。
    if !outcome.Refused() {
        return nil
    }

    // 把内部枚举值转换成用户友好的中文描述，拼进拒答提示语。
    reasonLabel := normalizeRefusalReason(outcome.RefusalReason)
    return &refusalPayload{
        Reason:               outcome.RefusalReason,            // 原始枚举值，供前端逻辑判断和日志统计
        Message:              fmt.Sprintf("当前知识库证据不足，暂时不能可靠回答这个问题。触发原因：%s。", reasonLabel), // 面向用户的中文提示
        Suggestions:          refusalSuggestions(outcome.RefusalReason), // 针对拒答原因的改进建议
        CitationSupportScore: outcome.CitationSupportScore,     // 引用支撑分数，供前端展示证据强弱
    }
}

// normalizeRefusalReason 把内部拒答原因枚举转换成用户友好的中文描述。
// 输入：内部枚举字符串 reason。输出：中文描述。
// 内部枚举和展示文案分离，方便后续多语言支持和文案调整时不影响逻辑。
func normalizeRefusalReason(reason string) string {
    switch strings.TrimSpace(reason) {
    case retrieval.RefusalReasonNoRetrievalHit:
        return "未检索到可用证据"
    case retrieval.RefusalReasonLowRerankConfidence:
        return "候选证据置信度不足"
    case retrieval.RefusalReasonInsufficientCitationCover:
        return "引用覆盖不足"
    case retrieval.RefusalReasonContradictoryEvidence:
        return "候选证据存在冲突"
    case retrieval.RefusalReasonOutOfKBScope:
        return "问题超出知识库覆盖范围"
    default:
        // 枚举值为空时的兜底文案，避免前端展示空白。
        if strings.TrimSpace(reason) == "" {
            return "证据校验未通过"
        }
        // 未知枚举值原样返回，保证不丢信息。
        return strings.TrimSpace(reason)
    }
}

// refusalSuggestions 根据拒答原因生成针对性的改进建议。
// 输入：内部枚举字符串 reason。输出：建议列表。
// 不同原因给不同建议，帮助用户针对性优化查询或补充材料。
func refusalSuggestions(reason string) []string {
    // 基础建议：所有拒答原因都适用。
    base := []string{
        "补充更相关的知识库文档后再试",
        "把问题缩小到更具体的模块、版本或场景",
    }

    switch strings.TrimSpace(reason) {
    // 没召回或超纲：建议用户确认问题是否在知识库范围内。
    case retrieval.RefusalReasonNoRetrievalHit, retrieval.RefusalReasonOutOfKBScope:
        return append(base, "确认问题是否属于当前知识库范围")
    // 引用覆盖不足：建议上传带明确出处的材料，提升引用可溯源性。
    case retrieval.RefusalReasonInsufficientCitationCover:
        return append(base, "优先上传包含明确章节、文件名或原始出处的材料")
    // 证据冲突：建议补充权威版本，消除矛盾来源。
    case retrieval.RefusalReasonContradictoryEvidence:
        return append(base, "补充权威版本文档，或明确你希望采用的规范来源")
    default:
        return base
    }
}
```
**设计说明**:
- 拒答模板生成逻辑放在API层而不是检索层，是为了实现业务逻辑和底层算法的解耦
- 内部枚举和用户友好描述分离，方便后续多语言支持和文案调整
- 针对不同拒答原因给出不同的改进建议，提升用户体验

## 6. 专业字段和设计细节拆解

### 6.1 动态阈值调整逻辑
系统会根据查询类型自动调整阈值的敏感度：
```go
// evidenceSensitivityMultiplier 根据查询特征返回阈值放大系数（与 5.3 节同一段代码）。
// 宽泛/短/原因类查询更容易产生幻觉，系数>1 表示需要更高的证据标准。返回值范围 [1, 1.25]。
func evidenceSensitivityMultiplier(query string) float64 {
    trimmed := strings.TrimSpace(query)
    // 空查询不做任何放大，用默认阈值即可。
    if trimmed == "" {
        return 1
    }

    multiplier := 1.0
    // termCount 按空格切分的词数，用于判断是否短查询；runeCount 是 Unicode 字符数，对中文更准确。
    termCount := len(strings.Fields(trimmed))
    runeCount := utf8.RuneCountInString(trimmed)

    // 宽泛查询（如"这个产品好吗"）语义模糊，更容易产生主观编造，阈值提高12%。
    if isBroadQuery(trimmed) {
        multiplier += 0.12
    }
    // 短查询信息量少，匹配容易误命中，阈值提高5%。
    if runeCount <= 12 || termCount <= 2 {
        multiplier += 0.05
    }
    // 原因/对比类查询需要更强的证据支撑才能准确回答，阈值提高5%。
    if containsAnyFold(trimmed, "how", "why", "compare", "difference", "区别", "对比", "怎么", "如何", "为什么") {
        multiplier += 0.05
    }

    // 上限1.25：三个条件全命中也只到1.22，留余量防止极端查询把阈值抬太高导致正常问题也被拒。
    return math.Min(multiplier, 1.25)
}
```
这个设计的原因是：宽泛查询、短查询和原因类查询更容易产生幻觉，所以需要更高的证据标准。比如用户问"这个产品好吗？"这种宽泛的问题，需要更多的证据才能回答，否则很容易产生不符合事实的主观评价。

### 6.2 矛盾证据检测逻辑
系统会检查高分文档之间是否存在明显矛盾：
```go
// hasContradictoryEvidence 检查高分文档之间是否存在明显矛盾。
// 输入：用户查询 query、候选文档 docs、最低分阈值 minScore。
// 输出：true 表示存在矛盾。用否定词检测作为启发式规则，性能好且覆盖大部分业务场景。
func hasContradictoryEvidence(query string, docs []*schema.Document, minScore float64) bool {
    // 少于2个文档不可能存在矛盾，直接返回false。
    if len(docs) < 2 {
        return false
    }

    // 筛选出达到分数阈值的高分文档，只有高分文档之间的矛盾才有意义。
    candidates := make([]*schema.Document, 0, len(docs))
    for _, doc := range docs {
        // 防御性检查：跳过空文档，避免后续取元数据时空指针。
        if doc == nil {
            continue
        }
        // 优先取 rerank_score，没有则退回 score，保证能拿到一个分数。
        score := getFloatMetadataValue(doc, "rerank_score")
        if score <= 0 {
            score = getFloatMetadataValue(doc, "score")
        }
        if score >= minScore {
            candidates = append(candidates, doc)
        }
    }
    // 高分文档不足2个，无法构成矛盾对。
    if len(candidates) < 2 {
        return false
    }

    // 按分数从高到低排序，取前两名做矛盾对比。
    sort.SliceStable(candidates, func(i, j int) bool {
        return computeMaxEvidenceScore([]*schema.Document{candidates[i]}) > computeMaxEvidenceScore([]*schema.Document{candidates[j]})
    })

    queryTokens := tokenize(query)
    first := candidates[0]
    second := candidates[1]
    // 两个文档都必须和查询相关，否则矛盾检测没有意义（不相关的文档矛盾不影响回答）。
    if !docTouchesQuery(first, queryTokens) || !docTouchesQuery(second, queryTokens) {
        return false
    }

    // 启发式矛盾检测：一个文档含否定词、另一个不含，视为存在矛盾。
    // 比如"支持退货"和"不支持退货"通过否定词检测就能快速识别。复杂语义矛盾后续可扩展模型判断。
    return containsNegationCue(first.Content) != containsNegationCue(second.Content)
}
```
这里用否定词匹配作为矛盾检测的启发式规则，虽然不是100%准确，但在大部分业务场景下足够用，而且性能很好。比如一个文档说"支持7天无理由退货"，另一个说"不支持7天无理由退货"，通过否定词检测就能快速识别出矛盾。对于更复杂的语义矛盾，可以后续扩展接入模型判断。

### 6.3 引用支撑分数计算逻辑
系统只看前3条高分文档的引用质量：
```go
// computeCitationSupportScore 计算引用支撑分数（只看前3条高分文档）。
// 输入：候选文档 docs（已按分数从高到低排序）。输出：0~1 的支撑分数，表示前3条中有多少条具备可引用的元数据。
// 只看前3条是因为模型生成回答时主要依赖前3条高分文档，后面的影响很小，这样既保证效果又提高性能。
func computeCitationSupportScore(docs []*schema.Document) float64 {
    // 防御性检查：没有文档时分数为0。
    if len(docs) == 0 {
        return 0
    }

    // 只取前3条（或不足3条时取全部），避免遍历全部文档带来不必要的性能开销。
    limit := minInt(len(docs), 3)
    citableCount := 0
    for i := 0; i < limit; i++ {
        doc := docs[i]
        // 防御性检查：跳过空文档。
        if doc == nil {
            continue
        }
        // 检查文档是否具备可引用的定位信息：document_id 必须有值，且 chunk_id 或 doc.ID 至少有一个非空。
        // 这些字段是前端展示引用来源、用户溯源验证的必要信息。
        documentID := getFloatMetadataValue(doc, "document_id")
        chunkID := strings.TrimSpace(firstNonEmptyMetadata(doc, "chunk_id"))
        if documentID > 0 && (chunkID != "" || strings.TrimSpace(doc.ID) != "") {
            citableCount++
        }
    }
    // 支撑分数 = 可引用文档数 / 检查的文档数，反映前3条文档的引用质量。
    return float64(citableCount) / float64(limit)
}
```
这个设计的原因是：实际生成回答时，模型主要依赖前3条高分文档，后面的文档影响很小，所以只需要检查前3条即可。这样既保证了效果，又提高了性能。

### 6.4 拒答原因标准化设计
本项目所有拒答原因都使用标准化的枚举值，而不是直接返回字符串，这个设计有三个好处：
1. **日志统计方便**: 可以直接按枚举值统计不同拒答原因的占比，不用做字符串匹配
2. **前端展示友好**: 前端可以根据枚举值展示不同的图标和样式，不用做复杂的文案解析
3. **多语言支持**: 可以根据用户的语言环境返回不同的文案描述，内部逻辑不需要改动

### 6.5 降级策略设计
当证据门禁出现错误时（比如配置错误、依赖服务不可用），系统会返回`degraded_pass`状态，而不是直接拒答，这个设计的考虑是：
1. **可用性优先**: 证据门禁是提升回答质量的功能，不是核心路径，不能因为它的故障导致整个检索服务不可用
2. **可观测**: 降级状态会被记录到日志中，可以通过监控及时发现问题
3. **可配置**: 如果业务场景要求严格，也可以配置成降级时直接拒答，默认采用可用性优先的策略

### 6.6 多租户阈值隔离设计
本项目支持不同租户配置不同的拒答阈值，这个设计是为了适配不同租户的需求：
1. **金融/法律租户**可以配置更高的阈值，严格控制幻觉风险
2. **通用客服租户**可以配置较低的阈值，提高回答覆盖率
3. **测试租户**可以配置特殊的阈值，用于功能测试和效果验证

实现方式是在租户配置中保存自定义的阈值，检索时根据租户ID加载对应的配置，而不是使用全局配置。

## 7. 当时 AI 为什么可能会这样设计

这套设计的核心思路是"**先可治理，再优化效果**"，主要考虑了以下几点：

### 7.1 为什么用规则而不是模型做证据门禁
1. **性能**: 规则判断的性能远高于模型调用，不会增加检索响应时间，适合高并发场景
2. **可解释性**: 规则的判断逻辑是明确的，出现问题可以快速定位原因，模型的判断是黑盒，难排查
3. **成本**: 规则不需要额外的模型调用费用，降低系统运行成本
4. **稳定性**: 规则的行为是固定的，不会因为模型版本升级而出现不可预期的变化
5. **可控性**: 规则可以通过配置快速调整，不需要重新训练模型，适合快速迭代和灰度发布

### 7.2 为什么拒答时清空items而不是保留弱证据
如果拒答时同时返回弱证据，会出现两个问题：
1. **前端歧义**: 前端不知道是优先展示拒答提示，还是优先展示检索结果，容易出现交互混乱
2. **模型滥用**: 上层模型调用方可能忽略拒答状态，仍然使用弱证据生成回答，导致幻觉
3. **用户体验差**: 用户会困惑"既然有结果，为什么说回答不了"，降低对系统的信任

所以采用更严格的设计：一旦拒答，就清空结果列表，明确进入拒答状态。

### 7.3 为什么引用校验只做在检索层而不是生成层
1. **复用性**: 检索层的校验结果可以被多个生成服务复用，不需要每个生成服务都做一遍
2. **性能**: 检索阶段已经有了候选文档，直接做校验不需要额外的IO开销
3. **拒答判断**: 引用校验结果是证据门禁的输入，需要在检索阶段完成才能判断是否拒答
4. **缓存友好**: 校验结果可以和检索结果一起缓存，提高后续相同查询的响应速度

### 7.4 为什么要引入校验规则版本号
1. **灰度发布**: 可以给部分用户灰度新版本的校验规则，出现问题可以快速回滚
2. **效果对比**: 可以同时运行多个版本的校验规则，对比不同版本的拒答率和准确率
3. **问题追溯**: 日志中记录了版本号，出现问题可以快速定位是哪个版本的规则导致的
4. **迭代优化**: 可以持续优化校验规则，不用担心破坏现有线上服务

## 8. 如何让 AI 在本项目里复现或扩展这个功能

如果你需要让AI帮你复现或扩展这套能力，可以使用下面的提示词模板：

### 8.1 理解现有实现的提示词
```
请先阅读本项目中 Grounding、Citation 和拒答相关的代码：
1. backend/internal/milvus/retrieval/evidence_gate.go
2. backend/internal/milvus/retrieval/citation_consistency.go
3. backend/api/handler/kb/handler_refusal.go
4. 相关的配置文件和设计文档

请输出：
1. 当前的完整执行链路和数据流向
2. 涉及的所有配置项和默认值
3. 核心数据结构和字段含义
4. 不能破坏的对外API契约和日志字段
5. 你理解的核心设计思路和取舍
```

### 8.2 调整拒答阈值的提示词
```
当前我们的全局拒答阈值是：
- 最低重排分数：0.55
- 最低证据密度：0.2
- 最低引用覆盖率：0.5

现在我们需要给金融类租户配置更严格的阈值，要求幻觉率降低30%，同时拒答率上升不超过10%。

请输出：
1. 建议调整的阈值数值
2. 调整的理由和潜在风险
3. 需要配套做的测试用例（至少10个）
4. 线上灰度发布方案
5. 效果监控指标和告警规则
```

### 8.3 新增自定义拒答原因的提示词
```
我们需要新增一个拒答原因：`SensitiveContent`，当用户查询包含敏感内容时触发拒答。

请输出：
1. 完整的代码改动点（从配置、检索层到API层）
2. 需要新增的字段和枚举值
3. 配套的测试用例
4. 前端展示文案和建议
5. 日志统计和监控方案
```

### 8.4 接入模型做引用校验的扩展方案提示词
```
我们希望在现有规则校验的基础上，新增模型辅助的引用一致性校验，对于规则判断为低质量的引用，再调用模型做二次确认。

请输出：
1. 扩展方案的整体架构
2. 和现有流程的集成方式
3. 性能优化方案（比如异步校验、缓存）
4. 降级策略
5. 效果评估指标
```

### 8.5 自定义阈值规则的实现提示词
```
我们需要支持按知识库配置不同的拒答阈值，不同的知识库可以有不同的重排分数、证据密度和引用覆盖率要求。

请输出：
1. 数据结构设计
2. 配置加载流程
3. 代码改动点
4. 灰度发布方案
5. 回滚策略
```

## 9. 如何检查 AI 写得对不对

| 检查项 | 为什么重要 | 验证方法 |
|---|---|---|
| 所有新逻辑是否都有对应的开关配置 | 方便线上灰度和回滚，避免影响现有服务 | 检查配置文件和配置加载代码，确认新增的功能有独立的开关，可以独立开启和关闭 |
| 所有中间结果是否都记录到了SearchMetrics和审计日志 | 方便后续排查问题和做质量统计 | 检查代码中是否把所有新的指标（比如新增的拒答原因、校验分数）都记录到了metrics和日志中 |
| 错误处理是否都有降级逻辑，不会直接抛出异常中断正常流程 | 确保校验逻辑出错不会影响整个检索服务 | 模拟各种错误场景（比如配置错误、依赖不可用），确认系统可以正常返回结果，不会报错 |
| 是否保留了所有现有对外API契约，没有破坏性变更 | 避免影响前端和其他调用方 | 检查API响应结构，确认原有字段没有被修改或删除，新增字段是可选的 |
| 新增的阈值是否都做了参数校验，确保在0~1范围内 | 防止配置错误导致的异常行为 | 检查配置校验代码，确认所有新增的数值型配置都有范围校验，不会出现无效值 |
| 新增的逻辑是否都有对应的单元测试 | 确保逻辑正确，后续改动不会破坏现有功能 | 检查单元测试覆盖率，确认新增的代码分支都有对应的测试用例 |
| 性能开销是否在可接受范围内（建议<10ms/请求） | 避免影响整体检索响应速度 | 做性能压测，确认新增逻辑带来的耗时增加在可接受范围内 |
| 是否支持多租户隔离 | 满足不同租户的差异化需求 | 确认新增的配置可以按租户维度配置，不同租户之间不会互相影响 |
| 日志是否包含足够的排查信息 | 方便线上问题排查 | 检查日志输出，确认包含版本号、配置值、中间计算结果等必要信息 |
| 降级逻辑是否符合预期 | 确保故障时系统可以正常运行 | 模拟功能故障，确认降级策略符合业务预期 |

## 10. 常见问题和排障方法

### 10.1 问题：应该通过的查询被误拒答了
**可能原因**:
- 阈值设置过高
- 查询被判定为宽泛/短/原因类查询，阈值被动态提高了
- 文档的`document_id`或`chunk_id`缺失，导致引用覆盖率不够
- 引用校验的claim拆分不正确，导致匹配失败
- 文档内容和查询的匹配度计算有误

**排查方法**:
1. 查看检索日志中的`refusal_reason`字段，明确拒答原因
2. 查看`citation_support_score`、`max_rerank_score`、`evidence_density`等指标，判断哪个阈值没有达标
3. 检查文档元数据是否完整，是否有`document_id`和`chunk_id`
4. 查看`unsupported_claims`字段，判断claim拆分是否正确
5. 适当降低对应阈值，或者调整动态阈值的敏感度系数
6. 优化claim拆分规则或匹配算法，提高匹配准确率

### 10.2 问题：证据不足的查询没有被拒答
**可能原因**:
- 证据门禁开关没有开启
- 阈值设置过低
- 出现了错误，导致降级为通过模式
- 查询被判定为非敏感类型，阈值被动态降低了
- 矛盾检测规则没有识别出冲突的证据

**排查方法**:
1. 检查配置中`enable_evidence_refusal`是否为true
2. 查看日志中的`evidence_gate_result`字段，是否是`degraded_pass`状态
3. 查看`evidence_gate_error`字段，是否有错误信息
4. 检查查询是否符合动态阈值调整的条件，是否被降低了阈值
5. 优化矛盾检测规则，提高冲突识别率
6. 适当提高对应阈值

### 10.3 问题：引用支撑分数不准确
**可能原因**:
- Claim拆分逻辑没有覆盖当前查询的句式
- 匹配规则对中文的适配不够好
- 阈值设置不合理
- 实体识别规则没有覆盖当前领域的术语

**排查方法**:
1. 查看日志中的`unsupported_claims`字段，判断claim拆分是否正确
2. 调整`scoreCitationClaimAgainstDocument`函数中的权重参数
3. 适当调整`citation_check_threshold`阈值
4. 优化实体识别规则，添加领域术语
5. 考虑引入模型辅助校验，提高复杂场景的准确率

### 10.4 问题：拒答率过高
**可能原因**:
- 阈值设置过高
- 知识库内容不足，很多问题没有相关文档
- 检索召回效果不好，相关文档没有被召回
- 动态阈值调整过于严格

**优化方案**:
1. 适当降低阈值，平衡拒答率和回答覆盖率
2. 补充知识库内容，完善知识覆盖
3. 优化检索召回策略，提高召回准确率
4. 调整动态阈值的敏感度系数，降低严格程度
5. 引入降级回答机制，对于部分拒答的查询，可以返回参考内容同时提示用户谨慎参考

### 10.5 问题：拒答率过低，幻觉率高
**可能原因**:
- 阈值设置过低
- 证据门禁的判断逻辑不够严格
- 引用校验的规则太宽松

**优化方案**:
1. 适当提高阈值，提高证据标准
2. 优化证据门禁的判断逻辑，增加更多的判断条件
3. 提高引用校验的阈值，加强引用质量要求
4. 引入模型辅助校验，对高风险查询做二次确认

### 10.6 不同业务场景的阈值推荐配置
| 业务场景 | 最低重排分数 | 最低证据密度 | 最低引用覆盖率 | 适用行业 |
|---|---|---|---|---|
| 严格合规场景 | 0.7 | 0.4 | 0.8 | 金融、法律、医疗 |
| 企业内部场景 | 0.55 | 0.2 | 0.5 | 内部知识库、办公助手 |
| 通用客服场景 | 0.5 | 0.15 | 0.4 | 电商客服、智能助手 |
| 低风险问答场景 | 0.4 | 0.1 | 0.3 | 常识问答、娱乐场景 |

## 11. 企业级落地最佳实践

### 11.1 灰度上线流程
这套能力上线时建议采用灰度发布流程，避免影响现有服务：
1. **第一阶段（全量关闭）**: 功能开关全部关闭，收集基线数据（回答率、准确率、用户反馈）
2. **第二阶段（灰度10%）**: 给10%的流量开启功能，对比实验组和对照组的指标差异
3. **第三阶段（灰度50%）**: 扩大灰度范围到50%，持续观察指标变化
4. **第四阶段（全量上线）**: 确认指标符合预期后全量上线
5. **持续优化**: 根据线上数据持续调整阈值和规则

### 11.2 效果监控指标
上线后需要持续监控以下指标：
1. **拒答率**: 被拒答的请求占总请求的比例
2. **拒答原因分布**: 不同拒答原因的占比，用于定位问题
3. **回答准确率**: 回答正确的请求占总请求的比例
4. **幻觉率**: 出现幻觉的回答占总回答的比例
5. **用户满意度**: 用户对回答的满意度评分
6. **校验耗时**: 引用一致性校验的平均耗时和P99耗时
7. **降级率**: 出现降级的请求占总请求的比例

### 11.3 AB测试方案
在调整阈值或规则时，建议采用AB测试方案评估效果：
1. 随机划分流量为实验组和对照组，两组流量比例相同
2. 实验组使用新的阈值或规则，对照组使用原有配置
3. 持续运行至少7天，覆盖不同的用户流量高峰
4. 对比两组的拒答率、准确率、幻觉率、用户满意度等指标
5. 确认新方案效果更好后再全量上线

### 11.4 幻觉防控体系建设
Grounding、Citation和拒答只是幻觉防控体系的一部分，完整的企业级幻觉防控体系还应该包括：
1. **入库阶段**: 文档质量校验、去重、版本管理
2. **检索阶段**: 多轮检索、结果融合、质量过滤
3. **生成阶段**: 生成时的引用校验、事实一致性校验
4. **输出阶段**: 敏感内容检测、风险内容拦截
5. **反馈阶段**: 用户反馈收集、bad case标注、规则迭代

## 12. 本节总结和练习

### 核心总结
1. **企业级RAG的核心要求是"负责任地回答"，而不是"尽可能回答"**: 宁可拒答，也不要给用户错误的信息
2. **Grounding、Citation、拒答是三位一体的能力**: Grounding确保答案有依据，Citation确保依据可溯源，拒答确保没依据时不乱答
3. **实现上要优先考虑可治理性**: 先做可开关、可配置、可观测，再优化效果，不要一开始就追求"最智能"的方案
4. **规则优先，模型兜底**: 轻量级规则能解决的问题就用规则，规则解决不好的场景再考虑引入模型，平衡效果和成本
5. **灰度上线，数据驱动**: 任何调整都要经过灰度验证，用数据评估效果，避免主观判断导致的问题

### 练习题目
1. 找到项目中的配置文件，把证据门禁开关打开，分别用"严格合规"和"通用客服"的阈值配置，测试同一个查询的返回结果差异
2. 找一个应该被拒答的查询，查看完整的检索日志，确认各个指标的数值和拒答原因是否符合预期
3. 尝试修改动态阈值的敏感度系数，看看对不同类型查询的拒答结果有什么影响
4. 给证据门禁增加一个新的拒答原因：`SensitiveContent`，当查询包含敏感关键词时触发拒答
5. 设计一个灰度上线方案，把引用一致性校验功能上线到生产环境，要求影响面不超过10%的用户
6. 设计一个AB测试方案，对比两套不同阈值的效果，需要明确要收集哪些指标，怎么判断哪个方案更好
7. 尝试优化矛盾检测逻辑，提高冲突识别的准确率，比如增加更多的否定词和反义词规则
