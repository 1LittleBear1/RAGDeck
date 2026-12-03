package infrastructure

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"interview-agents/internal/contexts/kb/domain"
)

// SafeURLFetcher 每次连接只使用本次解析并完成校验的 IP，保留原域名供 Host 和 TLS 校验使用。
type SafeURLFetcher struct {
	client       *http.Client
	lookupIPAddr func(context.Context, string) ([]net.IPAddr, error)
	dial         func(context.Context, string, string) (net.Conn, error)
}

func NewSafeURLFetcher() *SafeURLFetcher {
	dialer := &net.Dialer{Timeout: domain.DefaultURLFetchConnectTimeout}
	f := &SafeURLFetcher{lookupIPAddr: net.DefaultResolver.LookupIPAddr, dial: dialer.DialContext}
	f.client = &http.Client{
		Timeout:       domain.DefaultURLFetchTimeout,
		CheckRedirect: checkImportRedirect,
		Transport: &http.Transport{
			Proxy:                  nil,
			DialContext:            f.safeDialContext,
			TLSHandshakeTimeout:    domain.DefaultURLFetchConnectTimeout,
			ResponseHeaderTimeout:  10 * time.Second,
			DisableKeepAlives:      true,
			MaxResponseHeaderBytes: 64 * 1024,
		},
	}
	return f
}

func (f *SafeURLFetcher) safeDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, domain.DefaultURLFetchConnectTimeout)
	defer cancel()
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	var addrs []netip.Addr
	if literal, e := netip.ParseAddr(host); e == nil {
		addrs = append(addrs, literal)
	} else {
		ips, err := f.lookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		for _, ip := range ips {
			addr, ok := netip.AddrFromSlice(ip.IP)
			if !ok || ip.Zone != "" {
				return nil, domain.ErrSSRFBlocked
			}
			addrs = append(addrs, addr.Unmap())
		}
	}
	// 全部候选通过后再连接，禁止先尝试其中的公网地址。
	for _, ip := range addrs {
		if err := domain.ValidatePublicIP(ip); err != nil {
			return nil, err
		}
	}
	if len(addrs) == 0 {
		return nil, errors.New("域名未解析到地址")
	}
	for _, ip := range addrs {
		var conn net.Conn
		conn, err = f.dial(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
		if err == nil {
			return conn, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	return nil, err
}

func checkImportRedirect(req *http.Request, via []*http.Request) error {
	if len(via) > domain.DefaultURLMaxRedirects {
		return fmt.Errorf("%w：重定向次数超限", domain.ErrURLFetchFailed)
	}
	if _, _, err := domain.CanonicalizeImportURL(req.URL.String()); err != nil {
		return domain.ErrSSRFBlocked
	}
	req.Header.Del("Authorization")
	req.Header.Del("Cookie")
	req.Header.Del("Referer")
	return nil
}

func (f *SafeURLFetcher) Fetch(ctx context.Context, rawURL string) (page domain.FetchedWebPage, err error) {
	canonical, _, err := domain.CanonicalizeImportURL(rawURL)
	if err != nil {
		return page, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, canonical, nil)
	if err != nil {
		return page, domain.ErrInvalidImportURL
	}
	resp, err := f.client.Do(req)
	if err != nil {
		if errors.Is(err, domain.ErrSSRFBlocked) {
			return page, domain.ErrSSRFBlocked
		}
		return page, fmt.Errorf("%w：%w", domain.ErrURLFetchFailed, err)
	}
	defer func() {
		if e := resp.Body.Close(); e != nil && err == nil {
			err = fmt.Errorf("%w：%w", domain.ErrURLFetchFailed, e)
		}
	}()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return page, fmt.Errorf("%w：HTTP %d", domain.ErrURLFetchFailed, resp.StatusCode)
	}
	contentType := resp.Header.Get("Content-Type")
	var mediaType, encoding string
	if contentType != "" {
		mt, params, e := mime.ParseMediaType(contentType)
		if e != nil || (mt != "text/html" && mt != "text/plain" && mt != "text/markdown") {
			return page, domain.ErrURLContentTypeUnsupported
		}
		mediaType, encoding = mt, params["charset"]
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, domain.DefaultURLMaxBodyBytes+1))
	if err != nil {
		return page, fmt.Errorf("%w：%w", domain.ErrURLFetchFailed, err)
	}
	if len(body) > domain.DefaultURLMaxBodyBytes {
		return page, domain.ErrURLBodyTooLarge
	}
	if mediaType == "" {
		mediaType, _, _ = strings.Cut(http.DetectContentType(body), ";")
		if mediaType != "text/html" && mediaType != "text/plain" {
			return page, domain.ErrURLContentTypeUnsupported
		}
	}
	final := resp.Request.URL.String()
	canonical, _, err = domain.CanonicalizeImportURL(final)
	if err != nil {
		return page, err
	}
	page, err = extractPage(bytes.TrimPrefix(body, []byte{0xef, 0xbb, 0xbf}), mediaType, encoding)
	page.FinalURL = final
	page.CanonicalURL = canonical
	return page, err
}
