package config

import "fmt"

type AnswerStreamConfig struct {
	HeartbeatIntervalMS          int  `yaml:"heartbeat_interval_ms"`
	TrajectoryEnabled            bool `yaml:"trajectory_enabled"`
	TrajectoryPersistTimeoutMS   int  `yaml:"trajectory_persist_timeout_ms"`
	TrajectoryMaxBytes           int  `yaml:"trajectory_max_bytes"`
	PrefixCacheKBSummaryMaxRunes int  `yaml:"prefix_cache_kb_summary_max_runes"`
}

func DefaultAnswerStreamConfig() AnswerStreamConfig {
	return AnswerStreamConfig{HeartbeatIntervalMS: 15000, TrajectoryEnabled: true, TrajectoryPersistTimeoutMS: 500, TrajectoryMaxBytes: 49152, PrefixCacheKBSummaryMaxRunes: 600}
}
func (c AnswerStreamConfig) validate() error {
	for _, v := range []struct {
		name             string
		value, low, high int
	}{
		{"heartbeat_interval_ms", c.HeartbeatIntervalMS, 1000, 60000},
		{"trajectory_persist_timeout_ms", c.TrajectoryPersistTimeoutMS, 100, 5000},
		{"trajectory_max_bytes", c.TrajectoryMaxBytes, 4096, 262144},
		{"prefix_cache_kb_summary_max_runes", c.PrefixCacheKBSummaryMaxRunes, 0, 16384},
	} {
		if v.name == "heartbeat_interval_ms" && v.value == 0 {
			continue
		}
		if v.value < v.low || v.value > v.high {
			return fmt.Errorf("rag.answer_stream.%s 超出范围", v.name)
		}
	}
	return nil
}
