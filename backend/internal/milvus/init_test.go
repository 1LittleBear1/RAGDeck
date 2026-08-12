package milvus

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"interview-agents/internal/config"
)

// resetGlobalManagerForTest 测试辅助：清空全局 manager，返回还原函数
// 确保各测试用例之间 globalManager 状态隔离
func resetGlobalManagerForTest() func() {
	globalMu.Lock()
	old := globalManager
	globalManager = nil
	globalMu.Unlock()
	return func() {
		setGlobalManager(old)
	}
}

// newEmptyManager 构造一个空的 MilvusManager（Client/EmbeddingService 均为 nil）
// 空 manager 的 Close 方法对 nil 字段有保护，可安全调用，便于并发测试不依赖真实 Milvus 连接
func newEmptyManager() *MilvusManager {
	return &MilvusManager{Config: &config.Config{}}
}

// TestGetMilvusManagerNil 验证未初始化时 GetMilvusManager 返回错误
func TestGetMilvusManagerNil(t *testing.T) {
	revert := resetGlobalManagerForTest()
	defer revert()

	m, err := GetMilvusManager()
	if err == nil {
		t.Fatalf("期望返回 error，实际 nil, manager=%v", m)
	}
	if m != nil {
		t.Fatalf("期望 nil manager，实际 %v", m)
	}
}

// TestSetGetGlobalManager 验证 set/get 基本语义及 GetMilvusManager 返回一致
func TestSetGetGlobalManager(t *testing.T) {
	revert := resetGlobalManagerForTest()
	defer revert()

	m := newEmptyManager()
	setGlobalManager(m)

	if got := getGlobalManager(); got != m {
		t.Fatalf("getGlobalManager 返回不一致: got=%p want=%p", got, m)
	}

	got, err := GetMilvusManager()
	if err != nil {
		t.Fatalf("GetMilvusManager 返回 error: %v", err)
	}
	if got != m {
		t.Fatalf("GetMilvusManager 返回不一致: got=%p want=%p", got, m)
	}
}

// TestSwapGlobalManager 验证 swap 原子替换并返回旧值
func TestSwapGlobalManager(t *testing.T) {
	revert := resetGlobalManagerForTest()
	defer revert()

	a := newEmptyManager()
	b := newEmptyManager()
	setGlobalManager(a)

	old := swapGlobalManager(b)
	if old != a {
		t.Fatalf("swap 返回旧值不一致: got=%p want=%p", old, a)
	}
	if getGlobalManager() != b {
		t.Fatalf("swap 后 globalManager 应为 b")
	}
}

// TestReconfigureCoreNilManager 验证 globalManager 为 nil 时直接返回 nil，不调用 factory
func TestReconfigureCoreNilManager(t *testing.T) {
	revert := resetGlobalManagerForTest()
	defer revert()

	var called int32
	factory := func(ctx context.Context, cfg *config.Config) (*MilvusManager, error) {
		atomic.AddInt32(&called, 1)
		return newEmptyManager(), nil
	}
	if err := reconfigureGlobalManagerCore(context.Background(), &config.Config{}, factory); err != nil {
		t.Fatalf("期望 nil error，实际 %v", err)
	}
	if atomic.LoadInt32(&called) != 0 {
		t.Fatalf("globalManager 为 nil 时不应调用 factory，实际调用 %d 次", called)
	}
}

// TestReconfigureCoreNilConfig 验证 cfg 为 nil 时返回 error
func TestReconfigureCoreNilConfig(t *testing.T) {
	revert := resetGlobalManagerForTest()
	defer revert()
	setGlobalManager(newEmptyManager())

	if err := reconfigureGlobalManagerCore(context.Background(), nil, nil); err == nil {
		t.Fatal("期望 nil config 返回 error，实际 nil")
	}
}

// TestReconfigureCoreFactoryError 验证 factory 失败时 globalManager 保持不变
func TestReconfigureCoreFactoryError(t *testing.T) {
	revert := resetGlobalManagerForTest()
	defer revert()

	original := newEmptyManager()
	setGlobalManager(original)

	wantErr := errors.New("mock init error")
	factory := func(ctx context.Context, cfg *config.Config) (*MilvusManager, error) {
		return nil, wantErr
	}
	err := reconfigureGlobalManagerCore(context.Background(), &config.Config{}, factory)
	if !errors.Is(err, wantErr) {
		t.Fatalf("期望返回 wantErr，实际 %v", err)
	}
	if got := getGlobalManager(); got != original {
		t.Fatalf("factory 失败后 globalManager 应保持不变: got=%p want=%p", got, original)
	}
}

// TestReconfigureCoreSuccess 验证 factory 成功时 globalManager 被原子替换为新 manager
func TestReconfigureCoreSuccess(t *testing.T) {
	revert := resetGlobalManagerForTest()
	defer revert()

	original := newEmptyManager()
	setGlobalManager(original)

	newMgr := newEmptyManager()
	factory := func(ctx context.Context, cfg *config.Config) (*MilvusManager, error) {
		return newMgr, nil
	}
	if err := reconfigureGlobalManagerCore(context.Background(), &config.Config{}, factory); err != nil {
		t.Fatalf("期望 nil error，实际 %v", err)
	}
	if got := getGlobalManager(); got != newMgr {
		t.Fatalf("factory 成功后 globalManager 应替换为 newMgr: got=%p want=%p", got, newMgr)
	}
}

// TestConcurrentGetSetSwap 并发读写 globalManager，验证无 panic 和数据竞争
// 建议用 go test -race ./internal/milvus/ 运行以检测数据竞争
func TestConcurrentGetSetSwap(t *testing.T) {
	revert := resetGlobalManagerForTest()
	defer revert()

	var wg sync.WaitGroup
	stop := make(chan struct{})

	// 并发写：setGlobalManager / swapGlobalManager
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m := newEmptyManager()
			for {
				select {
				case <-stop:
					return
				default:
				}
				setGlobalManager(m)
				swapGlobalManager(newEmptyManager())
			}
		}()
	}

	// 并发读：GetMilvusManager / getGlobalManager（模拟并发检索请求）
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				_, _ = GetMilvusManager()
				_ = getGlobalManager()
			}
		}()
	}

	time.Sleep(100 * time.Millisecond)
	close(stop)
	wg.Wait()
}

// TestConcurrentReconfigureAndGet 并发调用 reconfigureGlobalManagerCore（mock factory）与 GetMilvusManager
// 模拟策略回滚（Reconfigure）与并发检索（Get）交错场景，验证无 panic
// 注意：空 manager 的 Close 对 nil 字段有保护，并发 Close 不同实例不会 double close
func TestConcurrentReconfigureAndGet(t *testing.T) {
	revert := resetGlobalManagerForTest()
	defer revert()

	// 初始化一个 manager，使 reconfigureGlobalManagerCore 进入替换分支
	setGlobalManager(newEmptyManager())

	var wg sync.WaitGroup
	stop := make(chan struct{})

	// mock factory：创建空 manager，模拟初始化网络 IO 耗时
	factory := func(ctx context.Context, cfg *config.Config) (*MilvusManager, error) {
		time.Sleep(time.Millisecond)
		return newEmptyManager(), nil
	}

	// 并发 Reconfigure（模拟策略回滚）
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				_ = reconfigureGlobalManagerCore(context.Background(), &config.Config{}, factory)
			}
		}()
	}

	// 并发 GetMilvusManager（模拟检索请求）
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				_, _ = GetMilvusManager()
			}
		}()
	}

	time.Sleep(150 * time.Millisecond)
	close(stop)
	wg.Wait()

	// 验证并发结束后 globalManager 非 nil（始终有可用 manager）
	if getGlobalManager() == nil {
		t.Fatal("并发结束后 globalManager 不应为 nil")
	}
}
