# DDD 第三轮重构 Docker 部署验证文档

> 文档目的：供有 Docker 权限的 Agent 自动执行第三轮重构的 Docker 部署验证与 API smoke test
> 生成日期：2026-07-09
> 分支：dev
> 最后提交：0b68323 docs(ddd-r3): 第三轮 DDD 重构集中验收报告
> 前置条件：go build ./... PASS + go test ./... PASS（已由主 Agent 验证）

---

## 1. 环境准备

### 1.1 工作目录

```powershell
cd h:\GYT-CODE\rag-retrievalOps-dev
```

### 1.2 确认 .env 文件存在

```powershell
Test-Path .env
```

期望：True。若 False，从 `.env.example` 复制并填写必要配置（EMBEDDING_API_KEY 等）。

### 1.3 确认 Docker 可用

```powershell
docker version
docker compose version
```

期望：客户端和服务端均可连接，Docker Compose v2+ 可用。

### 1.4 确认代码已编译通过（前置验证）

```powershell
cd backend
go build ./...
cd ..
```

期望：exit 0，无编译错误。

---

## 2. Docker Compose 配置验证

### 2.1 配置解析

```powershell
docker compose config --quiet
```

期望：exit 0，无配置解析错误。

### 2.2 核心服务清单

| 服务 | 镜像/构建 | 端口映射 | 健康检查 |
| --- | --- | --- | --- |
| mysql | mysql:8.0 | 3308:3306 | mysqladmin ping |
| redis | redis:7-alpine | 6380:6379 | redis-cli ping |
| milvus | milvusdb/milvus:v2.4.23 | 19531:19530, 9092:9091 | curl /healthz |
| cross-encoder | 本地构建 | 内部 50051 | gRPC channel ready |
| rag-server | 本地构建 Dockerfile.rag | 8899:8899 | curl /healthz |
| rag-admin | 本地构建 | 3003:3001 | 依赖 rag-server healthy |
| rag-mcp-server | 本地构建 Dockerfile.mcp | 8898:8898 | curl /healthz |

---

## 3. 启动核心服务

### 3.1 启动基础设施（mysql + redis + milvus + cross-encoder）

```powershell
docker compose up -d mysql redis milvus cross-encoder
```

等待健康检查通过（milvus start_period 最长 90s，cross-encoder start_period 最长 120s）：

```powershell
# 轮询检查，直到全部 healthy 或超时 5 分钟
$deadline = (Get-Date).AddMinutes(5)
while ((Get-Date) -lt $deadline) {
    $statuses = docker compose ps --format "{{.Name}} {{.Status}}" mysql redis milvus cross-encoder
    Write-Host $statuses
    if ($statuses -match "unhealthy") { break }
    if ($statuses -notmatch "starting|health: starting") { break }
    Start-Sleep -Seconds 10
}
```

期望：mysql / redis / milvus / cross-encoder 全部 `healthy`。

### 3.2 启动应用服务（rag-server + rag-admin + rag-mcp-server）

```powershell
docker compose up -d rag-server rag-admin rag-mcp-server
```

等待健康检查通过：

```powershell
$deadline = (Get-Date).AddMinutes(3)
while ((Get-Date) -lt $deadline) {
    $statuses = docker compose ps --format "{{.Name}} {{.Status}}" rag-server rag-admin rag-mcp-server
    Write-Host $statuses
    if ($statuses -notmatch "starting|health: starting") { break }
    Start-Sleep -Seconds 10
}
```

期望：rag-server / rag-admin / rag-mcp-server 全部 `healthy`。

### 3.3 确认全部服务状态

```powershell
docker compose ps
```

期望输出：所有已启动服务 Status 列为 `Up ... (healthy)`。

### 3.4 检查 rag-server 启动日志

```powershell
docker compose logs rag-server --tail 50
```

期望包含以下关键日志行（无 panic/fatal/error）：
- `[RAG] Registering knowledge base routes`
- `[RAG] Registering v1 public RAG routes`
- `[RAG-Server] Server listening on 0.0.0.0:8899`

---

## 4. API Smoke Test

### 4.1 获取认证 Token

第三轮 API smoke 需要管理员权限。通过注册临时验收账号获取 token：

> **注意**：认证路由在 `/v1/auth/` 下（非 `/api/auth/`），登录使用 `email` 字段（非 `username`）。

```powershell
# 注册临时验收账号（使用 email 字段）
$body = @{ email = "r3verify@local"; password = "R3Verify@2026"; name = "r3verify" } | ConvertTo-Json
$registerResp = Invoke-RestMethod -Uri "http://localhost:8899/v1/auth/register" -Method Post -ContentType "application/json" -Body $body -ErrorAction SilentlyContinue

# 登录获取 token（使用 email 字段）
$loginBody = @{ email = "r3verify@local"; password = "R3Verify@2026" } | ConvertTo-Json
$loginResp = Invoke-RestMethod -Uri "http://localhost:8899/v1/auth/login" -Method Post -ContentType "application/json" -Body $loginBody
$token = $loginResp.data.access_token
$headers = @{ Authorization = "Bearer $token" }
```

若注册失败（账号已存在），直接登录即可。

### 4.2 基础健康检查

| # | Endpoint | 方法 | 期望 Status | 期望字段 |
| --- | --- | --- | --- | --- |
| 1 | `http://localhost:8899/healthz` | GET | 200 | `status` 字段存在 |
| 2 | `http://localhost:8899/readyz` | GET | 200 | `status` 字段存在 |

> 注意：rag-server 未注册根路径 `GET /`，返回 404 属正常行为（非回归）。

```powershell
# 1. Healthz
$resp = Invoke-WebRequest -Uri "http://localhost:8899/healthz" -UseBasicParsing
assert $resp.StatusCode -eq 200 "healthz should return 200"

# 2. Root
$resp = Invoke-WebRequest -Uri "http://localhost:8899/" -UseBasicParsing
assert $resp.StatusCode -eq 200 "root should return 200"
```

### 4.3 KB 领域

| # | Endpoint | 方法 | 期望 Status | 期望字段 |
| --- | --- | --- | --- | --- |
| 3 | `/api/admin/kb/bases` | GET | 200 | `code/message/data` |
| 4 | `/api/admin/kb/dashboard/stats` | GET | 200 | `code/message/data` |
| 5 | `/api/admin/kb/documents?kb_id=1` | GET | 200 | `code/message/data` |

```powershell
$endpoints = @(
    "/api/admin/kb/bases",
    "/api/admin/kb/dashboard/stats",
    "/api/admin/kb/documents?kb_id=1"
)
foreach ($ep in $endpoints) {
    $resp = Invoke-WebRequest -Uri "http://localhost:8899$ep" -Headers $headers -UseBasicParsing
    assert $resp.StatusCode -eq 200 "$ep should return 200"
    $body = $resp.Content | ConvertFrom-Json
    assert $body.code -eq 0 "$ep should have code=0"
    assert $null -ne $body.data "$ep should have data field"
}
```

已知契约限制：`GET /api/admin/kb/documents` 不带 `kb_id` 参数会返回 400，属已知契约限制，非回归。

### 4.4 Retrieval 领域

| # | Endpoint | 方法 | 期望 Status | 期望字段 |
| --- | --- | --- | --- | --- |
| 6 | `/api/admin/kb/retrieve/audit` | GET | 200 | `code/message/data` |
| 7 | `/api/admin/kb/metrics/overview` | GET | 200 | `code/message/data` |
| 8 | `/api/admin/kb/retrieve/audit/:request_id` | GET | 200 或 404 | 合理响应 |

```powershell
$endpoints = @(
    "/api/admin/kb/retrieve/audit",
    "/api/admin/kb/metrics/overview"
)
foreach ($ep in $endpoints) {
    $resp = Invoke-WebRequest -Uri "http://localhost:8899$ep" -Headers $headers -UseBasicParsing
    assert $resp.StatusCode -eq 200 "$ep should return 200"
    $body = $resp.Content | ConvertFrom-Json
    assert $body.code -eq 0 "$ep should have code=0"
}
```

### 4.5 Evaluation 领域

| # | Endpoint | 方法 | 期望 Status | 期望字段 |
| --- | --- | --- | --- | --- |
| 9 | `/api/admin/kb/eval/datasets` | GET | 200 | `code/message/data` |
| 10 | `/api/admin/kb/eval/runs` | GET | 200 | `code/message/data` |

```powershell
$endpoints = @(
    "/api/admin/kb/eval/datasets",
    "/api/admin/kb/eval/runs"
)
foreach ($ep in $endpoints) {
    $resp = Invoke-WebRequest -Uri "http://localhost:8899$ep" -Headers $headers -UseBasicParsing
    assert $resp.StatusCode -eq 200 "$ep should return 200"
}
```

### 4.6 Governance 领域（第三轮重点验证）

| # | Endpoint | 方法 | 期望 Status | 期望字段 |
| --- | --- | --- | --- | --- |
| 11 | `/api/admin/kb/governance/gates` | GET | 200 | `code/message/data` |
| 12 | `/api/admin/kb/governance/gate` | GET | 200 | `code/message/data` |
| 13 | `/api/admin/kb/strategy/flags` | GET | 200 | `code/message/data`，items 数组 |
| 14 | `/api/admin/kb/strategy/versions` | GET | 200 | `code/message/data`，items 数组 |
| 15 | `/api/admin/kb/strategy/operations` | GET | 200 | `code/message/data`，items 数组 |
| 16 | `/api/admin/kb/phase4/acceptance` | GET | 200 | `code/message/data` |

```powershell
$endpoints = @(
    "/api/admin/kb/governance/gates",
    "/api/admin/kb/governance/gate",
    "/api/admin/kb/strategy/flags",
    "/api/admin/kb/strategy/versions",
    "/api/admin/kb/strategy/operations",
    "/api/admin/kb/phase4/acceptance"
)
foreach ($ep in $endpoints) {
    $resp = Invoke-WebRequest -Uri "http://localhost:8899$ep" -Headers $headers -UseBasicParsing
    assert $resp.StatusCode -eq 200 "$ep should return 200"
}
```

### 4.7 Release 领域（Wave 5b 重点验证）

| # | Endpoint | 方法 | 期望 Status | 期望字段 |
| --- | --- | --- | --- | --- |
| 17 | `/api/admin/kb/release/status` | GET | 200 | `config/runtime_override/effective_stage/current_strategy/stage_plan/rollback_plan` |
| 18 | `/api/admin/kb/release/summary` | GET | 200 | `code/message/data` |

```powershell
# Release status - 验证 response shape 完整性
$resp = Invoke-WebRequest -Uri "http://localhost:8899/api/admin/kb/release/status" -Headers $headers -UseBasicParsing
assert $resp.StatusCode -eq 200 "release/status should return 200"
$body = $resp.Content | ConvertFrom-Json
# 验证关键字段存在（Wave 5b 迁移后不应丢失）
$fields = @("config", "runtime_override", "effective_stage", "current_strategy", "stage_plan", "rollback_plan")
foreach ($f in $fields) {
    $val = $body.data.$f
    if ($null -eq $val) { Write-Warning "release/status missing field: $f" }
}

# Release summary
$resp = Invoke-WebRequest -Uri "http://localhost:8899/api/admin/kb/release/summary" -Headers $headers -UseBasicParsing
assert $resp.StatusCode -eq 200 "release/summary should return 200"
```

### 4.8 Experiment 领域（Wave 5a 重点验证）

| # | Endpoint | 方法 | 期望 Status | 期望字段 |
| --- | --- | --- | --- | --- |
| 19 | `/api/admin/kb/experiments` | GET | 200 | `code/message/data` |
| 20 | `/api/admin/kb/experiments/summary` | GET | 200 | `code/message/data` |

```powershell
$endpoints = @(
    "/api/admin/kb/experiments",
    "/api/admin/kb/experiments/summary"
)
foreach ($ep in $endpoints) {
    $resp = Invoke-WebRequest -Uri "http://localhost:8899$ep" -Headers $headers -UseBasicParsing
    assert $resp.StatusCode -eq 200 "$ep should return 200"
}
```

### 4.9 Cost / Audit / Alert 领域

| # | Endpoint | 方法 | 期望 Status | 期望字段 |
| --- | --- | --- | --- | --- |
| 21 | `/api/admin/kb/cost/summary` | GET | 200 | `code/message/data` |
| 22 | `/api/admin/kb/audit/events` | GET | 200 | `code/message/data` |
| 23 | `/api/admin/kb/alerts` | GET | 200 | `code/message/data` |

```powershell
$endpoints = @(
    "/api/admin/kb/cost/summary",
    "/api/admin/kb/audit/events",
    "/api/admin/kb/alerts"
)
foreach ($ep in $endpoints) {
    $resp = Invoke-WebRequest -Uri "http://localhost:8899$ep" -Headers $headers -UseBasicParsing
    assert $resp.StatusCode -eq 200 "$ep should return 200"
}
```

### 4.10 MCP Server 健康检查

| # | Endpoint | 方法 | 期望 Status |
| --- | --- | --- | --- |
| 24 | `http://localhost:8898/healthz` | GET | 200 |

```powershell
$resp = Invoke-WebRequest -Uri "http://localhost:8898/healthz" -UseBasicParsing
assert $resp.StatusCode -eq 200 "MCP healthz should return 200"
```

---

## 5. 第三轮重构重点验证项

以下为第三轮 DDD 重构中涉及 API 契约变更的关键验证点，需确认 response shape 无回归。

### 5.1 Strategy Flags（Wave 2a/4 迁移验证）

```powershell
$resp = Invoke-WebRequest -Uri "http://localhost:8899/api/admin/kb/strategy/flags" -Headers $headers -UseBasicParsing
$body = $resp.Content | ConvertFrom-Json
$items = $body.data.items
# 验证 flags 数量为 7（ManagedFeatureFlags）
assert $items.Count -eq 7 "strategy flags should have 7 items"
# 验证每个 flag 包含必要字段
foreach ($item in $items) {
    assert $null -ne $item.flag_key "flag_key should not be null"
    assert $null -ne $item.status "status should not be null"
    assert $null -ne $item.enabled "enabled should not be null"
}
```

### 5.2 Release Status（Wave 5b 编排迁移验证）

```powershell
$resp = Invoke-WebRequest -Uri "http://localhost:8899/api/admin/kb/release/status" -Headers $headers -UseBasicParsing
$body = $resp.Content | ConvertFrom-Json
$data = $body.data
# 验证 Wave 5b 迁移后字段完整
assert $null -ne $data.config "config field should exist"
assert $null -ne $data.runtime_override "runtime_override field should exist"
assert $null -ne $data.effective_stage "effective_stage field should exist"
assert $null -ne $data.current_strategy "current_strategy field should exist"
assert $null -ne $data.stage_plan "stage_plan field should exist"
assert $null -ne $data.rollback_plan "rollback_plan field should exist"
```

### 5.3 Retrieve 请求（Wave 5a/6/7 综合验证）

> **重要**：此项为第三轮重构的核心验证项，不得跳过。若无知识库数据，须先创建。

```powershell
# 1. 确认是否有知识库
$kbResp = Invoke-WebRequest -Uri "http://localhost:8899/api/admin/kb/bases" -Headers $headers -UseBasicParsing
$kbBody = $kbResp.Content | ConvertFrom-Json
$kbases = $kbBody.data

# 2. 若无知识库，创建一个临时知识库用于验证
if (-not $kbases -or $kbases.Count -eq 0) {
    $createBody = @{ name = "r3_verify_kb"; description = "第三轮验证临时知识库" } | ConvertTo-Json
    $createResp = Invoke-WebRequest -Uri "http://localhost:8899/api/admin/kb/bases" -Method Post -Headers $headers -ContentType "application/json" -Body $createBody -UseBasicParsing
    $createBody = $createResp.Content | ConvertFrom-Json
    $kbId = $createBody.data.kb_id
    Write-Host "Created temp KB: kb_id=$kbId"
} else {
    $kbId = $kbases[0].kb_id
}

# 3. 执行检索请求（即使知识库为空也应返回 200 + 空结果）
$retrieveBody = @{ kb_id = $kbId; query = "测试查询"; top_k = 5 } | ConvertTo-Json
$resp = Invoke-WebRequest -Uri "http://localhost:8899/api/admin/kb/retrieve" -Method Post -Headers $headers -ContentType "application/json" -Body $retrieveBody -UseBasicParsing
assert $resp.StatusCode -eq 200 "retrieve should return 200"
$body = $resp.Content | ConvertFrom-Json
assert $null -ne $body.data.request_id "retrieve response should have request_id"
assert $null -ne $body.data.items "retrieve response should have items array"
```

---

## 6. 清理与收尾

### 6.1 停止服务

验证完成后停止所有服务：

```powershell
docker compose down
```

### 6.2 清理临时账号（可选）

如需清理验证期间创建的临时账号，可直接删除数据库中的记录或保留供后续验证使用。

### 6.3 清理数据卷（可选）

如需完全清理数据（谨慎操作）：

```powershell
docker compose down -v
```

---

## 7. 验收标准

### 7.1 通过条件

全部满足时判定第三轮 Docker 部署验证通过：

1. `docker compose config --quiet` 无错误
2. mysql / redis / milvus / cross-encoder / rag-server / rag-admin / rag-mcp-server 全部 `healthy`
3. rag-server 启动日志无 panic/fatal
4. API smoke test 全部返回 200（§4.2-4.10 共 24 个端点）
5. Strategy flags 返回 7 个 item（§5.1）
6. Release status 包含 6 个必需字段（§5.2）
7. Retrieve 请求返回 request_id 和 items（§5.3，需有知识库）
8. MCP Server healthz 返回 200（§4.10）

### 7.2 已知非回归项

以下行为属已知契约限制，不视为回归：

1. `GET /api/admin/kb/documents` 不带 `kb_id` 参数返回 400（已知契约限制，非回归）
2. `GET /api/admin/kb/retrieve/audit/:request_id` 查询不存在的 request_id 返回 404（正常行为）
3. `GET /api/admin/kb/eval/runs` 在无评估数据时返回空数组（正常空数据语义）
4. `GET /api/admin/kb/experiments` 在无实验配置时返回空数组（正常空数据语义）

### 7.3 禁止通过条件

出现以下情况不得宣告 Docker 验证通过：

1. Docker Compose 无法解析配置
2. 核心服务无法启动或健康检查不通过
3. API smoke test 任一端点返回非 200（已知非回归项除外）
4. rag-server 日志出现 panic/fatal
5. Strategy flags 数量不是 7
6. Release status 缺少必需字段
7. Retrieve 请求返回结构异常（缺少 request_id 或 items）

---

## 8. 验证结果记录模板

验证 Agent 执行完毕后，按以下模板记录结果：

```markdown
## Docker 部署验证结果

| 验证项 | 结果 | 备注 |
| --- | --- | --- |
| docker compose config | PASS/FAIL | |
| mysql healthy | PASS/FAIL | |
| redis healthy | PASS/FAIL | |
| milvus healthy | PASS/FAIL | |
| cross-encoder healthy | PASS/FAIL | |
| rag-server healthy | PASS/FAIL | |
| rag-admin healthy | PASS/FAIL | |
| rag-mcp-server healthy | PASS/FAIL | |
| API smoke (24 endpoints) | PASS/FAIL | 失败端点列表 |
| Strategy flags (7 items) | PASS/FAIL | |
| Release status (6 fields) | PASS/FAIL | |
| Retrieve smoke | PASS/FAIL | 不得 SKIP（须先创建知识库） |
| MCP healthz | PASS/FAIL | |

### 结论

- Docker 部署验证：PASS / FAIL
- 阻塞问题：无 / 问题描述
```

---

## 附录 A：完整验证脚本（PowerShell）

以下脚本可一键执行全部验证（需在有 Docker 权限的环境运行）：

```powershell
# DDD 第三轮 Docker 部署验证脚本
# 用法：在项目根目录执行 powershell -ExecutionPolicy Bypass -File verify-docker-r3.ps1

$ErrorActionPreference = "Continue"
$baseUrl = "http://localhost:8899"
$mcpUrl = "http://localhost:8898"
$passCount = 0
$failCount = 0
$skipCount = 0

function Assert-Ok($condition, $message) {
    if ($condition) {
        Write-Host "[PASS] $message" -ForegroundColor Green
        $script:passCount++
    } else {
        Write-Host "[FAIL] $message" -ForegroundColor Red
        $script:failCount++
    }
}

function Assert-Skip($message) {
    Write-Host "[SKIP] $message" -ForegroundColor Yellow
    $script:skipCount++
}

Write-Host "=== DDD 第三轮 Docker 部署验证 ===" -ForegroundColor Cyan

# 1. 配置验证
Write-Host "`n--- 1. Docker Compose 配置 ---" -ForegroundColor Cyan
docker compose config --quiet 2>$null
Assert-Ok ($LASTEXITCODE -eq 0) "docker compose config 解析"

# 2. 启动服务
Write-Host "`n--- 2. 启动核心服务 ---" -ForegroundColor Cyan
docker compose up -d mysql redis milvus cross-encoder 2>$null
Write-Host "等待基础设施健康（最长 5 分钟）..."
$deadline = (Get-Date).AddMinutes(5)
while ((Get-Date) -lt $deadline) {
    $allHealthy = $true
    foreach ($svc in @("mysql", "redis", "milvus", "cross-encoder")) {
        $status = docker compose ps --format "{{.Status}}" $svc 2>$null
        if ($status -notmatch "healthy") { $allHealthy = $false; break }
    }
    if ($allHealthy) { break }
    Start-Sleep -Seconds 10
}
foreach ($svc in @("mysql", "redis", "milvus", "cross-encoder")) {
    $status = docker compose ps --format "{{.Status}}" $svc 2>$null
    Assert-Ok ($status -match "healthy") "$svc healthy"
}

docker compose up -d rag-server rag-admin rag-mcp-server 2>$null
Write-Host "等待应用服务健康（最长 3 分钟）..."
$deadline = (Get-Date).AddMinutes(3)
while ((Get-Date) -lt $deadline) {
    $allHealthy = $true
    foreach ($svc in @("rag-server", "rag-admin", "rag-mcp-server")) {
        $status = docker compose ps --format "{{.Status}}" $svc 2>$null
        if ($status -notmatch "healthy") { $allHealthy = $false; break }
    }
    if ($allHealthy) { break }
    Start-Sleep -Seconds 10
}
foreach ($svc in @("rag-server", "rag-admin", "rag-mcp-server")) {
    $status = docker compose ps --format "{{.Status}}" $svc 2>$null
    Assert-Ok ($status -match "healthy") "$svc healthy"
}

# 3. 获取 Token（认证路由在 /v1/auth/ 下，使用 email 字段）
Write-Host "`n--- 3. 获取认证 Token ---" -ForegroundColor Cyan
try {
    $loginBody = @{ email = "r3verify@local"; password = "R3Verify@2026" } | ConvertTo-Json
    $loginResp = Invoke-RestMethod -Uri "$baseUrl/v1/auth/login" -Method Post -ContentType "application/json" -Body $loginBody
    $token = $loginResp.data.access_token
    $headers = @{ Authorization = "Bearer $token" }
    Assert-Ok ($null -ne $token) "获取认证 Token"
} catch {
    try {
        $regBody = @{ email = "r3verify@local"; password = "R3Verify@2026"; name = "r3verify" } | ConvertTo-Json
        Invoke-RestMethod -Uri "$baseUrl/v1/auth/register" -Method Post -ContentType "application/json" -Body $regBody
        $loginBody = @{ email = "r3verify@local"; password = "R3Verify@2026" } | ConvertTo-Json
        $loginResp = Invoke-RestMethod -Uri "$baseUrl/v1/auth/login" -Method Post -ContentType "application/json" -Body $loginBody
        $token = $loginResp.data.access_token
        $headers = @{ Authorization = "Bearer $token" }
        Assert-Ok ($null -ne $token) "注册并获取认证 Token"
    } catch {
        Assert-Ok $false "获取认证 Token 失败: $_"
        $headers = @{}
    }
}

# 4. API Smoke Test
Write-Host "`n--- 4. API Smoke Test ---" -ForegroundColor Cyan

$smokeEndpoints = @(
    @{ url = "$baseUrl/healthz"; name = "Health /healthz"; needAuth = $false },
    @{ url = "$baseUrl/readyz"; name = "Health /readyz"; needAuth = $false },
    @{ url = "$baseUrl/api/admin/kb/bases"; name = "KB /bases"; needAuth = $true },
    @{ url = "$baseUrl/api/admin/kb/dashboard/stats"; name = "KB /dashboard/stats"; needAuth = $true },
    @{ url = "$baseUrl/api/admin/kb/documents?kb_id=1"; name = "KB /documents?kb_id=1"; needAuth = $true },
    @{ url = "$baseUrl/api/admin/kb/retrieve/audit"; name = "Retrieval /retrieve/audit"; needAuth = $true },
    @{ url = "$baseUrl/api/admin/kb/metrics/overview"; name = "Retrieval /metrics/overview"; needAuth = $true },
    @{ url = "$baseUrl/api/admin/kb/eval/datasets"; name = "Evaluation /eval/datasets"; needAuth = $true },
    @{ url = "$baseUrl/api/admin/kb/eval/runs"; name = "Evaluation /eval/runs"; needAuth = $true },
    @{ url = "$baseUrl/api/admin/kb/governance/gates"; name = "Governance /governance/gates"; needAuth = $true },
    @{ url = "$baseUrl/api/admin/kb/governance/gate"; name = "Governance /governance/gate"; needAuth = $true },
    @{ url = "$baseUrl/api/admin/kb/strategy/flags"; name = "Governance /strategy/flags"; needAuth = $true },
    @{ url = "$baseUrl/api/admin/kb/strategy/versions"; name = "Governance /strategy/versions"; needAuth = $true },
    @{ url = "$baseUrl/api/admin/kb/strategy/operations"; name = "Governance /strategy/operations"; needAuth = $true },
    @{ url = "$baseUrl/api/admin/kb/phase4/acceptance"; name = "Governance /phase4/acceptance"; needAuth = $true },
    @{ url = "$baseUrl/api/admin/kb/release/status"; name = "Release /release/status"; needAuth = $true },
    @{ url = "$baseUrl/api/admin/kb/release/summary"; name = "Release /release/summary"; needAuth = $true },
    @{ url = "$baseUrl/api/admin/kb/experiments"; name = "Experiment /experiments"; needAuth = $true },
    @{ url = "$baseUrl/api/admin/kb/experiments/summary"; name = "Experiment /experiments/summary"; needAuth = $true },
    @{ url = "$baseUrl/api/admin/kb/cost/summary"; name = "Cost /cost/summary"; needAuth = $true },
    @{ url = "$baseUrl/api/admin/kb/audit/events"; name = "Audit /audit/events"; needAuth = $true },
    @{ url = "$baseUrl/api/admin/kb/alerts"; name = "Alerts /alerts"; needAuth = $true },
    @{ url = "$mcpUrl/healthz"; name = "MCP /healthz"; needAuth = $false }
)

foreach ($ep in $smokeEndpoints) {
    try {
        $h = if ($ep.needAuth) { $headers } else { @{} }
        $resp = Invoke-WebRequest -Uri $ep.url -Headers $h -UseBasicParsing -ErrorAction Stop
        Assert-Ok ($resp.StatusCode -eq 200) $ep.name
    } catch {
        Assert-Ok $false "$($ep.name) - $($_.Exception.Message)"
    }
}

# 5. 重点验证
Write-Host "`n--- 5. 第三轮重点验证 ---" -ForegroundColor Cyan

# Strategy flags 数量
try {
    $resp = Invoke-WebRequest -Uri "$baseUrl/api/admin/kb/strategy/flags" -Headers $headers -UseBasicParsing
    $body = $resp.Content | ConvertFrom-Json
    $count = $body.data.items.Count
    Assert-Ok ($count -eq 7) "Strategy flags 数量 = 7 (实际: $count)"
} catch {
    Assert-Ok $false "Strategy flags 验证失败"
}

# Release status 字段完整性
try {
    $resp = Invoke-WebRequest -Uri "$baseUrl/api/admin/kb/release/status" -Headers $headers -UseBasicParsing
    $body = $resp.Content | ConvertFrom-Json
    $data = $body.data
    $fields = @("config", "runtime_override", "effective_stage", "current_strategy", "stage_plan", "rollback_plan")
    $missing = @()
    foreach ($f in $fields) {
        if ($null -eq $data.$f) { $missing += $f }
    }
    Assert-Ok ($missing.Count -eq 0) "Release status 字段完整 (缺失: $($missing -join ', '))"
} catch {
    Assert-Ok $false "Release status 验证失败"
}

# Retrieve 请求（Wave 5a/6/7 综合验证 - 不得跳过）
try {
    $kbResp = Invoke-WebRequest -Uri "$baseUrl/api/admin/kb/bases" -Headers $headers -UseBasicParsing
    $kbBody = $kbResp.Content | ConvertFrom-Json
    $kbases = $kbBody.data
    if (-not $kbases -or $kbases.Count -eq 0) {
        $createKbBody = @{ name = "r3_verify_kb"; description = "第三轮验证临时知识库" } | ConvertTo-Json
        $createResp = Invoke-WebRequest -Uri "$baseUrl/api/admin/kb/bases" -Method Post -Headers $headers -ContentType "application/json" -Body $createKbBody -UseBasicParsing
        $createBody = $createResp.Content | ConvertFrom-Json
        $kbId = $createBody.data.kb_id
    } else {
        $kbId = $kbases[0].kb_id
    }
    $retrieveBody = @{ kb_id = $kbId; query = "测试查询"; top_k = 5 } | ConvertTo-Json
    $resp = Invoke-WebRequest -Uri "$baseUrl/api/admin/kb/retrieve" -Method Post -Headers $headers -ContentType "application/json" -Body $retrieveBody -UseBasicParsing
    Assert-Ok ($resp.StatusCode -eq 200) "Retrieve 请求返回 200"
    $body = $resp.Content | ConvertFrom-Json
    Assert-Ok ($null -ne $body.data.request_id) "Retrieve response 包含 request_id"
    Assert-Ok ($null -ne $body.data.items) "Retrieve response 包含 items"
} catch {
    Assert-Ok $false "Retrieve 验证失败: $_"
}

# 6. 结果汇总
Write-Host "`n=== 验证结果汇总 ===" -ForegroundColor Cyan
Write-Host "PASS: $passCount" -ForegroundColor Green
Write-Host "FAIL: $failCount" -ForegroundColor Red
Write-Host "SKIP: $skipCount" -ForegroundColor Yellow

if ($failCount -eq 0) {
    Write-Host "`n结论: Docker 部署验证 PASS" -ForegroundColor Green
} else {
    Write-Host "`n结论: Docker 部署验证 FAIL" -ForegroundColor Red
}

# 7. 清理提示
Write-Host "`n验证完成后执行清理: docker compose down" -ForegroundColor Yellow
```

将以上脚本保存为 `verify-docker-r3.ps1`，在项目根目录执行即可一键验证。
