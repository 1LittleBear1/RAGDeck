package infrastructure

import (
	"errors"
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
	"interview-agents/internal/contexts/kb/domain"
)

func TestArticleToStableMarkdown(t *testing.T) {
	body := []byte(`<title>售后政策</title><body><div class="sidebar-layout"><nav>噪声</nav>
 <article><h1>售后政策</h1><h2>运费</h2><h3>退回流程</h3>
 <p>适用于所有入驻商家。<br>确认退款后应及时通知顾客，并安排快递上门取件。</p>
 <ul><li>拍照<ol><li>保存凭据</li></ol></li></ul><blockquote><p>商家承担退货运费</p></blockquote>
 <pre><code class="language-go">  issue()

  refund()
</code></pre>
 <table><tr><th>类别</th><th>说明</th></tr><tr><td>甲|乙</td><td>免费</td></tr></table>
 <div class="comments">噪声</div><p hidden>噪声</p></article></div>
 <main>其他容器</main><aside>噪声</aside><footer>噪声</footer><script>噪声</script><style>噪声</style></body>`)
	page, err := extractPage(body, "text/html", "")
	if err != nil || page.Title != "售后政策" || strings.Contains(page.Markdown, "噪声") || strings.Contains(page.Markdown, "其他容器") {
		t.Fatal(page, err)
	}
	for _, snippet := range []string{"# 售后政策\n", "## 运费\n", "### 退回流程\n", "商家。  \n确认", "- 拍照\n  1. 保存凭据", "> 商家承担退货运费", "```go\n  issue()\n\n  refund()\n```", "| 类别 | 说明 |\n| --- | --- |\n| 甲\\|乙 | 免费 |"} {
		if !strings.Contains(page.Markdown, snippet) {
			t.Fatalf("缺少 %q：\n%s", snippet, page.Markdown)
		}
	}
	again, err := extractPage(body, "text/html", "")
	if err != nil || page != again {
		t.Fatal(again, err)
	}
}

func TestImportChineseEncodingAndThreshold(t *testing.T) {
	text := strings.Repeat("网页售后政策", 10)
	for _, label := range []string{"gb2312", "gbk", "gb18030"} {
		for _, meta := range []bool{true, false} {
			input := "<article>" + text + "</article>"
			header := label
			if meta {
				input = "<meta charset='" + label + "'>" + input
				header = ""
			}
			codec := simplifiedchinese.GBK
			if label == "gb18030" {
				codec = simplifiedchinese.GB18030
			}
			raw, err := codec.NewEncoder().Bytes([]byte(input))
			if err != nil {
				t.Fatal(err)
			}
			p, err := extractPage(raw, "text/html", header)
			if err != nil || p.Markdown != text || p.ContentChars != 60 {
				t.Fatal(label, p, err)
			}
		}
	}
	for _, body := range []string{"<div id='app'></div><script>" + text + "</script>", strings.Repeat("<h6>字</h6>", 49), "<div class='advert'><div>" + text + "</div></div>"} {
		if _, err := extractPage([]byte(body), "text/html", ""); !errors.Is(err, domain.ErrURLContentInsufficient) {
			t.Fatal(body, err)
		}
	}
	for _, mt := range []string{"text/plain", "text/markdown"} {
		p, err := extractPage([]byte("# 标题\r\n\r\n"+text), mt, "")
		if err != nil || p.Title != "标题" || strings.Contains(p.Markdown, "\r") || p.ContentChars != 63 {
			t.Fatal(p, err)
		}
	}
}

func TestImportMainRoleAndLinkDensity(t *testing.T) {
	body := strings.Repeat("条例", 30)
	for _, html := range []string{
		"<div class='sidebar-layout'><p>" + body + "</p></div>",
		"<div role='main'>" + body + "</div><div>其他</div>",
		"<div><div><a href='/'>" + strings.Repeat("其他", 80) + "</a></div><section>" + body + "</section></div>",
	} {
		page, err := extractPage([]byte(html), "text/html", "")
		if err != nil || page.Markdown != body {
			t.Fatal(page, err)
		}
	}
}
