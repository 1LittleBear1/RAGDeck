# DDD 重构技术债修复方案

> 日期：2026-07-10
> 基准：`13-DDD重构任务汇总报告.md` 技术债清单
> 分支：dev

---

## 1. 概述

本文档对 DDD 重构后遗留的技术债进行分级处置：
- **本次修复**（TD-1 / TD-4 / TD-5）：代码与配置层面，可立即闭环
- **留待后续**（TD-2 / TD-3 / TD-6 / TD-7）：环境或契约层面，日常维护时处理

---

## 2. 本次修复项

### TD-1：删除 `internal/rag/governance` re-export shim

| 项目 | 内容 |
| --- | --- |
| 级别 | P3 |
| 现状 | `internal/rag/governance/governance.go` 是过渡 shim，将常量/类型 re-export 给 `config.go`。config.go 已同时 import 了 `govdomain "interview-agents/internal/contexts/governance/domain"`，但 11 处调用仍用 `governance.XXX` 而非 `govdomain.XXX` |
| 影响 | 旧包未彻底清除，是 DDD 旧包清理的最后一环 |
| 修复方案 | 1. 将 config.go 中 11 处 `governance.XXX` 替换为 `govdomain.XXX`<br>2. 移除 `"interview-agents/internal/rag/governance"` import<br>3. 删除 `internal/rag/governance/` 目录（governance.go + governance_test.go） |
| 涉及文件 | `backend/internal/config/config.go`、删除 `backend/internal/rag/governance/` |
| 风险 | 低 - govdomain 已定义全部所需常量/函数，shim 只是 re-export |
| 验证 | `go build ./...` + `go test ./internal/config/...` + `go test ./internal/rag/governance/...`（删除后无此包） |

**config.go 中需替换的 11 处引用：**

| 行号 | 原始 | 替换为 |
| --- | --- | --- |
| 1049 | `governance.FlagGovernanceAlerts, governance.FlagExperimentPlatform` | `govdomain.FlagGovernanceAlerts, govdomain.FlagExperimentPlatform` |
| 1055 | `governance.FlagVectorOps, governance.FlagIndexLifecycle` | `govdomain.FlagVectorOps, govdomain.FlagIndexLifecycle` |
| 1061 | `governance.FlagCostGovernance, governance.FlagCostDashboard` | `govdomain.FlagCostGovernance, govdomain.FlagCostDashboard` |
| 1067 | `governance.FlagAuditCenter, governance.FlagComplianceAudit` | `govdomain.FlagAuditCenter, govdomain.FlagComplianceAudit` |
| 1073 | `governance.FlagWeeklyReport` | `govdomain.FlagWeeklyReport` |
| 1078 | `governance.FlagVectorOps, governance.FlagMilvusOpsTooling` | `govdomain.FlagVectorOps, govdomain.FlagMilvusOpsTooling` |
| 1084 | `governance.FlagVectorOps, governance.FlagCollectionSwitchGuard` | `govdomain.FlagVectorOps, govdomain.FlagCollectionSwitchGuard` |
| 1553 | `governance.MetricKeys()` | `govdomain.MetricKeys()` |
| 1679 | `governance.MetricKeys()` | `govdomain.MetricKeys()` |
| 1856 | `governance.FeatureFlagKeys()` | `govdomain.FeatureFlagKeys()` |
| 1857 | `governance.MetricKeys()` | `govdomain.MetricKeys()` |

---

### TD-4：从 `.env.example` 补齐 `.env` 缺失 key

| 项目 | 内容 |
| --- | --- |
| 级别 | P3 |
| 现状 | `.env` 缺少 `.env.example` 中的约 41 个 key（RAG feature flags、Document Parser、MCP、Admin 等），大部分在 docker-compose.yml 中有 `${VAR:-default}` 默认值 |
| 影响 | 本地开发时部分功能可能使用非预期默认值 |
| 修复方案 | 从 `.env.example` 补齐缺失 key，使用 `.env.example` 中的默认值（非占位符值） |
| 涉及文件 | `.env` |
| 风险 | 低 - 只新增 key，不修改已有 key |
| 验证 | `docker compose config --quiet` 确认无未定义变量 |

**需补齐的 key 分类：**

| 分类 | key 列表 |
| --- | --- |
| MySQL | `MYSQL_ROOT_PASSWORD` |
| RAG feature flags | `APP_ENV`、`RAG_ENABLED`、`RAG_ENABLE_PROD_GUARD`、`RAG_ENABLE_INGEST_RETRY`、`RAG_ENABLE_RETRIEVE_AUDIT`、`RAG_MAX_RETRY_COUNT`、`RAG_RETRY_BACKOFF_MS`、`RAG_RETRIEVE_TIMEOUT_MS`、`RAG_USER_QPS_LIMIT`、`RAG_ENABLE_HYBRID_RETRIEVAL`、`RAG_ENABLE_QUERY_REWRITE`、`RAG_ENABLE_DYNAMIC_TOPK`、`RAG_ENABLE_ADVANCED_RERANK`、`RAG_HYBRID_DENSE_WEIGHT`、`RAG_HYBRID_SPARSE_WEIGHT`、`RAG_CANDIDATE_TOPK`、`RAG_MIN_TOPK`、`RAG_MAX_TOPK`、`RAG_REWRITE_TIMEOUT_MS`、`RAG_REWRITE_MAX_EXPANSIONS`、`RAG_RERANK_TIMEOUT_MS`、`RAG_RERANK_MODEL`、`RAG_RERANK_SERVER_ADDRESS` |
| Document Parser | `DOCUMENT_PARSER_PROVIDER`、`DOCUMENT_PARSER_ENGINE`、`DOCUMENT_PARSER_ENDPOINT`、`DOCUMENT_PARSER_TIMEOUT_MS`、`DOCUMENT_PARSER_STRICT_MODE`、`DOCUMENT_PARSER_SAVE_SIDECAR`、`OCR_PROVIDER`、`OCR_ENDPOINT`、`OCR_TIMEOUT_MS` |
| Docling | `DOCLING_SERVE_IMAGE`、`DOCLING_SERVE_PORT`、`DOCLING_SERVE_ENABLE_UI`、`PARSER_PROVIDER_PORT`、`DOCLING_BASE_URL`、`DOCLING_TIMEOUT_MS` |
| Admin | `ADMIN_PORT`、`ADMIN_API_BASE_URL` |
| MCP | `MCP_ENABLED`、`MCP_TRANSPORT`、`MCP_HOST`、`MCP_PORT`、`MCP_ENDPOINT`、`MCP_ALLOWED_ORIGINS`、`MCP_UPSTREAM_TIMEOUT_MS`、`MCP_ENABLE_LEGACY_APP_ID` |
| MCP upstream | `RAG_BASE_URL`、`RAG_ACCESS_TOKEN` |
| Ark | `ARK_EMBEDDING_API_TYPE` |

---

### TD-5：修复 bootstrap admin 密码不更新导致 401

| 项目 | 内容 |
| --- | --- |
| 级别 | P3 |
| 现状 | `bootstrap.go` 中，当用户已存在时直接 `return nil` 跳过，不更新密码。若数据库中已有同邮箱用户但密码不同（如之前用其他密码创建），登录会返回 401 |
| 影响 | Docker 部署后无法使用 config.yaml 配置的 bootstrap admin 账号登录 |
| 修复方案 | 当用户已存在时，检查密码是否匹配 config 中的 `BootstrapAdminPassword`；若不匹配，更新密码 hash |
| 涉及文件 | `backend/internal/auth/bootstrap.go` |
| 风险 | 低 - 只在 bootstrap admin 场景触发，不影响普通用户 |
| 验证 | `go test ./internal/auth/...` |

**修复逻辑：**

```go
// 现有逻辑（bootstrap.go:50-55）
existingUser, err := userRepo.GetByEmail(email)
if err == nil && existingUser.ID > 0 {
    log.Printf("[Bootstrap] User already exists: ...")
    return nil  // 问题：不更新密码
}

// 修复后逻辑
existingUser, err := userRepo.GetByEmail(email)
if err == nil && existingUser.ID > 0 {
    // 用户已存在，检查密码是否匹配配置
    if !CheckPassword(password, existingUser.PasswordHash) {
        // 密码不匹配，更新为当前配置的密码
        passwordHash, err := HashPassword(password)
        if err != nil {
            log.Printf("[Bootstrap] Hash password failed: %v", err)
            return err
        }
        existingUser.PasswordHash = passwordHash
        if err := userRepo.Update(existingUser); err != nil {
            log.Printf("[Bootstrap] Update password failed: %v", err)
            return err
        }
        log.Printf("[Bootstrap] Password updated for existing user: email=%s", email)
    }
    return nil
}
```

---

## 3. 留待后续处理项

| # | 级别 | 技术债 | 不现在处理的原因 | 建议时机 |
| --- | --- | --- | --- | --- |
| TD-2 | P3 | `cmd/rag-mcp-server` 集成测试环境不稳定 | 已有 `testing.Short()` 门控，是环境问题不是代码问题 | CI 搭建时配置 `-short` 或环境隔离 |
| TD-3 | P3 | `go test -race` 未执行 | 当前环境不支持 cgo 64-bit | 迁移到支持 cgo 的环境后补充 |
| TD-6 | P3 | `GET /api/admin/kb/documents` 无参返回 400 | 已知契约限制，前端未报问题 | 如前端需要无参查询时再做兼容 |
| TD-7 | P3 | `internal/rag/indexlifecycle` 无测试 | 功能稳定，非主链路 | 日常维护时补充单元测试 |

---

## 4. 验证计划

修复完成后执行以下验证：

| 验证项 | 命令 | 期望结果 |
| --- | --- | --- |
| 全量编译 | `go build ./...` | exit 0 |
| config 测试 | `go test ./internal/config/...` | PASS |
| auth 测试 | `go test ./internal/auth/...` | PASS |
| 上下文测试 | `go test ./internal/contexts/...` | 全部 PASS |
| handler 测试 | `go test ./api/handler/kb/...` | PASS |
| 旧包引用扫描 | `rg "rag/governance" backend` | 0 匹配（config.go 不再引用） |
| Docker 配置 | `docker compose config --quiet` | exit 0 |
