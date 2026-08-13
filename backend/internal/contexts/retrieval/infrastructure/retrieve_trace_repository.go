package infrastructure

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"interview-agents/internal/contexts/retrieval/domain"
	"interview-agents/internal/model"

	"gorm.io/gorm"
)

// RetrieveTraceRepository 检索 Trace 读取适配器，实现 domain.RetrieveTraceReaderPort。
// 查询必须同时限定 tenant_id、api_key_id 和 request_id，禁止先全表读取再在内存过滤。
type RetrieveTraceRepository struct {
	db *gorm.DB
}

// NewRetrieveTraceRepository 创建检索 Trace 读取适配器。
func NewRetrieveTraceRepository(db *gorm.DB) *RetrieveTraceRepository {
	return &RetrieveTraceRepository{db: db}
}

// FindTrace 在租户 + API Key + request_id 作用域内读取检索日志的最小投影。
// 作用域内找不到记录时返回 domain.ErrTraceNotFound，跨租户访问不泄露存在性。
func (r *RetrieveTraceRepository) FindTrace(
	ctx context.Context,
	scope domain.TraceScope,
) (*domain.TraceRecord, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("retrieve trace repository is unavailable")
	}
	requestID := strings.TrimSpace(scope.RequestID)
	if requestID == "" || scope.TenantID == 0 || scope.APIKeyID == 0 {
		return nil, domain.ErrTraceNotFound
	}

	var row model.KBRetrieveLog
	err := r.db.WithContext(ctx).
		Model(&model.KBRetrieveLog{}).
		Select("request_id", "kb_ids", "debug_trace", "final_count", "user_id").
		Where("tenant_id = ? AND api_key_id = ? AND request_id = ?", scope.TenantID, scope.APIKeyID, requestID).
		First(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrTraceNotFound
		}
		return nil, err
	}

	return &domain.TraceRecord{
		RequestID:  row.RequestID,
		KBIDs:      parseTraceKBIDs(row.KBIDs),
		RawTrace:   row.DebugTrace,
		FinalCount: row.FinalCount,
		UserID:     row.UserID,
	}, nil
}

// parseTraceKBIDs 解析逗号分隔的知识库 ID 列表。
func parseTraceKBIDs(raw string) []uint64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	result := make([]uint64, 0, len(parts))
	for _, part := range parts {
		value := strings.TrimSpace(part)
		if value == "" {
			continue
		}
		parsed, err := strconv.ParseUint(value, 10, 64)
		if err != nil || parsed == 0 {
			continue
		}
		result = append(result, parsed)
	}
	return result
}
