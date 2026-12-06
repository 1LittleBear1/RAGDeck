# RAGDeck

纯 Go 企业级多租户 RAG 知识引擎与 2026 MCP 底座。商家可以把售后规则、产品规格与接入手册放入自己的知识库，在管理台或 MCP 客户端检索原文、查看引用并追问。

## 核心能力

| 能力 | 解决的问题 |
|---|---|
| 文档治理与增量 Diff | Markdown 章节、表格和代码块保留结构；版本切换时按内容差异复用未变切片。 |
| 多租户授权 | 请求先解析身份与可访问知识库，再把范围及元数据过滤条件下推至检索引擎。 |
| 混合检索 | Milvus 2.6 原生 Full-Text BM25 与 Dense 处理型号和语义，PageIndex 按目录定位；受控 Agentic Loop 用有限轮次补证。 |
| 模型与缓存 | Model Gateway 处理超时、熔断与降级；C0 精确缓存按请求范围隔离，稳定提示前缀便于供应商 Prefix Cache 复用。 |
| MCP | Stateless Streamable HTTP 暴露五个工具和可寻址 Resources，写入有独立权限与任务回执。 |
| 问答与分享 | 管理台持久化会话，面向访客提供只读分享链接，并保留引用与撤销入口。 |

## 全景架构

```mermaid
flowchart LR
    UI[Next.js 管理台] --> API[Go RAG 服务]
    Client[MCP 客户端] --> MCP[无状态 MCP 服务] --> API
    API --> Auth[租户与知识库授权]
    Auth --> Query[Dense + BM25 / PageIndex / Agentic]
    Query --> V[(Milvus 2.6)]
    API --> Queue[(Redis 队列与缓存)]
    Queue --> Ingest[解析、切分与版本入库]
    Ingest --> V
    Ingest -. 富格式可选 .-> Parser[Docling]
    Ingest --> Gateway[模型网关]
    Query --> Gateway
    API --> DB[(MySQL 元数据、会话与任务)]
    Attu[Attu] --> V
```

## 5 分钟 Lite QuickStart

在仓库根目录操作。需要 Docker Compose v2.24+、PowerShell 7 或 Bash（配合 OpenSSL、curl 和 jq）。五分钟是热环境试跑目标，首次下载镜像、构建 Next.js、供应商响应与机器规格都会影响总时间。

**Windows PowerShell**

```powershell
pwsh -File scripts/lite-init.ps1
notepad .env.lite
docker compose --env-file .env.lite -f docker-compose.lite.yml up -d --build
pwsh -File scripts/lite-smoke.ps1
```

**macOS / Linux**

```bash
bash scripts/lite-init.sh
${EDITOR:-vi} .env.lite
docker compose --env-file .env.lite -f docker-compose.lite.yml up -d --build
bash scripts/lite-smoke.sh
```

填写开头两组模型参数，Embedding 输出需与默认索引的 1024 维匹配。管理员账号与本地生成的口令见 `.env.lite`。打开[管理台](http://localhost:3003)上传 MD/TXT。端口按 `LITE_*_PORT` 覆盖，端口变化后重新构建前端，以更新浏览器显示的公共地址。

没有模型 Key 时仍可执行同一启动命令，使用 `-SkipIngest` / `--skip-ingest` 验健康、登录和 MCP 工具发现；补齐 Key 后重新执行 `up -d`。初始化默认保留现有文件。强制重建会轮换数据库密码和加密密钥，已有数据卷请使用备份与正式轮换流程。所有宿主端口默认仅绑定回环地址。停止时用同一组 Compose 参数执行 `down`，保留卷。Milvus 的元数据、向量与全文索引卷需一起备份。

## Lite 与完整开发环境

| Lite 默认服务 | 宿主端口 → 容器端口 | 用途 |
|---|---|---|
| mysql | 3308 → 3306 | 文档与租户元数据 |
| redis | 6380 → 6379 | 队列和缓存 |
| milvus | 19531 → 19530，9092 → 9091 | 向量、BM25 和健康探针 |
| attu | 8001 → 3000 | 查看集合与索引 |
| rag-server | 8899 → 8899 | 入库、检索、问答 |
| rag-mcp-server | 8898 → 8898 | MCP 协议入口 |
| rag-admin | 3003 → 3001 | 商家控制台 |

| 项目 | Lite | 完整开发编排 |
|---|---|---|
| 服务和卷 | 默认七项，独立项目 `ragdeck-lite`，单独持久化 Milvus 数据和全文索引 | [完整 Compose](docker-compose.yml) 另含 pi-agent、RedisInsight |
| 文档解析 | MD/TXT 在本地处理；PDF/DOCX/HTML 可启用 parser | 亦可配套外部解析服务 |
| 建议规格 | 从 4 核 8 GB、20 GB 以上空闲磁盘试跑 | 加 Docling 建议从 8 核 16 GB 起，实际以峰值为准 |

需要富格式时，将 `.env.lite` 中 `DOCUMENT_PARSER_PROVIDER` 改为 `http`，`DOCUMENT_PARSER_ENDPOINT` 改为 `http://parser-provider:9000/parse`，再执行：

```bash
docker compose --env-file .env.lite -f docker-compose.lite.yml --profile parser up -d --build
```

## MCP 接入

在管理台创建绑定目标知识库的 API Key；检索授予 `retrieve`，仅在确需写入时追加 `ingest`。替换下列占位符，保存在本机客户端配置。脚本生成的 `RAG_ACCESS_TOKEN` 不能代替服务端签发的租户 API Key。

**Cursor** 的 MCP 配置可连接本地 Streamable HTTP：

```json
{"mcpServers":{"ragdeck":{"url":"http://127.0.0.1:8898/mcp","headers":{"Authorization":"Bearer <租户API Key>"}}}}
```

**Cherry Studio** 在 MCP 服务器设置中导入配置，传输类型选择 Streamable HTTP：

```json
{"name":"RAGDeck","type":"streamableHttp","baseUrl":"http://127.0.0.1:8898/mcp","headers":{"Authorization":"Bearer <租户API Key>"}}
```

**Claude Desktop** 使用[本地 stdio 配置](https://modelcontextprotocol.io/docs/develop/connect-local-servers)。在 `backend` 目录执行 `go build -o rag-mcp-local.exe ./cmd/rag-mcp-server`，替换下面的绝对路径；macOS/Linux 可使用无扩展名的可执行文件。

```json
{"mcpServers":{"ragdeck":{"command":"C:\\RAGDeck\\backend\\rag-mcp-local.exe","args":["--transport","stdio"],"env":{"MCP_TRANSPORT":"stdio","RAG_BASE_URL":"http://127.0.0.1:8899","RAG_ACCESS_TOKEN":"<租户API Key>"}}}}
```

| 工具 | 用途 |
|---|---|
| `list_knowledge_bases` | 列出授权知识库 |
| `retrieve_knowledge` | 检索并返回引用 |
| `get_document_outline` | 浏览文档目录 |
| `read_chunk_context` | 读取切片前后文 |
| `ingest_note_or_url` | 异步写入笔记或 URL |

Resources 支持 `rag://knowledge-bases`、`rag://docs/{doc_id}/outline`、`rag://docs/{doc_id}/chunks/{chunk_index}` 和 `rag://tasks/{job_id}`。

## 公开文档五档消融

同一批原创手册和 50 道题，依次运行 L0 Dense、L1 原生 BM25 + RRF、L2 重排与标准策略、L3 目录树与窗口、L4 受控多跳。无模型可先在根目录执行 `pwsh -File scripts/run-s44-ablation.ps1 -DryRun` 或 `bash scripts/run-s44-ablation.sh --dry-run`。按[语料包说明](backend/scripts/evaluation/s44_public_corpus/README.md)准备三组独立测试租户后，去掉 dry-run 选项即可导入并生成 JSON 与 Markdown。

[公开消融报告](docs/06-RAGDeck实战演进手册/Stage4-底座收口/S4.4-公开文档5档消融报告.md) 附有 2026-12-03 两轮真实五档 JSON 与分桶明细。在满血模型配置下（硅基流动 `BAAI/bge-m3` + `BAAI/bge-reranker-v2-m3` 179/179 零回退 + DeepSeek `deepseek-flash` 生成 70 个就绪目录树节点），L0 → L2/L3 的 Recall@K 从 `0.9750` 升至 **`1.0000`**、nDCG 从 `0.9385` 升至 **`0.9632`**、域外拒答准确率由 `0.0000` 升至 **`1.0000`**；L4 对 L0 的 **9 项核心质量门禁全部通过**，仅慢路径 P95 延迟回归比与在线重排拒答阈值误拒率 2 项未过默认单跳门禁（未放宽门槛，详见报告归因与校准建议）。

## 演进专栏与代码导航

[实战演进手册](docs/06-RAGDeck实战演进手册/README.md)按文档治理、MCP 与评测、检索策略和底座收口组织。[文档中心](docs/README.md)提供技术选型、演进路线图与实战手册的完整索引。

| 目录 | 从这里开始 |
|---|---|
| [backend](backend/) | Go 命令入口、业务上下文、模型网关与 Milvus 适配 |
| [admin](admin/) | Next.js 管理台与交互测试 |
| [scripts](scripts/) | Lite 初始化、冒烟与公开评测入口 |
| [公开语料](backend/scripts/evaluation/s44_public_corpus/) | 可分发快照、标注题库、五档配置与语料 MIT 许可 |
