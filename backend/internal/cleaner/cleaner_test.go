package cleaner

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

var ctx = context.Background()

// ==================== encoding normalization ====================

func TestNormalizeEncoding_RemoveBOM(t *testing.T) {
	input := "\xEF\xBB\xBF\xE4\xBA\xB2\xEF\xBC\x8C\xE6\x82\xA8\xE5\xA5\xBD" // BOM + "亲，您好"
	result := normalizeEncoding(input)
	if strings.Contains(result, "\xEF\xBB\xBF") {
		t.Error("BOM header was not removed")
	}
}

func TestNormalizeEncoding_UnifyNewlines(t *testing.T) {
	input := "\xe7\xac\xac\xe4\xb8\x80\xe8\xa1\x8c\r\n\xe7\xac\xac\xe4\xba\x8c\xe8\xa1\x8c\r\xe7\xac\xac\xe4\xb8\x89\xe8\xa1\x8c"
	result := normalizeEncoding(input)
	if strings.Contains(result, "\r\n") || strings.Contains(result, "\r") {
		t.Error("mixed newlines were not unified")
	}
	// 验证行数
	if strings.Count(result, "\n") != 2 {
		t.Errorf("expected 2 newlines, got %d", strings.Count(result, "\n"))
	}
}

func TestNormalizeEncoding_RemoveNULL(t *testing.T) {
	input := "normal text\x00with null"
	result := normalizeEncoding(input)
	if strings.Contains(result, "\x00") {
		t.Error("NULL character was not removed")
	}
}

func TestNormalizeEncoding_RemoveControlChars(t *testing.T) {
	// \x02 (STX), \x03 (ETX) 等控制字符应被移除
	input := "hello\x02world\x03"
	result := normalizeEncoding(input)
	if strings.Contains(result, "\x02") || strings.Contains(result, "\x03") {
		t.Error("control characters were not removed")
	}
}

func TestNormalizeEncoding_KeepTabAndNewline(t *testing.T) {
	input := "col1\tcol2\nrow2\tval2"
	result := normalizeEncoding(input)
	if !strings.Contains(result, "\t") {
		t.Error("tab should be preserved")
	}
	if !strings.Contains(result, "\n") {
		t.Error("newline should be preserved")
	}
}

func TestNormalizeEncoding_Empty(t *testing.T) {
	result := normalizeEncoding("")
	if result != "" {
		t.Errorf("expected empty string, got %q", result)
	}
}

func TestNormalizeEncoding_OnlyControlChars(t *testing.T) {
	input := "\x00\x01\x02\x03"
	result := normalizeEncoding(input)
	if result != "" {
		t.Errorf("expected empty after removing all control chars, got %q", result)
	}
}

// ==================== blank line compression ====================

func TestCompressBlankLines_Normal(t *testing.T) {
	input := "line1\n\n\n\n\nline2"
	result := compressBlankLines(input, 3)
	// 应压缩为最多 2 个空行（即 3 个 \n 在内容行之间）
	// 不应有超过 4 个连续 \n
	if strings.Count(result, "\n\n\n\n") > 0 {
		t.Errorf("too many consecutive blank lines: %q", result)
	}
}

func TestCompressBlankLines_TwoBlankMax(t *testing.T) {
	input := "line1\n\n\n\n\nline2\n\nline3"
	result := compressBlankLines(input, 3)
	// 不应有超过 2 个连续空行
	lines := strings.Split(result, "\n")
	blankCount := 0
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			blankCount++
			if blankCount > 2 {
				t.Error("more than 2 consecutive blank lines found")
			}
		} else {
			blankCount = 0
		}
	}
}

func TestCompressBlankLines_NoBlankLines(t *testing.T) {
	input := "line1\nline2\nline3"
	result := compressBlankLines(input, 3)
	if result != input {
		t.Errorf("text with no blank lines should be unchanged, got %q", result)
	}
}

func TestCompressBlankLines_AllBlank(t *testing.T) {
	input := "\n\n\n\n\n"
	result := compressBlankLines(input, 3)
	if strings.Count(result, "\n") > 2 {
		t.Errorf("all-blank text should be compressed, got %d newlines", strings.Count(result, "\n"))
	}
}

// ==================== trailing space trim ====================

func TestTrimTrailingSpaces(t *testing.T) {
	input := "hello   \nworld \t \n"
	result := trimTrailingSpaces(input)
	lines := strings.Split(result, "\n")
	if strings.HasSuffix(lines[0], " ") {
		t.Error("trailing spaces on line 1 were not removed")
	}
	if strings.HasSuffix(lines[1], " ") || strings.HasSuffix(lines[1], "\t") {
		t.Error("trailing spaces/tabs on line 2 were not removed")
	}
}

// ==================== leading/trailing blank lines ====================

func TestRemoveLeadingBlankLines(t *testing.T) {
	input := "\n\n\nhello"
	result := removeLeadingBlankLines(input)
	if strings.HasPrefix(result, "\n") {
		t.Error("leading blank lines were not removed")
	}
}

func TestRemoveTrailingBlankLines(t *testing.T) {
	input := "hello\n\n\n"
	result := removeTrailingBlankLines(input)
	if strings.HasSuffix(result, "\n") {
		t.Error("trailing blank lines were not removed")
	}
}

// ==================== universalClean ====================

func TestUniversalClean_Comprehensive(t *testing.T) {
	input := "\xEF\xBB\xBFhello\x00\n\n\n\n\n\nworld  \n"
	opts := DefaultCleanOptions()
	cleaned, report := universalClean(input, opts)

	if cleaned == "" {
		t.Fatal("cleaned text is empty")
	}

	// 不应包含 BOM
	if strings.Contains(cleaned, "\xEF\xBB\xBF") {
		t.Error("BOM not removed")
	}

	// 不应包含 NULL
	if strings.Contains(cleaned, "\x00") {
		t.Error("NULL not removed")
	}

	// 报告非空
	if report == nil {
		t.Fatal("report is nil")
	}
	if len(report.Steps) == 0 {
		t.Error("report has no steps")
	}
	if report.RemovedChars <= 0 {
		t.Errorf("expected some removed chars, got %d", report.RemovedChars)
	}
}

func TestUniversalClean_EmptyInput(t *testing.T) {
	cleaned, report := universalClean("", DefaultCleanOptions())
	if cleaned != "" {
		t.Errorf("expected empty output, got %q", cleaned)
	}
	if report.RemovedChars != 0 {
		t.Errorf("expected 0 removed, got %d", report.RemovedChars)
	}
}

// ==================== CleanReport ====================

func TestCleanReport_Finalize(t *testing.T) {
	report := &CleanReport{
		OriginalLength: 100,
		CleanedLength:  90,
	}
	report.Finalize()

	if report.RemovedChars != 10 {
		t.Errorf("expected 10 removed, got %d", report.RemovedChars)
	}
	if report.QualityScore != 0.9 {
		t.Errorf("expected 0.9 quality, got %f", report.QualityScore)
	}
}

func TestCleanReport_ZeroOriginal(t *testing.T) {
	report := &CleanReport{
		OriginalLength: 0,
		CleanedLength:  0,
	}
	report.Finalize()
	if report.QualityScore != 0 {
		t.Errorf("expected 0 quality for empty input, got %f", report.QualityScore)
	}
}

func TestCleanReport_JSONMarshal(t *testing.T) {
	report := &CleanReport{
		OriginalLength: 100,
		CleanedLength:  85,
		RemovedChars:   15,
		Steps: []StepReport{
			{StepName: "encoding_normalization", CharsBefore: 100, CharsAfter: 90, Removed: 10, Details: "removed BOM"},
		},
		Warnings:     []string{"test warning"},
		QualityScore: 0.85,
	}

	data, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("failed to marshal report: %v", err)
	}
	if !strings.Contains(string(data), "encoding_normalization") {
		t.Error("marshaled JSON missing step name")
	}
}

// ==================== DefaultCleaner ====================

func TestDefaultCleaner_Clean(t *testing.T) {
	cleaner := NewDefaultCleaner()
	input := "\xEF\xBB\xBFHello\x00\n\n\n\n\n\nWorld  \n"
	cleaned, report, err := cleaner.Clean(ctx, input, DefaultCleanOptions())

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cleaned == "" {
		t.Fatal("cleaned text is empty")
	}
	if report == nil {
		t.Fatal("report is nil")
	}
	if strings.Contains(cleaned, "\xEF\xBB\xBF") {
		t.Error("BOM not removed by DefaultCleaner")
	}
}

func TestDefaultCleaner_FileType(t *testing.T) {
	cleaner := NewDefaultCleaner()
	if cleaner.FileType() != "default" {
		t.Errorf("expected 'default', got %q", cleaner.FileType())
	}
}

func TestDefaultCleaner_EmptyInput(t *testing.T) {
	cleaner := NewDefaultCleaner()
	cleaned, report, err := cleaner.Clean(ctx, "", DefaultCleanOptions())

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cleaned != "" {
		t.Errorf("expected empty output, got %q", cleaned)
	}
	if report.QualityScore != 0 {
		t.Errorf("expected 0 quality, got %f", report.QualityScore)
	}
}

// ==================== Pipeline ====================

func TestPipeline_Enabled(t *testing.T) {
	p := NewPipeline(DefaultCleanOptions(), true)
	input := "\xEF\xBB\xBFHello\n\n\n\nWorld  "
	cleaned, report, err := p.Run(ctx, input, "txt", nil)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cleaned == "" {
		t.Fatal("cleaned text is empty")
	}
	if report == nil {
		t.Fatal("report is nil")
	}
	if strings.Contains(cleaned, "\xEF\xBB\xBF") {
		t.Error("BOM not removed")
	}
}

func TestPipeline_Disabled(t *testing.T) {
	p := NewPipeline(DefaultCleanOptions(), false)
	input := "\xEF\xBB\xBFHello\n\n\n\nWorld"
	cleaned, report, err := p.Run(ctx, input, "txt", nil)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// 禁用时原文应不变
	if cleaned != input {
		t.Errorf("expected unchanged text when disabled, got %q", cleaned)
	}
	if report.QualityScore != 1.0 {
		t.Errorf("expected 1.0 quality when disabled, got %f", report.QualityScore)
	}
}

func TestPipeline_FileTypeRouting(t *testing.T) {
	p := NewPipeline(DefaultCleanOptions(), true)

	tests := []struct {
		fileType string
	}{
		{"txt"},
		{"md"},
		{"markdown"},
		{"pdf"},
		{"unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.fileType, func(t *testing.T) {
			input := "Hello world"
			cleaned, _, err := p.Run(ctx, input, tt.fileType, nil)
			if err != nil {
				t.Fatalf("unexpected error for %s: %v", tt.fileType, err)
			}
			if cleaned == "" {
				t.Errorf("empty output for file type %s", tt.fileType)
			}
		})
	}
}

func TestPipeline_EmptyInput(t *testing.T) {
	p := NewPipeline(DefaultCleanOptions(), true)
	cleaned, report, err := p.Run(ctx, "   ", "txt", nil)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cleaned != "" {
		t.Errorf("expected empty output, got %q", cleaned)
	}
	if report.QualityScore != 0 {
		t.Errorf("expected 0 quality, got %f", report.QualityScore)
	}
}

// ==================== regression: clean input unchanged ====================

func TestRegression_CleanMarkdownUnchanged(t *testing.T) {
	input := `# 客服话术

## 问候语

亲，您好！欢迎来到客服中心，请问有什么可以帮您的呢？

## 常见问题

### 账号相关

如果您的账号无法登录，请先尝试以下步骤：

1. 检查网络连接
2. 清除缓存后重试
3. 确认账号没有被冻结

### 退款流程

申请退款后，我们的财务团队会在 3-5 个工作日内处理。`

	p := NewPipeline(DefaultCleanOptions(), true)
	cleaned, _, err := p.Run(ctx, input, "markdown", nil)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 干净的 Markdown 不应被修改核心内容
	if !strings.Contains(cleaned, "客服话术") {
		t.Error("clean markdown title was modified")
	}
	if !strings.Contains(cleaned, "亲，您好") {
		t.Error("clean markdown greeting was modified")
	}
	if !strings.Contains(cleaned, "3-5 个工作日") {
		t.Error("clean markdown content was modified")
	}
}

func TestRegression_CleanTextUnchanged(t *testing.T) {
	input := "这是一段干净的文本，没有任何格式噪声。\n\n第二段内容也很正常。"
	p := NewPipeline(DefaultCleanOptions(), true)
	cleaned, _, err := p.Run(ctx, input, "txt", nil)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.Contains(cleaned, "这是一段干净的文本") {
		t.Error("clean text content was modified")
	}
	if !strings.Contains(cleaned, "第二段内容也很正常") {
		t.Error("clean text content was modified")
	}
}

func TestRegression_NoFalsePositive(t *testing.T) {
	// 验证不会误删中文标点结尾的行
	input := "这是第一句话。\n这是第二句话！\n这是第三句话？\n正常段落"
	p := NewPipeline(DefaultCleanOptions(), true)
	cleaned, _, err := p.Run(ctx, input, "txt", nil)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if strings.Count(cleaned, "。") != 1 {
		t.Errorf("Chinese period was removed or altered")
	}
}

// ==================== integration: with testdata ====================

func TestIntegration_MarkdownFile(t *testing.T) {
	data, err := os.ReadFile("testdata/dirty_markdown.md")
	if err != nil {
		t.Skipf("testdata not available: %v", err)
	}

	p := NewPipeline(DefaultCleanOptions(), true)
	cleaned, report, err := p.Run(ctx, string(data), "markdown", nil)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cleaned == "" {
		t.Fatal("cleaned markdown is empty")
	}
	if report == nil {
		t.Fatal("report is nil")
	}
	// Phase 1 不处理 HTML/YAML，仅验证不报错不丢内容
	if len(report.Steps) == 0 {
		t.Error("report has no steps")
	}
}

func TestIntegration_TXTFile(t *testing.T) {
	data, err := os.ReadFile("testdata/dirty_txt.txt")
	if err != nil {
		t.Skipf("testdata not available: %v", err)
	}

	p := NewPipeline(DefaultCleanOptions(), true)
	cleaned, report, err := p.Run(ctx, string(data), "txt", nil)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cleaned == "" {
		t.Fatal("cleaned txt is empty")
	}
	if report == nil {
		t.Fatal("report is nil")
	}
}

// ==================== benchmarks ====================

func BenchmarkNormalizeEncoding_1KB(b *testing.B) {
	input := strings.Repeat("Hello\x00World\n", 100) // ~1.1KB
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = normalizeEncoding(input)
	}
}

func BenchmarkUniversalClean_100KB(b *testing.B) {
	// 构建 ~100KB 文本
	paragraph := strings.Repeat("这是一段正常的客服话术文本内容，用于性能测试。", 10) + "\n\n"
	input := strings.Repeat(paragraph, 50) // ~17KB
	// 再加一些噪声
	input = "\xEF\xBB\xBF" + input + strings.Repeat("\n", 100)

	opts := DefaultCleanOptions()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = universalClean(input, opts)
	}
}

func BenchmarkPipeline_DefaultCleaner(b *testing.B) {
	p := NewPipeline(DefaultCleanOptions(), true)
	input := "\xEF\xBB\xBF" + strings.Repeat("Hello world\n", 200) + strings.Repeat("\n", 50)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _ = p.Run(ctx, input, "txt", nil)
	}
}
