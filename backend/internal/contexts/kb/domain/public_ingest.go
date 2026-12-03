package domain

import (
	"errors"
	"strings"
	"unicode/utf8"
)

const MaxNoteBytes = 102400

var ErrNoteTooLarge = errors.New("note content exceeds 102400 bytes")

// PublicIngestInput 描述外部写入接口接受的两类来源。
type PublicIngestInput struct {
	URL     string `json:"url,omitempty"`
	Title   string `json:"title,omitempty"`
	Content string `json:"content,omitempty"`
}

func (p PublicIngestInput) Validate() error {
	hasURL := strings.TrimSpace(p.URL) != ""
	hasContent := strings.TrimSpace(p.Content) != ""
	if hasURL == hasContent {
		return errors.New("provide exactly one of url or content")
	}
	if utf8.RuneCountInString(strings.TrimSpace(p.Title)) > 200 || (hasContent && strings.TrimSpace(p.Title) == "") {
		return errors.New("note title must contain 1..200 characters")
	}
	if utf8.RuneCountInString(p.URL) > 2048 {
		return errors.New("url exceeds 2048 characters")
	}
	if len(p.Content) > MaxNoteBytes {
		return ErrNoteTooLarge
	}
	return nil
}
