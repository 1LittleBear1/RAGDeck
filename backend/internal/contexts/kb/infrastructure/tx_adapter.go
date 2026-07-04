package infrastructure

import (
	"context"

	"interview-agents/internal/contexts/kb/application"
	"interview-agents/internal/repository"

	"gorm.io/gorm"
)

// GormTransactionManager GORM 事务管理器，实现 domain.TransactionManager 接口。
// 通过 context 传递事务句柄，使仓储能在事务内执行操作。
type GormTransactionManager struct{}

// NewGormTransactionManager 创建 GORM 事务管理器。
func NewGormTransactionManager() *GormTransactionManager {
	return &GormTransactionManager{}
}

// ExecuteInTx 在 GORM 事务内执行 fn。
// 事务句柄通过 context 传递给仓储，仓储通过 TxFromContext 提取。
// 与 repository.GetDB().Transaction 行为一致：fn 返回 error 时回滚。
func (m *GormTransactionManager) ExecuteInTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return repository.GetDB().Transaction(func(tx *gorm.DB) error {
		txCtx := application.WithTx(ctx, tx)
		return fn(txCtx)
	})
}

// dbFromContext 从 context 提取事务句柄，若无则返回 repository.GetDB()。
// 仓储适配器使用此函数获取数据库句柄，支持事务和非事务两种场景。
func dbFromContext(ctx context.Context) *gorm.DB {
	if tx := application.TxFromContext(ctx); tx != nil {
		if db, ok := tx.(*gorm.DB); ok && db != nil {
			return db
		}
	}
	return repository.GetDB()
}
