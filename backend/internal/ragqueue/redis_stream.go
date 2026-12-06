package ragqueue

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"interview-agents/internal/observability/metrics"

	"github.com/panjf2000/ants/v2"
	"github.com/redis/go-redis/v9"
)

// RedisStreamQueue implements queueing on Redis Stream with a RAG-only stream set.
type RedisStreamQueue struct {
	client         *redis.Client
	mu             sync.RWMutex
	handlers       []MessageHandler
	done           chan struct{}
	pool           *ants.Pool
	consumerGroup  string
	consumerName   string
	pendingMinIdle time.Duration
}

func streamPendingIdle() time.Duration {
	idle := time.Minute
	if raw := os.Getenv("RAG_STREAM_PENDING_MIN_IDLE"); raw != "" {
		parsed, e := time.ParseDuration(raw)
		if e != nil || parsed < time.Millisecond*3 {
			log.Printf("无效的 PEL 空闲阈值 %q，使用 %s", raw, idle)
		} else {
			idle = parsed
		}
	}
	return idle
}

func NewRedisStreamQueue(client *redis.Client, consumerGroup, consumerName string) *RedisStreamQueue {
	if client == nil {
		log.Fatal("Redis client cannot be nil")
	}
	if consumerGroup == "" {
		consumerGroup = "rag-consumer-group"
	}
	if consumerName == "" {
		consumerName = fmt.Sprintf("rag-consumer-%d", time.Now().UnixNano())
	}

	pool, err := ants.NewPool(1000, ants.WithNonblocking(true))
	if err != nil {
		log.Fatalf("Failed to create goroutine pool: %v", err)
	}

	return &RedisStreamQueue{
		client:         client,
		pendingMinIdle: streamPendingIdle(),
		done:           make(chan struct{}),
		pool:           pool,
		consumerGroup:  consumerGroup,
		consumerName:   consumerName,
	}
}

func (q *RedisStreamQueue) Publish(ctx context.Context, message *Message) error {
	payloadJSON, err := json.Marshal(message.Payload)
	if err != nil {
		return fmt.Errorf("failed to marshal message payload: %w", err)
	}

	streamKey := streamKeyForType(message.Type)
	values := map[string]interface{}{
		"type":      string(message.Type),
		"payload":   string(payloadJSON),
		"timestamp": time.Now().Unix(),
	}

	result := q.client.XAdd(ctx, &redis.XAddArgs{
		Stream: streamKey,
		Values: values,
	})
	if err := result.Err(); err != nil {
		return fmt.Errorf("failed to add message to stream: %w", err)
	}

	log.Printf("[RAG RedisStream] Message published to %s with ID: %s", streamKey, result.Val())
	return nil
}

func (q *RedisStreamQueue) Subscribe(ctx context.Context, handler MessageHandler) error {
	q.mu.Lock()
	q.handlers = append(q.handlers, handler)
	q.mu.Unlock()

	streams := q.streamKeys()
	log.Printf("[RAG RedisStream] Consumer %s subscribing to streams: %v", q.consumerName, streams)

	for _, stream := range streams {
		if err := q.createConsumerGroup(ctx, stream); err != nil {
			log.Printf("[RAG RedisStream] Warning: failed to create consumer group for %s: %v", stream, err)
		}
	}

	log.Printf("[RAG RedisStream] Consumer groups initialized")
	return q.readMessages(ctx, streams)
}

func (q *RedisStreamQueue) createConsumerGroup(ctx context.Context, stream string) error {
	err := q.client.XGroupCreateMkStream(ctx, stream, q.consumerGroup, "0").Err()
	if err != nil {
		if strings.Contains(err.Error(), "BUSYGROUP") {
			return nil
		}
		return err
	}
	return nil
}

func (q *RedisStreamQueue) readMessages(ctx context.Context, streams []string) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-q.done:
			return nil
		default:
		}

		streamArgs := make([]string, 0, len(streams)*2)
		streamArgs = append(streamArgs, streams...)
		for range streams {
			streamArgs = append(streamArgs, ">")
		}

		result, err := q.client.XReadGroup(ctx, &redis.XReadGroupArgs{
			Group:    q.consumerGroup,
			Consumer: q.consumerName,
			Streams:  streamArgs,
			Count:    10,
			Block:    1 * time.Second,
			NoAck:    false,
		}).Result()
		if err != nil {
			if err == redis.Nil {
				continue
			}

			errMsg := err.Error()
			if containsAny(errMsg, "NOGROUP", "Invalid stream ID", "stream not found") {
				time.Sleep(2 * time.Second)
				continue
			}

			log.Printf("[RAG RedisStream] Error reading messages: %v", err)
			time.Sleep(1 * time.Second)
			continue
		}

		for _, stream := range result {
			for _, msg := range stream.Messages {
				q.dispatch(ctx, stream.Stream, msg)
			}
		}
	}
}

func (q *RedisStreamQueue) StartMetricsReporter(ctx context.Context) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	q.reportBacklogMetrics(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-q.done:
			return
		case <-ticker.C:
			q.reportBacklogMetrics(ctx)
		}
	}
}

func (q *RedisStreamQueue) reportBacklogMetrics(ctx context.Context) {
	for _, stream := range q.streamKeys() {
		messageType := streamTypeFromKey(stream)
		groups, err := q.client.XInfoGroups(ctx, stream).Result()
		if err != nil {
			metrics.SetConsumerBacklog("redis_stream", stream, q.consumerGroup, messageType, 0, 0, -1)
			continue
		}

		var target *redis.XInfoGroup
		for i := range groups {
			if groups[i].Name == q.consumerGroup {
				target = &groups[i]
				break
			}
		}
		if target == nil {
			metrics.SetConsumerBacklog("redis_stream", stream, q.consumerGroup, messageType, 0, 0, -1)
			continue
		}

		lag := target.Lag
		backlog := target.Pending
		if lag > 0 {
			backlog += lag
		}
		metrics.SetConsumerBacklog("redis_stream", stream, q.consumerGroup, messageType, backlog, target.Pending, lag)
	}
}

func (q *RedisStreamQueue) Close() error {
	close(q.done)
	q.pool.Release()
	return nil
}

func (q *RedisStreamQueue) streamKeys() []string {
	return []string{streamKeyForType(MessageTypeKnowledgeIngest)}
}

func streamKeyForType(messageType MessageType) string {
	// Keep the legacy stream key for backward compatibility with existing data and tooling.
	return fmt.Sprintf("interview:stream:%s", messageType)
}

func streamTypeFromKey(stream string) string {
	stream = strings.TrimSpace(stream)
	if stream == "" {
		return "unknown"
	}
	idx := strings.LastIndex(stream, ":")
	if idx < 0 || idx >= len(stream)-1 {
		return stream
	}
	return stream[idx+1:]
}

func (q *RedisStreamQueue) ackMessage(ctx context.Context, stream, messageID string) {
	err := ackOwned.Run(ctx, q.client, []string{stream}, q.consumerGroup, messageID, q.consumerName).Err()
	if err != nil {
		log.Printf("[RAG RedisStream] Failed to ACK message %s: %v", messageID, err)
	}
}

func containsAny(s string, substrs ...string) bool {
	for _, substr := range substrs {
		if strings.Contains(s, substr) {
			return true
		}
	}
	return false
}

// maxDeliveryCount 是 REL-01 定义的死信队列投递次数阈值。
// 消息投递次数达到该阈值后进入死信队列，不再重试。默认值 3。
const maxDeliveryCount = 3

// deadLetterStreamKey 是 REL-01 定义的死信队列 Redis Stream key。
// 超过投递阈值的消息将被转入该 stream 供后续人工干预或补偿。
const deadLetterStreamKey = "rag:dlq"

// shouldDeadLetter 判断消息是否应进入死信队列（REL-01）。
// deliveryCount 为当前已投递次数，max 为阈值（<=0 时回退到默认 maxDeliveryCount）。
// 当 deliveryCount >= 有效阈值时返回 true。
func shouldDeadLetter(deliveryCount, max int) bool {
	threshold := max
	if threshold <= 0 {
		// max 非法时回退到默认阈值，确保配置缺失仍能生效
		threshold = maxDeliveryCount
	}
	return deliveryCount >= threshold
}

// 只有当前 PEL 所有者能确认或续期，避免延迟完成的 Worker 误确认新投递。
var ackOwned = redis.NewScript(`
local p=redis.call('XPENDING',KEYS[1],ARGV[1],ARGV[2],ARGV[2],1)
if #p==1 and p[1][2]==ARGV[3] then return redis.call('XACK',KEYS[1],ARGV[1],ARGV[2]) end
return 0`)
var refreshOwned = redis.NewScript(`
local p=redis.call('XPENDING',KEYS[1],ARGV[1],ARGV[2],ARGV[2],1)
if #p==1 and p[1][2]==ARGV[3] then
 redis.call('XCLAIM',KEYS[1],ARGV[1],ARGV[3],0,ARGV[2],'JUSTID')
 return 1
end
return 0`)

func (q *RedisStreamQueue) dispatch(ctx context.Context, stream string, msg redis.XMessage) {
	q.mu.RLock()
	handlers := append([]MessageHandler(nil), q.handlers...)
	q.mu.RUnlock()
	if len(handlers) == 0 {
		return
	}
	err := q.pool.Submit(func() {
		work, cancel := context.WithCancel(ctx)
		defer cancel()
		go q.refreshDelivery(work, cancel, stream, msg.ID)
		kind, ok := msg.Values["type"].(string)
		raw, valid := msg.Values["payload"].(string)
		if !ok || !valid || MessageType(kind) != MessageTypeKnowledgeIngest {
			log.Printf("无效的入库消息 stream=%s id=%s", stream, msg.ID)
			return
		}
		var payload map[string]any
		if err := decodePayload([]byte(raw), &payload); err != nil {
			log.Printf("解析入库消息失败 id=%s err=%v", msg.ID, err)
			return
		}
		for _, handler := range handlers {
			if err := handler(work, &Message{Type: MessageType(kind), Payload: payload}); err != nil {
				log.Printf("消费失败，保留 PEL id=%s err=%v", msg.ID, err)
				return
			}
		}
		if work.Err() == nil {
			q.ackMessage(work, stream, msg.ID)
		}
	})
	if err != nil {
		log.Printf("提交协程池失败，保留 PEL id=%s err=%v", msg.ID, err)
		select {
		case <-ctx.Done():
		case <-q.done:
		case <-time.After(50 * time.Millisecond):
		}
	}
}
func (q *RedisStreamQueue) refreshDelivery(ctx context.Context, cancel context.CancelFunc, stream, id string) {
	ticker := time.NewTicker(q.pendingMinIdle / 3)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-q.done:
			cancel()
			return
		case <-ticker.C:
			n, err := refreshOwned.Run(ctx, q.client, []string{stream}, q.consumerGroup, id, q.consumerName).Int()
			if err != nil || n != 1 {
				cancel()
				return
			}
		}
	}
}

func (q *RedisStreamQueue) StartPendingRecovery(ctx context.Context) {
	ticker := time.NewTicker(q.pendingMinIdle / 2)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-q.done:
			return
		case <-ticker.C:
			if IsKnowledgeIngestPaused() {
				continue
			}
			for _, stream := range q.streamKeys() {
				if err := q.recoverPending(ctx, stream); err != nil {
					log.Printf("恢复 PEL 失败 stream=%s err=%v", stream, err)
				}
				if err := trimAcknowledged.Run(ctx, q.client, []string{stream}, 10000).Err(); err != nil {
					log.Printf("裁剪已确认消息失败 stream=%s err=%v", stream, err)
				}
			}
		}
	}
}
func (q *RedisStreamQueue) recoverPending(ctx context.Context, stream string) error {
	start := "-"
	for {
		entries, err := q.client.XPendingExt(ctx, &redis.XPendingExtArgs{
			Stream: stream,
			Group:  q.consumerGroup,
			Idle:   q.pendingMinIdle,
			Start:  start,
			End:    "+",
			Count:  100,
		}).Result()
		if err != nil {
			return err
		}
		for _, p := range entries {
			if shouldDeadLetter(int(p.RetryCount), maxDeliveryCount) {
				if err := q.moveToDeadLetter(ctx, stream, p); err != nil {
					return err
				}
			} else {
				msgs, err := q.client.XClaim(ctx, &redis.XClaimArgs{Stream: stream, Group: q.consumerGroup, Consumer: q.consumerName, MinIdle: q.pendingMinIdle, Messages: []string{p.ID}}).Result()
				if err != nil {
					return err
				}
				for _, msg := range msgs {
					q.dispatch(ctx, stream, msg)
				}
			}
		}
		if len(entries) < 100 {
			return nil
		}
		start = "(" + entries[len(entries)-1].ID
	}
}

// 在 Redis 内重新核对空闲时间和投递次数；死信写入成功后才确认原消息。
var deadLetterScript = redis.NewScript(`
local p=redis.call('XPENDING',KEYS[1],ARGV[1],ARGV[2],ARGV[2],1)
if #p==0 or p[1][3]<tonumber(ARGV[3]) or p[1][4]<tonumber(ARGV[4]) then return 0 end
local rows=redis.call('XRANGE',KEYS[1],ARGV[2],ARGV[2])
local payload=''
if #rows>0 then
 local fields=rows[1][2]
 for i=1,#fields,2 do if fields[i]=='payload' then payload=fields[i+1] end end
end
redis.call('XADD',KEYS[2],'*','stream',KEYS[1],'msg_id',ARGV[2],'delivery_count',p[1][4],'payload',payload,'reason','max_delivery_count')
return redis.call('XACK',KEYS[1],ARGV[1],ARGV[2])`)

func (q *RedisStreamQueue) moveToDeadLetter(ctx context.Context, stream string, p redis.XPendingExt) error {
	return deadLetterScript.Run(ctx, q.client, []string{stream, deadLetterStreamKey}, q.consumerGroup, p.ID, q.pendingMinIdle.Milliseconds(), maxDeliveryCount).Err()
}

// 按各组最早的未确认或未读位置设置下界，积压期间允许流暂时超过保留数量。
var trimAcknowledged = redis.NewScript(`
local key=KEYS[1]
if redis.call('XLEN',key)<=tonumber(ARGV[1]) then return 0 end
local groups=redis.call('XINFO','GROUPS',key)
local cutoff=nil
local function earlier(a,b)
 local am,as=string.match(a,'^(%d+)%-(%d+)$')
 local bm,bs=string.match(b,'^(%d+)%-(%d+)$')
 if #am~=#bm then return #am<#bm end
 if am~=bm then return am<bm end
 if #as~=#bs then return #as<#bs end
 return as<bs
end
for _,g in ipairs(groups) do
 local info={}
 for i=1,#g,2 do info[g[i]]=g[i+1] end
 local first=info['last-delivered-id']
 if info['pending']>0 then first=redis.call('XPENDING',key,info['name'])[2] end
 if not cutoff or earlier(first,cutoff) then cutoff=first end
end
if not cutoff then return 0 end
local tail=redis.call('XREVRANGE',key,'+','-','COUNT',1)[1][1]
if cutoff==tail then return redis.call('XTRIM',key,'MAXLEN','~',ARGV[1]) end
return redis.call('XTRIM',key,'MINID','~',cutoff)`)
