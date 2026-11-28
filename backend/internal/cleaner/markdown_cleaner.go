package cleaner

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/util"

	"interview-agents/internal/documentparser"
)

// MarkdownCleaner Markdown 专用清洗器。
// 执行：YAML front matter 移除 → HTML 标签清理 → 图片/链接处理 → 通用清洗。
type MarkdownCleaner struct{}

// NewMarkdownCleaner 创建 Markdown 清洗器。
func NewMarkdownCleaner() *MarkdownCleaner {
	return &MarkdownCleaner{}
}

// FileType 返回 "markdown"（同时兼容 "md"）。
func (c *MarkdownCleaner) FileType() string {
	return "markdown"
}

// Clean 执行 Markdown 专用清洗流程。
func (c *MarkdownCleaner) Clean(ctx context.Context, raw string, opts CleanOptions) (string, *CleanReport, error) {
	_ = ctx

	if raw == "" {
		report := &CleanReport{
			OriginalLength: 0,
			CleanedLength:  0,
			QualityScore:   0,
			Warnings:       []string{"Markdown text is empty"},
		}
		return "", report, nil
	}

	report := &CleanReport{
		OriginalLength: len(raw),
	}

	current := raw
	var removed int

	// Step A1: 编码标准化
	before := len(current)
	current = documentparser.MapMarkdownProse(current, normalizeEncoding)
	report.AddStep("encoding_normalization", before, len(current), "统一换行符、移除BOM/NULL/控制字符")

	// Step A2: YAML front matter 移除
	if opts.StripFrontMatter {
		before = len(current)
		current = stripYAMLFrontMatter(current)
		removed = before - len(current)
		if removed > 0 {
			report.AddStep("yaml_front_matter", before, len(current), "移除YAML front matter")
		}
	}

	// Step A3: HTML 标签清理
	if opts.StripHTML {
		before = len(current)
		current = stripMarkdownHTML(current)
		removed = before - len(current)
		if removed > 0 {
			report.AddStep("html_cleanup", before, len(current), "移除HTML标签/注释/脚本")
		}
	}

	// Step A4: 图片与链接处理
	before = len(current)
	current = stripMarkdownImages(current)
	removed = before - len(current)
	if removed > 0 {
		report.AddStep("image_handling", before, len(current), "处理Markdown图片和引用链接")
	}

	// Step A5: 空行压缩
	before = len(current)
	current = documentparser.MapMarkdownProse(current, func(prose string) string { return compressBlankLines(prose, opts.MaxConsecutiveBlankLines) })
	report.AddStep("blank_lines_compression", before, len(current), "连续空行压缩")

	// Step A6: 行尾空白清理
	before = len(current)
	current = documentparser.MapMarkdownProse(current, trimTrailingSpaces)
	report.AddStep("trailing_spaces_trim", before, len(current), "行尾空白清理")

	// Step A7: 移除首尾空行
	before = len(current)
	current = removeLeadingBlankLines(current)
	current = removeTrailingBlankLines(current)
	report.AddStep("leading_trailing_blank_lines", before, len(current), "移除首尾空行")

	report.CleanedLength = len(current)
	report.Finalize()

	return current, report, nil
}

// stripYAMLFrontMatter 移除 YAML front matter（文档开头的 --- ... --- 块）。
// 只处理文档开头的第一个 --- 块，不影响正文中的 --- 分隔线。
func stripYAMLFrontMatter(raw string) string {
	// 只在文档开头查找
	if !strings.HasPrefix(raw, "---\n") {
		return raw
	}
	// 找到第二个 ---（结束标记）
	// 从第 4 个字符开始找（跳过开头的 ---\n）
	rest := raw[4:]
	endIdx := strings.Index(rest, "\n---\n")
	if endIdx == -1 {
		// 也有可能是 \n--- 在文档末尾
		if strings.HasSuffix(rest, "\n---") {
			endIdx = len(rest) - 4
		} else {
			return raw // 没找到结束标记，不处理
		}
	}
	// 移除 front matter 块（包括前后的 ---）
	return rest[endIdx+4:] // 跳过 \n---\n
}

// stripMarkdownHTML 清理 Markdown 中的 HTML。
// 规则:
//   - <script>/<style> 整体移除
//   - HTML 注释 <!-- ... --> 移除
//   - <br> 变体 → \n
//   - <em>/<strong>/<b>/<i>/<div>/<span>/<p> → 移除标签保留内容
//   - 保留 <code>/<pre>/<table> 标签
//   - 行内 style 属性移除
func stripMarkdownHTML(raw string) string {
	return documentparser.MapMarkdownProse(raw, cleanProseHTML)
}

func cleanProseHTML(s string) string {

	// 1. 移除 <script>...</script> 和 <style>...</style>（整段）
	s = htmlScriptStylePattern.ReplaceAllString(s, "")
	s = htmlStylePattern.ReplaceAllString(s, "")

	// 2. 移除 HTML 注释
	s = htmlCommentPattern.ReplaceAllString(s, "")

	// 3. <br> 及其变体 → 换行
	s = htmlBrPattern.ReplaceAllString(s, "\n")

	// 4. 移除内联 style 属性（在任何标签移除之前做）
	s = htmlStyleAttrPattern.ReplaceAllString(s, "")

	// 5. 移除标签但保留内容：em, strong, b, i, div, span, p, section
	s = htmlInlineTagPattern.ReplaceAllString(s, "")

	return s
}

// stripMarkdownImages 处理 Markdown 图片和引用链接。
// 规则:
//   - 仅保留有语义的图片描述，空描述和默认截图名随图片标记移除
//   - 引用定义 [n]: url → 移除整行
func stripMarkdownImages(raw string) string {
	return documentparser.MapMarkdownProse(raw, cleanProseImages)
}

// 常见导出工具用序号或时间戳命名截图，完整匹配以保留含业务描述的名称。
var defaultScreenshotName = regexp.MustCompile(`(?i)^(?:image|img|screenshot|屏幕截图|微信图片|未命名(?:文件|图片)?)[0-9 _().:：年月日时分秒-]*(?:\.(?:png|jpe?g|gif|bmp|webp|heic|tiff?))?$`)

// 图片描述中的转义右方括号属于描述本身，不能当作描述的结束标记。
var escapedAltImage = regexp.MustCompile(`!\[((?:\\.|[^\]\\])*)\]\([^)]+\)`)

func cleanProseImages(s string) string {
	pattern := mdImagePattern
	if strings.Contains(s, `\]`) {
		pattern = escapedAltImage
	}
	s = pattern.ReplaceAllStringFunc(s, func(match string) string {
		rawAlt := pattern.FindStringSubmatch(match)[1]
		alt := strings.TrimSpace(string(util.UnescapePunctuations([]byte(rawAlt))))
		if alt == "" || defaultScreenshotName.MatchString(alt) {
			return ""
		}
		return "[图片: " + alt + "]"
	})

	// 处理引用定义: [1]: url（按行处理）
	lines := strings.Split(s, "\n")
	filtered := make([]string, 0, len(lines))
	for _, line := range lines {
		if mdRefDefPattern.MatchString(line) {
			continue // 移除引用定义行
		}
		filtered = append(filtered, line)
	}
	s = strings.Join(filtered, "\n")

	return s
}

// 编译时检查接口实现
var _ Cleaner = (*MarkdownCleaner)(nil)

// 显式页码常见于导出的公文文本，保留没有页码标记的数字正文。
var textPageLabel = regexp.MustCompile(`(?im)^[ \t]*(?:第[ \t]*[0-9]+[ \t]*页|page[ \t]+[0-9]+[ \t]+of[ \t]+[0-9]+)[ \t]*\r?$`)

// CleanParsedDocument 执行清洗并保留解析告警。仅本地文档可通过重建表格安全替换正文。
func CleanParsedDocument(ctx context.Context, doc *documentparser.NormalizedDocument, pipeline *Pipeline) error {
	original := doc.ContentMarkdown
	cleaned, report, err := pipeline.Run(ctx, original, doc.Source.FileType, nil)
	if report != nil {
		doc.Quality.Score = report.QualityScore
		doc.Quality.Warnings = append(doc.Quality.Warnings, report.Warnings...)
	}
	if err != nil {
		return err
	}
	if doc.Source.FileType == "txt" && pipeline.defaultOpts.RemoveHeaderFooter {
		cleaned = documentparser.MapMarkdownProse(cleaned, func(prose string) string { return textPageLabel.ReplaceAllString(prose, "") })
	}
	if documentparser.IsLocalType(doc.Source.FileType) && cleaned != original {
		if strings.TrimSpace(cleaned) == "" {
			return fmt.Errorf("cleaning removed all document content")
		}
		if doc.ContentMarkdownRaw == "" {
			doc.ContentMarkdownRaw = original
		}
		doc.ContentMarkdown, doc.Tables = documentparser.NormalizeMarkdownPipeTables(cleaned)
	}
	return nil
}
