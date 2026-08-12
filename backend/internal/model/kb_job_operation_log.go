package model

import "time"

// KBJobOperationLogDao 摄入任务操作日志的全局 DAO 实例。
var KBJobOperationLogDao _KBJobOperationLog

type (
	// _KBJobOperationLog 摄入任务操作日志的 DAO 类型，封装 kb_job_operation_log 表的读写。
	_KBJobOperationLog struct{}
	// KBJobOperationLog 摄入任务操作日志模型，记录任务重试/取消等操作的前后状态、操作者与原因。
	KBJobOperationLog  struct {
		ID              uint64    `json:"id" gorm:"primaryKey;autoIncrement"`
		TenantID        uint64    `json:"tenant_id" gorm:"index"`
		JobID           uint64    `json:"job_id" gorm:"index;not null"`
		OperatorID      uint      `json:"operator_id" gorm:"index;not null"`
		Operation       string    `json:"operation" gorm:"size:64;not null;index"`
		OperationReason string    `json:"operation_reason" gorm:"size:500"`
		FromStatus      string    `json:"from_status" gorm:"size:20;not null"`
		ToStatus        string    `json:"to_status" gorm:"size:20;not null"`
		CreatedAt       time.Time `json:"created_at" gorm:"autoCreateTime:milli"`
	}
)

// TableName 指定 KBJobOperationLog 对应的数据库表名。
func (KBJobOperationLog) TableName() string {
	return "kb_job_operation_log"
}

// Create 写入一条摄入任务操作日志记录。
func (d *_KBJobOperationLog) Create(record *KBJobOperationLog) error {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}
	return getDB().Create(record).Error
}

// ListByJobID 按任务 ID 查询操作日志，按创建时间与 ID 正序返回。
func (d *_KBJobOperationLog) ListByJobID(jobID uint64) ([]*KBJobOperationLog, error) {
	if getDB == nil {
		panic("getDB function not initialized, please call model.SetDBGetter first")
	}

	var records []*KBJobOperationLog
	err := getDB().
		Model(&KBJobOperationLog{}).
		Where("job_id = ?", jobID).
		Order("created_at ASC, id ASC").
		Find(&records).Error
	if err != nil {
		return nil, err
	}
	return records, nil
}
