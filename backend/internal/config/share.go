package config

import (
	"fmt"
	"net/netip"
	"strings"
)

type ShareConfig struct {
	TrustedProxyCIDRs              string `yaml:"trusted_proxy_cidrs"`
	DefaultDailyLimit              int    `yaml:"default_daily_limit"`
	MaxDailyLimit                  int    `yaml:"max_daily_limit"`
	IPPerMinuteLimit               int    `yaml:"ip_per_minute_limit"`
	PasswordMaxFailures            int    `yaml:"password_max_failures"`
	PasswordLockMinutes            int    `yaml:"password_lock_minutes"`
	AnswerTimeoutMS                int    `yaml:"answer_timeout_ms"`
	SessionCitationPreviewMaxRunes int    `yaml:"session_citation_preview_max_runes"`
}

func DefaultShareConfig() ShareConfig {
	return ShareConfig{DefaultDailyLimit: 50, MaxDailyLimit: 500, IPPerMinuteLimit: 8, PasswordMaxFailures: 5, PasswordLockMinutes: 15, AnswerTimeoutMS: 30000, SessionCitationPreviewMaxRunes: 1000}
}

// TrustedProxies 仅接受部署方明确控制的反向代理网段。
func (c ShareConfig) TrustedProxies() ([]netip.Prefix, error) {
	if strings.TrimSpace(c.TrustedProxyCIDRs) == "" {
		return nil, nil
	}
	var out []netip.Prefix
	for _, s := range strings.Split(c.TrustedProxyCIDRs, ",") {
		p, err := netip.ParsePrefix(strings.TrimSpace(s))
		if err != nil || p.Bits() == 0 {
			return nil, fmt.Errorf("rag.share.trusted_proxy_cidrs 包含无效或过宽的代理网段")
		}
		out = append(out, p)
	}
	return out, nil
}
func (c ShareConfig) validate() error {
	if _, err := c.TrustedProxies(); err != nil {
		return err
	}
	for _, v := range []struct {
		name            string
		value, min, max int
	}{
		{"default_daily_limit", c.DefaultDailyLimit, 1, 10000},
		{"max_daily_limit", c.MaxDailyLimit, 1, 50000},
		{"ip_per_minute_limit", c.IPPerMinuteLimit, 1, 120},
		{"password_max_failures", c.PasswordMaxFailures, 1, 20},
		{"password_lock_minutes", c.PasswordLockMinutes, 1, 1440},
		{"answer_timeout_ms", c.AnswerTimeoutMS, 3000, 120000},
		{"session_citation_preview_max_runes", c.SessionCitationPreviewMaxRunes, 100, 4000},
	} {
		if v.value < v.min || v.value > v.max {
			return fmt.Errorf("rag.share.%s 应在 %d..%d 范围内", v.name, v.min, v.max)
		}
	}
	return nil
}
