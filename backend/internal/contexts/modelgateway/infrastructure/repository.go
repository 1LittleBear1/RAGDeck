package infrastructure

import (
	"context"
	"gorm.io/gorm"
	a "interview-agents/internal/contexts/modelgateway/application"
)

const usageTable = "rag_model_usage_logs"

type UsageRepository struct{ DB *gorm.DB }

func (r UsageRepository) WriteBatch(ctx context.Context, rows []a.UsageRecord) error {
	if len(rows) == 0 {
		return nil
	}
	return r.DB.WithContext(ctx).Table(usageTable).Create(&rows).Error
}
func (r UsageRepository) query(ctx context.Context, f a.UsageFilter) *gorm.DB {
	q := r.DB.WithContext(ctx).Table(usageTable).Where("tenant_id = ?", f.TenantID)
	if f.UserID != 0 {
		q = q.Where("user_id = ?", f.UserID)
	}
	if f.Scene != "" {
		q = q.Where("scene = ?", f.Scene)
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if !f.From.IsZero() {
		q = q.Where("created_at >= ?", f.From)
	}
	if !f.To.IsZero() {
		q = q.Where("created_at < ?", f.To)
	}
	return q
}
func (r UsageRepository) Logs(ctx context.Context, f a.UsageFilter) ([]a.UsageRecord, int64, error) {
	var rows []a.UsageRecord
	var count int64
	q := r.query(ctx, f)
	if err := q.Count(&count).Error; err != nil {
		return nil, 0, err
	}
	err := q.Order("created_at DESC, id DESC").Offset((f.Page - 1) * f.PageSize).Limit(f.PageSize).Find(&rows).Error
	return rows, count, err
}

const totalsSQL = `COUNT(*) AS calls,
 COALESCE(SUM(CASE WHEN status IN ('succeeded','fallback_succeeded') THEN 1 ELSE 0 END),0) AS successes,
 COALESCE(SUM(fallback_used),0) AS fallbacks, COALESCE(AVG(fallback_used),0) AS fallback_rate,
 COALESCE(SUM(prompt_tokens),0) AS prompt_tokens, COALESCE(SUM(cached_tokens),0) AS cached_tokens,
 COALESCE(SUM(completion_tokens),0) AS completion_tokens, COALESCE(SUM(estimated_cost_micro_usd),0) AS estimated_cost_micro_usd,
 COALESCE(AVG(CASE WHEN capability='chat' AND ttft_ms>0 THEN ttft_ms END),0) AS average_ttft_ms`

func (r UsageRepository) Summary(ctx context.Context, f a.UsageFilter) (out a.UsageSummary, err error) {
	if err = r.query(ctx, f).Select(totalsSQL).Scan(&out.Totals).Error; err != nil {
		return
	}
	for _, group := range []struct {
		column string
		dest   *[]a.UsageGroup
	}{{"scene", &out.ByScene}, {"actual_model", &out.ByModel}} {
		if err = r.query(ctx, f).Select(group.column + " AS name, " + totalsSQL).Group(group.column).Order(group.column).Scan(group.dest).Error; err != nil {
			return
		}
	}
	return
}
