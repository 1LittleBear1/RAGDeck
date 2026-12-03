package domain

import (
	"testing"
	"time"
)

func TestEffectiveShare(t *testing.T) {
	now := time.Now()
	for _, tt := range []struct {
		v    KBShare
		want string
	}{{KBShare{Status: ShareActive}, ShareActive}, {KBShare{Status: ShareActive, ExpiresAt: &now}, ShareExpired}, {KBShare{Status: ShareActive, RevokedAt: &now}, ShareRevoked}, {KBShare{}, ShareRevoked}} {
		if got := tt.v.EffectiveStatus(now); got != tt.want {
			t.Fatal(got)
		}
	}
	for n, w := range map[int]int{-1: 50, 0: 500, 1: 1, 999999: 500} {
		if got := EffectiveDailyLimit(n, 50, 500); got != w {
			t.Fatal(n, got)
		}
	}
}
