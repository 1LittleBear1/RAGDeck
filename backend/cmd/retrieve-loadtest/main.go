package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type stage struct {
	vus      int
	duration time.Duration
}

func stages(raw string) ([]stage, error) {
	var out []stage
	for _, part := range strings.Split(raw, ",") {
		parts := strings.Split(strings.TrimSpace(part), ":")
		if len(parts) != 2 {
			return nil, fmt.Errorf("阶梯格式应为 并发:时长")
		}
		n, err := strconv.Atoi(parts[0])
		if err != nil || n < 1 || n > 256 {
			return nil, fmt.Errorf("并发范围为 1 至 256")
		}
		d, err := time.ParseDuration(parts[1])
		if err != nil || d <= 0 {
			return nil, fmt.Errorf("无效阶梯时长 %s", parts[1])
		}
		out = append(out, stage{n, d})
	}
	return out, nil
}

type probe struct {
	client        *http.Client
	endpoint, key string
	body          []byte
}
type sample struct {
	ms     int64
	ok     bool
	stages map[string]int64
}

func (p probe) request(ctx context.Context) sample {
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, "POST", p.endpoint, bytes.NewReader(p.body))
	if err != nil {
		return sample{}
	}
	req.Header.Set("Authorization", "Bearer "+p.key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-RAG-Timing", "1")
	res, err := p.client.Do(req)
	s := sample{}
	if err == nil {
		var data struct {
			Code int `json:"code"`
			Data struct {
				Meta struct {
					Stages map[string]int64 `json:"stage_latencies_ms"`
				} `json:"meta"`
			} `json:"data"`
		}
		body, readErr := io.ReadAll(io.LimitReader(res.Body, (8<<20)+1))
		closeErr := res.Body.Close()
		s.ok = readErr == nil && closeErr == nil && len(body) <= 8<<20 && res.StatusCode == 200 && json.Unmarshal(body, &data) == nil && data.Code == 200 && validTimings(data.Data.Meta.Stages)
		if s.ok {
			s.stages = data.Data.Meta.Stages
		}
	}
	s.ms = time.Since(start).Milliseconds()
	return s
}

func validTimings(values map[string]int64) bool {
	for _, key := range []string{"auth_ms", "embed_ms", "dense_ms", "sparse_ms", "rerank_ms", "total_ms"} {
		v, ok := values[key]
		if !ok || v < 0 {
			return false
		}
	}
	return true
}

type result struct {
	VUs          int                `json:"vus"`
	Elapsed      float64            `json:"elapsed_seconds"`
	Requests     int                `json:"requests"`
	Errors       int                `json:"errors"`
	QPS          float64            `json:"qps"`
	ErrorRate    float64            `json:"error_rate"`
	P50          int64              `json:"p50_ms"`
	P95          int64              `json:"p95_ms"`
	P99          int64              `json:"p99_ms"`
	StageMean    map[string]float64 `json:"stage_mean_ms"`
	StageSamples map[string]int     `json:"stage_samples"`
}
type stats struct {
	result
	hist map[int64]int
}

func (s *stats) add(v sample) {
	s.Requests++
	s.hist[v.ms]++
	if !v.ok {
		s.Errors++
		return
	}
	for k, n := range v.stages {
		s.StageMean[k] += float64(n)
		s.StageSamples[k]++
	}
}
func (s *stats) finish(elapsed time.Duration) result {
	s.Elapsed = elapsed.Seconds()
	if s.Requests == 0 {
		return s.result
	}
	s.QPS = float64(s.Requests) / s.Elapsed
	s.ErrorRate = float64(s.Errors) / float64(s.Requests)
	for k, n := range s.StageSamples {
		s.StageMean[k] /= float64(n)
	}
	keys := make([]int64, 0, len(s.hist))
	for k := range s.hist {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	quantile := func(p float64) int64 {
		rank := int(math.Ceil(p * float64(s.Requests)))
		for _, k := range keys {
			rank -= s.hist[k]
			if rank <= 0 {
				return k
			}
		}
		return 0
	}
	s.P50, s.P95, s.P99 = quantile(.5), quantile(.95), quantile(.99)
	return s.result
}
func runStage(ctx context.Context, p probe, phase stage, qps int) result {
	start := time.Now()
	admit, cancel := context.WithTimeout(ctx, phase.duration)
	defer cancel()
	var ticks <-chan time.Time
	if qps > 0 {
		ticker := time.NewTicker(time.Second / time.Duration(qps))
		defer ticker.Stop()
		ticks = ticker.C
	}
	events := make(chan sample, phase.vus)
	var group sync.WaitGroup
	for i := 0; i < phase.vus; i++ {
		group.Go(func() {
			for admit.Err() == nil {
				if ticks != nil {
					select {
					case <-admit.Done():
						return
					case <-ticks:
					}
				}
				if admit.Err() != nil {
					return
				}
				events <- p.request(ctx)
			}
		})
	}
	go func() { group.Wait(); close(events) }()
	s := stats{result: result{VUs: phase.vus, StageMean: map[string]float64{}, StageSamples: map[string]int{}}, hist: map[int64]int{}}
	for v := range events {
		s.add(v)
	}
	return s.finish(time.Since(start))
}
func run() error {
	base := flag.String("url", "http://127.0.0.1:8899", "业务服务地址")
	kb := flag.String("kb-ids", os.Getenv("KB_IDS"), "知识库编号，以逗号分隔")
	profile := flag.String("profile", "standard", "领域策略")
	query := flag.String("query", "查询电池保修期限", "压测问题")
	warm := flag.String("warmup", "1:5s", "预热 并发:时长，留空跳过")
	schedule := flag.String("stages", "1:30s", "稳态阶梯，例如 10:2m,25:2m")
	qps := flag.Int("qps", 0, "所有并发共享的每秒请求上限，零表示闭环")
	timeout := flag.Duration("timeout", 10*time.Second, "单请求超时")
	output := flag.String("out", "retrieve-loadtest.json", "汇总 JSON 路径")
	diag := flag.String("pprof", "", "回环诊断服务地址")
	dir := flag.String("profile-dir", "profiles", "采样目录")
	seconds := flag.Int("cpu-seconds", 30, "CPU 采样秒数")
	p95 := flag.Int64("p95-ms", 0, "可选 P95 上限")
	p99 := flag.Int64("p99-ms", 0, "可选 P99 上限")
	rate := flag.Float64("max-error-rate", .005, "允许错误率")
	flag.Parse()
	key := strings.TrimSpace(os.Getenv("RAG_API_KEY"))
	target, err := url.Parse(*base)
	if err != nil || target.Host == "" || (target.Scheme != "http" && target.Scheme != "https") || target.User != nil || target.RawQuery != "" || target.Fragment != "" {
		return errors.New("服务地址无效")
	}
	if key == "" || *timeout <= 0 || *qps < 0 || *qps > 100000 || *p95 < 0 || *p99 < 0 || math.IsNaN(*rate) || *rate < 0 || *rate > 1 {
		return errors.New("请检查 RAG_API_KEY、超时、QPS 和门限参数")
	}
	var ids []uint64
	for _, part := range strings.Split(*kb, ",") {
		id, err := strconv.ParseUint(strings.TrimSpace(part), 10, 64)
		if err != nil || id == 0 {
			return errors.New("需要有效 kb-ids")
		}
		ids = append(ids, id)
	}
	body, err := json.Marshal(map[string]any{"query": *query, "kb_ids": ids, "strategy_profile": *profile})
	if err != nil {
		return err
	}
	phases, err := stages(*schedule)
	if err != nil {
		return err
	}
	captureAt := -1
	if *diag != "" {
		if _, err := profileURL(*diag); err != nil {
			return err
		}
		if *seconds < 1 || *seconds > 300 {
			return errors.New("CPU 采样范围为 1 至 300 秒")
		}
		for i, s := range phases {
			if s.duration >= time.Duration(*seconds+2)*time.Second && (captureAt < 0 || s.vus > phases[captureAt].vus) {
				captureAt = i
			}
		}
		if captureAt < 0 {
			return errors.New("稳态阶梯过短，至少需预留 CPU 采样秒数加两秒")
		}
	}
	p := probe{&http.Client{Timeout: *timeout, CheckRedirect: noRedirect}, strings.TrimRight(target.String(), "/") + "/v1/retrieve", key, body}
	defer p.client.CloseIdleConnections()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if *warm != "" {
		w, err := stages(*warm)
		if err != nil {
			return err
		}
		for _, s := range w {
			runStage(ctx, p, s, *qps)
		}
	}
	var report []result
	var problems []error
	for i, s := range phases {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var captured chan error
		if i == captureAt {
			captured = make(chan error, 1)
			go func() { captured <- capture(ctx, *diag, *dir, *seconds) }()
		}
		r := runStage(ctx, p, s, *qps)
		report = append(report, r)
		if captured != nil {
			problems = append(problems, <-captured)
		}
		if r.Requests == 0 || r.ErrorRate > *rate || *p95 > 0 && r.P95 > *p95 || *p99 > 0 && r.P99 > *p99 {
			problems = append(problems, fmt.Errorf("%d 并发未通过门限", s.vus))
		}
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(*output), 0755); err != nil {
		return err
	}
	if err = os.WriteFile(*output, data, 0600); err != nil {
		return err
	}
	fmt.Println(string(data))
	return errors.Join(append(problems, ctx.Err())...)
}
func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
