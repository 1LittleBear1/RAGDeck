package infrastructure

import (
	"context"
	a "interview-agents/internal/contexts/answer/application"
	"testing"
)

func TestShareSinkFiltersCitationFields(t *testing.T) {
	s := publicSink{kb: 1}
	ctx := context.Background()
	if err := s.Delta(ctx, a.DeltaEvent{Text: "正文"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Citations(ctx, a.CitationsEvent{Citations: []a.Citation{{KBID: 2}, {KBID: 1, FileName: "手册", SourceURL: "内部地址"}}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Completed(ctx, a.CompletedEvent{AnswerStatus: "grounded"}); err != nil {
		t.Fatal(err)
	}
	if len(s.result.Citations) != 1 || s.result.Citations[0].FileName != "手册" || s.result.Answer != "正文" {
		t.Fatal(s.result)
	}
}
