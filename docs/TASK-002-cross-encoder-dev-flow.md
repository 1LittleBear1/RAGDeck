# Cross-Encoder 重排序功能开发流程

> 📅 更新时间: 2026-06-11
> 
> 📋 任务 ID: TASK-002
> 
> 📝 适用人员: 全栈开发、DevOps

---

## 目录

- [一、功能开发](#一功能开发)
  - [1.1 技术架构理解](#11-技术架构理解)
  - [1.2 核心步骤](#12-核心步骤)
  - [1.3 关键文件清单](#13-关键文件清单)
- [二、功能测试](#二功能测试)
  - [2.1 单元测试](#21-单元测试)
  - [2.2 集成测试](#22-集成测试)
  - [2.3 降级测试](#23-降级测试)
  - [2.4 评估验证](#24-评估验证)
- [三、功能部署](#三功能部署)
  - [3.1 Docker 镜像构建](#31-docker-镜像构建)
  - [3.2 Docker Compose 配置](#32-docker-compose-配置)
  - [3.3 完整服务启动](#33-完整服务启动)
  - [3.4 健康检查与监控](#34-健康检查与监控)

---

## 一、功能开发

### 1.1 技术架构理解

在开始开发之前，先理解整体架构：

```text
┌─────────────────┐
│  用户请求 (Go)  │
└────────┬────────┘
         │
         ▼
┌─────────────────┐
│  向量检索 (Top 100) │ ← 第一步：快速召回
└────────┬────────┘
         │
         ▼
┌─────────────────┐
│ Cross-Encoder   │ ← 第二步：精准重排 (Top 20)
│  (Python gRPC)  │
└────────┬────────┘
         │
         ▼
┌─────────────────┐
│  返回 Top 10    │
└─────────────────┘
```

### 1.2 核心步骤

#### Step 1: 定义 gRPC 协议

**文件**: `backend/services/cross-encoder/proto/rerank.proto`

```protobuf
syntax = "proto3";

package rerank;

option go_package = "./proto";

service Reranker {
  rpc Rerank(RerankRequest) returns (RerankResponse) {}
}

message RerankRequest {
  string query = 1;
  repeated Document documents = 2;
}

message Document {
  string id = 1;
  string text = 2;
}

message RerankResponse {
  repeated ScoredDocument results = 1;
}

message ScoredDocument {
  string id = 1;
  string text = 2;
  float score = 3;
}
```

#### Step 2: 编译生成代码

**Python 端**（在 Docker 构建时自动执行）:
```bash
cd backend/services/cross-encoder
python -m grpc_tools.protoc -I./proto --python_out=. --grpc_python_out=. proto/rerank.proto
```

**Golang 端**:
```bash
cd backend/services/cross-encoder
# 安装依赖（如果没装）
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
# 生成代码
protoc --go_out=. --go-grpc_out=. proto/rerank.proto
```

#### Step 3: 实现 Python 服务

**核心文件详解**:

##### 1) `server.py` - 服务入口

**代码含义**:
```python
# 1. 继承 gRPC 生成的基类
class RerankerService(rerank_pb2_grpc.RerankerServicer):
    def __init__(self):
        # 2. 在初始化时预加载模型（只加载一次，服务启动时做）
        model_name = os.getenv("MODEL_NAME", "BAAI/bge-reranker-base")
        self.model = CrossEncoder(model_name)

    def Rerank(self, request, context):
        # 3. 接收 gRPC 请求，转换为 Python 数据结构
        query = request.query
        documents = [doc.text for doc in request.documents]
        
        # 4. 构造模型输入：[[query, doc1], [query, doc2], ...]
        pairs = [[query, doc] for doc in documents]
        
        # 5. 调用模型推理，得到分数
        scores = self.model.predict(pairs)
        
        # 6. 将结果包装回 gRPC 响应对象
        results = []
        for i, doc in enumerate(request.documents):
            results.append(rerank_pb2.ScoredDocument(
                id=doc.id,
                text=doc.text,
                score=float(scores[i])
            ))
        return rerank_pb2.RerankResponse(results=results)
```

##### 2) `requirements.txt` - Python 依赖

**内容含义**:
```txt
# 1. 深度学习与语义匹配库：提供 CrossEncoder 模型
# sentence-transformers 包装了 HuggingFace Transformers，简化使用
sentence-transformers>=2.2.0

# 2. gRPC 核心库：提供底层 gRPC 通信能力
grpcio>=1.50.0

# 3. gRPC 代码生成工具：用于在 Docker 构建时生成 *_pb2.py 文件
grpcio-tools>=1.50.0

# 4. Protocol Buffers 序列化库：处理数据结构的序列化/反序列化
protobuf>=4.20.0

# 5. PyTorch：深度学习后端，模型推理需要
torch>=2.0.0
```

##### 3) `Dockerfile` - 容器构建文件

**代码含义**:
```dockerfile
# 基础镜像：Python 3.10 slim 版本，体积小，适合生产
FROM python:3.10-slim

WORKDIR /app

# 先拷贝依赖文件，利用 Docker 缓存层
# 只要 requirements.txt 不变，这一层就不会重新构建
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt

# 拷贝全部代码（包括 .proto 和 server.py）
COPY . .

# ⭐ 关键点：在构建阶段生成 Python gRPC 代码
# 这样运行容器时就不需要再生成了，直接用
RUN python -m grpc_tools.protoc -I./proto \
    --python_out=. \
    --grpc_python_out=. \
    proto/rerank.proto

# ⭐ 预下载模型：避免容器每次启动时从 HuggingFace 下载（节省启动时间）
RUN python -c "from sentence_transformers import CrossEncoder; CrossEncoder('BAAI/bge-reranker-base')"

EXPOSE 50051
CMD ["python", "server.py"]
```

**关键逻辑**:
- 继承 `rerank_pb2_grpc.RerankerServicer`
- 实现 `Rerank` 方法，接收 `(query, documents)`，返回带分数的结果
- 预加载模型到内存，避免每次请求都加载

#### Step 4: 实现 Golang 客户端

**核心文件**:
- `backend/internal/milvus/retrieval/cross_encoder_reranker.go`

**关键逻辑**:
- 建立 gRPC 连接 (`grpc.NewClient`)
- 将业务对象转换为 `pb.Document`
- 调用远程服务
- 处理降级逻辑（服务不可用时回退到 Jaccard）
- 使用 `annotateRerankMetadata` 标注元数据

#### Step 5: 集成到服务初始化流程

**文件 1: `backend/internal/config/config.go`**

确保 `RAGPhase2Config` 结构体包含以下字段：

```go
type RAGPhase2Config struct {
    // ... 其他字段 ...
    RerankServerAddress string // Cross-Encoder 服务地址
    RerankModel         string // 重排模型名称
    RerankTimeoutMS     int    // 超时时间
}
```

---

**文件 2: `backend/config.yaml`**

在 `rag.phase2` 配置段中填入实际配置值：

```yaml
rag:
  phase2:
    # ... 其他配置 ...
    rerank_timeout_ms: 250
    rerank_model: "cross-encoder-v1"
    rerank_server_address: "cross-encoder:50051"  # Docker 网络中使用服务名
```

---

**文件 3: `backend/internal/milvus/init.go`**

在 `InitMilvusManager` 函数中集成初始化逻辑：

```go
// ... 前面的初始化代码 ...

// 6. 初始化混合检索服务
log.Println("Initializing Hybrid Retriever Service...")
// 如果配置文件中没有专门的 Rerank 配置，使用默认值
// 后续可以在 config.Config 中添加 Rerank 配置字段
candidateTopK := cfg.Milvus.TopK * 2
if cfg.RAG.Phase2.CandidateTopK > 0 {
    candidateTopK = cfg.RAG.Phase2.CandidateTopK
}
hybridConfig := &retrieval.HybridRetrieverConfig{
    // ... 其他配置 ...
}
fallbackReranker := retrieval.NewJaccardReranker(&retrieval.JaccardRerankerConfig{
    TopK:      candidateTopK,
    ModelName: retrieval.DefaultRerankModelJaccardV1,
    Version:   retrieval.DefaultRerankVersion,
})

if cfg.RAG.FeatureFlags.EnableAdvancedRerank {
    timeout := time.Duration(cfg.RAG.Phase2.RerankTimeoutMS) * time.Millisecond
    // 初始化 Cross-Encoder 重排器
    primary, err := retrieval.NewCrossEncoderReranker(
        cfg.RAG.Phase2.RerankServerAddress,
        candidateTopK,
        timeout,
        true,
    )
    if err != nil {
        log.Printf("Failed to initialize Cross-Encoder reranker: %v, will use Jaccard instead", err)
        hybridConfig.RerankerImpl = fallbackReranker
    } else {
        // 直接使用 CrossEncoderReranker（它内部已实现降级逻辑）
        hybridConfig.RerankerImpl = primary
    }
} else {
    hybridConfig.RerankerImpl = fallbackReranker
}

// ... 后面的初始化代码 ...
```

---

**文件 4: `backend/cmd/retrieval-eval/main.go`**

在评估工具中同步相同的初始化逻辑（用于评估时使用 Cross-Encoder）：

```go
if strings.EqualFold(profile.Mode, "hybrid") {
    // ... 其他配置 ...

    fallbackReranker := retrieval.NewJaccardReranker(&retrieval.JaccardRerankerConfig{
        TopK:      candidateTopK,
        ModelName: retrieval.DefaultRerankModelJaccardV1,
        Version:   retrieval.DefaultRerankVersion,
    })

    if profile.EnableAdvancedRerank {
        timeout := time.Duration(fallbackInt(profile.RerankTimeoutMS, cfg.RAG.Phase2.RerankTimeoutMS)) * time.Millisecond
        modelName := strings.TrimSpace(profile.RerankModel)
        if modelName == "" {
            modelName = cfg.RAG.Phase2.RerankModel
        }

        primary, err := retrieval.NewCrossEncoderReranker(
            cfg.RAG.Phase2.RerankServerAddress,
            candidateTopK,
            timeout,
            true,
        )
        if err != nil {
            fmt.Printf("Warning: Failed to initialize Cross-Encoder reranker: %v, using Jaccard instead\n", err)
            hybridConfig.RerankerImpl = fallbackReranker
        } else {
            // 直接使用 CrossEncoderReranker（它内部已实现降级逻辑）
            hybridConfig.RerankerImpl = primary
        }
    } else {
        hybridConfig.RerankerImpl = fallbackReranker
    }

    // ... 后面的代码 ...
}
```

---

### 📌 关键点说明

1. **避免双重降级**：`CrossEncoderReranker` 内部已实现完整的降级逻辑，**不需要**再用 `ConfigurableReranker` 包装
2. **配置读取来源**：所有参数从 `cfg.RAG.Phase2` 统一读取，保持配置集中管理
3. **优雅降级**：初始化失败或调用失败时，自动回退到 Jaccard，保证服务可用性

---

### 💡 关于代码变更的说明

**`init.go` 和 `retrieval-eval/main.go` 的调整，建议放在【功能开发】板块**，原因如下：

1. **业务逻辑的一部分**：这些文件的修改是为了让 Go 服务能够正确加载和使用 Cross-Encoder，属于功能实现的核心代码
2. **与部署无关**：这些代码修改不涉及 Docker 配置或编排，而是应用内部的初始化逻辑
3. **便于理解完整流程**：把所有代码变更放在一起，便于开发者理解从"定义协议"到"客户端调用"的完整链路

---

### 1.3 关键文件清单

| 文件路径 | 说明 | 改动类型 |
|----------|------|----------|
| `backend/services/cross-encoder/proto/rerank.proto` | 协议定义 | 新建/修改 |
| `backend/services/cross-encoder/proto/*.pb.go` | Go 生成代码 | 生成 |
| `backend/services/cross-encoder/server.py` | Python 服务 | 新建/修改 |
| `backend/services/cross-encoder/Dockerfile` | 容器配置 | 新建/修改 |
| `backend/internal/milvus/retrieval/cross_encoder_reranker.go` | Go 客户端 | 新建/修改 |
| `backend/internal/config/config.go` | 配置结构 | 修改 |
| `backend/config.yaml` | 配置文件 | 修改 |
| `docker-compose.yml` | 编排配置 | 修改 |

---

## 二、功能测试

### 2.1 单元测试

**运行测试**:
```bash
cd backend
go test ./internal/milvus/retrieval -v
```

**测试重点**:
1. **降级逻辑**: 禁用 Cross-Encoder 时，确认走 Jaccard 分支
2. **空输入**: 输入空文档列表时，正确返回
3. **超时处理**: 模拟超时场景，验证降级
4. **元数据标注**: 确认返回结果包含 `pre_rank`, `post_rank`, `rerank_score` 等元数据

### 2.2 集成测试

#### 2.2.1 启动独立服务测试

**终端 1: 启动 Python 服务**
```bash
cd backend/services/cross-encoder
pip install -r requirements.txt
python server.py
```

**终端 2: 运行 Go 服务**
```bash
cd backend
go run ./cmd/rag-server/main.go
```

#### 2.2.2 手动调用 API

```bash
curl -X POST http://localhost:8899/api/v1/retrieve \
  -H "Content-Type: application/json" \
  -d '{
    "kb_id": "your-kb-id",
    "query": "什么是 RAG？"
  }'
```

**验证点**:
- 检查日志，确认 Cross-Encoder 服务被调用
- 检查返回结果的 `metadata` 字段，包含 `rerank_score`
- 检查结果排序是否更精准

### 2.3 降级测试

**测试步骤**:
1. 正常启动所有服务，记录一次正常检索结果
2. 停止 Cross-Encoder 服务: `docker stop cross-encoder`
3. 再次发起相同的检索请求
4. 验证:
   - 请求仍然成功（不报错）
   - 日志显示 "Cross-Encoder error, fallback to Jaccard"
   - Prometheus 指标 `rag_rerank_fallback_total` +1

### 2.4 评估验证

**使用项目自带评估工具**:
```bash
cd backend
go run ./cmd/retrieval-eval/main.go \
  --config config.yaml \
  --dataset scripts/evaluation/dataset.json
```

**验收指标**:
- ✅ NDCG@10 提升 >= 10%
- ✅ Recall@5 提升 >= 8%
- ✅ 降级成功率: 100%

---

## 三、功能部署

### 3.1 Docker 镜像构建

**两种方式的关系**:

| 方式 | 场景 | 说明 |
|------|------|------|
| **方式 A: 只执行 `docker-compose up -d`** | ✅ **日常开发/部署推荐** | 只要 `docker-compose.yml` 配置了 `build` 段，compose 会自动检测代码变化并构建镜像。大部分情况下用这个就够了。 |
| **方式 B: 手动 `docker build`** | 调试/单独测试 | 当你只想构建 cross-encoder 镜像但不启动整个栈，或者想给镜像打特定 tag 时用。 |

---

**Cross-Encoder 镜像** (已包含代码生成):
```bash
cd backend/services/cross-encoder
docker build -t cross-encoder:latest .
```

**RAG Server 镜像**:
```bash
cd backend
docker build -f Dockerfile.rag -t rag-server:latest .
```

**💡 最佳实践**:
- **日常开发**: 直接用 `docker-compose up -d --build` (加 `--build` 强制重新构建)
- **需要强制清理缓存**: `docker-compose build --no-cache cross-encoder`

### 3.2 Docker Compose 配置

**已在 `docker-compose.yml` 中补全**:

```yaml
services:
  # Cross-Encoder 重排序服务 (Python gRPC)
  cross-encoder:
    build:
      context: ./backend/services/cross-encoder
      dockerfile: Dockerfile
    restart: unless-stopped
    environment:
      MODEL_NAME: BAAI/bge-reranker-base
      PORT: "50051"
    networks:
      - rag-network
    healthcheck:
      test: ["CMD", "python", "-c", "import grpc; channel = grpc.insecure_channel('localhost:50051'); channel.unsubscribe_all()"]
      interval: 10s
      timeout: 10s
      retries: 20
      start_period: 60s
    # 如果需要在宿主机调试 gRPC 调试工具可以打开，否则容器内部通过服务名访问即可
    # ports:
    #   - "50051:50051"
    # depends_on 通常不需要，因为它是独立服务，rag-server 依赖它时可以加
    # depends_on:
    #   - milvus  # 或者其他基础服务

---
### **cross-encoder 服务配置详解**

| 配置项 | 值 | 配置依据与含义 |
|--------|-----|----------------|
| **build.context** | `./backend/services/cross-encoder` | 指向 Python 服务的代码目录，Docker 构建时以此为上下文。 |
| **build.dockerfile** | `Dockerfile` | 指定构建镜像的文件，该文件定义了 Python 环境、依赖安装和模型预加载。 |
| **restart** | `unless-stopped` | 服务崩溃后自动重启，除非手动停止。保证了服务的高可用性。 |
| **environment.MODEL_NAME** | `BAAI/bge-reranker-base` | 这是 Hugging Face 模型库上的标准名称。在 [server.py](file:///d:/golang%E9%99%AA%E8%B7%91/RAG%E7%AE%A1%E7%90%86%E9%A1%B9%E7%9B%AEgithub%E7%89%88/rag-retrievalOps/backend/services/cross-encoder/server.py) 的第 12 行使用了该环境变量。 |
| **environment.PORT** | `"50051"` | gRPC 服务的标准推荐端口。在 [server.py](file:///d:/golang%E9%99%AA%E8%B7%91/RAG%E7%AE%A1%E7%90%86%E9%A1%B9%E7%9B%AEgithub%E7%89%88/rag-retrievalOps/backend/services/cross-encoder/server.py) 的第 43 行使用了该环境变量。 |
| **networks** | `rag-network` | 必须与 `rag-server` 在同一个网络下，才能通过服务名 `cross-encoder:50051` 互相访问。 |
| **healthcheck.start_period** | `60s` | 模型加载需要较长时间（几十秒），这个配置给足了启动缓冲期，避免健康检查误判失败。 |
| **healthcheck.test** | Python 命令 | 这是一个极简的 gRPC 连接测试。它尝试连接 localhost:50051 来判断服务是否就绪。不需要真正发送请求，只要连接建立成功即说明服务已启动。 |

---

**关键配置说明**:
- `networks`: 必须加入 `rag-network`，才能与 `rag-server` 互相访问
- `start_period: 60s`: 因为模型加载慢，给足启动时间
- `healthcheck`: 简单验证 gRPC 端口是否就绪

### 3.3 完整服务启动

**一键启动**:
```bash
docker-compose up -d
```

**查看日志**:
```bash
# 查看所有服务
docker-compose logs -f

# 只看 cross-encoder
docker-compose logs -f cross-encoder

# 只看 rag-server
docker-compose logs -f rag-server
```

### 3.4 健康检查与监控

#### 3.4.1 健康检查验证

```bash
# 确认所有服务健康
docker-compose ps
```

**预期输出**:
```
NAME                STATUS              HEALTH STATUS
rag-server          Up 5 minutes        healthy
cross-encoder       Up 3 minutes        healthy
mysql               Up 10 minutes       healthy
redis               Up 10 minutes       healthy
milvus              Up 10 minutes       healthy
```

#### 3.4.2 监控指标

**Prometheus 指标 (在 rag-server 中暴露)**:
- `rag_rerank_success_total`: Cross-Encoder 成功次数
- `rag_rerank_fallback_total`: 降级次数
- `rag_rerank_latency_seconds`: 重排延迟分布

**Grafana 看板建议**:
1. 重排成功率: `rate(rag_rerank_success_total[5m]) / (rate(rag_rerank_success_total[5m]) + rate(rag_rerank_fallback_total[5m]))`
2. P95 延迟: `histogram_quantile(0.95, sum(rate(rag_rerank_latency_seconds_bucket[5m])) by (le))`

---

## 附录

### A. 新增 Python gRPC 服务 Checklist

下次新增类似服务时，按以下步骤操作:

1. ✅ 在 `backend/services/` 下创建新文件夹
2. ✅ 编写 `.proto` 协议文件
3. ✅ 生成 Go 和 Python 代码
4. ✅ 编写 Python `server.py` 和 `Dockerfile`
5. ✅ 编写 Go 客户端代码
6. ✅ 在 `config.go` 和 `config.yaml` 中添加配置
7. ✅ 在 `docker-compose.yml` 中添加 service 块
8. ✅ 编写单元测试
9. ✅ 运行评估验证效果

### B. 常见问题排查

| 现象 | 可能原因 | 排查命令 |
|------|----------|----------|
| `rag-server` 启动报错 "connection refused" | `cross-encoder` 未启动 | `docker-compose ps` |
| Python 服务启动卡住 | 正在下载/加载模型 | `docker logs cross-encoder` |
| 评估指标不升反降 | 可能 TopN 配置不合理 | 检查 `config.yaml` 中 `TopN` |
