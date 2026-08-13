# RAGDeck Agent 接入契约

> 对应路线：`bearDocs/前端-02-RAGDeck前端功能实现路线图.md` L10  
> 契约版本：v1  
> 编写日期：2026-07-17  
> 当前状态：已冻结并完成代码与契约测试；Docker/MCP 真环境重复验收纳入 L12

---

## 1. 目标与边界

本文冻结 RAGDeck 第一版 Agent 接入的 API Key、知识库范围、HTTP Retrieve、MCP Streamable HTTP、配置模板、在线测试、安全和错误契约。

第一版边界如下：

1. Admin 管理接口使用真实 JWT；Agent、HTTP SDK 与 MCP 调用使用 API Key。
2. API Key 必须同时具备 `retrieve` permission，并且显式绑定 1 至 10 个知识库。
3. API Key 只能访问自身 `kb_ids` 与当前租户知识库归属范围的交集；前端选择、客户端参数和历史访问记录均不能替代服务端授权。
4. 完整 Key 只在创建或轮换成功时返回一次；列表、更新和其他读取接口不得再次返回明文。
5. 本契约不规定 Key hash、关联表、JSON 列或其他内部存储方案；内部实现不得成为公开协议。
6. L11 在线测试不新增任何可通过 `api_key_id` 反推出明文、代持明文或代表用户签名请求的服务端 Endpoint。
7. 本文中的 HTTP、MCP、Go、Python 模板是冻结目标；只有经代码和真实环境验证后，L10 Gate 才能通过。

## 2. 地址、认证与配置来源

### 2.1 显式地址

接入向导必须分别获取两个显式地址：

| 配置项 | 示例 | 用途 |
| --- | --- | --- |
| Public HTTP Base URL | `https://rag.example.com` | 拼接 `/v1/retrieve`；不得从浏览器当前 Host、Admin 内网代理或 MCP URL 猜测 |
| MCP URL | `https://mcp.example.com/mcp` | MCP Streamable HTTP 完整地址；必须显式配置，默认路径为 `/mcp` |

模板生成规则：

1. HTTP、Go、Python 模板使用显式 Public HTTP Base URL。
2. MCP 模板使用显式 MCP URL，不把 HTTP Base URL 加端口后臆造为 MCP URL。
3. Base URL 与 MCP URL 均不得携带 API Key、JWT 或其他敏感 query 参数。
4. 文档示例使用 `RAG_BASE_URL`、`RAG_API_KEY` 和 `RAG_MCP_URL` 占位符；L11 一次性配置预览可在当前内存流程中代入刚创建或轮换的真实 Key，离页或 reset 后立即清除。

### 2.2 认证

```http
Authorization: Bearer <rag_api_key>
```

1. `/v1/api-keys` 管理接口仅接受真实 JWT access token。
2. `POST /v1/retrieve` 与 MCP `/mcp` 接受 API Key Bearer。
3. 新接入不得使用 Legacy `app_id` 代替 API Key 权限。
4. API Key 的租户、状态、过期时间、permissions 和 `kb_ids` 全部由服务端判定，请求体不得覆盖。

## 3. API Key 管理契约

### 3.1 Endpoint

| 方法 | Endpoint | 作用 | 是否返回完整 Key |
| --- | --- | --- | --- |
| `GET` | `/v1/api-keys` | 列出当前租户的 Key | 否 |
| `POST` | `/v1/api-keys` | 创建并绑定知识库 | 是，仅本次响应 |
| `PUT` | `/v1/api-keys/:id` | 更新名称、permissions、`kb_ids` | 否 |
| `POST` | `/v1/api-keys/:id/rotate` | 轮换 Key material，保留当前授权范围 | 是，仅本次响应 |
| `DELETE` | `/v1/api-keys/:id` | 吊销 Key | 否 |

所有接口继续使用项目统一响应 envelope；表格中只描述 `data` 内的业务对象。

### 3.2 创建请求

```json
{
  "name": "production-support-agent",
  "app_id": "support-bot",
  "permissions": ["retrieve"],
  "kb_ids": [1, 2],
  "expires_in": 2592000
}
```

| 字段 | 类型 | 必填 | 冻结约束 |
| --- | --- | --- | --- |
| `name` | `string` | 是 | trim 后非空；显示名称，不参与授权 |
| `app_id` | `string` | 是 | trim 后非空；调用方标识，不参与 KB 授权替代 |
| `permissions` | `string[]` | 是 | v1 只允许 `retrieve`；服务端去重；未知 permission 返回 `400` |
| `kb_ids` | `number[]` | 是 | 去重后 1 至 10 项；每项为正整数；必须属于当前租户并允许当前管理员授权 |
| `expires_in` | `number` | 否 | 秒；`0` 表示不设置到期时间；负数无效 |

创建响应一次性返回：

```json
{
  "id": 12,
  "name": "production-support-agent",
  "app_id": "support-bot",
  "key": "rag_once_only_secret",
  "key_prefix": "rag_abcd",
  "permissions": ["retrieve"],
  "kb_ids": [1, 2],
  "status": "active",
  "expires_at": "2026-08-16T00:00:00Z",
  "created_at": "2026-07-17T00:00:00Z"
}
```

`key` 仅存在于本次成功响应。刷新、关闭一次性展示或离开页面后无法恢复，只能轮换或新建。

### 3.3 列表对象

列表必须返回完整授权事实，供 L11 选择已有 Key 时判断是否需要轮换：

```json
{
  "id": 12,
  "name": "production-support-agent",
  "app_id": "support-bot",
  "key_prefix": "rag_abcd",
  "permissions": ["retrieve"],
  "kb_ids": [1, 2],
  "status": "active",
  "last_used_at": "2026-07-17T01:00:00Z",
  "expires_at": "2026-08-16T00:00:00Z",
  "created_at": "2026-07-17T00:00:00Z"
}
```

列表对象不得包含 `key`、Key hash、可逆密文或任何可恢复完整 Key 的字段。

### 3.4 更新请求

```json
{
  "name": "production-support-agent-v2",
  "permissions": ["retrieve"],
  "kb_ids": [2, 3]
}
```

更新规则：

1. `permissions` 与 `kb_ids` 只在字段出现时更新；出现时必须满足创建约束。
2. 更新必须原子生效；不得出现 permission 已更新而 KB scope 未更新的中间授权状态。
3. 更新成功后旧完整 Key 不重新展示，后续调用立即使用新 scope。
4. 空 `kb_ids`、移除 `retrieve`、跨租户 KB 或超过 10 个 KB 均拒绝整次更新。

### 3.5 轮换响应

轮换不接收新的 `permissions` 或 `kb_ids`，只替换 Key material，并保留轮换时已有的名称、permissions、`kb_ids`、状态和过期时间。

```json
{
  "id": 12,
  "key": "rag_rotated_once_only_secret",
  "key_prefix": "rag_efgh",
  "permissions": ["retrieve"],
  "kb_ids": [2, 3],
  "created_at": "2026-07-17T00:00:00Z"
}
```

轮换成功后旧完整 Key 立即失效；新完整 Key 同样只在本次响应返回一次。

### 3.6 旧 Key 迁移规则

1. 没有显式 `kb_ids` scope 的旧 Key 采用 fail closed，调用 `/v1/retrieve` 固定返回 `403 forbidden`。
2. 不允许把空 scope 解释为“当前租户全部知识库”。
3. 管理员必须通过更新绑定 1 至 10 个 KB；若旧数据不能安全更新，则轮换或新建。
4. 旧 Key 即使字符串中包含 `retrieve` permission，也不能绕过 KB scope。

## 4. `/v1/retrieve` 契约

### 4.1 请求

```http
POST /v1/retrieve
Authorization: Bearer <rag_api_key>
Content-Type: application/json
Accept: application/json
```

```json
{
  "query": "知识库中的退款规则是什么？",
  "kb_ids": [1],
  "top_k": 5
}
```

L10 对 Agent 向导冻结的请求子集为：

| 字段 | 约束 |
| --- | --- |
| `query` | trim 后非空；在线测试使用用户可见的非敏感问题 |
| `kb_ids` | 1 至 10 个正整数；每一项必须存在于 Key 的 `kb_ids` 中 |
| `top_k` | 1 至 20；模板默认 5 |

### 4.2 服务端授权顺序

1. 校验 Key 格式、签名/匹配、状态和过期时间。
2. 校验 Key 所属租户处于 active 状态。
3. 校验 `permissions` 包含 `retrieve`。
4. 校验 Key 具有非空、合法的 `kb_ids` scope。
5. 校验请求中每个 `kb_id` 都在 Key scope 内，并仍属于当前租户且可读。
6. 检查配额与限流后才执行检索。

多 KB 请求采用全有或全无：任一 KB 越权时整次请求返回 `403`，不得返回其他已授权 KB 的部分结果。

### 4.3 成功响应映射

响应必须包含用于联调和 Trace 的 `request_id`。接入向导把本次实际授权并请求成功的 KB 归一化为 `accessible_kb_ids`：

```json
{
  "success": true,
  "request_id": "req_01H...",
  "auth_status": "valid",
  "permission_status": "allowed",
  "accessible_kb_ids": [1],
  "items": [
    {
      "content": "退款申请需在支付后七日内提交。",
      "score": 0.91,
      "citation": {
        "kb_id": 1,
        "document_id": 8,
        "chunk_id": "chunk_12",
        "file_name": "退款规则.md",
        "chunk_index": 3
      },
      "source": {
        "route": "hybrid",
        "collection": "kb_1",
        "retriever_version": "phase2-hybrid-v1"
      }
    }
  ],
  "strategy_version": "phase2",
  "latency_ms": 120
}
```

映射规则：

1. `request_id` 必须来自服务端 `/v1/retrieve` 响应，不得由浏览器、SDK 或 MCP 自行生成代替。
2. `accessible_kb_ids` 是本次请求通过服务端校验的 `kb_ids`，去重后保持请求顺序；它不是租户全部可访问 KB 清单。
3. HTTP 原始成功响应可以继续使用项目统一 envelope；向导展示模型可在内存中增加 `success/auth_status/permission_status/accessible_kb_ids/latency_ms`，但不得伪造服务端 `request_id` 或结果。
4. MCP `structuredContent` 保留 `request_id`、`items`、`strategy_version`、`citation_check`、`refusal` 和 `evidence_gate_result`；`accessible_kb_ids` 按本次成功输入映射。

### 4.4 错误映射

| 场景 | HTTP | 统一错误码 | 是否建议重试 |
| --- | --- | --- | --- |
| Key 缺失、格式无效或无法识别 | `401` | `INVALID_API_KEY` | 否 |
| Key 已过期 | `401` | `API_KEY_EXPIRED` | 否，轮换或新建 |
| Key 已吊销 | `401` | `API_KEY_REVOKED` | 否，轮换或新建 |
| Key status 非 active | `401` | `API_KEY_INACTIVE` | 否 |
| Key 缺少 `retrieve`、无 scope、KB 不在 scope 或跨租户 | `403` | `PERMISSION_DENIED` | 否，修改授权 |
| 配额耗尽 | `429` | `QUOTA_EXCEEDED` | 按服务端提示等待 |
| 客户端本地超时/取消 | 无可靠 HTTP 状态 | `timeout` | 可由用户重试 |

错误响应应尽可能包含 `request_id`；尚未创建服务端 request trace 的认证失败允许缺失。错误 message 不得包含完整 Key、Authorization header、Key hash、数据库错误或堆栈。

## 5. L11 在线测试契约

### 5.1 唯一允许的真实测试路径

L11 浏览器只能使用“创建或轮换成功后仍保存在当前组件内存中的完整 Key”，直接调用 RAGDeck 自有：

```http
POST <Public HTTP Base URL>/v1/retrieve
Authorization: Bearer <当前内存 Key>
```

不得新增下列 Endpoint 或变体：

- `POST /api/admin/api-keys/:id/test`
- `POST /api/admin/integrations/test` 并由服务端按 `api_key_id` 找回 Key
- 返回完整 Key、可逆密文、签名能力或可反推出明文的数据接口

### 5.2 Key 生命周期

1. 创建或轮换成功后，完整 Key 只保存在当前 React 组件内存或闭包中。
2. 用户完成复制并点击“重置并清除 Key”、切换 KB 范围、切换 Key、路由离页或组件卸载时立即清除引用；测试完成后在当前步骤内允许继续复制，不能跨流程保留。
3. 不写入 localStorage、sessionStorage、IndexedDB、Cookie、URL、Router state、日志、埋点、错误报告、React Query cache 或持久化状态库。
4. `fetch` 只向显式配置且属于 RAGDeck 的 Public HTTP Base URL 发送；禁止向第三方代理、在线代码运行器或分析服务发送。
5. 网络面板可能在用户本机显示请求 Header，这是浏览器开发工具的固有行为；产品代码不得主动复制或记录 Header。

### 5.3 选择已有 Key

列表中的已有 Key 没有明文，不能直接用于在线测试或生成含真实 Secret 的配置。用户必须二选一：

1. 轮换该 Key，接收一次性新 Key 后测试；轮换保持原 permissions 与 `kb_ids`。
2. 新建一个绑定所选 KB 的 Key 后测试。

界面不得把 prefix 当作完整 Key，也不得显示“已测试成功”的假状态。

### 5.4 测试结果

```json
{
  "success": true,
  "request_id": "req_01H...",
  "auth_status": "valid",
  "permission_status": "allowed",
  "accessible_kb_ids": [1],
  "latency_ms": 120,
  "error_code": "",
  "error_message": ""
}
```

失败时 `success=false`，按第 4.4 节填写 `error_code`；`accessible_kb_ids` 为空。不得把 error message 当成功结果，也不得因 HTTP `200` 但响应结构非法而标记成功。

## 6. MCP Streamable HTTP 契约

### 6.1 Endpoint 与透传

```text
Transport: Streamable HTTP
URL:       <显式 RAG_MCP_URL，例如 https://mcp.example.com/mcp>
Header:    Authorization: Bearer <rag_api_key>
Tool:      retrieve_knowledge
```

入站 `/mcp` 的 `Authorization` Bearer 必须按单次请求原样传给上游 `POST /v1/retrieve`：

1. 不替换为共享服务 Key，不降级为 Legacy `app_id`。
2. 不去掉或重写 Bearer 内容，不跨并发请求混用 Header。
3. 不把完整 Header 写入日志；只允许不可逆、不可用于认证的关联指纹。
4. 上游 HTTP Base 使用 MCP Server 显式部署配置；客户端 MCP URL 也必须显式配置，两者不是同一个公开字段。

### 6.2 Tool 输入

```json
{
  "query": "知识库中的退款规则是什么？",
  "kb_ids": [1],
  "top_k": 5
}
```

对 L10 模板冻结：必须提供 `query` 与 `kb_ids`；`top_k` 可选。`kb_id`、`strategy_profile` 和 `metadata_filter` 属于兼容/高级字段，不进入第一版向导模板。

### 6.3 MCP 输出与错误

成功时：

1. `content` 提供 Agent 可读摘要。
2. `structuredContent.request_id` 必须等于上游 `/v1/retrieve` 的 `request_id`。
3. `structuredContent.items` 保留 Citation 与 Source。
4. 向导映射的 `accessible_kb_ids` 等于本次通过授权的输入 `kb_ids`。

失败时 `isError=true`，结构化内容至少包含：

```json
{
  "code": "forbidden",
  "message": "API Key 无权访问所选知识库",
  "retryable": false,
  "request_id": "req_optional"
}
```

MCP 不把 `401/403/429/504` 转成看似成功的空检索结果。

## 7. 冻结配置模板

本节文档模板使用占位符；L11 一次性配置预览会在当前内存流程中代入真实 Key。复制动作必须由用户主动触发，预览不得进入缓存或持久化状态。

### 7.1 MCP Streamable HTTP

```json
{
  "mcpServers": {
    "ragdeck": {
      "type": "streamable-http",
      "url": "${RAG_MCP_URL}",
      "headers": {
        "Authorization": "Bearer ${RAG_API_KEY}"
      }
    }
  }
}
```

### 7.2 HTTP/cURL

```bash
curl --fail-with-body --request POST "${RAG_BASE_URL}/v1/retrieve" \
  --header "Authorization: Bearer ${RAG_API_KEY}" \
  --header "Content-Type: application/json" \
  --header "Accept: application/json" \
  --data '{"query":"知识库中的退款规则是什么？","kb_ids":[1],"top_k":5}'
```

### 7.3 Go

```go
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

func main() {
	payload := struct {
		Query string   `json:"query"`
		KBIDs []uint64 `json:"kb_ids"`
		TopK  int      `json:"top_k"`
	}{
		Query: "知识库中的退款规则是什么？",
		KBIDs: []uint64{1},
		TopK:  5,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		panic(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		os.Getenv("RAG_BASE_URL")+"/v1/retrieve",
		bytes.NewReader(body),
	)
	if err != nil {
		panic(err)
	}
	req.Header.Set("Authorization", "Bearer "+os.Getenv("RAG_API_KEY"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		panic(err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			panic(closeErr)
		}
	}()
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		panic(err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		panic(fmt.Sprintf("retrieve failed: status=%d body=%s", resp.StatusCode, responseBody))
	}
	fmt.Println(string(responseBody))
}
```

### 7.4 Python

```python
import os
import requests

response = requests.post(
    f"{os.environ['RAG_BASE_URL'].rstrip('/')}/v1/retrieve",
    headers={
        "Authorization": f"Bearer {os.environ['RAG_API_KEY']}",
        "Content-Type": "application/json",
        "Accept": "application/json",
    },
    json={
        "query": "知识库中的退款规则是什么？",
        "kb_ids": [1],
        "top_k": 5,
    },
    timeout=30,
)
response.raise_for_status()
payload = response.json()
print(payload["data"]["request_id"])
```

## 8. 中文五类示例

### 8.1 成功

场景：Key 为 active，包含 `retrieve`，绑定 `[1, 2]`，请求 `[1]`。

结果：HTTP `200`；返回真实 `request_id`、检索 items；向导显示 `auth_status=valid`、`permission_status=allowed`、`accessible_kb_ids=[1]`。

### 8.2 无效、过期或吊销

场景：Key 字符串无效、已超过 `expires_at`、已吊销或 status 非 active。

结果：HTTP `401`；分别映射 `INVALID_API_KEY`、`API_KEY_EXPIRED`、`API_KEY_REVOKED` 或 `API_KEY_INACTIVE`；不进入检索，不回显 Key。

### 8.3 越权或旧无 scope

场景：Key 只绑定 `[1]` 却请求 `[2]`；或旧 Key 没有 `kb_ids`；或缺少 `retrieve`。

结果：HTTP `403 PERMISSION_DENIED`；`accessible_kb_ids=[]`；多 KB 请求不返回部分结果。

### 8.4 配额或限流

场景：租户触发 API 日配额限制。

结果：HTTP `429 QUOTA_EXCEEDED`；客户端可展示重试提示，但不能自动无限重试。

### 8.5 超时

场景：浏览器、Go、Python 或 MCP 客户端达到本地 timeout 或主动取消。

结果：向导映射 `timeout`，不得伪造 HTTP `504` 或服务端 `request_id`；上游若返回其他 5xx，保持 `service_error`。

## 9. 当前实现与 Gate

截至 2026-07-17 的代码与契约测试结果：

1. API Key create/list/update/rotate DTO 已包含 `kb_ids`，内部 scope 不出现在外部 `permissions`。
2. `/v1/retrieve` 已强制 `retrieve` 与 Key-bound KB scope，并重新校验 tenant ownership。
3. 旧 Key 无 scope 已 fail closed 为 `403 PERMISSION_DENIED`。
4. invalid、expired、revoked、inactive 与 quota 已返回稳定错误码，并有自动化测试。
5. L11 在线测试已按当前 React 内存 Key 生命周期实现，失败时不回显伪授权 KB。
6. MCP、HTTP、Go、Python 四组模板已由纯函数和测试覆盖；真实 Docker 网络、外部地址与独立 Agent 调用保留到 L12 总验收。

因此 L10 代码与契约 Gate 已通过，允许进入 L11；真实部署与独立 Agent 的最终 Gate 仍必须在 L12 完成。

## 10. 验收清单

### 10.1 API Key 与权限

- [x] create/list/update/rotate 的 `kb_ids` 字段、1 至 10 限制和 tenant 校验均有测试。
- [x] `permissions` 是 `string[]`，且 v1 只允许 `retrieve`。
- [x] 创建和轮换仅各返回一次完整 Key；列表和更新从不返回明文。
- [x] 轮换保留 permissions 与 `kb_ids`，旧 Key 立即失效。
- [x] Key 只能访问绑定 KB；多 KB 全有或全无。
- [x] 旧无 scope Key 固定 `403`，不解释为全租户访问。
- [x] 内部存储方式未出现在公开请求和响应中。

### 10.2 在线测试与安全

- [x] 不存在按 `api_key_id` 恢复、代理或反推出完整 Key 的新 Endpoint。
- [x] 在线测试只使用创建/轮换后当前组件内存 Key 调自有 `/v1/retrieve`。
- [x] 切换范围、reset、离页和卸载均清除完整 Key。
- [x] localStorage、sessionStorage、URL、日志与持久化状态均无完整 Key。
- [x] 选择无明文的已有 Key 时，只能轮换或新建。

### 10.3 HTTP、MCP 与模板

- [x] Public HTTP Base URL 与 MCP URL 由显式构建参数或用户输入提供。
- [x] MCP Streamable HTTP `/mcp` 具备入站 Bearer 逐请求透传 `/v1/retrieve` 的实现与测试基础。
- [x] 并发 MCP 请求不共享 Authorization，业务日志不主动记录完整 Header。
- [ ] MCP、HTTP、Go、Python 四组模板均用真实 Docker 环境验证。
- [x] 成功响应贯穿真实 `request_id`，并正确映射本次 `accessible_kb_ids`。
- [x] 无效/过期/吊销或 inactive 为 `401`，越权为 `403`，quota 为 `429`，客户端 timeout 单独表达。
- [x] 五类状态均有自动化测试或验收记录。

### 10.4 Gate 结论

L10 代码与契约 Gate 已通过并允许进入 L11；剩余真实 Docker/Agent 项由 L12 Final Gate 收口，文档评审本身不替代该验收。
