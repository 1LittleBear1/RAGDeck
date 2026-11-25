# BOSS直聘前沿一线大厂与 AI 独角兽 JD 调研报告（第三轮：上海 / 深圳 / 广州）

> 采集时间：2026-11-26 ｜ 数据来源：BOSS直聘（上海、深圳、广州站，只读浏览提取）  
> 样本范围：12 个代表 **2026 最前沿技术要求** 的头部大厂与顶尖基模/AI 独角兽直招岗位（上海 5 个、深圳 4 个、广州 3 个），用于放宽地域与技术视野，迭代优化“天花板级目标标杆简历”和长期项目技术路线。

---

## 一、12 个跨城市前沿岗位总览

| # | 城市 | 公司（团队） | 岗位名称 | 薪资 | 经验/学历 | 核心语言偏好 | 2026 核心前沿技术关键词 |
| :-: | :-: | --- | --- | --- | --- | --- | --- |
| 1 | 上海 | **阶跃星辰（StepFun）** | Agent Harness开发工程师 | 25-40K·16薪 | 3-5年 / 本科 | Python / **Go** / TS | **Agent Harness 核心引擎**、AgentLoop、子代理编排、**Compaction 上下文压缩**、记忆管理、Claude Agent SDK |
| 2 | 上海 | **字节跳动**（抖音研发） | AI Agent开发工程师/架构师 | 60-90K·15薪 | 经验不限 | 不限（强后端） | **Core Loop 引擎**、Tool/MCP/Skill/A2A、**跨会话 HistoryMemory（记录/召回/纠正）**、长任务运行时与**沙箱**、Scheduled Task、分段归因 |
| 3 | 上海 | **MiniMax** | 大模型编排调度工程师 | 40-70K·16薪 | 3-5年 / 本科 | **Go** / Python / C++ | 大规模异构 GPU 调度、K8s/Volcano、**MoE / PD 分离 / EP 并行**、在离线混部 |
| 4 | 上海 | **蚂蚁集团** | 大模型后训练算法-Agent/语言 | 30-60K·15薪 | 经验不限 | 算法+强工程 | SFT / RLHF / **RLVR / GRPO**、Tool Use 与 **Harness 优化**、数据构建与评测 |
| 5 | 上海 | **小红书** | 大模型应用工程师（数据智能） | 20-40K·16薪 | 1-3年 / 本科 | 不限 | 大小模型协同、人机协同新范式、智能标注/质检 Agent 规模化工作流 |
| 6 | 深圳 | **腾讯**（Work/CodeBuddy） | AgentHarness工程师 | 40-70K·16薪 | 3-5年 / 本科 | **Go** / Python / TS + React | **Agent Harness 基础设施**、**执行轨迹回放/上下文编排器/工具中心**、**Prefix Cache**、Long-term Memory、沙箱、Token Efficiency |
| 7 | 深圳 | **字节跳动**（抖音体验） | AI Agent 开发工程师 | 30-60K | 经验不限 / 本科 | **Go** / Python / C++ | AI Native 研发基建 Agent、编排调度、上下文工程、评测与知识库 |
| 8 | 深圳 | **蚂蚁集团**（CodeFuse） | Agent 工程师（infra/业务） | 30-60K·15薪 | 经验不限 | TS / Node / React / Java | 研发 Agent Runtime、Skill/MCP/Connector/Memory、**证据链输出**、上下文压缩、模型网关 |
| 9 | 深圳 | **深信服科技** | Agent身份认证开发工程师 | 25-50K·15薪 | **1-3年** / 本科 | **Go** / Java / Rust | **Agent 一等身份主体**、人+Agent+工具三元组共治、**OAuth2.1 / Token Exchange / On-Behalf-Of**、SPIFFE、**OPA/Cedar**、零信任安全 |
| 10 | 广州 | **腾讯**（企业微信） | AI Agent Harness 全栈工程师 | 30-60K·17薪 | 3-5年 / 本科 | Rust / C++ / **Go** + React/TS | **AgentLoop**、**上下文压缩/Skill/跨会话 Memory/状态快照恢复**、**Prefix Cache**、轨迹回放与评测后台、进程沙箱 |
| 11 | 广州 | **小鹏汽车** | agent研发工程师 | 21-35K·15薪 | **1-3年** / 本科 | **Go** / Python + K8s | 公司级多租户 Agent 平台、统一网关（Istio/Higress）、MCP、安全沙箱、vLLM/SGLang/AIBrix 推理生态 |
| 12 | 广州 | **网易** | 云计算AI研发工程师 | 30-60K·16薪 | 3-5年 / 本科 | 云原生/K8s/Linux | **LLM Agent 执行沙箱（cgroup/namespace）**、长程任务会话隔离、AIOps 根因分析、规范驱动开发（SDD） |

---

## 二、12 个前沿岗位核心 JD 明细

### 上海

#### 1. 上海阶跃星辰（StepFun）— Agent Harness开发工程师
- **信息**：上海·徐汇区 ｜ 25-40K·16薪 ｜ 3-5年（要求5年+后端） ｜ 本科 ｜ [岗位链接](https://www.zhipin.com/job_detail/1b9a787d3954640a0nx43NS_F1dV.html)
- **职责与要求**：负责 **Harness 核心引擎**（AgentLoop 推理-行动-观察循环、子代理编排、错误恢复、引擎抽象层）与**上下文工程**（**Compaction 上下文压缩**、记忆管理、检索策略、长程任务上下文保持）；精通 Python/Go/TS 至少一门，深入理解 LangGraph / Claude Agent SDK / AutoGen，重度使用 AI 编程工具。

#### 2. 字节跳动（上海·抖音研发）— AI Agent开发工程师/架构师
- **信息**：上海·徐汇区（北/上/深） ｜ 60-90K·15薪 ｜ 经验不限 ｜ [岗位链接](https://www.zhipin.com/job_detail/08668ddaa8b7500c0n162dW-FFRU.html)
- **职责与要求**：抖音核心链路 Agent 统一决策与 **Core Loop 引擎**（前置意图过滤、分级路由、失败降级）；对接召回排序与多端渲染协议（Lynx/A2UINative）；建设 **Tool/MCP/Skill/A2A** 注册/版本/权限契约与**跨会话 HistoryMemory（记录、召回、纠正、用户可控）**；建设**长任务运行时、执行沙箱（Scheduled Task / A2A 创作）**与 **Trace / 分段归因 / 任务级评测底座**。

#### 3. MiniMax — 大模型编排调度工程师（训练&推理方向）
- **信息**：上海·徐汇区 ｜ 40-70K·16薪 ｜ 3-5年 ｜ 本科 ｜ [岗位链接](https://www.zhipin.com/job_detail/ecdf905e74f3748a0nJ_3tm_E1NW.html)
- **职责与要求**：大模型训推平台开发与超大规模异构 GPU 编排调度、弹性伸缩与在离线混部；熟练 Go/Python/C++、K8s（kube-scheduler/volcano/koordinator）；加分项含 **MoE、PD 分离（Prefill-Decode 分离）、EP 并行**与 AI Coding。

#### 4. 蚂蚁集团（上海）— 大模型后训练算法-Agent/语言
- **信息**：上海·浦东新区 ｜ 30-60K·15薪 ｜ 经验不限 ｜ [岗位链接](https://www.zhipin.com/job_detail/83e20aa2275d41a80nN_2d66E1JV.html)
- **职责与要求**：SFT、偏好优化、**RLHF/RLVR**（PPO/GRPO/OPD）提升 Agent Tool Use、多轮交互与复杂指令遵循；要求有 **Agent / Tool Calling / Harness 优化**与训练数据构建、评测定位经验。

#### 5. 小红书（上海）— 大模型应用工程师（数据智能方向）
- **信息**：上海·黄浦区 ｜ 20-40K·16薪 ｜ 1-3年 ｜ 本科 ｜ [岗位链接](https://www.zhipin.com/job_detail/38be1fb10a9cd3460nx73t6-F1BV.html)
- **职责与要求**：抽象智能标注/质检生产链路，合理权衡传统模型、大模型与 Agent 边界，设计**大小模型协同**与**人机协同复核范式**并沉淀可复用工作流/工具。

---

### 深圳

#### 6. 腾讯（深圳·Work/CodeBuddy）— AgentHarness工程师
- **信息**：深圳·南山区（北/深） ｜ 40-70K·16薪 ｜ 3-5年 ｜ 本科 ｜ [岗位链接](https://www.zhipin.com/job_detail/75244b5da05ac3b40nx90t21ElVR.html)
- **职责与要求**：**Agent Harness AI 基础设施全栈开发**；构建开发者可视化工具（**执行轨迹回放、上下文编排器、工具注册中心、评测数据管理后台**）；工程化落地 Context Engineering、Long-term Memory、Multi-Agent Coordination 与 **Token Efficiency**；探索 **Prefix Cache**、流式输出、任务队列、**沙箱执行**与可观测性；要求 TS/JS + Python/Go + React/Vue + PG/Redis。

#### 7. 字节跳动（深圳·抖音体验）— AI Agent 开发工程师
- **信息**：深圳·南山区（深/北） ｜ 30-60K ｜ 经验不限 ｜ 本科 ｜ [岗位链接](https://www.zhipin.com/job_detail/86a0236bb0a4b6ce0n163Nm5FlJQ.html)
- **职责与要求**：AI Native 研发基建 Agent 开发，负责代码生成与全流程交付、Agent 框架/编排调度/上下文工程/模型适配与评测知识库建设；精通 Go/Python/C++ 至少一种并熟悉另一种。

#### 8. 蚂蚁集团（深圳·CodeFuse）— Agent 工程师（infra/业务）
- **信息**：深圳·南山区 ｜ 30-60K·15薪 ｜ 经验不限 ｜ [岗位链接](https://www.zhipin.com/job_detail/f97e56fae5e7b2470nN_0t6-FFBS.html)
- **职责与要求**：研发 Agent 平台 CodeFuse 与 **Agent Runtime** 核心架构；沉淀数据分析、日志排查、线上复盘为 **Skill / MCP / Connector / Tool**；设计 Agent 执行 SOP（根因判断、**证据链输出**、人机协同兜底）；治理工具 Schema、权限边界、错误恢复、上下文压缩与可观测性。

#### 9. 深信服科技（深圳）— Agent身份认证开发工程师
- **信息**：深圳·南山区 ｜ 25-50K·15薪 ｜ 1-3年 ｜ 本科 ｜ [岗位链接](https://www.zhipin.com/job_detail/8c616e6f455e2ab30nN93t2-EFZW.html)
- **职责与要求**：构建 **人 + Agent + LLM/工具资产** 三元组共治与凭据托管；将 **Agent 作为一等身份主体**，设计注册、生命周期、会话绑定与 **on-behalf-of 委托授权链**（OAuth2.1 / OIDC / JWT / Token Exchange / mTLS / SPIFFE）；基于 **RBAC / ABAC / ReBAC 及 OPA / Cedar** 细粒度控制到工具/API/资源/参数级；精通 **Go/Java/Rust**，防范提示注入、工具滥用、越权调用与数据外泄。

---

### 广州

#### 10. 腾讯（广州·企业微信）— AI Agent Harness 全栈工程师
- **信息**：广州·海珠区 ｜ 30-60K·17薪 ｜ 3-5年 ｜ 本科 ｜ [岗位链接](https://www.zhipin.com/job_detail/89fc7e218976d6e20nN93d25F1FV.html)
- **职责与要求**：企微 **Agent Harness 核心引擎**（AgentLoop、工具编排、指令调度、运行环境）；建设 **Context Engineering**（上下文压缩、Skill 体系、跨会话 Long-term Memory、知识检索、长任务状态快照与恢复、**Token Efficiency**）；构建**执行轨迹回放、上下文编排器、工具注册中心、评测后台**；探索 **Prefix Cache**、SSE/WS、进程沙箱与多租户高并发；要求 Rust 或 C++/**Go** 功底 + React/Vue TS 全栈能力。

#### 11. 小鹏汽车（广州）— agent研发工程师
- **信息**：广州·天河区 ｜ 21-35K·15薪 ｜ 1-3年 ｜ 本科 ｜ [岗位链接](https://www.zhipin.com/job_detail/cd3f369baa0a4df80n162tS0EVtT.html)
- **职责与要求**：主导公司级多租户 Agent 平台底座（统一网关、Function Calling/MCP、长会话与记忆管理、安全沙箱、多 Agent 编排与评测）；掌握 **Go/Python**、K8s、Istio/Higress、MCP/RAG/LangGraph；期望熟悉 vLLM/SGLang、Continuous Batching、PagedAttention、PD 分离与 AIBrix。

#### 12. 网易（广州）— 云计算AI研发工程师
- **信息**：广州·天河区 ｜ 30-60K·16薪 ｜ 3-5年 ｜ 本科 ｜ [岗位链接](https://www.zhipin.com/job_detail/717b8fc50cc1c4320nx52t67F1BT.html)
- **职责与要求**：大规模容器集群治理 + 云平台 LLM 智能体（AIOps 根因分析/告警降噪/变更风险评估）；**构建基于 cgroup/namespace 的 LLM Agent 执行沙箱**（长程任务会话隔离、工具与代码执行隔离）；推行**规范驱动开发（SDD）**。

---

## 三、相较第一轮北京调研，本轮上广深揭露的 5 大 2026 前沿新维度

| 前沿新维度 | 代表公司 | 核心内涵（可直接用于升级天花板简历与项目规划） |
| --- | --- | --- |
| **1. Agent Harness Engineering 成为核心职位范式** | 阶跃星辰、腾讯深圳 CodeBuddy、腾讯广州企微、蚂蚁 | 超越“调框架写 Agent”，强调 **AgentLoop 内核 + 可替换抽象层 + Compaction 上下文压缩 + 可视化 Harness 控制台（轨迹回放/上下文编排器/Skill 与工具中心/评测后台）**。 |
| **2. Prefix Cache 友好编排与 Token Efficiency** | 腾讯深圳 CodeBuddy、腾讯广州企微 | 主动优化 Prompt/Tool/History 前缀稳定性以最大化模型侧 KV Prefix Cache 命中率，结合 Compaction 与语义缓存双管齐下压降 TTFT 和推理成本。 |
| **3. 跨会话 Long-Term Memory（可召回、可纠正、可控）** | 字节抖音、阶跃星辰、腾讯企微、蚂蚁 CodeFuse | 记忆不只是塞进向量库，还要支持跨会话记录、精准召回、错误记忆纠正与用户可控边界，防止记忆污染。 |
| **4. Sandbox 隔离沙箱与异步长任务运行时** | 字节抖音、网易、腾讯、小鹏汽车 | 面向代码/工具执行与 Scheduled Task 长程任务，提供进程/容器级隔离执行沙箱、会话级状态快照与断点恢复。 |
| **5. Agent 一等身份与零信任委托授权链** | 深信服科技、字节抖音、蚂蚁 CodeFuse | 将 Agent 视为一等身份主体，落地“人 → Agent → Tool”的 **on-behalf-of 委托授权链**、短期凭据托管与基于策略引擎（RBAC/ABAC/OPA）的细粒度参数级权限隔离。 |
