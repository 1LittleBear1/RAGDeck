package repository

import (
	"interview-agents/internal/model"

	"gorm.io/gorm"
)

// RAGRetrieveLogRepository 检索日志仓储，封装 kb_retrieve_log 表按租户维度的数据访问。
type RAGRetrieveLogRepository struct {
	db *gorm.DB
}

// NewRAGRetrieveLogRepository 构造 RAGRetrieveLogRepository 实例，注入数据库句柄 db。
func NewRAGRetrieveLogRepository(db *gorm.DB) *RAGRetrieveLogRepository {
	return &RAGRetrieveLogRepository{db: db}
}

// ListByTenant 按租户 ID 分页查询检索日志，按创建时间倒序返回，返回列表与总数。
func (r *RAGRetrieveLogRepository) ListByTenant(tenantID uint64, page, pageSize int) ([]*model.KBRetrieveLog, int64, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}

	query := r.db.Model(&model.KBRetrieveLog{}).Where("tenant_id = ?", tenantID)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var logs []*model.KBRetrieveLog
	err := query.Order("created_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&logs).Error
	if err != nil {
		return nil, 0, err
	}

	return logs, total, nil
}

// GetByRequestIDForTenant 按租户 ID 与请求 ID 查询单条检索日志记录。
func (r *RAGRetrieveLogRepository) GetByRequestIDForTenant(tenantID uint64, requestID string) (*model.KBRetrieveLog, error) {
	var logEntry model.KBRetrieveLog
	err := r.db.Where("tenant_id = ? AND request_id = ?", tenantID, requestID).First(&logEntry).Error
	if err != nil {
		return nil, err
	}
	return &logEntry, nil
}
