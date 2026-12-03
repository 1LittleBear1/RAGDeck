package config

import "testing"

func TestRestrictedDiagnostics(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:6060", "[::1]:6060", "localhost:6060"} {
		if _, err := LoopbackAddr(addr); err != nil {
			t.Fatal(err)
		}
	}
	for _, addr := range []string{"0.0.0.0:6060", ":6060", "192.168.1.10:6060", "example.com:80"} {
		if _, err := LoopbackAddr(addr); err == nil {
			t.Fatal(addr)
		}
	}
	for _, env := range []string{"prod", "production", "unknown"} {
		c := Config{}
		c.RAG.Environment = env
		c.Benchmark.StubMode = true
		if c.ValidateDiagnostics() == nil {
			t.Fatal(env)
		}
	}
}
