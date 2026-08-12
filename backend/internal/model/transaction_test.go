package model

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// setupTransactionTestDB 创建内存 SQLite 数据库用于事务测试。
func setupTransactionTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:trans_test?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开测试数据库失败: %v", err)
	}
	return db
}

// TestWithTransaction_RePanicsOnPanic 验证 fn 发生 panic 时，事务回滚后 panic 被重新抛出，
// 调用方不会收到 nil error 而误认为事务提交成功（REL-03 回归测试）。
func TestWithTransaction_RePanicsOnPanic(t *testing.T) {
	db := setupTransactionTestDB(t)
	prev := getDB
	SetDBGetter(func() *gorm.DB { return db })
	defer func() { getDB = prev }()

	panicMsg := "boom-in-tx"
	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("期望 WithTransaction 在 fn panic 后重新抛出 panic，但未捕获到 panic")
		}
		if s, ok := r.(string); !ok || s != panicMsg {
			t.Fatalf("重新抛出的 panic 值不符合预期: %v", r)
		}
	}()

	_ = WithTransaction(context.Background(), func(tx *gorm.DB) error {
		panic(panicMsg)
	})
	t.Fatal("不应执行到此处：上面 WithTransaction 应已 re-panic")
}

// TestWithTransaction_ReturnsErrorFromFn 验证 fn 返回 error 时正常回滚并返回该 error，不抛 panic。
func TestWithTransaction_ReturnsErrorFromFn(t *testing.T) {
	db := setupTransactionTestDB(t)
	prev := getDB
	SetDBGetter(func() *gorm.DB { return db })
	defer func() { getDB = prev }()

	sentinel := fmt.Errorf("business-failed")
	err := WithTransaction(context.Background(), func(tx *gorm.DB) error {
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("期望返回业务 error，实际: %v", err)
	}
}

// TestWithTransaction_CommitsOnSuccess 验证 fn 返回 nil 时事务正常提交，返回 nil error。
func TestWithTransaction_CommitsOnSuccess(t *testing.T) {
	db := setupTransactionTestDB(t)
	prev := getDB
	SetDBGetter(func() *gorm.DB { return db })
	defer func() { getDB = prev }()

	called := false
	err := WithTransaction(context.Background(), func(tx *gorm.DB) error {
		called = true
		return nil
	})
	if err != nil {
		t.Fatalf("成功路径不应返回 error，实际: %v", err)
	}
	if !called {
		t.Fatal("fn 未被执行")
	}
}
