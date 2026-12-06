package application

import (
	"context"
	"errors"
	d "interview-agents/internal/contexts/answer/domain"
	"testing"
)

type recordingSessionStore struct {
	ownerErr, writeErr error
	messages           []d.ChatMessage
}

func (s *recordingSessionStore) CheckOwner(context.Context, string) error { return s.ownerErr }
func (s *recordingSessionStore) Append(ctx context.Context, id string, m d.ChatMessage) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.messages = append(s.messages, m)
	return s.writeErr
}
func TestAnswerSessionTerminalSnapshot(t *testing.T) {
	for _, status := range []string{"grounded", "stopped", "insufficient_evidence", "failed", "forbidden"} {
		t.Run(status, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			store := &recordingSessionStore{}
			ret := &fakeRetriever{evidence: Evidence{Citations: []Citation{{FileName: "手册", Content: "中文原文"}}}}
			reader := &fakeStreamReader{steps: []streamStep{{text: "部"}, {text: "分"}}}
			svc := NewAnswerService(&fakeAuthorizer{}, ret, &fakeGenerator{reader: reader}, &sequenceIDGenerator{ids: []string{"req", "msg"}}).WithSessionStore(store, 2)
			var sink Sink = &recordingSink{}
			switch status {
			case "grounded":
				store.writeErr = errors.New("写入失败")
			case "stopped":
				sink = &cancelSink{cancel: cancel}
			case "insufficient_evidence":
				ret.evidence.Insufficient = true
			case "failed":
				ret.err = errors.New("失败")
			case "forbidden":
				store.ownerErr = ErrSessionNotFound
			}
			err := svc.Answer(ctx, Request{KBIDs: []uint64{1}, ConversationID: "sess", Query: "问题"}, sink)
			if status == "forbidden" {
				if ErrorCodeOf(err) != ErrorCodeForbidden || ret.calls != 0 || len(store.messages) != 0 || len(sink.(*recordingSink).events) != 0 {
					t.Fatal(err)
				}
				return
			}
			if (status == "grounded" || status == "insufficient_evidence") && err != nil {
				t.Fatal(err)
			}
			if len(store.messages) != 2 || store.messages[0].Content != "问题" {
				t.Fatal(store.messages)
			}
			m := store.messages[1]
			if m.Status != status || m.RequestID != "req" || m.Role != "assistant" {
				t.Fatal(m)
			}
			if status == "stopped" || status == "grounded" {
				if m.Content != "部分" || m.Citations[0].Content != "中文" || m.Citations[0].FileName != "手册" {
					t.Fatal(m)
				}
			}
		})
	}
}
