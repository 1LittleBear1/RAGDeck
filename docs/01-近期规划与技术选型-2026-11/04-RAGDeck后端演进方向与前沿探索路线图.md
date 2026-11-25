# RAGDeck 后端演进方向、技术架构与前沿探索路线图（v2.0 正式定稿版）

> 文档更新日期：2026-11-26（已整合 36 份真实 JD 调研、兜底验证清单、前端定稿契约及架构拍板结论）  
> 衔接文档：
> - 市场与选型依据：[01-2026-RAG岗位需求全景与RAGDeck技术选型参考.md](./01-2026-RAG岗位需求全景与RAGDeck技术选型参考.md)
> - 核心概念手册：[02-现代RAG演进与Agentic-MCP-Knowledge-Engine知识手册.md](./02-现代RAG演进与Agentic-MCP-Knowledge-Engine知识手册.md)
> - 全局演进路线：[03-2026年11月RAGDeck演进与面试竞争力路线图.md](./03-2026年11月RAGDeck演进与面试竞争力路线图.md)
> - 前端定稿契约：[05-RAGDeck前端重做与个性化视觉系统方案.md](./05-RAGDeck前端重做与个性化视觉系统方案.md)
> - 兜底验证清单：[04-天花板简历兜底与落地验证清单.md](../02-求职调研与标杆简历-2026-11/04-天花板简历兜底与落地验证清单.md)
> - 历史缺陷审计：[rag-2026-future-direction-and-gap-audit.md](../05-早期规划调研与分享稿-历史文档/rag-2026-future-direction-and-gap-audit.md)
>
> 核心聚焦目标：**① 打造高辨识度、全链路可自证的 Go + AI 后端面试竞争力；② 把 RAGDeck 做成自己高频自用、可分享给朋友、未来开源后 5 分钟能跑起来的现代 AI 知识引擎。**  
> 协作原则：**按“小模块垂直切片”一步一步推进——边写代码、边吃透真实业务痛点与脏数据踩坑、边沉淀面试表达卡片，绝不一把梭黑盒生成。**

---

## 一、已拍板的核心架构与技术选型定案

### 1.1 总体定位升级

将 RAGDeck 后端从 v1 的 **“静态流水线 + 多租户 RAG 管理中台”**，升级为 v2 的 **“纯 Go 原生 Agentic MCP Knowledge Engine（可插拔智能体知识引擎）”**。

明确系统边界：
- **RAGDeck 专注做好一件事**：文档治理、授权知识检索、目录与上下文按需精读、可验证证据链与标准化对外服务（OpenAPI / SDK / MCP）。
- **不越界吸收上游 Agent 业务职责**：业务工单流转、实时订单查询、容器沙箱、业务 Skill Hub 与 A2A 留给上游业务 Agent，保持知识引擎极度纯粹。

### 1.2 六大已定案技术决策（红线级收敛）

| 决策域 | 最终定案 | 关键取舍理由（兼顾面试抗压与开源轻量） |
|---|---|---|
| **1. 编排框架（路线 A）** | **核心去 Eino 框架化**：所有新增检索引擎、Agentic Loop、Model Gateway、MCP 工具全部采用 **纯 Go（Ports & Adapters + `errgroup` + `context.Context`）+ 官方 SDK**；存量 `eino` 锁死在 `infrastructure` 适配层逐步退场，不花时间全量重写 | 源码实查显示现有 Eino 0 处使用 `compose/adk`，80%+ 仅为 `schema.Document` 穿透；纯 Go 写受控 Agentic 状态机零黑盒、易测、易控取消，且避免被框架包装卡死 Milvus 2.6 新能力 |
| **2. 检索引擎与存储** | **Milvus 2.6 单引擎混合方案**（Dense 向量 + 原生 Full-Text BM25 + 租户/KB/Metadata Pre-Filter 下推）+ **不引入 Elasticsearch** | 单机/开源部署内存可控、免维护 Milvus+ES 双写一致性；保留 `SparseRetrieverPort` 端口抽象，面试清晰讲透“单引擎 vs Milvus+ES 双引擎”的演进阈值与权衡 |
| **3. 知识图谱策略** | **不引入 Neo4j / FalkorDB，不做重度全量 GraphRAG**；Stage 1~3 吃透原理与权衡，Stage 4 若评测证实多跳失败桶明显且时间充裕，仅用现有 **MySQL 邻接表**做极简 `1-hop` 实体扩展 + `150ms` 超时降级小实验 | 90% 企业文档靠 Hybrid + Rerank + 目录树/扩读已足够；零新增中间件即可拿一手踩坑体感，避免盲目上重度图谱拖垮交付 |
| **4. 2026 前沿王牌组合** | 锁定 5 大高 ROI 前沿能力：<br/>① **纯 Go 双速受控 Agentic Loop**（简单题快路径，复杂/低置信 `max_hops <= 2` 自主拆解补查）<br/>② **PageIndex 目录树推理 + 向量双引擎**（复用 `outline` 章节摘要树导航，专治长文档碎片化）<br/>③ **2026 MCP 5 工具 + Resources + Async Tasks**（Stateless Streamable HTTP / Stdio）<br/>④ **Prefix Cache 友好上下文装配 + 多模型代理网关**（主备熔断/Token 计量）<br/>⑤ **零信任委托授权（on-behalf-of）+ Chunk 内容哈希 Diff 增量更新** | 全部直击 36 份一线大厂 JD 高频区分度，且**无需引入任何新的重型数据库中间件** |
| **5. 评测与压测语料** | **私有自测与公开开源隔离**：本地用脱敏后的真实技术文章、面经文档 + 10~20 份公开复杂 PDF 搭建 150+ 题分桶评测集并挂给外部 Agent 实测；开源仓库仅提交公开可分发技术文档的消融报告 | 真实技术/面经文档富含版本号、报错码、缩写、代码块与跨篇对比，极适合检验混合检索与 Agentic 效果；严守隐私与版权不进 git |
| **6. 开源部署形态** | 生产级 Docker Compose 与精简 **`docker-compose.lite.yml`** 并存（Lite 关闭重监控与非必需侧车，纯 Go 文本/Markdown 降级解析） | 让陌生开发者与朋友 5 分钟内能在普通电脑拉起真实体验 |

---

## 二、后端目标架构全景图（路线 A 纯 Go 版）

```mermaid
flowchart TB
    subgraph Clients["客户端与外部接入方"]
        UI["极简自用前台 / 专业控制台<br/>Next.js 14"]
        Guest["只读访客分享页<br/>/share/:token"]
        MCPClient["Cursor / Claude / Cherry Studio<br/>上游业务 Agent"]
    end

    subgraph Edge["统一接入与零信任安全层（Hertz + MCP Go SDK）"]
        HTTP["REST + SSE 流式网关<br/>JWT / API Key / Share Token"]
        MCP["rag-mcp-server（5 Tools + Resources + Tasks）<br/>Stateless Streamable HTTP / Stdio"]
        AuthGuard["零信任委托授权前置端口（on-behalf-of）<br/>Identity ∩ Tenant-KB ∩ Scope（绝不信 LLM 参数）"]
    end

    subgraph Orchestration["纯 Go 核心编排层（无重框架黑盒）"]
        Profile["Domain Profile 策略中心<br/>standard / strict_policy / deep_study"]
        Router["轻路由与预算控制器<br/>MaxHops<=2 / Timeout / TokenBudget / Context 取消"]
        FastPath["确定性快路径：单步混合检索"]
        AgentLoop["受控 Agentic Loop（纯 Go 状态机）<br/>拆解 -> PageIndex 翻目录 -> 检索 -> 扩读 -> 自检"]
        CtxAssembler["Prefix Cache 友好装配器 + Evidence Gate"]
        Gateway["多模型代理网关（路由/超时熔断/Fallback/计量）"]
    end

    subgraph Engine["知识检索引擎与增量入库层"]
        Cache["版本绑定分级缓存（Exact C0 -> 受控语义缓存）"]
        Hybrid["混合召回引擎（官方 milvus-sdk-go）<br/>Dense + Milvus 2.6 原生 BM25 + Pre-Filter + RRF"]
        Tree["文档结构索引<br/>TOC 章节摘要树 + Chunk 窗口扩读"]
        Rerank["Cross-Encoder 重排（云 API / gRPC 侧车，失败降级）"]
        Ingest["异步入库流水线（Redis Stream + Hash Diff 增量更新）<br/>文件 / URL 防 SSRF 抓取 -> Docling 或纯 Go 解析 -> 结构切分"]
    end

    subgraph Infra["基础设施与观测评测闭环"]
        MySQL[("MySQL 8.0<br/>租户/权限/文档树/哈希/会话/分享/轨迹")]
        Redis[("Redis 7<br/>Stream 队列/缓存/限流")]
        Milvus[("Milvus 2.6<br/>Dense 向量 + 原生 BM25")]
        Obs["可观测与压测闭环<br/>Trajectory 回放 / 分桶消融评测 / k6 + pprof"]
    end

    UI --> HTTP
    Guest --> HTTP
    MCPClient --> MCP
    HTTP --> AuthGuard
    MCP --> AuthGuard
    AuthGuard --> Profile --> Router
    Router -->|简单事实题| FastPath
    Router -->|复杂对比 / 低置信| AgentLoop
    FastPath --> Cache --> Hybrid --> Rerank --> CtxAssembler
    AgentLoop --> Hybrid
    AgentLoop --> Tree
    AgentLoop --> Rerank
    AgentLoop --> CtxAssembler
    CtxAssembler --> Gateway
    Ingest --> MySQL
    Ingest --> Redis
    Ingest --> Milvus
    Hybrid --> Milvus
    Tree --> MySQL
    Cache --> Redis
    CtxAssembler --> Obs
```

---

## 三、开发协作方法论：四步一闭环（边做 × 边学业务 × 边攒面试弹药）

从本阶段开始，**绝不一次生成大块黑盒代码**。每一个小模块都严格按以下 4 步推进：

1. **Step 1 · 业务痛点与设计对齐（先懂业务再写码）**
   - 动代码前先吃透：真实文档/业务里会遇到什么脏数据和故障？业界常见解法有哪些？为什么选当前方案？涉及哪些表结构（改 `migrations/` 前先评审）与接口契约？
2. **Step 2 · 小步垂直切片实现（纯 Go + DDD + 单测）**
   - 仅实现当前 1 个小模块，严格遵守“Handler 不碰 DB、Service 不碰 HTTP、Domain 零依赖、错误全检查、配套单测”。
3. **Step 3 · 真实语料实机踩坑验证**
   - 用你本地的技术文章、面经和复杂 PDF 实际跑一遍，亲眼看切分结果、召回分数、Trace 耗时和真实 Bad Case，把概念变成亲身踩过的工程体感。
4. **Step 4 · 沉淀 1 页“模块面试卡片”**
   - 每个模块收尾立刻沉淀 5 条：*业务问题 / 核心设计 / 实机踩过的坑 / 量化口径 / 面试官反问怎么拆招*，走完路线即自动攒齐完整面试答案库。

---

## 四、细粒度模块级实施路线（Stage 1 → Stage 4）

### Stage 1：地基贯通 + 5 工具 MCP + 真实消融评测与压测闭环（最高优）

> **阶段目标**：彻底修齐“代码与简历的断层”，拿下可复现的真实评测与压测硬核数据，并让 RAGDeck 通过 5 工具 MCP 直接挂载到外部 AI 客户端可用。

| 模块编号 | 模块名称 | 核心工程交付物 | 本模块重点学习的业务知识 & 面试抓手 |
|---|---|---|---|
| **M1.1** | **零信任委托授权 & 检索契约贯通** | 统一 `AuthorizedRetrieveScope` 前置端口（修复 legacy/v1 授权不一致与 API Key 权限校验）；真正贯通 `strategy_profile`（3 套 `Domain Profile`）与 `metadata_filter` 白名单校验下推 | 为什么绝对不能“先搜 TopK 再在应用层过滤权限”？API Key 能力、租户隔离、过滤注入防护怎么设计？ |
| **M1.2** | **多格式文档切分体检 & Chunk Hash Diff 增量更新** | 系统走查并优化 Markdown/代码块/表格/PDF 切分边界；落地文档版本快照 + Chunk `content_hash` Diff 增量更新与幂等写入 | 不同文档类型（技术文章/PDF 双栏/表格/扫描 OCR）切分各会遇到什么灾难？文档修订时如何避免全量重建与检索期脏读？ |
| **M1.3** | **文档章节目录树（TOC Outline）& 上下文窗口扩读** | 入库生成并落库文档层级目录（含页码、章节路径、chunk 范围）；开放 `GET /docs/:id/outline` 与 `GET /docs/:id/chunks/window` | 为什么固定切块和全量 Parent-Child 都有缺陷？“按需渐进式扩读”如何平衡召回完整性与 Token 成本？ |
| **M1.4** | **2026 MCP 5 工具 + Resources + Async Tasks 升级** | `rag-mcp-server` 升级为 `list_knowledge_bases / retrieve_knowledge / get_document_outline / read_chunk_context / ingest_note_or_url` + URI Resources + 异步任务句柄；联调外部客户端/Agent | 为什么 MCP 不能只给一个粗暴的 `search` 工具？渐进式披露、读写权限隔离与长任务异步解耦怎么设计？ |
| **M1.5** | **第一轮真实分桶消融评测 + `k6`/`pprof` 并发压测** | 用本地脱敏技术文章/面经 + 公开 PDF 建 150 题分桶集，跑出消融表；用 `k6` + `pprof` 产出分段耗时与优化前后对比报告 | 评测集怎么分桶防自嗨？Recall@5 / MRR / nDCG 怎么算？如何用火焰图定位检索链路并发瓶颈？ |

---

### Stage 2：纯 Go 双速 Agentic 检索 + PageIndex 目录双引擎 + 前端日常闭环

> **阶段目标**：补齐最前沿的检索推理能力，并把前端《设计-01》的所有日常自用与好友分享功能全部接上真实后端。

| 模块编号 | 模块名称 | 核心工程交付物 | 本模块重点学习的业务知识 & 面试抓手 |
|---|---|---|---|
| **M2.1** | **PageIndex 章节摘要树 + 向量双引擎融合** | 为长文档 TOC 节点生成轻量摘要，实现“目录树逻辑导航 + 向量精查”双路召回与 RRF 融合 | 向量相似度在长篇手册/政策条款里的天然盲区是什么？无向量树推理（PageIndex）何时碾压向量、何时不该用？ |
| **M2.2** | **纯 Go 双速受控 Agentic Loop + 级联取消** | 规则轻路由（简单题单步快查；复杂/低置信触发 `max_hops <= 2` 子问题拆解/换词/翻目录/扩读）；全链路硬超时 + Token Budget + `context.Cancel` 级联取消 | Agentic RAG 怎么防延迟爆炸和死循环？“RAG 内部检索自治”与“上游业务 Agent”的职责边界怎么划？ |
| **M2.3** | **SSE 细粒度过程流 + Prefix Cache 友好装配 + Trajectory 落盘** | `/api/v1/answer/stream` 输出 `step / tool_start / tool_result / citation / delta / done`；固定 System/目录前缀并实测 `cached_tokens`；落盘单次轨迹供回放 | KV Prefix Cache 的命中原理与坑（动态时间放开头导致全失效）；SSE 断连如何防止后端继续烧 Token？ |
| **M2.4** | **前端产品化契约补齐（会话 / URL 导入 / 只读分享）** | 对话会话持久化 CRUD；URL 安全抓取入库（防 SSRF + 正文提取）；知识库只读分享链接 `/share/:token`（口令/过期/限流） | 服务端抓取用户任意 URL 的安全攻防（SSRF 内网探测、超大响应体、编码乱码）；公开分享链接如何防刷防越权？ |

---

### Stage 3：AI Infra 深化 + Milvus 2.6 原生 BM25 + 缓存收口与开源 Lite

> **阶段目标**：完成底层引擎现代升级、清掉历史安全与缓存技术债、达到开源社区 5 分钟可部署水准。

| 模块编号 | 模块名称 | 核心工程交付物 | 本模块重点学习的业务知识 & 面试抓手 |
|---|---|---|---|
| **M3.1** | **多模型代理网关（Model Gateway）** | 升级现有 `model_center_service`，增加多供应商路由、超时熔断、主备自动 Fallback 降级与租户级 Token/费用计量 | 线上大模型 API 限流/超时抖动时怎么保证业务不断？熔断恢复与多模型费用归因怎么算？ |
| **M3.2** | **Milvus 2.4 → 2.6 原生 Full-Text BM25 升级** | 用官方 `milvus-sdk-go` 替换 `content like` + 内存 BM25，落地中文 Analyzer + 原生 BM25 Hybrid Search，保留单路降级与索引平滑切换 | BM25 底层原理、中文分词对技术专有名词的影响、Milvus 单引擎 vs Milvus+ES 双引擎深度对比 |
| **M3.3** | **语义缓存 V2 收口 & `kb/handler.go` 瘦身** | 删除双轨缓存迁回 `CacheDecorator`；上线 C0 Exact Cache + 完整版本/ACL/Filter 指纹与文档变更主动失效；拆分 handler 回归 DDD 规范 | 语义缓存最致命的 3 个生产事故（跨租户串数据、旧版本脏命中、年份/否定词相近误命中）怎么彻底防住？ |
| **M3.4** | **开源 Lite 一键部署 & 公开文档消融报告** | 提供 `docker-compose.lite.yml` + 纯 Go 轻量解析降级；基于公开开源文档跑出可复现消融报告并完善开源 README | 如何平衡企业级多组件架构与个人开发者 5 分钟上手的体验权衡 |

---

### Stage 4：按需扩展项（视 Stage 1~3 实测结果按需启动）

- **M4.1（可选）MySQL 轻量 1-hop 实体关系扩展试点**：仅当消融评测明确发现“跨文档多跳关联”为主要失败桶时，用 2 张 MySQL 邻接表做极小范围三元组抽取 + `1-hop` 召回 + `150ms` 超时降级，产出实测收益与踩坑复盘。
- **M4.2（可选）隔离式跨会话 User Memory**：独立 `user_memories` 表（带来源、冲突纠正、一键删除），与企业知识库物理隔离，强化长期自用体验。

---

## 五、附：存量源码关键位置速查（便于逐模块切入）

- 公开与内部检索入口：`backend/api/handler/rag/retrieve.go`、`backend/api/handler/kb/handler.go`
- 检索核心应用层：`backend/internal/contexts/retrieval/application/retrieve_executor.go`
- 异步入库与切分：`backend/internal/ragqueue/consumer.go`、`backend/internal/milvus/chunking/`
- MCP 服务与工具定义：`backend/cmd/rag-mcp-server/`、`backend/internal/mcp/tools/definition.go`
- 流式问答编排：`backend/internal/contexts/answer/application/answer_service.go`
- 评测与模型中心：`backend/internal/contexts/evaluation/`、`backend/internal/service/model_center_service.go`
