package domain

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	DocumentSourceTypeUpload      = "upload"
	DocumentSourceTypeURL         = "url"
	DefaultURLFetchConnectTimeout = 5 * time.Second
	DefaultURLFetchTimeout        = 15 * time.Second
	DefaultURLMaxRedirects        = 3
	DefaultURLMaxBodyBytes        = 5 * 1024 * 1024
	DefaultURLMinContentChars     = 50
	DefaultURLGlobalConcurrency   = 8
	DefaultURLTenantRatePerMin    = 15
)

var (
	ErrInvalidImportURL          = errors.New("请输入有效的 HTTP 或 HTTPS 网页链接")
	ErrSSRFBlocked               = errors.New("该链接指向受限内网或保留地址，已被安全策略拦截")
	ErrURLContentTypeUnsupported = errors.New("仅支持 HTML、纯文本和 Markdown 网页")
	ErrURLBodyTooLarge           = errors.New("网页内容超过大小上限")
	ErrURLContentInsufficient    = errors.New("未能提取到足够正文，该页面可能需要登录或依赖动态渲染，建议导出为 PDF/Markdown 后上传")
	ErrURLFetchRateLimited       = errors.New("网页抓取请求过于频繁，请稍后重试")
	ErrURLFetchFailed            = errors.New("网页抓取失败")
)

type FetchedWebPage struct {
	FinalURL, CanonicalURL, Title, Markdown, ContentType string
	ContentChars                                         int
}
type URLFetcherPort interface {
	Fetch(context.Context, string) (FetchedWebPage, error)
}

// 部分 Go 版本会在解析 URL 时直接拒绝方括号内的 IPv4 映射地址。
// 只归一化整个主机字面量，让它走与普通 IPv4 完全相同的拨号校验。
var mappedHost = regexp.MustCompile(`(?i)^https?://\[([a-f0-9:.]+)\](:[0-9]+)?([/?#]|$)`)

// CanonicalizeImportURL 保留业务查询参数和转义路径，以稳定的链接标识文档。
func CanonicalizeImportURL(raw string) (string, string, error) {
	raw = strings.TrimSpace(raw)
	if m := mappedHost.FindStringSubmatchIndex(raw); m != nil {
		ip, parseErr := netip.ParseAddr(raw[m[2]:m[3]])
		if parseErr == nil && ip.Is4In6() {
			raw = raw[:m[2]-1] + ip.Unmap().String() + raw[m[3]+1:]
		}
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Hostname() == "" || strings.ContainsAny(u.Host, "%\\") || strings.IndexFunc(u.Host, unicode.IsControl) >= 0 {
		return "", "", ErrInvalidImportURL
	}
	host := strings.ToLower(u.Hostname())
	if strings.HasPrefix(u.Host, "[") || strings.Contains(host, ":") {
		addr, e := netip.ParseAddr(host)
		if e != nil || !addr.Is6() || !strings.HasPrefix(u.Host, "[") {
			return "", "", ErrInvalidImportURL
		}
		host = "[" + addr.String() + "]"
	}
	port := u.Port()
	if strings.HasSuffix(u.Host, ":") {
		return "", "", ErrInvalidImportURL
	}
	if port != "" {
		n, e := strconv.ParseUint(port, 10, 16)
		if e != nil || n == 0 {
			return "", "", ErrInvalidImportURL
		}
		if !(n == 80 && u.Scheme == "http" || n == 443 && u.Scheme == "https") {
			host += ":" + strconv.FormatUint(n, 10)
		}
	}
	u.Host = host
	u.Fragment = ""
	u.RawFragment = ""
	if u.Path == "" {
		u.Path = "/"
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", "", ErrInvalidImportURL
	}
	for k := range q {
		key := strings.ToLower(k)
		if strings.HasPrefix(key, "utm_") || key == "spm" || key == "fbclid" || key == "gclid" || key == "ref" {
			q.Del(k)
		}
	}
	u.RawQuery = q.Encode()
	u.ForceQuery = false
	canonical := u.String()
	if len(canonical) > 2048 {
		return "", "", ErrInvalidImportURL
	}
	digest := sha256.Sum256([]byte(canonical))
	return canonical, hex.EncodeToString(digest[:]), nil
}

// 除标准库识别的非公网地址外，拒绝特殊用途、过渡机制和云平台服务地址。
var restrictedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("168.63.129.16/32"),
	netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("3fff::/20"), netip.MustParsePrefix("3ffe::/16"),
}
var globalIPv6 = netip.MustParsePrefix("2000::/3")

func ValidatePublicIP(ip netip.Addr) error {
	if ip.Zone() != "" {
		return ErrSSRFBlocked
	}
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || (ip.Is6() && !globalIPv6.Contains(ip)) {
		return ErrSSRFBlocked
	}
	for _, p := range restrictedPrefixes {
		if p.Contains(ip) {
			return ErrSSRFBlocked
		}
	}
	return nil
}

func BuildURLDocumentFileName(title, canonicalURL string) string {
	if strings.TrimSpace(title) == "" {
		u, err := url.Parse(canonicalURL)
		if err == nil {
			title = u.Hostname() + strings.TrimRight(u.Path, "/")
		}
	}
	title = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '-'
		}
		return r
	}, title)
	title = strings.Trim(strings.TrimSpace(title), ". ")
	if strings.HasSuffix(strings.ToLower(title), ".md") {
		title = title[:len(title)-3]
	}
	// 为对象存储键的知识库前缀和随机串留出字节空间。
	if len(title) > 180 {
		end := 180
		for !utf8.RuneStart(title[end]) {
			end--
		}
		title = title[:end]
	}
	if title == "" {
		title = "网页"
	}
	return title + ".md"
}
