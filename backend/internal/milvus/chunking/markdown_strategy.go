package chunking

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/cloudwego/eino/schema"
	"github.com/yuin/goldmark"
	goldmarkast "github.com/yuin/goldmark/ast"
	goldmarktext "github.com/yuin/goldmark/text"

	"interview-agents/internal/documentparser"
	"interview-agents/internal/documentparser/canonical"
)

// MarkdownSplitter Markdown 文档切分器接口，由外部实现递归切分逻辑。
type MarkdownSplitter interface {
	SplitMarkdownDocument(ctx context.Context, doc *schema.Document) ([]*schema.Document, error)
}

// MarkdownStrategy Markdown 切分策略，优先按标题结构切分，无标题时回退到外部 splitter。
type MarkdownStrategy struct {
	splitter      MarkdownSplitter
	localFallback bool
}

type markdownHeadingSection struct {
	start     int
	end       int
	level     int
	title     string
	hierarchy []string
}

type markdownSegment struct {
	content string
	start   int
	end     int
}

// NewMarkdownStrategy 创建 Markdown 切分策略实例，splitter 为无标题结构时的兜底切分器。
func NewMarkdownStrategy(splitter MarkdownSplitter) *MarkdownStrategy {
	return &MarkdownStrategy{splitter: splitter}
}

// NewLocalMarkdownStrategy 使用段落作为纯文本的本地兜底，适用于离线体检。
func NewLocalMarkdownStrategy() *MarkdownStrategy {
	return &MarkdownStrategy{localFallback: true}
}

// Split 优先按 Markdown 标题结构切分；无标题结构时回退到外部 splitter 进行递归切分。
func (s *MarkdownStrategy) Split(ctx context.Context, req Request) ([]*schema.Document, error) {
	if s == nil || (s.splitter == nil && !s.localFallback) {
		return nil, fmt.Errorf("markdown chunking strategy is not initialized")
	}
	if req.Document == nil {
		return nil, fmt.Errorf("normalized document is nil")
	}
	if strings.TrimSpace(req.Document.ContentMarkdown) == "" {
		return nil, fmt.Errorf("normalized markdown content is empty")
	}

	if chunks, ok := splitMarkdownByHeadingStructure(req, s.localFallback); ok {
		for _, chunk := range chunks {
			if len(chunk.Content) > defaultMaxChunkContentBytes {
				return nil, fmt.Errorf("chunk in %v exceeds %d bytes with required delimiters", chunk.MetaData["section_path"], defaultMaxChunkContentBytes)
			}
		}
		return chunks, nil
	}

	doc := &schema.Document{
		Content:  req.Document.ContentMarkdown,
		MetaData: cloneMetadata(req.BaseMeta),
	}
	if s.splitter == nil {
		return nil, fmt.Errorf("document has no indexable text")
	}
	chunks, err := s.splitter.SplitMarkdownDocument(ctx, doc)
	if err != nil {
		return nil, err
	}
	documentparser.AnnotateChunksWithProvenance(chunks, req.Document, req.NormalizedPath)
	for _, chunk := range chunks {
		if chunk == nil {
			continue
		}
		if chunk.MetaData == nil {
			chunk.MetaData = map[string]interface{}{}
		}
		chunk.MetaData["chunking_strategy"] = StrategyMarkdown
		chunk.MetaData["chunking_unit"] = "markdown_recursive"
	}
	finalizeChunks(req, chunks)
	return chunks, nil
}

func splitMarkdownByHeadingStructure(req Request, localFallback bool) ([]*schema.Document, bool) {
	content := req.Document.ContentMarkdown
	sections := markdownHeadingSections(content)
	if len(sections) == 0 {
		if IsOrphanMarkdownHeading(content) {
			return nil, true
		}
		if !localFallback && markdownContentType(content) == "text" {
			return nil, false
		}
		sections = []markdownHeadingSection{{end: len(content)}}
	}

	chunks := make([]*schema.Document, 0, len(sections))
	for _, section := range sections {
		if section.start < 0 || section.end > len(content) || section.start >= section.end {
			continue
		}
		rawSection := content[section.start:section.end]
		if !markdownSectionHasIndexableBody(rawSection) {
			continue
		}

		segments := splitMarkdownBlocks(rawSection, section.start, req)
		// 在编号前过滤，避免被丢弃的标题占用片号或计入小节片数。
		segments = slices.DeleteFunc(segments, func(s markdownSegment) bool {
			return !markdownSectionHasIndexableBody(s.content)
		})
		for segmentIndex, segment := range segments {
			meta := cloneMetadata(req.BaseMeta)
			meta["chunking_strategy"] = StrategyMarkdown
			meta["chunking_unit"] = markdownChunkingUnit(segment.content)
			meta["child_start_offset"] = segment.start
			meta["child_end_offset"] = segment.end
			if req.NormalizedPath != "" {
				meta["normalized_path"] = req.NormalizedPath
			}
			if section.title != "" {
				meta["section_title"] = section.title
			}
			if len(section.hierarchy) > 0 {
				meta["hierarchy_path"] = strings.Join(section.hierarchy, " > ")
			}
			if section.level > 0 {
				meta["heading_level"] = section.level
			}
			if len(segments) > 1 {
				meta["section_segment_index"] = segmentIndex
				meta["section_segment_count"] = len(segments)
			}
			chunks = append(chunks, &schema.Document{
				Content:  segment.content,
				MetaData: meta,
			})
		}
	}
	documentparser.AnnotateChunksWithProvenance(chunks, req.Document, req.NormalizedPath)
	finalizeChunks(req, chunks)
	return chunks, true
}

func markdownHeadingSections(content string) []markdownHeadingSection {
	source := []byte(content)
	root := goldmark.New().Parser().Parse(goldmarktext.NewReader(source))
	var sections []markdownHeadingSection
	hierarchy := make([]string, 6)
	add := func(start, level int, title string) {
		if len(sections) == 0 && start > 0 && strings.TrimSpace(content[:start]) != "" {
			sections = append(sections, markdownHeadingSection{end: start})
		}
		if len(sections) > 0 {
			sections[len(sections)-1].end = start
		}
		hierarchy[level-1] = title
		clear(hierarchy[level:])
		var path []string
		for _, part := range hierarchy[:level] {
			if part != "" {
				path = append(path, part)
			}
		}
		sections = append(sections, markdownHeadingSection{start: start, end: len(content), level: level, title: title, hierarchy: path})
	}
	err := goldmarkast.Walk(root, func(node goldmarkast.Node, entering bool) (goldmarkast.WalkStatus, error) {
		heading, ok := node.(*goldmarkast.Heading)
		if !entering || !ok {
			return goldmarkast.WalkContinue, nil
		}
		start := headingSourceStart(content, heading)
		title := normalizeMarkdownHeadingTitle(heading, source)
		if title != "" {
			add(start, heading.Level, title)
		}
		return goldmarkast.WalkSkipChildren, nil
	})
	if err != nil || len(sections) == 0 {
		var fence documentparser.MarkdownFence
		forEachMarkdownLine(content, func(start, end int, line string) {
			if fence.Consume(line) {
				return
			}
			title := strings.TrimSpace(line)
			match := policyHeading.FindStringSubmatch(title)
			if match == nil {
				return
			}
			if match[1] == "条" {
				title = match[0]
			}
			add(start, policyLevels[match[1]], title)
		})
	}
	return sections
}

func headingSourceStart(content string, heading *goldmarkast.Heading) int {
	if heading == nil || heading.Lines() == nil || heading.Lines().Len() == 0 {
		return 0
	}
	start := heading.Lines().At(0).Start
	if start < 0 {
		start = 0
	}
	if start > len(content) {
		start = len(content)
	}
	for start > 0 && content[start-1] != '\n' {
		start--
	}
	return start
}

var policyHeading = regexp.MustCompile(`^第[一二三四五六七八九十百千万零〇两0-9]+([编章节条])`)

var policyLevels = map[string]int{"编": 1, "章": 2, "节": 3, "条": 4}

func forEachMarkdownLine(content string, fn func(start, end int, line string)) {
	for start := 0; start < len(content); {
		newline := strings.IndexByte(content[start:], '\n')
		if newline < 0 {
			fn(start, len(content), content[start:])
			return
		}
		end := start + newline + 1
		fn(start, end, content[start:end])
		start = end
	}
}

func normalizeMarkdownHeadingTitle(heading *goldmarkast.Heading, source []byte) string {
	var buf strings.Builder
	writeMarkdownHeadingText(&buf, heading, source)
	title := buf.String()
	for {
		normalized := strings.TrimSpace(title)
		normalized = strings.Trim(normalized, "*_`")
		normalized = strings.TrimSpace(normalized)
		if normalized == title {
			break
		}
		title = normalized
	}
	return strings.Join(strings.Fields(title), " ")
}

// 按语法节点提取标题，避免去掉反引号后把代码里的路径误当作正文转义。
func writeMarkdownHeadingText(buf *strings.Builder, node goldmarkast.Node, source []byte) {
	if node.Kind() == goldmarkast.KindCodeSpan {
		buf.Write(node.Text(source))
		return
	}
	if !node.HasChildren() {
		buf.WriteString(canonical.UnescapeMarkdownPunctuation(string(node.Text(source))))
		if text, ok := node.(*goldmarkast.Text); ok && text.SoftLineBreak() {
			buf.WriteByte('\n')
		}
		return
	}
	for child := node.FirstChild(); child != nil; child = child.NextSibling() {
		writeMarkdownHeadingText(buf, child, source)
	}
}

var (
	atxHeadingLine  = regexp.MustCompile(`^ {0,3}#{1,6}(?:[ \t]|\r?$)`)
	setextUnderline = regexp.MustCompile(`(?m)^ {0,3}(?:=+|-+)[ \t]*\r?$`)
)

// IsOrphanMarkdownHeading 判断非空切片是否全由标题组成，供体检与切分使用同一判据。
func IsOrphanMarkdownHeading(content string) bool {
	return strings.TrimSpace(content) != "" && !markdownSectionHasIndexableBody(content)
}

func markdownSectionHasIndexableBody(content string) bool {
	for line := range strings.SplitSeq(content, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if atxHeadingLine.MatchString(line) {
			continue
		}
		if !setextUnderline.MatchString(content) {
			return true
		}
		// 下划线标题需要结合上下行判断，交由同一 Markdown 解析器区分标题与分隔线。
		root := goldmark.New().Parser().Parse(goldmarktext.NewReader([]byte(content)))
		for node := root.FirstChild(); node != nil; node = node.NextSibling() {
			if node.Kind() != goldmarkast.KindHeading {
				return true
			}
		}
		return false
	}
	return false
}

// 独立的行内公式沿用原有单元类型，识别依据为表达式本身。
var standaloneFormula = regexp.MustCompile("(?m)^ *`[^`\\n]+[=＝][^`\\n]+[×÷*/+−-][^`\\n]+` *$")

func markdownChunkingUnit(content string) string {
	if standaloneFormula.MatchString(content) {
		return "formula"
	}
	return "markdown_heading_section"
}

type markdownBlock struct {
	span
	kind string
}

// markdownBlocks 按原文字节坐标识别连续段落、围栏和以分隔行确认的表格。
func markdownBlocks(content string) []markdownBlock {
	lines := strings.SplitAfter(content, "\n")
	var blocks []markdownBlock
	start := 0
	for i := 0; i < len(lines); {
		line := lines[i]
		if strings.TrimSpace(line) == "" {
			start += len(line)
			i++
			continue
		}
		end := start + len(line)
		kind := "text"
		var fence documentparser.MarkdownFence
		switch {
		case fence.Consume(line):
			kind = "code"
			i++
			for i < len(lines) && fence != "" {
				fence.Consume(lines[i])
				end += len(lines[i])
				i++
			}
		case documentparser.IsPipeRow(line) && i+1 < len(lines) && documentparser.IsPipeSeparator(lines[i+1]):
			kind = "table"
			i++
			for i < len(lines) && !fence.Consume(lines[i]) && documentparser.IsPipeRow(lines[i]) {
				end += len(lines[i])
				i++
			}
		default:
			i++
			// 空行分隔段落；紧邻的围栏或表头也会终止段落。
			for i < len(lines) && strings.TrimSpace(lines[i]) != "" {
				if fence.Consume(lines[i]) || (documentparser.IsPipeRow(lines[i]) && i+1 < len(lines) && documentparser.IsPipeSeparator(lines[i+1])) {
					break
				}
				end += len(lines[i])
				i++
			}
		}
		blocks = append(blocks, markdownBlock{span{start, end}, kind})
		start = end
	}
	return blocks
}

func markdownContentType(content string) string {
	kind := ""
	for _, block := range markdownBlocks(content) {
		if block.kind == "text" && !markdownSectionHasIndexableBody(content[block.start:block.end]) {
			continue
		}
		if kind != "" && block.kind != kind {
			return "mixed"
		}
		kind = block.kind
	}
	if kind == "" {
		return "text"
	}
	return kind
}

func splitMarkdownBlocks(content string, base int, req Request) []markdownSegment {
	var result []markdownSegment
	var pending *markdownSegment
	flush := func() {
		if pending != nil {
			result = append(result, *pending)
			pending = nil
		}
	}
	for _, block := range markdownBlocks(content) {
		raw := strings.TrimSuffix(content[block.start:block.end], "\n")
		raw = strings.TrimSuffix(raw, "\r")
		end := block.start + len(raw)
		limit := req.chunkLimit()
		if block.kind == "code" {
			limit = req.codeLimit()
		}
		var pieces []markdownSegment
		switch block.kind {
		case "code":
			pieces = splitCodeBlock(raw, base+block.start, limit)
		case "table":
			head, sep, rows := tableLines(raw)
			pieces = splitTableLines(head+"\n"+sep, rows, base+block.start, limit)
		default:
			if markdownSectionHasIndexableBody(raw) {
				pieces = splitParagraph(raw, base+block.start, limit)
			} else {
				pieces = []markdownSegment{{raw, base + block.start, base + end}}
			}
		}
		if len(pieces) != 1 || pieces[0].content != raw {
			if len(pieces) > 1 && pending != nil && !markdownSectionHasIndexableBody(pending.content) {
				// 首片沿用原文的标题及间距。字节预算不足时只保留小节元数据。
				prefix := content[pending.start-base : block.start]
				if len(prefix)+len(pieces[0].content) <= defaultMaxChunkContentBytes {
					pieces[0].content = prefix + pieces[0].content
					pieces[0].start = pending.start
				}
				pending = nil
			}
			flush()
			result = append(result, pieces...)
			continue
		}
		if pending != nil {
			combined := content[pending.start-base : end]
			if len(combined) <= defaultMaxChunkContentBytes && utf8.RuneCountInString(combined) <= req.chunkLimit() {
				pending.content = combined
				pending.end = base + end
				continue
			}
			flush()
		}
		pending = &pieces[0]
	}
	flush()
	return result
}

// prefixBudget 同时遵守字符预算与存储字节限制。
func prefixBudget(text string, limit, byteLimit int) int {
	for pos, r := range text {
		if limit == 0 || pos+utf8.RuneLen(r) > byteLimit {
			return pos
		}
		limit--
	}
	return len(text)
}

func splitParagraph(raw string, start, limit int) []markdownSegment {
	var pieces []markdownSegment
	for raw != "" {
		n := prefixBudget(raw, limit, defaultMaxChunkContentBytes)
		if n < len(raw) {
			if newline := strings.LastIndexByte(raw[:n], '\n'); newline >= 0 {
				n = newline + 1
			}
		}
		piece := strings.TrimSpace(raw[:n])
		if piece != "" {
			offset := start + strings.Index(raw[:n], piece)
			pieces = append(pieces, markdownSegment{piece, offset, offset + len(piece)})
		}
		start += n
		raw = raw[n:]
	}
	return pieces
}

func splitCodeBlock(raw string, start, limit int) []markdownSegment {
	open, body, _ := strings.Cut(raw, "\n")
	var fence documentparser.MarkdownFence
	fence.Consume(open)
	closeLine := string(fence)
	last := strings.LastIndexByte(body, '\n') + 1
	fence.Consume(body[last:])
	closed := fence == ""
	if closed {
		closeLine = body[last:]
		body = body[:last]
		if len(raw) <= defaultMaxChunkContentBytes && utf8.RuneCountInString(raw) <= limit {
			return []markdownSegment{{raw, start, start + len(raw)}}
		}
	}
	header := open + "\n"
	budget := maxInt(1, limit-utf8.RuneCountInString(header+closeLine)-1)
	pos := start + len(header)
	var pieces []markdownSegment
	for {
		n := prefixBudget(body, budget, maxInt(utf8.UTFMax, defaultMaxChunkContentBytes-len(header)-len(closeLine)-1))
		if n < len(body) {
			n = codeBoundary(body[:n])
		}
		piece := header + body[:n]
		if !strings.HasSuffix(piece, "\n") {
			piece += "\n"
		}
		pieces = append(pieces, markdownSegment{piece + closeLine, pos, pos + n})
		pos += n
		body = body[n:]
		if body == "" {
			break
		}
	}
	pieces[0].start = start
	pieces[len(pieces)-1].end = start + len(raw)
	return pieces
}

func codeBoundary(window string) int {
	lastLine, preferred := 0, 0
	offset := 0
	for line := range strings.SplitAfterSeq(window, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" && strings.HasSuffix(line, "\n") {
			preferred = offset + len(line)
		}
		for _, prefix := range []string{"func ", "type ", "class ", "def "} {
			if offset > 0 && strings.HasPrefix(trimmed, prefix) {
				preferred = offset
				break
			}
		}
		offset += len(line)
		if strings.HasSuffix(line, "\n") {
			lastLine = offset
		}
	}
	if preferred > 0 {
		return preferred
	}
	if lastLine > 0 {
		return lastLine
	}
	return len(window)
}

// tableLines 取出表头、分隔行和后续数据行。
func tableLines(raw string) (string, string, string) {
	head, rest, _ := strings.Cut(raw, "\n")
	sep, rows, _ := strings.Cut(rest, "\n")
	return head, sep, rows
}

// splitTableLines 按整行分组，重复前缀计入预算，偏移仅对应原文。
func splitTableLines(header, rows string, start, limit int) []markdownSegment {
	headerSize := utf8.RuneCountInString(header)
	var result []markdownSegment
	var data strings.Builder
	count := headerSize
	pos := start + len(header)
	begin := start
	for row := range strings.SplitSeq(rows, "\n") {
		if row == "" && rows == "" {
			break
		}
		rowSize := 1 + utf8.RuneCountInString(row)
		if data.Len() > 0 && (count+rowSize > limit || len(header)+data.Len()+len(row)+1 > defaultMaxChunkContentBytes) {
			result = append(result, markdownSegment{header + data.String(), begin, pos})
			begin = pos + 1
			data.Reset()
			count = headerSize
		}
		// 单行自身超限时，在对应列中续写单元格，各片仍可凭表头解释。
		if headerSize+rowSize > limit || len(header)+len(row)+1 > defaultMaxChunkContentBytes {
			for _, part := range splitWideRow(header, row, limit) {
				result = append(result, markdownSegment{header + "\n" + part, begin, pos + 1 + len(row)})
			}
			pos += 1 + len(row)
			begin = pos + 1
			continue
		}
		data.WriteByte('\n')
		data.WriteString(row)
		count += rowSize
		pos += len(row) + 1
	}
	if data.Len() > 0 || len(result) == 0 {
		result = append(result, markdownSegment{header + data.String(), begin, pos})
	}
	return result
}

func splitWideRow(header, row string, limit int) []string {
	cells := documentparser.PipeCells(row)
	// 计算空表格行及换行占用的预算，至少留出一个完整字符。
	frame := len(cells)*3 + 2
	runeBudget := maxInt(1, limit-utf8.RuneCountInString(header)-frame)
	byteBudget := maxInt(utf8.UTFMax, defaultMaxChunkContentBytes-len(header)-frame)
	var parts []string
	for {
		fields := make([]string, len(cells))
		runes, bytes := runeBudget, byteBudget
		more := false
		for i, value := range cells {
			n := prefixBudget(value, runes, bytes)
			fields[i] = value[:n]
			cells[i] = value[n:]
			more = more || n < len(value)
			runes -= utf8.RuneCountInString(fields[i])
			bytes -= n
		}
		parts = append(parts, "| "+strings.Join(fields, " | ")+" |")
		if !more {
			return parts
		}
	}
}

func cloneMetadata(input map[string]interface{}) map[string]interface{} {
	if len(input) == 0 {
		return map[string]interface{}{}
	}
	out := make(map[string]interface{}, len(input))
	for key, value := range input {
		out[key] = value
	}
	return out
}
