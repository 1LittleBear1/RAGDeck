package infrastructure

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"

	"interview-agents/internal/contexts/kb/domain"
)

func extractPage(body []byte, mediaType, encoding string) (domain.FetchedWebPage, error) {
	page := domain.FetchedWebPage{ContentType: mediaType}
	if encoding == "" && mediaType == "text/html" {
		_, encoding, _ = charset.DetermineEncoding(body, "")
	}
	var decoder transform.Transformer
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "gbk", "gb2312", "x-gbk", "gb_2312-80":
		decoder = simplifiedchinese.GBK.NewDecoder()
	case "gb18030":
		decoder = simplifiedchinese.GB18030.NewDecoder()
	}
	if decoder != nil {
		decoded, _, err := transform.Bytes(decoder, body)
		if err != nil {
			return page, fmt.Errorf("%w：网页编码转换失败", domain.ErrURLFetchFailed)
		}
		body = decoded
	}
	if mediaType == "text/html" {
		root, err := html.Parse(bytes.NewReader(body))
		if err != nil {
			return page, fmt.Errorf("%w：HTML 解析失败", domain.ErrURLFetchFailed)
		}
		selection := articleSelection{}
		selection.inspect(root)
		if selection.best != nil {
			renderer := markdownRenderer{}
			renderer.render(selection.best, "")
			if renderer.overflow {
				return page, domain.ErrURLBodyTooLarge
			}
			page.Markdown = strings.TrimSpace(string(renderer.out))
			page.ContentChars = selection.chars
		}
		page.Title = selection.title
	} else {
		txt := strings.ReplaceAll(string(body), "\r\n", "\n")
		page.Markdown = strings.Trim(strings.ReplaceAll(txt, "\r", "\n"), "\n")
		first, _, _ := strings.Cut(page.Markdown, "\n")
		if title, ok := strings.CutPrefix(strings.TrimSpace(first), "# "); ok {
			page.Title = strings.TrimSpace(title)
		}
		page.ContentChars = visibleChars(page.Markdown)
	}
	if page.ContentChars < domain.DefaultURLMinContentChars {
		return page, domain.ErrURLContentInsufficient
	}
	return page, nil
}

func visibleChars(text string) int {
	count := 0
	for _, r := range text {
		if !unicode.IsSpace(r) {
			count++
		}
	}
	return count
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

var noiseClass = regexp.MustCompile(`(?i)(^|[^a-z0-9])(nav(bar|igation)?|sidebar|footer|breadcrumbs?|comments?|cookies?|banner|advert(isement)?|recommend(ation|ed)?|share)([^a-z0-9]|$)`)

// 有些主题把整个正文放在名为 sidebar-layout 的布局节点下。
var layoutClass = regexp.MustCompile(`(?i)(^|[^a-z0-9])(layout|page-wrapper|page-container)([^a-z0-9]|$)`)

type articleSelection struct {
	best                   *html.Node
	priority, score, chars int
	title                  string
}
type subtreeStats struct {
	chars, linkChars int
	main             bool
}

// 后序统计使每个节点只参与一次候选评分，保留包裹主容器的外层布局。
func (s *articleSelection) inspect(n *html.Node) subtreeStats {
	if n.Type == html.TextNode {
		return subtreeStats{chars: visibleChars(n.Data)}
	}
	if n.Type == html.ElementNode {
		switch n.Data {
		case "script", "style", "noscript", "iframe", "svg", "canvas", "nav", "footer", "aside", "form", "button", "template":
			n.Parent.RemoveChild(n)
			return subtreeStats{}
		}
		for _, a := range n.Attr {
			if a.Key == "hidden" {
				n.Parent.RemoveChild(n)
				return subtreeStats{}
			}
		}
		if n.Data == "title" && n.Parent != nil && n.Parent.Data == "head" {
			s.title = strings.Join(strings.Fields(nodeText(n)), " ")
		}
	}
	// 在确定此子树是否可见前暂存其候选，避免保留已剔除节点。
	previous := *s
	var stats subtreeStats
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		child := s.inspect(c)
		stats.chars += child.chars
		stats.linkChars += child.linkChars
		stats.main = stats.main || child.main
		c = next
	}
	if n.Type != html.ElementNode {
		return stats
	}
	priority := 0
	switch {
	case n.Data == "article":
		priority = 3
	case n.Data == "main" || strings.EqualFold(attr(n, "role"), "main"):
		priority = 2
	case n.Data == "body" || n.Data == "section" || n.Data == "div":
		priority = 1
	}
	stats.main = stats.main || priority >= 2
	classes := attr(n, "class") + " " + attr(n, "id")
	if !stats.main && n.Data != "html" && n.Data != "body" && noiseClass.MatchString(classes) && !layoutClass.MatchString(classes) {
		*s = previous
		n.Parent.RemoveChild(n)
		return subtreeStats{}
	}
	if n.Data == "a" {
		stats.linkChars = stats.chars
	}
	score := stats.chars - 2*stats.linkChars
	if priority > 0 && stats.chars > 0 && (priority > s.priority || priority == s.priority && score > s.score) {
		s.best, s.priority, s.score, s.chars = n, priority, score, stats.chars
	}
	return stats
}

func nodeText(n *html.Node) string {
	var text []byte
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			text = append(text, n.Data...)
			return
		}
		if n.Type == html.ElementNode && n.Data == "br" {
			text = append(text, '\n')
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return string(text)
}

// 写入时合并块间空行；代码块内部逐行原样写入。
type markdownRenderer struct {
	out             []byte
	breaks          int
	space, overflow bool
}

func (r *markdownRenderer) write(s string) {
	if r.overflow {
		return
	}
	if len(r.out)+len(s) > domain.DefaultURLMaxBodyBytes*3 {
		r.overflow = true
		return
	}
	r.out = append(r.out, s...)
}
func (r *markdownRenderer) line(n int) {
	r.breaks = max(n, r.breaks)
	r.space = false
}
func (r *markdownRenderer) emit(text, prefix string) {
	if text == "" || r.overflow {
		return
	}
	if len(r.out) == 0 {
		r.write(prefix)
	} else if r.breaks > 0 {
		r.write(strings.Repeat("\n", r.breaks))
		r.write(prefix)
	} else if r.space {
		r.write(" ")
	}
	r.breaks = 0
	r.space = false
	r.write(text)
}

func (r *markdownRenderer) children(n *html.Node, prefix string) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		r.render(c, prefix)
	}
}

func (r *markdownRenderer) render(n *html.Node, prefix string) {
	if r.overflow {
		return
	}
	if n.Type == html.TextNode {
		fields := strings.Fields(n.Data)
		if len(fields) > 0 {
			leading := strings.TrimLeftFunc(n.Data, unicode.IsSpace) != n.Data
			r.space = r.space || leading
			r.emit(strings.Join(fields, " "), prefix)
		}
		if n.Data != "" && strings.TrimRightFunc(n.Data, unicode.IsSpace) != n.Data {
			r.space = true
		}
		return
	}
	if n.Type != html.ElementNode {
		return
	}
	switch n.Data {
	case "h1", "h2", "h3", "h4", "h5", "h6":
		r.line(2)
		r.emit(strings.Repeat("#", int(n.Data[1]-'0')), prefix)
		r.space = true
		r.children(n, prefix)
		r.line(2)
	case "p", "div", "section", "article", "main":
		r.line(2)
		r.children(n, prefix)
		r.line(2)
	case "br":
		r.write("  ")
		r.line(1)
	case "blockquote":
		r.line(2)
		r.children(n, prefix+"> ")
		r.line(2)
	case "ul", "ol":
		r.list(n, prefix)
	case "pre":
		code := strings.TrimSuffix(strings.ReplaceAll(nodeText(n), "\r\n", "\n"), "\n")
		language := ""
		if c := n.FirstChild; c != nil && c.Data == "code" {
			for _, class := range strings.Fields(attr(c, "class")) {
				if lang, ok := strings.CutPrefix(class, "language-"); ok && !strings.ContainsRune(lang, '`') {
					language = lang
					break
				}
			}
		}
		fence := codeFence(code)
		r.line(2)
		r.emit(fence+language, prefix)
		for line := range strings.SplitSeq(code, "\n") {
			r.write("\n")
			r.write(prefix)
			r.write(line)
		}
		r.line(1)
		r.emit(fence, prefix)
		r.line(2)
	case "table":
		r.table(n, prefix)
	default:
		r.children(n, prefix)
	}
}

func codeFence(code string) string {
	longest, run := 2, 0
	for _, c := range code {
		if c == '`' {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	return strings.Repeat("`", longest+1)
}

func (r *markdownRenderer) list(n *html.Node, prefix string) {
	r.line(1)
	index, err := strconv.Atoi(attr(n, "start"))
	if err != nil {
		index = 1
	}
	for li := n.FirstChild; li != nil; li = li.NextSibling {
		if li.Type != html.ElementNode || li.Data != "li" {
			continue
		}
		marker := "-"
		if n.Data == "ol" {
			marker = strconv.Itoa(index) + "."
			index++
		}
		r.emit(marker, prefix)
		r.space = true
		indent := prefix + strings.Repeat(" ", len(marker)+1)
		for c := li.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.ElementNode && c.Data == "p" {
				r.children(c, indent)
				r.line(1)
			} else {
				r.render(c, indent)
			}
		}
		r.line(1)
	}
}

func (r *markdownRenderer) table(n *html.Node, prefix string) {
	header := true
	var rows func(*html.Node)
	rows = func(parent *html.Node) {
		for tr := parent.FirstChild; tr != nil; tr = tr.NextSibling {
			switch tr.Data {
			case "thead", "tbody", "tfoot":
				rows(tr)
			case "tr":
				cells := []string{}
				for c := tr.FirstChild; c != nil; c = c.NextSibling {
					if c.Data == "th" || c.Data == "td" {
						value := strings.Join(strings.Fields(nodeText(c)), " ")
						cells = append(cells, strings.ReplaceAll(value, "|", "\\|"))
					}
				}
				if len(cells) == 0 {
					continue
				}
				r.line(1)
				r.emit("| "+strings.Join(cells, " | ")+" |", prefix)
				if header {
					r.line(1)
					r.emit("|"+strings.Repeat(" --- |", len(cells)), prefix)
					header = false
				}
			}
		}
	}
	r.line(2)
	rows(n)
	r.line(2)
}
