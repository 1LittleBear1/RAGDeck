package retrieval

import (
	"context"
	"testing"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/assert"
)

func TestCrossEncoderReranker(t *testing.T) {
	// 注意：这个测试需要 Cross-Encoder 服务运行
	// 如果只是测试代码逻辑，可以 mock client

	// 创建重排器（测试环境可以 disable）
	reranker, err := NewCrossEncoderReranker(
		"localhost:50051",
		"test-model",
		20,
		5*time.Second,
		false, // disable，测试降级逻辑
	)
	assert.NoError(t, err)

	// 测试数据
	query := "什么是 RAG？"
	chunks := []*schema.Document{
		{ID: "1", Content: "这是一段无关的文字"},
		{ID: "2", Content: "RAG 是检索增强生成技术"},
	}

	// 测试（因为 disabled，会走 Jaccard）
	result, err := reranker.Rerank(context.Background(), query, chunks)
	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Equal(t, 2, len(result.Documents))
	assert.True(t, result.Fallback) // 因为 disabled，会 fallback 到 Jaccard
}
