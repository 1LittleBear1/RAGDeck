package security

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// AuthorizationFingerprint 对 Authorization 头值生成 SHA-256 指纹（截取前 4 字节），用于日志脱敏。
// 空值返回 "missing"。
func AuthorizationFingerprint(header string) string {
	header = strings.TrimSpace(header)
	if header == "" {
		return "missing"
	}
	sum := sha256.Sum256([]byte(header))
	return "sha256:" + hex.EncodeToString(sum[:4])
}
