package application

import (
	"context"
	"fmt"
	"strings"
	"time"

	"interview-agents/internal/contexts/evaluation/domain"
	"interview-agents/internal/model"
)

// QualityRepository 定义质量闭环所需的持久化端口。
type QualityRepository interface {
	CreateFeedback(context.Context, *model.KBQualityFeedback) error
	ListFeedback(context.Context, uint64) ([]*model.KBQualityFeedback, error)
	GetFeedback(context.Context, uint64, uint64) (*model.KBQualityFeedback, error)
	CreateIssue(context.Context, *model.KBQualityIssue, *model.KBQualityStatusHistory) error
	GetIssue(context.Context, uint64, uint64) (*model.KBQualityIssue, error)
	TransitionIssue(context.Context, *model.KBQualityIssue, *model.KBQualityStatusHistory) error
	ListHistory(context.Context, uint64, string, uint64) ([]*model.KBQualityStatusHistory, error)
}

// QualityService 编排反馈、问题审核与状态历史。
type QualityService struct{ repo QualityRepository }

func NewQualityService(repo QualityRepository) *QualityService { return &QualityService{repo: repo} }

func (s *QualityService) CreateFeedback(ctx context.Context, item *model.KBQualityFeedback) error {
	if item.TenantID == 0 || item.CreatedBy == 0 || strings.TrimSpace(item.SourceType) == "" || strings.TrimSpace(item.SourceID) == "" || strings.TrimSpace(item.Title) == "" {
		return fmt.Errorf("tenant_id, created_by, source_type, source_id and title are required")
	}
	item.Status = "received"
	return s.repo.CreateFeedback(ctx, item)
}

func (s *QualityService) ListFeedback(ctx context.Context, tenantID uint64) ([]*model.KBQualityFeedback, error) {
	return s.repo.ListFeedback(ctx, tenantID)
}

func (s *QualityService) ConvertFeedback(ctx context.Context, tenantID, feedbackID uint64, operatorID uint, reason string) (*model.KBQualityIssue, error) {
	if strings.TrimSpace(reason) == "" {
		return nil, fmt.Errorf("conversion reason is required")
	}
	if _, err := s.repo.GetFeedback(ctx, tenantID, feedbackID); err != nil {
		return nil, err
	}
	issue := &model.KBQualityIssue{TenantID: tenantID, FeedbackID: feedbackID, OwnerID: operatorID, Status: string(domain.QualityIssueOpen)}
	history := newQualityHistory(tenantID, "issue", 0, "", issue.Status, reason, operatorID)
	if err := s.repo.CreateIssue(ctx, issue, history); err != nil {
		return nil, err
	}
	return issue, nil
}

func (s *QualityService) TransitionIssue(ctx context.Context, tenantID, issueID uint64, to domain.QualityIssueStatus, reason string, operatorID uint) (*model.KBQualityIssue, error) {
	issue, err := s.repo.GetIssue(ctx, tenantID, issueID)
	if err != nil {
		return nil, err
	}
	from := domain.QualityIssueStatus(issue.Status)
	if err := domain.ValidateQualityIssueTransition(from, to); err != nil {
		return nil, err
	}
	if strings.TrimSpace(reason) == "" {
		return nil, fmt.Errorf("transition reason is required")
	}
	issue.Status = string(to)
	history := newQualityHistory(tenantID, "issue", issue.ID, string(from), string(to), reason, operatorID)
	if err := s.repo.TransitionIssue(ctx, issue, history); err != nil {
		return nil, err
	}
	return issue, nil
}

func (s *QualityService) ListIssueHistory(ctx context.Context, tenantID, issueID uint64) ([]*model.KBQualityStatusHistory, error) {
	return s.repo.ListHistory(ctx, tenantID, "issue", issueID)
}

func newQualityHistory(tenantID uint64, entityType string, entityID uint64, from, to, reason string, operatorID uint) *model.KBQualityStatusHistory {
	return &model.KBQualityStatusHistory{TenantID: tenantID, EntityType: entityType, EntityID: entityID, FromStatus: from, ToStatus: to, Reason: reason, OperatorID: operatorID, CreatedAt: time.Now()}
}
