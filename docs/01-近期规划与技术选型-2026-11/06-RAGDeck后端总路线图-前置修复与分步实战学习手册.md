# RAGDeck 后端总路线图：前置修复、分步实战与理论学习手册

> 文档建立日期：2026-11-26（基于 HEAD `0630319` 实时源码核对）  
> 适用范围：RAGDeck 后端演进（路线 A 纯 Go 去框架化 + Milvus 2.6 单引擎 + 5 大前沿王牌组合）  
> 配套文档：
> - 总体选型定稿：[04-RAGDeck后端演进方向与前沿探索路线图.md](./04-RAGDeck后端演进方向与前沿探索路线图.md)
> - 前端契约清单：[05-RAGDeck前端重做与个性化视觉系统方案.md](./05-RAGDeck前端重做与个性化视觉系统方案.md)
> - 36 份 JD 选型参考：[01-2026-RAG岗位需求全景与RAGDeck技术选型参考.md](./01-2026-RAG岗位需求全景与RAGDeck技术选型参考.md)
> - 简历兜底清单：[04-天花板简历兜底与落地验证清单.md](../02-求职调研与标杆简历-2026-11/04-天花板简历兜底与落地验证清单.md)

---

## 一、总协作模式：你 × 架构导师（AI）× Codex 三角工作流

本路线图不追求“一次性把需求甩给 AI 生成几千行黑盒代码”，而是把 **工程交付、业务理解、理论补齐、面试沉淀** 绑在同一个节奏里：

```mermaid
flowchart LR
    A["1. 理论与业务开课<br/>架构导师讲透痛点/脏数据/选型"] --> B["2. 方案拍板与拆单<br/>确认接口/表结构，输出 Codex 任务书"]
    B --> C["3. Codex 编码执行<br/>纯 Go + DDD + 单测 + 跑回归"]
    C --> D["4. 验收与实机踩坑<br/>Code Review + 真实文档跑效果/Trace"]
    D --> E["5. 沉淀面试卡片<br/>记录问题/权衡/踩坑/反问拆招"]
    E -->|进入下一步| A
```

### 明确三方分工与红线
1. **你（技术负责人 & 学习者）**：每一步先听懂业务痛点与设计权衡 → 拍板表结构与接口 → 亲自拿真实技术文章/面经/PDF 看运行结果与 Bad Case → 消化并复述面试卡片。
2. **架构导师（我，指挥 Codex）**：负责讲透业务与原理、把每一步写成精准的 **Codex 执行指令单**、指挥或验收 Codex 产出、做 DDD 分层检查（`/layer-check`）与安全审查、产出面试追问卡片。
3. **Codex（后端编码执行手）**：严格按任务书执行，遵守 5 条硬红线：
   - **路线 A 纯 Go**：所有新增逻辑绝不新增 `cloudwego/eino` 依赖；
   - **DDD 分层**：Handler 不碰 DB，Service 不碰 HTTP，Domain 零外部框架依赖；
   - **安全与规范**：中文注释、所有 `error` 必查（禁用 `_`）、新增代码必配 `*_test.go`；
   - **Schema 审批**：修改或新增 `migrations/` 前必须先确认 SQL 方案；
   - **最小修改范围**：每次只改当前步骤指定的模块与文件，绝不顺手乱改无关代码。

---

## 二、全景进度总览表（6 大阶段 · 22 个原子步骤）

> 建议每完成 1 步，直接把对应行的 `[ ]` 改为 `[x]` 并补上 commit 号与实测备注。

| 阶段 | 步骤 | 模块名称 | 侧重点（代码 vs 理论） | 预计粒度 | 状态 |
|---|---|---|---|---|---|
| **Stage 0<br/>前置修复** | **S0.1** | 基线测试回归与 `rag-mcp-server` 超时修复 | 工程排障 + Go 测试规范 | 小 | `[x]` |
| | **S0.2** | 检索越权与 API Key 权限漏洞封堵（`SEC-01/02`） | 安全架构 + 多租户权限模型 | 中 | `[x]` |
| | **S0.3** | 配置 fail-closed 与关键静默 `error` 清理（`SEC-03/REL-02`） | 生产安全基线 + Go 错误治理 | 小 | `[x]` |
| | **S0.4** | 语义缓存止血降级与文档变更失效接入（`CACHE-01/02`） | 缓存一致性理论 + 止血设计 | 中 | `[x]` |
| **Stage 1<br/>文档治理** | **S1.1** | 多格式文档解析与切分业务体检（MD/代码/表格/PDF/OCR） | **核心业务课** + 切分优化 | 中 | `[ ]` |
| | **S1.2** | 文档版本快照 + Chunk 内容哈希 Diff 增量更新 | 分布式队列 + 增量防脏读 | 中 | `[ ]` |
| | **S1.3** | 文档层级目录树（TOC Outline）落库 & 原文窗口扩读 API | 上下文完整性理论 + API 实现 | 中 | `[ ]` |
| | **S1.4** | 网页 URL 安全抓取入库（防 SSRF + 正文提取） | 服务端安全攻防 + 异步入库 | 小 | `[ ]` |
| **Stage 2<br/>MCP与评测** | **S2.1** | 贯通 `strategy_profile`（3 套 Domain Profile）& `metadata_filter` 下推 | 行业策略解耦 + Pre-Filter 原理 | 中 | `[ ]` |
| | **S2.2** | `rag-mcp-server` 升级为渐进式披露 5 正交工具 | MCP 协议设计 + 工具边界 | 中 | `[ ]` |
| | **S2.3** | 对齐 2026 MCP 规范（Stateless HTTP + Resources + Async Tasks） | 前沿协议落地 + 外部客户端联调 | 中 | `[ ]` |
| | **S2.4** | 第一轮真实分桶消融评测（150 题）+ `k6`/`pprof` 并发压测 | **面试核心背书** + 性能剖析 | 中高 | `[ ]` |
| **Stage 3<br/>前沿检索** | **S3.1** | PageIndex 章节摘要树推理 + 向量混合双引擎 | **2026 前沿范式** + 双路融合 | 中 | `[ ]` |
| | **S3.2** | 纯 Go 双速受控 Agentic Retrieval Loop + Context 级联取消 | Agentic 边界 + Go 并发治理 | 中高 | `[ ]` |
| | **S3.3** | SSE 细粒度步骤流 + Prefix Cache 友好装配 + Trajectory 落盘 | 流式协议 + KV Cache 降本原理 | 中 | `[ ]` |
| | **S3.4** | 前端日常产品闭环（会话持久化 + 知识库只读分享链接） | 产品化安全限流 + 完整联调 | 中 | `[ ]` |
| **Stage 4<br/>底座收口** | **S4.1** | 多模型代理网关（路由 / 超时熔断 / 主备 Fallback / Token 计量） | AI Infra 网关 + 高可用设计 | 中 | `[ ]` |
| | **S4.2** | Milvus 2.4 → 2.6 升级与原生 Full-Text BM25（直连官方 SDK） | BM25/分词理论 + 单/双引擎权衡 | 中高 | `[ ]` |
| | **S4.3** | 语义缓存 V2 正式收口回 `CacheDecorator` & `kb/handler.go` 瘦身 | 语义等价防误命中 + DDD 收口 | 中高 | `[ ]` |
| | **S4.4** | 开源 Lite 一键部署（`docker-compose.lite.yml`）与公开文档评测报告 | 开源交付体验 + 降级架构 | 小中 | `[ ]` |
| **Stage 5<br/>按需冲刺** | **S5.1** | （可选）MySQL 轻量 1-hop 实体关系扩展小实验（`150ms` 降级） | GraphRAG 原理与一手踩坑体感 | 中 | `[ ]` |
| | **S5.2** | （可选）隔离式跨会话 User Memory & 面试全链路模拟总装 | 上下文记忆隔离 + 简历终版对齐 | 中 | `[ ]` |

---

## 三、分阶段详细拆解（代码任务 + 理论学习 + 验收标准 + 面试抓手）

---

### Stage 0：前置体检与历史高危问题修复（Codex 第一批任务）

> **为什么必须先做 Stage 0？**  
> 经 2026-11-26 对当前源码（HEAD `0630319`）实时复核，以下 4 类存量问题**依然真实存在**：① `kb/handler.go:960` 的 `Retrieve` 直接查全局 active KB，缺少统一租户/Actor 权限校验；② `config.yaml` 默认开启 `dev_admin_bypass_enabled: true`、`bootstrap_enabled: true`、`Admin@123456` 与 `enable_semantic_cache: true`；③ `scheduleSemanticCacheInvalidation` 没有任何生产调用点，旧缓存不会失效；④ `kb/handler.go` 膨胀到 4176 行。  
> **不先把这 4 个雷排掉，后面测切分和检索时会天天撞到“改了文档却命中陈旧缓存”或“权限口子透风”的诡异现象。**

#### S0.1 基线测试回归与集成测试超时修复
- **交给 Codex 的代码任务**：
  1. 跑通 `backend` 全量 `go test -short ./...`，记录当前基线通过情况；
  2. 排查并修复 `cmd/rag-mcp-server` 完整测试中的连接/超时不稳定问题（原审计 `REL-01`），让短测试与关键集成测试可稳定重复通过；
  3. 补充一条本地一键回归脚本（仅检查核心包 + 分层检查），作为后续每步 Codex 改完代码后的必跑 Gate。
- **你要学习的业务与理论知识**：
  - Go 测试分层（`testing.Short()` 区分单元测试与依赖外部中间件的集成测试）；
  - 为什么 AI/RAG 项目比传统 CRUD 更需要确定性回归基线（没有自动化基线，调一次检索参数就可能把旧场景调崩）。
- **验收标准**：`go test -short ./...` 全绿；`go test ./cmd/rag-mcp-server/...` 连续跑 3 次稳定通过。
- **面试抓手**：能讲清“如何保障 RAG 中台高频改策略时的发布稳定性（单元测试 + 契约测试 + 固定快照评测 Gate）”。

#### S0.2 检索越权与 API Key 权限漏洞封堵（`SEC-01` + `SEC-02`）
- **交给 Codex 的代码任务**：
  1. 在 `Retrieval` Application 层引入强类型前置授权端口，生成 `AuthorizedRetrieveScope`；
  2. 执行三重交集校验：`Identity Capability（API Key 是否含 retrieve 权限 / JWT 角色） ∩ Tenant-KB Permission ∩ Request KBIDs`；
  3. 让 `/v1/retrieve`、`/api/kb/retrieve`、`/api/admin/kb/retrieve`、`/api/v1/answer/stream` 和 MCP 全部强制经过同一授权端口，消除 legacy `Retrieve` 只查全局 active KB 的越权口子；
  4. 补充 4 类安全单测：跨租户越权、同租户未授权 KB、API Key 缺少 `retrieve` 权限、无身份请求。
- **你要学习的业务与理论知识**：
  - **多租户零信任授权（on-behalf-of）**：为什么绝不能信任客户端/LLM 传来的 `tenant_id` / `user_id`，必须由网关认证中间件注入 `context.Context`；
  - **Pre-Filter vs Post-Filter**：为什么“先搜 TopK 再在应用层过滤无权限文档”会导致召回被无权限结果占满而漏召或泄密。
- **验收标准**：4 类安全越权用例 100% 拦截返回 `401/403`，代码走查确认无旁路直接调底层检索器。
- **面试抓手**：直接对应大厂高频题——“多租户 RAG / Agent 如何防跨租户串数据与 Prompt 诱导越权？”

#### S0.3 配置安全 fail-closed 与关键静默 `error` 清理（`SEC-03` + `REL-02`）
- **交给 Codex 的代码任务**：
  1. 将 `backend/config.yaml` 收口为 **fail-closed 默认值**：关闭默认 `dev_admin_bypass_enabled` 与写死弱密码，仅允许在明确本地 `dev` 环境变量且 loopback 下通过 `.env` 显式开启；启动日志只打印“已配置/未配置”，严禁打印密钥明文；
  2. 扫描检索主链路、缓存与评测 Gate 中用 `_` 静默忽略 `error` 的高风险位置（特别是评测 Gate 查询日志/成本失败却返回 `Passed` 的问题），改为显式错误返回或显式降级标记。
- **你要学习的业务与理论知识**：
  - 什么是 **fail-closed（安全失败）** vs **fail-open（可用优先降级）**？在 RAG 里：鉴权必须 fail-closed（拿不准就拒绝），而 Rerank/缓存/图扩展必须 fail-open（挂了就自动降级保核心检索可用）。
- **验收标准**：无 `.env` 时不会以弱口令启动 bypass；关键路径 error 静态检查零新增违规。
- **面试抓手**：能清晰区分系统里哪些组件 fail-closed、哪些组件 fail-open，展现极强生产安全意识。

#### S0.4 语义缓存止血降级与失效闭环（`CACHE-01` + `CACHE-02` 前置止血）
- **交给 Codex 的代码任务**：
  1. 在 `config.yaml` 中将高风险的 `enable_semantic_cache` 默认关闭（避免未改造前的近邻误命中与陈旧缓存干扰后续 Stage 1~3 的检索实验）；
  2. 把已存在但从未被调用的 `scheduleSemanticCacheInvalidation` 真正接入文档入库成功、文档删除、KB 删除/禁用与 Collection 切换事件中；
  3. 为现有缓存 Key 补齐 `kb_content_version` / `strategy_profile` / `metadata_filter` 指纹占位，防止跨条件串缓存。
- **你要学习的业务与理论知识**：
  - 语义缓存的 3 大生产死穴：① 文档更新后陈旧命中（Stale Hit）；② 跨租户/权限变化越权命中；③ “2025 年退货政策”命中“2026 年退货政策”的**高相似度低等价性误命中（False Hit）**。
- **验收标准**：文档删除或重传后旧缓存立即可证失效；默认检索实验不再被旧语义缓存干扰。
- **面试抓手**：能用真实踩坑口径讲清“为什么语义缓存不能简单用余弦相似度 > 0.92 就直接返回”。

---

### Stage 1：文档治理、切分体检与知识结构化（RAG 上游核心业务深水区）

> **阶段定位**：RAG 业界名言 **“Garbage In, Garbage Out”**——80% 的召回烂，根因不在向量库而在文档解析和切分！本阶段重点结合你手头的技术文章、面经和公开 PDF，彻底吃透文档治理业务。

#### S1.1 多格式文档解析与切分业务体检（MD / 代码 / 表格 / PDF / OCR）
- **你要学习的业务与理论知识（先学透再调优）**：
  - 5 类真实文档的“切分灾难图谱”：
    1. **Markdown / 技术文章**：代码块被拦腰斩断（缺少语言声明和上下文）、二级标题和正文分离；
    2. **Markdown / PDF 表格**：表头在第 1 个 Chunk，数据行在第 2 个 Chunk，脱离表头后数字完全失去含义；
    3. **双栏/多栏 PDF**：普通文本抽取按行跨栏拼接导致语义彻底错乱（为什么需要版面分析 Docling/MinerU）；
    4. **页眉/页脚/水印/目录页噪声**：高频重复文字污染 BM25 词频和向量空间；
    5. **扫描件 OCR**：错别字（如把 `Redis` 识成 `Red1s`、`OOM` 识成 `00M`）直接击穿关键词召回。
  - 切分策略权衡：固定字数切分 vs 递归字符切分 vs 标题/结构感知切分 vs 语义切分 vs 父子切分（各有什么适用边界与 Chunk Size / Overlap 经验值）。
- **交给 Codex 的代码任务**：
  1. 走查现有 `internal/milvus/chunking/`（`markdown_strategy.go`、`table_strategy.go`、`structure_strategy.go`、`ocr_strategy.go`）与 `documentparser/`；
  2. 补齐代码块完整保护、表格带表头续切（Table Header Repeat）、页眉页脚去噪规则，并确保每个 Chunk 元数据完整保留 `page_number`、`section_path`、`chunk_index`、`content_type`（text/code/table）；
  3. 写一个轻量 CLI 或测试工具，把你本地的 5~10 份典型文档（技术长文、带代码面经、带表格复杂 PDF）切完后可视化输出检查。
- **验收标准**：实测你手头的典型技术文章与 PDF，代码块与表格不再被破坏，每个 Chunk 带准确章节路径与页码。
- **面试抓手**：面试官问“你们文档切分是怎么做的？遇到过什么难搞的文档？”，你能直接按 5 类文档举例并给出真实处理前后对比。

#### S1.2 文档版本快照与 Chunk 内容哈希 Diff 增量更新
- **你要学习的业务与理论知识**：
  - **为什么更新文档不能简单 `DELETE all → INSERT all`？** ① 大文档只改 2 段却重算 500 个 Chunk 的 Embedding 浪费钱和算力；② 删除到重插之间的时间窗口会出现“检索真空”或半截脏读；
  - **版本快照 + 哈希 Diff 原理**：给文档建 `snapshot_version`，每个 Chunk 算规范化 `content_hash`；新版本解析完后与旧版本做集合 Diff（仅新增/修改的 Chunk 调 Embedding 写 Milvus，复用未变更 Chunk，最后原子切换 active version 并异步清理过期 Chunk）；
  - **顺带吃透 Redis Stream 异步入库机制**：消费组、`XACK`、`XPENDING`/`XCLAIM` 宕机抢占恢复、幂等去重键与死信补偿。
- **交给 Codex 的代码任务**：
  1. 先出表字段评审方案（确认 `snapshot_version`、`content_hash` 存储位置，审批后再改 `migrations/`）；
  2. 在 `Document` 上下文与 `ragqueue` 消费者中实现 Chunk 哈希 Diff 增量更新与幂等写入；
  3. 补齐单元测试：文档未变更 0 Embedding 调用、局部修改仅重算变更块、重复投递消息幂等不重复写向量。
- **验收标准**：同一份 Markdown 改 1 段重新上传，日志与单测证明只重算变更 Chunk，旧版本在切换前仍可正常检索无真空。
- **面试抓手**：直接兜底简历硬核点——“文档版本快照与 Chunk 级内容哈希 Diff 增量更新 + Redis Stream 可靠消费”。

#### S1.3 文档层级目录树（TOC Outline）落库 & 原文窗口扩读 API
- **你要学习的业务与理论知识**：
  - 对比 3 种解决“碎片化上下文”的范式：
    1. **大 Chunk 切分**：上下文全了，但向量被稀释、召回不准；
    2. **静态 Parent-Child 全量回填**：召回准了，但每次 Top5 全回填大父块，Token 暴涨且塞入大量无关段落；
    3. **渐进式按需扩读（Outline + Chunk Window）**：先返回精简高信噪比片段，仅在需要看全貌或例外条款时调目录树、读上下段——**精准且最省 Token**！
- **交给 Codex 的代码任务**：
  1. 入库切分时同步抽取文档层级目录树（`heading`、`level`、`page_start/end`、`chunk_start/end`）落库（先审 Schema）；
  2. 在 `KB / Document` Application 层实现并暴露两个标准接口（对齐前端《设计-01》契约 #5，且供 MCP 复用）：
     - `GET /api/admin/kb/docs/:doc_id/outline`
     - `GET /api/admin/kb/docs/:doc_id/chunks/window?chunk_index=N&before=1&after=1`
  3. 所有接口复用统一租户/KB 权限校验。
- **验收标准**：上传一篇多章节文档后，能准确拉出目录 JSON 树并按任意 `chunk_index` 扩读前后相邻块。
- **面试抓手**：清晰讲出“小块召回 + 目录骨架 + 按需扩读”如何同时解决召回精度与 Token 成本的矛盾。

#### S1.4 网页 URL 安全抓取入库（防 SSRF + 正文提取）
- **你要学习的业务与理论知识**：
  - **服务端抓取用户 URL 的 4 大生产风险**：① **SSRF 攻击**（用户传 `http://127.0.0.1:8899`、`http://169.254.169.254` 云元数据或内网 Milvus/Redis 地址探测内网）；② 超大响应体撑爆内存；③ 无限重定向与慢速连接耗尽 Goroutine；④ HTML 导航栏/广告噪声污染知识库。
- **交给 Codex 的代码任务**：
  1. 用纯 Go 实现安全 URL 抓取器（DNS 解析后校验禁止环回/私网/链路本地 IP + 限制重定向次数 + 限制响应体大小与超时 + 正文提取转干净 Markdown）；
  2. 新增 `POST /api/admin/kb/:kb_id/docs/import-url`（对齐前端《设计-01》契约 #4），复用现有异步入库队列；
  3. 配套单测覆盖 SSRF 拦截（`127.0.0.1`、`10.x`、`192.168.x`、`file://`）、超时与正文清洗。
- **验收标准**：贴一篇公开技术博客 URL 可自动抓取清洗并入库问答；传入内网 IP 被严格拒绝。
- **面试抓手**：展示 Go 后端工程安全基本功（SSRF 防护细节：为什么不能只靠正则校验 URL 字符串，必须在 Dialer 解析后的真实 IP 层拦截防 DNS Rebinding）。

---

### Stage 2：契约贯通、Domain Profile、2026 MCP 5 工具与首轮实测背书

> **阶段定位**：这一阶段走完，你就**同时拥有两张王牌**：① 可以直接把 RAGDeck 通过 MCP 挂进 Cursor / Cherry Studio / 你的 Agent 里日常查技术资料；② 手里握着第一份 **100% 真实、可复现的分桶消融评测表 + `k6`/`pprof` 并发压测报告**（直接达到面试“第 1 档稳过线”）。

#### S2.1 贯通 `strategy_profile`（3 套 Domain Profile）& `metadata_filter` 安全下推（`API-01` 闭环）
- **你要学习的业务与理论知识**：
  - 为什么不同行业/场景（如售后严谨条款 vs 技术排障 vs 深度学习研读）不能共用一套死参数？掌握 **“通用底座 + 可插拔 Domain Profile”** 抽象思想；
  - 标量过滤表达式下推 Milvus 的原理与安全防注入（白名单字段 + 类型校验 + 转义构造，绝不直接拼接用户字符串到 Milvus `expr`）。
- **交给 Codex 的代码任务**：
  1. 在 `Retrieval` / `Governance` 层定义 3 套预设 `Domain Profile`：`standard`（均衡）、`strict_policy`（高 Sparse 权重 + 严格证据门禁拒答）、`deep_study`（宽候选 + 允许目录与多步检索）；
  2. 将 `/v1/retrieve`、`/api/v1/answer/stream`、MCP 的 `strategy_profile` 与 `metadata_filter` 真正贯通到 `retrieve_executor.go` 和底层 Milvus 过滤下推；
  3. 补齐契约测试与非法过滤表达式拦截测试。
- **验收标准**：同一问题切换 `strict_policy` vs `standard` 可从 Trace 中明确看到权重、阈值与行为变化；按 `metadata_filter`（如文档类型/时间/标签）过滤精准生效。
- **面试抓手**：讲清跨行业 RAG 差异如何通过配置化策略包解耦，而非为每个客户拷贝改代码。

#### S2.2 `rag-mcp-server` 升级为渐进式披露 5 正交工具
- **你要学习的业务与理论知识**：
  - 为什么给 Agent 只暴露一个 `search` 工具不够？吃透 **渐进式披露（Progressive Disclosure）**——像资深工程师查资料一样：`先看有哪些库 → 精准检索定位线索 → 看文档目录掌握全貌 → 只扩读关键上下文 → 按需沉淀笔记`；
  - 工具设计的正交原则、清晰的 Tool Description/JSON Schema 对大模型 Tool Calling 准确率的影响、读写工具权限隔离。
- **交给 Codex 的代码任务**：
  1. 扩展 `backend/internal/mcp/tools/definition.go` 及 handler，落地 5 个正交工具：
     - `list_knowledge_bases`
     - `retrieve_knowledge`（支持 `strategy_profile` + `metadata_filter` + 返回引用句柄）
     - `get_document_outline`
     - `read_chunk_context`
     - `ingest_note_or_url`（强制校验 API Key 具备 `write` 权限）
  2. 补齐各工具的参数校验、越权拒绝、脱敏日志与集成单测。
- **验收标准**：在 Cursor 或 Cherry Studio 中粘贴配置，现场跑通“列库 → 检索 → 翻目录 → 扩读上下文 → 带引用作答”。
- **面试抓手**：现场演示或口述 MCP 渐进式工具设计如何将外部 Agent 接入周期从周级压到分钟级，同时大幅降低无效上下文 Token。

#### S2.3 对齐 2026 MCP 生产规范（Stateless Streamable HTTP + Resources + Async Tasks）
- **你要学习的业务与理论知识**：
  - 2026 年 MCP 协议为什么从早期双通道有状态 SSE 转向 **Stateless Streamable HTTP**（无状态天然适配多副本负载均衡与网关限流）；
  - **MCP Tools vs MCP Resources** 的分工边界（Tool 是执行动作/计算，Resource 是可按 URI 寻址和缓存的只读上下文资产，如 `rag://kb/{kb_id}/doc/{doc_id}/outline`）；
  - **Async Tasks 扩展**：长耗时文档/URL 入库为什么不能阻塞 HTTP 工具调用，而要返回异步 Task 句柄供查询/取消。
- **交给 Codex 的代码任务**：
  1. 确认 `rag-mcp-server` 的 HTTP 传输走无状态 Streamable HTTP，并规范响应头与错误语义；
  2. 注册标准只读 `MCP Resources`（如知识库列表、文档目录 URI）；
  3. 让 `ingest_note_or_url` 对接 Redis Stream 入库任务，支持返回 `task_id` 与状态查询工具/扩展。
- **验收标准**：MCP 客户端可列出 Tools + Resources，调用写入工具毫秒级返回任务句柄且可追踪入库完成。
- **面试抓手**：紧扣 2026 最新协议演进，体现你不是停留在 2024 Demo，而是跟进生产级协议架构的工程师。

#### S2.4 第一轮真实分桶消融评测（150 题）+ `k6`/`pprof` 并发压测
- **你要学习的业务与理论知识**：
  - **评测方法论**：为什么不能靠“随便问 3 句看顺眼”？掌握固定快照、正样本标注标准、分桶设计（精确名词/代码/版本桶、语义改写桶、跨段细节桶、多文档对比桶、域外拒答桶）、以及 `Recall@K`、`MRR`、`nDCG@10`、`拒答准确率` 四个核心公式的物理意义；
  - **Go 性能剖析实战**：如何用 `k6` 压出 P50/P95/P99/QPS/错误率，如何用 `go tool pprof` 看 CPU / Heap / Goroutine 火焰图识别真瓶颈（序列化、锁竞争、连接池、串行等待）。
- **交给 Codex 的代码任务**：
  1. 编写评测集导入与多组策略自动消融脚本（基于现有 `cmd/retrieval-eval` 扩展），自动输出 Markdown 消融对比表；
  2. 编写 `k6`（或 Go `vegeta`）并发压测脚本与分段耗时统计输出；
  3. 结合压测中 `pprof` 暴露出的 1~2 个真实瓶颈（如并行召回 `errgroup` 调优、连接池参数、不必要内存分配）做真实修复并二次复测对比。
- **验收标准**：用你本地脱敏后的技术文章/面经 + 10~20 份公开 PDF（不进 git），产出你的**第一份真实消融对比表 + 压测优化前后报告**。
- **面试抓手**：这是整场面试最具杀伤力的底牌——任何量化数字你都能当场说出样本量、分桶结构、压测机器规格和 `pprof` 真实优化故事。

---

### Stage 3：纯 Go 前沿检索引擎（PageIndex 双引擎 + 受控 Agentic Loop + 上下文工程）

> **阶段定位**：拉开与普通“Hybrid + Rerank”候选人的身位差，同时把前端《设计-01》的所有日常自用体验全部接上真实后端。

#### S3.1 PageIndex 章节摘要树推理 + 向量混合双引擎
- **你要学习的业务与理论知识**：
  - **2026 最热范式之一（Vectorless Reasoning / PageIndex）**：为什么长篇政策手册、技术规范书里“条款在第 3 章，例外在附录 B”用向量相似度极难同时命中？理解“先生成章节摘要树 → 查询时像人翻目录一样推理锁定章节 → 再直读对应 Chunk”的原理；
  - **为什么是“向量 + 目录树双引擎”而不是抛弃向量**：短文本、FAQ、精确报错码依然是 Hybrid 向量+BM25 最快最准；长篇结构化文档和全局对比题才激活目录树推理。
- **交给 Codex 的代码任务**：
  1. 在文档入库流程（按 KB 或文档长度阈值开关）为 S1.3 的 TOC 节点补充轻量 1~2 句章节摘要；
  2. 用纯 Go 实现 `TreeNavigator` 检索通道：把精简目录树给轻量模型定位 1~3 个目标章节 → 取出对应 Chunk → 与 Milvus 混合召回结果通过 RRF 融合去重；
  3. 独立超时控制，树导航失败/超时静默降级为常规 Hybrid。
- **验收标准**：在长篇技术手册/政策 PDF 的“跨章节例外条款”测试题上，对比单向量召回，目录树双引擎召回完整度可观测提升。
- **面试抓手**：0 新增数据库却落地 2026 前沿 Vectorless + Vector 双引擎架构，极强技术前瞻性。

#### S3.2 纯 Go 双速受控 Agentic Retrieval Loop（路线 A 去 Eino）+ Context 级联取消
- **你要学习的业务与理论知识**：
  - **Agentic RAG 的工程核心不是“让模型随便跑”，而是“预算与护栏”**：
    - 为什么必须做双速路由（80% 简单题走确定性快路径保延迟，只有复杂对比/首轮证据不足才进 Loop）？
    - 如何清晰划定 **“RAG 内部检索自治”** vs **“上游业务 Agent”** 的边界？
  - **Go 并发级联取消实战**：HTTP 客户端点击“停止生成”或关闭页面后，`ctx.Done()` 如何穿透到并发检索 `errgroup`、上游 LLM HTTP 流与子查询，防止后台继续烧 Token 和泄漏 Goroutine。
- **交给 Codex 的代码任务**：
  1. 用纯 Go 在 `Retrieval / Answer` Application 层实现确定性状态机编排器（绝不引入 Eino）：
     - 轻路由（规则 + Profile 判定 `fast` vs `agentic`）；
     - `agentic` 模式：首轮检索 → 证据充分性评估 → 不足时执行子问题拆解 / 换词重写 / 目录导航 / 窗口扩读 → 聚合重排 → 证据门禁；
     - 硬护栏：`MaxHops <= 2`、`RetrievalTimeoutBudget`、`TokenBudget` 与全链路 `context.Context` 取消传播。
  2. 编写断连取消压测单测：500ms 主动 Cancel Context，验证下游 LLM 流与并发检索毫秒级终止且无 Goroutine 泄漏。
- **验收标准**：简单题不触发额外 LLM 规划调用；复杂对比题自动 2 步查齐双方证据；主动断连立即停止上游调用。
- **面试抓手**：一箭双雕——同时吃透“Agentic RAG 架构取舍”与“Go Context 并发取消工程难题”。

#### S3.3 SSE 细粒度步骤流 + Prefix Cache 友好装配 + Trajectory 轨迹落盘
- **你要学习的业务与理论知识**：
  - **SSE 生产协议细节**：事件类型（`step` / `tool_start` / `tool_result` / `citation` / `delta` / `done` / `error`）、递增序号、心跳保活、分段 Flush 与缓冲陷阱（Nginx/Next.js 代理缓冲导致不流式）；
  - **KV Prefix Cache 底层原理（大厂 2026 必考降本点）**：大模型推理前缀缓存如何按 Token 前缀精确命中？为什么把“当前时间戳 / 随机 RequestID / 动态检索结果”插在 System Prompt 开头会导致 Prefix Cache 命中率直接归零？
  - **Trajectory Replay（轨迹回放）**：为什么排查 Agentic RAG 必须落盘每一步的思考/工具输入输出/耗时/Token 构成。
- **交给 Codex 的代码任务**：
  1. 升级 `/api/v1/answer/stream` 输出细粒度 SSE 步骤事件（对齐前端《设计-01》契约 #3）；
  2. 实现独立的 `ContextAssembler`：严格固定 `System Prompt + 稳定规则/目录前缀` 在最前，将动态证据与当前问题后置，并记录响应里的 `cached_tokens` 统计；
  3. 落盘单次请求的精简 `Trajectory`（步骤列表、各步耗时、召回分值、Token 构成）供前端专业控制台回放。
- **验收标准**：前端对话页实时渲染可折叠思考步骤条；实测连续多轮问答下支持 Prompt Caching 的模型真实返回 `cached_tokens > 0` 并记录降本数据。
- **面试抓手**：能拿出真实 `cached_tokens` 对比实验，直接命中腾讯/字节/阿里 2026 高频 JD 考察项。

#### S3.4 前端日常产品闭环（会话持久化 + 知识库只读分享链接）
- **你要学习的业务与理论知识**：
  - 多轮会话历史存储设计（会话表 + 消息表 + 引用快照落库，为什么引用快照要存当时的片段而不是只存 `chunk_id`——防文档重切后历史引用失效）；
  - 公开免登分享链接（`/share/:token`）的安全攻防：不可预测高熵 Token、可选口令哈希、有效期、只读权限隔离、按 Token + IP 双维度每日限流防刷爆你的 LLM 余额。
- **交给 Codex 的代码任务**：
  1. 先提交会话表与分享表 Schema 评审，审批后新增 `migrations/`；
  2. 实现前端《设计-01》契约 #2 与 #6：
     - `GET/POST /api/v1/chat/sessions`、`GET/DELETE /api/v1/chat/sessions/:id`
     - `POST/GET/DELETE /api/admin/kb/:kb_id/shares`、`POST /api/public/shares/:token/answer`
  3. 补齐防越权访问他人会话、过期/撤销分享链接拦截、超额限流单测。
- **验收标准**：前端刷新页面对话不丢失；生成只读分享链接发给朋友或无痕窗口可直接免登提问并看到右侧高亮原文溯源。
- **面试抓手**：证明你具备从 0 到 1 交付真实可用 AI 产品并做好防刷限流与数据一致性的全栈后端素养。

---

### Stage 4：AI Infra 深化、Milvus 2.6 原生 BM25 与架构收口

> **阶段定位**：补齐 AI 基础设施硬实力，把历史技术债彻底清干净，达到开源社区“5 分钟拉起真能用”的交付水准。

#### S4.1 多模型代理网关（Model Gateway）
- **你要学习的业务与理论知识**：
  - 线上调用外部 LLM / Embedding / Rerank API 最常见的 4 种故障（429 限流、偶发 5xx、慢请求挂死、单供应商区域故障）；
  - 熔断器状态机（Closed → Open → Half-Open）、指数退避重试（什么错误码该重试，400/401 绝不重试）、主备模型降级与租户级 Token/费用核算。
- **交给 Codex 的代码任务**：
  1. 在现有 `model_center_service.go` 之上抽象纯 Go `ModelGateway`（统一承接 Chat / Embedding / Rerank）；
  2. 落地按供应商/模型的超时控制、滑动窗口失败熔断、自动切换备用模型（Fallback）及统一 Token 成本计量落盘；
  3. 编写 Mock 上游超时/429/500 故障注入单测，验证自动降级与熔断恢复。
- **验收标准**：人为把主模型配错或制造超时，系统在毫秒级超时后无缝切到备用模型完成回答，且监控记录降级原因与真实 Token 成本。
- **面试抓手**：直接对标火山引擎/Shopee/小红书高频 JD 要求的 AI Infra 网关工程经验。

#### S4.2 Milvus 2.4 → 2.6 升级与原生 Full-Text BM25（直连官方 SDK）
- **你要学习的业务与理论知识**：
  - **BM25 算法本质**（TF 词频饱和 + IDF 逆文档频率 + 文档长度归一化）以及为什么中文技术文档的分词器（Analyzer）会直接影响版本号、驼峰命名与中英混排召回；
  - **核心选型对比（面试必考）**：**Milvus 2.6 单引擎（Dense + 原生 BM25）** vs **Milvus + Elasticsearch 双引擎** 在双写一致性、内存开销、中文自定义词典热更新、千万级扩展性上的完整权衡。
- **交给 Codex 的代码任务**：
  1. 评估并升级 `docker-compose.yml` Milvus 至 2.6 稳定线及对应 `milvus-sdk-go` 版本；
  2. 绕开 `eino-ext` 包装，用官方 `milvus-sdk-go` 实现 `MilvusHybridRetriever`（Dense + 原生 Full-Text BM25 + Pre-Filter 权限/Metadata 下推），淘汰旧的 `content like` + 内存算 BM25；
  3. 保持 `SparseRetrieverPort` 端口干净与单路异常降级，跑一遍 S2.4 同一套评测集对比升级前后延迟与召回变化。
- **验收标准**：原生 BM25 混合召回在精确词/报错码/版本号分桶上延迟显著低于旧 `like` 方案，且召回持平或提升。
- **面试抓手**：既有真升级实测数据，又能结合你过往 ES 经验从容讲清何时切 ES，完全不用硬编。

#### S4.3 语义缓存 V2 正式收口回 `CacheDecorator` & `kb/handler.go` 瘦身
- **你要学习的业务与理论知识**：
  - **分级缓存思想**：C0 Exact Cache（零误命中）→ C1 ANN 语义近邻候选 → C2 等价性保护（拦截数字/版本号/时间词/否定词差异）→ C3 检索结果缓存；
  - **Redis 原子性**：为什么多条 Redis 命令写 entry + ZSET + 反向索引必须用 Lua 脚本保证原子性，避免孤儿 Key 和 TTL 漂移；
  - **DDD 瘦身原则**：为什么 4176 行的 Fat Handler 会拖垮可测性与可维护性。
- **交给 Codex 的代码任务**：
  1. 删除 handler 中双轨缓存代码，统一收口回 `internal/contexts/retrieval/application/cache_decorator.go`；
  2. 上线完整的 **C0 Exact Cache**（标准化 Query + 租户/ACL/版本/Profile/Filter 全指纹 + Redis Lua 原子写入）；可选提供带数字/时间/否定词守卫的语义候选开关与抽样回放检测；
  3. 分批把 `kb/handler.go` 中直连 DB/DAO 的业务编排迁入对应 Context 的 Application 层，使其大幅瘦身并验证 `/layer-check`。
- **验收标准**：`/layer-check` 扫描通过；缓存失效、TTL 对齐、越权隔离与误命中守卫单测全通过。
- **面试抓手**：能把语义缓存从“玩具 Demo”讲到“生产级防串数据、防脏读、防等价误命中 + Lua 原子性”的深度。

#### S4.4 开源 Lite 一键部署 & 公开文档消融报告
- **你要学习的业务与理论知识**：
  - 开源项目“5 分钟黄金体验法则”：硬件门槛、首次启动引导、可复现的公开 Benchmark 如何决定开发者愿不愿意 Star 和试用。
- **交给 Codex 的代码任务**：
  1. 新增 `docker-compose.lite.yml`（裁剪 Attu、RedisInsight、重监控与非必需侧车），确保无 Docling 时纯 Go 文本/Markdown 解析自动兜底；
  2. 基于完全公开可分发的开源技术文档（如 Go / Milvus / Hertz 官方文档）跑出一份可一键复现的 5 档消融评测报告：
     `纯 Dense → +原生 BM25 → +Rerank → +PageIndex/扩读 → +Agentic Loop`
  3. 完善仓库根目录 `README.md`（架构图、5 分钟 Lite QuickStart、MCP 接入指南、公开消融表）。
- **验收标准**：在干净环境按 README 5 分钟内拉起服务并跑通上传 → 问答溯源 → MCP 接入。
- **面试抓手**：直接递给面试官一个可运行、有架构图、有公开消融数据的开源作品链接。

---

### Stage 5：按需高阶拓展与面试总装（冲刺一线大厂区分度）

#### S5.1（可选）MySQL 轻量 1-hop 实体关系扩展小实验
- **触发条件**：Stage 1~4 全部落地后有余力，或消融评测明确发现“跨文档多跳关联”仍是主要失败桶。
- **理论与实战内容**：
  - 吃透 Microsoft GraphRAG / LazyGraphRAG / LightRAG / Graphiti 四条路线的本质差异；
  - 不装 Neo4j，仅用现有 MySQL 建 2 张小表（`kg_entities`、`kg_relations`，强制带 `evidence_chunk_id` 与 `valid_from/valid_to`），拿 30 篇报错/技术文档跑一次极简 `1-hop 实体扩展 + 150ms 超时降级`，亲身记录“实体消歧有多脏、哪类多跳真有收益、哪类反而拖慢”的一手结论。

#### S5.2（可选）隔离式跨会话 User Memory & 面试全链路总装
- **理论与实战内容**：
  - 独立 `user_memories` 表（记录用户偏好/技术栈画像、支持冲突覆盖纠正与一键删除，与企业知识库物理隔离）；
  - 汇总 Stage 0~5 沉淀下来的全部 **模块面试卡片 + 真实消融数据 + 真实 `k6`/`pprof` 报告**，逐条核对更新你的正式投递版简历，并开展 2~3 轮高压模拟面试深挖拷打。

---

## 四、附：给 Codex 下发任务的标准指令单模板

后续每推进 1 个小步（例如 `S0.1`、`S0.2`），你在听完该步的业务与理论讲解并拍板后，我都会按以下标准模板生成 **Codex 任务书** 并指挥执行与验收：

```markdown
### Codex 任务书：[步骤编号，如 S0.2] [模块名称]
1. **业务目标与修改范围**：明确只允许改哪些目录/文件，禁止碰哪些文件。
2. **核心设计契约**：输入输出结构体、接口签名、错误码、降级/安全语义。
3. **架构与规范红线**：
   - 路线 A：禁止新增 `cloudwego/eino` 依赖；
   - DDD 分层：Handler 不碰 DB，Service 不碰 HTTP，Domain 零依赖；
   - 全部中文注释、不忽略 error、不擅自修改未审批的 `migrations/`。
4. **必写单元测试清单**：逐条列出必须覆盖的正常与异常/越权边界用例。
5. **验收命令**：Codex 完成后必须执行并贴出结果的 `go test` / lint 命令。
```
