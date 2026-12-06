package domain

import "testing"

func TestFilterIndexableChunksRejectsMarkdownOnlyNoise(t *testing.T) {
	chunks := []DocumentChunk{
		{Content: "   "},
		{Content: "## 只有标题"},
		{Content: "---"},
		{Content: "<!-- parser comment -->"},
		{Content: "## 标题\n---"},
		{Content: "劳动仲裁通常需要准备身份证、劳动合同和工资记录。"},
	}

	filtered, report := FilterIndexableChunks(chunks)

	if len(filtered) != 1 {
		t.Fatalf("filtered chunks = %d, want 1", len(filtered))
	}
	if filtered[0].Content != chunks[5].Content {
		t.Fatalf("kept content = %q, want valid legal content", filtered[0].Content)
	}
	if report.Rejected != 5 {
		t.Fatalf("rejected = %d, want 5", report.Rejected)
	}
	if report.Reasons["blank"] != 1 ||
		report.Reasons["heading_only"] != 1 ||
		report.Reasons["markdown_separator_only"] != 2 ||
		report.Reasons["html_comment_only"] != 1 {
		t.Fatalf("unexpected rejection reasons: %#v", report.Reasons)
	}
}

func TestFilterIndexableChunksKeepsShortMeaningfulContent(t *testing.T) {
	filtered, report := FilterIndexableChunks([]DocumentChunk{
		{Content: "赔偿"},
		{Content: "2026年"},
	})

	if len(filtered) != 2 {
		t.Fatalf("filtered chunks = %d, want 2", len(filtered))
	}
	if report.Rejected != 0 {
		t.Fatalf("rejected = %d, want 0", report.Rejected)
	}
}
