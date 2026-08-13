# RAGDeck + Pi 检索诊断 Agent 接入与使用说明

> 适用对象：已经知道如何分别运行 RAGDeck 和 Pi，但第一次使用两个项目之间的检索诊断功能。  
> 本文不讲项目安装和启动，重点解释两个项目如何连接、诊断 Key 如何创建并交给 Pi，以及如何操作和核对诊断结果。

## 1. 先理解两个项目如何配合

在这个功能中，两个项目的职责不同：

| 项目 | 负责什么 |
|---|---|
| RAGDeck | 管理知识库、执行检索、保存 Trace、根据真实检索事实生成规则诊断 |
| Pi | 充当 Agent，调用 RAGDeck 检索，根据切片生成回答，校验引用并合并最终诊断报告 |
| RAGDeck Admin 页面 | 收集问题、知识库和 TopK，把任务交给 Pi，并展示最终报告和 Trace 入口 |

整个过程不是“RAGDeck 把数据库交给 Pi”，也不是“Pi 直接连接 MySQL 或 Milvus”。Pi 只通过 RAGDeck 对外接口访问被授权的知识库。

```mermaid
flowchart LR
    A[用户在 RAGDeck Admin 提问] --> B[Next.js 服务端代理]
    B --> C[Pi 本地演示服务]
    C --> D[Pi Agent]
    D --> E[retrieve_knowledge]
    E --> F[RAGDeck 检索接口]
    F --> G[RAGDeck 诊断接口]
    G --> H[Pi 根据切片生成回答]
    H --> I[submit_rag_diagnosis]
    I --> J[引用校验和最终报告]
    J --> K[页面展示结果]
    K --> L[使用 request_id 查看 Trace]
```

一次完整请求中的数据流是：

1. 页面把 `question`、`kbId`、`topK` 交给 Pi。
2. Pi 的 `retrieve_knowledge` 调用 RAGDeck `POST /v1/retrieve`。
3. RAGDeck 返回真实检索切片和本次 `request_id`。
4. Pi 使用同一个 `request_id` 读取 RAGDeck 检索诊断。
5. 模型只能根据本轮切片生成回答和引用。
6. Pi 的 `submit_rag_diagnosis` 校验引用是否属于本轮检索结果。
7. 页面展示回答、引用、可靠性、置信度、问题发现和优化建议。
8. 用户使用同一个 `request_id` 回到 RAGDeck 查看完整 Trace。

## 2. 为什么 Pi 需要一把 RAGDeck API Key

Pi 是 RAGDeck 的外部调用方。它不能直接使用浏览器登录状态，也不能凭知识库 ID 任意读取数据，所以需要一把由 RAGDeck 签发的 API Key。

这把 Key 同时确定三件事：

- Pi 属于哪个租户；
- Pi 能调用哪些接口；
- Pi 能访问哪些知识库。

这个功能中容易混淆的三类凭证如下：

| 凭证 | 持有者 | 用途 |
|---|---|---|
| RAGDeck JWT | RAGDeck Admin 用户 | 登录后台、创建和管理 API Key |
| RAGDeck API Key | Pi 服务端进程 | 调用 RAGDeck 检索和诊断接口 |
| 模型 Key | Pi 服务端进程 | 调用真实大模型 |

关键安全边界：

- 浏览器诊断表单不会要求用户填写 RAGDeck API Key；
- 页面也不会接收或保存模型 Key；
- RAGDeck API Key 和模型 Key 都只由 Pi 服务端读取；
- Pi Agent 的模型上下文不会拿到 API Key 明文；
- 不要把 Key 写进问题、Tool 参数、截图、日志或 Git 仓库。

## 3. 创建 Pi 诊断专用 Key

### 3.1 先选择授权知识库

进入 RAGDeck 的“知识库”页面，确认要让 Pi 检索哪个知识库，并记住它的知识库 ID。

Key 的知识库范围必须包含页面诊断时选择的知识库。例如目标知识库 ID 是 `9`，Key 的 `kb_ids` 中就必须包含 `9`。

建议遵循最小权限原则：

- 只授权本次要诊断的知识库；
- 不要为了省事把所有知识库都交给同一把 Key；
- 演示或学习使用的 Key 建议单独命名，便于之后轮换或吊销。

### 3.2 诊断 Key 必须具备两个权限

普通检索 Key 通常只有：

```text
retrieve
```

Pi 检索诊断还需要读取本次检索的诊断结果，因此必须同时包含：

```text
retrieve
diagnosis:read
```

两项权限分别负责：

| 权限 | 作用 | 缺失后的结果 |
|---|---|---|
| `retrieve` | 调用 `/v1/retrieve` 获取真实切片 | Agent 无法检索知识库 |
| `diagnosis:read` | 使用 `request_id` 读取检索诊断 | 诊断接口返回 403 |

### 3.3 当前页面限制

当前 RAGDeck“接入密钥”页面的权限下拉框只展示 `retrieve`，还不能直接勾选 `diagnosis:read`。

因此，在当前 MVP 中，仅通过页面创建的普通 Key 不能完成完整诊断。需要通过 RAGDeck API 创建一把同时包含两个权限的 Key。

### 3.4 获取创建 Key 所需的 JWT

创建 Key 的接口使用 RAGDeck 用户 JWT 鉴权。使用自己的 RAGDeck 登录账号请求：

```http
POST /v1/auth/login
Content-Type: application/json

{
  "email": "你的 RAGDeck 登录邮箱",
  "password": "你的 RAGDeck 登录密码"
}
```

成功响应中的位置是：

```text
data.access_token
```

PowerShell 示例：

```powershell
$ragBaseUrl = 'http://localhost:8899'
$loginBody = @{
    email = 'owner@example.com'
    password = '请替换为自己的密码'
} | ConvertTo-Json

$loginResponse = Invoke-RestMethod `
    -Method Post `
    -Uri "$ragBaseUrl/v1/auth/login" `
    -ContentType 'application/json' `
    -Body $loginBody

$ragJwt = $loginResponse.data.access_token
```

这里的 JWT 只用于管理 API Key，不要把它当作 Pi 的长期检索凭证。

### 3.5 创建最小权限诊断 Key

假设目标知识库 ID 是 `9`：

```http
POST /v1/api-keys
Authorization: Bearer <RAGDeck JWT>
Content-Type: application/json

{
  "name": "pi-retrieval-diagnosis",
  "app_id": "pi-agent-local",
  "permissions": ["retrieve", "diagnosis:read"],
  "kb_ids": [9],
  "expires_in": 0
}
```

PowerShell 完整示例：

```powershell
$kbId = 9
$keyBody = @{
    name = 'pi-retrieval-diagnosis'
    app_id = 'pi-agent-local'
    permissions = @('retrieve', 'diagnosis:read')
    kb_ids = @($kbId)
    expires_in = 0
} | ConvertTo-Json

$keyResponse = Invoke-RestMethod `
    -Method Post `
    -Uri "$ragBaseUrl/v1/api-keys" `
    -Headers @{ Authorization = "Bearer $ragJwt" } `
    -ContentType 'application/json' `
    -Body $keyBody

$ragDeckApiKey = $keyResponse.data.key
$keyResponse.data | Select-Object id, name, key_prefix, permissions, kb_ids, status
```

创建成功后必须核对：

- `status` 是 `active`；
- `permissions` 同时包含 `retrieve` 和 `diagnosis:read`；
- `kb_ids` 包含目标知识库；
- 返回了完整的 `data.key`。

完整 Key 只会在创建或轮换时返回一次。RAGDeck 后续列表只展示 `key_prefix`，无法从前缀恢复完整 Key。因此创建成功后应立即安全保存。

## 4. Pi Agent 如何拿到这把 Key

### 4.1 Key 不是模型自己申请的

当前实现中，Pi Agent 不会自己登录 RAGDeck，也不会在运行中自动创建 Key。正确流程是：

```text
RAGDeck 管理员创建 scoped API Key
        ↓
运维或开发者把 Key 注入 Pi 服务端进程
        ↓
Pi 扩展从服务端环境读取 Key
        ↓
Pi 使用 Key 调用 RAGDeck
```

这样设计是为了避免把“创建凭证”的高权限交给 Agent，也避免 Key 进入模型上下文。

### 4.2 当前实现读取的配置

Pi 的 RAGDeck 扩展会读取以下配置：

| 配置项 | 是否必填 | 用途 | 默认值 |
|---|---|---|---|
| `RAGDECK_API_KEY` | 是 | RAGDeck 检索和诊断鉴权 | 无 |
| `RAGDECK_BASE_URL` | 否 | RAGDeck API 地址 | `http://localhost:8899` |
| `RAGDECK_TIMEOUT_MS` | 否 | 单次 RAGDeck 请求超时 | 演示服务注入 `15000` |
| `PI_RAGDECK_PROVIDER` | 否 | 固定模型 Provider | 不指定时选择可用模型 |
| `PI_RAGDECK_MODEL` | 否 | 固定模型 ID | 不指定时选择可用模型 |

在当前本地演示方式中，可以把刚创建的 Key 注入 Pi 进程环境：

```powershell
$env:RAGDECK_API_KEY = $ragDeckApiKey
$env:RAGDECK_BASE_URL = 'http://localhost:8899'
```

如果创建 Key 和运行 Pi 不在同一个终端，应从安全位置复制完整 Key：

```powershell
$env:RAGDECK_API_KEY = '请替换为完整 RAGDeck API Key'
```

macOS/Linux 对应写法：

```bash
export RAGDECK_API_KEY='请替换为完整 RAGDeck API Key'
export RAGDECK_BASE_URL='http://localhost:8899'
```

生产或共享环境应使用部署平台的 Secret 管理能力注入，不能把真实值写入源码、提交到 `.env`，也不能放在前端公开环境变量中。

### 4.3 源码中的实际读取位置

了解这一点有助于排查“页面能打开，但 Agent 总是 401”的问题：

- Pi 演示服务在 `packages/coding-agent/examples/extensions/ragdeck/demo-server.ts` 中读取进程环境；
- Pi 扩展在 `packages/coding-agent/examples/extensions/ragdeck/index.ts` 中使用 `RAGDECK_API_KEY` 创建 `RagDeckClient`；
- RAGDeck Admin 页面不会把 Key 传给 Pi；
- 页面只把问题、知识库 ID 和 TopK 发送到本机 Pi 服务。

因此，浏览器已经登录 RAGDeck，不代表 Pi 自动拥有检索权限。Pi 能否访问知识库，只取决于 Pi 服务端拿到的 API Key 及其权限范围。

## 5. 两个项目之间还需要对齐什么

除了 Key，还要确认三个连接关系。

### 5.1 Admin 能找到 Pi

RAGDeck Admin 服务端代理通过 `PI_RAGDECK_DEMO_URL` 定位 Pi 演示服务，当前默认值是：

```text
http://127.0.0.1:8765
```

如果 Pi 实际地址不同，需要让 Admin 服务端配置与其一致。这个地址是服务端到服务端的连接，不是让用户在诊断页面填写。

### 5.2 Pi 能找到 RAGDeck

Pi 通过 `RAGDECK_BASE_URL` 调用 RAGDeck，当前默认值是：

```text
http://localhost:8899
```

如果两个项目不在同一台机器或不在同一个网络命名空间，必须换成 Pi 实际能够访问的 RAGDeck 地址。

### 5.3 页面知识库必须属于 Key 的授权范围

页面知识库下拉框来自当前登录用户可见的知识库，而 Pi 的真实权限来自 `RAGDECK_API_KEY`。

这两者可能不完全相同。例如：

- 页面登录用户能看到知识库 9；
- Pi 的 Key 只授权了知识库 7；
- 用户在页面选择知识库 9；
- Pi 调用时会因为超出 Key Scope 而失败。

因此，每次更换页面目标知识库时，都应确认它已经包含在 Key 的 `kb_ids` 中。

## 6. 使用 Agent 检索诊断功能

### 6.1 选择适合第一次验证的问题

第一次联调建议选择：

- 知识库文档中明确存在答案；
- 答案较短、唯一、容易人工核对；
- 不依赖模型外部知识；
- 普通检索已经能够找到对应切片。

例如文档中明确写着项目唯一代号，可以问：

```text
联调项目的唯一代号是什么？
```

### 6.2 页面操作

进入 RAGDeck Admin 的“Agent 检索诊断”页面：

1. 确认页面顶部显示“真实模式”。
2. 选择已经授权给 Pi Key 的知识库。
3. 第一轮建议保持 `TopK = 5`。
4. 输入问题。
5. 点击“开始 Agent 诊断”。
6. 等待检索、诊断读取、答案生成和引用校验完成。

![Agent 检索诊断提问页](./evidence/pi-ragdeck-agent-demo-20260803/01-agent-diagnostics-question.jpg)

页面不会要求填写 API Key，这是正常的。Key 已经由 Pi 服务端持有。

### 6.3 一次点击背后发生了什么

页面发给 Pi 的业务输入只有：

```json
{
  "question": "联调项目的唯一代号是什么？",
  "kbId": 9,
  "topK": 5
}
```

Pi 随后强制执行两个工具：

1. `retrieve_knowledge`：检索知识库并读取 RAGDeck 诊断；
2. `submit_rag_diagnosis`：提交回答、引用和生成侧判断，由 Pi 校验并生成最终报告。

模型不能跳过检索直接回答，也不能把其他轮次的引用混入本轮报告。

## 7. 如何判断功能真的联调成功

不要只看页面有没有出现一段回答。完整成功至少应满足以下条件。

### 7.1 最终回答有真实引用

引用校验区域应展示：

- 原始引用数量；
- 校验后保留数量；
- 删除非法引用数量；
- 引用对应的 `chunkId`、`documentId` 和 `fileName`；
- 是否与本轮检索切片精确匹配。

合法引用必须同时匹配本轮切片的三个字段。模型编造的 `chunkId` 会被 Pi 删除，并产生 `CITATION_INVALID`。

### 7.2 可靠性不是模型自报

| 页面结果 | 含义 |
|---|---|
| `reliable` | 当前检索和引用没有发现阻断问题 |
| `warning` | 诊断不完整或存在一般风险，需要结合 Trace 查看 |
| `unreliable` | 存在严重降级或非法引用，不应直接采用回答 |
| `insufficient_evidence` | 当前知识库不能支持回答，应补充证据或拒答 |

最终置信度会受到可靠性等级限制，不是模型自己说“我有多自信”。

### 7.3 使用同一个 request_id 核对 Trace

结果页底部会显示本轮 `request_id`。点击“查看 RAGDeck 检索链路”，或将它复制到“链路追踪 → 检索日志”的“请求编号”中查询。

![使用相同 request_id 查询检索日志](./evidence/pi-ragdeck-agent-demo-20260803/07-trace-list-same-request-id.jpg)

必须核对：

- Trace 的原始问题与 Agent 页面一致；
- 知识库 ID 一致；
- TopK 一致；
- Trace 最终切片包含回答依据；
- Agent 引用的切片确实出现在本次检索结果中。

![Trace 中的最终检索结果](./evidence/pi-ragdeck-agent-demo-20260803/09-trace-final-results.jpg)

如果诊断报告提示 `RERANK_DEMOTION` 或 `TOPK_TRUNCATION_RISK`，可以继续查看候选召回和最终返回数量：

![Trace 的召回数量决策和证据检查](./evidence/pi-ragdeck-agent-demo-20260803/11-trace-topk-decision.jpg)

### 7.4 常见诊断码

| 问题码 | 含义 |
|---|---|
| `TRACE_INCOMPLETE` | 检索成功，但可用于诊断的 Trace 不完整 |
| `RERANK_DEMOTION` | 相关切片经过 Rerank 后名次下降 |
| `TOPK_TRUNCATION_RISK` | 相关候选可能在 TopK 边界被截断 |
| `PIPELINE_DEGRADED` | 检索链路发生降级或回退 |
| `EVIDENCE_INSUFFICIENT` | 知识库证据不足以回答 |
| `CITATION_INVALID` | 模型提交了不属于本轮结果的引用，Pi 已删除 |
| `ANSWER_INCOMPLETE` | 回答没有完整覆盖问题 |
| `ANSWER_UNSUPPORTED` | 回答中的部分结论缺少切片支持 |
| `ANSWER_SPECULATIVE` | 回答包含推测性表达 |

优化建议只用于指导后续评测或调参，不会自动修改 RAGDeck 配置。

## 8. 联调故障快速定位

| 现象 | 优先检查 |
|---|---|
| 页面提示 Pi 服务不可用 | `PI_RAGDECK_DEMO_URL` 是否指向实际 Pi 服务 |
| Pi 提示缺少 `RAGDECK_API_KEY` | Key 是否已经注入 Pi 服务端进程，而不是只保存在另一个终端 |
| RAGDeck 返回 401 | Key 是否完整、是否 active、是否过期或已被吊销 |
| RAGDeck 返回 403 | Key 是否同时包含 `retrieve`、`diagnosis:read`，目标 KB 是否在 `kb_ids` 中 |
| 页面能看到知识库但 Pi 无法检索 | 页面用户权限与 Pi Key Scope 不一致 |
| 检索成功但 diagnosis 不可用 | 诊断读取失败；查看 `diagnosisError` 和 `TRACE_INCOMPLETE` |
| 出现 `CITATION_INVALID` | 模型提交了非本轮切片引用；核对保留引用和 Trace |
| Trace 查不到记录 | 必须使用本轮报告返回的同一个 `request_id`，并确认 Key/租户未切换 |

最常见的两个误区：

1. **“浏览器已经登录，Pi 应该也有权限。”** 不是。浏览器使用 JWT，Pi 使用独立 API Key。
2. **“页面能选择这个知识库，Pi 就一定能访问。”** 不是。Pi 只能访问 API Key `kb_ids` 中的知识库。

## 9. Key 的轮换、吊销和安全边界

### 9.1 完整 Key 丢失

RAGDeck 不保存可再次展示的明文 Key。完整 Key 丢失后不能从 `key_prefix` 恢复，应在“接入密钥”页面轮换，取得新的完整 Key，再更新 Pi 服务端配置。

轮换后旧 Key 会立即失效。

### 9.2 不再使用

在 RAGDeck“接入密钥”页面吊销对应 Key。吊销后 Pi 会收到鉴权失败；如果以后还要使用，需要创建新 Key。

### 9.3 禁止事项

- 不把 Key 写进前端代码或 `NEXT_PUBLIC_*` 变量；
- 不把 Key 填写到 Agent 问题中；
- 不把 Key放进 Tool 参数；
- 不把 Key提交到 Git；
- 不在截图或联调报告中展示完整 Key；
- 不让不同租户或不同业务长期共用同一把全权限 Key。

## 10. 最终验收清单

- [ ] 已确定 Pi 要访问的目标知识库 ID；
- [ ] 已创建同时包含 `retrieve`、`diagnosis:read` 的 Key；
- [ ] Key 的 `kb_ids` 包含目标知识库；
- [ ] 完整 Key 已安全注入 Pi 服务端，而不是浏览器；
- [ ] Admin 能定位 Pi，Pi 能访问 RAGDeck；
- [ ] Agent 页面显示“真实模式”；
- [ ] 页面成功展示回答、引用、可靠性、置信度和问题发现；
- [ ] 最终引用与本轮真实检索切片精确匹配；
- [ ] 使用同一个 `request_id` 能定位 RAGDeck Trace；
- [ ] 页面问题、知识库、TopK 与 Trace 一致；
- [ ] Git、日志、截图和文档中没有明文 Key。

## 11. 当前 MVP 边界

- 当前 API Key 页面尚未展示 `diagnosis:read`，诊断专用 Key 需要通过 API 创建；
- 当前实现由管理员创建 Key 后注入 Pi，Agent 不会自行申请或刷新 RAGDeck Key；
- 当前入口面向本地联调，不应直接作为公网生产网关；
- 单次诊断最多执行 2 次模型请求，并且不自动重试；
- Pi 会校验引用，但不会自动修改 RAGDeck 的 TopK、Reranker 或发布策略；
- Trace 原始“引用检查”和 Pi 最终精确引用校验属于不同层级，应结合本轮切片和 `request_id` 判断；
- 示例截图来自真实联调验收，知识库名称、ID、问题和结果仅作操作示范。
