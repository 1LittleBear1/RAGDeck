package config

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
)

type ObservabilityConfig struct {
	PprofEnabled bool   `yaml:"pprof_enabled"`
	PprofAddr    string `yaml:"pprof_addr"`
}
type BenchmarkConfig struct {
	StubMode bool `yaml:"stub_mode"`
	EmbedMS  int  `yaml:"embed_ms"`
	RerankMS int  `yaml:"rerank_ms"`
}

// LoopbackAddr 将 localhost 固定为回环 IP，监听时不依赖主机名解析。
func LoopbackAddr(addr string) (string, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "", err
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return "", fmt.Errorf("诊断端口无效: %q", port)
	}
	if strings.EqualFold(host, "localhost") {
		host = "127.0.0.1"
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return "", fmt.Errorf("诊断地址须为回环地址: %q", host)
	}
	return net.JoinHostPort(ip.String(), strconv.Itoa(n)), nil
}
func (c *Config) ValidateDiagnostics() error {
	if c.Observability.PprofAddr != "" || c.Observability.PprofEnabled {
		if _, err := LoopbackAddr(c.Observability.PprofAddr); err != nil {
			return err
		}
	}
	if c.Benchmark.StubMode {
		switch normalizeRAGEnv(c.RAG.Environment) {
		case "dev", "staging":
		default:
			return fmt.Errorf("环境 %q 禁止启用压测桩", c.RAG.Environment)
		}
	}
	if c.Benchmark.EmbedMS < 0 || c.Benchmark.RerankMS < 0 || c.Benchmark.EmbedMS > 60000 || c.Benchmark.RerankMS > 60000 {
		return fmt.Errorf("压测桩延迟须在 0 至 60000 毫秒之间")
	}
	return nil
}
func (c *Config) configureDiagnostics() error {
	if c.Observability.PprofAddr == "" {
		c.Observability.PprofAddr = "127.0.0.1:6060"
	}
	if addr, ok := os.LookupEnv("RAG_PPROF_ADDR"); ok {
		c.Observability.PprofAddr = addr
	}
	for key, dest := range map[string]*bool{"RAG_PPROF_ENABLED": &c.Observability.PprofEnabled, "RAG_BENCH_STUB_MODE": &c.Benchmark.StubMode} {
		if v, ok, err := readEnvBool(key); err != nil {
			return err
		} else if ok {
			*dest = v
		}
	}
	for key, dest := range map[string]*int{"RAG_BENCH_EMBED_MS": &c.Benchmark.EmbedMS, "RAG_BENCH_RERANK_MS": &c.Benchmark.RerankMS} {
		if v, ok, err := readEnvInt(key); err != nil {
			return err
		} else if ok {
			*dest = v
		}
	}
	return c.ValidateDiagnostics()
}
