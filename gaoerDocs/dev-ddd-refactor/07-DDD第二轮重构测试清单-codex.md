# DDD 第二轮重构测试清单（Codex）

> 状态：第二轮测试护栏  
> 适用范围：第二轮全部波次  
> 配套文档：`07-DDD第二轮重构实施计划-codex.md`、`07-DDD第二轮重构执行约束-codex.md`

## 1. 使用方式

每个波次必须按本清单执行测试并记录结果。测试结果必须写入对应波次验收记录，不得只在终端口头确认。

每条测试记录至少包含：

1. 命令。
2. 执行时间。
3. PASS / FAIL / SKIP。
4. 失败摘要。
5. 失败归因。
6. 是否阻塞合并。

## 2. Wave 0 基线测试

执行：

```powershell
git status --short --branch
git log --oneline -8
go test ./...
go build ./...
docker compose config --quiet
docker compose ps
```

验收要求：

1. `backend/config.yaml` 未提交改动必须归因。
2. `.env` 来源必须记录。
3. 全量后端测试通过。
4. Compose 配置可解析。
5. 记录 API smoke baseline 输出。

## 3. Wave 1 Retrieval 测试

### 3.1 分步测试

R1-R3 后执行：

```powershell
go test ./internal/contexts/retrieval/...
go test ./api/handler/kb -run Retrieve
go build ./...
```

R4-R5 后执行：

```powershell
go test ./internal/contexts/retrieval/...
go test ./internal/milvus/retrieval/...
go test ./api/handler/kb -run Retrieve
go test ./api/handler/rag/...
go test ./internal/mcp/...
go build ./...
```

R6-R7 后执行：

```powershell
go test ./internal/contexts/retrieval/...
go test ./internal/milvus/retrieval/...
go test ./api/handler/kb -run Retrieve
go test ./api/handler/kb/...
go test ./api/handler/rag/...
go test ./internal/mcp/...
go test ./internal/cache/...
go test ./...
go build ./...
```

### 3.2 Docker smoke

| Endpoint | 期望 |
| --- | --- |
| `GET /api/admin/kb/retrieve/audit` | HTTP 200，返回列表或空列表结构。 |
| retrieve 请求 | HTTP 200，返回结果数组、request_id、状态字段。 |
| debug trace 查询 | HTTP 200 或明确 not found；若有 request_id，结构字段不缺失。 |
| `GET /api/admin/kb/metrics/overview` | HTTP 200，retrieve 指标字段存在。 |

必须与 Wave 0 baseline 做 response shape 对比。

## 4. Wave 2 Evaluation 测试

执行：

```powershell
go test ./internal/contexts/evaluation/...
go test ./internal/milvus/evaluation/...
go test ./internal/service/kb/...
go test ./internal/model/...
go test ./api/handler/kb -run Eval
go test ./api/handler/kb/...
go test ./...
go build ./...
```

Docker smoke：

| Endpoint | 期望 |
| --- | --- |
| `GET /api/admin/kb/eval/datasets` | HTTP 200，返回 datasets 列表结构。 |
| `GET /api/admin/kb/eval/runs` | HTTP 200，返回 runs 列表结构。 |
| eval report / strategy insights 相关端点 | HTTP 200 或符合历史空数据语义，response shape 不变。 |

验收要求：

1. `internal/model` 不再直接 import `internal/milvus/evaluation`。
2. 旧 evaluation 测试仍通过。
3. 报告格式不变。

## 5. Wave 3a Governance 测试

执行：

```powershell
go test ./internal/contexts/governance/...
go test ./internal/rag/...
go test ./internal/config/...
go test ./api/handler/kb -run Governance
go test ./api/handler/kb/...
go build ./...
```

Docker smoke：

| Endpoint | 期望 |
| --- | --- |
| `GET /api/admin/kb/governance/gates` | HTTP 200，gates 结构存在。 |
| `GET /api/admin/kb/governance/gate` | HTTP 200，gate 结构存在。 |
| `GET /api/admin/kb/strategy/flags` | HTTP 200，flags 结构存在。 |
| phase4 acceptance endpoint | HTTP 200，兼容字段存在。 |

## 6. Wave 3b Governance 测试

执行：

```powershell
go test ./internal/contexts/governance/...
go test ./internal/rag/...
go test ./api/handler/kb/...
go test ./...
go build ./...
```

Docker smoke：

| Endpoint | 期望 |
| --- | --- |
| experiment 相关端点 | HTTP 200 或历史空数据语义。 |
| reports contract 相关端点 | HTTP 200，response shape 不变。 |
| audit 相关端点 | HTTP 200，列表/detail/export 结构不变。 |
| vector contract 相关端点 | HTTP 200，结构不变。 |
| strategy insights | HTTP 200，Evaluation 和 Governance 字段不互相回归。 |

## 7. Wave 4 KB / Document 测试

执行：

```powershell
go test ./internal/contexts/kb/...
go test ./internal/contexts/document/...
go test ./internal/ragqueue/...
go test ./api/handler/kb/...
go test ./...
go build ./...
```

Docker smoke：

| Endpoint | 期望 |
| --- | --- |
| `GET /api/admin/kb/bases` | HTTP 200，知识库列表结构不变。 |
| `GET /api/admin/kb/dashboard/stats` | HTTP 200，统计字段存在。 |
| `GET /api/admin/kb/documents?kb_id=<id>` | HTTP 200，文档列表结构不变。 |
| ingest job 查询 | HTTP 200，任务结构不变。 |
| retry / cancel 非破坏性验证 | 如执行，必须记录测试数据和回滚方式。 |

验收要求：

1. tenant legacy fallback 测试通过。
2. ragqueue 协作不回归。
3. handler 错误码和错误响应格式不变。

## 8. Wave 5 清单测试

执行：

```powershell
rg -n "internal/(milvus/evaluation|milvus/retrieval|service/kb|rag/phase3|rag/phase3admin|rag/governance|rag/experiment|rag/release|ragqueue)" backend --glob "*.go"
rg -n "config.Global|app.RequestContext|gorm|redis|milvus" backend/internal/contexts/*/domain backend/internal/contexts/*/application --glob "*.go"
go test ./...
go build ./...
```

验收要求：

1. 输出第三轮旧包清理候选清单。
2. 每个候选必须有引用扫描依据。
3. 不在 Wave 5 删除旧包。

## 9. 最终验收

执行：

```powershell
go test ./internal/contexts/evaluation/...
go test ./internal/contexts/document/...
go test ./internal/contexts/retrieval/...
go test ./internal/contexts/kb/...
go test ./internal/contexts/governance/...
go test ./api/handler/kb/...
go test ./internal/milvus/evaluation/...
go test ./internal/milvus/retrieval/...
go test ./internal/rag/...
go test ./internal/ragqueue/...
go test ./internal/mcp/...
go test ./...
go build ./...
docker compose config --quiet
docker compose up -d mysql redis milvus rag-server rag-admin
docker compose ps
```

最终 smoke 必须覆盖：

1. KB bases / dashboard / documents。
2. Document list / ingest job。
3. Retrieval audit / retrieve / debug trace。
4. Evaluation datasets / runs。
5. Governance gates / gate / strategy flags。
6. Metrics overview。

## 10. 禁止通过条件

出现以下情况不得宣告第二轮通过：

1. 未执行 `go test ./...`。
2. 未执行 `go build ./...`。
3. Docker Compose 无法解析。
4. 核心服务无法启动且未明确归因。
5. API response shape 出现未授权变更。
6. domain 层引入基础设施依赖。
7. 新路径不可回切旧路径。
8. P0/P1 问题未关闭。

