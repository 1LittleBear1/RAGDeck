package infrastructure

import (
	"sync"
	"testing"

	"interview-agents/internal/contexts/governance/domain"
)

// TestCompensationQueue 基础功能测试（迁移自旧 governance_test.go TestCompensationQueue）。
// 验证 Enqueue/Snapshot/Reset 行为与旧实现一致。
func TestCompensationQueue(t *testing.T) {
	q := NewCompensationQueue()

	q.Reset()

	task := q.Enqueue("audit", "trace-1", "req-1", "persist_failed", map[string]interface{}{
		"request_id": "req-1",
	})
	if task.ID == "" {
		t.Fatal("expected compensation task id")
	}
	if task.ID != "governance-comp-1" {
		t.Fatalf("unexpected task id: %s, want governance-comp-1", task.ID)
	}

	items := q.Snapshot()
	if len(items) != 1 {
		t.Fatalf("Snapshot len = %d, want 1", len(items))
	}
	if items[0].TraceID != "trace-1" || items[0].RequestID != "req-1" {
		t.Fatalf("unexpected compensation task: %+v", items[0])
	}

	q.Reset()
	if len(q.Snapshot()) != 0 {
		t.Fatal("expected empty snapshot after reset")
	}
}

// TestCompensationQueueCounterPreservedAcrossReset 验证 Reset 后 counter 归零。
func TestCompensationQueueCounterPreservedAcrossReset(t *testing.T) {
	q := NewCompensationQueue()
	q.Reset()

	_ = q.Enqueue("audit", "t1", "r1", "reason", nil)
	_ = q.Enqueue("audit", "t2", "r2", "reason", nil)
	if got := q.Snapshot(); len(got) != 2 {
		t.Fatalf("before reset: snapshot len = %d, want 2", len(got))
	}

	q.Reset()
	task := q.Enqueue("audit", "t3", "r3", "reason", nil)
	if task.ID != "governance-comp-1" {
		t.Fatalf("after reset: task id = %s, want governance-comp-1", task.ID)
	}
}

// TestCompensationQueue256Cap 验证队列上限 256 语义。
func TestCompensationQueue256Cap(t *testing.T) {
	q := NewCompensationQueue()
	q.Reset()

	for i := 0; i < 300; i++ {
		q.Enqueue("audit", "trace", "req", "reason", nil)
	}

	items := q.Snapshot()
	if len(items) != 256 {
		t.Fatalf("snapshot len = %d, want 256 (cap)", len(items))
	}
}

// TestCompensationQueueConcurrentEnqueue 并发入队测试。
// 迁移自旧 governance_test.go 的并发测试意图，使用独立实例避免单例污染。
// 注意：队列上限 256，并发总数须 <= 256 以验证全部入队。
func TestCompensationQueueConcurrentEnqueue(t *testing.T) {
	q := NewCompensationQueue()
	q.Reset()

	const goroutines = 10
	const perG = 20
	var wg sync.WaitGroup
	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		go func(gid int) {
			defer wg.Done()
			for j := 0; j < perG; j++ {
				q.Enqueue("audit", "trace", "req", "reason", map[string]interface{}{
					"gid": gid,
					"j":   j,
				})
			}
		}(i)
	}
	wg.Wait()

	items := q.Snapshot()
	want := goroutines * perG
	if len(items) != want {
		t.Fatalf("snapshot len = %d, want %d", len(items), want)
	}
}

// TestCompensationQueueConcurrentEnqueueSnapshotReset 混合并发操作。
func TestCompensationQueueConcurrentEnqueueSnapshotReset(t *testing.T) {
	q := NewCompensationQueue()
	q.Reset()

	const goroutines = 10
	var wg sync.WaitGroup
	wg.Add(goroutines * 2)
	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			q.Enqueue("audit", "t", "r", "reason", nil)
		}()
		go func() {
			defer wg.Done()
			_ = q.Snapshot()
		}()
	}
	wg.Wait()
}

// TestCompensationQueuePayloadClone 验证 Snapshot 返回的 payload 是深拷贝。
func TestCompensationQueuePayloadClone(t *testing.T) {
	q := NewCompensationQueue()
	q.Reset()

	payload := map[string]interface{}{"key": "value"}
	q.Enqueue("audit", "trace", "req", "reason", payload)

	items := q.Snapshot()
	if len(items) != 1 {
		t.Fatalf("snapshot len = %d, want 1", len(items))
	}
	// 修改返回的 payload，不影响队列内部
	items[0].Payload["key"] = "modified"

	items2 := q.Snapshot()
	if got := items2[0].Payload["key"]; got != "value" {
		t.Fatalf("payload not cloned: got %v, want value", got)
	}
}

// TestCompensationQueueReturnsDomainType 验证返回类型是 domain.CompensationTask。
func TestCompensationQueueReturnsDomainType(t *testing.T) {
	q := NewCompensationQueue()
	q.Reset()

	task := q.Enqueue("audit", "trace", "req", "reason", nil)
	var _ domain.CompensationTask = task

	items := q.Snapshot()
	for _, item := range items {
		var _ domain.CompensationTask = item
	}
}
