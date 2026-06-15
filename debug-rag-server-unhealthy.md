# [OPEN] rag-server unhealthy

## Symptoms

- `docker-compose up -d --build` 后，`rag-platform-rag-server-1` 启动失败
- Compose 输出: `dependency failed to start: container rag-platform-rag-server-1 is unhealthy`

## Scope

- Project root: `d:\golang陪跑\RAG管理项目github版本\rag-retrievalOps`
- Service: `rag-server`

## Hypotheses

- H1: `rag-server` 进程本身启动失败，导致容器健康检查一直失败
- H2: `rag-server` 进程已启动，但健康检查命令或探针路径配置错误
- H3: `rag-server` 启动依赖的配置或环境变量异常，导致服务未能监听预期端口
- H4: `rag-server` 依赖的下游服务虽然容器 healthy，但应用侧连接初始化失败
- H5: 本次 `--build` 后镜像内容与挂载/运行时配置不匹配，导致启动后立刻进入异常状态

## Evidence Plan

- 查看 `docker-compose.yml` 中 `rag-server` 的 healthcheck、depends_on、环境变量和挂载配置
- 查看 `rag-server` 容器日志、health log、inspect 状态
- 如有必要，再做最小化插桩收集启动阶段运行时证据

## Evidence Collected

- `docker-compose ps rag-server`: `Restarting (1)`
- `docker inspect rag-platform-rag-server-1`:
  - `State.Status = restarting`
  - `ExitCode = 1`
  - `RestartCount = 11`
  - `Health.Log = []`
- `docker-compose logs --tail=200 rag-server` 显示:
  - MySQL 初始化成功
  - Redis 初始化成功
  - Milvus 连接成功
  - 在初始化 Embedding / Milvus Manager 时失败:
    - `Failed to init Milvus Manager: failed to resolve knowledge collection: failed to probe embedding dimension: failed to embed texts: error, status code: 401 ... body: "Invalid token"`

## Hypothesis Status

- H1: confirmed
- H2: rejected
- H3: confirmed
- H4: rejected for MySQL/Redis/Milvus connectivity, but confirmed for external embedding dependency
- H5: not supported by current evidence

## Current Conclusion

- `rag-server` 启动失败的直接原因不是 Docker 或 healthcheck。
- 根因是 Embedding 配置对应的外部接口返回 `401 Unauthorized / Invalid token`，导致 `cmd/rag-server/main.go` 在 Milvus Manager 初始化阶段 `log.Fatalf(...)` 退出进程。

## Evidence Update 2

- 用户修正 `.env` / `config.yaml` 后，容器内实际环境变量为:
  - `EMBEDDING_PROVIDER=openai`
  - `EMBEDDING_MODEL=text-embedding-v4`
  - `EMBEDDING_BASE_URL=https://dashscope.aliyuncs.com/compatible-mode/v1/embeddings`
- 最新日志显示不再是 `401`，而是:
  - `400 Bad Request`
  - `No static resource api-openai/v1/embeddings/embeddings.`
- 这表明鉴权已经通过到下一阶段，请求 URL 发生了错误拼接。
- 项目内测试 [embedding_test.go] 使用的 DashScope OpenAI 兼容 `BaseURL` 示例是:
  - `https://dashscope.aliyuncs.com/compatible-mode/v1`
  - 不包含尾部 `/embeddings`

## Revised Conclusion

- 当前根因已从“API Key 无效”变为“`EMBEDDING_BASE_URL` 配成了 embeddings 接口全路径”。
- 由于 `openai` 兼容客户端会在 `BaseURL` 基础上再拼接 embeddings 路径，当前配置导致实际请求落到错误地址，形成 `/embeddings/embeddings`。

## Evidence Update 3

- 最新请求 `request_id=84310b0b-28ad-4378-9bdf-a89963a530a0` 的数据库记录显示：
  - `strategy = phase2`
  - `release_stage = full`
  - `release_reason = legacy_flags`
  - `routes = dense+sparse`
  - `retriever_version = phase2-hybrid-v1`
  - `rerank_model = jaccard-v1`
  - `rerank_ms = 0`
- 同一条 `kb_retrieve_log.debug_trace` 中包含：
  - `degradation.enabled = true`
  - `degradation.reason = "timeout"`
  - `degradation.fallback_strategy = "use_pre_rerank_order"`
  - 文档元数据中的 `rerank_version = "jaccard-v1"`
- 这表明：
  - 请求已经进入在线 phase2 / hybrid 检索链路
  - 但 rerank 阶段运行时超时，随后触发降级
  - 最终落回 Jaccard，因此数据库中 `rerank_model` 记录为 `jaccard-v1`

## Final Conclusion For Rerank Issue

- 当前“最新检索结果仍显示 `jaccard-v1`”的直接原因不是配置没有生效。
- 真正原因是：在线请求已经进入 phase2，但 `cross-encoder` 调用发生超时，`CrossEncoderReranker` 触发 fallback，最终把结果以 `jaccard-v1` 记录到检索日志中。
