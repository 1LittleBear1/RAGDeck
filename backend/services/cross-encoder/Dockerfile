FROM python:3.10-slim

WORKDIR /app

COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt

COPY . .

# 生成 gRPC Python 代码
RUN python -m grpc_tools.protoc -I./proto \
    --python_out=. \
    --grpc_python_out=. \
    proto/rerank.proto

# 预下载模型（避免启动时下载）
RUN python -c "from sentence_transformers import CrossEncoder; CrossEncoder('BAAI/bge-reranker-base')"

EXPOSE 50051

CMD ["python", "server.py"]