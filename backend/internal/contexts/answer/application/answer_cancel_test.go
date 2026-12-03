package application

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"testing"
	"time"
)

type cancelSink struct {
	recordingSink
	cancel context.CancelFunc
	fail   bool
}

func (s *cancelSink) Delta(ctx context.Context, e DeltaEvent) error {
	if err := s.recordingSink.Delta(ctx, e); err != nil {
		return err
	}
	if len(s.events) == 3 {
		if s.fail {
			return errors.New("客户端写入失败")
		}
		s.cancel()
	}
	return nil
}

type observedGenerator struct {
	reader StreamReader
	ctx    context.Context
}

func (g *observedGenerator) Stream(ctx context.Context, _ GenerationRequest) (StreamReader, error) {
	g.ctx = ctx
	return g.reader, nil
}
func TestAnswerCancelAfterTwoDeltas(t *testing.T) {
	for _, fail := range []bool{false, true} {
		baseline := runtime.NumGoroutine()
		ctx, cancel := context.WithCancel(context.Background())
		reader := &fakeStreamReader{steps: []streamStep{{text: "一"}, {text: "二"}, {text: "多余"}}}
		g := &observedGenerator{reader: reader}
		s := NewAnswerService(&fakeAuthorizer{}, &fakeRetriever{}, g, &sequenceIDGenerator{ids: []string{"r", "m"}})
		sink := &cancelSink{cancel: cancel, fail: fail}
		err := s.Answer(ctx, Request{Query: "问题", KBIDs: []uint64{1}}, sink)
		if g.ctx == nil || g.ctx.Err() != context.Canceled {
			t.Fatal("上游未取消")
		}
		cancel()
		if err == nil || !fail && !errors.Is(err, context.Canceled) || reader.closeCalls != 1 || reader.index != 2 {
			t.Fatal(err, reader)
		}
		assertEventKinds(t, sink.events, "started", "delta", "delta")
		if n := runtime.NumGoroutine(); n > baseline {
			t.Fatalf("协程 %d -> %d", baseline, n)
		}
	}
}

type blockedReader struct {
	entered, closed chan struct{}
	once            sync.Once
}

func (r *blockedReader) Next() (string, error) {
	close(r.entered)
	<-r.closed
	return "", errors.New("已关闭")
}
func (r *blockedReader) Close() error { r.once.Do(func() { close(r.closed) }); return nil }
func TestAnswerCancelInterruptsBlockedNext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := &blockedReader{entered: make(chan struct{}), closed: make(chan struct{})}
	g := &observedGenerator{reader: r}
	s := NewAnswerService(&fakeAuthorizer{}, &fakeRetriever{}, g, &sequenceIDGenerator{ids: []string{"r", "m"}})
	done := make(chan error, 1)
	sink := &recordingSink{}
	go func() { done <- s.Answer(ctx, Request{Query: "问题", KBIDs: []uint64{1}}, sink) }()
	select {
	case <-r.entered:
	case <-time.After(time.Second):
		t.Fatal("未进入生成流")
	}
	cancel()
	select {
	case e := <-done:
		if !errors.Is(e, context.Canceled) {
			t.Fatal(e)
		}
	case <-time.After(150 * time.Millisecond):
		t.Fatal("读取未退出")
	}
	assertEventKinds(t, sink.events, "started")
}
