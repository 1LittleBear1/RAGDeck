package service

import (
	"errors"
	"strings"

	"gorm.io/gorm"
	"interview-agents/internal/model"
)

const AgentDiagnosisSnapshotVersion = "agent-diagnosis-snapshot-v1"

var (
	ErrAgentDiagnosisSnapshotInvalid  = errors.New("Agent 诊断快照参数无效")
	ErrAgentDiagnosisSnapshotNotFound = errors.New("Agent 诊断快照不存在")
)

type AgentDiagnosisSnapshotService struct{ db *gorm.DB }

func NewAgentDiagnosisSnapshotService(db *gorm.DB) *AgentDiagnosisSnapshotService {
	return &AgentDiagnosisSnapshotService{db: db}
}

type CreateAgentDiagnosisSnapshotInput struct {
	KBID                                           uint64
	RequestID, Question, Reliability, SnapshotJSON string
}

func (s *AgentDiagnosisSnapshotService) Create(tenantID, userID uint64, input CreateAgentDiagnosisSnapshotInput) (*model.AgentDiagnosisSnapshot, error) {
	if s == nil || s.db == nil || tenantID == 0 || userID == 0 || input.KBID == 0 || strings.TrimSpace(input.RequestID) == "" || strings.TrimSpace(input.Question) == "" || strings.TrimSpace(input.SnapshotJSON) == "" {
		return nil, ErrAgentDiagnosisSnapshotInvalid
	}
	item := &model.AgentDiagnosisSnapshot{TenantID: tenantID, UserID: userID, KBID: input.KBID, RequestID: strings.TrimSpace(input.RequestID), Question: strings.TrimSpace(input.Question), Reliability: strings.TrimSpace(input.Reliability), SnapshotVersion: AgentDiagnosisSnapshotVersion, SnapshotJSON: input.SnapshotJSON}
	if err := s.db.Create(item).Error; err != nil {
		return nil, err
	}
	return item, nil
}

func (s *AgentDiagnosisSnapshotService) List(tenantID, userID uint64, limit int) ([]model.AgentDiagnosisSnapshot, error) {
	if s == nil || s.db == nil || tenantID == 0 || userID == 0 {
		return nil, ErrAgentDiagnosisSnapshotInvalid
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	var items []model.AgentDiagnosisSnapshot
	err := s.db.Select("id", "kb_id", "request_id", "question", "reliability", "snapshot_version", "created_at").Where("tenant_id = ? AND user_id = ?", tenantID, userID).Order("created_at DESC, id DESC").Limit(limit).Find(&items).Error
	return items, err
}

func (s *AgentDiagnosisSnapshotService) Get(tenantID, userID, id uint64) (*model.AgentDiagnosisSnapshot, error) {
	var item model.AgentDiagnosisSnapshot
	err := s.db.Where("id = ? AND tenant_id = ? AND user_id = ?", id, tenantID, userID).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrAgentDiagnosisSnapshotNotFound
	}
	return &item, err
}

func (s *AgentDiagnosisSnapshotService) Delete(tenantID, userID, id uint64) error {
	result := s.db.Where("id = ? AND tenant_id = ? AND user_id = ?", id, tenantID, userID).Delete(&model.AgentDiagnosisSnapshot{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrAgentDiagnosisSnapshotNotFound
	}
	return nil
}
