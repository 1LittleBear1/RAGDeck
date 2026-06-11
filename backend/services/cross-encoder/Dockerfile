FROM python:3.10-slim

WORKDIR /app

# 使用 Hugging Face 镜像源（解决国内网络连接问题）
# hf-mirror.com 是官方认可的中国镜像
ENV HF_ENDPOINT=https://hf-mirror.com
# 增加 HuggingFace Hub 下载超时（默认太短，容易失败）
ENV HF_HUB_DOWNLOAD_TIMEOUT=300

# 使用国内 pip 镜像源 + 增加超时时间
COPY requirements.txt .
RUN pip install --no-cache-dir -i https://mirrors.aliyun.com/pypi/simple/ --trusted-host mirrors.aliyun.com --timeout 120 -r requirements.txt

COPY . .

# 生成 gRPC Python 代码
RUN python -m grpc_tools.protoc -I./proto \
    --python_out=. \
    --grpc_python_out=. \
    proto/rerank.proto

# 预下载模型（避免启动时下载）
# 使用环境变量 HF_ENDPOINT 指向镜像源
RUN python -c "from sentence_transformers import CrossEncoder; CrossEncoder('BAAI/bge-reranker-base')"

EXPOSE 50051

CMD ["python", "server.py"]