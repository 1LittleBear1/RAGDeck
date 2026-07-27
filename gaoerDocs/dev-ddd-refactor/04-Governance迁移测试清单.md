# Governance 迁移测试清单

> 版本：v1  
> 日期：2026-07-03  
> 状态：测试护栏  
> 适用分支：dev  
> 关联计划：[04-Governance上下文DDD迁移实施计划-codex.md](./04-Governance上下文DDD迁移实施计划-codex.md)

---

## 1. 基线检查

```powershell
git status --short --branch
cd backend
go test ./internal/rag/...
go test ./internal/config/...
go test ./api/handler/kb/...
go test ./internal/contexts/governance/...
go build ./...
```

---

## 2. 阶段测试

### domain

```powershell
cd backend
go test ./internal/contexts/governance/domain/...
go build ./...
```

检查：

1. domain 不依赖 config.Global、GORM、Hertz、Milvus、Redis。
2. domain 不接收 `*config.Config`。
3. Gate no-data/partial-data/DAO-error 语义明确。

### application

```powershell
cd backend
go test ./internal/contexts/governance/application/...
go test ./api/handler/kb -run Governance
go build ./...
```

检查：

1. `/governance/gates` 不变。
2. `/governance/gate` 不变。
3. `/governance/gates/check` 不变。
4. `/phase4/acceptance` 不变。

### infrastructure / wrappers

```powershell
cd backend
go test ./internal/contexts/governance/infrastructure/...
go test ./internal/rag/...
go test ./internal/config/...
go build ./...
```

检查：

1. `phase3admin.UpdateFlag` config mutation 和 Milvus reconfigure 行为不变。
2. rollback reconfigure 失败不污染状态。
3. index switch DB/Milvus 失败有恢复或补偿记录。

### 主链路回归

```powershell
cd backend
go test ./api/handler/kb -run Retrieve
go test ./api/handler/kb/...
go test ./...
go build ./...
```

检查：

1. retrieve 仍使用 release decision。
2. retrieve 仍使用 experiment decision。
3. semantic cache strategy version 不变。

---

## 3. API 兼容回归

必须覆盖：

1. `/api/admin/kb/strategy/*`。
2. `/api/admin/kb/experiments/*`。
3. `/api/admin/kb/index-lifecycle/*`。
4. `/api/admin/kb/vector/*`。
5. `/api/admin/kb/governance/gates`。
6. `/api/admin/kb/governance/gate`。
7. `/api/admin/kb/governance/gates/check`。
8. `/api/admin/kb/phase4/acceptance`。

---

## 4. 禁止通过条件

1. `/phase4/acceptance` 不可用。
2. `phase1/phase2` wire value 变化。
3. YAML/env/snapshot schema 变化。
4. strategy rollback 失败污染状态。
5. index switch 失败无恢复或补偿。
6. Governance 新增代码无法回答“是否在管控变更”。
