package retrieval

import (
	"context"
	"testing"
	"time"
)

// TestDeriveRouteContextsDenseTimeoutDoesNotCancelSparse 验证 RET-02：
// dense 路超时只会取消 denseCtx，不会波及 sparseCtx（两路独立超时）。
func TestDeriveRouteContextsDenseTimeoutDoesNotCancelSparse(t *testing.T) {
	parent := context.Background()
	// dense 给极短超时，sparse 给较长超时。
	denseCtx, sparseCtx, denseCancel, sparseCancel := deriveRouteContexts(parent, 20*time.Millisecond, 5*time.Second)
	defer denseCancel()
	defer sparseCancel()

	// 等待 dense 超时。
	select {
	case <-denseCtx.Done():
		// dense 已超时，符合预期。
	case <-time.After(2 * time.Second):
		t.Fatalf("expected denseCtx to time out within 2s")
	}

	// dense 超时后，sparse 仍应处于活跃状态，不应被 dense 的超时连带取消。
	select {
	case <-sparseCtx.Done():
		t.Fatalf("sparseCtx must not be cancelled by dense timeout")
	default:
		// sparse 仍然活跃，符合预期。
	}
}

// TestDeriveRouteContextsSparseTimeoutDoesNotCancelDense 验证 RET-02 反向场景：
// sparse 路超时不会取消 denseCtx。
func TestDeriveRouteContextsSparseTimeoutDoesNotCancelDense(t *testing.T) {
	parent := context.Background()
	denseCtx, sparseCtx, denseCancel, sparseCancel := deriveRouteContexts(parent, 5*time.Second, 20*time.Millisecond)
	defer denseCancel()
	defer sparseCancel()

	select {
	case <-sparseCtx.Done():
	case <-time.After(2 * time.Second):
		t.Fatalf("expected sparseCtx to time out within 2s")
	}

	select {
	case <-denseCtx.Done():
		t.Fatalf("denseCtx must not be cancelled by sparse timeout")
	default:
	}
}

// TestDeriveRouteContextsParentCancelPropagates 验证父 context 取消会传播到两路
// （独立超时仅隔离单路超时，不隔离父级取消）。
func TestDeriveRouteContextsParentCancelPropagates(t *testing.T) {
	parent, parentCancel := context.WithCancel(context.Background())
	denseCtx, sparseCtx, denseCancel, sparseCancel := deriveRouteContexts(parent, 0, 0)
	defer denseCancel()
	defer sparseCancel()

	parentCancel()
	// 留出时间让取消信号传播。
	time.Sleep(20 * time.Millisecond)
	if denseCtx.Err() == nil {
		t.Fatalf("expected denseCtx to be cancelled when parent cancels")
	}
	if sparseCtx.Err() == nil {
		t.Fatalf("expected sparseCtx to be cancelled when parent cancels")
	}
}

// TestDeriveRouteContextsZeroTimeoutInheritsParent 验证 timeout<=0 时不附加超时，
// 仅派生可取消的子 context（继承父 context 行为）。
func TestDeriveRouteContextsZeroTimeoutInheritsParent(t *testing.T) {
	parent := context.Background()
	denseCtx, sparseCtx, denseCancel, sparseCancel := deriveRouteContexts(parent, 0, 0)
	defer denseCancel()
	defer sparseCancel()

	if denseCtx.Err() != nil {
		t.Fatalf("denseCtx should not be done when parent is alive and timeout<=0, got %v", denseCtx.Err())
	}
	if sparseCtx.Err() != nil {
		t.Fatalf("sparseCtx should not be done when parent is alive and timeout<=0, got %v", sparseCtx.Err())
	}

	// 主动取消 dense 不应影响 sparse。
	denseCancel()
	if denseCtx.Err() == nil {
		t.Fatalf("expected denseCtx to be done after denseCancel")
	}
	if sparseCtx.Err() != nil {
		t.Fatalf("sparseCtx should not be affected by denseCancel")
	}
}

// TestHybridRetrieverRouteTimeoutsAccessors 验证 RET-02 超时配置访问器：
// 未配置时返回 0，配置后返回对应时长，并对 nil receiver 做了防护。
func TestHybridRetrieverRouteTimeoutsAccessors(t *testing.T) {
	hr := &HybridRetriever{config: &HybridRetrieverConfig{}}
	if got := hr.routeDenseTimeout(); got != 0 {
		t.Fatalf("expected 0 dense timeout when unset, got %v", got)
	}
	if got := hr.routeSparseTimeout(); got != 0 {
		t.Fatalf("expected 0 sparse timeout when unset, got %v", got)
	}

	hr.config.DenseTimeoutMS = 1500
	hr.config.SparseTimeoutMS = 800
	if got := hr.routeDenseTimeout(); got != 1500*time.Millisecond {
		t.Fatalf("dense timeout = %v, want 1500ms", got)
	}
	if got := hr.routeSparseTimeout(); got != 800*time.Millisecond {
		t.Fatalf("sparse timeout = %v, want 800ms", got)
	}

	// nil receiver 防护，不应 panic。
	var nilHR *HybridRetriever
	if got := nilHR.routeDenseTimeout(); got != 0 {
		t.Fatalf("expected 0 dense timeout for nil receiver, got %v", got)
	}
	if got := nilHR.routeSparseTimeout(); got != 0 {
		t.Fatalf("expected 0 sparse timeout for nil receiver, got %v", got)
	}
}
