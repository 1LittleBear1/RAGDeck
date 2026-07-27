# KB 上下文 DDD 迁移实施计划（Codex 修订版）

> 版本：v1-codex  
> 日期：2026-07-03  
> 状态：可作为第一轮执行计划  
> 适用分支：dev  
> 基准说明：计划文档来自当前工作区，代码事实必须以 `dev` 分支为准。

---

## 1. 第一轮目标

KB 第一轮只做“防腐适配 + 行为不变抽取”，不做大规模 handler 重排和路由重组。

第一轮目标：

1. 在 dev 已有 `backend/internal/contexts/kb/` 骨架内补充 KB domain/application/infrastructure 边界。
2. 保留现有 HTTP 路由、请求参数、响应结构、分页字段和错误语义。
3. 保留现有 DAO、表结构、Milvus 包位置和 queue 行为。
4. 先抽 `KBService`、`DocumentCommandService`、`JobService` façade，让 handler 局部转调。
5. 明确保留 tenant legacy fallback、collection lazy assign、上传/job 状态机、删除副作用。

---

## 2. dev 分支事实

1. `backend/internal/contexts/kb/{domain,application,infrastructure,interfaces}/doc.go` 已存在。
2. `handler.go` 是大型入口文件，但上传、检索、metrics、job、dashboard 等能力混杂，不应一次性拆完。
3. tenant 隔离存在 legacy fallback：tenant 匹配或 `tenant_id=0 AND user_id=?`。
4. collection binding 会懒写 `vector_collection`，失败时回退到配置 collection，并支持多 KB 按 collection 分组检索。
5. 上传会在事务中创建 document/job，然后发布 `KnowledgeIngestPayload`；发布失败要标记 doc/job failed。
6. job 状态机已有 failed/dead retry、cancel、claim、retry due、operation log 等规则。
7. `KBIndexRegistry` 已有 `IndexVersion/CollectionName/CollectionRole/BuildStatus` 等字段，没有 `KbID`。
8. `ragplatform/` 在 dev 上存在占位代码，不能简单假设不存在。

---

## 3. 第一轮包含范围

### 3.1 domain

允许：

1. 按现有行为定义 KB、Document、IngestJob、CollectionBinding、ActorScope 的领域视图。
2. 明确 legacy tenant fallback。
3. 明确 job 状态转移规则。
4. 明确 collection binding 的 lazy assign、config fallback、多 collection target 语义。

禁止：

1. 裁剪现有 DTO 所需字段。
2. 给 `KBIndexRegistry` 引入 `KbID`。
3. 改变 soft delete、file hash 去重、operation log、job retry/cancel 语义。

### 3.2 application

允许：

1. `KBService`：Create/List/Get/Delete 的 façade。
2. `DocumentCommandService`：Upload/Delete/List 的 façade，保留异步队列。
3. `JobService`：List/Get/Retry/Cancel，保留 transition bool/error。
4. `CollectionBindingService`：Assign/ResolveForIngest/ResolveForRetrieve。

禁止：

1. 迁移 index lifecycle 到 KB 首轮。
2. 重写 `ragqueue/consumer.go` 主流程。
3. 大规模移动 dashboard、cost、audit、alerts、semantic cache、embedding cache。

### 3.3 infrastructure

允许：

1. 包装现有 model DAO。
2. 包装现有 collection binding helper。
3. 包装现有 Milvus drop collection 行为。

禁止：

1. 改数据库表结构。
2. 改 collection 命名和 fallback 行为。
3. 改 route registration。

---

## 4. 修订后的迁移步骤

### 步骤 1：冻结 KB API 和副作用清单

1. 记录 `/api/kb` 与 `/api/admin/kb` 双入口路由。
2. 记录 Create KB、Upload、Retry、Cancel、Delete 的副作用。
3. 记录 tenant fallback 和 collection lazy assign 行为。

验证：

```powershell
cd backend
go test ./api/handler/kb/...
go test ./internal/model/...
go build ./...
```

### 步骤 2：定义 domain 视图和状态机

1. 新增 KB、Document、Job 的领域视图，字段必须覆盖现有 DTO 和状态机。
2. 新增 `ActorScope` 与 `LegacyTenantFallback`。
3. 新增 `JobTransitionPolicy`。
4. 新增 `CollectionBinding` 视图，不引入 `KbID` 到 index registry。

验证：

```powershell
cd backend
go test ./internal/contexts/kb/domain/...
go test ./api/handler/kb -run Isolation
go build ./...
```

### 步骤 3：建立 application façade

1. `KBService` 包装创建、列表、删除。
2. `DocumentCommandService` 包装上传、去重、事务建 doc/job、publish compensation。
3. `JobService` 包装 retry/cancel/list/get。
4. handler 暂时可保持在原文件，只做局部转调。

验证：

```powershell
cd backend
go test ./internal/contexts/kb/application/...
go test ./api/handler/kb/...
go build ./...
```

### 步骤 4：建立 infrastructure adapter

1. DAO adapter 复用现有 `model` 包。
2. Collection adapter 复用现有 `knowledge_base_binding.go` 逻辑。
3. Storage/Milvus adapter 只包装现有行为。

验证：

```powershell
cd backend
go test ./internal/contexts/kb/infrastructure/...
go test ./internal/model/...
go test ./internal/milvus/...
go build ./...
```

### 步骤 5：最小 handler 变薄

1. 按函数逐个替换，不拆路由。
2. 不移动 adminOnly 路由 gating。
3. 不把非 KB 上下文能力塞入 KB。

验证：

```powershell
cd backend
go test ./api/handler/kb/...
go test ./internal/ragqueue/...
go test ./...
go build ./...
```

---

## 5. 后续迭代

以下内容不进入第一轮：

1. 路由注册重组。
2. 完整拆分 `handler.go`。
3. index lifecycle 迁移。
4. retrieval debug、cost、audit、alerts、dashboard 迁移。
5. 废弃 `ragplatform/`。
6. 改写 `ragqueue/consumer.go` 主流程。

---

## 6. 最终验收

```powershell
cd backend
go test ./internal/contexts/kb/...
go test ./api/handler/kb/...
go test ./internal/model/...
go test ./internal/ragqueue/...
go test ./internal/milvus/...
go test ./...
go build ./...
```

验收必须说明：

1. tenant legacy fallback 是否保留。
2. collection lazy assign 和 config fallback 是否保留。
3. upload publish failure compensation 是否保留。
4. job retry/cancel 状态机是否保留。
5. 是否修改 HTTP API 或数据库结构。
