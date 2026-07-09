package infrastructure

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"interview-agents/internal/contexts/governance/domain"
)

// CompensationQueue 治理补偿队列（路径 A 实例化）。
// 可变状态（mu/counter/tasks）封装在 struct 内，通过构造函数创建实例，
// 不再使用包级裸全局变量。DefaultCompensationQueue() 提供单例供 handler 使用，
// 测试可用 NewCompensationQueue() 创建独立实例避免互相污染。
//
// 行为保持与旧 governance 包级全局实现一致：
//   - ID 生成规则：fmt.Sprintf("governance-comp-%d", counter)
//   - 队列上限 256，超出时截断保留最新的 256 条
//   - Snapshot 按 CreatedAt 倒序排序
type CompensationQueue struct {
	mu      sync.Mutex
	counter int
	tasks   []domain.CompensationTask
}

// NewCompensationQueue 创建一个独立的补偿队列实例（用于测试或自定义注入）。
func NewCompensationQueue() *CompensationQueue {
	return &CompensationQueue{}
}

// defaultCompensationQueue 包级单例，保留单例语义供 handler 共享。
// 可变状态封装在 struct 内，通过 DefaultCompensationQueue() 访问。
var defaultCompensationQueue = NewCompensationQueue()

// DefaultCompensationQueue 返回包级单例补偿队列，供 handler 直接调用。
func DefaultCompensationQueue() *CompensationQueue {
	return defaultCompensationQueue
}

// Enqueue 入队一条补偿任务，返回入队后的任务快照。
// ID 生成规则与旧 governance.EnqueueCompensation 一致：governance-comp-<counter>。
// 队列上限 256，超出时截断保留最新的 256 条。
func (q *CompensationQueue) Enqueue(scope, traceID, requestID, reason string, payload map[string]interface{}) domain.CompensationTask {
	q.mu.Lock()
	defer q.mu.Unlock()

	q.counter++
	task := domain.CompensationTask{
		ID:        fmt.Sprintf("governance-comp-%d", q.counter),
		Scope:     scope,
		TraceID:   traceID,
		RequestID: requestID,
		Reason:    reason,
		Payload:   clonePayload(payload),
		CreatedAt: time.Now().UTC(),
	}
	q.tasks = append([]domain.CompensationTask{task}, q.tasks...)
	if len(q.tasks) > 256 {
		q.tasks = q.tasks[:256]
	}
	return task
}

// Snapshot 返回当前补偿任务列表快照（按 CreatedAt 倒序）。
// 返回的切片是深拷贝，调用方修改不影响队列内部状态。
func (q *CompensationQueue) Snapshot() []domain.CompensationTask {
	q.mu.Lock()
	defer q.mu.Unlock()

	items := make([]domain.CompensationTask, 0, len(q.tasks))
	for _, item := range q.tasks {
		item.Payload = clonePayload(item.Payload)
		items = append(items, item)
	}
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].CreatedAt.After(items[j].CreatedAt)
	})
	return items
}

// Reset 清空补偿任务列表与计数器。
func (q *CompensationQueue) Reset() {
	q.mu.Lock()
	defer q.mu.Unlock()

	q.counter = 0
	q.tasks = nil
}

// clonePayload 深拷贝 payload map，避免调用方修改影响队列内部状态。
func clonePayload(payload map[string]interface{}) map[string]interface{} {
	if len(payload) == 0 {
		return nil
	}
	cloned := make(map[string]interface{}, len(payload))
	for key, value := range payload {
		cloned[key] = value
	}
	return cloned
}
