package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	a "interview-agents/internal/contexts/answer/application"
	d "interview-agents/internal/contexts/answer/domain"
	"slices"
	"time"
)

type sessionRow struct {
	ID                     string `gorm:"primaryKey"`
	TenantID, UserID       uint64
	Title, StrategyProfile string
	KBIDs                  []uint64 `gorm:"column:kb_ids_json;serializer:json"`
	MessageCount           int
	LastMessageAt          *time.Time
	CreatedAt, UpdatedAt   time.Time
}

func (sessionRow) TableName() string { return "rag_chat_session" }
func (r sessionRow) entity() d.ChatSession {
	return d.ChatSession{ID: r.ID, TenantID: r.TenantID, UserID: r.UserID, Title: r.Title, KBIDs: r.KBIDs, StrategyProfile: r.StrategyProfile, MessageCount: r.MessageCount, LastMessageAt: r.LastMessageAt, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

type messageRow struct {
	ID                                                string `gorm:"primaryKey"`
	TenantID, UserID                                  uint64
	SessionID                                         string `gorm:"uniqueIndex:uk_session_seq"`
	Seq                                               int    `gorm:"uniqueIndex:uk_session_seq"`
	Role, Content, Status, RequestID, StrategyProfile string
	Citations                                         []d.CitationSnapshot `gorm:"column:citations_snapshot_json;serializer:json"`
	Steps                                             []d.StepSnapshot     `gorm:"column:steps_snapshot_json;serializer:json"`
	CreatedAt                                         time.Time
}

func (messageRow) TableName() string { return "rag_chat_message" }

type SessionRepository struct{ db *gorm.DB }

func NewSessionRepository(db *gorm.DB) *SessionRepository { return &SessionRepository{db} }
func owned(db *gorm.DB, o a.SessionOwner) *gorm.DB {
	return db.Where("tenant_id = ? AND user_id = ?", o.TenantID, o.UserID)
}
func (s *SessionRepository) CreateSession(ctx context.Context, v d.ChatSession) error {
	return s.db.WithContext(ctx).Create(&sessionRow{ID: v.ID, TenantID: v.TenantID, UserID: v.UserID, Title: v.Title, StrategyProfile: v.StrategyProfile, KBIDs: v.KBIDs, CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt}).Error
}
func (s *SessionRepository) ListSessions(ctx context.Context, o a.SessionOwner, page, size int) ([]d.ChatSession, int64, error) {
	q := owned(s.db.WithContext(ctx).Model(&sessionRow{}), o)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []sessionRow
	if err := q.Order("updated_at DESC, id DESC").Limit(size).Offset((page - 1) * size).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]d.ChatSession, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.entity())
	}
	return out, total, nil
}
func (s *SessionRepository) GetSessionWithMessages(ctx context.Context, o a.SessionOwner, id string, limit int) (d.ChatSession, error) {
	var v d.ChatSession
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row sessionRow
		err := owned(tx, o).Where("id = ?", id).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return a.ErrSessionNotFound
		}
		if err != nil {
			return err
		}
		v = row.entity()
		if limit == 0 {
			return nil
		}
		var rows []messageRow
		if err := owned(tx, o).Where("session_id = ?", id).Order("seq DESC").Limit(limit).Find(&rows).Error; err != nil {
			return err
		}
		v.Messages = make([]d.ChatMessage, 0, len(rows))
		slices.Reverse(rows)
		for _, r := range rows {
			v.Messages = append(v.Messages, d.ChatMessage{ID: r.ID, Seq: r.Seq, Role: r.Role, Content: r.Content, Status: r.Status, RequestID: r.RequestID, StrategyProfile: r.StrategyProfile, Citations: r.Citations, Steps: r.Steps, CreatedAt: r.CreatedAt})
		}
		return nil
	})
	return v, err
}
func sessionChanged(q *gorm.DB) error {
	if q.Error != nil {
		return q.Error
	}
	if q.RowsAffected == 0 {
		return a.ErrSessionNotFound
	}
	return nil
}
func (s *SessionRepository) RenameSession(ctx context.Context, o a.SessionOwner, id string, p a.SessionPatch) error {
	values := map[string]any{"updated_at": time.Now().UTC()}
	if p.Title != nil {
		values["title"] = *p.Title
	}
	if p.StrategyProfile != nil {
		values["strategy_profile"] = *p.StrategyProfile
	}
	if p.KBIDs != nil {
		b, err := json.Marshal(*p.KBIDs)
		if err != nil {
			return err
		}
		values["kb_ids_json"] = string(b)
	}
	q := owned(s.db.WithContext(ctx).Model(&sessionRow{}), o).Where("id = ?", id).Updates(values)
	if q.Error == nil && q.RowsAffected == 0 {
		_, err := s.GetSessionWithMessages(ctx, o, id, 0)
		return err
	}
	return q.Error
}
func (s *SessionRepository) DeleteSession(ctx context.Context, o a.SessionOwner, id string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := sessionChanged(owned(tx, o).Where("id = ?", id).Delete(&sessionRow{})); err != nil {
			return err
		}
		return owned(tx, o).Where("session_id = ?", id).Delete(&messageRow{}).Error
	})
}
func (s *SessionRepository) AppendTurnMessage(ctx context.Context, o a.SessionOwner, id string, m d.ChatMessage) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 先更新父行获得写锁，并发请求在同一个事务内取得自己的序号。
		values := map[string]any{"message_count": gorm.Expr("message_count + 1"), "last_message_at": m.CreatedAt, "updated_at": m.CreatedAt}
		if m.Role == "user" {
			if len(m.KBIDs) > 0 {
				kbIDs, err := json.Marshal(m.KBIDs)
				if err != nil {
					return err
				}
				values["kb_ids_json"] = string(kbIDs)
				values["strategy_profile"] = m.StrategyProfile
			}
			// MySQL 单表更新按赋值顺序执行，先单独设置首条消息标题。
			if err := owned(tx.Model(&sessionRow{}), o).Where("id = ? AND message_count = 0 AND title = ?", id, "新对话").UpdateColumn("title", d.DeriveSessionTitle(m.Content, "新对话")).Error; err != nil {
				return err
			}
		}
		if err := sessionChanged(owned(tx.Model(&sessionRow{}), o).Where("id = ?", id).Updates(values)); err != nil {
			return err
		}
		var seq int
		if err := owned(tx.Model(&sessionRow{}), o).Select("message_count").Where("id = ?", id).Scan(&seq).Error; err != nil {
			return err
		}
		return tx.Create(&messageRow{ID: m.ID, TenantID: o.TenantID, UserID: o.UserID, SessionID: id, Seq: seq, Role: m.Role, Content: m.Content, Status: m.Status, RequestID: m.RequestID, StrategyProfile: m.StrategyProfile, Citations: m.Citations, Steps: m.Steps, CreatedAt: m.CreatedAt}).Error
	})
}
