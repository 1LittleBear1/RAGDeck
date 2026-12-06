package domain

import (
	"regexp"
	"strings"
	"unicode"
)

var markdownCommentPattern = regexp.MustCompile(`(?s)<!--.*?-->`)
var markdownHeadingPattern = regexp.MustCompile(`(?m)^\s{0,3}#{1,6}\s+.*$`)
var markdownSeparatorPattern = regexp.MustCompile(`(?m)^\s{0,3}([-*_]\s*){3,}$`)

// ChunkQualityReport records why split chunks were rejected before indexing.
type ChunkQualityReport struct {
	Rejected int
	Reasons  map[string]int
}

// FilterIndexableChunks rejects formatting-only chunks before IDs, embeddings,
// statistics, and vector writes are produced.
func FilterIndexableChunks(chunks []DocumentChunk) ([]DocumentChunk, ChunkQualityReport) {
	report := ChunkQualityReport{Reasons: map[string]int{}}
	filtered := make([]DocumentChunk, 0, len(chunks))
	for _, chunk := range chunks {
		reason := nonIndexableReason(chunk.Content)
		if reason != "" {
			report.Rejected++
			report.Reasons[reason]++
			continue
		}
		filtered = append(filtered, chunk)
	}
	return filtered, report
}

func nonIndexableReason(content string) string {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return "blank"
	}

	withoutComments := strings.TrimSpace(markdownCommentPattern.ReplaceAllString(trimmed, ""))
	if withoutComments == "" {
		return "html_comment_only"
	}

	withoutHeadings := strings.TrimSpace(markdownHeadingPattern.ReplaceAllString(withoutComments, ""))
	if withoutHeadings == "" {
		return "heading_only"
	}

	withoutSeparators := strings.TrimSpace(markdownSeparatorPattern.ReplaceAllString(withoutHeadings, ""))
	if withoutSeparators == "" {
		return "markdown_separator_only"
	}

	for _, r := range withoutSeparators {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return ""
		}
	}
	return "formatting_only"
}
