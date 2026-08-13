package model

import "time"

// AgentDiagnosisSnapshot 保存一次 Agent 检索诊断页面所需的完整结果快照。
type AgentDiagnosisSnapshot struct {
	ID              uint64    `json:"id" gorm:"primaryKey;autoIncrement"`
	TenantID        uint64    `json:"tenant_id" gorm:"not null;index:idx_agent_diagnosis_snapshot_owner,priority:1"`
	UserID          uint64    `json:"user_id" gorm:"not null;index:idx_agent_diagnosis_snapshot_owner,priority:2"`
	KBID            uint64    `json:"kb_id" gorm:"not null;index"`
	RequestID       string    `json:"request_id" gorm:"size:64;not null;index"`
	Question        string    `json:"question" gorm:"type:text;not null"`
	Reliability     string    `json:"reliability" gorm:"size:32;not null;index"`
	SnapshotVersion string    `json:"snapshot_version" gorm:"size:32;not null"`
	SnapshotJSON    string    `json:"-" gorm:"type:longtext;not null"`
	CreatedAt       time.Time `json:"created_at" gorm:"autoCreateTime:milli;index"`
}

// TableName 指定 Agent 诊断快照表名。
func (AgentDiagnosisSnapshot) TableName() string { return "agent_diagnosis_snapshot" }
