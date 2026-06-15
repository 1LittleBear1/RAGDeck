FROM python:3.10-slim

WORKDIR /app

# 复制本地预下载的缓存和依赖
# (需要先在本地执行 prepare_offline.py/.ps1 下载)
COPY requirements.txt .
COPY cache/pip_runtime_cache ./pip_runtime_cache
COPY cache/model ./local_model
COPY server.py .
COPY proto/rerank.proto ./proto/rerank.proto

# 使用本地缓存安装依赖（完全离线）
RUN pip install --no-cache-dir --no-index --find-links ./pip_runtime_cache -r requirements.txt

# 生成 gRPC Python 代码
RUN python -m grpc_tools.protoc -I./proto \
    --python_out=. \
    --grpc_python_out=. \
    proto/rerank.proto

# 直接加载本地离线模型目录
ENV MODEL_NAME=/app/local_model

EXPOSE 50051

CMD ["python", "server.py"]
