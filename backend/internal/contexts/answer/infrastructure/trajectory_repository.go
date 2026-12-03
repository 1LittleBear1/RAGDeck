package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	app "interview-agents/internal/contexts/answer/application"
	d "interview-agents/internal/contexts/answer/domain"
	"time"
)

type trajectoryRow struct {
	ID                                                        uint64
	TenantID                                                  uint64
	UserID                                                    uint64
	RequestID                                                 string
	MessageID                                                 string
	ConversationID                                            string
	StrategyProfile                                           string
	RequestedMode                                             string
	EffectiveMode                                             string
	QueryPreview                                              string
	AnswerStatus                                              string
	FinishReason                                              string
	StopReason                                                string
	RetrievalMs                                               int64
	GenerationMs                                              int64
	TotalMs                                                   int64
	CacheHitRatio                                             float64
	StaticPrefixEstTokens                                     int
	ErrorCode                                                 string
	CreatedAt                                                 time.Time
	KBIDsJSON                                                 string `gorm:"column:kb_ids_json"`
	StepsJSON                                                 string `gorm:"column:steps_json"`
	CitationsJSON                                             string `gorm:"column:citations_json"`
	PromptTokens, CompletionTokens, TotalTokens, CachedTokens int
}

func (trajectoryRow) TableName() string { return "rag_answer_trajectory" }

type TrajectoryRepository struct{ db *gorm.DB }

func NewTrajectoryRepository(db *gorm.DB) *TrajectoryRepository { return &TrajectoryRepository{db} }
func (repo *TrajectoryRepository) Save(ctx context.Context, t d.AnswerTrajectory) error {
	if t.TenantID == 0 || t.RequestID == "" {
		return errors.New("缺少轨迹租户或请求标识")
	}
	ids, err := json.Marshal(t.KBIDs)
	if err != nil {
		return err
	}
	row := trajectoryRow{
		TenantID:              t.TenantID,
		UserID:                t.UserID,
		RequestID:             t.RequestID,
		MessageID:             t.MessageID,
		ConversationID:        t.ConversationID,
		StrategyProfile:       t.StrategyProfile,
		RequestedMode:         t.RequestedMode,
		EffectiveMode:         t.EffectiveMode,
		QueryPreview:          t.QueryPreview,
		AnswerStatus:          t.AnswerStatus,
		FinishReason:          t.FinishReason,
		StopReason:            t.StopReason,
		RetrievalMs:           t.RetrievalMs,
		GenerationMs:          t.GenerationMs,
		TotalMs:               t.TotalMs,
		CacheHitRatio:         t.CacheHitRatio,
		StaticPrefixEstTokens: t.StaticPrefixEstTokens,
		ErrorCode:             t.ErrorCode,
		CreatedAt:             t.CreatedAt,
		PromptTokens:          t.Usage.PromptTokens,
		CompletionTokens:      t.Usage.CompletionTokens,
		TotalTokens:           t.Usage.TotalTokens,
		CachedTokens:          t.Usage.CachedTokens,
		KBIDsJSON:             string(ids), StepsJSON: string(t.Steps), CitationsJSON: string(t.Citations)}
	return repo.db.WithContext(ctx).Create(&row).Error
}
func (row trajectoryRow) trajectory() (d.AnswerTrajectory, error) {
	t := d.AnswerTrajectory{
		TenantID:              row.TenantID,
		UserID:                row.UserID,
		RequestID:             row.RequestID,
		MessageID:             row.MessageID,
		ConversationID:        row.ConversationID,
		StrategyProfile:       row.StrategyProfile,
		RequestedMode:         row.RequestedMode,
		EffectiveMode:         row.EffectiveMode,
		QueryPreview:          row.QueryPreview,
		AnswerStatus:          row.AnswerStatus,
		FinishReason:          row.FinishReason,
		StopReason:            row.StopReason,
		RetrievalMs:           row.RetrievalMs,
		GenerationMs:          row.GenerationMs,
		TotalMs:               row.TotalMs,
		CacheHitRatio:         row.CacheHitRatio,
		StaticPrefixEstTokens: row.StaticPrefixEstTokens,
		ErrorCode:             row.ErrorCode,
		CreatedAt:             row.CreatedAt,
		Usage:                 d.TokenUsage{PromptTokens: row.PromptTokens, CompletionTokens: row.CompletionTokens, TotalTokens: row.TotalTokens, CachedTokens: row.CachedTokens},
		Steps:                 json.RawMessage(row.StepsJSON), Citations: json.RawMessage(row.CitationsJSON)}
	if err := json.Unmarshal([]byte(row.KBIDsJSON), &t.KBIDs); err != nil {
		return t, err
	}
	return t, nil
}
func (repo *TrajectoryRepository) GetByRequestID(ctx context.Context, tenant uint64, id string) (*d.AnswerTrajectory, error) {
	if tenant == 0 {
		return nil, app.ErrTrajectoryNotFound
	}
	var row trajectoryRow
	err := repo.db.WithContext(ctx).Where("tenant_id = ? AND request_id = ?", tenant, id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, app.ErrTrajectoryNotFound
	}
	if err != nil {
		return nil, err
	}
	t, err := row.trajectory()
	if err != nil {
		return nil, err
	}
	return &t, nil
}
func (repo *TrajectoryRepository) List(ctx context.Context, q app.TrajectoryListQuery) ([]d.AnswerTrajectory, int64, error) {
	if q.TenantID == 0 || q.Page < 1 || q.PageSize < 1 || q.PageSize > 50 || q.Page > int(^uint(0)>>1)/q.PageSize {
		return nil, 0, errors.New("轨迹查询范围无效")
	}
	db := repo.db.WithContext(ctx).Model(&trajectoryRow{}).Where("tenant_id = ?", q.TenantID)
	if q.StrategyProfile != "" {
		db = db.Where("strategy_profile = ?", q.StrategyProfile)
	}
	if q.FinishReason != "" {
		db = db.Where("finish_reason = ?", q.FinishReason)
	}
	if q.ConversationID != "" {
		db = db.Where("conversation_id = ?", q.ConversationID)
	}
	var count int64
	if err := db.Count(&count).Error; err != nil {
		return nil, 0, err
	}
	var rows []trajectoryRow
	if err := db.Omit("steps_json", "citations_json").Order("created_at DESC, id DESC").Limit(q.PageSize).Offset((q.Page - 1) * q.PageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]d.AnswerTrajectory, 0, len(rows))
	for _, row := range rows {
		item, err := row.trajectory()
		if err != nil {
			return nil, 0, err
		}
		out = append(out, item)
	}
	return out, count, nil
}
