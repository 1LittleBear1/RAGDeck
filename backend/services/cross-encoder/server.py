import grpc
from concurrent import futures
import time
import os
from sentence_transformers import CrossEncoder

import rerank_pb2
import rerank_pb2_grpc

class RerankerService(rerank_pb2_grpc.RerankerServicer):
    def __init__(self):
        model_name = os.getenv("MODEL_NAME", "BAAI/bge-reranker-base")
        print(f"Loading model: {model_name}")
        self.model = CrossEncoder(model_name)
        print("Model loaded!")

    def Rerank(self, request, context):
        query = request.query
        documents = [doc.text for doc in request.documents]

        if not documents:
            return rerank_pb2.RerankResponse(results=[])

        # 构建 (query, document) pair
        pairs = [[query, doc] for doc in documents]

        # 预测分数
        scores = self.model.predict(pairs)

        # 构建响应
        results = []
        for i, doc in enumerate(request.documents):
            results.append(rerank_pb2.ScoredDocument(
                id=doc.id,
                text=doc.text,
                score=float(scores[i])
            ))

        return rerank_pb2.RerankResponse(results=results)

def serve():
    port = os.getenv("PORT", "50051")
    server = grpc.server(futures.ThreadPoolExecutor(max_workers=10))
    rerank_pb2_grpc.add_RerankerServicer_to_server(RerankerService(), server)
    server.add_insecure_port(f"[::]:{port}")
    server.start()
    print(f"Server started on port {port}")
    server.wait_for_termination()

if __name__ == "__main__":
    serve()