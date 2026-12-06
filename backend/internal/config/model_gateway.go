package config

import "time"

type GatewayTimeouts struct {
	TTFT    time.Duration `yaml:"ttft"`
	Idle    time.Duration `yaml:"idle"`
	Total   time.Duration `yaml:"total"`
	Retries *int          `yaml:"retries"`
}
type ModelGatewayConfig struct {
	Chat      GatewayTimeouts `yaml:"chat"`
	Embedding GatewayTimeouts `yaml:"embedding"`
	Rerank    GatewayTimeouts `yaml:"rerank"`
	Backoff   time.Duration   `yaml:"retry_backoff"`
	Breaker   struct {
		Window      time.Duration `yaml:"window"`
		Buckets     int           `yaml:"buckets"`
		MinSamples  int           `yaml:"min_samples"`
		FailureRate float64       `yaml:"failure_rate"`
		Consecutive int           `yaml:"consecutive_failures"`
		Cooldown    time.Duration `yaml:"cooldown"`
		Probes      int           `yaml:"half_open_probes"`
	} `yaml:"breaker"`
	Usage struct {
		Enabled       *bool         `yaml:"enabled"`
		QueueSize     int           `yaml:"queue_size"`
		BatchSize     int           `yaml:"batch_size"`
		FlushInterval time.Duration `yaml:"flush_interval"`
		WriteTimeout  time.Duration `yaml:"write_timeout"`
	} `yaml:"usage"`
}
