# Retrieval 迁移执行约束

> 版本：v1  
> 日期：2026-07-03  
> 状态：执行护栏  
> 适用分支：dev  
> 关联计划：[02-Retrieval上下文DDD迁移实施计划-codex.md](./02-Retrieval上下文DDD迁移实施计划-codex.md)

---

## 1. 必须遵守

1. 必须基于 `dev` 分支执行。
2. 第一轮不统一 HTTP、legacy KB、MCP 三个入口。
3. `/v1/retrieve` 实际 wire response 必须保持不变。
4. MCP 默认继续通过 HTTP client 调 `/v1/retrieve`。
5. semantic cache 必须保持“检索前短路 + 检索后回填”的位置。
6. legacy KB retrieve 不传 kb_id/kb_ids 时检索所有 active KB 的语义不变。
7. MCP 仍要求 kb_id 或 kb_ids。
8. HTTP API、数据库结构、日志字段、成本字段、审计字段不做未评审变更。

---

## 2. 禁止事项

1. 禁止第一轮让 MCP 直连 application。
2. 禁止按未使用 DTO 重塑 `/v1/retrieve` 响应。
3. 禁止把 `schema.Document`、Milvus `entity`、Eino retriever 类型放入 domain。
4. 禁止把 `KBRetrieveLog` 放入 retrieval domain。
5. 禁止移除 semantic cache hit 日志、成本、metrics。
6. 禁止重写 HybridRetriever 全链路。
7. 禁止 per request 创建 Cross-Encoder gRPC 连接。

---

## 3. 第一轮范围

包含：

1. domain 自有 CandidateDoc/Policy 类型。
2. application façade 和 decorator 设计。
3. infrastructure 包装现有 `milvus/retrieval`。
4. 契约快照和测试护栏。

不包含：

1. 三入口统一替换。
2. MCP 拓扑改变。
3. HybridRetriever 完整拆分。
4. semantic cache 行为改变。

---

## 4. 每步交付要求

每个阶段必须记录：

1. `/v1/retrieve` 响应是否变化。
2. MCP 是否仍走 HTTP client。
3. semantic cache hit/miss/backfill 是否变化。
4. 检索排序和 empty/refusal 行为是否变化。
5. 已执行测试和结果。
