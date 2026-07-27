package cleaner

import (
	"strings"
	"unicode"
)

// scoreWeights 四维度评分权重
var scoreWeights = struct {
	validChars  float64
	garbleRatio float64
	noiseRatio  float64
	textLength  float64
}{
	validChars:  0.40,
	garbleRatio: 0.30,
	noiseRatio:  0.20,
	textLength:  0.10,
}

// qualityThresholds 质量分级阈值
const (
	qualityHigh   = 0.8 // >= 0.8: 高质量
	qualityMedium = 0.4 // >= 0.4: 中等质量
	// < 0.4: 垃圾文档
)

// ScoreDocumentQuality 对文本做四维度加权评分，返回评分 (0.0-1.0) 和质量等级。
//
// 评分维度:
//
//	有效字符比例 (40%): 中文字符 + ASCII 字母 / 总长度
//	乱码密度     (30%): GBK 乱码特征 + Unicode 替换字符占比
//	格式噪声密度  (20%): HTML 标签 + 空行 + 控制字符占比
//	文本长度     (10%): 过短 (<50字符) 或过长 (>500KB) 降权
func ScoreDocumentQuality(raw string) (float64, string) {
	byteLen := len(raw)
	if byteLen == 0 {
		return 0, "low"
	}
	runes := []rune(raw)
	runeCount := len(runes)

	// 维度 1: 有效字符比例 (40%) — 用 rune 做分母
	validCharScore := calcValidCharScore(runes, runeCount)

	// 维度 2: 乱码密度 (30%) — 用 rune 做分母
	garbleScore := calcGarbleScore(runes, runeCount)

	// 维度 3: 格式噪声密度 (20%) — HTML/空行用 byte，控制字符用 rune
	noiseScore := calcNoiseScore(raw, runes, runeCount)

	// 维度 4: 文本长度 (10%) — 用 byte 长度
	lengthScore := calcLengthScore(byteLen)

	// 加权综合评分
	total := validCharScore*scoreWeights.validChars +
		garbleScore*scoreWeights.garbleRatio +
		noiseScore*scoreWeights.noiseRatio +
		lengthScore*scoreWeights.textLength

	if total > 1.0 {
		total = 1.0
	}
	if total < 0 {
		total = 0
	}

	grade := scoreToGrade(total)
	return total, grade
}

// calcValidCharScore 计算有效字符比例得分。
// 有效字符 = 中文字符 + 字母（所有语言）+ 数字 + 中文标点。
func calcValidCharScore(runes []rune, totalRunes int) float64 {
	validCount := 0
	for _, r := range runes {
		if isGBKGarbleChar(r) {
			continue // GBK 乱码字符不算有效字符
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) || isChinesePunct(r) {
			validCount++
		}
	}
	ratio := float64(validCount) / float64(totalRunes)
	return clampScore(ratio, 0.90, 0.10)
}

// calcGarbleScore 计算乱码密度得分（越高越好 = 乱码越少）。
func calcGarbleScore(runes []rune, totalRunes int) float64 {
	garbleCount := 0
	for i, r := range runes {
		if r == '\uFFFD' {
			garbleCount++
			continue
		}
		if isGBKGarbleChar(r) {
			garbleCount++
			continue
		}
		if isBlockChar(r) && i+1 < len(runes) && isBlockChar(runes[i+1]) {
			garbleCount++
		}
	}
	garbleRatio := float64(garbleCount) / float64(totalRunes)
	if garbleRatio >= 0.20 {
		return 0
	}
	return 1.0 - (garbleRatio / 0.20)
}

// calcNoiseScore 计算格式噪声得分（越高越好 = 噪声越少）。
func calcNoiseScore(raw string, runes []rune, runeCount int) float64 {
	noiseCount := 0

	// HTML 标签
	noiseCount += countHTMLTags(raw)

	// 连续空行: \n{3,}
	blankLineCount := 0
	lines := strings.Split(raw, "\n")
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			blankLineCount++
		} else {
			blankLineCount = 0
		}
		if blankLineCount > 2 {
			noiseCount++
		}
	}

	// 控制字符（\n \t 除外）
	for _, r := range runes {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			noiseCount++
		}
	}

	// 噪声比例基于文本总长度（用 rune 做分母）
	noiseRatio := float64(noiseCount) / float64(runeCount)
	if noiseRatio >= 0.30 {
		return 0
	}
	return 1.0 - (noiseRatio / 0.30)
}

// calcLengthScore 计算文本长度得分。
// 50 字符以下和 500KB 以上降权，中间区间满分。
func calcLengthScore(totalLen int) float64 {
	if totalLen < 50 {
		return float64(totalLen) / 50.0
	}
	if totalLen > 500*1024 { // 500KB
		return 0.5
	}
	return 1.0
}

// countHTMLTags 粗略统计 HTML 标签数量。
func countHTMLTags(raw string) int {
	count := 0
	inTag := false
	for _, r := range raw {
		if r == '<' {
			inTag = true
		} else if r == '>' && inTag {
			count++
			inTag = false
		}
	}
	return count
}

// scoreToGrade 将评分转为质量等级。
func scoreToGrade(score float64) string {
	if score >= qualityHigh {
		return "high"
	}
	if score >= qualityMedium {
		return "medium"
	}
	return "low"
}

// isChinesePunct 判断是否为常用中文标点。
func isChinesePunct(r rune) bool {
	switch r {
	case '\u3002', '\uFF0C', '\u3001', '\uFF1B', '\uFF1A', // 。，、；：
		'\u300C', '\u300D', '\u300E', '\u300F', // 「」『』
		'\u2018', '\u2019', '\u201C', '\u201D', // ''""
		'\uFF08', '\uFF09', '\u3014', '\u3015', // （）〔〕
		'\u2014', '\u2026', '\u2013', '\uFF0E': // — … – .
		return true
	}
	return false
}

// isGBKGarbleChar 判断是否为 GBK→UTF-8 乱码特征字符。
func isGBKGarbleChar(r rune) bool {
	switch r {
	case '锟', '斤', '拷', '烫', '鐢', '銆', '儴', '闄', '姘', '鑳':
		return true
	}
	return false
}

// isBlockChar 判断是否为方块/占位字符。
func isBlockChar(r rune) bool {
	switch r {
	case '■', '□', '▢', '▣':
		return true
	}
	return false
}

// clampScore 将比例转为 0-1 得分。
// fullScore: 达到此比例得满分 1.0
// zeroScore: 低于此比例得 0 分
func clampScore(ratio, fullScore, zeroScore float64) float64 {
	if ratio >= fullScore {
		return 1.0
	}
	if ratio <= zeroScore {
		return 0
	}
	return (ratio - zeroScore) / (fullScore - zeroScore)
}
