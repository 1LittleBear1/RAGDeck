package ragqueue

import (
	"testing"
	"time"

	"github.com/panjf2000/ants/v2"
	"github.com/redis/go-redis/v9"
)

// TestShouldDeadLetterThreshold 验证死信队列投递次数阈值判断逻辑（REL-01）
func TestShouldDeadLetterThreshold(t *testing.T) {
	if maxDeliveryCount != 3 {
		t.Fatalf("默认死信阈值 maxDeliveryCount 应为 3，实际=%d", maxDeliveryCount)
	}

	tests := []struct {
		name          string
		deliveryCount int
		max           int
		want          bool
	}{
		{"低于阈值不进死信", 1, 3, false},
		{"等于阈值进死信", 3, 3, true},
		{"高于阈值进死信", 4, 3, true},
		{"零次不进死信", 0, 3, false},
		{"max<=0 回退默认阈值且达到", 3, 0, true},
		{"max<=0 回退默认阈值未达到", 2, 0, false},
		{"max 负数回退默认阈值", 2, -1, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := shouldDeadLetter(tt.deliveryCount, tt.max); got != tt.want {
				t.Fatalf("shouldDeadLetter(%d, %d) = %v, want %v", tt.deliveryCount, tt.max, got, tt.want)
			}
		})
	}
}

// TestDeadLetterStreamKeyConstant 验证死信队列 key 符合设计约定（REL-01）
func TestDeadLetterStreamKeyConstant(t *testing.T) {
	if deadLetterStreamKey != "rag:dlq" {
		t.Fatalf("死信队列 key 应为 rag:dlq，实际=%s", deadLetterStreamKey)
	}
}

// TestAntsPanicHandlerInvoked 验证 ants.WithPanicHandler 配置的回调在 task panic 时被调用（REL-06）。
// ragqueue 的 NewRedisStreamQueue 即采用该模式设置 PanicHandler。
func TestAntsPanicHandlerInvoked(t *testing.T) {
	panicked := make(chan interface{}, 1)
	pool, err := ants.NewPool(4, ants.WithPanicHandler(func(r interface{}) {
		panicked <- r
	}))
	if err != nil {
		t.Fatalf("创建 ants pool 失败: %v", err)
	}
	defer pool.Release()

	if err := pool.Submit(func() { panic("boom") }); err != nil {
		t.Fatalf("提交 panic task 失败: %v", err)
	}

	select {
	case r := <-panicked:
		if r != "boom" {
			t.Fatalf("PanicHandler 收到的 panic 值=%v, want boom", r)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("PanicHandler 未被调用，panic 未被恢复")
	}
}

// TestNewRedisStreamQueuePoolRecoversPanic 验证 NewRedisStreamQueue 创建的协程池在 task panic 时
// 不会崩溃且能继续执行后续任务（REL-06 PanicHandler 生效的集成验证）
func TestNewRedisStreamQueuePoolRecoversPanic(t *testing.T) {
	// 仅用于构造队列对象，不实际建立 Redis 连接；ants 协程池创建不依赖 Redis
	client := redis.NewClient(&redis.Options{Addr: "localhost:0"})
	q := NewRedisStreamQueue(client, "test-group", "test-consumer")
	defer func() {
		if err := q.Close(); err != nil {
			t.Fatalf("Close 失败: %v", err)
		}
	}()

	if q.pool == nil {
		t.Fatal("协程池未初始化")
	}

	// 提交一个会 panic 的任务，PanicHandler 应恢复 panic，进程不崩溃
	if err := q.pool.Submit(func() { panic("crash me") }); err != nil {
		t.Fatalf("提交 panic task 失败: %v", err)
	}

	// 提交正常任务，验证协程池在 panic 后仍可正常工作
	done := make(chan struct{}, 1)
	if err := q.pool.Submit(func() { done <- struct{}{} }); err != nil {
		t.Fatalf("提交正常 task 失败: %v", err)
	}

	select {
	case <-done:
		// 协程池在 panic 后仍正常执行后续任务，PanicHandler 生效
	case <-time.After(3 * time.Second):
		t.Fatalf("正常任务未执行，panic 可能未被恢复")
	}
}
