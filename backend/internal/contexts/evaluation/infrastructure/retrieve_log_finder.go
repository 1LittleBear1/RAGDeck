package infrastructure

import (
	"context"

	"interview-agents/internal/model"
)

// RetrieveLogFinder 检索日志查询实现，通过 GORM 查询 KBRetrieveLog 表。
type RetrieveLogFinder struct{}

// NewRetrieveLogFinder 创建检索日志查询器。
func NewRetrieveLogFinder() *RetrieveLogFinder {
	return &RetrieveLogFinder{}
}

// FindExistingRequestIDs 查询哪些 request_id 已存在检索日志。
func (f *RetrieveLogFinder) FindExistingRequestIDs(ctx context.Context, requestIDs []string) (map[string]bool, error) {
	result := make(map[string]bool, len(requestIDs))
	if len(requestIDs) == 0 {
		return result, nil
	}

	db := model.GetDB()
	if db == nil {
		return result, nil
	}

	var rows []struct {
		RequestID string `gorm:"column:request_id"`
	}
	if err := db.Model(&model.KBRetrieveLog{}).Where("request_id IN ?", requestIDs).Find(&rows).Error; err != nil {
		return result, nil
	}
	for _, row := range rows {
		result[row.RequestID] = true
	}
	return result, nil
}
