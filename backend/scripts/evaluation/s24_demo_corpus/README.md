# S2.4 演示语料与评测

从 backend 目录运行。清单按顺序给六篇原文分配本地逻辑文档编号，三个目录对应公共规则、星岚硬件、云屿家电。消费退货阅读卡附官方来源，平台与品牌条款为演示设定。

```powershell
$demo = './scripts/evaluation/s24_demo_corpus'
go run ./cmd/eval-dataset-check --dataset "$demo/dataset_s24_demo_25.json" --corpus-dir $demo
```

校验器先核验文件 SHA256，再校验配比、重复题目、拒答标注、过滤 DSL、租户范围和原文锚点。演示集有 20 道有答案题、5 道拒答题，跨段题另有 5 个补充锚点。源文段落编号仅用于本地校验。

## 在测试服务导入并运行

准备三个独立测试租户，各自提供一个可写入和检索的知识库。通过环境变量传入各租户的配置。下表中的 N 取 1、2、3，分别对应三个目录。

| 环境变量 | 内容 |
|---|---|
| S24_N_TENANT_ID | 实际租户 ID |
| S24_N_KB_ID | 该租户的测试知识库 ID |
| S24_N_API_KEY | 有 ingest 与 retrieve 权限的测试 API Key |
| S24_N_COLLECTION | 该知识库的实际向量集合；使用服务默认集合时留空 |

```powershell
go run ./cmd/eval-dataset-check --dataset "$demo/dataset_s24_demo_25.json" --corpus-dir $demo --import-demo http://127.0.0.1:8899 --mapped ./s24-bound.json
go run ./cmd/retrieval-eval --s24 --dataset ./s24-bound.json --config ./config.yaml --output ./s24-report
```

导入通过已有的公开入库 API 提交 Markdown，等待任务结束，并以回执中的 document_id 绑定过滤题。一次执行中，各档使用相同的活动快照。评测器按租户、知识库、文档名和可选章节提示匹配原文；增量索引复用的向量编号会转换到当前快照。若文档在跑分期间更新，应固定版本后重跑。

L0 仅做稠密检索，L1 使用稠密与稀疏 RRF 融合，L2 加入现有本地 Jaccard 重排。两种 L3 在相同重排器上分别应用 standard、strict_policy。各档对过滤题都执行相同的元数据约束，每条越界结果均计入门禁。扩读复用 S1.3 的 ±1 窗口及字符预算。Markdown 与 JSON 保留每档输出；质量门未通过时 CLI 保存报告并以状态 2 退出。--window=false 可关闭扩读对照。

## 真实 150 题

复制同级 s24_real_corpus 的清单与题库模板到本地目录。记录每份原件的确切版本、最终来源地址、实际文件名、租户、知识库及 SHA256。PDF 配一份 UTF-8 解析原文，并在 text_sha256 中记录其摘要。每个锚点的 file_name 使用原件在知识库中的名称。真实题库按 30 / 35 / 35 / 25 / 25 配齐，并填入真实的过滤值。原件与私有标注放在已忽略的 raw/ 中。

```powershell
$r = './scripts/evaluation/s24_real_corpus'
go run ./cmd/eval-dataset-check --dataset "$r/raw/dataset.json" --corpus-dir $r --manifest "$r/raw/manifest.yaml" --config ./config.yaml
go run ./cmd/retrieval-eval --s24 --dataset "$r/raw/dataset.json" --output "$r/raw/s24-report"
```

--config 会同时核验真实活动快照。仅在需要保留本次快照的标准答案时附加 --mapped 指定本地输出文件；跨版本评测应使用保留原始锚点的题库。
