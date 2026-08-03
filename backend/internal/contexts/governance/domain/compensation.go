package domain

import "time"

// CompensationTask 治理补偿任务（纯领域类型，可变状态由 infrastructure 层持有）。
// 类型定义在 domain 层，可变状态由 infrastructure.CompensationQueue 管理。
type CompensationTask struct {
	ID        string                 `json:"id"`
	Scope     string                 `json:"scope"`
	TraceID   string                 `json:"trace_id"`
	RequestID string                 `json:"request_id"`
	Reason    string                 `json:"reason"`
	Payload   map[string]interface{} `json:"payload,omitempty"`
	CreatedAt time.Time              `json:"created_at"`
}
