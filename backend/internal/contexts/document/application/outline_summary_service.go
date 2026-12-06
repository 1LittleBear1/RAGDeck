package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"interview-agents/internal/contexts/document/domain"
	"log"
	"sort"
	"strings"
	"sync"
	"time"
)

type OutlineSummaryService struct {
	Store                            domain.OutlineSummaryStore
	Model                            domain.OutlineSummarizerPort
	MinChunks, MaxChars, Concurrency int
	Timeout                          time.Duration
}

// 同一生效版本同时收到入库通知与手动重试时，串行处理并合并等待中的重建请求。
var summaryQueue = struct {
	sync.Mutex
	pending map[domain.SummaryVersion]*domain.SummaryBuildOptions
}{pending: make(map[domain.SummaryVersion]*domain.SummaryBuildOptions)}

// Start 让入库事务与导航摘要使用独立的生命周期。
func (s *OutlineSummaryService) Start(v domain.SummaryVersion, opts domain.SummaryBuildOptions) {
	if s == nil {
		return
	}
	summaryQueue.Lock()
	if pending, active := summaryQueue.pending[v]; active {
		if pending == nil {
			summaryQueue.pending[v] = &opts
		} else {
			pending.ForceRebuild = pending.ForceRebuild || opts.ForceRebuild
			pending.OnlyFailed = pending.OnlyFailed && opts.OnlyFailed
		}
		summaryQueue.Unlock()
		return
	}
	summaryQueue.pending[v] = nil
	summaryQueue.Unlock()
	go func() {
		defer func() {
			if recover() != nil {
				summaryQueue.Lock()
				delete(summaryQueue.pending, v)
				summaryQueue.Unlock()
				log.Printf("章节摘要任务异常 document_id=%d version=%d", v.DocumentID, v.Version)
			}
		}()
		for {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
			if err := s.BuildForDocumentVersion(ctx, v, opts); err != nil {
				log.Printf("章节摘要任务未完成 document_id=%d version=%d err=%v", v.DocumentID, v.Version, err)
			}
			cancel()
			summaryQueue.Lock()
			next := summaryQueue.pending[v]
			if next == nil {
				delete(summaryQueue.pending, v)
				summaryQueue.Unlock()
				return
			}
			opts = *next
			summaryQueue.pending[v] = nil
			summaryQueue.Unlock()
		}
	}()
}

func (s *OutlineSummaryService) BuildForDocumentVersion(ctx context.Context, v domain.SummaryVersion, opts domain.SummaryBuildOptions) error {
	if v.TenantID == 0 || v.KBID == 0 || v.DocumentID == 0 || v.Version == 0 {
		return errors.New("摘要任务缺少租户、知识库或版本")
	}
	snap, err := s.Store.Load(ctx, v)
	if err != nil {
		return err
	}
	if len(snap.Chunks) < s.MinChunks || len(snap.Nodes) == 0 {
		return s.Store.Skip(ctx, v)
	}
	children := map[string][]int{}
	for i, n := range snap.Nodes {
		children[n.ParentNodeKey] = append(children[n.ParentNodeKey], i)
	}
	levels := map[int][]int{}
	var order []int
	for i, n := range snap.Nodes {
		if len(levels[n.Level]) == 0 {
			order = append(order, n.Level)
		}
		levels[n.Level] = append(levels[n.Level], i)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(order)))
	for _, level := range order {
		// 同层工作互不读写，只在所有子节点完成后进入上一层。
		jobs := make(chan int, len(levels[level]))
		for _, i := range levels[level] {
			jobs <- i
		}
		close(jobs)
		var wg sync.WaitGroup
		errs := make(chan error, len(levels[level]))
		for range min(max(1, s.Concurrency), len(levels[level])) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer func() {
					if recover() != nil {
						errs <- errors.New("摘要工作协程异常")
					}
				}()
				for i := range jobs {
					n := snap.Nodes[i]
					if ctx.Err() != nil {
						return
					}
					if opts.OnlyFailed && n.SummaryStatus != "failed" || !opts.ForceRebuild && n.SummaryStatus == "ready" && n.Summary != "" {
						continue
					}
					update := s.generate(ctx, n, snap, children[n.NodeKey], opts.ForceRebuild)
					if err := s.Store.Save(ctx, v, n, update); err != nil {
						errs <- err
						continue
					}
					snap.Nodes[i].Summary, snap.Nodes[i].SummaryStatus = update.Summary, update.Status
				}
			}()
		}
		wg.Wait()
		close(errs)
		if err := ctx.Err(); err != nil {
			return err
		}
		for err := range errs {
			return err
		}
	}
	return nil
}

func (s *OutlineSummaryService) generate(ctx context.Context, n domain.SummaryNode, snap domain.SummarySnapshot, children []int, force bool) (u domain.SummaryUpdate) {
	u.Status = "failed"
	if n.ChunkStart < 0 || n.ChunkEnd < n.ChunkStart || n.ChunkEnd >= len(snap.Chunks) {
		u.Error = "章节区间无效"
		return
	}
	hash := sha256.New()
	var body []rune
	add := func(text string) {
		for _, ch := range text {
			if len(body) >= 3000 {
				return
			}
			body = append(body, ch)
		}
		if len(body) < 3000 {
			body = append(body, '\n')
		}
	}
	for idx := n.ChunkStart; idx <= n.ChunkEnd; idx++ {
		c := snap.Chunks[idx]
		if c.ChunkIndex != idx {
			u.Error = "切片快照不连续"
			return
		}
		h := c.ContentHash
		if h == "" {
			sum := sha256.Sum256([]byte(strings.Join(strings.Fields(c.Content), " ")))
			h = hex.EncodeToString(sum[:])
		}
		if _, err := fmt.Fprintln(hash, h); err != nil {
			u.Error = "无法计算章节哈希"
			return
		}
		if len(children) == 0 {
			add(c.Content)
		}
	}
	u.Hash = hex.EncodeToString(hash.Sum(nil))
	if prior := snap.Previous[u.Hash]; !force && prior != "" {
		u.Status, u.Summary = "ready", limitSummary(prior, s.MaxChars)
		return
	}
	if s.Model == nil {
		u.Status = "skipped"
		return
	}
	for _, i := range children {
		child := snap.Nodes[i]
		add(child.Title + " " + child.Summary)
	}
	nodeCtx, cancel := context.WithTimeout(ctx, s.Timeout)
	defer cancel()
	defer func() {
		if recover() != nil {
			u.Status, u.Error = "failed", "摘要模型异常"
		}
	}()
	summary, err := s.Model.Summarize(nodeCtx, n.Title, n.SectionPath, string(body))
	switch {
	case errors.Is(nodeCtx.Err(), context.DeadlineExceeded):
		u.Error = "摘要模型超时"
	case err != nil:
		u.Error = "摘要模型调用失败"
	case strings.TrimSpace(summary) == "":
		u.Error = "摘要模型返回空文本"
	default:
		u.Status, u.Summary = "ready", limitSummary(strings.TrimSpace(summary), s.MaxChars)
	}
	return
}

func limitSummary(s string, limit int) string {
	for i := range s {
		if limit == 0 {
			return s[:i]
		}
		limit--
	}
	return s
}
