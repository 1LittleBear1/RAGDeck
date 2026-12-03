package application

import (
	"context"
	"errors"
	d "interview-agents/internal/contexts/modelgateway/domain"
	"io"
	"sync"
	"time"
)

type committedStream struct {
	mu                           sync.Mutex
	raw                          ChatStream
	call                         *call
	ctx                          context.Context
	cancel                       context.CancelCauseFunc
	idle                         *time.Timer
	stopWatch                    func() bool
	first                        string
	promptBytes, completionBytes int
	terminal, closeErr           error
}

func timeout(code string) *d.Failure {
	return &d.Failure{Class: d.ErrorClassUpstreamTransient, Code: code, Cause: context.DeadlineExceeded}
}
func (g *ModelGateway) ChatStream(ctx context.Context, r ChatRequest) (ChatStream, error) {
	var stream *committedStream
	_, err := g.dispatch(ctx, r.Scope, d.CapabilityChat, func(c *call, e d.Endpoint) error {
		attempt, cancel := context.WithCancelCause(c.ctx)
		timer := time.AfterFunc(c.policy.TTFTTimeout, func() { cancel(timeout("timeout_ttft")) })
		raw, err := g.transport.ChatStream(attempt, e, r)
		var first string
		if err == nil {
			for first == "" && err == nil {
				first, err = raw.Next()
			}
		}
		stopped := timer.Stop()
		if !stopped {
			err = timeout("timeout_ttft")
		}
		if cause := context.Cause(attempt); cause != nil {
			err = cause
		}
		if err != nil {
			cancel(err)
			if raw != nil {
				err = errors.Join(err, raw.Close())
			}
			return err
		}
		c.rec.TTFTMs = int(time.Since(c.start).Milliseconds())
		stream = &committedStream{raw: raw, call: c, ctx: attempt, cancel: cancel, first: first}
		for _, message := range r.Messages {
			stream.promptBytes += len(message.Content)
		}
		stream.completionBytes = len(first)
		stream.mu.Lock()
		stream.idle = time.AfterFunc(c.policy.IdleChunkTimeout, func() { cancel(timeout("timeout_idle")) })
		stream.stopWatch = context.AfterFunc(attempt, func() { stream.mu.Lock(); defer stream.mu.Unlock(); stream.end(context.Cause(attempt)) })
		stream.mu.Unlock()
		return nil
	})
	if err != nil {
		return nil, err
	}
	return stream, nil
}

// 持锁收尾保证取消、读取与主动关闭竞争时只结算一次。
func (s *committedStream) end(err error) {
	if s.terminal != nil {
		return
	}
	s.idle.Stop()
	s.stopWatch()
	cause := context.Cause(s.ctx)
	s.cancel(err)
	s.closeErr = s.raw.Close()
	if cause != nil {
		err = cause
	} else if s.closeErr != nil && errors.Is(err, io.EOF) {
		err = s.closeErr
	}
	u := s.raw.Usage()
	if errors.Is(err, io.EOF) {
		s.terminal = io.EOF
		s.call.success(u)
		return
	}
	// 未收到用量尾帧时，按已发送和已接收的文本字节估计中断成本。
	if u == (d.Tokens{}) {
		u.PromptTokens = (s.promptBytes + 3) / 4
		u.CompletionTokens = (s.completionBytes + 3) / 4
		u.TotalTokens = u.PromptTokens + u.CompletionTokens
	}
	f := s.call.failure(err)
	if f.Class == d.ErrorClassCanceled {
		s.terminal = f
		s.call.g.breaker.Finish(s.call.permit, false, false)
		s.call.finish("canceled", f.Code, u)
		return
	}
	s.terminal = errors.Join(ErrStreamInterrupted, f)
	s.call.g.breaker.Finish(s.call.permit, false, true)
	s.call.finish("stream_interrupted", f.Code, u)
}
func (s *committedStream) Next() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.terminal != nil {
		return "", s.terminal
	}
	if cause := context.Cause(s.ctx); cause != nil {
		s.end(cause)
		return "", s.terminal
	}
	if s.first != "" {
		first := s.first
		s.first = ""
		return first, nil
	}
	v, err := s.raw.Next()
	if err != nil {
		s.end(err)
		return "", s.terminal
	}
	s.completionBytes += len(v)
	s.idle.Reset(s.call.policy.IdleChunkTimeout)
	return v, nil
}
func (s *committedStream) Usage() d.Tokens { s.mu.Lock(); defer s.mu.Unlock(); return s.raw.Usage() }
func (s *committedStream) Close() error {
	s.cancel(context.Canceled)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.end(context.Canceled)
	return s.closeErr
}
