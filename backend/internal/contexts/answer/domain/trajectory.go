package domain

import (
	"encoding/json"
	"errors"
	"time"
)

type TokenUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
	CachedTokens     int `json:"cached_tokens"`
}

func (u TokenUsage) CacheHitRatio() float64 {
	if u.PromptTokens <= 0 {
		return 0
	}
	return float64(min(max(0, u.CachedTokens), u.PromptTokens)) / float64(u.PromptTokens)
}

type TrajectoryStep struct {
	Phase     string `json:"phase"`
	Action    string `json:"action,omitempty"`
	Summary   string `json:"summary,omitempty"`
	Added     int    `json:"added_candidates"`
	LatencyMs int64  `json:"latency_ms"`
}
type TrajectoryCitation struct {
	KBID       uint64 `json:"kb_id"`
	DocumentID uint64 `json:"document_id"`
	ChunkID    string `json:"chunk_id"`
	ChunkIndex int    `json:"chunk_index"`
}
type AnswerTrajectory struct {
	TenantID              uint64          `json:"tenant_id"`
	UserID                uint64          `json:"user_id"`
	RequestID             string          `json:"request_id"`
	MessageID             string          `json:"message_id"`
	ConversationID        string          `json:"conversation_id"`
	KBIDs                 []uint64        `json:"kb_ids"`
	StrategyProfile       string          `json:"strategy_profile"`
	RequestedMode         string          `json:"requested_mode"`
	EffectiveMode         string          `json:"effective_mode"`
	QueryPreview          string          `json:"query_preview"`
	AnswerStatus          string          `json:"answer_status"`
	FinishReason          string          `json:"finish_reason"`
	StopReason            string          `json:"stop_reason"`
	RetrievalMs           int64           `json:"retrieval_ms"`
	GenerationMs          int64           `json:"generation_ms"`
	TotalMs               int64           `json:"total_ms"`
	Usage                 TokenUsage      `json:"usage"`
	CacheHitRatio         float64         `json:"cache_hit_ratio"`
	StaticPrefixEstTokens int             `json:"static_prefix_est_tokens"`
	Steps                 json.RawMessage `json:"steps,omitempty"`
	Citations             json.RawMessage `json:"citations,omitempty"`
	ErrorCode             string          `json:"error_code,omitempty"`
	CreatedAt             time.Time       `json:"created_at"`
}

// CompactTrajectory 先去掉摘要，再缩短引用列表，最后保留首末阶段。
func CompactTrajectory(t AnswerTrajectory, maxBytes int) (string, string, error) {
	var steps []TrajectoryStep
	var refs []TrajectoryCitation
	if len(t.Steps) > 0 {
		if err := json.Unmarshal(t.Steps, &steps); err != nil {
			return "", "", err
		}
	}
	if len(t.Citations) > 0 {
		if err := json.Unmarshal(t.Citations, &refs); err != nil {
			return "", "", err
		}
	}
	if steps == nil {
		steps = []TrajectoryStep{}
	}
	if refs == nil {
		refs = []TrajectoryCitation{}
	}
	for pass := 0; ; pass++ {
		s, err := json.Marshal(steps)
		if err != nil {
			return "", "", err
		}
		c, err := json.Marshal(refs)
		if err != nil {
			return "", "", err
		}
		if len(s)+len(c) <= maxBytes {
			return string(s), string(c), nil
		}
		switch {
		case pass == 0:
			for i := range steps {
				steps[i].Summary = ""
			}
		case len(refs) > 0:
			refs = refs[:len(refs)/2]
		case len(steps) > 1:
			n := len(steps) / 2
			steps[n-1] = steps[len(steps)-1]
			steps = steps[:n]
		case len(steps) == 1:
			steps = steps[:0]
		default:
			return "", "", errors.New("轨迹预算不足以容纳空数组")
		}
	}
}
