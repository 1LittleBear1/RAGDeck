# Document 迁移测试清单

> 版本：v1  
> 日期：2026-07-03  
> 状态：测试护栏  
> 适用分支：dev  
> 关联计划：[01-Document上下文DDD迁移实施计划-codex.md](./01-Document上下文DDD迁移实施计划-codex.md)

---

## 1. 基线检查

```powershell
git status --short --branch
cd backend
go test ./internal/documentparser/...
go test ./internal/milvus/chunking/... ./internal/milvus/splitter/... ./internal/milvus/chunkmeta/...
go test ./internal/parserprovider/...
go test ./internal/cleaner/...
go test ./internal/ragqueue/...
go test ./api/handler/kb/...
go build ./...
```

---

## 2. 阶段测试

### domain

```powershell
cd backend
go test ./internal/contexts/document/domain/...
go build ./...
```

检查：

1. domain 不依赖 Eino schema、GORM、Hertz、Milvus、Redis、config、OS 文件 I/O。
2. domain 类型不暴露 `*schema.Document`。

### application

```powershell
cd backend
go test ./internal/contexts/document/application/...
go test ./internal/ragqueue/...
go build ./...
```

检查：

1. consumer 状态机不变。
2. handler 不同步执行入库。

### infrastructure

```powershell
cd backend
go test ./internal/contexts/document/infrastructure/...
go test ./internal/documentparser/...
go test ./internal/parserprovider/...
go test ./internal/cleaner/...
go build ./...
```

检查：

1. parser client 与 sidecar server 角色不混淆。
2. cleaner disabled/shadow 行为不改变内容。

### queue 接入

```powershell
cd backend
go test ./internal/ragqueue/...
go test ./api/handler/kb/...
go test ./...
go build ./...
```

检查：

1. 上传仍返回 `document_id/job_id/status=pending`。
2. Redis ack、retry scanner、pause 开关行为不变。
3. publish 失败仍回写 doc/job failed。

---

## 3. Golden 回归

至少覆盖：

1. markdown。
2. txt。
3. pdf/docx 结构块。
4. 表格。
5. OCR 低置信度样本。
6. html 前导恢复样本。

对比：

1. chunk count。
2. content。
3. chunk id。
4. offset。
5. parent metadata。
6. table_ids。
7. ocr_confidence。
8. split_strategy/split_version。
9. embedding_content/hash。
10. normalized_path。

---

## 4. 禁止通过条件

1. `go test ./internal/ragqueue/...` 失败且未解释。
2. 上传返回结构变化。
3. cleaner 默认关闭时内容变化。
4. chunk golden 出现非预期差异。
5. domain 引入 Eino schema 或 Milvus SDK。
