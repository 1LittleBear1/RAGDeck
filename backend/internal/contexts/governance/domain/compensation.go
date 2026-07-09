package domain

import "time"

// CompensationTask 治理补偿任务（纯领域类型，可变状态由 infrastructure 层持有）。
// Wave 2a：类型定义迁入 domain；可变全局状态（compensationTasks/compensationCounter/compensationMu）
// 与 Enqueue/Snapshot/Reset 函数仍保留在 internal/rag/governance，由 Wave 2b 迁移到 infrastructure。
type CompensationTask struct {
	ID        string                 `json:"id"`
	Scope     string                 `json:"scope"`
	TraceID   string                 `json:"trace_id"`
	RequestID string                 `json:"request_id"`
	Reason    string                 `json:"reason"`
	Payload   map[string]interface{} `json:"payload,omitempty"`
	CreatedAt time.Time              `json:"created_at"`
}
