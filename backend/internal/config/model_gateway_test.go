package config

import (
	"gopkg.in/yaml.v3"
	"testing"
	"time"
)

func TestModelGatewayConfig(t *testing.T) {
	var cfg Config
	err := yaml.Unmarshal([]byte("model_gateway:\n  chat: {ttft: 1s, retries: 0}\n  usage: {enabled: false, queue_size: 2}\n"), &cfg)
	if err != nil {
		t.Fatal(err)
	}
	c := cfg.ModelGateway
	if c.Chat.TTFT != time.Second || c.Chat.Retries == nil || *c.Chat.Retries != 0 || c.Usage.Enabled == nil || *c.Usage.Enabled || c.Usage.QueueSize != 2 {
		t.Fatal(c)
	}
}
