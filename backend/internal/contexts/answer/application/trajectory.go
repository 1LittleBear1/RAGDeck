package application

import (
	"context"
	"encoding/json"
	"errors"
	d "interview-agents/internal/contexts/answer/domain"
	r "interview-agents/internal/contexts/retrieval/domain"
	"log"
	"time"
)

type TrajectoryListQuery struct {
	TenantID                                      uint64
	Page, PageSize                                int
	StrategyProfile, FinishReason, ConversationID string
}
type TrajectoryRepository interface {
	Save(context.Context, d.AnswerTrajectory) error
	List(context.Context, TrajectoryListQuery) ([]d.AnswerTrajectory, int64, error)
	GetByRequestID(context.Context, uint64, string) (*d.AnswerTrajectory, error)
}

var ErrTrajectoryNotFound = errors.New("轨迹不存在")

type StreamOptions struct {
	Repository     TrajectoryRepository
	Enabled        bool
	PersistTimeout time.Duration
	MaxBytes       int
}
type UsageReader interface{ Usage() d.TokenUsage }
type MetaEvent struct{ RequestID, MessageID, StrategyProfile, RetrievalMode string }
type StepEvent struct {
	RequestID, MessageID string
	d.TrajectoryStep
}
type ToolStartEvent = StepEvent
type ToolResultEvent = StepEvent
type StepSink interface {
	Meta(context.Context, MetaEvent) error
	Step(context.Context, StepEvent) error
	ToolStart(context.Context, ToolStartEvent) error
	ToolResult(context.Context, ToolResultEvent) error
}

var stageSummaries = map[string]string{"route": "已选择检索模式", "initial": "已完成首轮检索", "plan": "已评估补充检索方案", "tool_start": "开始补充检索", "execute": "已完成补充检索", "merge": "已合并检索结果", "stop": "检索结束"}

// PublicStep 仅从受控字典构造摘要。
func PublicStep(s d.TrajectoryStep) d.TrajectoryStep {
	summary, ok := stageSummaries[s.Phase]
	if !ok {
		return d.TrajectoryStep{Phase: "unknown", Summary: "检索处理中"}
	}
	s.Summary = summary
	switch s.Action {
	case "search", r.AgenticActionRewriteSearch, r.AgenticActionSubQuerySearch, r.AgenticActionExpandWindow, r.AgenticActionTreeNavigate, r.AgenticActionStop:
	default:
		s.Action = ""
	}
	return s
}

type answerRun struct {
	trajectory        d.AnswerTrajectory
	steps             []d.TrajectoryStep
	citations         []Citation
	start, generation time.Time
	usage             UsageReader
}

func (run *answerRun) observe(ctx context.Context, sink StepSink, v r.AgenticStepTrace) error {
	t := &run.trajectory
	step := PublicStep(d.TrajectoryStep{Phase: v.Phase, Action: v.Action, Added: v.AddedCandidates, LatencyMs: v.LatencyMs})
	run.steps = append(run.steps, step)
	if sink == nil {
		return nil
	}
	e := StepEvent{RequestID: t.RequestID, MessageID: t.MessageID, TrajectoryStep: step}
	switch step.Phase {
	case "route":
		if err := sink.Step(ctx, e); err != nil {
			return err
		}
		e.Action = "search"
		return sink.ToolStart(ctx, e)
	case "initial":
		e.Action = "search"
		return sink.ToolResult(ctx, e)
	case "tool_start":
		return sink.ToolStart(ctx, e)
	case "execute":
		return sink.ToolResult(ctx, e)
	default:
		return sink.Step(ctx, e)
	}
}
func (run *answerRun) update() {
	t := &run.trajectory
	t.TotalMs = time.Since(run.start).Milliseconds()
	if !run.generation.IsZero() {
		t.GenerationMs = time.Since(run.generation).Milliseconds()
	}
	if run.usage != nil {
		t.Usage = run.usage.Usage()
		t.CacheHitRatio = t.Usage.CacheHitRatio()
	}
}
func (run *answerRun) complete(status AnswerStatus) CompletedEvent {
	run.update()
	t := &run.trajectory
	t.AnswerStatus = string(status)
	t.FinishReason = "completed"
	if status == AnswerStatusInsufficientEvidence {
		t.FinishReason = string(status)
	}
	e := CompletedEvent{RequestID: t.RequestID, MessageID: t.MessageID, AnswerStatus: status, FinishReason: t.FinishReason, StopReason: t.StopReason, RetrievalMs: t.RetrievalMs, GenerationMs: t.GenerationMs, TotalMs: t.TotalMs, StaticPrefixEstTokens: t.StaticPrefixEstTokens}
	if run.usage != nil {
		e.Usage = &t.Usage
	}
	return e
}
func (run *answerRun) persist(ctx context.Context, opt StreamOptions, result error) {
	if !opt.Enabled || opt.Repository == nil || run.trajectory.TenantID == 0 {
		return
	}
	t := &run.trajectory
	if result != nil {
		run.update()
		t.ErrorCode = string(ErrorCodeOf(result))
		t.AnswerStatus = "error"
		switch {
		case errors.Is(ctx.Err(), context.Canceled):
			t.FinishReason = "client_canceled"
			t.AnswerStatus = "client_canceled"
		case errors.Is(ctx.Err(), context.DeadlineExceeded) || ErrorCodeOf(result) == ErrorCodeTimeout:
			t.FinishReason = "timeout"
			t.ErrorCode = "timeout"
		default:
			t.FinishReason = "error"
		}
	}
	persistCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), opt.PersistTimeout)
	defer cancel()
	if err := run.save(persistCtx, opt); err != nil {
		log.Printf("问答轨迹落盘失败 request_id=%s err=%T", t.RequestID, err)
	}
}
func (run *answerRun) save(ctx context.Context, opt StreamOptions) error {
	refs := make([]d.TrajectoryCitation, len(run.citations))
	for i, c := range run.citations {
		refs[i] = d.TrajectoryCitation{KBID: c.KBID, DocumentID: c.DocumentID, ChunkID: c.ChunkID, ChunkIndex: c.ChunkIndex}
	}
	t := run.trajectory
	var err error
	t.Steps, err = json.Marshal(run.steps)
	if err != nil {
		return err
	}
	t.Citations, err = json.Marshal(refs)
	if err != nil {
		return err
	}
	steps, citations, err := d.CompactTrajectory(t, opt.MaxBytes)
	if err != nil {
		return err
	}
	t.Steps = json.RawMessage(steps)
	t.Citations = json.RawMessage(citations)
	return opt.Repository.Save(ctx, t)
}
