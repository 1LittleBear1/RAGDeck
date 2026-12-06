package config

import "testing"

func TestShareProxyConfiguration(t *testing.T) {
	c := DefaultShareConfig()
	c.TrustedProxyCIDRs = "10.0.1.3/32, ::1/128"
	p, err := c.TrustedProxies()
	if err != nil || len(p) != 2 {
		t.Fatal(p, err)
	}
	for _, s := range []string{"::/0", "unknown"} {
		c.TrustedProxyCIDRs = s
		if err := c.validate(); err == nil {
			t.Fatal(s)
		}
	}
}
func TestShareConfigRanges(t *testing.T) {
	c := DefaultShareConfig()
	if err := c.validate(); err != nil {
		t.Fatal(err)
	}
	for _, v := range []int{0, 10001} {
		x := c
		x.DefaultDailyLimit = v
		if err := x.validate(); err == nil {
			t.Fatal("default_daily_limit", v)
		}
	}
	for _, v := range []int{0, 50001} {
		x := c
		x.MaxDailyLimit = v
		if err := x.validate(); err == nil {
			t.Fatal("max_daily_limit", v)
		}
	}
	for _, v := range []int{0, 121} {
		x := c
		x.IPPerMinuteLimit = v
		if err := x.validate(); err == nil {
			t.Fatal("ip_per_minute_limit", v)
		}
	}
	for _, v := range []int{0, 21} {
		x := c
		x.PasswordMaxFailures = v
		if err := x.validate(); err == nil {
			t.Fatal("password_max_failures", v)
		}
	}
	for _, v := range []int{0, 1441} {
		x := c
		x.PasswordLockMinutes = v
		if err := x.validate(); err == nil {
			t.Fatal("password_lock_minutes", v)
		}
	}
	for _, v := range []int{2999, 120001} {
		x := c
		x.AnswerTimeoutMS = v
		if err := x.validate(); err == nil {
			t.Fatal("answer_timeout_ms", v)
		}
	}
	for _, v := range []int{99, 4001} {
		x := c
		x.SessionCitationPreviewMaxRunes = v
		if err := x.validate(); err == nil {
			t.Fatal("session_citation_preview_max_runes", v)
		}
	}
}
