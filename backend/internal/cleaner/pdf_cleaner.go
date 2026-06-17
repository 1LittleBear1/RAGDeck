package cleaner

import (
	"context"
	"regexp"
	"strings"
	"unicode"
)

// PDFCleaner PDF 专用清洗器。
// Phase 3 实现：页眉页脚检测、断行合并、乱码字符过滤。
type PDFCleaner struct{}

// NewPDFCleaner 创建 PDF 清洗器。
func NewPDFCleaner() *PDFCleaner {
	return &PDFCleaner{}
}

// FileType 返回 "pdf"。
func (c *PDFCleaner) FileType() string {
	return "pdf"
}

// Clean 执行 PDF 专用清洗流程：
//  1. 编码标准化 + 通用清洗（复用 universalClean）
//  2. 页眉页脚检测与移除
//  3. 断行合并
//  4. 乱码字符过滤
func (c *PDFCleaner) Clean(ctx context.Context, raw string, opts CleanOptions) (string, *CleanReport, error) {
	_ = ctx

	if raw == "" {
		return "", &CleanReport{OriginalLength: 0, CleanedLength: 0, QualityScore: 0, Warnings: []string{"PDF text is empty"}}, nil
	}

	// Step 0: 通用清洗
	cleaned, report := universalClean(raw, opts)

	// Step 1: 页眉页脚移除
	if opts.RemoveHeaderFooter {
		before := len(cleaned)
		cleaned = removePDFHeaderFooter(cleaned)
		report.AddStep("pdf_header_footer_removal", before, len(cleaned), "移除PDF页眉页脚/页码")
	}

	// Step 2: 断行合并
	if opts.MergeBrokenLines {
		before := len(cleaned)
		cleaned = mergeBrokenLines(cleaned)
		report.AddStep("pdf_broken_line_merge", before, len(cleaned), "合并PDF解析导致的断行")
	}

	// Step 3: 乱码字符过滤
	before := len(cleaned)
	cleaned = filterGarbledChars(cleaned)
	report.AddStep("pdf_garbled_filter", before, len(cleaned), "过滤乱码/方块/替换字符")

	report.CleanedLength = len(cleaned)
	report.Finalize()

	return cleaned, report, nil
}

// ---------------------------------------------------------------------------
// 页眉页脚检测与移除
// ---------------------------------------------------------------------------

// pageDelimiterPatterns 常见的 PDF 分页标记
var pageDelimiterPatterns = []*regexp.Regexp{
	regexp.MustCompile(`\f`),                               // 换页符
	regexp.MustCompile(`(?m)^-{3,}\s*Page\s+\d+\s*-{3,}$`), // --- Page N ---
	regexp.MustCompile(`(?m)^\s*-\s*\d+\s*-\s*$`),          // - 1 -
	regexp.MustCompile(`(?m)^\s*\d{1,4}\s*$`),              // 独立数字行（可能是页码）
}

// removePDFHeaderFooter 检测并移除 PDF 中的页眉页脚。
// 策略：
//  1. 先用已知模式正则匹配移除明确的行（页码、版权声明等）
//  2. 按换页符分页，检测跨页重复的行（重复率 > 60% 判定为页眉/页脚）
func removePDFHeaderFooter(text string) string {
	// 第一轮：正则移除已知模式
	text = stripKnownHeaderFooterPatterns(text)

	// 第二轮：跨页重复检测
	text = stripRepeatingLinesAcrossPages(text)

	return text
}

// stripKnownHeaderFooterPatterns 用已知模式正则移除页眉页脚行
func stripKnownHeaderFooterPatterns(text string) string {
	for _, pat := range HeaderFooterPatterns {
		text = pat.ReplaceAllString(text, "")
	}

	// 额外：版权声明行
	copyrightPatterns := []*regexp.Regexp{
		regexp.MustCompile(`(?im)^[©]\s*\d{4}.*$`),
		regexp.MustCompile(`(?im)^Copyright\s+©?\s*\d{4}.*$`),
		regexp.MustCompile(`(?im)^All\s+Rights\s+Reserved.*$`),
		regexp.MustCompile(`(?im)^\s*版权所有.*$`),
		regexp.MustCompile(`(?im)^\s*未经许可.*不得.*$`),
	}
	for _, pat := range copyrightPatterns {
		text = pat.ReplaceAllString(text, "")
	}

	return text
}

// stripRepeatingLinesAcrossPages 跨页重复行检测
// 将文本按换页符分页，找出在多页中重复出现的行（占比 > 60%），判定为页眉/页脚
func stripRepeatingLinesAcrossPages(text string) string {
	// 尝试按换页符分页
	pages := strings.Split(text, "\f")
	if len(pages) <= 1 {
		// 尝试按连续两个换行作为分页标记
		pages = splitByLikelyPageBreaks(text)
	}
	if len(pages) <= 2 {
		return text // 少于 3 页不分页分析
	}

	// 收集每页的行集合
	type lineInfo struct {
		count int
		// 记录该行在各页中的位置（首行还是尾行）
		atTop    int
		atBottom int
	}

	lineStats := make(map[string]*lineInfo)
	totalPages := 0

	for _, page := range pages {
		page = strings.TrimSpace(page)
		if page == "" {
			continue
		}
		totalPages++
		lines := strings.Split(page, "\n")
		if len(lines) == 0 {
			continue
		}

		seenInPage := make(map[string]bool)
		for i, line := range lines {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" {
				continue
			}
			// 按规范化后的内容去重（忽略前后空格差异）
			normalized := normalizeLine(trimmed)
			if normalized == "" {
				continue
			}

			if seenInPage[trimmed] {
				continue // 同一页内重复不算
			}
			seenInPage[trimmed] = true

			if _, ok := lineStats[trimmed]; !ok {
				lineStats[trimmed] = &lineInfo{}
			}
			lineStats[trimmed].count++

			if i == 0 {
				lineStats[trimmed].atTop++
			}
			if i == len(lines)-1 {
				lineStats[trimmed].atBottom++
			}
		}
	}

	if totalPages == 0 {
		return text
	}

	threshold := int(float64(totalPages) * 0.6)
	if threshold < 2 {
		threshold = 2
	}

	// 找出需要移除的行（出现在 >= 60% 的页面中，且主要在页首或页尾）
	toRemove := make(map[string]bool)
	for line, info := range lineStats {
		if info.count < threshold {
			continue
		}
		// 如果该行同时出现在页首和页尾，增加可信度
		if info.atTop+info.atBottom >= info.count/2 {
			toRemove[line] = true
		} else if info.count >= totalPages-1 {
			// 几乎每页都出现
			toRemove[line] = true
		}
	}

	if len(toRemove) == 0 {
		return text
	}

	// 重建文本，跳过被标记的行
	var result strings.Builder
	lines := strings.Split(text, "\n")
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if toRemove[trimmed] || toRemove[line] {
			continue
		}
		result.WriteString(line)
		result.WriteByte('\n')
	}

	return strings.TrimRight(result.String(), "\n")
}

// normalizeLine 规范化行内容用于比较（去标点/空格差异）
func normalizeLine(line string) string {
	line = strings.TrimSpace(line)
	// 移除纯标点和数字变异
	line = regexp.MustCompile(`[\s\d]+`).ReplaceAllString(line, "")
	return strings.ToLower(line)
}

// splitByLikelyPageBreaks 当没有换页符时，尝试推断分页位置
func splitByLikelyPageBreaks(text string) []string {
	lines := strings.Split(text, "\n")
	var pages []string
	var current []string

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		// 检测独立页码行作为分页信号
		if pageNumberPattern.MatchString(trimmed) && len(trimmed) <= 6 {
			if len(current) > 0 {
				pages = append(pages, strings.Join(current, "\n"))
				current = nil
			}
			continue
		}
		// 连续超过 3 个空行视为分页
		if trimmed == "" {
			blankCount := 0
			for i := len(current) - 1; i >= 0; i-- {
				if strings.TrimSpace(current[i]) == "" {
					blankCount++
				} else {
					break
				}
			}
			if blankCount >= 2 && len(current) > 2 {
				pages = append(pages, strings.Join(current, "\n"))
				current = nil
				continue
			}
		}
		current = append(current, line)
	}
	if len(current) > 0 {
		pages = append(pages, strings.Join(current, "\n"))
	}

	return pages
}

// ---------------------------------------------------------------------------
// 断行合并
// ---------------------------------------------------------------------------

// mergeBrokenLines 合并 PDF 解析导致的断行。
// PDF 提取文本时常在段落中间错误换行，规则：
//  1. 当前行不以句末标点结尾 (。！？.!?"」) 且
//  2. 下一行以小写字母或中文字符开头（非标题、非列表）
//     则合并。
func mergeBrokenLines(text string) string {
	// 句末标点
	sentenceEnd := map[rune]bool{
		'.': true, '!': true, '?': true, '"': true, ')': true,
		'。': true, '！': true, '？': true, '」': true, '】': true,
		'…': true, '—': true,
	}

	// 下一行开头不应合并的情况（列表、标题标记）
	noMergeStartPatterns := []*regexp.Regexp{
		regexp.MustCompile(`^[\d一二三四五六七八九十]+[、.．)\s]`), // 有序列表
		regexp.MustCompile(`^[•·●○\-–—\*\+▶▸]\s`),      // 无序列表
		regexp.MustCompile(`^[#]{1,6}\s`),              // Markdown 标题
		regexp.MustCompile(`^[A-Z][a-z]+\s+\d`),        // 章节标题如 "Chapter 1"
		regexp.MustCompile(`^[（(]\d+[）)]`),             // (1) (2)
		regexp.MustCompile(`^\d+\.\d+`),                // 1.1 章节号
		regexp.MustCompile(`^[A-Z]{2,}`),               // 全大写缩略词开头（可能是标题）
	}

	// 当前行是标题/列表时不合并（标题不应与下一行拼接）
	isHeadingPattern := regexp.MustCompile(`^[#]{1,6}\s`)

	lines := strings.Split(text, "\n")
	if len(lines) <= 1 {
		return text
	}

	result := make([]string, 0, len(lines))

	for i := 0; i < len(lines); i++ {
		current := lines[i]
		currentTrim := strings.TrimRight(current, " \t")

		// 当前行为空 → 保留
		if strings.TrimSpace(current) == "" {
			result = append(result, current)
			continue
		}

		// 已经是最后一行 → 保留
		if i+1 >= len(lines) {
			result = append(result, current)
			break
		}

		next := lines[i+1]
		nextTrim := strings.TrimSpace(next)

		// 下一行为空 → 不合并
		if nextTrim == "" {
			result = append(result, current)
			continue
		}

		// 检查当前行结尾：是否以句末标点结束
		currentRunes := []rune(currentTrim)
		endsWithSentenceEnd := false
		if len(currentRunes) > 0 {
			lastRune := currentRunes[len(currentRunes)-1]
			endsWithSentenceEnd = sentenceEnd[lastRune]
		}

		if endsWithSentenceEnd {
			result = append(result, current)
			continue
		}

		// 当前行是标题 → 不合并到下一行
		if isHeadingPattern.MatchString(currentTrim) {
			result = append(result, current)
			continue
		}

		// 检查下一行开头：是否是不应合并的标记
		shouldSkip := false
		for _, pat := range noMergeStartPatterns {
			if pat.MatchString(nextTrim) {
				shouldSkip = true
				break
			}
		}
		if shouldSkip {
			result = append(result, current)
			continue
		}

		// 下一行以大写字母开头（英文新句) 且当前行以句号类结尾 → 不合并
		nextRunes := []rune(nextTrim)
		if len(nextRunes) > 0 {
			firstRune := nextRunes[0]
			// 如果当前行以非句末结尾，但下一行以大写字母开头 → 是英文新句
			if unicode.IsUpper(firstRune) && unicode.IsLetter(firstRune) {
				result = append(result, current)
				continue
			}
			// 如果下一行以中文/数字/小写字母开头 → 可能是断行，合并
			if unicode.Is(unicode.Han, firstRune) ||
				unicode.IsDigit(firstRune) ||
				unicode.IsLower(firstRune) ||
				firstRune == '（' || firstRune == '(' ||
				firstRune == '《' || firstRune == '〈' {
				merged := currentTrim + nextTrim
				// 如果合并后行太长（> 300 字符），不合并
				if len([]rune(merged)) <= 300 {
					result = append(result, merged)
					i++ // 跳过已合并的下一行
					continue
				}
			}
		}

		result = append(result, current)
	}

	return strings.Join(result, "\n")
}

// ---------------------------------------------------------------------------
// 乱码字符过滤
// ---------------------------------------------------------------------------

// filterGarbledChars 过滤文本中的乱码字符。
// 包括：Unicode 替换字符(U+FFFD)、方块字符、GBK→UTF-8 乱码序列。
func filterGarbledChars(text string) string {
	// 1. 正则匹配连续乱码块
	text = replacementCharPattern.ReplaceAllString(text, "")
	text = blockCharPattern.ReplaceAllString(text, "")
	text = gbkGarblePattern.ReplaceAllString(text, "")

	// 2. 逐字符过滤单个乱码字符
	var builder strings.Builder
	builder.Grow(len(text))
	for _, r := range text {
		if isGarbledRune(r) {
			continue
		}
		builder.WriteRune(r)
	}

	return builder.String()
}

// isGarbledRune 判断单个字符是否是乱码。
func isGarbledRune(r rune) bool {
	// Unicode 替换字符
	if r == '\uFFFD' {
		return true
	}
	// 方块字符 Unicode 块
	if (r >= 0x25A0 && r <= 0x25FF) || // Geometric Shapes
		(r >= 0x2580 && r <= 0x259F) { // Block Elements
		return true
	}
	// 私用区字符（常被 OCR 误用）
	if r >= 0xE000 && r <= 0xF8FF {
		return true
	}
	// GBK→UTF-8 乱码单字
	return isGBKGarbleChar(r)
}
