# S4.4 公开商家与检索手册 · v1

10 篇原创教学文档、50 道题、3 个逻辑租户。平台、产品编号、时限和例外均为模拟规则。语料、题库与配置采用本目录的 [MIT 许可证](LICENSE)。没有外网抓取步骤。

| 题型 | 题数 | 如何判定证据 |
|---|---:|---|
| exact_term | 10 | 型号、版本或错误码对应原文 |
| semantic_paraphrase | 10 | 口语问题对应的处置动作 |
| cross_section_exception | 10 | 同篇标准流程与附录例外两处原文 |
| multi_doc_compare | 10 | 同租户两篇不同文件各有一处证据 |
| out_of_domain_refusal | 10 | 没有可引用原文，应拒答 |

**先离线检查。** 在仓库根目录运行 `pwsh -File scripts/run-s44-ablation.ps1 -DryRun` 或 `bash scripts/run-s44-ablation.sh --dry-run`。需要 Go 1.25 和项目模块缓存（首次可联网下载）。命令校验内容摘要、题目和锚点，再用项目的 Markdown 切分器和 Mock Searcher 检查五档报告。此步骤不生成公开实测分数。

**准备实机。** 按[首页](../../../../README.md)启动 Lite，填写实际可用的 Embedding 和 LLM 配置。选配在线重排地址、密钥、模型名；未配置时使用本地 Jaccard。对每个逻辑租户分别登录一个独立测试账号，创建专用空知识库并签发只绑定该库、具备 `ingest` 权限的 API Key。用受保护接口 `GET /api/admin/kb/bases` 核对 `id`、`tenant_id`、`vector_collection`，不要猜集合名。在本机忽略的 `.env.lite` 或运行脚本的进程环境中配置下列变量（i 取 1、2、3，必须填三组）。

| 变量 | 含义 |
|---|---|
| `S44_<i>_TENANT_ID`、`S44_<i>_KB_ID` | 服务实际分配的租户和知识库 ID |
| `S44_<i>_COLLECTION` | 知识库实际绑定的 Milvus 集合，需要原生 BM25 Schema |
| `S44_<i>_API_KEY` | 该库的入库凭证，仅供本地使用 |

**同库同题运行。** 在仓库根目录执行任一命令。脚本会把清单中的文件导入相应租户、等待每个任务结束，用回执绑定运行时 ID，让校验器对活动快照再次匹配锚点，最后执行 `retrieval-eval -s44`。导入和查询会产生模型调用费用。评测期间请勿更换知识库版本。目录树摘要在后台异步生成，做正式对照时需先确认长文档摘要已就绪，必要时复用映射题库重跑。

```powershell
pwsh -File scripts/run-s44-ablation.ps1
# 复用首次导入的映射，避免重复导入
pwsh -File scripts/run-s44-ablation.ps1 -MappedDataset runtime/s44/report.mapped.json
```

```bash
bash scripts/run-s44-ablation.sh
bash scripts/run-s44-ablation.sh --mapped-dataset runtime/s44/report.mapped.json
```

输出位于 `backend/runtime/s44/`，默认前缀 `report`。可传 `-Config/-Output/-ImportUrl/-EnvFile` 或 Bash 同名长选项（如 `--import-url`）。配置、输出与映射题库的相对路径以 `backend/` 为基准。对非 Lite 环境显式提供 DB、Milvus 连接与模型变量。报告已写出后若质量门未通过，命令仍返回非零，保留报告分析原因。连接、锚点或搜索失败时不能使用旧报告代替本轮输出。

| 档位 | 控制变量 |
|---|---|
| L0 | Dense，快路径，不开树 |
| L1 | Dense + Milvus 原生 BM25，RRF 融合，跳过重排 |
| L2 | 同上，启用重排与 standard 策略 |
| L3 | deep_study、PageIndex 和相邻块窗口，仍使用快路径 |
| L4 | 同 L3，允许受控 Agentic 多跳 |

[配置](profiles_s44_ablation.json) · [题库](dataset_s44_public_50.json) · [清单与 SHA-256](manifest.yaml) · [公开报告](../../../../docs/06-RAGDeck实战演进手册/Stage4-底座收口/S4.4-公开文档5档消融报告.md)。不同档位同时改变多项策略时，只能把差异归于该档组合。窗口对照按命中主锚点扩读前后各一块，单独统计证据完整率；跨文题要求两份证据，TopK 有一条命中并不等于完整回答。
