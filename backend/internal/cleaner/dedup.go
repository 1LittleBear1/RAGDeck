package cleaner

import (
	"crypto/sha256"
	"encoding/binary"
	"hash/fnv"
	"math/bits"
	"strings"
	"unicode"
)

// SimHashFingerprint 64 位 SimHash 指纹。
type SimHashFingerprint uint64

// HammingDistance 计算两个 SimHash 指纹的汉明距离（不同 bit 数）。
func (f SimHashFingerprint) HammingDistance(other SimHashFingerprint) int {
	return bits.OnesCount64(uint64(f) ^ uint64(other))
}

// ComputeSimHash 对文本计算 64 位 SimHash。
// 参考 Google 经典 SimHash 算法。
func ComputeSimHash(text string) SimHashFingerprint {
	features := extractFeatures(text)
	if len(features) == 0 {
		return 0
	}

	var vector [64]int

	for _, feature := range features {
		h := fnv.New64a()
		h.Write([]byte(feature))
		hash := h.Sum64()

		// 对每个 bit 加权投票
		for i := 0; i < 64; i++ {
			bit := (hash >> i) & 1
			if bit == 1 {
				vector[i]++
			} else {
				vector[i]--
			}
		}
	}

	// 生成二进制指纹
	var fingerprint uint64
	for i := 0; i < 64; i++ {
		if vector[i] > 0 {
			fingerprint |= 1 << i
		}
	}
	return SimHashFingerprint(fingerprint)
}

// extractFeatures 从文本中提取特征（n-gram token）。
// 中文：2-gram 字符级；英文：单词级。
func extractFeatures(text string) []string {
	// 统一 tokenize
	tokens := tokenize(text)
	if len(tokens) == 0 {
		return nil
	}

	// 去重 + n-gram
	seen := make(map[string]struct{})
	var features []string

	for i := 0; i < len(tokens); i++ {
		// unigram
		if _, ok := seen[tokens[i]]; !ok {
			seen[tokens[i]] = struct{}{}
			features = append(features, tokens[i])
		}
		// bigram
		if i+1 < len(tokens) {
			bigram := tokens[i] + " " + tokens[i+1]
			if _, ok := seen[bigram]; !ok {
				seen[bigram] = struct{}{}
				features = append(features, bigram)
			}
		}
	}

	return features
}

// tokenize 将文本分割为 token 序列。
// 中文按字分割，英文按空格分词。
func tokenize(text string) []string {
	var tokens []string
	var current []rune

	flush := func() {
		if len(current) > 0 {
			s := strings.ToLower(string(current))
			if len(s) >= 1 {
				tokens = append(tokens, s)
			}
			current = nil
		}
	}

	for _, r := range text {
		if unicode.Is(unicode.Han, r) {
			// 中文字符单独成 token
			flush()
			tokens = append(tokens, string(r))
		} else if unicode.IsLetter(r) || unicode.IsDigit(r) {
			current = append(current, r)
		} else {
			flush()
		}
	}
	flush()

	return tokens
}

// ExactHash 计算文本的 SHA-256 哈希（用于精确去重）。
func ExactHash(text string) string {
	h := sha256.Sum256([]byte(text))
	return string(h[:])
}

// ExactHashHex 计算文本的 SHA-256 哈希的十六进制表示。
func ExactHashHex(text string) string {
	hash := sha256.Sum256([]byte(text))
	return binaryToHex(hash[:])
}

func binaryToHex(data []byte) string {
	const hexChars = "0123456789abcdef"
	result := make([]byte, len(data)*2)
	for i, b := range data {
		result[i*2] = hexChars[b>>4]
		result[i*2+1] = hexChars[b&0x0f]
	}
	return string(result)
}

// DedupResult 去重检查结果。
type DedupResult struct {
	IsDuplicate bool               `json:"is_duplicate"`
	MatchDocID  *uint64            `json:"match_doc_id,omitempty"`
	MatchHash   string             `json:"match_hash,omitempty"`
	Similarity  float64            `json:"similarity"` // 0-1, 越大越相似
	SimHash     SimHashFingerprint `json:"simhash"`
	ExactHash   string             `json:"exact_hash"`
}

// DedupChecker 去重检查器。
type DedupChecker struct {
	// 已知文档的 SimHash 指纹池
	knownFingerprints []SimHashFingerprint
	// 已知文档的精确哈希池
	knownExactHashes map[string]uint64 // hash → document_id
}

// NewDedupChecker 创建去重检查器。
func NewDedupChecker(knownFingerprints []SimHashFingerprint, knownExactHashes map[string]uint64) *DedupChecker {
	return &DedupChecker{
		knownFingerprints: knownFingerprints,
		knownExactHashes:  knownExactHashes,
	}
}

// Check 检查文本是否与已知文档重复。
// exactThreshold   - 精确匹配阈值（哈希比对）
// simhashThreshold - SimHash 汉明距离阈值（越低越严格，一般 3-6）
func (c *DedupChecker) Check(text string, exactThreshold, simhashThreshold int) *DedupResult {
	result := &DedupResult{
		SimHash:   ComputeSimHash(text),
		ExactHash: ExactHashHex(text),
	}

	// 1. 精确去重：SHA-256 全量比对
	if docID, ok := c.knownExactHashes[result.ExactHash]; ok {
		result.IsDuplicate = true
		result.MatchDocID = &docID
		result.MatchHash = result.ExactHash
		result.Similarity = 1.0
		return result
	}

	// 2. 近似去重：SimHash 汉明距离
	if len(c.knownFingerprints) == 0 {
		result.Similarity = 0
		return result
	}

	minDist := 64 // 最大可能汉明距离
	var bestMatch SimHashFingerprint
	for _, fp := range c.knownFingerprints {
		dist := result.SimHash.HammingDistance(fp)
		if dist < minDist {
			minDist = dist
			bestMatch = fp
		}
	}

	// 相似度 = 1 - 汉明距离/64
	result.Similarity = 1.0 - float64(minDist)/64.0

	if minDist <= simhashThreshold {
		result.IsDuplicate = true
		_ = bestMatch // 记录相似指纹
	}

	return result
}

// HashToUint64 将 []byte 哈希转为 uint64（用于存储）。
func HashToUint64(hash []byte) uint64 {
	if len(hash) < 8 {
		var padded [8]byte
		copy(padded[:], hash)
		return binary.LittleEndian.Uint64(padded[:])
	}
	return binary.LittleEndian.Uint64(hash[:8])
}
