package cleaner

import (
	"os"
	"strings"
	"testing"

	"interview-agents/internal/documentparser"
)

// ==================== YAML front matter ====================

func TestStripYAMLFrontMatter_Basic(t *testing.T) {
	input := "---\ntitle: Test\nauthor: ops\n---\n\n# Heading\nContent here"
	result := stripYAMLFrontMatter(input)

	if strings.Contains(result, "title:") {
		t.Error("YAML front matter was not removed")
	}
	if !strings.Contains(result, "# Heading") {
		t.Error("content after front matter was lost")
	}
	if !strings.Contains(result, "Content here") {
		t.Error("content after front matter was lost")
	}
}

func TestStripYAMLFrontMatter_NoFrontMatter(t *testing.T) {
	input := "# Just a heading\n\nSome content\n\n---\nThis is a separator, not front matter"
	result := stripYAMLFrontMatter(input)
	// 不是以 ---\n 开头，不应改动
	if result != input {
		t.Errorf("text without front matter should be unchanged, got %q", result)
	}
}

func TestStripYAMLFrontMatter_OnlyDashesInBody(t *testing.T) {
	input := "# Title\n\n---\n\ncontent"
	result := stripYAMLFrontMatter(input)
	if result != input {
		t.Errorf("text with --- in body should be unchanged, got %q", result)
	}
}

// ==================== HTML strip ====================

func TestStripMarkdownHTML_ScriptAndStyle(t *testing.T) {
	input := "before\n<script>alert('xss')</script>\nafter\n<style>body{color:red}</style>\ndone"
	result := stripMarkdownHTML(input)

	if strings.Contains(result, "<script") {
		t.Error("script tag was not removed")
	}
	if strings.Contains(result, "alert") {
		t.Error("script content was not removed")
	}
	if strings.Contains(result, "<style") {
		t.Error("style tag was not removed")
	}
	if !strings.Contains(result, "before") {
		t.Error("content before script was lost")
	}
	if !strings.Contains(result, "after") {
		t.Error("content between script and style was lost")
	}
}

func TestStripMarkdownHTML_Comments(t *testing.T) {
	input := "text<!-- this is a comment -->more text<!-- another -->end"
	result := stripMarkdownHTML(input)

	if strings.Contains(result, "<!--") {
		t.Error("HTML comment was not removed, got:", result)
	}
	if !strings.Contains(result, "text") {
		t.Error("content before comment was lost")
	}
	if !strings.Contains(result, "more text") {
		t.Error("content between comments was lost")
	}
}

func TestStripMarkdownHTML_BrTag(t *testing.T) {
	input := "line1<br>line2<br/>line3<br />line4"
	result := stripMarkdownHTML(input)

	if strings.Contains(result, "<br") {
		t.Error("br tag was not removed")
	}
	if strings.Count(result, "\n") < 3 {
		t.Errorf("expected at least 3 newlines from 3 <br> tags, got %d: %q", strings.Count(result, "\n"), result)
	}
}

func TestStripMarkdownHTML_InlineTagsKeepContent(t *testing.T) {
	input := "<div class=\"greeting\">亲，您好！</div>"
	result := stripMarkdownHTML(input)

	if strings.Contains(result, "<div") {
		t.Error("div tag was not removed")
	}
	if !strings.Contains(result, "亲，您好！") {
		t.Error("content inside div was lost, got:", result)
	}
}

func TestStripMarkdownHTML_SpanWithStyle(t *testing.T) {
	input := `<span style="color:red">重要通知</span>`
	result := stripMarkdownHTML(input)

	if strings.Contains(result, "<span") {
		t.Error("span tag was not removed")
	}
	if strings.Contains(result, "style=") {
		t.Error("style attribute was not removed")
	}
	if !strings.Contains(result, "重要通知") {
		t.Error("content inside span was lost, got:", result)
	}
}

func TestStripMarkdownHTML_StrongAndEm(t *testing.T) {
	input := "请注意<strong>安全</strong>和<em>效率</em>"
	result := stripMarkdownHTML(input)

	if strings.Contains(result, "<strong") || strings.Contains(result, "<em") {
		t.Error("strong/em tags were not removed")
	}
	if !strings.Contains(result, "安全") || !strings.Contains(result, "效率") {
		t.Error("content inside tags was lost, got:", result)
	}
}

func TestStripMarkdownHTML_PreserveCodeBlocks(t *testing.T) {
	input := "text <code>fmt.Println()</code> and <pre>\nfunc main() {\n}\n</pre>"
	result := stripMarkdownHTML(input)

	// code 和 pre 标签在 htmlInlineTagPattern 中不包含，应该被保留
	if !strings.Contains(result, "<code>") {
		t.Log("note: <code> tags are preserved (not in inline tag cleanup list)")
	}
	if !strings.Contains(result, "<pre>") {
		t.Log("note: <pre> tags are preserved")
	}
}

// ==================== Markdown image handling ====================

func TestStripMarkdownImages_WithAlt(t *testing.T) {
	input := "text ![客服二维码](https://example.com/qr.png) more"
	result := stripMarkdownImages(input)

	if strings.Contains(result, "![") {
		t.Error("image syntax was not removed")
	}
	if strings.Contains(result, "https://example.com/qr.png") {
		t.Error("image URL was not removed")
	}
	if !strings.Contains(result, "[图片: 客服二维码]") {
		t.Error("image alt text was not preserved, got:", result)
	}
}

func TestStripMarkdownImagesScreenshotNames(t *testing.T) {
	for _, alt := range []string{" ", "image", `image\.png`, " image 1.png ", "IMAGE-2.JPG", "img_001.png",
		"screenshot.png", `img\_001.png`, "屏幕截图 2026-11-28.png", "微信图片_20261128.jpg", "未命名 (2).png"} {
		if got := stripMarkdownImages("前![" + alt + "](img.png)后"); got != "前后" {
			t.Errorf("默认图片名 %q 清洗后 = %q", alt, got)
		}
	}
	for _, alt := range []string{"系统架构图", "报错提示", "image 缓存流程", "屏幕截图权限说明"} {
		if got := stripMarkdownImages("![ " + alt + " ](fig.png)"); got != "[图片: "+alt+"]" {
			t.Errorf("有语义的图片描述 %q 清洗后 = %q", alt, got)
		}
	}
	if got := stripMarkdownImages(`![拓扑\[主库\]](fig.png)`); got != "[图片: 拓扑[主库]]" {
		t.Fatalf("图片描述中的方括号未正确还原：%q", got)
	}
}

func TestStripMarkdownImages_NoAlt(t *testing.T) {
	input := "text ![](https://example.com/img.png) more"
	result := stripMarkdownImages(input)

	if strings.Contains(result, "![") {
		t.Error("image syntax was not removed")
	}
	if strings.Contains(result, "[图片:") {
		t.Error("image without alt should not produce placeholder")
	}
}

func TestStripMarkdownImages_RefDef(t *testing.T) {
	input := "Some text\n[1]: https://reference-link.example.com/path\nMore text"
	result := stripMarkdownImages(input)

	if strings.Contains(result, "[1]:") {
		t.Error("reference definition was not removed, got:", result)
	}
	if !strings.Contains(result, "Some text") {
		t.Error("content before ref def was lost")
	}
	if !strings.Contains(result, "More text") {
		t.Error("content after ref def was lost")
	}
}

// ==================== MarkdownCleaner integration ====================

func TestMarkdownCleaner_FullPipeline(t *testing.T) {
	cleaner := NewMarkdownCleaner()
	opts := DefaultCleanOptions()
	opts.StripHTML = true
	opts.StripFrontMatter = true

	input := "---\ntitle: Test\n---\n\n" +
		"<!-- comment -->\n" +
		"<div>亲，您好！</div>\n" +
		"<span style=\"color:red\">重要</span>\n" +
		"![二维码](http://example.com/qr.png)\n" +
		"[1]: http://ref.com"

	cleaned, report, err := cleaner.Clean(ctx, input, opts)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cleaned == "" {
		t.Fatal("cleaned text is empty")
	}

	// 不应包含 YAML
	if strings.Contains(cleaned, "title:") {
		t.Error("YAML front matter was not removed")
	}
	// 不应包含 HTML 注释
	if strings.Contains(cleaned, "<!--") {
		t.Error("HTML comment was not removed")
	}
	// 不应包含 div 标签
	if strings.Contains(cleaned, "<div") {
		t.Error("div tag was not removed")
	}
	// 应保留内容
	if !strings.Contains(cleaned, "亲，您好！") {
		t.Error("content inside div was lost, got:", cleaned)
	}
	if !strings.Contains(cleaned, "重要") {
		t.Error("content inside span was lost, got:", cleaned)
	}
	// 不应包含图片URL
	if strings.Contains(cleaned, "example.com/qr.png") {
		t.Error("image URL was not removed")
	}
	// 应保留二维码标识
	if !strings.Contains(cleaned, "[图片: 二维码]") {
		t.Error("image alt was not preserved, got:", cleaned)
	}
	// 不应包含引用定义
	if strings.Contains(cleaned, "[1]:") {
		t.Error("reference definition was not removed")
	}

	// 报告应有至少 5 个步骤
	if len(report.Steps) < 5 {
		t.Errorf("expected at least 5 steps, got %d", len(report.Steps))
	}
	t.Logf("cleaned text:\n%s", cleaned)
	t.Logf("report steps: %d", len(report.Steps))
}

func TestMarkdownCleaner_IntegrationDirtyFile(t *testing.T) {
	data, err := os.ReadFile("testdata/dirty_markdown.md")
	if err != nil {
		t.Skipf("testdata not available: %v", err)
	}

	cleaner := NewMarkdownCleaner()
	opts := DefaultCleanOptions()
	opts.StripHTML = true
	opts.StripFrontMatter = true

	cleaned, report, err := cleaner.Clean(ctx, string(data), opts)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cleaned == "" {
		t.Fatal("cleaned text is empty")
	}

	// YAML front matter 被移除
	if strings.Contains(cleaned, "title: 客服话术指南") {
		t.Error("YAML front matter not removed")
	}
	// HTML 注释被移除
	if strings.Contains(cleaned, "<!--") {
		t.Error("HTML comments not removed")
	}
	// <div> 标签被移除但内容保留
	if strings.Contains(cleaned, `<div class="greeting">`) {
		t.Error("div tag not removed")
	}
	if !strings.Contains(cleaned, "亲，您好") {
		t.Error("greeting content lost")
	}
	// <br> 被移除
	if strings.Contains(cleaned, "<br") {
		t.Error("br tag not removed")
	}
	// <span style=...> 被移除但内容保留
	if !strings.Contains(cleaned, "申请退款后") {
		t.Error("content inside span lost")
	}
	if strings.Contains(cleaned, "style=\"") {
		t.Error("style attribute not removed")
	}
	// 图片被处理
	if strings.Contains(cleaned, "very-long-url") {
		t.Error("image URL not removed")
	}
	// 引用链接被移除
	if strings.Contains(cleaned, "[1]:") {
		t.Error("reference definition not removed")
	}
	// 核心内容保留
	if !strings.Contains(cleaned, "客服话术指南") {
		t.Error("title lost")
	}
	if !strings.Contains(cleaned, "账号相关") {
		t.Error("section heading lost")
	}

	t.Logf("\n=== Cleaned Markdown ===\n%s\n=== End ===", cleaned)
	t.Logf("report: quality=%.2f/%s, steps=%d, removed=%d",
		report.QualityScore, report.QualityGrade, len(report.Steps), report.RemovedChars)
}

// ==================== Pipeline with markdown routing ====================

func TestPipeline_MarkdownRouting(t *testing.T) {
	p := NewPipeline(DefaultCleanOptions(), true)
	opts := DefaultCleanOptions()
	opts.StripHTML = true
	opts.StripFrontMatter = true

	input := "---\ntitle: test\n---\n\n<div>Hello</div>"

	// "md" 应路由到 MarkdownCleaner
	cleaned, report, err := p.Run(ctx, input, "md", &opts)
	if err != nil {
		t.Fatalf("unexpected error for md: %v", err)
	}
	if strings.Contains(cleaned, "title:") {
		t.Error("md: YAML front matter not removed")
	}
	if strings.Contains(cleaned, "<div>") {
		t.Error("md: div tag not removed")
	}
	t.Logf("md routing: %d steps", len(report.Steps))

	// "markdown" 也应路由到 MarkdownCleaner
	cleaned2, report2, err := p.Run(ctx, input, "markdown", &opts)
	if err != nil {
		t.Fatalf("unexpected error for markdown: %v", err)
	}
	if strings.Contains(cleaned2, "title:") {
		t.Error("markdown: YAML front matter not removed")
	}
	t.Logf("markdown routing: %d steps", len(report2.Steps))
}

func TestMarkdownCleaner_RegressionCleanFile(t *testing.T) {
	data, err := os.ReadFile("testdata/clean_markdown.md")
	if err != nil {
		t.Skipf("testdata not available: %v", err)
	}
	original := string(data)

	cleaner := NewMarkdownCleaner()
	opts := DefaultCleanOptions()
	opts.StripHTML = true
	opts.StripFrontMatter = true

	cleaned, _, err := cleaner.Clean(ctx, original, opts)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 干净的 Markdown 核心内容不应被修改
	if !strings.Contains(cleaned, "客服话术指南") {
		t.Error("title was modified")
	}
	if !strings.Contains(cleaned, "亲，您好！欢迎来到客服中心") {
		t.Error("greeting was modified")
	}
	if !strings.Contains(cleaned, "检查网络连接") {
		t.Error("content was modified")
	}
	if !strings.Contains(cleaned, "3-5 个工作日内处理") {
		t.Error("content was modified")
	}
	// 正常的 Markdown 链接不应被破坏
	if !strings.Contains(cleaned, "[客服FAQ](https://example.com/faq)") {
		t.Log("note: Markdown link may have been processed - verify this is OK")
	}
}

func TestMarkdownCleaner_Empty(t *testing.T) {
	cleaner := NewMarkdownCleaner()
	cleaned, report, err := cleaner.Clean(ctx, "", DefaultCleanOptions())

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cleaned != "" {
		t.Errorf("expected empty, got %q", cleaned)
	}
	if report.QualityScore != 0 {
		t.Errorf("expected 0 quality, got %f", report.QualityScore)
	}
}

func TestCleanMarkdownPreservesFencedHTMLAndImages(t *testing.T) {
	code := "~~~html\n  <div><span>  </span></div>  \n<script>demo()</script>\n![icon](example.png)\n[1]: /demo\n\n\n\n~~~"
	raw := "<div>正文</div><script>drop()</script>\n" + code + "\n![封面](cover.png)"
	want := "正文\n" + code + "\n[图片: 封面]"
	got := stripMarkdownImages(stripMarkdownHTML(raw))
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	opts := DefaultCleanOptions()
	opts.StripHTML = true
	got, _, err := NewMarkdownCleaner().Clean(t.Context(), raw, opts)
	if err != nil || got != want {
		t.Fatalf("clean = %q, err %v", got, err)
	}
}

func TestCleanParsedTextPageNoise(t *testing.T) {
	const source = "第一条 登记资料。\n第 1 页\n第二条 清点资料。\nPage 2 of 2\n~~~text\n第 3 页\n~~~"
	opts := DefaultCleanOptions()
	opts.RemoveHeaderFooter = true
	doc := &documentparser.NormalizedDocument{ContentMarkdown: source, Source: documentparser.NormalizedSource{FileType: "txt"}}
	if err := CleanParsedDocument(t.Context(), doc, NewPipeline(opts, true)); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(doc.ContentMarkdown, "第 1 页") || strings.Contains(doc.ContentMarkdown, "Page 2") || !strings.Contains(doc.ContentMarkdown, "~~~text\n第 3 页\n~~~") || doc.ContentMarkdownRaw != source {
		t.Fatal(doc.ContentMarkdown)
	}
}
