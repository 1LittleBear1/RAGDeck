package infrastructure

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"interview-agents/internal/contexts/kb/domain"
)

func TestURLDialRejectsBeforeConnect(t *testing.T) {
	f := NewSafeURLFetcher()
	f.lookupIPAddr = func(ctx context.Context, host string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("8.8.8.8")}, {IP: net.ParseIP("127.0.0.1")}}, nil
	}
	var calls atomic.Int32
	f.dial = func(context.Context, string, string) (net.Conn, error) {
		calls.Add(1)
		return nil, errors.New("禁止实际拨号")
	}
	for _, target := range []string{"http://mixed.example/", "http://localhost/admin", "http://127.0.0.1:8899", "http://10.0.0.1", "http://172.16.0.1", "http://192.168.1.1", "http://169.254.169.254/latest/meta-data/", "http://100.64.0.1", "http://[::1]/", "http://[::ffff:127.0.0.1]/"} {
		if _, err := f.Fetch(context.Background(), target); !errors.Is(err, domain.ErrSSRFBlocked) {
			t.Fatal(target, err)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("被拒绝的地址进入了底层拨号")
	}
	for _, lookup := range []func(context.Context, string) ([]net.IPAddr, error){
		func(context.Context, string) ([]net.IPAddr, error) { return nil, nil },
		func(context.Context, string) ([]net.IPAddr, error) { return nil, errors.New("解析失败") },
	} {
		f.lookupIPAddr = lookup
		if _, err := f.Fetch(context.Background(), "http://shop.example"); !errors.Is(err, domain.ErrURLFetchFailed) {
			t.Fatal(err)
		}
	}
}

func TestURLFetchTransport(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	content := strings.Repeat("售后政策", 20)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body string
		switch r.URL.Path {
		case "/blocked":
			http.Redirect(w, r, "http://127.0.0.1/secret", 302)
			return
		case "/loop":
			http.Redirect(w, r, "/loop", 302)
			return
		case "/start":
			http.Redirect(w, r, "/page?utm_source=test", 302)
			return
		case "/slow":
			<-r.Context().Done()
			return
		case "/status":
			w.WriteHeader(503)
			return
		case "/large":
			w.Header().Set("Content-Type", "text/plain")
			body = strings.Repeat("x", domain.DefaultURLMaxBodyBytes+1)
		case "/blob", "/image":
			w.Header().Set("Content-Type", map[string]string{"/blob": "application/octet-stream", "/image": "image/png"}[r.URL.Path])
		case "/sniff":
			w.Header()["Content-Type"] = nil
			body = content
		case "/sniffblob":
			w.Header()["Content-Type"] = nil
			body = "\x00\x01\x02"
		default:
			w.Header().Set("Content-Type", "text/html")
			body = "<title>商家手册</title><main><h1>售后</h1><p>" + content + "</p></main>"
		}
		if _, err := io.WriteString(w, body); err != nil && r.Context().Err() == nil {
			t.Errorf("写入测试响应失败：%v", err)
		}
	}))
	defer srv.Close()
	f := NewSafeURLFetcher()
	var lookups, dials atomic.Int32
	f.lookupIPAddr = func(context.Context, string) ([]net.IPAddr, error) {
		lookups.Add(1)
		return []net.IPAddr{{IP: net.ParseIP("8.8.8.8")}}, nil
	}
	// 仅在测试底层把已验证的数字地址接到本机固定响应，生产路径没有白名单开关。
	f.dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr != "8.8.8.8:80" {
			return nil, errors.New("拨号地址未经校验")
		}
		dials.Add(1)
		return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
	}
	fetch := func(path string) (domain.FetchedWebPage, error) {
		return f.Fetch(context.Background(), "http://shop.example"+path)
	}
	page, err := fetch("/start")
	if err != nil || page.CanonicalURL != "http://shop.example/page" || page.FinalURL != "http://shop.example/page?utm_source=test" || page.Title != "商家手册" || !strings.Contains(page.Markdown, "# 售后") || lookups.Load() != 2 || dials.Load() != 2 {
		t.Fatal(page, err, lookups.Load(), dials.Load())
	}
	for path, want := range map[string]error{"/blocked": domain.ErrSSRFBlocked, "/loop": domain.ErrURLFetchFailed, "/large": domain.ErrURLBodyTooLarge, "/blob": domain.ErrURLContentTypeUnsupported, "/image": domain.ErrURLContentTypeUnsupported, "/status": domain.ErrURLFetchFailed, "/sniffblob": domain.ErrURLContentTypeUnsupported} {
		if _, err := fetch(path); !errors.Is(err, want) {
			t.Fatal(path, err)
		}
	}
	if p, err := fetch("/sniff"); err != nil || p.ContentType != "text/plain" || p.Markdown != content {
		t.Fatal(p, err)
	}
	f.client.Timeout = 100 * time.Millisecond
	if _, err := fetch("/slow"); !errors.Is(err, domain.ErrURLFetchFailed) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}

func TestURLDialDeadline(t *testing.T) {
	f := NewSafeURLFetcher()
	f.dial = func(ctx context.Context, network, addr string) (net.Conn, error) { <-ctx.Done(); return nil, ctx.Err() }
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := f.safeDialContext(ctx, "tcp", "8.8.8.8:80"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}

func TestRedirectCredentialsAndLimit(t *testing.T) {
	req, err := http.NewRequest("GET", "https://shop.example", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "fixture")
	req.Header.Set("Cookie", "fixture")
	if err := checkImportRedirect(req, make([]*http.Request, 3)); err != nil || len(req.Header) != 0 {
		t.Fatal(err, req.Header)
	}
	if err := checkImportRedirect(req, make([]*http.Request, 4)); !errors.Is(err, domain.ErrURLFetchFailed) {
		t.Fatal(err)
	}
	req.URL.Scheme = "file"
	if err := checkImportRedirect(req, nil); !errors.Is(err, domain.ErrSSRFBlocked) {
		t.Fatal(err)
	}
}
