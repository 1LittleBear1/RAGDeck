package retrieval

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/cloudwego/eino/schema"
)

const (
	TruncateReasonNone        = ""                  // 未发生截断
	TruncateReasonFinalTopK   = "final_topk"        // 因最终 TopK 限制而截断
	TruncateReasonTokenBudget = "token_budget"      // 因 Token 预算不足而截断
	TruncateReasonScoreCliff  = "score_cliff"       // 因分数断崖而截断

	TopKPolicyVersionRule      = "phase2-rule-v1"       // 基于规则的 TopK 决策策略版本
	TopKPolicyVersionStrategic = "phase3-strategic-v1"  // 基于信号分析的 TopK 决策策略版本
)

// DynamicTopKConfig 动态 TopK 策略配置，控制检索返回文档数量的自适应调整。
// 包含基础动态 TopK 和策略性 TopK（Phase3）两组参数。
type DynamicTopKConfig struct {
	Enabled              bool
	MinTopK              int
	MaxTopK              int
	TokenBudget          int
	MinAnswerChunks      int
	StrategicEnabled     bool
	StrategicMinTopK     int
	StrategicMaxTopK     int
	StrategicBudgetRatio float64
}

// TopKDecision TopK 决策结果，记录动态 TopK 策略的完整决策过程。
// 包含候选数、请求值、最终值、Token 预算、截断原因、分数分布等决策依据。
type TopKDecision struct {
	CandidateTopK          int
	RequestedTopK          int
	FinalTopK              int
	TokenBudget            int
	TokenBudgetRemaining   int
	EstimatedContextTokens int
	TruncateReason         string
	PolicyVersion          string
	ScoreDistribution      string
	RerankGap              float64
	EvidenceDensity        float64
	DecisionReason         string
}

// DecideDynamicTopK 基于规则的动态 TopK 决策，根据查询特征自动调整检索返回数量。
// 入参 query 为原始查询文本，candidateTopK 为候选集大小，requestedTopK 为请求的 TopK。
// 规则策略根据查询长度、关键词类型（宽泛/精确）确定最终 TopK，返回 TopKDecision 决策结果。
func DecideDynamicTopK(query string, candidateTopK int, requestedTopK int, cfg DynamicTopKConfig) TopKDecision {
	minTopK, maxTopK := resolveTopKBounds(cfg.MinTopK, cfg.MaxTopK, candidateTopK)

	finalTopK := requestedTopK
	if finalTopK <= 0 {
		finalTopK = maxTopK
	}
	if !cfg.Enabled {
		finalTopK = clampInt(finalTopK, minTopK, maxTopK)
		return TopKDecision{
			CandidateTopK:  candidateTopK,
			RequestedTopK:  requestedTopK,
			FinalTopK:      finalTopK,
			TokenBudget:    cfg.TokenBudget,
			PolicyVersion:  TopKPolicyVersionRule,
			DecisionReason: "dynamic_topk_disabled",
		}
	}

	queryTrimmed := strings.TrimSpace(query)
	runeCount := utf8.RuneCountInString(queryTrimmed)
	termCount := len(strings.Fields(queryTrimmed))

	ruleTopK := minTopK
	reasons := make([]string, 0, 2)
	switch {
	case isBroadQuery(queryTrimmed):
		ruleTopK = maxTopK
		reasons = append(reasons, "broad_query")
	case runeCount >= 48 || termCount >= 8:
		ruleTopK = maxTopK
		reasons = append(reasons, "long_query")
	case runeCount >= 24 || termCount >= 5:
		ruleTopK = minTopK + (maxTopK-minTopK)/2 + 1
		reasons = append(reasons, "medium_query")
	case isShortPreciseQuery(queryTrimmed):
		ruleTopK = minTopK
		reasons = append(reasons, "short_precise_query")
	default:
		ruleTopK = minTopK + (maxTopK-minTopK)/2
		reasons = append(reasons, "default_mid_range")
	}

	finalTopK = clampInt(ruleTopK, minTopK, maxTopK)
	if requestedTopK > 0 && requestedTopK < finalTopK {
		finalTopK = clampInt(requestedTopK, minTopK, maxTopK)
		reasons = append(reasons, "requested_cap")
	}

	return TopKDecision{
		CandidateTopK:  candidateTopK,
		RequestedTopK:  requestedTopK,
		FinalTopK:      finalTopK,
		TokenBudget:    cfg.TokenBudget,
		PolicyVersion:  TopKPolicyVersionRule,
		DecisionReason: strings.Join(reasons, "+"),
	}
}

// DecideStrategicTopK 基于信号分析的策略性 TopK 决策（Phase3），在规则决策基础上结合文档分数分布进行微调。
// 入参 docs 为重排后的候选文档列表，用于分析分数分布、父文档多样性、证据密度等信号。
// 返回优化后的 TopKDecision，包含分数分布摘要和决策原因链。
func DecideStrategicTopK(query string, candidateTopK int, requestedTopK int, docs []*schema.Document, cfg DynamicTopKConfig) (decision TopKDecision) {
	base := DecideDynamicTopK(query, candidateTopK, requestedTopK, cfg)
	if !cfg.StrategicEnabled || len(docs) == 0 {
		return base
	}
	decision = base

	defer func() {
		if recovered := recover(); recovered != nil {
			decision = base
			decision.PolicyVersion = TopKPolicyVersionRule
			decision.DecisionReason = strings.Trim(strings.Join([]string{
				strings.TrimSpace(base.DecisionReason),
				fmt.Sprintf("strategic_fallback:%v", recovered),
			}, "+"), "+")
		}
	}()

	minTopK, maxTopK := resolveTopKBounds(cfg.StrategicMinTopK, cfg.StrategicMaxTopK, candidateTopK)
	if maxTopK < minTopK {
		maxTopK = minTopK
	}
	signals := analyzeStrategicTopKSignals(docs)
	reasons := []string{"strategic_enabled"}
	finalTopK := clampInt(base.FinalTopK, minTopK, maxTopK)

	switch signals.Distribution {
	case "cliff":
		delta := 1
		if signals.RerankGap >= 0.18 {
			delta = 2
		}
		finalTopK -= delta
		reasons = append(reasons, "score_cliff")
	case "flat":
		finalTopK += 2
		reasons = append(reasons, "flat_distribution")
	default:
		reasons = append(reasons, "balanced_distribution")
	}

	if signals.ParentDiversity >= minInt(len(docs), 3) && signals.DominantParentShare < 0.7 {
		finalTopK++
		reasons = append(reasons, "diverse_parent_coverage")
	} else if signals.DominantParentShare >= 0.75 {
		finalTopK--
		reasons = append(reasons, "single_parent_concentration")
	}

	if signals.EvidenceDensity < 0.34 {
		finalTopK = minInt(finalTopK, base.FinalTopK)
		reasons = append(reasons, "low_evidence_density_no_expand")
	} else if signals.EvidenceDensity >= 0.7 && signals.RerankGap < 0.08 {
		finalTopK++
		reasons = append(reasons, "dense_evidence")
	}

	effectiveBudget := resolveStrategicTokenBudget(cfg.TokenBudget, cfg.StrategicBudgetRatio)
	estimatedTokens := estimateTopKTokens(docs, finalTopK)
	if effectiveBudget > 0 {
		budgetTopK, budgetTokens := estimateBudgetCappedTopK(docs, effectiveBudget, cfg.MinAnswerChunks, minTopK, maxTopK)
		if budgetTopK < finalTopK {
			finalTopK = budgetTopK
			estimatedTokens = budgetTokens
			reasons = append(reasons, "token_budget_cap")
		}
	}

	finalTopK = clampInt(finalTopK, minTopK, maxTopK)
	if requestedTopK > 0 && requestedTopK < finalTopK {
		finalTopK = clampInt(requestedTopK, minTopK, maxTopK)
		reasons = append(reasons, "requested_cap")
	}
	estimatedTokens = estimateTopKTokens(docs, finalTopK)

	tokenBudgetRemaining := 0
	if effectiveBudget > 0 && estimatedTokens < effectiveBudget {
		tokenBudgetRemaining = effectiveBudget - estimatedTokens
	}

	decision = TopKDecision{
		CandidateTopK:          candidateTopK,
		RequestedTopK:          requestedTopK,
		FinalTopK:              finalTopK,
		TokenBudget:            effectiveBudget,
		TokenBudgetRemaining:   tokenBudgetRemaining,
		EstimatedContextTokens: estimatedTokens,
		PolicyVersion:          TopKPolicyVersionStrategic,
		ScoreDistribution:      signals.Summary,
		RerankGap:              signals.RerankGap,
		EvidenceDensity:        signals.EvidenceDensity,
		DecisionReason:         strings.Join(reasons, "+"),
	}
	return decision
}

// ApplyTokenBudgetGuard 应用 Token 预算保护，确保最终文档列表的总 Token 数不超过预算上限。
// 入参 docs 为已排好序的文档列表，decision 包含当前 TopK 决策，cfg 包含最小回答块数配置。
// 返回截断后的文档列表和更新后的 TopKDecision（含 Token 消耗和剩余预算）。
func ApplyTokenBudgetGuard(docs []*schema.Document, decision TopKDecision, cfg DynamicTopKConfig) ([]*schema.Document, TopKDecision) {
	if len(docs) == 0 {
		return docs, decision
	}

	guardTopK := decision.FinalTopK
	if guardTopK <= 0 || guardTopK > len(docs) {
		guardTopK = len(docs)
	}
	if guardTopK < 1 {
		guardTopK = 1
	}
	if cfg.MinAnswerChunks <= 0 {
		cfg.MinAnswerChunks = 1
	}
	if cfg.MinAnswerChunks > len(docs) {
		cfg.MinAnswerChunks = len(docs)
	}
	if guardTopK < cfg.MinAnswerChunks {
		guardTopK = cfg.MinAnswerChunks
	}

	truncated := docs
	if len(truncated) > guardTopK {
		truncated = truncated[:guardTopK]
		decision.TruncateReason = TruncateReasonFinalTopK
	}

	if decision.TokenBudget <= 0 {
		decision.EstimatedContextTokens = estimateTopKTokens(truncated, len(truncated))
		decision.TokenBudgetRemaining = 0
		decision.FinalTopK = len(truncated)
		return truncated, decision
	}

	totalTokens := 0
	budgeted := make([]*schema.Document, 0, len(truncated))
	for idx, doc := range truncated {
		docTokens := estimateDocumentTokens(doc)
		if idx < cfg.MinAnswerChunks {
			budgeted = append(budgeted, doc)
			totalTokens += docTokens
			continue
		}
		if totalTokens+docTokens > decision.TokenBudget {
			decision.TruncateReason = TruncateReasonTokenBudget
			break
		}
		budgeted = append(budgeted, doc)
		totalTokens += docTokens
	}

	if len(budgeted) == 0 {
		budgeted = truncated[:1]
		totalTokens = estimateDocumentTokens(budgeted[0])
	}
	if totalTokens < decision.TokenBudget {
		decision.TokenBudgetRemaining = decision.TokenBudget - totalTokens
	} else {
		decision.TokenBudgetRemaining = 0
	}
	decision.EstimatedContextTokens = totalTokens
	decision.FinalTopK = len(budgeted)
	return budgeted, decision
}

// ApplyScoreCliffGuard 应用分数断崖保护，当排名第一的文档分数显著高于后续文档时截断低分文档。
// 仅对短精确查询生效，当最高分 >= 0.55 且存在明显分数断崖时，保留分数在截断阈值以上的文档。
// 返回过滤后的文档列表和更新后的 TopKDecision。
func ApplyScoreCliffGuard(query string, docs []*schema.Document, decision TopKDecision) ([]*schema.Document, TopKDecision) {
	if len(docs) <= 1 || !isShortPreciseQuery(query) {
		return docs, decision
	}

	normalizedQuery := normalizeTitleMatchText(query)
	if utf8.RuneCountInString(normalizedQuery) < 3 {
		return docs, decision
	}
	if !documentHasPreciseQueryMatch(normalizedQuery, docs[0]) {
		return docs, decision
	}

	topScore := readScoreCliffScore(docs[0])
	if topScore < 0.55 {
		return docs, decision
	}

	cutoff := scoreCliffKeepCutoff(topScore)
	keepCount := 1
	for idx := 1; idx < len(docs); idx++ {
		if readScoreCliffScore(docs[idx]) < cutoff {
			break
		}
		keepCount = idx + 1
	}
	if keepCount >= len(docs) {
		return docs, decision
	}

	filtered := append([]*schema.Document(nil), docs[:keepCount]...)
	if decision.FinalTopK <= 0 || decision.FinalTopK > len(filtered) {
		decision.FinalTopK = len(filtered)
	}
	decision.TruncateReason = TruncateReasonScoreCliff
	decision.DecisionReason = appendTopKDecisionReason(decision.DecisionReason, "score_cliff")
	return filtered, decision
}

func scoreCliffKeepCutoff(topScore float64) float64 {
	return maxFloat64(topScore*0.72, topScore-0.18)
}

func readScoreCliffScore(doc *schema.Document) float64 {
	if doc == nil || doc.MetaData == nil {
		return 0
	}
	for _, key := range []string{"score", "fusion_score", "rerank_score"} {
		if value, ok := doc.MetaData[key]; ok {
			if score, ok := castScore(value); ok && score > 0 {
				return score
			}
		}
	}
	return 0
}

func documentHasPreciseQueryMatch(normalizedQuery string, doc *schema.Document) bool {
	if doc == nil {
		return false
	}
	if strings.Contains(normalizeTitleMatchText(doc.Content), normalizedQuery) {
		return true
	}
	if doc.MetaData == nil {
		return false
	}
	for _, key := range []string{"section_title", "hierarchy_path"} {
		if strings.Contains(normalizeTitleMatchText(readMetadataString(doc, key)), normalizedQuery) {
			return true
		}
	}
	return false
}

func appendTopKDecisionReason(existing string, reason string) string {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return strings.TrimSpace(existing)
	}
	parts := strings.Split(existing, "+")
	for _, part := range parts {
		if strings.TrimSpace(part) == reason {
			return strings.TrimSpace(existing)
		}
	}
	if strings.TrimSpace(existing) == "" {
		return reason
	}
	return strings.TrimSpace(existing) + "+" + reason
}

// strategicTopKSignals 策略性 TopK 信号分析结果，用于指导 Phase3 TopK 微调决策。
type strategicTopKSignals struct {
	Distribution        string
	Summary             string
	RerankGap           float64
	EvidenceDensity     float64
	ParentDiversity     int
	DominantParentShare float64
}

// analyzeStrategicTopKSignals 分析候选文档列表的信号特征，为策略性 TopK 决策提供依据。
// 信号包括：分数分布类型、重排序分差、证据密度、父文档多样性、主父文档占比。
func analyzeStrategicTopKSignals(docs []*schema.Document) strategicTopKSignals {
	scores := make([]float64, 0, len(docs))
	strongHits := 0
	parentCounts := make(map[string]int, len(docs))
	maxParentHits := 0

	for _, doc := range docs {
		if doc == nil {
			continue
		}
		score := readStrategicScore(doc)
		scores = append(scores, score)

		parentKey := strings.TrimSpace(readMetadataString(doc, "parent_id"))
		if parentKey == "" {
			parentKey = buildDedupeKey(doc)
		}
		parentCounts[parentKey]++
		if parentCounts[parentKey] > maxParentHits {
			maxParentHits = parentCounts[parentKey]
		}
	}

	if len(scores) == 0 {
		return strategicTopKSignals{
			Distribution: "empty",
			Summary:      "empty",
		}
	}

	topScore := scores[0]
	for _, score := range scores {
		if topScore <= 0 {
			if score > 0 {
				strongHits++
			}
			continue
		}
		if score >= topScore*0.82 {
			strongHits++
		}
	}

	rerankGap := 0.0
	if len(scores) > 1 {
		rerankGap = maxFloat64(0, scores[0]-scores[1])
	}

	distribution := classifyScoreDistribution(scores, rerankGap)
	evidenceDensity := float64(strongHits) / float64(len(scores))
	dominantParentShare := 1.0
	if len(scores) > 0 {
		dominantParentShare = float64(maxParentHits) / float64(len(scores))
	}

	return strategicTopKSignals{
		Distribution:        distribution,
		Summary:             fmt.Sprintf("%s(top=%.3f,gap=%.3f,strong=%d/%d)", distribution, scores[0], rerankGap, strongHits, len(scores)),
		RerankGap:           rerankGap,
		EvidenceDensity:     evidenceDensity,
		ParentDiversity:     len(parentCounts),
		DominantParentShare: dominantParentShare,
	}
}

// classifyScoreDistribution 根据分数列表和重排序分差，判断分数分布类型。
// 返回值：single（单文档）、flat（平坦分布）、cliff（断崖分布）、balanced（均衡分布）。
func classifyScoreDistribution(scores []float64, rerankGap float64) string {
	if len(scores) <= 1 {
		return "single"
	}
	normalized := normalizeScoreWindow(scores)
	spread := scores[0] - scores[len(scores)-1]
	avgAdjGap := 0.0
	for idx := 1; idx < len(normalized); idx++ {
		avgAdjGap += math.Abs(normalized[idx-1] - normalized[idx])
	}
	avgAdjGap = avgAdjGap / float64(len(normalized)-1)

	if spread <= 0.08 {
		return "flat"
	}
	if rerankGap >= 0.15 || (spread > 0.12 && normalized[0]-normalized[1] >= 0.22) {
		return "cliff"
	}
	if avgAdjGap <= 0.08 {
		return "flat"
	}
	return "balanced"
}

// normalizeScoreWindow 将分数列表归一化到 [0, 1] 区间，用于分数分布分析。
func normalizeScoreWindow(scores []float64) []float64 {
	if len(scores) == 0 {
		return nil
	}
	maxScore := scores[0]
	minScore := scores[0]
	for _, score := range scores[1:] {
		if score > maxScore {
			maxScore = score
		}
		if score < minScore {
			minScore = score
		}
	}
	if maxScore <= minScore {
		out := make([]float64, len(scores))
		for idx := range out {
			out[idx] = 1
		}
		return out
	}
	out := make([]float64, 0, len(scores))
	for _, score := range scores {
		out = append(out, (score-minScore)/(maxScore-minScore))
	}
	return out
}

// readStrategicScore 从文档元数据中读取策略性分数，优先级：rerank_score > fusion_score > score。
func readStrategicScore(doc *schema.Document) float64 {
	if doc == nil || doc.MetaData == nil {
		return 0
	}
	for _, key := range []string{"rerank_score", "fusion_score", "score"} {
		if value, ok := doc.MetaData[key]; ok {
			if score, ok := castScore(value); ok {
				return score
			}
		}
	}
	return 0
}

func estimateTopKTokens(docs []*schema.Document, limit int) int {
	if len(docs) == 0 || limit <= 0 {
		return 0
	}
	if limit > len(docs) {
		limit = len(docs)
	}
	total := 0
	for idx := 0; idx < limit; idx++ {
		total += estimateDocumentTokens(docs[idx])
	}
	return total
}

// estimateBudgetCappedTopK 估算在 Token 预算约束下的最大 TopK 值。
// 从文档列表头部开始累加 Token，直到达到预算上限或遍历完文档。
// 返回（允许的 TopK 值，预估总 Token 数）。
func estimateBudgetCappedTopK(docs []*schema.Document, budget int, minAnswerChunks int, minTopK int, maxTopK int) (int, int) {
	if len(docs) == 0 {
		return minTopK, 0
	}
	if budget <= 0 {
		return clampInt(len(docs), minTopK, maxTopK), estimateTopKTokens(docs, clampInt(len(docs), minTopK, maxTopK))
	}
	if minAnswerChunks <= 0 {
		minAnswerChunks = 1
	}

	totalTokens := 0
	allowedTopK := 0
	for idx, doc := range docs {
		if idx >= maxTopK {
			break
		}
		docTokens := estimateDocumentTokens(doc)
		if idx < minAnswerChunks {
			totalTokens += docTokens
			allowedTopK++
			continue
		}
		if totalTokens+docTokens > budget {
			break
		}
		totalTokens += docTokens
		allowedTopK++
	}

	if allowedTopK == 0 {
		allowedTopK = 1
		totalTokens = estimateDocumentTokens(docs[0])
	}
	allowedTopK = clampInt(allowedTopK, minTopK, maxTopK)
	return allowedTopK, totalTokens
}

func resolveStrategicTokenBudget(baseBudget int, ratio float64) int {
	if baseBudget <= 0 {
		return 0
	}
	if ratio <= 0 || ratio > 1 {
		ratio = 1
	}
	budget := int(math.Floor(float64(baseBudget) * ratio))
	if budget < 1 {
		return 1
	}
	return budget
}

func resolveTopKBounds(minTopK int, maxTopK int, candidateTopK int) (int, int) {
	if minTopK <= 0 {
		minTopK = 1
	}
	if maxTopK < minTopK {
		maxTopK = minTopK
	}
	if candidateTopK > 0 && maxTopK > candidateTopK {
		maxTopK = candidateTopK
	}
	if candidateTopK > 0 && minTopK > candidateTopK {
		minTopK = candidateTopK
	}
	if minTopK <= 0 {
		minTopK = 1
	}
	if maxTopK < minTopK {
		maxTopK = minTopK
	}
	return minTopK, maxTopK
}

func estimateDocumentTokens(doc *schema.Document) int {
	if doc == nil {
		return 0
	}
	content := strings.TrimSpace(doc.Content)
	if content == "" {
		return 0
	}
	runes := utf8.RuneCountInString(content)
	tokens := runes / 4
	if runes%4 != 0 {
		tokens++
	}
	if tokens < 1 {
		tokens = 1
	}
	return tokens
}

func isBroadQuery(query string) bool {
	lower := strings.ToLower(query)
	keywords := []string{
		"区别", "对比", "总结", "全面", "原理", "设计", "最佳实践",
		"difference", "compare", "overview", "design", "tradeoff", "best practice",
	}
	for _, keyword := range keywords {
		if strings.Contains(lower, keyword) {
			return true
		}
	}
	return false
}

func isShortPreciseQuery(query string) bool {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return false
	}
	return utf8.RuneCountInString(trimmed) <= 12 && len(strings.Fields(trimmed)) <= 3
}

func clampInt(value, minValue, maxValue int) int {
	if value < minValue {
		return minValue
	}
	if value > maxValue {
		return maxValue
	}
	return value
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxFloat64(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
