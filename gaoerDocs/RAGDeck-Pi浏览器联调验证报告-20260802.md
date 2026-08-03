# RAGDeck-Pi 浏览器联调验证报告

## 一、验收结论

本次在本地真实页面完成了 RAGDeck 检索、切片展示、`request_id` 贯通和链路分析验证。

| 验收层级 | 结论 | 说明 |
| --- | --- | --- |
| RAGDeck 管理端页面 | PASS | 页面可正常访问，知识库可选择，检索实验室可执行真实检索。 |
| 真实检索与切片返回 | PASS | 问题提交后返回 3 个真实切片，切片 ID、来源文件和相关度可见。 |
| 请求编号与 Trace 贯通 | PASS | 检索结果、链路分析、检索日志均可使用同一个 `request_id` 定位。 |
| 正常链路诊断事实 | PASS | 链路明细已返回，页面显示无降级；Dense、Sparse、TopK、Evidence Gate、Citation Check 等事实可查看。 |
| Pi 与 RAGDeck 后端协议联调 | PASS（引用既有验收） | 此前真实 HTTP 九场景已全部通过；本轮没有重复调用模型或付费 Token。 |
| 浏览器内完整 Agent 演示 | PARTIAL PASS | 当前页面没有展示 Pi 的最终答案、引用校验、`reliability`、`confidence`、findings 和 suggestions，因此不能把本轮页面验证写成完整的 Pi Agent 可视化验收。 |

综合结论：底层联调链路已经成立，RAGDeck 的检索和 Trace 可视化可用；如果目标是给产品、评审人或面试官现场演示“Agent 如何根据指标判断并给出优化建议”，还需要补一个面向 Agent 诊断报告的页面。

## 二、验证环境与边界

- 验证日期：2026-08-02
- RAGDeck 管理端：`http://localhost:3003`
- 知识库：`pi-stage1-ragdeck`
- KB ID：`9`
- 验证问题：`试用期员工审批流程是什么？`
- request_id：`05ad4e28-ab43-4b16-b115-eefcd6e8204f`
- 验证方式：浏览器真实页面操作，未使用 Mock 响应

本轮保持只读验证：没有创建 API Key，没有修改数据库、配置、代码、`.env` 或 migration，没有保存为评测样本，没有调用真实模型或消耗付费 Token，也没有 commit 或 push。

## 三、实际操作步骤

1. 打开 RAGDeck 管理端首页，确认当前知识库为 `pi-stage1-ragdeck`。
2. 进入检索实验室，输入问题“试用期员工审批流程是什么？”。
3. 点击“开始检索验证”，检查真实返回的切片、来源文件和相关度。
4. 点击“查看链路分析”，检查问题改写、Dense/Sparse 路线、TopK 决策、耗时、Evidence Gate 和 Citation Check。
5. 点击“查看链路追踪”，使用同一个 request_id 定位检索日志，确认状态和落库结果。

## 四、真实检索结果

页面返回 3 个切片，来源均为 `pi-stage1-ragdeck-test.md`。

| 排序 | chunk_id | 最终相关度 |
| --- | --- | --- |
| 1 | `doc-7-child-003` | `0.5943478260869565` |
| 2 | `doc-7-child-002` | `0.4149968552030677` |
| 3 | `doc-7-child-000` | `0.3760869565217391` |

这次问题与测试知识库中的联调说明并不匹配，但系统仍返回了 3 个相关度不高的切片。这说明检索链路是通的，同时也暴露出当前 Evidence Gate 未启用时，对“知识库没有答案”的问题缺少前置拦截。

## 五、链路分析结果

### 5.1 基本信息

- 原始问题：`试用期员工审批流程是什么？`
- 改写后问题：`试用期员工审批流程是什么`
- KB：`9`
- 链路明细：已返回
- 降级信息：`none`
- 创建时间：`2026-08-02T19:12:47.751+08:00`

### 5.2 Dense 与 Sparse

Dense 路线贡献 3 个最终结果，耗时 209 ms。页面展示的候选包括：

| 候选 | Dense 分数 |
| --- | --- |
| `doc-7-child-003` | `0.3928` |
| `doc-7-child-002` | `0.3587` |
| `doc-7-child-001` | `0.3098` |
| `doc-7-child-000` | `0.2616` |

Sparse 路线贡献 0 个结果，耗时 48 ms，页面显示无命中文档。

### 5.3 TopK 与质量控制

- 候选召回数：10
- 最终返回数：3
- TopK 决策原因：`short_precise_query`
- Evidence Gate：`disabled`
- Evidence Gate 阈值：最低重排得分 0.55、最低证据密度 0.2、最低引用覆盖率 0.5
- 拒答模板版本：`phase3-standard-refusal-v1`
- Citation Check：`false`
- 引用支持得分：页面暂未返回
- 未支持陈述：`none`
- 引用检查版本：页面暂未返回

页面明确提示“当前版本暂未返回更细粒度的引用片段对照信息”。因此这里只能确认 Citation Check 的状态，不能从页面审计每条回答与每个切片之间的逐句对应关系。

### 5.4 检索日志

在“检索链路追踪”页面通过同一 request_id 定位到本次请求：

- 状态：`success`
- 返回上限：5
- 返回数量：3
- 总耗时：238 ms
- 语义缓存：未命中
- 向量缓存：未命中
- 创建时间：`2026-08-02 19:12:47`

这证明本次检索不是页面静态演示数据，request_id 已进入实际检索日志并可追踪。

## 六、浏览器页面发现的问题

1. 当前知识库不包含“试用期员工审批流程”的答案，但仍返回了 3 个低相关联调切片。Evidence Gate 为 `disabled`，页面没有阻止模型基于弱证据继续回答。
2. Citation Check 显示为 `false`，但页面没有返回支持得分、检查版本和细粒度引用片段，用户暂时看不出“为什么不通过”。
3. 当前页面没有展示 `retrieval-diagnosis-v1` 的 compact 诊断报告，也没有展示 `TRACE_INCOMPLETE`、`TOPK_TRUNCATION_RISK`、`PIPELINE_DEGRADED`、`EVIDENCE_INSUFFICIENT` 等问题码。
4. 当前页面没有展示 Pi Agent 的最终答案、有效 citations、`reliable / warning / unreliable / insufficient_evidence`、置信度和优化建议。
5. 因此，现有页面适合排查 RAGDeck 检索链路，但还不适合完整演示“RAGDeck 提供客观指标，Pi Agent 结合模型作出判断并告诉用户如何优化”的闭环。

## 七、与此前九场景验收的关系

此前已使用真实 HTTP 完成九场景验收，包括正常检索、TopK 风险、Reranker fallback、Evidence Gate 拒答、Trace 不完整、非法引用、越权访问、diagnosis 不可用降级和 diagnosis 取消，结论为九场景全部 PASS。

本次浏览器验证不是对九场景的重复执行，而是补充证明：

- 管理端真实检索入口可用；
- 切片与嵌套 citation 对应的 ID 能够在页面查看；
- request_id 能从检索实验室贯通到链路分析和检索日志；
- 正常链路能够显示真实候选、耗时、TopK 和降级事实。

二者合并后，可以判断底层协议和诊断流程已经通过，但产品层仍缺少 Pi 诊断报告的可视化出口。

## 八、下一步建议

建议新增一个“Agent 诊断演示页”，按一次请求从上到下展示：

1. 用户问题；
2. RAGDeck 返回的切片与相关度；
3. RAGDeck diagnosis findings、severity、status 和证据；
4. Pi Agent 最终答案；
5. 经过校验后保留的 citations；
6. reliability 与 confidence；
7. 面向用户的优化建议；
8. request_id 和“查看 RAGDeck 链路”的跳转入口。

建议首个演示版本至少准备三类问题：有明确证据、无证据应拒答、检索链路发生降级。这样非研发人员能直接理解 Agent 不只是回答问题，还能判断答案是否可靠、为什么不可靠以及下一步怎么优化。

## 九、截图证据

### 截图 1：RAGDeck 首页与当前知识库

![RAGDeck 首页](./evidence/pi-ragdeck-browser-20260802/01-dashboard.png)

### 截图 2：真实检索结果与三个切片

![真实检索结果](./evidence/pi-ragdeck-browser-20260802/02-retrieval-results.png)

### 截图 3：完整链路分析

![检索链路分析](./evidence/pi-ragdeck-browser-20260802/03-chain-analysis.png)
