package domain

import (
	"errors"
	"time"
)

const (
	ShareActive  = "active"
	ShareRevoked = "revoked"
	ShareExpired = "expired"
)

var ErrShareNotFound = errors.New("分享链接不存在")

type KBShare struct {
	ID             uint64     `json:"id"`
	TenantID       uint64     `json:"-"`
	KBID           uint64     `json:"kb_id"`
	CreatedBy      uint64     `json:"-"`
	Token          string     `json:"token"`
	TokenHash      string     `json:"-"`
	PasswordHash   string     `json:"-"`
	HasPassword    bool       `json:"has_password"`
	ExpiresAt      *time.Time `json:"expires_at"`
	DailyLimit     int        `json:"daily_limit"`
	Status         string     `json:"status"`
	RevokedAt      *time.Time `json:"revoked_at,omitempty"`
	LastAccessedAt *time.Time `json:"last_accessed_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

func (s KBShare) EffectiveStatus(now time.Time) string {
	if s.Status != ShareActive || s.RevokedAt != nil {
		if s.Status == ShareExpired {
			return ShareExpired
		}
		return ShareRevoked
	}
	if s.ExpiresAt != nil && !now.Before(*s.ExpiresAt) {
		return ShareExpired
	}
	return ShareActive
}
func EffectiveDailyLimit(configured, defaultLimit, maxLimit int) int {
	if configured < 0 {
		configured = defaultLimit
	}
	if configured == 0 || configured > maxLimit {
		return maxLimit
	}
	return configured
}

type PublicShareMeta struct {
	Token            string     `json:"token"`
	KBName           string     `json:"kb_name"`
	KBDescription    string     `json:"kb_description,omitempty"`
	RequiresPassword bool       `json:"requires_password"`
	ExpiresAt        *time.Time `json:"expires_at"`
	DailyLimit       int        `json:"daily_limit"`
}
