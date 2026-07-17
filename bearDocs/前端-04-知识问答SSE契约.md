# RAGDeck 知识问答 SSE 契约

> 对应路线：`bearDocs/前端-02-RAGDeck前端功能实现路线图.md` L7
> 契约版本：v1 草案
> 编写日期：2026-07-16
> 当前状态：待前后端实现与真实环境验证，L7 Gate 尚未通过

---

## 1. 目标与边界

本文冻结 RAGDeck 第一版知识问答的 HTTP、SSE、权限、引用、拒答、错误、超时和中断契约，供后端、前端与测试共同实现。

第一版仅支持单次请求内的流式回答：

1. 浏览器只调用 RAGDeck 服务端，不持有、保存或转发第三方 LLM Key。
2. 服务端负责 JWT 认证、知识库重授权、证据检索、答案生成、引用组装和 Trace。
3. `conversation_id` 仅作为客户端关联标识；v1 不持久化会话或历史消息。
4. 不提供 SSE 断线续传，也不把重复提交视为同一请求。
5. 证据不足是正常完成状态，不是系统错误。

## 2. Endpoint 与认证

```http
POST /api/admin/kb/answers/stream
Authorization: Bearer <access_token>
Content-Type: application/json
Accept: text/event-stream
```

认证规则：

1. 仅接受有效的真实 JWT access token。
2. 不接受 API Key、Legacy `app_id` 或 dev admin bypass 作为正式契约认证方式。
3. JWT 中的 `user_id`、`tenant_id` 和 `role` 是服务端身份事实；请求体不得覆盖。
4. Token 缺失、格式错误、过期或类型不正确时，在 SSE 首帧前返回 HTTP `401` JSON。

## 3. 请求契约

### 3.1 请求体

```json
{
  "conversation_id": "conv_123",
  "query": "Go 的 GMP 调度模型是什么？",
  "kb_ids": [1, 2]
}
```

### 3.2 字段约束

| 字段 | 类型 | 必填 | 约束 |
| --- | --- | --- | --- |
| `conversation_id` | `string` | 否 | 长度不超过 128；v1 不持久化，仅原样用于当前客户端关联 |
| `query` | `string` | 是 | 服务端 trim 后长度为 1 至 4000 个字符 |
| `kb_ids` | `number[]` | 是 | 1 至 10 项；每项必须为正整数；服务端去重后仍须至少 1 项 |

请求校验规则：

1. `query` 的长度判断以 trim 后内容为准，回答时也使用 trim 后内容。
2. `kb_ids` 保留首次出现顺序并去重。
3. `kb_ids` 含零、负数、小数、字符串、空值或其他非正整数时，整个请求无效，不静默丢弃非法项。
4. 去重前或去重后超过 10 个不同知识库均返回 `invalid_request`。
5. 未知字段可以忽略，但不得影响上述字段的验证结果。

## 4. 服务端授权

服务端必须对去重后的每个 `kb_id` 重新授权，前端可见、曾经访问或本地缓存均不能替代授权。

授权顺序：

1. 从真实 JWT 获取当前 `tenant_id` 和用户身份。
2. 按当前租户查询每个知识库。
3. 确认知识库存在且允许当前身份读取。
4. 全部知识库通过后才允许进入检索与答案生成。

错误语义：

| 场景 | HTTP 状态 | `error_code` |
| --- | --- | --- |
| 知识库在当前租户下不存在 | `404` | `knowledge_base_not_found` |
| 知识库存在但当前身份没有读取权限 | `403` | `forbidden` |

一个请求包含多个知识库时采用全有或全无：任意知识库失败，整个请求在首帧前失败，不检索其余知识库，也不返回部分答案。

## 5. 首帧前 HTTP 响应

参数校验、JWT 认证、知识库存在性、知识库权限、请求配额以及进入流式处理前可确认的服务可用性，必须在发送 `answer.started` 前完成。

失败响应采用 JSON，不得伪装为 SSE：

```json
{
  "code": 403,
  "message": "没有该知识库的读取权限",
  "data": {
    "error_code": "forbidden",
    "request_id": "req_xxx"
  }
}
```

规则：

1. HTTP 状态必须与错误类别一致，不得全部返回 `200`。
2. 服务端已生成 `request_id` 时必须返回；未接受请求、尚未生成时允许省略。
3. 首帧前失败不得发送 `answer.started`、`answer.delta`、`answer.citations`、`answer.completed` 或 `answer.error`。
4. 前端可对 `401` 执行既有刷新 Token 或重新登录流程；不得把 JSON 错误正文放入助手消息。

## 6. SSE 响应头与传输

成功建立流时，响应至少包含：

```http
HTTP/1.1 200 OK
Content-Type: text/event-stream; charset=utf-8
Cache-Control: no-cache
Connection: keep-alive
X-Accel-Buffering: no
```

传输规则：

1. 每个事件使用标准 `event:` 与 `data:` 行，并以空行结束。
2. `data` 必须是单个合法 JSON 对象。
3. 每次写入事件后立即 flush，代理不得缓存或合并完整响应后再返回。
4. 服务端全局流处理超时冻结为 120 秒，从接受请求开始计算，覆盖检索与生成。
5. 客户端断开连接或主动 abort 后，服务端必须取消当前检索、生成和后续写入。
6. 断开后服务端不得继续产生可计费的生成任务，也不得补写完成事件。
7. v1 不支持 `Last-Event-ID`、事件重放或 SSE resume；客户端需要重试时必须创建新请求。

## 7. 公共标识

### 7.1 `request_id`

1. 每次已接受请求只生成一个非空 `request_id`。
2. 同一请求的 `answer.started`、`answer.completed` 或 `answer.error` 必须使用同一个 `request_id`。
3. 检索日志、答案生成日志、Citation、成本记录和 Trace 必须贯穿同一个 `request_id`。
4. 重复提交生成新的 `request_id`，不得复用前次 Trace。

### 7.2 `message_id`

1. 每次已接受请求只生成一个非空 `message_id`，表示本次助手消息。
2. 同一请求所有 SSE 事件必须携带相同的 `message_id`。
3. `message_id` 不表示消息已经持久化；v1 刷新页面后不承诺恢复。

## 8. SSE 事件契约

### 8.1 `answer.started`

流的第一个业务事件，且只能出现一次。

```text
event: answer.started
data: {"request_id":"req_xxx","message_id":"msg_xxx","conversation_id":"conv_123"}

```

`conversation_id` 仅在请求传入时返回。

### 8.2 `answer.delta`

答案正文增量；允许出现零次或多次。

```text
event: answer.delta
data: {"request_id":"req_xxx","message_id":"msg_xxx","text":"GMP 包含 Goroutine、Machine 和 Processor。"}

```

规则：

1. `text` 必须非空。
2. 增量按接收顺序拼接，不允许客户端自行重排。
3. `insufficient_evidence` 不得发送任何 delta。

### 8.3 `answer.citations`

完整引用数组；grounded 成功时在所有 delta 后、completed 前出现一次。

```text
event: answer.citations
data: {"request_id":"req_xxx","message_id":"msg_xxx","citations":[{"kb_id":1,"document_id":12,"chunk_id":"chunk_8","chunk_index":7,"file_name":"Go调度器.md","content":"G、M、P 分别表示……","page_number":3,"section_title":"GMP 模型"}]}

```

Citation 字段：

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `kb_id` | 正整数 | 是 | 已授权知识库 ID |
| `document_id` | 正整数 | 是 | 来源文档 ID |
| `chunk_id` | `string` | 是 | 非空 Chunk 标识 |
| `chunk_index` | 非负整数 | 是 | Chunk 顺序 |
| `file_name` | `string` | 是 | 非空来源文件名 |
| `content` | `string` | 是 | 本次回答实际使用的证据片段 |
| `page_number` | 正整数 | 否 | 来源确有页码时才返回 |
| `section_title` | `string` | 否 | 来源确有章节时才返回 |
| `source_url` | `string` | 否 | 服务端确认安全且可访问时才返回 |

缺失的可选字段必须省略，不得返回虚构页码、章节、URL 或占位文本。`content` 是证据片段，不等同于完整原文。

### 8.4 `answer.completed`

正常终止事件，只能出现一次。

Grounded：

```text
event: answer.completed
data: {"request_id":"req_xxx","message_id":"msg_xxx","answer_status":"grounded"}

```

证据不足：

```text
event: answer.completed
data: {"request_id":"req_xxx","message_id":"msg_xxx","answer_status":"insufficient_evidence"}

```

`answer_status` v1 只允许：

- `grounded`：已生成有证据支持的正文和引用。
- `insufficient_evidence`：检索未提供足够证据，正常拒答，无正文和引用。

### 8.5 `answer.error`

发送 `answer.started` 后发生的系统失败，只能出现一次并立即终止流。

```text
event: answer.error
data: {"request_id":"req_xxx","message_id":"msg_xxx","error_code":"generation_failed","message":"回答生成失败，请稍后重试","retryable":false}

```

规则：

1. 该事件不是助手正文，前端必须丢弃本次尚未完成的增量正文。
2. 不得包含堆栈、内部地址、模型密钥、原始供应商响应或敏感文档内容。
3. `answer.error` 与 `answer.completed` 互斥；出现任一终止事件后不得再发送业务事件。
4. `retryable` 为必填布尔值；仅超时、限流或临时服务不可用等可安全重试场景返回 `true`。

## 9. 事件顺序与状态终止

### 9.1 Grounded

```text
answer.started
  -> answer.delta *
  -> answer.citations
  -> answer.completed(answer_status=grounded)
```

Grounded 允许 delta 出现零次或多次；`answer.citations` 仍必须出现一次，且 citations 至少有一项。若生成器未产生正文增量，前端不得自行从引用内容拼接回答。

### 9.2 Evidence insufficient

```text
answer.started
  -> answer.completed(answer_status=insufficient_evidence)
```

不得发送 delta 或 citations。前端显示独立拒答卡片，不显示半段模型正文。

### 9.3 Mid-stream error

```text
answer.started
  -> answer.delta *
  -> answer.error
```

错误发生后不得发送 citations 或 completed。前端丢弃已接收 delta，并进入 failed 状态。

## 10. 错误码

| `error_code` | 建议 HTTP 状态 | 阶段 | 含义 |
| --- | --- | --- | --- |
| `invalid_request` | `400` | 首帧前 | 请求 JSON 或字段约束无效 |
| `unauthorized` | `401` | 首帧前 | JWT 缺失、失效或类型错误 |
| `forbidden` | `403` | 首帧前 | 当前身份无知识库读取权限 |
| `knowledge_base_not_found` | `404` | 首帧前 | 当前租户下不存在指定知识库 |
| `quota_exceeded` | `429` | 首帧前 | 租户或用户配额耗尽 |
| `rate_limited` | `429` | 首帧前 | 请求频率受限 |
| `timeout` | `504` 或 SSE | 两者均可 | 首帧前超时返回 JSON；started 后超时发送 `answer.error` |
| `retrieval_failed` | `502` 或 SSE | 两者均可 | 首帧前可确认时返回 JSON；started 后发送 `answer.error` |
| `generation_failed` | SSE | 首帧后 | 模型生成失败 |
| `service_unavailable` | `503` 或 SSE | 两者均可 | 依赖服务不可用 |

同一错误只允许选择一种通道：发送 `answer.started` 前使用 HTTP JSON；发送后只能使用 `answer.error`，不得再改变 HTTP 状态或写 JSON Envelope。

## 11. Conversation、重连、重复提交与幂等

1. v1 不保存 Conversation、用户消息、助手消息或流式偏移。
2. `conversation_id` 可省略；传入时仅用于当前页面内关联，服务端不承诺其存在或可查询。
3. 页面刷新后历史消失属于预期行为，前端必须明确提示“历史仅保留在当前页面会话”。
4. 客户端中止后状态为 `stopped`，该状态是客户端状态，不对应服务端 completed 事件。
5. v1 不支持 SSE resume；网络中断后不得根据旧 `request_id` 或 `message_id` 继续。
6. 用户重新生成、超时重试或重复点击均是新请求、非幂等，生成新的 `request_id` 和 `message_id`。
7. 前端应在 submitting/streaming 期间阻止同一交互重复提交，但服务端不依赖该前端保护。

## 12. 五组冻结示例

以下示例用于 Contract Test，省略无关响应头。

### 12.1 Grounded

```text
HTTP/1.1 200 OK
Content-Type: text/event-stream; charset=utf-8
Cache-Control: no-cache
Connection: keep-alive
X-Accel-Buffering: no

event: answer.started
data: {"request_id":"req_grounded","message_id":"msg_grounded"}

event: answer.delta
data: {"request_id":"req_grounded","message_id":"msg_grounded","text":"GMP 由 G、M、P 三部分组成。"}

event: answer.citations
data: {"request_id":"req_grounded","message_id":"msg_grounded","citations":[{"kb_id":1,"document_id":12,"chunk_id":"chunk_8","chunk_index":7,"file_name":"Go调度器.md","content":"G、M、P 分别表示……"}]}

event: answer.completed
data: {"request_id":"req_grounded","message_id":"msg_grounded","answer_status":"grounded"}

```

### 12.2 Insufficient evidence

```text
HTTP/1.1 200 OK
Content-Type: text/event-stream; charset=utf-8

event: answer.started
data: {"request_id":"req_insufficient","message_id":"msg_insufficient"}

event: answer.completed
data: {"request_id":"req_insufficient","message_id":"msg_insufficient","answer_status":"insufficient_evidence"}

```

### 12.3 Forbidden（首帧前）

```http
HTTP/1.1 403 Forbidden
Content-Type: application/json

{"code":403,"message":"没有该知识库的读取权限","data":{"error_code":"forbidden","request_id":"req_forbidden"}}
```

不得随后发送任何 SSE 事件。

### 12.4 Timeout（首帧后）

```text
HTTP/1.1 200 OK
Content-Type: text/event-stream; charset=utf-8

event: answer.started
data: {"request_id":"req_timeout","message_id":"msg_timeout"}

event: answer.error
data: {"request_id":"req_timeout","message_id":"msg_timeout","error_code":"timeout","message":"回答超时，请稍后重试","retryable":true}

```

120 秒全局流超时触发后立即取消检索和生成，不再发送 completed。

### 12.5 Mid-stream generation error

```text
HTTP/1.1 200 OK
Content-Type: text/event-stream; charset=utf-8

event: answer.started
data: {"request_id":"req_midstream","message_id":"msg_midstream"}

event: answer.delta
data: {"request_id":"req_midstream","message_id":"msg_midstream","text":"GMP 的调度过程包括"}

event: answer.error
data: {"request_id":"req_midstream","message_id":"msg_midstream","error_code":"generation_failed","message":"回答生成失败，请稍后重试","retryable":false}

```

前端必须丢弃“GMP 的调度过程包括”，不得把它作为完成或可引用回答保留。

## 13. 前端状态映射

| 协议结果 | 前端状态 | 展示要求 |
| --- | --- | --- |
| 提交请求 | `submitting` | 禁止重复提交 |
| 收到 `answer.started` | `streaming` | 创建临时助手消息 |
| 收到 grounded completed | `grounded` | 展示完整正文、引用和 Trace 入口 |
| 收到 insufficient completed | `insufficient_evidence` | 清空正文和引用，展示拒答卡片 |
| 收到 `answer.error` | `failed` | 清空未完成正文，不把错误放入助手气泡 |
| 用户 abort | `stopped` | 停止读取，不自动重连 |

前端只有收到 grounded completed 后，才允许把本次增量正文标记为可信完成回答。

## 14. 验收清单

在 L7 Gate 判定通过前，必须完成：

- [ ] 后端实现精确 Endpoint、真实 JWT 和逐 KB 重授权。
- [ ] 请求字段、去重、长度与数量边界 Contract Test 通过。
- [ ] Grounded、insufficient、forbidden、timeout、mid-stream 五组示例由真实 Handler 或稳定 Contract Harness 验证。
- [ ] completed 与 error 互斥，终止后无额外事件。
- [ ] 同一请求的 `request_id/message_id` 在检索、生成、SSE 和 Trace 中一致。
- [ ] SSE 逐事件 flush，Docker 与反向代理不缓冲。
- [ ] 120 秒超时、浏览器 abort 和网络断开能取消下游工作。
- [ ] 浏览器代码、网络日志与持久化存储中不存在第三方 LLM Key。
- [ ] 前端状态机对拒答和中途错误不保留残留正文。
- [ ] 明确展示 v1 会话不持久化且不支持断线续传。

当前文档仅冻结契约草案，不代表实现完成，也不代表 L7 Gate 已通过。
