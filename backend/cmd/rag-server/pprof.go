package main

import (
	"errors"
	"interview-agents/internal/config"
	"log"
	"net"
	"net/http"
	"net/http/pprof"
	"time"
)

func startPprof(cfg config.ObservabilityConfig) (*http.Server, error) {
	if !cfg.PprofEnabled {
		return nil, nil
	}
	addr, err := config.LoopbackAddr(cfg.PprofAddr)
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /debug/pprof/", pprof.Index)
	mux.HandleFunc("GET /debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("GET /debug/pprof/trace", pprof.Trace)
	mux.HandleFunc("GET /debug/pprof/symbol", pprof.Symbol)
	srv := &http.Server{Handler: mux, Addr: addr, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: time.Minute}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("诊断服务异常退出: %v", err)
		}
	}()
	return srv, nil
}
