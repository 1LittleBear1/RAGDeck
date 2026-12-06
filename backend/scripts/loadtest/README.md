# /v1/retrieve 并发压测

以下 PowerShell 命令从 backend 目录执行。准备已入库的测试知识库，在运行客户端的终端设置 RAG_API_KEY 和 KB_IDS。KB_IDS 是该 Key 有权读取的知识库编号，可用逗号分隔。服务端使用项目自己的测试配置、数据库、Milvus 集合与 Redis。

## 轨 A · 固定模型延迟

在**启动服务的终端**执行下列命令。已有服务需要用新配置重新启动。沿用测试环境正常的入库模型配置及鉴权，查询向量和混合检索重排会使用内存桩。配置的向量维数应与测试集合一致。默认延迟为 25 和 40 毫秒。桩模式在 dev、staging 生效，prod、production 或未知环境会报错。

```powershell
$env:RAG_BENCH_STUB_MODE = 'true'
$env:RAG_BENCH_EMBED_MS = '25'
$env:RAG_BENCH_RERANK_MS = '40'
$env:RAG_PPROF_ENABLED = 'true'
$env:RAG_PPROF_ADDR = '127.0.0.1:6060'
$env:RAG_ENABLE_HYBRID_RETRIEVAL = 'true'
$env:RAG_ENABLE_SEMANTIC_CACHE = 'false'
go run ./cmd/rag-server
```

使用已分配到混合检索的测试账户。若服务返回 429，记录当前配额和限流配置。预热与正式阶梯使用同一个查询，关闭语义缓存可观察实际的模型与检索阶段；另测缓存路径时应记录命中率。压测桩的向量和排序只用于计时。

在**压测终端**运行其中一条命令。k6 默认执行 5 并发预热 30 秒、10/25/50 并发各两分钟、80 并发 30 秒。WARMUP、STAGES 接受“并发:时长”，多个阶梯用逗号分隔。QUERY、RAG_URL、STRATEGY_PROFILE、P95_MS、P99_MS、MAX_ERROR_RATE 和 SUMMARY_JSON 均可覆盖。

```powershell
k6 run ./scripts/loadtest/k6_retrieve_benchmark.js
go run ./cmd/retrieve-loadtest --url http://127.0.0.1:8899 --profile standard --warmup 5:30s --stages 10:2m,25:2m,50:2m,80:30s --pprof http://127.0.0.1:6060 --profile-dir ./profiles/track-a --out ./profiles/track-a.json --p95-ms 650 --p99-ms 1200
```

Go 客户端在可容纳完整采样的最高并发档位采集一次 CPU、Heap、Goroutine。每档只在持续时间内发起请求，在途请求按 timeout 排空。报告按实际耗时计算完成 QPS，包含失败请求的客户端延迟采用整毫秒最近秩分位数，服务端各阶段均值使用各自有效样本。--qps 可限制多个工作协程合计的发起速率。k6 的每档单独执行门限断言。示例门限用于初始演练。

## 轨 B · 真实模型

在服务端终端关闭桩与诊断，使用已配置真实 Embedding、在线 Rerank 和混合检索发布策略的测试环境重启服务。复核调试记录中的实际重排模型和降级状态。将查询及知识库固定为与轨 A 相同的一组。

```powershell
$env:RAG_BENCH_STUB_MODE = 'false'
$env:RAG_PPROF_ENABLED = 'false'
$env:RAG_ENABLE_ADVANCED_RERANK = 'true'
go run ./cmd/rag-server
```

在压测终端执行低并发基线。

```powershell
go run ./cmd/retrieve-loadtest --url http://127.0.0.1:8899 --warmup 1:5s --stages 1:30s,3:30s --qps 3 --out ./profiles/track-b.json
```

客户端带 X-RAG-Timing: 1 请求头，从 data.meta.stage_latencies_ms 汇总 auth_ms、embed_ms、dense_ms、sparse_ms、rerank_ms 和 total_ms。auth_ms 覆盖公开检索入口中的身份与知识库授权，total_ms 截止于响应编码前。多知识库调用会累加各路工作时间；并行召回与网络往返使分段之和可能不同于总时延。

## 查看性能快照

```powershell
go tool pprof -http=127.0.0.1:8081 ./profiles/track-a/cpu.pprof
go tool pprof -sample_index=alloc_space -http=127.0.0.1:8082 ./profiles/track-a/heap.pprof
go tool pprof -top ./profiles/track-a/goroutine.pprof
```

在 CPU 视图选择 Flame Graph，结合 Heap 的 alloc_space、inuse_space 与并发栈确认热点。复测时沿用相同集合、数据版本、模型、速率限制、查询、阶梯及采样秒数，将输出写到新的目录，保留前一轮报告。
