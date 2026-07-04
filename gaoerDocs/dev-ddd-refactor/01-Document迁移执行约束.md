# Document 迁移执行约束

> 版本：v1  
> 日期：2026-07-03  
> 状态：执行护栏  
> 适用分支：dev  
> 关联计划：[01-Document上下文DDD迁移实施计划-codex.md](./01-Document上下文DDD迁移实施计划-codex.md)

---

## 1. 必须遵守

1. 必须基于 `dev` 分支执行。
2. 第一轮只做行为不变的边界建立和薄切迁移。
3. 必须使用 dev 分支代码事实校验计划，不得基于其他分支推断。
4. `UploadDocument` 必须保持“上传成功后创建 doc/job 并发布队列消息”的异步语义。
5. consumer 的 claim、pause、retry、failure classify、ack、metrics 语义必须不变。
6. `enable_cleaning: false` 时，cleaner 不得改变内容、chunk、sidecar、入库结果。
7. HTTP 路由、请求参数、响应结构不变。
8. 数据库表结构和 migration 不变。
9. 已有测试不得删除或跳过。

---

## 2. 禁止事项

1. 禁止让 handler 同步执行完整入库。
2. 禁止第一轮合并 `chunking` 与 `splitter` 两套切分算法。
3. 禁止第一轮合并 `documentparser.HTTPProvider` 与 `parserprovider.DoclingClient`。
4. 禁止在 domain 中引入 GORM、Hertz、Milvus SDK、Redis、Eino schema、config、OS 文件 I/O、metrics/log。
5. 禁止把 `schema.Document` 直接作为 Document domain 类型。
6. 禁止 cleaner 默认开启、默认改写内容或默认拒绝入库。
7. 禁止重写 OSS、Milvus manager、Redis queue、parser sidecar 协议。

---

## 3. 第一轮范围

包含：

1. Document domain 自有类型和端口。
2. application 服务骨架。
3. 包装现有 parser/chunking/splitter/indexer 的 adapter。
4. queue consumer 内部可控编排点的最小委托。

不包含：

1. 切分算法统一。
2. parser provider 去重。
3. semantic split 重构。
4. cleaner 正式接入默认链路。
5. 上传接口同步化。

---

## 4. 每步交付要求

每个阶段必须记录：

1. 修改文件。
2. 是否改变上传接口契约。
3. 是否改变队列状态机。
4. 是否改变 chunk 输出。
5. 是否改变 cleaner 默认行为。
6. 已执行测试和结果。
