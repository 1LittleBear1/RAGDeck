package cleaner

import (
	"context"
	"testing"
)

func TestPDFCleaner_FileType(t *testing.T) {
	c := NewPDFCleaner()
	if ft := c.FileType(); ft != "pdf" {
		t.Errorf("expected 'pdf', got '%s'", ft)
	}
}

func TestPDFCleaner_Empty(t *testing.T) {
	c := NewPDFCleaner()
	cleaned, report, err := c.Clean(context.Background(), "", CleanOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cleaned != "" {
		t.Errorf("expected empty string, got '%s'", cleaned)
	}
	if report.CleanedLength != 0 {
		t.Errorf("expected 0, got %d", report.CleanedLength)
	}
}

func TestPDFCleaner_BasicCleaning(t *testing.T) {
	c := NewPDFCleaner()
	raw := "Hello World\n\n\n\nToo many blanks\n\n\n   trailing spaces   "
	opts := CleanOptions{
		MaxConsecutiveBlankLines: 2,
	}
	cleaned, report, err := c.Clean(context.Background(), raw, opts)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cleaned) == 0 {
		t.Error("expected non-empty result")
	}
	if len(report.Steps) == 0 {
		t.Error("expected some steps in report")
	}
}

func TestRemoveKnownHeaderFooterPatterns(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "page number cn",
			input: "第 1 页\ncontent",
			want:  "\ncontent",
		},
		{
			name:  "page number with dash",
			input: "- 3 -\ncontent",
			want:  "\ncontent",
		},
		{
			name:  "page of total",
			input: "Page 5 of 20\ncontent",
			want:  "\ncontent",
		},
		{
			name:  "copyright english",
			input: "Copyright © 2024 Corp.\ncontent",
			want:  "\ncontent",
		},
		{
			name:  "copyright chinese",
			input: "版权所有 翻印必究\ncontent",
			want:  "\ncontent",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := stripKnownHeaderFooterPatterns(tt.input)
			if got != tt.want {
				t.Errorf("stripKnownHeaderFooterPatterns() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestMergeBrokenLines(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "no change when sentence ends properly",
			input: "这是第一句话。\n这是第二句话。",
			want:  "这是第一句话。\n这是第二句话。",
		},
		{
			name:  "merge broken chinese line",
			input: "这是一句被PDF错误\n断开的中文句子。",
			want:  "这是一句被PDF错误断开的中文句子。",
		},
		{
			name:  "merge broken english line ends lowercase next starts lowercase",
			input: "this is a broken\nline of text.",
			want:  "this is a brokenline of text.",
		},
		{
			name:  "do not merge when next line is a list",
			input: "Some text here\n1. First item\n2. Second item",
			want:  "Some text here\n1. First item\n2. Second item",
		},
		{
			name:  "do not merge when next line starts with bullet",
			input: "Some text\n• bullet point\n• another",
			want:  "Some text\n• bullet point\n• another",
		},
		{
			name:  "do not merge when next line is heading",
			input: "Some text\n## Section Title\ncontent",
			want:  "Some text\n## Section Title\ncontent",
		},
		{
			name:  "do not merge when next line starts with uppercase letter (new sentence)",
			input: "this is a sentence.\nNew sentence starts here.",
			want:  "this is a sentence.\nNew sentence starts here.",
		},
		{
			name:  "merge chinese with digit start on next line",
			input: "根据数据显示\n2024年的增长率为",
			want:  "根据数据显示2024年的增长率为",
		},
		{
			name:  "merge with bracket start on next line",
			input: "详细说明见附录\n（见附件A）的相关内容。",
			want:  "详细说明见附录（见附件A）的相关内容。",
		},
		{
			name:  "no merge empty next line",
			input: "current line\n\nnext content",
			want:  "current line\n\nnext content",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mergeBrokenLines(tt.input)
			if got != tt.want {
				t.Errorf("mergeBrokenLines() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFilterGarbledChars(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "remove unicode replacement chars",
			input: "Hello\uFFFD\uFFFD\uFFFDworld",
			want:  "Helloworld",
		},
		{
			name:  "remove GBK garble chars",
			input: "你好锟斤拷世界",
			want:  "你好世界",
		},
		{
			name:  "remove block chars",
			input: "text■□■more",
			want:  "textmore",
		},
		{
			name:  "normal text unchanged",
			input: "这是正常的中文文本。English text works too.",
			want:  "这是正常的中文文本。English text works too.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := filterGarbledChars(tt.input)
			// 比较时需要同时移除因正则产生的空行
			if got != tt.want {
				t.Errorf("filterGarbledChars() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPDFCleaner_FullPipeline(t *testing.T) {
	c := NewPDFCleaner()

	raw := "第 1 页\n\nRAG（检索增强生成）技术\n近年来获得了广泛的\n关注与应用。\n\n锟斤拷烫烫\n\nPage 2 of 10\n\n矢量数据库的选择\n对于RAG系统性能\n至关重要。\n\n版权所有 2024"

	opts := CleanOptions{
		RemoveHeaderFooter:       true,
		MergeBrokenLines:         true,
		MaxConsecutiveBlankLines: 2,
	}

	cleaned, report, err := c.Clean(context.Background(), raw, opts)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(cleaned) == 0 {
		t.Error("expected non-empty output")
	}

	// 页眉页脚应被移除
	if contains(cleaned, "第 1 页") || contains(cleaned, "Page 2 of 10") {
		t.Error("header/footer should be removed")
	}

	// 乱码应被移除
	if contains(cleaned, "锟斤拷") {
		t.Error("garbled chars should be removed")
	}

	// 版权声明应被移除
	if contains(cleaned, "版权所有") {
		t.Error("copyright should be removed")
	}

	// 报告中应有相应步骤
	stepNames := make(map[string]bool)
	for _, s := range report.Steps {
		stepNames[s.StepName] = true
	}
	expectedSteps := []string{"pdf_header_footer_removal", "pdf_broken_line_merge", "pdf_garbled_filter"}
	for _, expected := range expectedSteps {
		if !stepNames[expected] {
			t.Errorf("expected step %q in report", expected)
		}
	}

	t.Logf("cleaned text: %s", cleaned)
	t.Logf("report: %+v", report)
}

func TestPDFCleaner_WithoutOpts(t *testing.T) {
	c := NewPDFCleaner()

	raw := "第 1 页\n\n测试内容锟斤拷\n\n版权所有"

	opts := CleanOptions{
		RemoveHeaderFooter: false,
		MergeBrokenLines:   false,
		// 乱码过滤始终开启（非 opt 控制）
	}

	cleaned, _, err := c.Clean(context.Background(), raw, opts)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 不启用页眉页脚时，不应移除"第 1 页"
	if !contains(cleaned, "第 1 页") {
		t.Error("header should NOT be removed when opt is false")
	}
	// 乱码始终过滤
	if contains(cleaned, "锟斤拷") {
		t.Error("garbled chars should always be filtered")
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && len(substr) > 0 && searchSubstring(s, substr))
}

func searchSubstring(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
