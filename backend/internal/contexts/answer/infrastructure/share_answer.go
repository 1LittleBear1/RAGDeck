package infrastructure

import (
	"context"
	a "interview-agents/internal/contexts/answer/application"
	k "interview-agents/internal/contexts/kb/application"
	"strings"
)

type ShareAnswerAdapter struct{ Service *a.AnswerService }
type publicSink struct {
	kb     uint64
	body   strings.Builder
	result k.PublicShareAnswer
}

func (s *publicSink) Started(context.Context, a.StartedEvent) error { return nil }
func (s *publicSink) Delta(_ context.Context, e a.DeltaEvent) error {
	_, err := s.body.WriteString(e.Text)
	return err
}
func (s *publicSink) Citations(_ context.Context, e a.CitationsEvent) error {
	for _, c := range e.Citations {
		if c.KBID == s.kb {
			s.result.Citations = append(s.result.Citations, k.PublicCitation{KBID: c.KBID, DocumentID: c.DocumentID, ChunkID: c.ChunkID, ChunkIndex: c.ChunkIndex, FileName: c.FileName, Content: c.Content, PageNumber: c.PageNumber, SectionTitle: c.SectionTitle})
		}
	}
	return nil
}
func (s *publicSink) Completed(_ context.Context, e a.CompletedEvent) error {
	s.result.AnswerStatus = string(e.AnswerStatus)
	s.result.Answer = s.body.String()
	return nil
}
func (s *publicSink) Error(_ context.Context, e a.ErrorEvent) error {
	return a.NewAnswerError(e.ErrorCode, e.Message, nil)
}
func (p ShareAnswerAdapter) AnswerShared(ctx context.Context, r k.PublicAnswerRequest) (k.PublicShareAnswer, error) {
	sink := publicSink{kb: r.KBID, result: k.PublicShareAnswer{Citations: []k.PublicCitation{}}}
	err := p.Service.Answer(ctx, a.Request{Query: r.Query, KBIDs: []uint64{r.KBID}, StrategyProfile: r.StrategyProfile, RetrievalMode: r.RetrievalMode}, &sink)
	return sink.result, err
}
