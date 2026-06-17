package cleaner

import "regexp"

// 页眉页脚常见模式（PDF 清洗用）
var HeaderFooterPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?m)^第?\s*\d+\s*页$`),                // 中文页码: 第 1 页
	regexp.MustCompile(`(?m)^-\s*\d+\s*-$`),                   // 横线页码: - 1 -
	regexp.MustCompile(`(?m)^\d+\s*/\s*\d+$`),                  // 分数页码: 1 / 20
	regexp.MustCompile(`(?m)^Page\s+\d+\s+of\s+\d+$`),          // 英文页码
	regexp.MustCompile(`(?m)^[\d\s\.]{3,}$`),                   // 纯数字+点（页码装饰）
}

// HTML 标签清理相关正则
var (
	// 脚本和样式标签（整段移除）
	htmlScriptStylePattern = regexp.MustCompile(`(?is)<script[^>]*>.*?</script>`)
	htmlStylePattern       = regexp.MustCompile(`(?is)<style[^>]*>.*?</style>`)
	// HTML 注释
	htmlCommentPattern = regexp.MustCompile(`(?s)<!--.*?-->`)
	// <br> 变体 → 换行
	htmlBrPattern = regexp.MustCompile(`(?i)<br\s*/?>`)
	// 需要保留内容的标签: em, strong, b, i, div, span, p, section
	htmlInlineTagPattern = regexp.MustCompile(`(?i)</?(?:em|strong|b|i|div|span|p|section)[^>]*>`)
	// 内联样式属性
	htmlStyleAttrPattern = regexp.MustCompile(`(?i)\s+style\s*=\s*"[^"]*"`)
)

// 图片链接正则
var (
	// ![alt](url)
	mdImagePattern = regexp.MustCompile(`!\[([^\]]*)\]\([^)]+\)`)
	// 引用定义 [1]: url
	mdRefDefPattern = regexp.MustCompile(`^\[[\d\w]+\]:\s*\S+`)
)

// YAML front matter 模式
var yamlFrontMatterPattern = regexp.MustCompile("(?s)^---\n(.*?)\n---\n")

// 乱码检测相关正则
var (
	// Unicode 替换字符 U+FFFD（需要 3 个以上连续出现才触发）
	replacementCharPattern = regexp.MustCompile("[\ufffd]{3,}")
	// 方块字符
	blockCharPattern = regexp.MustCompile(`[■□▢▣]{3,}`)
	// GBK→UTF-8 乱码特征
	gbkGarblePattern = regexp.MustCompile(`[锟斤拷烫鐢]{2,}`)
)

// 页码模式
var pageNumberPattern = regexp.MustCompile(`(?m)^\s*\d{1,4}\s*$`)

// 连续空行模式
var consecutiveBlankLinesPattern = regexp.MustCompile(`\n{3,}`)
