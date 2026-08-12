# RAGDeck-Pi 完整页面联调验收报告（2026-08-03）

## 1. 最终结论

**PARTIAL PASS**

核心业务链路已真实跑通：RAGDeck 管理页面提交问题后，Pi Agent 依次执行 `retrieve_knowledge`、RAGDeck `POST /v1/retrieve`、诊断读取、真实模型生成、`submit_rag_diagnosis` 和引用校验，页面实际展示了完整 `RagDiagnosticReport`，并使用同一 `request_id` 在 Trace 页面定位到真实检索记录。

不能标记为 PASS 的原因：

1. 真实结果页已通过浏览器 DOM 现场核对，但浏览器首次截图调用只返回了二进制、未直接落盘；发现后页面导航导致 React 临时结果状态丢失。在模型请求额度已经用满（2/2）的前提下没有重提问题，因此未补做“Pi 最终回答、可靠性、置信度、findings、suggestions”的结果页文件截图。
2. Trace 原始字段显示“引用是否通过=false”，同时提示当前版本未返回细粒度引用片段对照；Pi 最终报告通过本轮检索切片精确匹配保留了 1 条合法引用。两者属于不同检查层，但页面语义仍可能使验收人员困惑，建议后续明确标注。

除上述证据与展示一致性问题外，本轮真实回答、引用、可靠性、置信度、findings、suggestions 和 Trace 定位均已验证。

## 2. 页面与运行入口

- RAGDeck API：`http://localhost:8899`
- RAGDeck Admin：`http://localhost:3004/agent-diagnostics`
- Pi 本地演示服务：`http://127.0.0.1:8765`
- Trace：`/trace-logs/retrieval?request_id=0dc34276-af56-42fa-b34a-6760fb0c9bab`
- 模式：真实模式，不是 Mock
- 验收结束后：3004、8765 均已停止；8899 为既有本地 API 服务，未重启或停止

## 3. 两个项目的修改文件

### 3.1 RAGDeck

- `admin/src/app/(admin)/agent-diagnostics/page.tsx`
- `admin/src/app/api/agent-diagnostics/route.ts`
- `admin/src/components/admin/agent-diagnostics-page.tsx`
- `admin/src/services/agent-diagnostics/client.ts`
- `admin/src/services/agent-diagnostics/server.ts`
- `admin/src/types/agent-diagnostics.ts`
- `admin/src/config/navigation.tsx`
- `admin/src/__tests__/agent-diagnostics-page.test.tsx`
- `admin/src/__tests__/agent-diagnostics-server.test.ts`
- `admin/src/__tests__/navigation.test.tsx`

### 3.2 Pi Agent

- `packages/agent/src/agent-loop.ts`
- `packages/agent/src/agent.ts`
- `packages/agent/src/types.ts`
- `packages/agent/test/agent-loop.test.ts`
- `packages/coding-agent/examples/extensions/ragdeck/index.ts`
- `packages/coding-agent/examples/extensions/ragdeck/demo-orchestrator.ts`
- `packages/coding-agent/examples/extensions/ragdeck/demo-server.ts`
- `packages/coding-agent/src/cli/args.ts`
- `packages/coding-agent/src/core/agent-session-services.ts`
- `packages/coding-agent/src/core/sdk.ts`
- `packages/coding-agent/src/main.ts`
- `packages/coding-agent/test/args.test.ts`
- `packages/coding-agent/test/ragdeck-extension.test.ts`
- `packages/coding-agent/test/ragdeck-demo-orchestrator.test.ts`

本轮关键修复是把同一次 Agent 运行内的多个模型 Turn 绑定到同一逻辑诊断轮次，避免第 2 个模型 Turn 丢失第 1 个 Turn 的检索状态并错误地再次调用 `retrieve_knowledge`。

## 4. 页面数据流

```mermaid
flowchart TD
    A[管理页问题、KB 9、TopK 5] --> B[RAGDeck Next.js 服务端代理]
    B --> C[Pi 本地演示服务]
    C --> D[Pi Agent]
    D --> E[retrieve_knowledge]
    E --> F[POST /v1/retrieve]
    F --> G[GET diagnosis compact]
    G --> H[真实模型基于切片生成答案和 citations]
    H --> I[submit_rag_diagnosis]
    I --> J[Pi 精确校验引用并生成 RagDiagnosticReport]
    J --> K[管理页展示 answer、citations、reliability、confidence、findings、suggestions]
    K --> L[同一 request_id 打开 RAGDeck Trace]
```

页面不接收、不保存、不显示 RAGDeck API Key 或模型 Key；密钥只存在于本机 Pi 服务进程环境中。

## 5. 真实模型与真实 HTTP

- 模型：`unity2/gpt-5.6-terra`
- 页面提交次数：1 次
- 真实模型请求数：2 次
- 授权额度：2 次
- 自动重试：0 次
- 额度状态：2/2，未超限
- RAGDeck HTTP：真实调用
- Pi Agent：真实执行
- `retrieve_knowledge`：真实执行
- `submit_rag_diagnosis`：真实执行
- 诊断版本：`retrieval-diagnosis-v1`

## 6. 真实问题与最终报告

### 6.1 问题

`联调项目的唯一代号是什么？`

- 知识库：9（`pi-stage1-ragdeck`）
- TopK：5

### 6.2 Agent 最终回答

`联调项目的唯一代号是“蓝熊灯塔”。`

### 6.3 最终 citations

| chunkId | documentId | fileName | score | 校验结果 |
|---|---:|---|---:|---|
| `doc-7-child-000` | 7 | `pi-stage1-ragdeck-test.md` | 0.7378 | 与本轮真实检索切片精确匹配 |

- 原始引用数：1
- 校验后保留数：1
- 删除非法引用数：0
- `CITATION_INVALID`：否
- 切片内容明确包含唯一代号“蓝熊灯塔”

### 6.4 reliability 与 confidence

- reliability：`warning`（需谨慎）
- confidence：`0.6`（60%）
- 页面明确提示置信度已按可靠性等级限制

### 6.5 retrievalFindings

1. `RERANK_DEMOTION` / `warning` / `rerank`
   - `doc-7-child-001` 从 Rerank 前第 3 名降到第 4 名，超出 `final_top_k=3`。
2. `TOPK_TRUNCATION_RISK` / `warning` / `topk`
   - 候选数为 4，最终只保留 3 条，存在 TopK 边界截断风险。

### 6.6 generationFindings

- 未发现生成问题。

### 6.7 suggestions

1. 对该查询构造评测用例，比较 Rerank 开关的 Baseline/Candidate 指标。
2. 复核 Reranker 版本与打分阈值。
3. 提高 `candidate_top_k` 或 `final_top_k` 后运行 Baseline/Candidate 评测。
4. 复核 Reranker 的边界排序。
5. 针对 Rerank 降权和 TopK 截断风险，比较调整配置前后的结果。

## 7. request_id 与 Trace 核对

- request_id：`0dc34276-af56-42fa-b34a-6760fb0c9bab`
- Pi Agent 总耗时：7843 ms
- 检索并读取诊断：491 ms
- Pi 引用校验与最终报告合并：3 ms
- Trace 列表：KB 9、TopK 5、返回 3 条、206 ms、`success`
- Trace 详情：`total_ms=204`、`embedding_ms=179`、`dense_ms=194`、`sparse_ms=37`、`search_ms=52`
- Trace 最终结果第 1 条：`doc-7-child-000`，文件 `pi-stage1-ragdeck-test.md`，内容包含“蓝熊灯塔”
- 问题、知识库、request_id、目标切片和返回数量均与 Agent 页面一致

Trace 的原始“引用检查”字段为 `false`，但该 Trace 同时明确提示当前版本没有返回更细粒度的引用片段对照信息；Pi 的最终引用合法性结论来自本轮 retrieve 结果的 `chunkId/documentId/fileName` 精确匹配。

## 8. 风险场景结果

### 8.1 自动化受控场景

1. 非法引用：不存在的 `chunk_id` 会被删除，生成 `CITATION_INVALID`，可靠性为 `unreliable`，confidence 不高于 0.3。
2. 证据不足：`EVIDENCE_INSUFFICIENT` 得到 `insufficient_evidence`，confidence 为 0.3。
3. 诊断不可用：页面仍保留检索切片，报告降级为 `warning` 并生成 `TRACE_INCOMPLETE`。
4. 取消：取消向上游传播，不生成伪 `TRACE_INCOMPLETE`，不遗留本轮状态。

### 8.2 本轮真实浏览器风险提示

- 真实结果为 `warning`，页面显示 `RERANK_DEMOTION` 与 `TOPK_TRUNCATION_RISK`，没有把检索成功误标为完全可靠。
- Trace 截图记录了候选召回 10、最终返回 3、Evidence Gate 为 disabled，以及原始引用检查字段暂缺细粒度信息。

## 9. 自动化测试证据

### 9.1 Pi Agent

1. `ragdeck-extension.test.ts` + `ragdeck-demo-orchestrator.test.ts`：连续运行 3 轮，每轮 2 个文件、39 项通过、0 失败。
2. `packages/agent/test/agent-loop.test.ts`：1 个文件、22 项通过、0 失败。
3. `args.test.ts`、`ragdeck-extension.test.ts`、`ragdeck-demo-orchestrator.test.ts`：3 个文件、116 项通过、0 失败。
4. `npm run check`：检查 869 个文件，无修复、无警告；依赖固定、TS import、shrinkwrap、install-lock、TypeScript 和 browser smoke 均通过。
5. `npm run build:offline`：使用工作区 Node v24.14.0 通过。

### 9.2 RAGDeck

1. 定向页面与 Trace 回归：6 个测试文件、40 项通过、0 失败。
2. 新增 Agent 页面与服务端代理测试：2 个文件、13 项；连同导航覆盖共 22 项通过。
3. 定向 ESLint：10 个本次影响文件，0 warning、0 error。
4. `npm run build`：编译、类型检查、33 个静态页面和构建 Trace 通过；`/agent-diagnostics` 与 `/api/agent-diagnostics` 已进入构建产物。
5. 独立 `npx tsc --noEmit` 仍有 3 处既存 `src/__tests__/api-client.test.ts` Axios adapter 类型错误，本次新增文件没有报错。

## 10. 分层校验报告

### 检查范围

- diff 文件数：2
- 按 ignore 排除测试文件：1
- 实际扫描生产文件：1
- 涉及层级：源路径未映射；目标 import 涉及 `admin-service`
- 说明：技能按规范仅使用 `git diff --name-only`，新建但尚未跟踪的文件不在本次扫描输入中

### 违规项（BLOCK）

无。

### 需人工确认（needs-review）

| 文件 | 不确定项 | 原因 |
|---|---|---|
| `admin/src/config/navigation.tsx` | 源文件层级无法映射 | `layer_rules.json` 未包含 `admin/src/config/**`；虽然其 import 指向 `admin-service`，但无法依据 allowed 表自动判定 |

### 通过项

- 0 个已映射生产文件无违规。
- 1 个测试文件按 ignore 规则排除。

### 总结

- 违规：0 项
- 需确认：1 项
- 通过：0 项

该 `needs-review` 是规则覆盖缺口，不是已发现的反向依赖。

## 11. 浏览器页面证据与截图

截图目录：`D:\Bear\RAGDeck\gaoerDocs\evidence\pi-ragdeck-agent-demo-20260803\`

| 文件 | 证据 |
|---|---|
| `01-agent-diagnostics-question.jpg` | 真实模式、KB、TopK、问题、模型请求上限 |
| `07-trace-list-same-request-id.jpg` | 同一 request_id 的 Trace 列表、KB 9、TopK 5、返回 3、206 ms |
| `08-trace-analysis-overview.jpg` | Trace 详情请求概览与原始问题 |
| `09-trace-final-results.jpg` | Trace 最终结果和目标切片“蓝熊灯塔” |
| `10-trace-analysis-full-page.jpg` | Trace 全页证据；全页拼接存在重复区段，定向截图为主要视觉证据 |
| `11-trace-topk-decision.jpg` | 候选召回、最终返回、Evidence Gate 阈值与 disabled 状态 |
| `12-trace-citation-check.jpg` | Trace 原始引用检查字段与最终检索切片 |

以上 7 张图片均已通过文件系统检查，尺寸和文件大小有效，并已人工查看；未出现 API Key、模型 Key、Authorization Header、`.env` 内容或数据库密码。

未落盘的浏览器现场核对内容：Pi 最终回答、reliability、confidence、引用校验、findings、suggestions 和 Agent request_id。该部分有真实 DOM 验收记录，但缺少独立图片文件，因此本报告维持 PARTIAL PASS。

## 12. 临时资源与清理

- 创建短期临时 Key：是
- 用途：仅 KB 9，权限为 retrieve 与 diagnosis read
- Key 明文：未写入报告、截图或日志
- Key ID：28
- 最终状态：`revoked`
- Pi 8765：已停止
- Admin 3004：已停止
- 临时启动脚本：已删除
- 临时 stdout/stderr：仅保留启动与故障诊断证据；Pi stderr 为空

## 13. 未完成项与剩余风险

1. 缺少本轮真实 Agent 结果页的落盘截图；若要补齐，必须获得新的真实模型调用授权后重新执行，不能在当前 2/2 额度内重试。
2. Trace 原始引用检查 `false` 与 Pi 精确引用校验“合法”属于不同层级，建议页面增加说明或在 RAGDeck Trace 能提供细粒度对照后再统一展示。
3. `layer_rules.json` 尚未覆盖 `admin/src/config/**`，当前分层检查对导航配置只能标记 needs-review。
4. 独立全仓 TypeScript 检查仍受 3 处既存 Axios adapter 测试类型问题影响。

## 14. 操作边界确认

- 未修改 migration。
- 未修改 `.env`。
- 未修改数据库表结构。
- 除创建并吊销短期临时 Key 外，未写共享业务数据。
- 未重启会影响其他人的共享服务。
- 未引入新依赖。
- 未删除已有测试。
- 未 commit、push 或创建 MR。
- 未覆盖或清理与本任务无关的用户改动。

## 15. 现场演示判断

功能本身可以现场演示；但当前验收环境的 Pi 服务与临时 Key 已按安全要求清理。再次演示前需要重新创建短期 Key、启动 Pi 与 Admin，并重新获得真实模型调用授权。
