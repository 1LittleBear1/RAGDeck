package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const apiKeyKBScopePrefix = "kb:"

const (
	APIKeyPrefix = "rag_"
	APIKeyLength = 32 // 随机部分长度
)

// GenerateAPIKey 生成 API Key
// 返回: 明文 key, key_hash, key_prefix
func GenerateAPIKey() (string, string, string, error) {
	// 生成随机字节
	randomBytes := make([]byte, APIKeyLength)
	if _, err := rand.Read(randomBytes); err != nil {
		return "", "", "", fmt.Errorf("generate random: %w", err)
	}

	// 构造 key
	key := APIKeyPrefix + hex.EncodeToString(randomBytes)

	// 计算 hash
	hash := sha256.Sum256([]byte(key))
	keyHash := hex.EncodeToString(hash[:])

	// 取前缀
	keyPrefix := key[:12] + "..."

	return key, keyHash, keyPrefix, nil
}

// HashAPIKey 计算 API Key 的 hash
func HashAPIKey(key string) string {
	hash := sha256.Sum256([]byte(key))
	return hex.EncodeToString(hash[:])
}

// ValidateAPIKeyFormat 校验 API Key 格式
func ValidateAPIKeyFormat(key string) bool {
	return strings.HasPrefix(key, APIKeyPrefix) && len(key) >= len(APIKeyPrefix)+10
}

// FormatPermissions 格式化权限为 JSON 字符串
func FormatPermissions(permissions []string) string {
	if len(permissions) == 0 {
		return "[]"
	}
	bytes, err := json.Marshal(permissions)
	if err != nil {
		return "[]"
	}
	return string(bytes)
}

// ParsePermissions 解析权限 JSON 字符串
func ParsePermissions(permissionsStr string) []string {
	if permissionsStr == "" {
		return []string{}
	}
	var permissions []string
	if err := json.Unmarshal([]byte(permissionsStr), &permissions); err != nil {
		return []string{}
	}
	return permissions
}

// EncodeAPIKeyPermissions 将外部权限与 KB scope 编码到现有 Permissions JSON。
func EncodeAPIKeyPermissions(permissions []string, kbIDs []uint64) string {
	encoded := append([]string(nil), permissions...)
	for _, kbID := range kbIDs {
		encoded = append(encoded, fmt.Sprintf("kb:%d:read", kbID))
	}
	return FormatPermissions(encoded)
}

// ExternalAPIKeyPermissions 过滤仅供服务端鉴权使用的内部 token。
func ExternalAPIKeyPermissions(permissionsStr string) []string {
	result := make([]string, 0)
	for _, permission := range ParsePermissions(permissionsStr) {
		if !strings.HasPrefix(permission, apiKeyKBScopePrefix) {
			result = append(result, permission)
		}
	}
	return result
}

// APIKeyKBIDs 从 Permissions JSON 读取按首次出现顺序去重的 KB scope。
func APIKeyKBIDs(permissionsStr string) []uint64 {
	return APIKeyReadKBIDs(ParsePermissions(permissionsStr))
}

// APIKeyReadKBIDs 从上下文中已解析的权限声明提取知识库读取范围。
func APIKeyReadKBIDs(permissions []string) []uint64 {
	result := make([]uint64, 0)
	seen := make(map[uint64]struct{})
	for _, permission := range permissions {
		if !strings.HasPrefix(permission, apiKeyKBScopePrefix) || !strings.HasSuffix(permission, ":read") {
			continue
		}
		rawID := strings.TrimSuffix(strings.TrimPrefix(permission, apiKeyKBScopePrefix), ":read")
		kbID, err := strconv.ParseUint(rawID, 10, 64)
		if err != nil || kbID == 0 {
			continue
		}
		if _, exists := seen[kbID]; exists {
			continue
		}
		seen[kbID] = struct{}{}
		result = append(result, kbID)
	}
	return result
}

func HasAPIKeyPermission(permissions []string, required string) bool {
	for _, permission := range permissions {
		if permission == required {
			return true
		}
	}
	return false
}

func HasAPIKeyKBReadScope(permissions []string, kbID uint64) bool {
	want := fmt.Sprintf("kb:%d:read", kbID)
	return HasAPIKeyPermission(permissions, want)
}

// IsAPIKeyExpired 检查 API Key 是否过期
func IsAPIKeyExpired(expiresAt *time.Time) bool {
	if expiresAt == nil {
		return false // 永不过期
	}
	return time.Now().After(*expiresAt)
}
