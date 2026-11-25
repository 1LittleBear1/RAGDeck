# BOSS直聘大厂与头部科技公司 JD 调研报告（第一轮：北京）

> 采集时间：2026-11-26 ｜ 数据来源：BOSS直聘（北京地区，只读浏览提取）  
> 样本范围：12 个直招高质量岗位（8 家一线大厂/头部互联网 + 4 家 AI 独角兽/研究院/科技与央企数科），不限后端语言（Go / Python / Java / C++），用于对标大厂前沿技术要求、优化简历与规划项目演进方向。

---

## 一、12 个代表性岗位总览

| # | 公司（团队） | 岗位名称 | 薪资 | 经验/学历 | 核心语言偏好 | 关键技术标签与业务焦点 |
| :-: | --- | --- | --- | --- | --- | --- |
| 1 | **字节跳动**（抖音支付） | 后端/AI应用开发工程师 | 30-40K | 1-3年 / 本科 | **Go 优先** / Python / Java | 支付 Agent、RAG 检索重排、Prompt/Skills、评测集、618/双11 高并发 |
| 2 | **今日头条**（火山引擎售后研发） | 后端研发工程师（知识引擎/AI Agent） | 20-21K·15薪 | 3-5年 / 本科 | Go / Java / Python | 企业级知识引擎、智能客服 Agent、混合检索/重排、MCP/A2A/Skill、权限隔离 |
| 3 | **阿里云** | 大模型前沿部署工程师（通用场景） | 20-40K·16薪 | 3-5年（要求2年+） | Python / Java | Context Engineering、RAG、MCP、DeepResearch/DeepSearch、Agent Skills、vLLM/SGLang、后训练 |
| 4 | **小红书**（点点急需） | AI Agent开发工程师 | 30-60K·16薪 | 3-5年（要求~3年） | Go / Java / Python | ReAct/规划、并行 Tool、Context Engineering（长短期记忆/Token预算）、LLM-as-a-Judge/轨迹归因、全链路压测 |
| 5 | **腾讯**（企业微信） | AI应用后台开发工程师 | 30-60K | 5-10年（要求1年+AI） | C++（Go/Java也可沟通） | RAG、Agent、企业图谱方向、to B 后台高可用 |
| 6 | **Shopee** | AI 项目后端工程师 | 30-60K | 经验不限（要求2年+） | **Go / Python 优先** | 模型网关、Prompt 平台、Memory、RAG（Milvus）、Agent Loop、成本与隐私合规 |
| 7 | **京东集团** | AI Agent-后端开发岗 | 35-50K·20薪 | 5-10年 / 本科 | Java + Python | 客服系统架构、AI Agent 智能体、意图识别/槽位填充/多轮对话 |
| 8 | **360集团** | AI 应用开发-大模型 多模态 Agent | 35-55K·15薪 | 5-10年（3年+开发） | **Go / Python** | RAG/工具调用/流式/异步恢复、AI Coding 工作流与 Harness 工程、沙箱执行 |
| 9 | **深势科技**（AI for Science 独角兽） | AI Agent后端开发工程师 | 30-60K·15薪 | 5-10年（3-7年） | Python + FastAPI | 科研 Agent 调度引擎、任务拆解、工具调用、异步队列、K8s/CI-CD |
| 10 | **至知科技**（至知研究院） | 大模型RAG搜索研发工程师 | 60-90K·13薪 | 经验不限 / 本科 | 不限语言 | Agentic Search、多路混合检索、上下文构建、MCP 在线工具服务治理 |
| 11 | **波士科技** | 高级后端工程师（AI Agent方向） | 20-30K·13薪 | 3-5年（4年+后端） | Go / Python / C++ | 多步执行/RAG/工具权限、防 Prompt 注入与越权安全、解决幻觉/输出不稳定/成本失控 |
| 12 | **中国电信数据发展中心** | 大模型平台开发（InsightAI） | 20-25K | 经验不限（3年Python） | Python + FastAPI | RAG 全流程、ReAct/Reflection、私有化部署、容器化与微服务 |

---

## 二、12 个岗位核心 JD 明细

### 1. 字节跳动（抖音支付）— 后端/AI应用开发工程师
- **基本信息**：北京·海淀区 ｜ 30-40K ｜ 1-3年 ｜ 本科 ｜ 10000人以上 ｜ [岗位链接](https://www.zhipin.com/job_detail/b27064c7a852bfa90nxy39m5FlNW.html)
- **岗位职责**：支付场景 Agent 智能体设计与工程化（稳定性/成功率/成本）；抖音支付核心系统与 618/双11 高并发保障；RAG 知识问答（检索/召回/重排/知识库索引/评测体系）；Prompt/Skills 设计调优与迭代；评测集与标注流程建设。
- **职位要求**：本科及以上；熟练 Go（优先）或 Python/Java；熟悉 MySQL 事务/索引优化与 Redis 缓存原理；高并发高可用系统设计；推进 AI Coding、自动化评测与 AI 原生交付。

### 2. 今日头条（火山引擎云平台售后技术研发）— 后端研发工程师（知识引擎/AI Agent方向）
- **基本信息**：北京·海淀区 ｜ 20-21K·15薪 ｜ 3-5年 ｜ 本科 ｜ [岗位链接](https://www.zhipin.com/job_detail/24b372ad8a9f37600nx82ty8ElBX.html)
- **团队与职责**：智能客服 Agent、企业级知识引擎、智能工单、客服 Copilot；负责知识采集/解析/清洗/切分/索引/检索全链路、混合检索与重排、知识质量治理/权限控制/效果评测、结合 RAG/Tool Calling/Workflow 实现智能客服与故障排查、高并发延迟与成本优化。
- **任职与加分**：3 年+后端，Go/Java/Python 至少一种，熟悉 ES/OpenSearch 与向量库；加分项含 LangChain/LangGraph、MCP、A2A、Agent Runtime/Skill 体系、Query Rewrite/Hybrid/Rerank/检索评测、Agent 可观测与权限隔离。

### 3. 阿里云 — 大模型前沿部署工程师（通用场景）
- **基本信息**：北京·朝阳区 ｜ 20-40K·16薪 ｜ 3-5年（要求2年+） ｜ 本科 ｜ 10000人以上 ｜ [岗位链接](https://www.zhipin.com/job_detail/fcfcd11fb03c56ff0nx-29y4GVZW.html)
- **职责与要求**：重点客户场景端到端落地（数据解析/知识抽取/RAG/Agent 编排/用量监控/成本优化）；熟练 Python/Java；熟悉 Context Engineering、RAG、Tool Use、MCP、Agent Workflow、DeepResearch、DeepSearch、Agent Skills、vLLM/SGLang 推理引擎、语料合成（EasyDataset/Data-Juicer）与 Post-Training（CPT/SFT/RL）。

### 4. 小红书 — AI Agent开发工程师（点点急需）
- **基本信息**：北京·朝阳区 ｜ 30-60K·16薪 ｜ 3-5年（要求约3年） ｜ 本科 ｜ 1000-9999人 ｜ [岗位链接](https://www.zhipin.com/job_detail/89b7c27e01ad3e1a0nx939y6FVVU.html)
- **岗位职责**：搜索/问答/推荐与复杂任务 Agent；核心执行链路（规划/ReAct/状态流转/异常处理）；工具统一注册、校验、**并行调用**与追踪；**Context Engineering**（消息构造、历史筛选、Token 预算、裁剪压缩、状态隔离、短期与长期记忆、RAG 回填）；Prompt 模板、路由、流式、缓存与灰度；**离线+过程+端到端评测与 Bad Case 归因**；高并发限流熔断降级。
- **要求与加分**：~3 年后端/AI 应用，Go/Java/Python 至少一种；深入理解 LangGraph/LangChain/Spring AI/Dify/Coze 设计思路；加分项含 Planning/Multi-Agent/Agent as Tool、**Agent Eval / LLM-as-a-Judge / 执行轨迹分析 / Bad Case 自动归因**、**全链路流量压测（TTFT/TP99/吞吐/工具耗时）**、语义缓存、MCP/A2A。

### 5. 腾讯（企业微信）— AI应用后台开发工程师
- **基本信息**：北京·朝阳区 ｜ 30-60K ｜ 5-10年（要求1年+AI、3年+Linux后台） ｜ 本科 ｜ 10000人以上 ｜ [岗位链接](https://www.zhipin.com/job_detail/a6179733726cf4330nB42ti0FVtW.html)
- **核心方向**：**RAG 方向、Agent、企业图谱方向**；负责企业微信 AI 应用后台开发、流程研发与性能调优、分布式高可用；精通 C++（备注 Java/Go 也可沟通）、熟悉 Python、有 to B 经验优先。

### 6. Shopee — AI 项目后端工程师
- **基本信息**：北京·海淀区 ｜ 30-60K ｜ 经验不限（要求2年+后端） ｜ 本科 ｜ 1000-9999人 ｜ [岗位链接](https://www.zhipin.com/job_detail/10cc26a4e176b5d20nxz0ty-FlpS.html)
- **职责与要求**：AI 项目后端高可用低延迟架构，Prompt 管理、上下文管理（Memory）、工具调用、Agent 编排，成本与隐私合规；2 年+后端，**Go / Python 优先**；加分项含**模型网关、Prompt 平台**、Milvus/FAISS/PGVector、ReAct/Agent Loop、Docker/K8s。

### 7. 京东集团 — AI Agent-后端开发岗
- **基本信息**：北京·通州区 ｜ 35-50K·20薪 ｜ 5-10年 ｜ 本科 ｜ 10000人以上 ｜ [岗位链接](https://www.zhipin.com/job_detail/44cf741bcd38a2f70ndy09S9FFJT.html)
- **核心要求**：客服系统架构设计与技术决策 + AI Agent 智能体建设；Java（JVM 调优/源码）+ Python 更佳；意图识别、槽位填充、多轮对话与客服行业经验优先。

### 8. 360集团 — AI 应用开发-大模型 多模态 Agent
- **基本信息**：北京·朝阳区 ｜ 35-55K·15薪 ｜ 5-10年（要求3年+开发+1年+大模型） ｜ 本科 ｜ 1000-9999人 ｜ [岗位链接](https://www.zhipin.com/job_detail/8b794af77a7e69470nxy29i9F1dR.html)
- **职责与要求**：大模型/多模态/Agent 链路（上下文/Prompt/RAG/工具调用/编排）、流式响应、异步任务与重试恢复、评测监控；**AI Coding 工作流与 Harness 工程建设**；熟练 Python/Go；加分项含长任务 Agent、Coding Agent、**沙箱执行**、端侧部署。

### 9. 深势科技 — AI Agent后端开发工程师（科研智能方向）
- **基本信息**：北京·海淀区 ｜ 30-60K·15薪 ｜ 5-10年（要求3-7年后端） ｜ 本科 ｜ 100-499人 / C轮 ｜ [岗位链接](https://www.zhipin.com/job_detail/20f01cdcfba8f8850n162dq4E1RR.html)
- **核心要求**：科研智能 Agent 调度系统、任务拆解与执行引擎、工具接口；精通 Python + FastAPI、Docker/K8s/CI-CD、MongoDB/PG/Redis/MQ；熟悉 LangChain/AutoGPT 原理。

### 10. 至知科技（至知研究院）— 大模型RAG搜索研发工程师
- **基本信息**：北京·海淀区 ｜ 60-90K·13薪 ｜ 经验不限 ｜ 本科 ｜ 100-499人 ｜ [岗位链接](https://www.zhipin.com/job_detail/f0cc2005ff1e45330nJ_3Nu4FVVY.html)
- **核心要求**：大模型在线搜索与 RAG 体系（召回/排序/生成协同），探索多路混合检索、上下文构建与 **Agentic Search**；负责 **MCP 在线工具服务统一接入、管理与基础治理**；强分布式系统与准确率/延迟/成本权衡能力。

### 11. 波士科技 — 高级后端工程师（AI Agent方向）
- **基本信息**：北京·朝阳区 ｜ 20-30K·13薪 ｜ 3-5年（要求4年+后端） ｜ 本科 ｜ 100-499人 ｜ [岗位链接](https://www.zhipin.com/job_detail/787fcd1f6a8770be0nx72dy5FVpX.html)
- **核心要求**：Agent 编排/RAG/工具安全权限；**防范提示词注入、越权调用和敏感数据泄露**；精通 Python/Go/C++；**处理过幻觉、输出格式不稳定、调用超时、上下文超长、成本失控等问题中的至少两个并有具体解法**。

### 12. 中国电信数据发展中心 — 大模型平台开发（InsightAI）
- **基本信息**：北京·西城区 ｜ 20-25K ｜ 经验不限（要求3年Python+1年大模型） ｜ 本科 ｜ 1000-9999人 ｜ [岗位链接](https://www.zhipin.com/job_detail/3ecd1a000a16a65b0nB629u-GVJX.html)
- **核心要求**：Python + FastAPI 高并发 API、RAG 全流程（Milvus/FAISS/PGVector）、ReAct/Reflection Agent、私有化大模型对接、Docker/微服务。

---

## 三、北京大厂高频能力共性总结

1. **强后端基本功是第一道硬门槛**：Go / Python / Java 均被广泛接受，但 MySQL 索引与事务、Redis 缓存与消息队列可靠性、限流熔断幂等降级及全链路流量压测（TTFT / TP99 / QPS）是共同底盘。
2. **RAG 全面走向搜索工程与高阶检索**：多源解析治理、混合检索（BM25/ES + 向量）、Query Rewrite、Rerank、Parent-Child、**Agentic Search**、**企业知识图谱**、**语义缓存**与分桶离线评测。
3. **Agent 全面走向生产工程闭环与新协议**：**Context Engineering（长短期记忆/Token 预算/状态隔离）**、**Agent Skills / Harness 工程**、**MCP / A2A**、工具并行调用、长任务异步恢复与沙箱执行、**防 Prompt 注入与越权安全**。
4. **评测（Eval）与可观测成为分水岭**：离线数据集 + **Trajectory 过程评测** + **LLM-as-a-Judge** + **Bad Case 自动归因** + 模型网关与成本治理。
