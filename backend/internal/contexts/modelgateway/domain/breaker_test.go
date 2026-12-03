package domain

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestWindowAndConcurrentProbes(t *testing.T) {
	now := time.Unix(60, 0)
	b := NewSlidingWindowBreaker(BreakerConfig{Clock: func() time.Time { return now }, ConsecutiveFailures: 20})
	b.RecordFailure("m")
	if b.Snapshot("m").State != "closed" {
		t.Fatal("低样本误熔断")
	}
	now = now.Add(time.Minute)
	if b.Snapshot("m").Samples != 0 {
		t.Fatal("过期样本未淘汰")
	}
	for i := 0; i < 5; i++ {
		b.RecordFailure("m")
		b.RecordSuccess("m")
	}
	if ok, _ := b.Allow("m"); ok {
		t.Fatal("熔断节点仍放行")
	}
	now = now.Add(30 * time.Second)
	var wg sync.WaitGroup
	var probes atomic.Int32
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, p := b.Allow("m"); ok && p {
				probes.Add(1)
			}
		}()
	}
	wg.Wait()
	if probes.Load() != 1 || b.Snapshot("m").State != "half_open" {
		t.Fatal(probes.Load())
	}
	b.RecordFailure("m")
	if ok, _ := b.Allow("m"); ok {
		t.Fatal("失败探针未重新熔断")
	}
	now = now.Add(time.Minute)
	p, ok := b.Acquire("m")
	if !ok || !p.Probe {
		t.Fatal(p)
	}
	b.Finish(p, false, false)
	p, ok = b.Acquire("m")
	if !ok {
		t.Fatal("取消探针占住名额")
	}
	b.Finish(p, true, true)
	s := b.Snapshot("m")
	if s.State != "closed" || s.Failures != 0 {
		t.Fatal(s)
	}
}
func TestConsecutiveFailuresAndStaleResult(t *testing.T) {
	b := NewSlidingWindowBreaker(BreakerConfig{})
	p, ok := b.Acquire("m")
	if !ok {
		t.Fatal(p)
	}
	for range 5 {
		b.RecordFailure("m")
	}
	b.Finish(p, true, true)
	if b.Snapshot("m").State != "open" || b.Snapshot("other").State != "closed" {
		t.Fatal(b.Snapshots())
	}
}
