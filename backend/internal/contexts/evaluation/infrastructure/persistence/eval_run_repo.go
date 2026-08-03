// Package persistence 提供评估层的数据库持久化实现，
// 包括评估运行、数据集、用例等 Repository 的 GORM 实现。
package persistence

import (
	"context"
	"errors"
	"strings"
	"time"

	"interview-agents/internal/contexts/evaluation/domain"
	myerrors "interview-agents/internal/errors"
	"interview-agents/internal/model"

	"gorm.io/gorm"
)

// evalRunRepo 评估运行仓储实现，实现 domain.EvalRunRepository 接口。
type evalRunRepo struct{}

// NewEvalRunRepository 创建评估运行仓储实现。
func NewEvalRunRepository() domain.EvalRunRepository {
	return &evalRunRepo{}
}

// Create 创建评估运行记录。
func (r *evalRunRepo) Create(ctx context.Context, run *domain.EvalRun) error {
	po := EvalRunDomainToPO(run)
	return model.GetDB().Create(po).Error
}

// GetByRunID 根据运行 ID 获取评估运行记录，不存在时返回 NotFoundError。
func (r *evalRunRepo) GetByRunID(ctx context.Context, runID string) (*domain.EvalRun, error) {
	var po EvalRunPO
	if err := model.GetDB().Where("run_id = ?", strings.TrimSpace(runID)).First(&po).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, myerrors.NewNotFoundError("evaluation run")
		}
		return nil, myerrors.NewDBError("failed to get evaluation run", err)
	}
	return EvalRunPOToDomain(&po), nil
}

// ListWithFilter 按筛选条件分页查询评估运行列表，返回结果列表和总数。
func (r *evalRunRepo) ListWithFilter(ctx context.Context, filter domain.EvalRunFilter) ([]*domain.EvalRun, int64, error) {
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.PageSize <= 0 {
		filter.PageSize = 20
	}

	var list []*EvalRunPO
	var total int64

	query := model.GetDB().Model(&EvalRunPO{})
	if filter.TenantID != nil {
		query = query.Where("tenant_id = ?", *filter.TenantID)
	}
	if filter.DatasetID != nil {
		query = query.Where("dataset_id = ?", *filter.DatasetID)
	}
	if filter.Status != nil {
		query = query.Where("status = ?", *filter.Status)
	}
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := query.Offset((filter.Page - 1) * filter.PageSize).
		Limit(filter.PageSize).
		Order("created_at DESC").
		Find(&list).Error; err != nil {
		return nil, 0, err
	}

	result := make([]*domain.EvalRun, 0, len(list))
	for _, po := range list {
		result = append(result, EvalRunPOToDomain(po))
	}
	return result, total, nil
}

// MarkRunning 标记评估运行为运行中状态，记录开始时间。
func (r *evalRunRepo) MarkRunning(ctx context.Context, runID string, startedAt time.Time) error {
	return model.GetDB().Model(&EvalRunPO{}).Where("run_id = ?", strings.TrimSpace(runID)).
		Updates(map[string]interface{}{
			"status":      domain.EvalRunStatusRunning,
			"error_msg":   "",
			"started_at":  startedAt,
			"finished_at": nil,
		}).Error
}

// MarkSucceeded 标记评估运行成功完成，记录报告路径和结束时间。
func (r *evalRunRepo) MarkSucceeded(ctx context.Context, runID string, reportPath string, finishedAt time.Time) error {
	return model.GetDB().Model(&EvalRunPO{}).Where("run_id = ?", strings.TrimSpace(runID)).
		Updates(map[string]interface{}{
			"status":      domain.EvalRunStatusSucceeded,
			"progress":    100,
			"report_path": reportPath,
			"error_msg":   "",
			"finished_at": finishedAt,
		}).Error
}

// MarkFailed 标记评估运行失败，记录错误信息和结束时间。
func (r *evalRunRepo) MarkFailed(ctx context.Context, runID string, errorMsg string, finishedAt time.Time) error {
	return model.GetDB().Model(&EvalRunPO{}).Where("run_id = ?", strings.TrimSpace(runID)).
		Updates(map[string]interface{}{
			"status":      domain.EvalRunStatusFailed,
			"progress":    100,
			"error_msg":   errorMsg,
			"finished_at": finishedAt,
		}).Error
}

// UpdateProgress 更新评估运行的进度信息（进度百分比、用例总数、已完成数）。
func (r *evalRunRepo) UpdateProgress(ctx context.Context, runID string, progress domain.EvalRunProgress) error {
	return model.GetDB().Model(&EvalRunPO{}).Where("run_id = ?", strings.TrimSpace(runID)).
		Updates(map[string]interface{}{
			"progress":      progress.Progress,
			"case_total":    progress.CaseTotal,
			"case_finished": progress.CaseFinished,
		}).Error
}
