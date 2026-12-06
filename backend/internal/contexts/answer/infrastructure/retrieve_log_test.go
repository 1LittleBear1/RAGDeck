package infrastructure

import (
	"encoding/json"
	"testing"
	"time"

	authpkg "interview-agents/internal/auth"
	answerapp "interview-agents/internal/contexts/answer/application"
	retrievalapp "interview-agents/internal/contexts/retrieval/application"
	retrievaldomain "interview-agents/internal/contexts/retrieval/domain"
	"interview-agents/internal/model"
)

// TestBuildAnswerRetrieveLogPopulatesTraceAndRefusal 验证问答检索日志正确记录 request_id、调试追踪和拒答状态。
func TestBuildAnswerRetrieveLogPopulatesTraceAndRefusal(t *testing.T) {
	t.Parallel()

	profile, err := retrievaldomain.ResolveStrategyProfile("strict_policy")
	if err != nil {
		t.Fatalf("解析策略包失败: %v", err)
	}
	req := answerapp.Request{
		RequestID: "req-chat-trace-001",
		Query:     "航拍无人机签收后多少天内可以退货？",
		KBIDs:     []uint64{6, 7},
		Profile:   profile,
	}
	identity := &authpkg.Identity{
		TenantID: 1,
		UserID:   2,
		AuthType: authpkg.AuthTypeJWT,
	}
	result := &retrievalapp.SearchResult{
		Metrics: retrievalapp.SearchMetrics{
			Strategy:      "hybrid_rrf",
			FinalQuery:    req.Query,
			DenseHits:     24,
			SparseHits:    18,
			CandidateTopK: 30,
			FinalTopK:     6,
			RerankMs:      180,
			RerankModel:   "BAAI/bge-reranker-v2-m3",
		},
		Debug: &retrievalapp.DebugTrace{},
	}
	citations := []answerapp.Citation{
		{KBID: 7, DocumentID: 40, FileName: "大疆官方商城退换货与售后服务政策.md", ChunkID: "chunk-1", Content: "签收次日起 7 天内可申请退货"},
	}

	entry := buildAnswerRetrieveLog(
		req,
		identity,
		"kb_collection_1",
		true,
		result,
		citations,
		retrievalapp.EvidenceGateOutcome{Result: "pass"},
		420*time.Millisecond,
	)

	if entry.RequestID != req.RequestID || entry.TenantID != 1 || entry.UserID != 2 {
		t.Fatalf("基础身份字段不匹配: %+v", entry)
	}
	if entry.KBIDs != "6,7" || entry.SourceAPI != "knowledge_answer" || entry.ResultStatus != model.RetrieveResultStatusSuccess {
		t.Fatalf("知识库或结果状态不匹配: %+v", entry)
	}
	if entry.EvidenceGateResult != "pass" || entry.FinalCount != 1 {
		t.Fatalf("证据门禁或命中数不匹配: %+v", entry)
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(entry.DebugTrace), &decoded); err != nil {
		t.Fatalf("DebugTrace 应为合法 JSON，实际失败: %v", err)
	}
	if decoded["request_id"] != req.RequestID {
		t.Fatalf("DebugTrace request_id = %v, want %s", decoded["request_id"], req.RequestID)
	}
}
