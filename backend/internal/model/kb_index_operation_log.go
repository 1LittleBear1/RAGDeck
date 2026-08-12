package model

import "time"

// KBIndexOperationLogDao 索引操作日志的全局 DAO 实例。
var KBIndexOperationLogDao _KBIndexOperationLog

type (
	// _KBIndexOperationLog 索引操作日志的 DAO 类型，封装 kb_index_operation_log 表的读写。
	_KBIndexOperationLog struct{}
	// KBIndexOperationLog 索引操作日志模型，记录索引注册/构建/健康检查/切换/回滚等操作的审计信息。
	KBIndexOperationLog  struct {
		ID              uint64    `json:"id" gorm:"primaryKey;autoIncrement"`
		IndexVersion    string    `json:"index_version" gorm:"size:128;index;not null"`
		CollectionName  string    `json:"collection_name" gorm:"size:255;index;not null"`
		Operation       string    `json:"operation" gorm:"size:64;index;not null"`
		FromRole        string    `json:"from_role" gorm:"size:32"`
		ToRole          string    `json:"to_role" gorm:"size:32"`
		OperatorID      uint      `json:"operator_id" gorm:"index"`
		OperationReason string    `json:"operation_reason" gorm:"size:512"`
		HealthStatus    string    `json:"health_status" gorm:"size:64"`
		RollbackTarget  string    `json:"rollback_target" gorm:"size:128"`
		CreatedAt       time.Time `json:"created_at" gorm:"autoCreateTime:milli;index"`
	}
)

// TableName 指定 KBIndexOperationLog 对应的数据库表名。
func (KBIndexOperationLog) TableName() string {
	return "kb_index_operation_log"
}

// Create 写入一条索引操作日志记录。
func (d *_KBIndexOperationLog) Create(record *KBIndexOperationLog) error {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	return getDB().Create(record).Error
}

// List 查询最近的索引操作日志，按创建时间倒序返回，limit 为返回条数上限（<=0 时取默认 50）。
func (d *_KBIndexOperationLog) List(limit int) ([]*KBIndexOperationLog, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	if limit <= 0 {
		limit = 50
	}
	var records []*KBIndexOperationLog
	err := getDB().Model(&KBIndexOperationLog{}).Order("created_at DESC").Limit(limit).Find(&records).Error
	return records, err
}
