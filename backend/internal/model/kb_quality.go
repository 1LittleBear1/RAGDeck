package model

import "time"

// KBQualityFeedback 保存来自真实 Trace 或评测运行的质量反馈。
type KBQualityFeedback struct {
	ID             uint64    `json:"id" gorm:"primaryKey;autoIncrement"`
	TenantID       uint64    `json:"tenant_id" gorm:"not null;index;uniqueIndex:uk_quality_feedback_tenant_source,priority:1"`
	SourceType     string    `json:"source_type" gorm:"size:32;not null;uniqueIndex:uk_quality_feedback_tenant_source,priority:2"`
	SourceID       string    `json:"source_id" gorm:"size:128;not null;uniqueIndex:uk_quality_feedback_tenant_source,priority:3"`
	RunID          string    `json:"run_id" gorm:"size:64;index"`
	DatasetID      uint64    `json:"dataset_id" gorm:"index"`
	CaseID         string    `json:"case_id" gorm:"size:128;index"`
	TraceRequestID string    `json:"trace_request_id" gorm:"size:128;index"`
	Category       string    `json:"category" gorm:"size:64;index"`
	Severity       string    `json:"severity" gorm:"size:20;index"`
	Title          string    `json:"title" gorm:"size:255;not null"`
	Description    string    `json:"description" gorm:"type:text"`
	Evidence       string    `json:"evidence" gorm:"type:text"`
	Status         string    `json:"status" gorm:"size:32;not null;default:'received';index"`
	CreatedBy      uint      `json:"created_by" gorm:"index;not null"`
	CreatedAt      time.Time `json:"created_at" gorm:"autoCreateTime:milli"`
	UpdatedAt      time.Time `json:"updated_at" gorm:"autoUpdateTime:milli"`
}

func (KBQualityFeedback) TableName() string { return "kb_quality_feedback" }

// KBQualityIssue 保存反馈诊断、样本沉淀和复测状态。
type KBQualityIssue struct {
	ID         uint64     `json:"id" gorm:"primaryKey;autoIncrement"`
	TenantID   uint64     `json:"tenant_id" gorm:"not null;index;uniqueIndex:uk_quality_issue_feedback,priority:1"`
	FeedbackID uint64     `json:"feedback_id" gorm:"not null;index;uniqueIndex:uk_quality_issue_feedback,priority:2"`
	RootCause  string     `json:"root_cause" gorm:"type:text"`
	Labels     StringList `json:"labels" gorm:"type:text"`
	OwnerID    uint       `json:"owner_id" gorm:"index"`
	Status     string     `json:"status" gorm:"size:32;not null;default:'open';index"`
	ReviewerID uint       `json:"reviewer_id" gorm:"index"`
	ReviewNote string     `json:"review_note" gorm:"size:1000"`
	ReviewedAt *time.Time `json:"reviewed_at"`
	CreatedAt  time.Time  `json:"created_at" gorm:"autoCreateTime:milli"`
	UpdatedAt  time.Time  `json:"updated_at" gorm:"autoUpdateTime:milli"`
}

func (KBQualityIssue) TableName() string { return "kb_quality_issue" }

// KBQualityStatusHistory 保存每次状态变更的操作人、原因和时间。
type KBQualityStatusHistory struct {
	ID         uint64    `json:"id" gorm:"primaryKey;autoIncrement"`
	TenantID   uint64    `json:"tenant_id" gorm:"not null;index"`
	EntityType string    `json:"entity_type" gorm:"size:32;not null;index:idx_quality_history_entity,priority:1"`
	EntityID   uint64    `json:"entity_id" gorm:"not null;index:idx_quality_history_entity,priority:2"`
	FromStatus string    `json:"from_status" gorm:"size:32"`
	ToStatus   string    `json:"to_status" gorm:"size:32;not null"`
	Reason     string    `json:"reason" gorm:"size:1000;not null"`
	OperatorID uint      `json:"operator_id" gorm:"index;not null"`
	CreatedAt  time.Time `json:"created_at" gorm:"autoCreateTime:milli;index"`
}

func (KBQualityStatusHistory) TableName() string { return "kb_quality_status_history" }
