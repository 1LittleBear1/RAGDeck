package domain

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCanonicalizeImportURL(t *testing.T) {
	for raw, want := range map[string]string{
		"HTTPS://EXAMPLE.COM:443?b=2&a=3&a=1&UtM_source=x&ref=r&spm=x&gclid=g&fbclid=f#章": "https://example.com/?a=3&a=1&b=2",
		"http://Example.com:80/a%2Fb":         "http://example.com/a%2Fb",
		"https://[2606:4700:4700::1111]:8443": "https://[2606:4700:4700::1111]:8443/",
	} {
		got, hash, err := CanonicalizeImportURL(raw)
		if err != nil || got != want || hash != fmt.Sprintf("%x", sha256.Sum256([]byte(want))) {
			t.Fatalf("%s 得到 %s %s %v", raw, got, hash, err)
		}
	}
	for _, raw := range []string{"file:///etc/passwd", "gopher://127.0.0.1:6379", "ftp://example.com", "http://user:pass@example.com", "https:///path", "//example.com", "http://a\nb", "http://example.com:99999", "http://[::1%25eth0]", "http://a/?x=%GG"} {
		if _, _, err := CanonicalizeImportURL(raw); !errors.Is(err, ErrInvalidImportURL) {
			t.Fatal(raw, err)
		}
	}
}
func TestPublicIPPolicy(t *testing.T) {
	for _, s := range strings.Fields("0.0.0.0 0.1.2.3 127.0.0.1 10.0.0.1 172.16.0.1 192.168.1.1 169.254.169.254 100.64.0.1 192.0.2.1 198.51.100.1 203.0.113.1 198.18.0.2 240.0.0.1 255.255.255.255 224.0.0.1 :: ::1 ::ffff:127.0.0.1 fc00::1 fe80::1 ff02::1 2001:db8::1 100::1 64:ff9b::1 2002::1 3ffe::1 3fff::1") {
		if err := ValidatePublicIP(netip.MustParseAddr(s)); !errors.Is(err, ErrSSRFBlocked) {
			t.Fatal(s, err)
		}
	}
	if !errors.Is(ValidatePublicIP(netip.Addr{}), ErrSSRFBlocked) {
		t.Fatal("空地址必须被拦截")
	}
	for _, s := range []string{"8.8.8.8", "::ffff:8.8.8.8", "2606:4700:4700::1111"} {
		if err := ValidatePublicIP(netip.MustParseAddr(s)); err != nil {
			t.Fatal(s, err)
		}
	}
}
func TestURLFileName(t *testing.T) {
	for _, title := range []string{"../商家:C?\\导入.md", strings.Repeat("店", 250), ""} {
		name := BuildURLDocumentFileName(title, "https://shop.example/rules")
		if strings.ContainsAny(name, `<>:"/\|?*`) || !utf8.ValidString(name) || len(name) > 184 || !strings.HasSuffix(name, ".md") || strings.HasSuffix(name, ".md.md") {
			t.Fatal(name)
		}
		if title == "" && !strings.Contains(name, "shop.example") {
			t.Fatal(name)
		}
	}
}
