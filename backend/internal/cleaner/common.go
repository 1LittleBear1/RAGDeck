package cleaner

import (
	"strings"
	"unicode"
)

// normalizeEncoding 编码标准化：统一换行符、移除 BOM/NULL/不可见控制字符、统一空格。
func normalizeEncoding(raw string) string {
	// 1. 移除 BOM 头
	raw = strings.TrimPrefix(raw, "\xEF\xBB\xBF")

	// 2. 统一换行符: \r\n → \n, \r → \n
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")

	// 3. 移除 NULL 字符
	raw = strings.ReplaceAll(raw, "\x00", "")

	// 4. 移除不可见控制字符（保留 \n 和 \t）
	var builder strings.Builder
	builder.Grow(len(raw))
	for _, r := range raw {
		if r == '\n' || r == '\t' {
			builder.WriteRune(r)
		} else if unicode.IsControl(r) {
			// 跳过其他控制字符
		} else {
			builder.WriteRune(r)
		}
	}

	return builder.String()
}

// compressBlankLines 连续空行压缩：超过 maxBlank 个连续空行合并为 2 个。
func compressBlankLines(raw string, maxBlank int) string {
	if maxBlank <= 0 {
		maxBlank = 3
	}
	lines := strings.Split(raw, "\n")
	result := make([]string, 0, len(lines))
	blankCount := 0

	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			blankCount++
			if blankCount <= 2 {
				result = append(result, line)
			}
			// 超过 2 个空行则跳过（已合并为 2 个）
		} else {
			blankCount = 0
			result = append(result, line)
		}
	}

	return strings.Join(result, "\n")
}

// trimTrailingSpaces 移除每行的行尾空白字符。
func trimTrailingSpaces(raw string) string {
	lines := strings.Split(raw, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t")
	}
	return strings.Join(lines, "\n")
}

// removeLeadingBlankLines 移除文本开头的空行。
func removeLeadingBlankLines(raw string) string {
	return strings.TrimLeft(raw, "\n")
}

// removeTrailingBlankLines 移除文本末尾的空行。
func removeTrailingBlankLines(raw string) string {
	return strings.TrimRight(raw, "\n")
}

// universalClean 通用清洗流程：编码标准化 + 空行压缩 + 空白清理。
// 返回清洗后的文本和报告。
func universalClean(raw string, opts CleanOptions) (string, *CleanReport) {
	report := &CleanReport{
		OriginalLength: len(raw),
	}

	current := raw

	// Step 1: 编码标准化
	before := len(current)
	current = normalizeEncoding(current)
	report.AddStep("encoding_normalization", before, len(current), "统一换行符、移除BOM/NULL/控制字符")

	// Step 2: 连续空行压缩
	before = len(current)
	current = compressBlankLines(current, opts.MaxConsecutiveBlankLines)
	report.AddStep("blank_lines_compression", before, len(current), "连续空行压缩")

	// Step 3: 行尾空白清理
	before = len(current)
	current = trimTrailingSpaces(current)
	report.AddStep("trailing_spaces_trim", before, len(current), "行尾空白清理")

	// Step 4: 移除首尾空行
	before = len(current)
	current = removeLeadingBlankLines(current)
	current = removeTrailingBlankLines(current)
	report.AddStep("leading_trailing_blank_lines", before, len(current), "移除首尾空行")

	report.CleanedLength = len(current)
	report.Finalize()

	return current, report
}
