package config

import (
	"gopkg.in/yaml.v3"
	"testing"
)

func TestAnswerStreamConfig(t *testing.T) {
	c := DefaultAnswerStreamConfig()
	if c != (AnswerStreamConfig{15000, true, 500, 49152, 600}) {
		t.Fatal(c)
	}
	for _, tc := range []struct {
		yaml  string
		valid bool
	}{
		{"heartbeat_interval_ms: 0", true}, {"heartbeat_interval_ms: 1000", true}, {"heartbeat_interval_ms: 60000", true}, {"heartbeat_interval_ms: 999", false}, {"heartbeat_interval_ms: 60001", false},
		{"trajectory_persist_timeout_ms: 99", false}, {"trajectory_persist_timeout_ms: 5001", false}, {"trajectory_max_bytes: 4095", false}, {"trajectory_max_bytes: 262145", false}, {"prefix_cache_kb_summary_max_runes: -1", false}, {"trajectory_enabled: false", true},
	} {
		v := c
		if err := yaml.Unmarshal([]byte(tc.yaml), &v); err != nil {
			t.Fatal(err)
		}
		if (v.validate() == nil) != tc.valid {
			t.Fatal(tc)
		}
	}
}
