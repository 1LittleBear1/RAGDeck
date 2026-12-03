package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestPublicNoteByteLimit(t *testing.T) {
	note := PublicIngestInput{Title: strings.Repeat("题", 200), Content: strings.Repeat("a", MaxNoteBytes)}
	if err := note.Validate(); err != nil {
		t.Fatal(err)
	}
	note.Content += "。"
	if err := note.Validate(); !errors.Is(err, ErrNoteTooLarge) {
		t.Fatal(err)
	}
	note.Content = "正文"
	note.Title += "题"
	if err := note.Validate(); err == nil {
		t.Fatal("应拒绝超长标题")
	}
}
