# Retrieval 迁移测试清单

> 版本：v1  
> 日期：2026-07-03  
> 状态：测试护栏  
> 适用分支：dev  
> 关联计划：[02-Retrieval上下文DDD迁移实施计划-codex.md](./02-Retrieval上下文DDD迁移实施计划-codex.md)

---

## 1. 基线检查

```powershell
git status --short --branch
cd backend
go test ./internal/milvus/retrieval/...
go test ./api/handler/kb -run Retrieve
go test ./api/handler/rag/...
go test ./internal/mcp/...
go test ./internal/cache/...
go build ./...
```

---

## 2. 阶段测试

### domain

```powershell
cd backend
go test ./internal/contexts/retrieval/domain/...
go build ./...
```

检查 domain 禁止依赖：

1. Milvus SDK。
2. Eino schema/retriever。
3. GORM。
4. Hertz。
5. Redis。
6. gRPC。
7. `internal/model`。
8. `internal/config`。

### application

```powershell
cd backend
go test ./internal/contexts/retrieval/application/...
go test ./api/handler/kb -run Retrieve
go build ./...
```

检查：

1. `/v1/retrieve` 响应字段不变。
2. semantic cache 执行位置不变。
3. legacy 无 kb 参数语义不变。

### infrastructure

```powershell
cd backend
go test ./internal/contexts/retrieval/infrastructure/...
go test ./internal/milvus/retrieval/...
go build ./...
```

检查：

1. dense fallback 不变。
2. hybrid dense+sparse 并发降级不变。
3. Cross-Encoder fallback 不变。

### adapters

```powershell
cd backend
go test ./api/handler/kb -run Retrieve
go test ./api/handler/rag/...
go test ./internal/mcp/...
go test ./...
go build ./...
```

---

## 3. 契约回归

必须覆盖：

1. `/v1/retrieve` API Key/JWT/legacy app_id。
2. `/v1/retrieve` 成功、空结果、拒答、401/403/404/timeout/error envelope。
3. legacy KB retrieve 单 KB、多 KB、无 KB 参数。
4. MCP input validation、Authorization 透传、upstream error mapping、structured output。
5. semantic cache disabled/debug/shadow bypass、scope、exact top_k、hit 短路、backfill、refusal 不回填。
6. multi collection merge。
7. TopK clamp。
8. evidence gate 和 citation check。

---

## 4. 禁止通过条件

1. `/v1/retrieve` JSON 字段变化。
2. MCP 不再走 HTTP client。
3. semantic cache hit 不再写日志/成本/metrics。
4. domain 引入 Milvus/Eino/GORM/Hertz。
5. 检索排序 golden 非预期变化。
