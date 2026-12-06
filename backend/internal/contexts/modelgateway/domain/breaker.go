package domain

import (
	"sort"
	"sync"
	"time"
)

type BreakerConfig struct {
	Window, Cooldown                                            time.Duration
	Buckets, MinSamples, ConsecutiveFailures, HalfOpenMaxProbes int
	FailureRateThreshold                                        float64
	Clock                                                       func() time.Time
}
type BreakerSnapshot struct {
	NodeKey, State            string
	Samples, Failures, Probes int
}
type CircuitBreaker interface {
	Allow(string) (bool, bool)
	RecordSuccess(string)
	RecordFailure(string)
	Snapshot(string) BreakerSnapshot
}
type bucket struct {
	tick        int64
	total, fail int
}
type node struct {
	state               string
	epoch               uint64
	until               time.Time
	bins                []bucket
	consecutive, probes int
}
type SlidingWindowBreaker struct {
	mu    sync.Mutex
	cfg   BreakerConfig
	nodes map[string]*node
}

func NewSlidingWindowBreaker(c BreakerConfig) *SlidingWindowBreaker {
	if c.Window <= 0 {
		c.Window = time.Minute
	}
	if c.Cooldown <= 0 {
		c.Cooldown = 30 * time.Second
	}
	if c.Buckets <= 0 {
		c.Buckets = 6
	}
	if c.MinSamples <= 0 {
		c.MinSamples = 10
	}
	if c.ConsecutiveFailures <= 0 {
		c.ConsecutiveFailures = 5
	}
	if c.HalfOpenMaxProbes <= 0 {
		c.HalfOpenMaxProbes = 1
	}
	if c.FailureRateThreshold <= 0 || c.FailureRateThreshold > 1 {
		c.FailureRateThreshold = .5
	}
	if c.Clock == nil {
		c.Clock = time.Now
	}
	return &SlidingWindowBreaker{cfg: c, nodes: map[string]*node{}}
}
func (b *SlidingWindowBreaker) get(k string) *node {
	n := b.nodes[k]
	if n == nil {
		n = &node{state: "closed", bins: make([]bucket, b.cfg.Buckets)}
		b.nodes[k] = n
	}
	return n
}
func (b *SlidingWindowBreaker) tick() int64 {
	return b.cfg.Clock().UnixNano() / max(1, b.cfg.Window.Nanoseconds()/int64(b.cfg.Buckets))
}
func (b *SlidingWindowBreaker) counts(n *node) (total, fail int) {
	now := b.tick()
	for _, v := range n.bins {
		if v.tick <= now && now-v.tick < int64(len(n.bins)) {
			total += v.total
			fail += v.fail
		}
	}
	return
}

type Permit struct {
	key   string
	epoch uint64
	Probe bool
}

// 每张许可绑定一个状态代次，迟到的旧请求无法代替半开探针恢复节点。
func (b *SlidingWindowBreaker) Acquire(k string) (Permit, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := b.get(k)
	if n.state == "open" {
		if b.cfg.Clock().Before(n.until) {
			return Permit{}, false
		}
		n.state = "half_open"
		n.epoch++
	}
	probe := n.state == "half_open"
	if probe {
		if n.probes >= b.cfg.HalfOpenMaxProbes {
			return Permit{}, false
		}
		n.probes++
	}
	return Permit{k, n.epoch, probe}, true
}
func (b *SlidingWindowBreaker) Allow(k string) (bool, bool) {
	p, ok := b.Acquire(k)
	return ok, p.Probe
}
func (b *SlidingWindowBreaker) RecordSuccess(k string) { b.record(k, nil, true, true) }
func (b *SlidingWindowBreaker) RecordFailure(k string) { b.record(k, nil, false, true) }
func (b *SlidingWindowBreaker) Finish(p Permit, success, count bool) {
	b.record(p.key, &p, success, count)
}
func (b *SlidingWindowBreaker) record(k string, p *Permit, success, count bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := b.get(k)
	if n.state == "open" || (p != nil && p.epoch != n.epoch) {
		return
	}
	if n.state == "half_open" {
		n.probes = max(n.probes-1, 0)
		if !count {
			return
		}
		if success {
			clear(n.bins)
			n.consecutive = 0
			n.state = "closed"
			n.probes = 0
			n.epoch++
			return
		}
	}
	if !count {
		return
	}
	tick := b.tick()
	slot := &n.bins[tick%int64(len(n.bins))]
	if slot.tick != tick {
		*slot = bucket{tick: tick}
	}
	slot.total++
	if success {
		n.consecutive = 0
	} else {
		slot.fail++
		n.consecutive++
	}
	total, fail := b.counts(n)
	if (n.state == "half_open" && !success) || n.consecutive >= b.cfg.ConsecutiveFailures || (total >= b.cfg.MinSamples && float64(fail)/float64(total) >= b.cfg.FailureRateThreshold) {
		n.state = "open"
		n.until = b.cfg.Clock().Add(b.cfg.Cooldown)
		n.epoch++
		n.probes = 0
	}
}
func (b *SlidingWindowBreaker) snapshot(k string, n *node) BreakerSnapshot {
	s, f := b.counts(n)
	return BreakerSnapshot{k, n.state, s, f, n.probes}
}
func (b *SlidingWindowBreaker) Snapshot(k string) BreakerSnapshot {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.snapshot(k, b.get(k))
}
func (b *SlidingWindowBreaker) Snapshots() []BreakerSnapshot {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]BreakerSnapshot, 0, len(b.nodes))
	for k, n := range b.nodes {
		out = append(out, b.snapshot(k, n))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].NodeKey < out[j].NodeKey })
	return out
}
