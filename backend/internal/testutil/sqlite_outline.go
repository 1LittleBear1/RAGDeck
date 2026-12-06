package testutil

import (
	"time"

	"interview-agents/internal/model"
)

// SQLiteOutlineNode 仅替换 SQLite 不支持的毫秒时间默认表达式，其余字段与索引沿用正式模型。
type SQLiteOutlineNode struct {
	model.KBDocumentOutlineNode
	CreatedAt time.Time `gorm:"not null;default:CURRENT_TIMESTAMP"`
}
