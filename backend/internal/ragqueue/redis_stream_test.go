package ragqueue

import (
	"context"
	"errors"
	"github.com/alicebob/miniredis/v2"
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

func TestStreamRecovery(t *testing.T) {
	for _, name := range []string{"提交失败", "重新投递", "死信", "死信写入失败", "处理失败"} {
		t.Run(name, func(t *testing.T) {
			server := miniredis.RunT(t)
			now := time.Now()
			server.SetTime(now)
			client := redis.NewClient(&redis.Options{Addr: server.Addr()})
			q := NewRedisStreamQueue(client, "g", "worker")
			t.Cleanup(func() {
				if err := q.Close(); err != nil {
					t.Error(err)
				}
				if err := client.Close(); err != nil {
					t.Error(err)
				}
			})
			ctx := context.Background()
			stream := q.streamKeys()[0]
			if err := q.createConsumerGroup(ctx, stream); err != nil {
				t.Fatal(err)
			}
			if err := q.Publish(ctx, &Message{Type: MessageTypeKnowledgeIngest, Payload: map[string]any{"key": "value"}}); err != nil {
				t.Fatal(err)
			}
			batch, err := client.XReadGroup(ctx, &redis.XReadGroupArgs{Group: "g", Consumer: "old", Streams: []string{stream, ">"}, Count: 1}).Result()
			if err != nil {
				t.Fatal(err)
			}
			msg := batch[0].Messages[0]
			ran := make(chan bool, 1)
			q.handlers = []MessageHandler{func(ctx context.Context, m *Message) error {
				ran <- true
				if name == "处理失败" {
					return errors.New("未落库")
				}
				return nil
			}}
			want := int64(1)
			if name == "提交失败" {
				q.pool.Release()
				q.dispatch(ctx, stream, msg)
			} else {
				if name == "死信" || name == "死信写入失败" {
					for i := 0; i < 2; i++ {
						if err := client.XClaim(ctx, &redis.XClaimArgs{Stream: stream, Group: "g", Consumer: "old", Messages: []string{msg.ID}}).Err(); err != nil {
							t.Fatal(err)
						}
					}
				}
				if name == "死信写入失败" {
					if err := client.Set(ctx, deadLetterStreamKey, "占用", 0).Err(); err != nil {
						t.Fatal(err)
					}
				}
				server.SetTime(now.Add(time.Hour))
				err := q.recoverPending(ctx, stream)
				if (err != nil) != (name == "死信写入失败") {
					t.Fatal(err)
				}
				switch name {
				case "死信":
					dlq, e := client.XRange(ctx, deadLetterStreamKey, "-", "+").Result()
					if e != nil || len(dlq) != 1 {
						t.Fatal(dlq, e)
					}
					f := dlq[0].Values
					if f["stream"] != stream || f["msg_id"] != msg.ID || f["delivery_count"] != "3" || f["payload"] != msg.Values["payload"] || f["reason"] == "" {
						t.Fatal(f)
					}
					want = 0
				case "重新投递", "处理失败":
					select {
					case <-ran:
					case <-time.After(2 * time.Second):
						t.Fatal("未重新投递")
					}
					if name == "重新投递" {
						want = 0
					}
				}
			}
			deadline := time.Now().Add(time.Second)
			for {
				pending, e := client.XPending(ctx, stream, "g").Result()
				if e != nil {
					t.Fatal(e)
				}
				if pending.Count == want {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("PEL=%d want=%d", pending.Count, want)
				}
				time.Sleep(time.Millisecond)
			}
		})
	}
}

func TestRetentionPreservesUnreadAndPending(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx := context.Background()
	if err := client.XGroupCreateMkStream(ctx, "s", "g", "0").Err(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		if err := client.XAdd(ctx, &redis.XAddArgs{Stream: "s", Values: map[string]any{"k": "v"}}).Err(); err != nil {
			t.Fatal(err)
		}
	}
	batch, err := client.XReadGroup(ctx, &redis.XReadGroupArgs{Group: "g", Consumer: "test", Streams: []string{"s", ">"}, Count: 1}).Result()
	if err != nil {
		t.Fatal(err)
	}
	if err := trimAcknowledged.Run(ctx, client, []string{"s"}, 2).Err(); err != nil {
		t.Fatal(err)
	}
	rows, err := client.XRange(ctx, "s", "-", "+").Result()
	if err != nil || len(rows) != 5 || rows[0].ID != batch[0].Messages[0].ID {
		t.Fatal(rows, err)
	}
}
