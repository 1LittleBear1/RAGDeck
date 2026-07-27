# Cross-Encoder 部署手册

## 📌 概述

本服务采用 **「本地预下载 + 离线构建 + docker-compose 启动」** 方案，目标是：

- 构建阶段不依赖外网临时下载模型
- 模型和 Python 依赖都在本地提前准备好
- 后续部署时尽量复用 Docker 缓存，避免重复占用大量时间和磁盘

---

## 📝 部署步骤

### 第一步：本地预下载离线资源

进入目录并运行准备脚本：

**Windows (PowerShell):**
```powershell
cd backend/services/cross-encoder
.\prepare_offline.ps1
```

**Windows/Linux/macOS (通用):**
```bash
cd backend/services/cross-encoder
python prepare_offline.py
```

### 第二步：构建 Docker 镜像

预下载完成后，构建即可：

```bash
cd d:\golang陪跑\RAG管理项目github版本\rag-retrievalOps
docker-compose build cross-encoder
```

只有在以下场景才建议加 `--no-cache`：

- 首次排查 Docker 缓存是否污染
- 明确怀疑镜像层缓存异常
- 明确需要强制重建所有层

不建议每次都执行：

```bash
docker-compose build cross-encoder --no-cache
```

原因是 `cross-encoder` 的离线 wheel 和模型文件很大，强制全量重建会明显增加构建时间，并额外占用 Docker Desktop 所在磁盘空间。

### 第三步：启动服务

```bash
cd d:\golang陪跑\RAG管理项目github版本\rag-retrievalOps
docker-compose up -d cross-encoder
```

如果你刚更新了 `backend/services/cross-encoder/requirements.txt`，希望直接用最新配置重建并启动 `cross-encoder`，不需要关闭再重启 Docker Desktop，直接执行：

```bash
cd d:\golang陪跑\RAG管理项目github版本\rag-retrievalOps
docker-compose up -d --build cross-encoder
```

这条命令会自动完成两件事：

- 先按最新 `requirements.txt` 重新构建 `cross-encoder` 镜像
- 再用新镜像重建并启动 `cross-encoder` 容器

如果你希望在更新 `backend/services/cross-encoder/requirements.txt` 后，直接重建并启动整个项目，也不需要关闭再重启 Docker Desktop，直接执行：

```bash
cd d:\golang陪跑\RAG管理项目github版本\rag-retrievalOps
docker-compose up -d --build
```

这条命令会：

- 按当前 `docker-compose.yml` 重新构建需要构建的服务镜像
- 以后台方式启动整个项目的所有服务

### 第四步：检查服务状态

```bash
docker-compose ps cross-encoder
docker-compose logs -f cross-encoder
```

### 第五步：启动验收

建议至少做下面 4 项检查：

1. 容器状态检查

```bash
docker-compose ps cross-encoder
```

期望看到类似：

```text
rag-platform-cross-encoder-1   rag-platform-cross-encoder   "python server.py"   cross-encoder   Up ... (healthy)   50051/tcp
```

2. 日志检查

```bash
docker-compose logs --tail=200 cross-encoder
```

期望日志里至少能看到模型加载过程，例如：

```text
[Attempt 1/10] Loading model: /app/local_model
Loading weights: 100% ...
```

如果这里出现以下内容，则说明模型路径或模型文件有问题：

```text
No such file or directory
Model not found
Failed to load model
```

3. 容器内模型目录检查

```bash
docker exec rag-platform-cross-encoder-1 sh -lc "ls -1 /app/local_model"
```

期望至少存在这些关键文件：

- `config.json`
- `model.safetensors`
- `tokenizer.json`
- `tokenizer_config.json`
- `special_tokens_map.json`

4. 重启次数检查

```bash
docker inspect rag-platform-cross-encoder-1 --format "{{.RestartCount}} {{.State.Status}} {{if .State.Health}}{{.State.Health.Status}}{{end}}"
```

期望输出类似：

```text
0 running healthy
```

这表示：

- `RestartCount = 0`：容器没有反复重启
- `running`：主进程仍在运行
- `healthy`：健康检查已通过

如果你只看到 `starting`，通常表示容器还在启动中；如果长时间不是 `healthy`，建议继续查看 `docker-compose logs -f cross-encoder`。

---

## ✅ 如何判断构建成功

如果终端出现类似下面的输出，就说明 `docker-compose build cross-encoder` 已经成功：

```text
[+] Building 1/1
 ✔ cross-encoder  Built
```

如果还看到类似这些内容，也属于正常现象：

```text
=> CACHED [cross-encoder 4/9] COPY cache/pip_runtime_cache ./pip_runtime_cache
=> CACHED [cross-encoder 8/9] RUN pip install --no-cache-dir --no-index ...
=> => naming to docker.io/library/rag-platform-cross-encoder
```

它们分别表示：

- `CACHED`: 该层复用了已有 Docker 缓存，不需要重新执行
- `naming to docker.io/library/rag-platform-cross-encoder`: 镜像已经成功写入本地
- `cross-encoder  Built`: 本次构建任务完成

你最近一次成功日志已经符合以上条件，因此可以判定构建成功。

## 💡 预下载脚本做了什么？

prepare_offline.py 会依次执行：

1. **[1/3]** 在本地安装最小依赖（`modelscope`，用于下载模型）
2. **[2/3]** 使用 ModelScope 下载模型到本地目录，并检查关键模型文件
3. **[3/3]** 下载 Linux (`manylinux/cp310`) wheel 包到 `pip_cache`，再生成仅供 Docker 使用的运行时子集 `pip_runtime_cache`

---

## 📁 目录结构

```
backend/services/cross-encoder/
├── cache/                  # ← 本地预下载生成的缓存（gitignore 已忽略）
│   ├── pip_cache/          # 完整 pip wheel 缓存（用于补下载和重建子集）
│   ├── pip_runtime_cache/  # Docker 构建实际使用的精简 wheel 子集
│   └── model/              # 模型目录（通过 ModelScope 下载）
├── prepare_offline.py      # 预下载脚本（推荐使用）
├── prepare_offline.ps1     # PowerShell 包装脚本
├── Dockerfile              # 离线构建 Dockerfile
├── requirements.txt        # 统一依赖清单（本地校验与 Docker 离线安装共用）
└── ...
```

---

## 🎯 Dockerfile 原理

```dockerfile
# 1. 复制本地缓存与离线依赖清单
COPY requirements.txt .
COPY cache/pip_runtime_cache ./pip_runtime_cache
COPY cache/model ./local_model

# 2. 使用本地缓存安装依赖（--no-index 表示不从网络下载）
RUN pip install --no-cache-dir --no-index --find-links ./pip_runtime_cache -r requirements.txt

# 3. 让服务直接加载容器内的本地模型目录（避免运行时联网下载）
ENV MODEL_NAME=/app/local_model
```

服务启动后会直接读取 `/app/local_model`，不会再去运行时临时下载 `BAAI/bge-reranker-base`。

## 🚀 常用命令

构建镜像：

```bash
docker-compose build cross-encoder
```

后台启动：

```bash
docker-compose up -d cross-encoder
```

查看状态：

```bash
docker-compose ps cross-encoder
```

查看日志：

```bash
docker-compose logs -f cross-encoder
```

查看最近 200 行日志：

```bash
docker-compose logs --tail=200 cross-encoder
```

停止服务：

```bash
docker-compose stop cross-encoder
```

删除服务容器：

```bash
docker-compose rm -f cross-encoder
```

---

## � 与 rag-server 联调

`cross-encoder` 并不是独立对外提供 HTTP 接口的服务，它的主要作用是作为 `rag-server` 的内部 gRPC 重排序服务。

当前项目里，`rag-server` 侧的关键配置位于：

- [config.yaml](file:///d:/golang%E9%99%AA%E8%B7%91/RAG%E7%AE%A1%E7%90%86%E9%A1%B9%E7%9B%AEgithub%E7%89%88/rag-retrievalOps/backend/config.yaml)

其中与 `cross-encoder` 直连的关键项包括：

```yaml
enable_advanced_rerank: true
rerank_timeout_ms: 250
rerank_model: "cross-encoder-v1"
rerank_server_address: "cross-encoder:50051"
```

它们的含义分别是：

- `enable_advanced_rerank`: 是否启用 Cross-Encoder 高级重排
- `rerank_timeout_ms`: `rag-server` 调用 gRPC 重排服务的超时时间
- `rerank_model`: `rag-server` 记录和传递的重排模型标识
- `rerank_server_address`: `rag-server` 在 Docker 网络内访问 `cross-encoder` 的地址

`rag-server` 侧实际调用 `cross-encoder` 的核心逻辑在：

- [cross_encoder_reranker.go](file:///d:/golang%E9%99%AA%E8%B7%91/RAG%E7%AE%A1%E7%90%86%E9%A1%B9%E7%9B%AEgithub%E7%89%88/rag-retrievalOps/backend/internal/milvus/retrieval/cross_encoder_reranker.go)

也就是说，整套项目联调时需要同时满足：

- `cross-encoder` 容器已经 `running` / `healthy`
- `rag-server` 能在同一个 Docker 网络内访问 `cross-encoder:50051`
- `backend/config.yaml` 中 `rerank_server_address` 没有被改错

### 整套项目启动建议

建议先单独确认 `cross-encoder` 正常，再启动整套项目：

```bash
docker-compose up -d cross-encoder
docker-compose ps cross-encoder
docker-compose logs --tail=200 cross-encoder
```

确认 `cross-encoder` 正常后，再启动剩余服务：

```bash
docker-compose up -d
```

### 联调验收建议

整套项目启动后，至少检查下面几项：

1. 查看 `cross-encoder` 是否持续为健康状态

```bash
docker-compose ps cross-encoder
```

2. 查看 `rag-server` 是否成功启动

```bash
docker-compose ps rag-server
docker-compose logs --tail=200 rag-server
```

3. 如果怀疑 `rag-server` 没有成功调用 `cross-encoder`，重点排查：

- `cross-encoder` 是否仍为 `healthy`
- `backend/config.yaml` 中 `rerank_server_address` 是否为 `cross-encoder:50051`
- `rag-server` 日志中是否出现 gRPC 连接失败、超时、fallback 等信息

4. 如果 `cross-encoder` 正常，但 `rag-server` 仍未使用高级重排，优先检查：

- `enable_advanced_rerank` 是否为 `true`
- `rerank_timeout_ms` 是否过小
- `rag-server` 是否因为超时退化到本地 fallback reranker

## � 常见问题

### Q: 预下载失败怎么办？

**A**: 脚本会自动尝试多个镜像源。如果全都失败，请检查网络连接。

---

### Q: 如何清理缓存重新开始？

```powershell
cd backend/services/cross-encoder
Remove-Item -Recurse -Force cache
```

---

### Q: 为什么 `COPY cache/pip_runtime_cache` 会很慢？

**A**: 因为该目录包含离线运行所需的 Linux wheel，体积通常较大；首次无缓存构建或强制 `--no-cache` 时，这一步耗时长属于正常现象。

### Q: 容器一直是 `starting`，但没有重启，怎么排查？

**A**: 先区分是“还在加载模型”，还是“健康检查没通过”：

1. 执行：

```bash
docker-compose ps cross-encoder
docker-compose logs --tail=200 cross-encoder
```

2. 如果日志里能看到模型正在加载，而且之后没有报错，通常只需要再等待一会儿。

3. 如果日志没有报错，但状态一直不是 `healthy`，再执行：

```bash
docker inspect rag-platform-cross-encoder-1 --format "{{range .State.Health.Log}}{{.ExitCode}} {{.Output}}{{println}}{{end}}"
```

4. 如果这里有健康检查报错，则优先修复健康检查命令，而不是误判为模型文件缺失。

### Q: 为什么 Docker Desktop 会占用很多 C 盘空间？

**A**: Docker Desktop 默认把镜像层、构建缓存和 WSL 虚拟磁盘放在 C 盘。即使项目在 D 盘，构建产生的数据也可能写入 Docker Desktop 的磁盘镜像中。

### Q: 如何调整 Docker 缓存/数据目录？

#### Windows 版本

如果使用的是 Docker Desktop，最常见的大文件通常在：

```text
C:\Users\<你的用户名>\AppData\Local\Docker\wsl\disk\docker_data.vhdx
```

推荐优先使用 Docker Desktop 自带的界面迁移功能：

1. 打开 Docker Desktop
2. 进入 `Settings`
3. 找到 `Resources` / `Advanced` / `Disk image location` 相关设置
4. 把磁盘镜像位置改到例如 `D:\DockerDesktopData`
5. 点击 `Apply & Restart`
6. 等待迁移完成后执行：

```powershell
docker version
```

只有当输出里同时出现 `Client` 和 `Server` 时，才说明迁移和引擎恢复都成功。

如果图形界面迁移失败，或者当前 Docker Desktop 版本没有提供磁盘镜像位置调整入口，可以用手动迁移方案：

1. 完全退出 Docker Desktop
2. 打开管理员 PowerShell
3. 执行以下命令：

```powershell
wsl --shutdown
Get-Process -Name "Docker Desktop","com.docker.backend" -ErrorAction SilentlyContinue | Stop-Process -Force
New-Item -ItemType Directory -Force D:\DockerDesktop
robocopy "$env:LOCALAPPDATA\Docker\wsl" "D:\DockerDesktop\wsl" /E /MOVE
cmd /c mklink /J "%LOCALAPPDATA%\Docker\wsl" "D:\DockerDesktop\wsl"
```

4. 手动重新打开 Docker Desktop
5. 再执行：

```powershell
docker version
```

如果看到 `Server` 段落，说明 Docker Desktop 已经恢复正常。

注意事项：

- 迁移前确认目标磁盘空间足够
- 整个迁移过程不要开着 Docker Desktop
- `robocopy` 迁移大文件时耗时较长，不要中途中断

#### Linux 版本

如果使用的是原生 Linux Docker Engine，Docker 数据目录默认通常在：

```text
/var/lib/docker
```

可以通过修改 Docker daemon 配置，把数据目录迁移到新的磁盘路径，例如 `/data/docker`。

1. 停止 Docker 服务：

```bash
sudo systemctl stop docker
```

2. 创建新的数据目录：

```bash
sudo mkdir -p /data/docker
```

3. 复制旧数据到新目录：

```bash
sudo rsync -aP /var/lib/docker/ /data/docker/
```

4. 编辑 Docker 配置文件 `/etc/docker/daemon.json`：

```json
{
  "data-root": "/data/docker"
}
```

如果文件原本已有其他配置项，请保留原内容，只新增或修改 `data-root` 字段。

5. 启动 Docker：

```bash
sudo systemctl start docker
```

6. 验证是否生效：

```bash
docker info | grep "Docker Root Dir"
```

如果输出是：

```text
Docker Root Dir: /data/docker
```

说明迁移成功。

可选清理：

确认新目录正常工作后，可以在确认无误的前提下删除旧目录内容，释放原磁盘空间：

```bash
sudo rm -rf /var/lib/docker/*
```

执行该命令前一定要先确认 `docker info` 已经指向新的 `data-root`，否则会误删当前正在使用的数据目录。

### Q: 我想换回以前的在线构建？

可以查看 git 历史，恢复旧版本的 Dockerfile。

---

## 🧭 故障排查速查表

### 现象：`docker-compose build cross-encoder` 失败

可能原因：

- Docker Desktop / Docker Engine 未正常启动
- 本地缓存目录不完整
- 强制 `--no-cache` 导致大文件重新拷贝，构建过程过长或中途中断

排查命令：

```bash
docker version
docker-compose build cross-encoder
```

处理建议：

- 先确认 `docker version` 同时出现 `Client` 和 `Server`
- 优先执行 `docker-compose build cross-encoder`，不要默认加 `--no-cache`
- 若怀疑缓存损坏，再使用 `--no-cache`

### 现象：`cross-encoder` 容器不断重启

可能原因：

- 模型目录不存在或关键模型文件缺失
- 服务进程启动后立即异常退出
- 镜像内容和当前代码/配置不一致

排查命令：

```bash
docker-compose ps cross-encoder
docker-compose logs --tail=200 cross-encoder
docker inspect rag-platform-cross-encoder-1 --format "{{.RestartCount}} {{.State.Status}}"
docker exec rag-platform-cross-encoder-1 sh -lc "ls -1 /app/local_model"
```

处理建议：

- 先确认 `/app/local_model` 是否存在
- 先确认 `RestartCount` 是否持续增长
- 如果模型文件缺失，重新执行 `python prepare_offline.py` 后再重新构建镜像

### 现象：容器一直是 `starting`

可能原因：

- 模型仍在加载，尚未完成启动
- 健康检查命令失败
- gRPC 端口尚未就绪

排查命令：

```bash
docker-compose ps cross-encoder
docker-compose logs --tail=200 cross-encoder
docker inspect rag-platform-cross-encoder-1 --format "{{range .State.Health.Log}}{{.ExitCode}} {{.Output}}{{println}}{{end}}"
```

处理建议：

- 如果日志中只有模型加载过程且没有报错，可以继续等待
- 如果健康检查日志报错，优先修复健康检查命令
- 如果 `RestartCount = 0` 且状态为 `running`，通常不是模型文件不存在问题

### 现象：日志里提示模型加载失败

可能原因：

- `MODEL_NAME` 指向的目录不对
- 模型目录缺少 `config.json`、`model.safetensors`、`tokenizer.json` 等关键文件
- 离线模型下载不完整

排查命令：

```bash
docker-compose logs --tail=200 cross-encoder
docker exec rag-platform-cross-encoder-1 sh -lc "ls -1 /app/local_model"
```

处理建议：

- 确认 `docker-compose.yml` 中 `MODEL_NAME` 为 `/app/local_model`
- 确认镜像内模型目录存在关键文件
- 必要时删除 `backend/services/cross-encoder/cache` 后重新预下载

### 现象：`COPY cache/pip_runtime_cache` 很慢

可能原因：

- 离线 wheel 本身体积大
- Docker Desktop 需要把数据写入自己的 WSL 虚拟磁盘
- 使用了 `--no-cache` 导致大层重新复制

排查命令：

```bash
docker-compose build cross-encoder
```

处理建议：

- 这是离线部署下的常见现象，优先接受首次慢构建
- 后续尽量复用缓存，不要频繁使用 `--no-cache`
- 如磁盘压力明显，参考文档中的 Docker 数据目录迁移步骤

### 现象：Docker Desktop 占满 C 盘

可能原因：

- 镜像层、构建缓存、WSL 虚拟磁盘默认存放在 C 盘

排查命令：

```powershell
docker system df
```

处理建议：

- 将 Docker Desktop 磁盘镜像迁移到 D 盘
- 清理无用镜像和缓存
- 避免反复全量重建大镜像

### 现象：`rag-server` 没有使用 `cross-encoder`

可能原因：

- `cross-encoder` 没有成功启动或不健康
- `rerank_server_address` 配错
- `enable_advanced_rerank` 未开启
- `rag-server` 调用超时后退化到 fallback reranker

排查命令：

```bash
docker-compose ps cross-encoder
docker-compose ps rag-server
docker-compose logs --tail=200 rag-server
```

处理建议：

- 确认 `cross-encoder` 状态为 `healthy`
- 确认 `backend/config.yaml` 中 `rerank_server_address: "cross-encoder:50051"`
- 确认 `enable_advanced_rerank: true`
- 如果有超时迹象，检查 `rerank_timeout_ms` 是否过小
