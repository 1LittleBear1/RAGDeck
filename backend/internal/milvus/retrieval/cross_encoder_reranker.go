package retrieval

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/cloudwego/eino/schema"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	/*
		    2026-06-09 edit by allen：
			在backend文件夹中的go.mod中的第一行已有module interview-agents，
			说明在 backend 目录下的所有包导入时，应直接以 interview-agents 为开头。
			而不应包含backend/物理目录名
	*/
	metrics "interview-agents/internal/observability/metrics"
	pb "interview-agents/services/cross-encoder/proto"
)

// 20260609 edit by allen：与reranker.go的Rerank的返回数据类型保持一致，都为&RerankResult，设置针对CrossEncoder的默认值
const (
	DefaultRerankModelCrossEncoderV1   = "cross-encoder-v1"
	DefaultRerankVersionCrossEncoderV1 = "cross-encoder-v1"
)

// CrossEncoderReranker Cross-Encoder 重排器
type CrossEncoderReranker struct {
	client    pb.RerankerClient
	modelName string
	topN      int
	timeout   time.Duration
	enabled   bool
	// 降级用的 Jaccard 重排器
	fallback *JaccardReranker
}

func (r *CrossEncoderReranker) actualModelName() string {
	return DefaultRerankModelCrossEncoderV1
}

func (r *CrossEncoderReranker) actualModelVersion() string {
	return DefaultRerankVersionCrossEncoderV1
}

// NewCrossEncoderReranker 创建 Cross-Encoder 重排器
func NewCrossEncoderReranker(addr string, modelName string, topN int, timeout time.Duration, enabled bool) (*CrossEncoderReranker, error) {
	// conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	//20260609 edit by allen：调整为使用grpc.NewClient，原函数为grpc.Dial
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}

	name := modelName
	if name == "" {
		name = DefaultRerankModelCrossEncoderV1
	}

	return &CrossEncoderReranker{
		client:    pb.NewRerankerClient(conn),
		modelName: name,
		topN:      topN,
		timeout:   timeout,
		enabled:   enabled,
		//20260609 edit by allen：设置参数为nil，说明使用默认值，避免报错
		fallback: NewJaccardReranker(nil),
	}, nil
}

// Rerank 重排序
/*
 20260609 edit by allen：因该方法的降级使用reranker.go的Rerank方法
 ,故参照reranker.go的Rerank方法的参数设置，调整为
 func (r *ConfigurableReranker) Rerank(ctx context.Context, query string, docs []*schema.Document) (*RerankResult, error)
*/
func (r *CrossEncoderReranker) Rerank(ctx context.Context, query string, chunks []*schema.Document) (*RerankResult, error) {
	if !r.enabled {
		result, err := r.fallback.Rerank(ctx, query, chunks)
		if err != nil {
			return nil, err
		}
		result.Fallback = true
		if result.Reason == "" {
			result.Reason = "cross-encoder-disabled"
		}
		return result, nil
	}

	start := time.Now()
	if len(chunks) == 0 {
		// 20260609 edit by allen：如果输入的文档为空，直接返回空结果
		return &RerankResult{
			Documents:  chunks,
			Model:      r.actualModelName(),
			Version:    r.actualModelVersion(),
			Latency:    time.Since(start),
			CandidateN: 0,
		}, nil
	}

	// 记录原始顺序
	preRanks := make(map[string]int, len(chunks))
	for idx, doc := range chunks {
		if doc != nil {
			preRanks[doc.ID] = idx + 1
		}
	}

	// 只重排前 TopN
	candidates := chunks
	if len(candidates) > r.topN {
		candidates = candidates[:r.topN]
	}

	// 构建请求
	pbDocs := make([]*pb.Document, len(candidates))
	for i, chunk := range candidates {
		pbDocs[i] = &pb.Document{
			Id:   chunk.ID,
			Text: chunk.Content,
		}
	}

	reqCtx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	// 调用 Cross-Encoder 服务
	resp, err := r.client.Rerank(reqCtx, &pb.RerankRequest{
		Query:     query,
		Documents: pbDocs,
	})

	if err != nil {
		// 降级到 Jaccard
		fmt.Printf("Cross-Encoder error: %v, fallback to Jaccard\n", err)
		metrics.RerankFallback.Inc()
		result, fallbackErr := r.fallback.Rerank(ctx, query, chunks)
		if fallbackErr != nil {
			return nil, fmt.Errorf("cross-encoder failed: %w; fallback failed: %v", err, fallbackErr)
		}
		result.Fallback = true
		result.Reason = classifyRerankFallbackReason(reqCtx, err)
		return result, nil
	}

	// 重新排序
	scoreMap := make(map[string]float64)
	for _, res := range resp.Results {
		scoreMap[res.Id] = float64(res.Score)
	}

	// 按照 Cross-Encoder 分数排序
	sorted := make([]*schema.Document, len(candidates))
	copy(sorted, candidates)

	sort.Slice(sorted, func(i, j int) bool {
		return scoreMap[sorted[i].ID] > scoreMap[sorted[j].ID]
	})

	latency := time.Since(start)
	postRanks := make(map[string]int, len(sorted))
	for i, doc := range sorted {
		rank := i + 1
		postRanks[doc.ID] = rank
		// 标注实际执行的重排版本，避免把配置项误记为执行模型。
		annotateRerankMetadata(doc, scoreMap[doc.ID], r.actualModelVersion(), latency.Milliseconds(), preRanks[doc.ID], rank)
	}

	metrics.RerankSuccess.Inc()
	metrics.RerankLatency.Observe(latency.Seconds())

	// 20260609 edit by allen：返回 &RerankResult 数据类型的结果
	return &RerankResult{
		Documents:  sorted,
		Model:      r.actualModelName(),
		Version:    r.actualModelVersion(),
		Latency:    latency,
		Fallback:   false,
		CandidateN: len(chunks),
		PreRanks:   preRanks,
		PostRanks:  postRanks,
	}, nil
}
