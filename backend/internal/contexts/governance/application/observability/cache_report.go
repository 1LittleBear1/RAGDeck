package observability

import (
	"fmt"
	"strings"
	"time"

	"interview-agents/internal/config"
	govapplication "interview-agents/internal/contexts/governance/application"
	queries "interview-agents/internal/contexts/governance/infrastructure/observations"
	"interview-agents/internal/model"
)

const CacheLatencyGuardThresholdMs int64 = 200

type CacheReportService struct {
	Logs  func(time.Time, time.Time, *uint64) ([]*model.KBRetrieveLog, error)
	Costs func(time.Time, time.Time, *uint64) ([]*model.KBCostTrace, error)
}

func DefaultCacheReportService() CacheReportService {
	return CacheReportService{queries.RetrieveWindow, queries.CostWindow}
}

type SemanticCacheGateResponse struct {
	GeneratedAt                 time.Time `json:"generated_at"`
	Passed                      bool      `json:"passed"`
	Enabled                     bool      `json:"enabled"`
	HitRate                     float64   `json:"hit_rate"`
	LookupP95Ms                 int64     `json:"lookup_p95_ms"`
	WarmLookupP95Ms             int64     `json:"warm_lookup_p95_ms"`
	FalseHitCount               int       `json:"false_hit_count"`
	SavedRetrievalCost          float64   `json:"saved_retrieval_cost"`
	SavedRerankCost             float64   `json:"saved_rerank_cost"`
	IsolationGuardPassed        bool      `json:"isolation_guard_passed"`
	LatencyGuardPassed          bool      `json:"latency_guard_passed"`
	LatencyGuardBasis           string    `json:"latency_guard_basis"`
	LatencyGuardNote            string    `json:"latency_guard_note"`
	ObservabilityGuardPassed    bool      `json:"observability_guard_passed"`
	RollbackReady               bool      `json:"rollback_ready"`
	HitCount                    int       `json:"hit_count"`
	LookupCount                 int       `json:"lookup_count"`
	EmbeddingCacheObservedCount int       `json:"embedding_cache_observed_count"`
	EmbeddingCacheHitCount      int       `json:"embedding_cache_hit_count"`
	EmbeddingCacheHitRate       float64   `json:"embedding_cache_hit_rate"`
	Risks                       []string  `json:"risks"`
}

type SemanticCacheAcceptanceResponse struct {
	GeneratedAt     time.Time                 `json:"generated_at"`
	Phase           string                    `json:"phase"`
	Gate            SemanticCacheGateResponse `json:"gate"`
	CanaryPlan      []string                  `json:"canary_plan"`
	RollbackPlan    []string                  `json:"rollback_plan"`
	Accepted        bool                      `json:"accepted"`
	AcceptanceNotes []string                  `json:"acceptance_notes"`
}

type SemanticCacheImplementationStep struct {
	Layer        string   `json:"layer"`
	Goal         string   `json:"goal"`
	Delivered    []string `json:"delivered"`
	WhyThisOrder string   `json:"why_this_order"`
	StarterHint  string   `json:"starter_hint"`
}

type SemanticCacheArtifactSummary struct {
	ImplementationGuide string   `json:"implementation_guide"`
	AcceptanceReport    string   `json:"acceptance_report"`
	MeetingBrief        string   `json:"meeting_brief"`
	AdminEndpoints      []string `json:"admin_endpoints"`
}

type SemanticCacheTestSummary struct {
	FocusedCoverage  []string `json:"focused_coverage"`
	AcceptanceChecks []string `json:"acceptance_checks"`
	RecommendedSmoke []string `json:"recommended_smoke"`
}

type SemanticCacheBenefitSummary struct {
	LookupCount           int     `json:"lookup_count"`
	HitCount              int     `json:"hit_count"`
	HitRate               float64 `json:"hit_rate"`
	LookupP95Ms           int64   `json:"lookup_p95_ms"`
	WarmLookupP95Ms       int64   `json:"warm_lookup_p95_ms"`
	FalseHitCount         int     `json:"false_hit_count"`
	SavedRetrievalCost    float64 `json:"saved_retrieval_cost"`
	SavedRerankCost       float64 `json:"saved_rerank_cost"`
	TotalSavedCost        float64 `json:"total_saved_cost"`
	EmbeddingCacheHitRate float64 `json:"embedding_cache_hit_rate"`
	ObservabilityHealthy  bool    `json:"observability_healthy"`
}

// semanticCacheReportResponse 语义缓存 L6 综合报告响应。
type SemanticCacheReportResponse struct {
	GeneratedAt           time.Time                         `json:"generated_at"`
	Phase                 string                            `json:"phase"`
	Accepted              bool                              `json:"accepted"`
	Artifacts             SemanticCacheArtifactSummary      `json:"artifacts"`
	ImplementationSummary []SemanticCacheImplementationStep `json:"implementation_summary"`
	TestSummary           SemanticCacheTestSummary          `json:"test_summary"`
	Gate                  SemanticCacheGateResponse         `json:"gate"`
	ReleaseSummary        ReleaseSummaryResponse            `json:"release_summary"`
	CanaryPlan            []string                          `json:"canary_plan"`
	RollbackPlan          []string                          `json:"rollback_plan"`
	BenefitSummary        SemanticCacheBenefitSummary       `json:"benefit_summary"`
	Risks                 []string                          `json:"risks"`
	NextActions           []string                          `json:"next_actions"`
}

func (s CacheReportService) Gate(now time.Time) SemanticCacheGateResponse {
	since := now.Add(-24 * time.Hour)
	retrieveLogs, err := s.Logs(since, now, nil)
	return s.Evaluate(now, retrieveLogs, err)
}
func (s CacheReportService) Evaluate(now time.Time, retrieveLogs []*model.KBRetrieveLog, err error) SemanticCacheGateResponse {
	if err != nil {
		return SemanticCacheGateResponse{GeneratedAt: now, Enabled: config.Global.RAG.FeatureFlags.EnableSemanticCache, Risks: []string{"读取检索日志失败"}}
	}
	costTraces, err := s.Costs(now.Add(-24*time.Hour), now, nil)
	if err != nil {
		return SemanticCacheGateResponse{GeneratedAt: now, Enabled: config.Global.RAG.FeatureFlags.EnableSemanticCache, Risks: []string{"读取成本记录失败"}}
	}
	lookupCount := 0
	hitCount := 0
	falseHitCount := 0
	lookupLatencies := make([]int64, 0, len(retrieveLogs))
	warmLookupLatencies := make([]int64, 0, len(retrieveLogs))
	embeddingCacheObservedCount := 0
	embeddingCacheHitCount := 0
	observabilityGuardPassed := true
	isolationGuardPassed := true
	latencyGuardPassed := true
	latencyGuardBasis := "end_to_end_lookup_p95"
	latencyGuardNote := ""
	savedRetrievalCost := 0.0
	savedRerankCost := 0.0
	risks := make([]string, 0, 8)

	// 用窗口内未依赖缓存命中的成功请求验证回退检索路径。
	rollbackReady := false
	for _, item := range retrieveLogs {
		if item != nil && !item.SemanticCacheHit && item.ResultStatus == model.RetrieveResultStatusSuccess {
			rollbackReady = true
		}
		if item == nil || !item.SemanticCacheEnabled {
			continue
		}
		lookupCount++
		if item.SemanticCacheHit {
			hitCount++
			if !strings.EqualFold(item.Routes, "semantic_cache") {
				isolationGuardPassed = false
				falseHitCount++
			}
			if item.FinalCount == 0 && strings.EqualFold(string(item.ResultStatus), string(model.RetrieveResultStatusSuccess)) {
				falseHitCount++
			}
		}
		if item.SemanticCacheLookupMs > 0 || item.SemanticCacheReason == "hit_exact" || item.SemanticCacheReason == "miss" {
			lookupLatencies = append(lookupLatencies, item.SemanticCacheLookupMs)
		}
		if item.EmbeddingCacheEnabled {
			embeddingCacheObservedCount++
			if item.EmbeddingCacheHit {
				embeddingCacheHitCount++
				if item.SemanticCacheLookupMs > 0 {
					warmLookupLatencies = append(warmLookupLatencies, item.SemanticCacheLookupMs)
				}
			}
		}
		if strings.TrimSpace(item.SemanticCacheReason) == "" {
			observabilityGuardPassed = false
		}
		if item.SemanticCacheHit && strings.TrimSpace(item.SemanticCacheEntryID) == "" {
			observabilityGuardPassed = false
		}
	}

	for _, trace := range costTraces {
		if trace == nil {
			continue
		}
		savedRetrievalCost += trace.CacheSavedRetrievalCost
		savedRerankCost += trace.CacheSavedRerankCost
	}

	hitRate := 0.0
	if lookupCount > 0 {
		hitRate = float64(hitCount) / float64(lookupCount)
	}
	embeddingCacheHitRate := 0.0
	if embeddingCacheObservedCount > 0 {
		embeddingCacheHitRate = float64(embeddingCacheHitCount) / float64(embeddingCacheObservedCount)
	}
	lookupP95Ms := PercentileInt64(lookupLatencies, 0.95)
	warmLookupP95Ms := PercentileInt64(warmLookupLatencies, 0.95)
	if warmLookupP95Ms > 0 {
		latencyGuardBasis = "warm_lookup_with_embedding_cache_p95"
		latencyGuardNote = fmt.Sprintf(
			"latency guard is evaluated by warm semantic-cache requests with embedding cache: cold P95 %dms, warm P95 %dms",
			lookupP95Ms,
			warmLookupP95Ms,
		)
		if warmLookupP95Ms > CacheLatencyGuardThresholdMs {
			latencyGuardPassed = false
			risks = append(risks, fmt.Sprintf("warm semantic cache lookup P95 %dms exceeds %dms", warmLookupP95Ms, CacheLatencyGuardThresholdMs))
		}
	} else if lookupP95Ms > CacheLatencyGuardThresholdMs {
		latencyGuardPassed = false
		latencyGuardNote = "no warm semantic-cache requests with embedding cache were observed, temporarily falling back to cold lookup P95"
		risks = append(risks, fmt.Sprintf("semantic cache lookup P95 %dms exceeds %dms", lookupP95Ms, CacheLatencyGuardThresholdMs))
	}
	if falseHitCount > 0 {
		isolationGuardPassed = false
		risks = append(risks, fmt.Sprintf("semantic cache false hit count %d exceeds 0", falseHitCount))
	}
	if !observabilityGuardPassed {
		risks = append(risks, "semantic cache observability fields are incomplete in retrieve logs")
	}
	if config.Global.RAG.FeatureFlags.EnableSemanticCache && lookupCount == 0 {
		risks = append(risks, "semantic cache is enabled but no lookup traffic was observed in the window")
	}

	if !rollbackReady {
		risks = append(risks, "窗口内缺少未命中缓存时成功检索的记录")
	}
	passed := isolationGuardPassed && latencyGuardPassed && observabilityGuardPassed && rollbackReady

	return SemanticCacheGateResponse{
		GeneratedAt:                 now,
		Passed:                      passed,
		Enabled:                     config.Global.RAG.FeatureFlags.EnableSemanticCache,
		HitRate:                     hitRate,
		LookupP95Ms:                 lookupP95Ms,
		WarmLookupP95Ms:             warmLookupP95Ms,
		FalseHitCount:               falseHitCount,
		SavedRetrievalCost:          savedRetrievalCost,
		SavedRerankCost:             savedRerankCost,
		IsolationGuardPassed:        isolationGuardPassed,
		LatencyGuardPassed:          latencyGuardPassed,
		LatencyGuardBasis:           latencyGuardBasis,
		LatencyGuardNote:            latencyGuardNote,
		ObservabilityGuardPassed:    observabilityGuardPassed,
		RollbackReady:               rollbackReady,
		HitCount:                    hitCount,
		LookupCount:                 lookupCount,
		EmbeddingCacheObservedCount: embeddingCacheObservedCount,
		EmbeddingCacheHitCount:      embeddingCacheHitCount,
		EmbeddingCacheHitRate:       embeddingCacheHitRate,
		Risks:                       risks,
	}
}

func SemanticCacheCanaryPlan() []string {
	releaseSvc := govapplication.NewReleaseGovernanceService(nil)
	stage := releaseSvc.NormalizeStage(config.Global.RAG.Release.Stage)
	plan := []string{
		"内部环境先开启 enable_semantic_cache，验证命中短路、未命中回填和知识库变更失效",
		"观察 semantic_cache_hit_rate、semantic_cache_lookup_p95_ms、saved_retrieval_cost、saved_rerank_cost",
	}
	switch stage {
	case govapplication.ReleaseStageInternal:
		plan = append(plan, "当前处于 internal 阶段，只允许内部角色观察命中收益和误命中样本")
	case govapplication.ReleaseStageSmall:
		plan = append(plan, fmt.Sprintf("当前处于 small_flow 阶段，按 %d%% 小流量继续放量", config.Global.RAG.Release.CanaryPercent))
	case govapplication.ReleaseStageBatch:
		plan = append(plan, fmt.Sprintf("当前处于 batch 阶段，按 %d%% 稳定桶继续扩大流量", config.Global.RAG.Release.BatchPercent))
	case govapplication.ReleaseStageFull:
		plan = append(plan, "当前已进入 full 阶段，保持回滚入口和告警规则开启直到复盘完成")
	default:
		plan = append(plan, "当前未启用 release 灰度时，仅建议在内部或 allowlist 用户中开启语义缓存")
	}
	return plan
}

func SemanticCacheRollbackPlan() []string {
	return []string{
		"关闭 enable_semantic_cache，停止在检索入口读取语义缓存",
		"保持 Redis 数据不删，只停止读取和回填，避免回滚时引入额外风险",
		"保留 retrieve log / cost trace / debug trace，继续观察回滚后请求是否恢复原始行为",
		"如仍有异常，继续停用相关灰度流量并通过 /api/admin/kb/release/rollback 切回 phase1",
	}
}
func (s CacheReportService) Report(now time.Time) SemanticCacheReportResponse {
	since := now.Add(-24 * time.Hour)
	retrieveLogs, err := s.Logs(since, now, nil)
	gate := s.Evaluate(now, retrieveLogs, err)
	releaseSummary := BuildReleaseSummary(24*60, since, retrieveLogs)
	accepted := gate.Passed && !releaseSummary.RollbackRecommended

	risks := UniqueSemanticCacheStrings(append(append([]string{}, gate.Risks...), releaseSummary.Risks...))
	nextActions := BuildSemanticCacheNextActions(accepted, gate, releaseSummary)

	return SemanticCacheReportResponse{
		GeneratedAt: now,
		Phase:       "L6",
		Accepted:    accepted,
		Artifacts: SemanticCacheArtifactSummary{
			ImplementationGuide: "backend/docs/rag/semantic-cache-implementation-tutorial.md",
			AcceptanceReport:    "backend/docs/rag/semantic-cache-l6-acceptance-report.md",
			MeetingBrief:        "backend/docs/rag/semantic-cache-l0-to-l6-meeting-brief.md",
			AdminEndpoints: []string{
				"/api/admin/kb/semantic-cache/gate",
				"/api/admin/kb/semantic-cache/acceptance",
				"/api/admin/kb/semantic-cache/report",
			},
		},
		ImplementationSummary: SemanticCacheImplementationFlow(),
		TestSummary:           SemanticCacheReportTestSummary(accepted),
		Gate:                  gate,
		ReleaseSummary:        releaseSummary,
		CanaryPlan:            SemanticCacheCanaryPlan(),
		RollbackPlan:          SemanticCacheRollbackPlan(),
		BenefitSummary: SemanticCacheBenefitSummary{
			LookupCount:           gate.LookupCount,
			HitCount:              gate.HitCount,
			HitRate:               gate.HitRate,
			LookupP95Ms:           gate.LookupP95Ms,
			WarmLookupP95Ms:       gate.WarmLookupP95Ms,
			FalseHitCount:         gate.FalseHitCount,
			SavedRetrievalCost:    gate.SavedRetrievalCost,
			SavedRerankCost:       gate.SavedRerankCost,
			TotalSavedCost:        gate.SavedRetrievalCost + gate.SavedRerankCost,
			EmbeddingCacheHitRate: gate.EmbeddingCacheHitRate,
			ObservabilityHealthy:  gate.ObservabilityGuardPassed,
		},
		Risks:       risks,
		NextActions: nextActions,
	}
}

func SemanticCacheImplementationFlow() []SemanticCacheImplementationStep {
	return []SemanticCacheImplementationStep{
		{Layer: "L0", Goal: "授权与开关", Delivered: []string{"先校验身份及目标知识库"}, WhyThisOrder: "授权与开关", StarterHint: "先校验身份及目标知识库"},
		{Layer: "L1", Goal: "精确键", Delivered: []string{"按规范化文本、权限、版本、策略、过滤和 TopK 建键"}, WhyThisOrder: "精确键", StarterHint: "按规范化文本、权限、版本、策略、过滤和 TopK 建键"},
		{Layer: "L2", Goal: "读取", Delivered: []string{"直接读取精确条目，失败时回源"}, WhyThisOrder: "读取", StarterHint: "直接读取精确条目，失败时回源"},
		{Layer: "L3", Goal: "回填", Delivered: []string{"拒答或空结果不写入，后台写入有超时和并发上限"}, WhyThisOrder: "回填", StarterHint: "拒答或空结果不写入，后台写入有超时和并发上限"},
		{Layer: "L4", Goal: "失效", Delivered: []string{"知识库或索引版本递增后旧键不可达"}, WhyThisOrder: "失效", StarterHint: "知识库或索引版本递增后旧键不可达"},
		{Layer: "L5", Goal: "门禁", Delivered: []string{"沿用窗口内的命中、回退、延迟和成本观测"}, WhyThisOrder: "门禁", StarterHint: "沿用窗口内的命中、回退、延迟和成本观测"},
		{Layer: "L6", Goal: "报表", Delivered: []string{"原有运维 URL 和响应字段保持兼容"}, WhyThisOrder: "报表", StarterHint: "原有运维 URL 和响应字段保持兼容"},
	}
}

func SemanticCacheReportTestSummary(accepted bool) SemanticCacheTestSummary {
	checks := []string{
		"验证开关关闭时检索主链路保持原行为",
		"验证命中只发生在正确 scope 与 exact top_k 下",
		"验证未命中只回填安全、成功、非空结果",
		"验证知识库变更后旧缓存可按 kb 失效",
		"验证 retrieve log、cost trace、debug trace 都能解释缓存行为",
	}
	if accepted {
		checks = append(checks, "当前 Gate 通过，可按灰度计划继续推进验收")
	} else {
		checks = append(checks, "当前 Gate 未完全通过，先修风险项，再继续放量")
	}

	return SemanticCacheTestSummary{
		FocusedCoverage: []string{
			"L2：bypass reason、exact top_k、scope 过滤后的短路返回",
			"L3：unsafe result 不回填、成功结果回填、按 knowledge base 失效",
			"L4：成本节省记账、结构化 debug trace 展示缓存命中信息",
			"L5：gate 与 acceptance 接口返回上线判定、灰度计划、回滚计划",
			"L6：report 接口汇总实现、测试、收益、风险和下一步动作",
		},
		AcceptanceChecks: checks,
		RecommendedSmoke: []string{
			"先跑 kb 包内 semantic-cache 相关单测",
			"再跑 go test ./... -run TestDoesNotExist 做全量编译检查",
			"最后在本地用 admin 接口查看 gate、acceptance、report 三个响应是否自洽",
		},
	}
}

func BuildSemanticCacheNextActions(accepted bool, gate SemanticCacheGateResponse, releaseSummary ReleaseSummaryResponse) []string {
	if !accepted {
		actions := make([]string, 0, 4)
		if !gate.IsolationGuardPassed {
			actions = append(actions, "优先排查误命中样本，确认 scope、top_k、payload 过滤是否仍有遗漏")
		}
		if !gate.ObservabilityGuardPassed {
			actions = append(actions, "补齐 retrieve log / cost trace / debug trace 缺失字段，再重新观察 24 小时窗口")
		}
		if !gate.LatencyGuardPassed {
			actions = append(actions, "检查 Redis 版本读取、精确键 GET 和连接池等待时间")
		}
		if releaseSummary.RollbackRecommended {
			actions = append(actions, "按回滚计划先降级或关闭 enable_semantic_cache，确保主链路稳定")
		}
		if len(actions) == 0 {
			actions = append(actions, "继续补采样和验证，再决定是否进入下一阶段灰度")
		}
		return actions
	}

	return []string{
		"按当前灰度阶段继续观察命中率、lookup P95 和节省成本曲线",
		"沉淀高频 query 样本，为下一阶段 Answer Cache 或多级缓存提供输入",
		"保留回滚入口和观测面板，直到本轮复盘完成",
	}
}

func UniqueSemanticCacheStrings(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(items))
	result := make([]string, 0, len(items))
	for _, item := range items {
		if item == "" {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		result = append(result, item)
	}
	return result
}
