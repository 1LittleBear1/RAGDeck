package domain

import (
	"strings"
	"time"
)

type ChatSession struct {
	ID              string        `json:"id"`
	TenantID        uint64        `json:"-"`
	UserID          uint64        `json:"-"`
	Title           string        `json:"title"`
	KBIDs           []uint64      `json:"kbIds"`
	StrategyProfile string        `json:"strategyProfile"`
	MessageCount    int           `json:"messageCount"`
	LastMessageAt   *time.Time    `json:"lastMessageAt,omitempty"`
	CreatedAt       time.Time     `json:"createdAt"`
	UpdatedAt       time.Time     `json:"updatedAt"`
	Messages        []ChatMessage `json:"messages"`
}
type ChatMessage struct {
	// 用户提问使用的资料库范围随消息一起更新到会话。
	KBIDs           []uint64           `json:"-"`
	ID              string             `json:"id"`
	Seq             int                `json:"seq"`
	Role            string             `json:"role"`
	Content         string             `json:"content"`
	Status          string             `json:"status"`
	RequestID       string             `json:"requestId"`
	StrategyProfile string             `json:"strategyProfile"`
	Citations       []CitationSnapshot `json:"citations"`
	Steps           []StepSnapshot     `json:"steps"`
	CreatedAt       time.Time          `json:"createdAt"`
}
type CitationSnapshot struct {
	KBID         uint64 `json:"kb_id"`
	DocumentID   uint64 `json:"document_id"`
	ChunkID      string `json:"chunk_id"`
	ChunkIndex   int    `json:"chunk_index"`
	FileName     string `json:"file_name"`
	Content      string `json:"content"`
	PageNumber   *int   `json:"page_number,omitempty"`
	SectionTitle string `json:"section_title,omitempty"`
	SourceURL    string `json:"source_url,omitempty"`
}
type StepSnapshot struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Status     string `json:"status"`
	DurationMs int64  `json:"durationMs,omitempty"`
}

func DeriveSessionTitle(query, fallback string) string {
	s := []rune(strings.Join(strings.Fields(query), " "))
	if len(s) == 0 {
		return fallback
	}
	if len(s) > 24 {
		return string(s[:24]) + "…"
	}
	return string(s)
}
func BuildCitationSnapshots(items []CitationSnapshot, maxItems, maxRunes int) []CitationSnapshot {
	if maxItems <= 0 {
		maxItems = 20
	}
	if maxRunes <= 0 {
		maxRunes = 1000
	}
	out := make([]CitationSnapshot, 0, min(len(items), maxItems))
	for _, item := range items[:min(len(items), maxItems)] {
		r := []rune(item.Content)
		item.Content = string(r[:min(len(r), maxRunes)])
		out = append(out, item)
	}
	return out
}
func NormalizeStrategyProfile(raw string) string {
	switch strings.TrimSpace(raw) {
	case "strict", "strict_policy":
		return "strict_policy"
	case "deep", "deep_study":
		return "deep_study"
	default:
		return "standard"
	}
}
