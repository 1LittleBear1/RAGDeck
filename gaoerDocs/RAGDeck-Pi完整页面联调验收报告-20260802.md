# RAGDeck-Pi 完整页面联调验收报告（2026-08-02）

## 1. 最终结论

**PARTIAL PASS**

开发、自动化测试、真实 RAGDeck HTTP、真实模型调用、浏览器页面操作与 Trace 核对均已执行；但在授权的 5 次真实模型请求内，最终一轮没有完成 `submit_rag_diagnosis`，因此没有生成可展示的真实 `RagDiagnosticReport`。按验收标准，不能标记为 PASS。

最后一次真实联调暴露并定位了 Pi 状态隔离缺陷：Pi 的 `turn_start` 是“单次模型响应”，原实现却将它当成“整次用户诊断运行”。第二个模型 Turn 因而看不到第一个 Turn 的检索状态，再次被强制调用 `retrieve_knowledge`。代码已修正为同一次 `agent_start` 内的多个模型 Turn 共用逻辑诊断轮次，并补充了跨 Turn 回归测试；由于真实模型调用已达到授权上限，修复后的完整链路尚未再次进行真实模型验收。

## 2. 页面与运行状态

- 页面 URL：`http://localhost:3004/agent-diagnostics`
- 页面服务：已恢复，HTTP 200
- RAGDeck API：`http://localhost:8899`，未重启、未修改共享配置
- Pi 演示服务：验收后已停止，不再监听 `127.0.0.1:8765`
- 当前可演示范围：页面、错误态、自动化结果、真实 Trace；不能把完整 Agent 报告链路宣称为通过

## 3. 两个项目的修改

### 3.1 Pi Agent（`D:\Bear\pi`）

- `packages/agent/src/agent-loop.ts`
- `packages/agent/src/agent.ts`
- `packages/agent/src/types.ts`
- `packages/agent/test/agent-loop.test.ts`
- `packages/coding-agent/src/cli/args.ts`
- `packages/coding-agent/src/core/agent-session-services.ts`
- `packages/coding-agent/src/core/sdk.ts`
- `packages/coding-agent/src/main.ts`
- `packages/coding-agent/test/args.test.ts`
- `packages/coding-agent/examples/extensions/ragdeck/index.ts`
- `packages/coding-agent/examples/extensions/ragdeck/demo-orchestrator.ts`
- `packages/coding-agent/examples/extensions/ragdeck/demo-server.ts`
- `packages/coding-agent/test/ragdeck-extension.test.ts`
- `packages/coding-agent/test/ragdeck-demo-orchestrator.test.ts`

主要能力：

- 增加单次运行 `maxSteps` 上限并贯通 CLI、SDK 与 Agent。
- 增加只绑定本机的 Pi HTTP 演示入口。
- 复用真实 `retrieve_knowledge` 与 `submit_rag_diagnosis`，演示层不重新计算 reliability 或 confidence。
- 禁用自动重试，单次最多 2 次模型响应。
- 服务端环境注入 RAGDeck 配置，浏览器不接收 Key。
- 通过 provider payload 强制工具顺序。
- 修正一次 Agent 运行内多个模型 Turn 的状态共享问题。

### 3.2 RAGDeck（`D:\Bear\RAGDeck`）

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

主要能力：

- 增加“Agent 检索诊断”页面及导航入口。
- 增加 Next.js 服务端代理，前端不持有 RAGDeck API Key 或模型 Key。
- 展示 answer、citations、引用匹配、reliability、confidence、findings、suggestions、阶段耗时和 Trace 链接。
- Trace URL 使用同一 `request_id` 并执行 `encodeURIComponent`。
- 页面覆盖 loading、取消、超时、Pi 不可用、空数据及四种可靠性状态。

## 4. 页面数据流

```text
浏览器 /agent-diagnostics
  -> RAGDeck Next.js /api/agent-diagnostics
  -> 本机 Pi 127.0.0.1:8765
  -> Pi Agent（最多 2 次模型响应，0 次自动重试）
  -> retrieve_knowledge
  -> RAGDeck POST /v1/retrieve
  -> RAGDeck GET /v1/retrieve/{request_id}/diagnosis?detail=compact
  -> submit_rag_diagnosis
  -> Pi 校验 citation 并返回 RagDiagnosticReport
  -> 页面展示并链接 /trace-logs/retrieval?request_id=...
```

前端只接收演示 DTO；`report` 必须来自 Pi 工具结果，`retrievedItems` 必须来自真实检索，页面不复制可靠性或置信度规则。

## 5. 真实模型调用

本任务累计使用 **5/5** 次真实模型请求，已达到授权上限，未继续重试：

1. `openai/gpt-4`：1 次；模型未调用工具。
2. `unity2/gpt-5.6-terra`：2 次；完成真实检索，但第二次直接输出文本，未调用 `submit_rag_diagnosis`。
3. `unity2/gpt-5.6-terra`：2 次；强制顺序生效，但第二个模型 Turn 因状态索引缺陷再次执行检索，未调用 `submit_rag_diagnosis`。

没有使用手写答案、静态 JSON 或假 `request_id` 冒充真实模型结果。

## 6. 真实问题与知识库证据

- 知识库：KB 9，`pi-stage1-ragdeck`
- 实际文档：`pi-stage1-ragdeck-test.md`
- 问题：`联调项目的唯一代号是什么？`
- 已在真实检索切片中核对到答案内容：`蓝熊灯塔`

该事实只用于验证知识库确实可回答问题；由于本轮没有生成真实 `RagDiagnosticReport`，不能把“蓝熊灯塔”写成已验收通过的 Agent 最终回答。

## 7. 最终 Agent 报告字段

| 字段 | 本轮真实结果 |
| --- | --- |
| Agent 最终 answer | 未生成；`submit_rag_diagnosis` 未完成 |
| 最终 citations | 未生成 |
| reliability | 未生成 |
| confidence | 未生成 |
| retrievalFindings | 未生成最终报告字段 |
| generationFindings | 未生成 |
| suggestions | 未生成 |
| RagDiagnosticReport request_id | 未生成 |

## 8. 真实 HTTP 与 Trace 证据

最后一轮在 RAGDeck 审计日志中产生两个真实检索请求，证明第二个模型 Turn 错误地再次检索：

| request_id | 时间 | KB | TopK | 返回数 | 耗时 | 状态 | 来源 |
| --- | --- | ---: | ---: | ---: | ---: | --- | --- |
| `c764b901-c2a3-4692-ac0d-939319808334` | 22:18:01 | 9 | 5 | 3 | 28 ms | success | `v1` / `pi-agent-demo-final` |
| `bbf9fcaa-0163-4f00-beaa-bcba8b841ff9` | 22:18:05 | 9 | 5 | 3 | 0 ms | success | `v1` / `pi-agent-demo-final` |

浏览器已使用第一个真实 request_id 打开：

`/trace-logs/retrieval?request_id=c764b901-c2a3-4692-ac0d-939319808334`

页面核对结果：问题、KB 9、TopK 5、返回 3 条、28 ms、success、创建时间和 request_id 均与审计 API 一致。

## 9. 自动化测试证据

### 9.1 Pi Agent

1. 根因修复后的稳定性回归，连续 3 轮：
   - 每轮 2 个测试文件通过。
   - 每轮 39 项通过、0 失败。
   - 新测试明确模拟同一次 Agent 运行内 `turnIndex` 从 0 变为 1，并验证第二次 provider 请求强制 `submit_rag_diagnosis` 且能够读取第一次检索状态。
2. `packages/agent/test/agent-loop.test.ts`：1 个文件、22 项通过、0 失败。
3. `args.test.ts`、`ragdeck-extension.test.ts`、`ragdeck-demo-orchestrator.test.ts`：3 个文件、116 项通过、0 失败。
4. `npm run check`：检查 869 个文件，无修复、无警告；依赖固定、TS import、shrinkwrap、install-lock、TypeScript 和 browser smoke 均通过。
5. `npm run build:offline`：使用工作区 Node v24.14.0 后通过。首次由系统 Node v22.11.0 执行时因不能直接加载仓库 `.ts` 脚本失败，属于运行时选择问题。

### 9.2 RAGDeck

1. 定向页面与 Trace 回归：6 个测试文件、40 项通过、0 失败。
2. 本次新增 Agent 页面与服务端代理测试：2 个文件、13 项；连同导航相关本次覆盖共 22 项通过。
3. 定向 ESLint：10 个本次影响文件，0 warning、0 error。
4. `next build`：编译、类型检查、33 个静态页面生成和构建 Trace 均成功；新路由 `/agent-diagnostics` 与 `/api/agent-diagnostics` 均进入构建产物。全仓仍输出大量既存 CRLF/Prettier warning。
5. 独立 `npx tsc --noEmit`：仍有 3 处既存 `src/__tests__/api-client.test.ts` Axios adapter 类型错误；本次新增文件没有报错。

## 10. 风险场景

### A. 非法引用

自动化测试已验证：

- 不存在的 `chunk_id` 被删除。
- 产生 `CITATION_INVALID`。
- reliability 为 `unreliable`。
- confidence 为 `0.3`，未超过上限。
- 页面只显示 Pi 校验后保留的引用及删除数量。

### B. 证据不足与诊断不可用

自动化测试已验证：

- `EVIDENCE_INSUFFICIENT` 得到 `insufficient_evidence`，confidence 为 `0.3`。
- diagnosis 不可用时保留检索切片，生成 `TRACE_INCOMPLETE`，reliability 为 `warning`。
- diagnosis 取消继续向上传播，不伪装成 `TRACE_INCOMPLETE`，不落本轮状态。
- 页面区分“检索成功”和“诊断不可用”，不会显示为 reliable。

本轮浏览器真实失败页也已验证 Pi 错误能够清晰显示，不会用假报告填充结果区。

## 11. 浏览器截图

1. `gaoerDocs/evidence/pi-ragdeck-agent-demo-20260802/01-agent-diagnostics-question.png`
2. `gaoerDocs/evidence/pi-ragdeck-agent-demo-20260802/02-agent-diagnostics-final-failure.png`
3. `gaoerDocs/evidence/pi-ragdeck-agent-demo-20260802/03-final-retrieval-trace.png`

三张截图均已通过文件系统检查并人工查看；未出现 API Key、模型 Key、Authorization Header、`.env` 内容或数据库密码。

## 12. 临时资源与清理

- 创建过 3 个仅用于本任务的临时 Key：ID 25、26、27。
- 3 个临时 Key 均已执行 revoke/delete。
- Key 权限仅限 `retrieve`、`diagnosis:read`，知识库限制为 KB 9。
- Pi 演示进程 PID 36168 已停止。
- 临时启动脚本 `run-pi-final.ps1` 已删除。
- `3004` 为本任务启动的开发服务；为解除 `.next/trace` 占用曾短暂停止，构建后已恢复并验证 HTTP 200。

## 13. 未完成项与剩余风险

1. 修复后的链路尚缺一次新的真实模型完整验收。
2. 尚无真实 `submit_rag_diagnosis` 页面结果，因此 answer、citations、reliability、confidence、findings、suggestions 和最终报告 request_id 均不能宣称通过。
3. 若要完成 PASS，需要用户再次明确授权最多 2 次真实模型请求；届时只执行一次完整链路，不自动重试，并重新创建、撤销一个短期临时 Key。
4. RAGDeck 独立全仓 TypeScript 检查仍受既存 Axios adapter 测试类型问题影响。

## 14. 操作边界确认

- 未修改 migration。
- 未修改 `.env` 或 `settings.local.json`。
- 未输出或提交任何密钥。
- 未修改数据库表结构或直接写业务数据。
- 未重启 RAGDeck 共享 API 服务。
- 未删除已有测试。
- 未引入新依赖。
- 未 commit、push 或创建 MR。
- 当前两个仓库仍在 `main` 分支，所有修改保持未提交状态。

