package main

import (
	"context"
	"interview-agents/internal/config"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
)

func TestPprofLifecycle(t *testing.T) {
	if s, err := startPprof(config.ObservabilityConfig{}); s != nil || err != nil {
		t.Fatal(s, err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	if err = ln.Close(); err != nil {
		t.Fatal(err)
	}
	srv, err := startPprof(config.ObservabilityConfig{PprofEnabled: true, PprofAddr: addr})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := srv.Shutdown(context.Background()); err != nil {
			t.Error(err)
		}
	}()
	res, err := http.Get("http://" + addr + "/debug/pprof/")
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(res.Body)
	if closeErr := res.Body.Close(); closeErr != nil {
		t.Error(closeErr)
	}
	if err != nil || res.StatusCode != 200 || !strings.Contains(string(data), "goroutine") {
		t.Fatalf("诊断响应 %d: %v", res.StatusCode, err)
	}
}
