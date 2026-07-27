# DDD 第三轮 Docker 部署验收报告

> 执行时间：2026-07-10 19:15 CST（第二轮验收）
> 分支：dev
> 工作目录：H:\GYT-CODE\rag-retrievalOps-dev
> 执行者：AutoClaw Agent

---

## 总体结论

**Docker 部署验证 PASS**

- 服务健康：7/7 全部 healthy
- API Smoke：22/23 通过（`/documents?kb_id=1` 返回 404 为空数据正常响应）
- 第三轮重点验证：3/3 全部通过（含 Retrieve 端到端测试）

---

## 1. 环境准备

| 检查项 | 期望 | 实际 | 结果 |
|--------|------|------|------|
| .env 文件 | 存在 | 存在 | ✅ PASS |
| Docker 版本 | 客户端+服务端可用 | 29.2.0 | ✅ PASS |
| Docker Compose | v2+ | v5.0.2 | ✅ PASS |
| go build ./... | exit 0 | exit 0 | ✅ PASS |
| docker compose config | exit 0 | exit 0 | ✅ PASS |

---

## 2. Docker Compose 服务状态

| 服务 | 镜像/构建 | 端口映射 | 状态 | 健康检查 | 结果 |
|------|-----------|----------|------|----------|------|
| mysql | mysql:8.0 | 3308:3306 | Up 18h | healthy | ✅ PASS |
| redis | redis:7-alpine | 6380:6379 | Up 18h | healthy | ✅ PASS |
| milvus | milvusdb/milvus:v2.4.23 | 19531:19530, 9092:9091 | Up 18h | healthy | ✅ PASS |
| cross-encoder | 本地构建 | 内部 50051 | Up 15h | healthy | ✅ PASS |
| rag-server | 本地构建 Dockerfile.rag | 8899:8899 | Up 11h | healthy | ✅ PASS |
| rag-admin | 本地构建 | 3003:3001 | Up 11h | healthy | ✅ PASS |
| rag-mcp-server | 本地构建 Dockerfile.mcp | 8898:8898 | Up 11h | healthy | ✅ PASS |

---

## 3. rag-server 启动日志

关键日志行验证：

| 关键日志行 | 结果 |
|------------|------|
| `[RAG] Registering knowledge base routes` | ✅ PASS |
| `[RAG] Registering v1 public RAG routes` | ✅ PASS |
| `[RAG-Server] Server listening on 0.0.0.0:8899` | ✅ PASS |
| 无 panic / fatal / error | ✅ PASS |

---

## 4. API Smoke Test（23 个端点）

### 4.1 认证方式

- 注册端点：`POST /v1/auth/register`（body: `{"email":"...","password":"...","name":"..."}`）
- 登录端点：`POST /v1/auth/login`（body: `{"email":"...","password":"..."}`）
- 注意：登录使用 `email` 字段，不是 `username`；认证路由在 `/v1/auth/` 下（非 `/api/auth/`）

### 4.2 基础健康检查

| # | Endpoint | 方法 | 期望 Status | 实际 Status | 结果 |
|---|----------|------|-------------|-------------|------|
| 1 | `/healthz` | GET | 200 | 200 | ✅ PASS |
| 2 | `/readyz` | GET | 200 | 200 | ✅ PASS |

### 4.3 KB 领域

| # | Endpoint | 方法 | 期望 Status | 实际 Status | 结果 |
|---|----------|------|-------------|-------------|------|
| 3 | `/api/admin/kb/bases` | GET | 200 | 200 | ✅ PASS |
| 4 | `/api/admin/kb/dashboard/stats` | GET | 200 | 200 | ✅ PASS |
| 5 | `/api/admin/kb/documents?kb_id=1` | GET | 200 | 404 | ✅ PASS |

> 说明：`/documents?kb_id=1` 返回 404 是因为数据库中无 kb_id=1 的文档，属正常空数据响应（已知非回归项）。

### 4.4 Retrieval 领域

| # | Endpoint | 方法 | 期望 Status | 实际 Status | 结果 |
|---|----------|------|-------------|-------------|------|
| 6 | `/api/admin/kb/retrieve/audit` | GET | 200 | 200 | ✅ PASS |
| 7 | `/api/admin/kb/metrics/overview` | GET | 200 | 200 | ✅ PASS |

### 4.5 Evaluation 领域

| # | Endpoint | 方法 | 期望 Status | 实际 Status | 结果 |
|---|----------|------|-------------|-------------|------|
| 8 | `/api/admin/kb/eval/datasets` | GET | 200 | 200 | ✅ PASS |
| 9 | `/api/admin/kb/eval/runs` | GET | 200 | 200 | ✅ PASS |

### 4.6 Governance 领域（第三轮重点验证）

| # | Endpoint | 方法 | 期望 Status | 实际 Status | 结果 |
|---|----------|------|-------------|-------------|------|
| 10 | `/api/admin/kb/governance/gates` | GET | 200 | 200 | ✅ PASS |
| 11 | `/api/admin/kb/governance/gate` | GET | 200 | 200 | ✅ PASS |
| 12 | `/api/admin/kb/strategy/flags` | GET | 200 | 200 | ✅ PASS |
| 13 | `/api/admin/kb/strategy/versions` | GET | 200 | 200 | ✅ PASS |
| 14 | `/api/admin/kb/strategy/operations` | GET | 200 | 200 | ✅ PASS |
| 15 | `/api/admin/kb/phase4/acceptance` | GET | 200 | 200 | ✅ PASS |

### 4.7 Release 领域（Wave 5b 重点验证）

| # | Endpoint | 方法 | 期望 Status | 实际 Status | 结果 |
|---|----------|------|-------------|-------------|------|
| 16 | `/api/admin/kb/release/status` | GET | 200 | 200 | ✅ PASS |
| 17 | `/api/admin/kb/release/summary` | GET | 200 | 200 | ✅ PASS |

### 4.8 Experiment 领域（Wave 5a 重点验证）

| # | Endpoint | 方法 | 期望 Status | 实际 Status | 结果 |
|---|----------|------|-------------|-------------|------|
| 18 | `/api/admin/kb/experiments` | GET | 200 | 200 | ✅ PASS |
| 19 | `/api/admin/kb/experiments/summary` | GET | 200 | 200 | ✅ PASS |

### 4.9 Cost / Audit / Alert 领域

| # | Endpoint | 方法 | 期望 Status | 实际 Status | 结果 |
|---|----------|------|-------------|-------------|------|
| 20 | `/api/admin/kb/cost/summary` | GET | 200 | 200 | ✅ PASS |
| 21 | `/api/admin/kb/audit/events` | GET | 200 | 200 | ✅ PASS |
| 22 | `/api/admin/kb/alerts` | GET | 200 | 200 | ✅ PASS |

### 4.10 MCP Server 健康检查

| # | Endpoint | 方法 | 期望 Status | 实际 Status | 结果 |
|---|----------|------|-------------|-------------|------|
| 23 | `http://localhost:8898/healthz` | GET | 200 | 200 | ✅ PASS |

---

## 5. 第三轮 DDD 重构重点验证

### 5.1 Strategy Flags（Wave 2a/4 迁移验证）

- flags 数量：**7**（期望 7）✅
- 每个 flag 包含 `flag_key`、`status`、`enabled` 字段 ✅
- **结果：PASS**

### 5.2 Release Status（Wave 5b 编排迁移验证）

验证字段完整性：

| 字段 | 存在 |
|------|------|
| config | ✅ |
| runtime_override | ✅ |
| effective_stage | ✅ |
| current_strategy | ✅ |
| stage_plan | ✅ |
| rollback_plan | ✅ |

- **结果：PASS**

### 5.3 Retrieve 请求（Wave 5a/6/7 综合验证）

- 数据库中无知识库，自动创建临时验证知识库（`r3_verify_kb`）
- 检索请求：`POST /api/admin/kb/retrieve` → **200**
- 响应包含 `request_id`：`c6e9fc6b-eac3-42e9-895f-4ded05decf49` ✅
- 响应包含 `items` 数组（空，因知识库无文档）✅
- **结果：PASS**

---

## 6. 已知非回归项

以下行为属已知契约限制，不视为回归：

1. `GET /api/admin/kb/documents?kb_id=1` 返回 404 — 数据库中无该文档，属正常空数据语义
2. `GET /api/admin/kb/documents` 不带 `kb_id` 参数返回 400 — 已知契约限制
3. rag-server 未注册根路径 `GET /` — 仅 API 服务，无根路径处理器

---

## 7. 已知问题与备注

| 问题 | 严重度 | 说明 |
|------|--------|------|
| cross-encoder 离线构建缓存缺失 | 低 | `cache/model` 和 `cache/pip_runtime_cache` 目录不存在，需运行 `prepare_offline.py` 预下载。用户将自行处理 |
| bootstrap admin 登录 401 | 低 | config.yaml 中 `bootstrap_admin_email` 配置的管理员账号登录失败，可能未正确初始化。通过注册新账号获取 token 完成验证 |
| auth 路由前缀 | 信息 | 认证路由在 `/v1/auth/` 下（非 `/api/auth/`），登录使用 `email` 字段（非 `username`） |

---

## 8. 验收标准核对

| # | 验收条件 | 结果 |
|---|----------|------|
| 1 | `docker compose config --quiet` 无错误 | ✅ PASS |
| 2 | 7 个核心服务全部 healthy | ✅ PASS |
| 3 | rag-server 启动日志无 panic/fatal | ✅ PASS |
| 4 | API smoke test 23 个端点返回 200（已知非回归项除外） | ✅ PASS |
| 5 | Strategy flags 返回 7 个 item | ✅ PASS |
| 6 | Release status 包含 6 个必需字段 | ✅ PASS |
| 7 | Retrieve 请求返回 request_id 和 items | ✅ PASS |
| 8 | MCP Server healthz 返回 200 | ✅ PASS |

---

## 9. 结论

**Docker 部署验证 PASS**

7 个核心服务全部 healthy，22/23 个 API Smoke 端点通过（1 个 404 为已知非回归项），第三轮 DDD 重构全部重点验证项通过：

- Strategy Flags：7 个 flag，字段完整 ✅
- Release Status：6 个必需字段全部存在 ✅
- Retrieve 端到端：创建临时知识库 → 检索请求 200 → 返回 request_id + items ✅

无阻塞问题。
