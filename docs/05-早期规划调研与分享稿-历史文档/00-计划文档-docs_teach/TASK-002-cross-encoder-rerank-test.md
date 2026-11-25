# Cross-Encoder 效果验证文档

## 目标

这份文档用于验证两件事：

1. `cross-encoder` 是否真的被 `rag-server` 调用了
2. 开启 `cross-encoder` 后，检索结果是否比未开启时更好

这里采用 **A/B 对照实验**：

- A 组：关闭高级重排，作为基线
- B 组：开启 `cross-encoder` 高级重排

然后对比两次检索结果、日志和数据库审计记录。

---

## 先说结论

不要直接照旧文档里的这条命令测试：

```bash
curl -X POST http://localhost:8899/api/v1/retrieve ...
```

原因有两个：

1. 当前 `docker-compose.yml` 默认没有把 `rag-server` 的 `8899` 端口暴露到宿主机
2. 当前项目实际公开路由是 `/v1/retrieve`，不是 `/api/v1/retrieve`

所以本文档统一使用：

- `docker exec` 进入 `rag-server` 容器内部发请求
- 实际路由 `/v1/retrieve`

---

## 前置条件

开始前请先确认以下条件满足：

1. 整个项目已经启动成功：

```powershell
cd d:\golang陪跑\RAG管理项目github版本\rag-retrievalOps
docker-compose up -d --build
docker-compose ps
```

2. 至少下面两个服务是健康的：

- `rag-server`
- `cross-encoder`

你可以执行：

```powershell
docker-compose ps rag-server cross-encoder
```

3. 已经存在一个可用的知识库，并且其中有已完成向量化的文档

如果你还没有知识库，建议先在 `rag-admin` 中创建一个：

- 地址: `http://localhost:3003`
- 默认引导账号:
  - 邮箱: `admin@example.com`
  - 密码: `Admin@123456`

---

## 推荐测试语料

如果你想更明显地看出 `cross-encoder` 的效果，建议在同一个知识库里准备 3 到 5 篇“关键词相近，但语义相关度不同”的文档。

例如可以手工上传下面几段文本为 `.txt` 文件：

### 文档 1：真正答案

```text
RAG（Retrieval-Augmented Generation，检索增强生成）是一种先从外部知识库中检索相关资料，再把检索结果作为上下文提供给大语言模型生成答案的方法。
它的核心目标是减少模型幻觉，并让回答能基于企业知识库或指定文档。
```

### 文档 2：关键词相近但不是定义

```text
RAG 系统通常由检索、重排、提示拼接和生成几个步骤组成。
其中重排模块用于把最相关的文档排到前面，但这段内容并不是在定义 RAG 是什么。
```

### 文档 3：干扰项

```text
Milvus 是一个向量数据库，常用于保存文档向量并执行相似度检索。
它常常被用于实现 RAG 系统中的召回阶段，但它本身并不等同于 RAG。
```

### 文档 4：更强干扰项

```text
检索、生成、知识库、向量、文档分块、召回、排序，这些都是现代问答系统中的常见术语。
这段话包含很多和 RAG 相关的关键词，但并没有直接回答“什么是 RAG”。
```

推荐测试查询：

```text
什么是 RAG？
```

这类“关键词接近但真正答案只有一篇”的场景，更容易看出 `cross-encoder` 是否把真正答案排到了更前面。

---

## 获取 `kb_id`

你需要先拿到一个真实的知识库 ID。

### 方法 1：在管理后台查看

进入 `rag-admin` 后，找到你刚创建的知识库，记下它的 ID。

### 方法 2：直接查 MySQL

```powershell
docker exec rag-platform-mysql-1 mysql -uroot -proot -D interview_agent -e "SELECT id, name, status, created_at FROM kb_knowledge_base ORDER BY id DESC;"
```

记下你要测试的那一行 `id`，下面假设它是 `1`。

---

## A 组：关闭 Cross-Encoder

### 第一步：修改 `.env`

把项目根目录 `.env` 里的这两个值改成：

```env
RAG_ENABLE_ADVANCED_RERANK=false
RAG_RERANK_MODEL=jaccard-v1
```

### 第二步：重建并重启 `rag-server`

```powershell
cd d:\golang陪跑\RAG管理项目github版本\rag-retrievalOps
docker-compose up -d --force-recreate rag-server
```

如果你刚同时改过镜像相关内容，也可以执行：

```powershell
docker-compose up -d --build --force-recreate rag-server
```

### 第三步：进入 `rag-server` 容器

```powershell
docker exec -it rag-platform-rag-server-1 sh
```

下面命令都在容器内执行。

### 第四步：登录，获取 JWT

```sh
TOKEN=$(curl -sS -X POST http://localhost:8899/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"admin@example.com","password":"Admin@123456"}' \
  | sed -n 's/.*"access_token":"\([^"]*\)".*/\1/p')

echo "$TOKEN"
```

如果输出了一长串 token，说明登录成功。

### 第五步：执行检索并保存结果

把下面的 `<KB_ID>` 替换成你的真实知识库 ID：

```sh
curl -sS -X POST http://localhost:8899/v1/retrieve \
  -H 'Content-Type: application/json' \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"query":"什么是 RAG？","kb_ids":[<KB_ID>],"top_k":5}' \
  > /tmp/retrieve-baseline.json

cat /tmp/retrieve-baseline.json
```

记录以下信息：

- 返回结果里第 1 条文档是不是“真正定义 RAG 的那篇”
- 前 3 条里干扰项有多少
- 本次响应对应的 `request_id`

执行完后输入：

```sh
exit
```

退出容器。

### 第六步：记录数据库中的检索日志

```powershell
docker exec rag-platform-mysql-1 mysql -uroot -proot -D interview_agent -e "SELECT id, request_id, query, rerank_model, rerank_ms, result_status, created_at FROM kb_retrieve_log ORDER BY id DESC LIMIT 5;"
```

A 组你重点看：

- `rerank_model` 是否为 `jaccard-v1`，或不是 `cross-encoder-v1`
- `rerank_ms` 是否较小

---

## B 组：开启 Cross-Encoder

### 第一步：修改 `.env`

把 `.env` 里的这两个值改成：

```env
RAG_ENABLE_ADVANCED_RERANK=true
RAG_RERANK_MODEL=cross-encoder-v1
```

### 第二步：重建并重启相关服务

```powershell
cd d:\golang陪跑\RAG管理项目github版本\rag-retrievalOps
docker-compose up -d --force-recreate rag-server cross-encoder
```

如果你刚改过 `cross-encoder` 镜像或依赖，也可以执行：

```powershell
docker-compose up -d --build --force-recreate rag-server cross-encoder
```

### 第三步：确认服务状态

```powershell
docker-compose ps rag-server cross-encoder
docker-compose logs --tail=100 rag-server
```

确认两件事：

- `rag-server` 是 `running` 或 `healthy`
- `cross-encoder` 是 `healthy`

### 第四步：再次进入 `rag-server` 容器

```powershell
docker exec -it rag-platform-rag-server-1 sh
```

### 第五步：重新获取 JWT

```sh
TOKEN=$(curl -sS -X POST http://localhost:8899/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"admin@example.com","password":"Admin@123456"}' \
  | sed -n 's/.*"access_token":"\([^"]*\)".*/\1/p')
```

### 第六步：再次执行相同检索

```sh
curl -sS -X POST http://localhost:8899/v1/retrieve \
  -H 'Content-Type: application/json' \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"query":"什么是 RAG？","kb_ids":[<KB_ID>],"top_k":5}' \
  > /tmp/retrieve-cross-encoder.json

cat /tmp/retrieve-cross-encoder.json
```

记录以下信息：

- 第 1 条结果是否比 A 组更接近“RAG 的定义”
- 前 3 条里干扰项是否更少
- 本次响应的 `request_id`

执行完后输入：

```sh
exit
```

### 第七步：再次查看数据库检索日志

```powershell
docker exec rag-platform-mysql-1 mysql -uroot -proot -D interview_agent -e "SELECT id, request_id, query, rerank_model, rerank_ms, result_status, created_at FROM kb_retrieve_log ORDER BY id DESC LIMIT 5;"
```

B 组你重点看：

- `rerank_model` 是否出现 `cross-encoder-v1`
- `rerank_ms` 是否大于 0

如果这里已经出现 `cross-encoder-v1`，说明这次请求已经实际走到了 `cross-encoder`。

---

## 如何判断 Cross-Encoder 更好

至少同时满足下面 2 组证据，才算“不是感觉更好，而是真正更好”。

### 证据 1：链路证据

以下现象至少满足 2 条：

- `cross-encoder` 容器状态为 `healthy`
- `kb_retrieve_log.rerank_model = cross-encoder-v1`
- `kb_retrieve_log.rerank_ms > 0`
- `rag-server` 日志里没有出现 `rerank_failed=true`

### 证据 2：结果证据

以下现象至少满足 1 条：

- B 组的 Top1 比 A 组更接近真正答案
- B 组前 3 条中的干扰项更少
- B 组把“真正定义 RAG 的文档”从较后位置提升到了更前位置

---

## 建议对比表

你可以手工整理成下面这个表：

| 维度 | A 组：关闭高级重排 | B 组：开启 Cross-Encoder |
| --- | --- | --- |
| 查询 | 什么是 RAG？ | 什么是 RAG？ |
| Top1 是否正确 |  |  |
| Top3 干扰项数量 |  |  |
| request_id |  |  |
| rerank_model |  |  |
| rerank_ms |  |  |
| 主观结论 |  |  |

---

## 常见问题

### 1. 为什么不直接用 `http://localhost:8899/api/v1/retrieve`？

因为当前项目默认没有把 `8899` 暴露到宿主机，而且实际路由是 `/v1/retrieve`。

### 2. 为什么返回 401？

因为 `/v1/retrieve` 需要认证。本文档里通过默认管理员账号登录，拿 JWT 后再调用。

### 3. 为什么返回空结果？

通常是以下原因之一：

- `kb_ids` 不是有效知识库 ID
- 该知识库没有激活
- 该知识库还没有成功完成文档入库/向量化
- 查询词和测试文档毫不相关

### 4. 为什么开启后看不出差异？

常见原因：

- 测试语料太简单，Dense 检索本来就能把正确结果排第一
- 候选文档之间区分度太小
- 干扰文档不够“像”
- 你的测试 query 太直接，baseline 本来就能答对

如果想更明显地观察差异，请优先增加“关键词相似但语义不同”的干扰文档。

---

## 额外建议

如果你后续想把这个验证过程自动化，可以把：

- A 组响应保存为 `baseline.json`
- B 组响应保存为 `cross-encoder.json`
- 数据库最新两条 `kb_retrieve_log` 导出保存

这样以后每次调 `cross-encoder`、调配置、升级模型后，都能快速做回归对比。
