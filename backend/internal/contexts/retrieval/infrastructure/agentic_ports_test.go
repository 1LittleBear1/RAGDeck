package infrastructure

import (
	"interview-agents/internal/config"
	"testing"
)

func TestAgenticPortsWithoutModel(t *testing.T) {
	ports := NewAgenticPorts(&config.Config{}, nil, true)
	if ports.Window == nil || ports.Planner != nil || ports.Tree != nil || ports.Reranker != nil {
		t.Fatal(ports)
	}
}
