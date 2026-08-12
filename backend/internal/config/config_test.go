package config

import (
	"sync"
	"testing"
)

// restoreGlobal 保存并恢复 globalPtr 与 Global 的原始状态，避免测试间互相污染。
func restoreGlobal(t *testing.T) {
	t.Helper()
	origPtr := globalPtr.Load()
	origGlobal := Global
	t.Cleanup(func() {
		globalPtr.Store(origPtr)
		Global = origGlobal
	})
}

// TestGetGlobalSetGlobal_AtomicSwap 验证 SetGlobal/GetGlobal 的原子快照语义（REL-04/ASM-02）。
func TestGetGlobalSetGlobal_AtomicSwap(t *testing.T) {
	restoreGlobal(t)

	c1 := &Config{Host: "host-1", Port: 1001}
	SetGlobal(c1)
	got := GetGlobal()
	if got != c1 {
		t.Fatalf("GetGlobal 应返回 SetGlobal 设置的指针，got=%p want=%p", got, c1)
	}
	if got.Host != "host-1" || got.Port != 1001 {
		t.Fatalf("快照内容不符: %+v", got)
	}

	c2 := &Config{Host: "host-2", Port: 2002}
	SetGlobal(c2)
	got2 := GetGlobal()
	if got2 != c2 {
		t.Fatalf("GetGlobal 应返回更新后的指针，got=%p want=%p", got2, c2)
	}
	if got2.Host != "host-2" {
		t.Fatalf("第二次设置后快照内容不符: %+v", got2)
	}
	// 旧快照应保持不可变，不被后续 SetGlobal 影响
	if got.Host != "host-1" {
		t.Fatalf("旧快照应保持不可变，got.Host=%q", got.Host)
	}
}

// TestSetGlobal_NilIsNoop 验证 SetGlobal(nil) 不会清空已有快照。
func TestSetGlobal_NilIsNoop(t *testing.T) {
	restoreGlobal(t)

	c1 := &Config{Host: "host-1"}
	SetGlobal(c1)
	SetGlobal(nil)
	got := GetGlobal()
	if got != c1 {
		t.Fatalf("SetGlobal(nil) 不应替换已有快照，got=%p want=%p", got, c1)
	}
}

// TestGetGlobal_FallbackToGlobalWhenUnset 验证未通过 SetGlobal 设置时回退到 &Global。
func TestGetGlobal_FallbackToGlobalWhenUnset(t *testing.T) {
	restoreGlobal(t)

	// 清空原子指针，模拟从未调用 SetGlobal 的场景
	globalPtr.Store(nil)
	Global = Config{Host: "fallback-host"}

	got := GetGlobal()
	if got == nil {
		t.Fatal("GetGlobal 应回退到 &Global，got=nil")
	}
	if got.Host != "fallback-host" {
		t.Fatalf("期望回退到 &Global，got.Host=%q", got.Host)
	}
}

// TestGetGlobalSetGlobal_ConcurrentAccess 验证并发读写不会崩溃且无数据竞争。
// SetGlobal 仅写 atomic.Pointer，GetGlobal 仅读 atomic.Pointer，二者均为原子操作。
func TestGetGlobalSetGlobal_ConcurrentAccess(t *testing.T) {
	restoreGlobal(t)

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(2)
		go func(n int) {
			defer wg.Done()
			SetGlobal(&Config{Host: "writer", Port: n})
		}(i)
		go func() {
			defer wg.Done()
			if got := GetGlobal(); got == nil {
				t.Errorf("GetGlobal 在并发读时不应返回 nil")
			}
		}()
	}
	wg.Wait()
}
