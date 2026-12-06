package documentparser

import (
	"context"
	"fmt"
	"strings"
	"unicode"
)

// LocalRequest 本地解析请求，记录文件名、类型、路径与原始内容。
type LocalRequest struct {
	FileName   string
	FileType   string
	SourcePath string
	Content    []byte
}

// NormalizeLocal 将本地文本/Markdown 文件归一化为 NormalizedDocument，Markdown 会额外解析管道表格。
func NormalizeLocal(ctx context.Context, req LocalRequest) (*NormalizedDocument, error) {
	_ = ctx

	fileType := NormalizeFileType(req.FileType)
	if !IsLocalType(fileType) {
		return nil, fmt.Errorf("local normalizer does not support file type: %s", fileType)
	}

	content := TrimMarkdownSpace(string(req.Content))
	if content == "" {
		return nil, fmt.Errorf("empty text content")
	}
	tables := []NormalizedTable(nil)
	if fileType == "md" || fileType == "markdown" {
		content, tables = NormalizeMarkdownPipeTables(content)
	}

	doc := &NormalizedDocument{
		ContentMarkdown: content,
		Source: NormalizedSource{
			FileName:   req.FileName,
			FileType:   fileType,
			SourcePath: req.SourcePath,
		},
		Quality: ParseQuality{
			Status: "ok",
			Score:  1,
		},
		Extractor: ExtractorInfo{
			Provider: "local",
			Version:  NormalizerVersion,
		},
	}

	if fileType == "md" || fileType == "markdown" {
		doc.Tables = tables
	}

	if err := doc.Validate(); err != nil {
		return nil, err
	}
	return doc, nil
}

// NormalizeMarkdownPipeTables 规范化 Markdown 管道表格并返回规范化后的 Markdown 与表格偏移信息。
// 该函数被本地 Markdown 摄入与解析服务输出共用，确保不同来源格式在切分前收敛为统一形态。
func NormalizeMarkdownPipeTables(markdown string) (string, []NormalizedTable) {
	lines := splitMarkdownLines(TrimMarkdownSpace(markdown))
	var out strings.Builder
	tables := make([]NormalizedTable, 0)

	var fence MarkdownFence
	for i := 0; i < len(lines); i++ {
		if fence.Consume(lines[i].Text) || !IsPipeRow(lines[i].Text) {
			out.WriteString(lines[i].Raw())
			continue
		}
		if i+1 >= len(lines) || !IsPipeSeparator(lines[i+1].Text) {
			out.WriteString(lines[i].Raw())
			continue
		}

		j := i + 2
		for ; j < len(lines); j++ {
			var boundary MarkdownFence
			if boundary.Consume(lines[j].Text) || !IsPipeRow(lines[j].Text) {
				break
			}
		}

		tableLines := make([]string, 0, j-i)
		for _, line := range lines[i:j] {
			tableLines = append(tableLines, line.Text)
		}
		rows := pipeTableRows(tableLines)
		if len(rows) > 0 {
			start := out.Len()
			canonical := renderMarkdownPipeTable(rows)
			out.WriteString(canonical)
			if lines[j-1].HasNewline {
				out.WriteByte('\n')
			}
			end := start + len(canonical)
			tables = append(tables, NormalizedTable{
				ID:            fmt.Sprintf("table-%03d", len(tables)+1),
				MarkdownStart: start,
				MarkdownEnd:   end,
				Rows:          rows,
				Quality: TableQuality{
					Status: "ok",
				},
			})
		}
		i = j - 1
	}

	return out.String(), tables
}

type markdownLine struct {
	Text       string
	HasNewline bool
}

func (l markdownLine) Raw() string {
	if l.HasNewline {
		return l.Text + "\n"
	}
	return l.Text
}

func splitMarkdownLines(markdown string) []markdownLine {
	rawLines := strings.SplitAfter(markdown, "\n")
	lines := make([]markdownLine, 0, len(rawLines))
	for _, raw := range rawLines {
		if raw == "" {
			continue
		}
		hasNewline := strings.HasSuffix(raw, "\n")
		text := strings.TrimSuffix(raw, "\n")

		lines = append(lines, markdownLine{Text: text, HasNewline: hasNewline})
	}
	if len(lines) == 0 && markdown != "" {
		lines = append(lines, markdownLine{Text: markdown})
	}
	return lines
}

// IsPipeRow 判断是否含 Markdown 表格列，兼容省略两侧管道符的写法。
func IsPipeRow(line string) bool {
	trimmed := strings.TrimSpace(line)
	if !strings.Contains(trimmed, "|") {
		return false
	}
	return len(PipeCells(trimmed)) > 1 || (len(trimmed) >= 2 && trimmed[0] == '|' && trimmed[len(trimmed)-1] == '|')
}

// IsPipeSeparator 判断是否为 Markdown 表头分隔行。
func IsPipeSeparator(line string) bool {
	if !IsPipeRow(line) {
		return false
	}
	cells := PipeCells(line)
	if len(cells) == 0 {
		return false
	}
	for _, cell := range cells {
		cleaned := strings.TrimSuffix(strings.TrimPrefix(cell, ":"), ":")
		if cleaned == "" || strings.Trim(cleaned, "-") != "" {
			return false
		}
	}
	return true
}

func pipeTableRows(lines []string) []TableRow {
	if len(lines) < 2 {
		return nil
	}

	header := PipeCells(lines[0])
	rows := make([]TableRow, 0, len(lines)-1)
	rows = append(rows, TableRow{Cells: cellsFromStrings(header, true)})

	for _, line := range lines[2:] {
		cells := PipeCells(line)
		if len(cells) == 0 {
			continue
		}
		rows = append(rows, TableRow{Cells: cellsFromStrings(cells, false)})
	}
	return rows
}

// PipeCells 提取各列文本，保留转义管道符。
func PipeCells(line string) []string {
	line = strings.TrimPrefix(strings.TrimSpace(line), "|")
	var cells []string
	start := 0
	escaped := false
	for i, r := range line {
		if r == '|' && !escaped {
			cells = append(cells, strings.TrimSpace(line[start:i]))
			start = i + 1
		}
		escaped = r == '\\' && !escaped
	}
	if start < len(line) {
		cells = append(cells, strings.TrimSpace(line[start:]))
	}
	return cells
}

func cellsFromStrings(values []string, header bool) []TableCell {
	cells := make([]TableCell, 0, len(values))
	for _, value := range values {
		cells = append(cells, TableCell{
			Text:     cleanTableCellText(value),
			IsHeader: header,
		})
	}
	return cells
}

func cleanTableCellText(value string) string {
	cleaned := strings.TrimSpace(value)
	for {
		next := strings.TrimSpace(cleaned)
		next = strings.Trim(next, "*_`")
		next = strings.TrimSpace(next)
		if next == cleaned {
			break
		}
		cleaned = next
	}
	return strings.Join(strings.Fields(cleaned), " ")
}

func renderMarkdownPipeTable(rows []TableRow) string {
	if len(rows) == 0 {
		return ""
	}
	columnCount := 0
	for _, row := range rows {
		if len(row.Cells) > columnCount {
			columnCount = len(row.Cells)
		}
	}
	if columnCount == 0 {
		return ""
	}

	var builder strings.Builder
	writeRow := func(cells []TableCell) {
		builder.WriteString("|")
		for i := 0; i < columnCount; i++ {
			text := ""
			if i < len(cells) {
				text = cleanTableCellText(cells[i].Text)
			}
			builder.WriteString(" ")
			builder.WriteString(text)
			builder.WriteString(" |")
		}
		builder.WriteByte('\n')
	}

	writeRow(rows[0].Cells)
	builder.WriteString("|")
	for i := 0; i < columnCount; i++ {
		builder.WriteString(" --- |")
	}
	builder.WriteByte('\n')
	for _, row := range rows[1:] {
		writeRow(row.Cells)
	}
	return strings.TrimRight(builder.String(), "\n")
}

// MarkdownFence 记录当前围栏的字符与长度，空值表示处于正文。
type MarkdownFence string

// Consume 读取一行，返回该行是否属于代码块（包括开闭围栏）。
func (f *MarkdownFence) Consume(line string) bool {
	text := strings.TrimLeft(line, " ")
	if len(line)-len(text) > 3 || len(text) < 3 || (text[0] != '`' && text[0] != '~') {
		return *f != ""
	}
	n := 1
	for n < len(text) && text[n] == text[0] {
		n++
	}
	if n < 3 {
		return *f != ""
	}
	if *f != "" {
		if strings.HasPrefix(text[:n], string(*f)) && strings.TrimSpace(text[n:]) == "" {
			*f = ""
		}
		return true
	}
	if text[0] == '`' && strings.IndexByte(text[n:], '`') >= 0 {
		return false
	}
	*f = MarkdownFence(text[:n])
	return true
}

// MapMarkdownProse 只转换围栏之间的正文，保留代码的字符与换行。
func MapMarkdownProse(content string, transform func(string) string) string {
	var out strings.Builder
	var fence MarkdownFence
	start := 0
	offset := 0
	for line := range strings.SplitAfterSeq(content, "\n") {
		if fence.Consume(line) {
			if offset > start {
				out.WriteString(transform(content[start:offset]))
			}
			out.WriteString(line)
			start = offset + len(line)
		}
		offset += len(line)
	}
	if start == 0 {
		return transform(content)
	}
	if start < len(content) {
		out.WriteString(transform(content[start:]))
	}
	return out.String()
}

// TrimMarkdownSpace 清除文档边缘的空白，保留围栏缩进和未闭合代码末尾的空白。
func TrimMarkdownSpace(content string) string {
	left := strings.TrimLeftFunc(content, unicode.IsSpace)
	if left == "" {
		return ""
	}
	offset := len(content) - len(left)
	lineStart := strings.LastIndexByte(content[:offset], '\n') + 1
	var fence MarkdownFence
	first, _, _ := strings.Cut(content[lineStart:], "\n")
	if fence.Consume(first) {
		content = content[lineStart:]
	} else {
		content = content[offset:]
	}
	fence = ""
	lastCodeEnd := 0
	pos := 0
	for line := range strings.SplitAfterSeq(content, "\n") {
		pos += len(line)
		if fence.Consume(line) {
			lastCodeEnd = pos
		}
	}
	if fence != "" {
		return content
	}
	return content[:lastCodeEnd] + strings.TrimRightFunc(content[lastCodeEnd:], unicode.IsSpace)
}
