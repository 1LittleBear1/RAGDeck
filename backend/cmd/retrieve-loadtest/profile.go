package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

func profileURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.Port() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" && u.Path != "/" {
		return "", errors.New("pprof 需要独立的回环 HTTP 地址")
	}
	host := u.Hostname()
	if host == "localhost" {
		host = "127.0.0.1"
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return "", errors.New("pprof 仅允许回环地址")
	}
	return "http://" + net.JoinHostPort(ip.String(), u.Port()), nil
}
func capture(ctx context.Context, raw, dir string, seconds int) error {
	base, err := profileURL(raw)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	client := &http.Client{Timeout: time.Duration(seconds+10) * time.Second, Transport: &http.Transport{}, CheckRedirect: noRedirect}
	defer client.CloseIdleConnections()
	// 等稳态并发建连后并行采集，使三个样本属于同一档位。
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Second):
	}
	paths := map[string]string{"cpu": "profile?seconds=" + fmt.Sprint(seconds), "heap": "heap", "goroutine": "goroutine"}
	results := make(chan error, len(paths))
	for name, path := range paths {
		go func() {
			results <- saveProfile(ctx, client, base+"/debug/pprof/"+path, filepath.Join(dir, name+".pprof"))
		}()
	}
	var issues []error
	for range paths {
		issues = append(issues, <-results)
	}
	return errors.Join(issues...)
}
func saveProfile(ctx context.Context, client *http.Client, address, path string) error {
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return err
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	data, readErr := io.ReadAll(io.LimitReader(res.Body, (64<<20)+1))
	if err = errors.Join(readErr, res.Body.Close()); err != nil {
		return err
	}
	if res.StatusCode != 200 || len(data) < 2 || len(data) > 64<<20 || data[0] != 0x1f || data[1] != 0x8b {
		return fmt.Errorf("%s 收到无效性能快照 (HTTP %d)", path, res.StatusCode)
	}
	return os.WriteFile(path, data, 0600)
}
