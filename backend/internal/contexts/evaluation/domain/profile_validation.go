package domain

import (
	"fmt"
	"strings"
)

const (
	// ProfileModeDense 表示仅执行 Dense 检索。
	ProfileModeDense = "dense"
	// ProfileModeHybrid 表示执行 Dense + Sparse 混合检索。
	ProfileModeHybrid = "hybrid"

	// FusionStrategyMinMaxV1 表示 MinMax 融合策略。
	FusionStrategyMinMaxV1 = "minmax_v1"
	// FusionStrategyRRFV1 表示 RRF 融合策略。
	FusionStrategyRRFV1 = "rrf_v1"
)

// ValidateStrategyProfiles 校验一组评测策略配置。
func ValidateStrategyProfiles(profiles []StrategyProfile) error {
	if len(profiles) == 0 {
		return fmt.Errorf("profiles are required")
	}

	names := make(map[string]struct{}, len(profiles))
	for i := range profiles {
		if err := ValidateStrategyProfile(profiles[i]); err != nil {
			return err
		}
		name := strings.ToLower(strings.TrimSpace(profiles[i].Name))
		if _, exists := names[name]; exists {
			return profileFieldError(profiles[i], "name", "策略名称重复")
		}
		names[name] = struct{}{}
	}
	return nil
}

// ValidateStrategyProfile 校验单个评测策略配置的枚举、范围与依赖关系。
func ValidateStrategyProfile(profile StrategyProfile) error {
	if strings.TrimSpace(profile.Name) == "" {
		return profileFieldError(profile, "name", "不能为空")
	}

	mode := strings.ToLower(strings.TrimSpace(profile.Mode))
	if mode != ProfileModeDense && mode != ProfileModeHybrid {
		return profileFieldError(profile, "mode", "仅支持 dense 或 hybrid")
	}

	if err := profile.validateRetrievalMode(); err != nil {
		return err
	}
	if profile.SkipRerank && (mode != ProfileModeHybrid || profile.EnableAdvancedRerank) {
		return profileFieldError(profile, "skip_rerank", "仅可在未启用高级重排的混合检索中跳过重排")
	}
	if profile.DomainProfile != "" && mode != ProfileModeHybrid {
		return profileFieldError(profile, "strategy_profile", "领域消融需要混合检索")
	}
	fusion := strings.ToLower(strings.TrimSpace(profile.FusionStrategy))
	if fusion != "" && fusion != FusionStrategyMinMaxV1 && fusion != FusionStrategyRRFV1 {
		return profileFieldError(profile, "fusion_strategy", "仅支持 minmax_v1 或 rrf_v1")
	}
	if fusion != "" && fusion != FusionStrategyRRFV1 && hasRRFOptions(profile) {
		return profileFieldError(profile, "rrf_k/rrf_*_weight", "只能与 rrf_v1 一起使用")
	}

	if profile.RRFK < 0 {
		return profileFieldError(profile, "rrf_k", "不能小于 0")
	}
	if err := validateOptionalRatio(profile, "rrf_dense_weight", profile.RRFDenseWeight); err != nil {
		return err
	}
	if err := validateOptionalRatio(profile, "rrf_sparse_weight", profile.RRFSparseWeight); err != nil {
		return err
	}
	if err := validateOptionalRatio(profile, "dense_weight", profile.DenseWeight); err != nil {
		return err
	}
	if err := validateOptionalRatio(profile, "sparse_weight", profile.SparseWeight); err != nil {
		return err
	}
	if profile.CandidateTopK < 0 {
		return profileFieldError(profile, "candidate_top_k", "不能小于 0")
	}

	if err := validateOptionalNonNegative(profile, "min_top_k", profile.MinTopK); err != nil {
		return err
	}
	if err := validateOptionalNonNegative(profile, "max_top_k", profile.MaxTopK); err != nil {
		return err
	}
	if profile.MinTopK > 0 && profile.MaxTopK > 0 && profile.MinTopK > profile.MaxTopK {
		return profileFieldError(profile, "min_top_k/max_top_k", "min_top_k 不能大于 max_top_k")
	}
	if err := validateOptionalNonNegative(profile, "token_budget", profile.TokenBudget); err != nil {
		return err
	}
	if err := validateOptionalNonNegative(profile, "min_answer_chunks", profile.MinAnswerChunks); err != nil {
		return err
	}

	if !profile.EnableQueryRewrite && hasRewriteOptions(profile) {
		return profileFieldError(profile, "enable_query_rewrite", "配置 Rewrite 子能力前必须启用")
	}
	if !profile.EnableDynamicTopK && hasDynamicTopKOptions(profile) {
		return profileFieldError(profile, "enable_dynamic_topk", "配置 Dynamic TopK 参数前必须启用")
	}
	if profile.EnableStrategicTopK && !profile.EnableDynamicTopK {
		return profileFieldError(profile, "enable_strategic_topk", "必须先启用 enable_dynamic_topk")
	}
	if !profile.EnableStrategicTopK && hasStrategicTopKOptions(profile) {
		return profileFieldError(profile, "enable_strategic_topk", "配置 Strategic TopK 参数前必须启用")
	}
	if !profile.EnableAdvancedRerank && (profile.RerankTimeoutMS != 0 || strings.TrimSpace(profile.RerankModel) != "") {
		return profileFieldError(profile, "enable_advanced_rerank", "配置 Rerank 参数前必须启用")
	}
	if !profile.EnableParentChildRetrieval && hasParentChildOptions(profile) {
		return profileFieldError(profile, "enable_parent_child_retrieval", "配置 Parent-Child 参数前必须启用")
	}
	if !profile.EnableEvidenceRefusal && hasEvidenceOptions(profile) {
		return profileFieldError(profile, "enable_evidence_refusal", "配置 Evidence Gate 参数前必须启用")
	}
	if !profile.EnableCitationConsistency && hasCitationOptions(profile) {
		return profileFieldError(profile, "enable_citation_consistency", "配置 Citation Check 参数前必须启用")
	}

	for field, value := range map[string]int{
		"rewrite_max_expansions":   profile.RewriteMaxExpansions,
		"rerank_timeout_ms":        profile.RerankTimeoutMS,
		"parent_child_window_size": profile.ParentChildWindowSize,
		"parent_child_max_tokens":  profile.ParentChildMaxTokens,
		"strategic_topk_min_k":     profile.StrategicTopKMinK,
		"strategic_topk_max_k":     profile.StrategicTopKMaxK,
		"domain_term_timeout_ms":   profile.DomainTermTimeoutMS,
		"model_rewrite_timeout_ms": profile.ModelRewriteTimeoutMS,
	} {
		if err := validateOptionalNonNegative(profile, field, value); err != nil {
			return err
		}
	}
	if profile.StrategicTopKMinK > 0 && profile.StrategicTopKMaxK > 0 && profile.StrategicTopKMinK > profile.StrategicTopKMaxK {
		return profileFieldError(profile, "strategic_topk_min_k/strategic_topk_max_k", "最小值不能大于最大值")
	}
	for field, value := range map[string]float64{
		"strategic_topk_budget_ratio":    profile.StrategicTopKBudgetRatio,
		"evidence_min_rerank_score":      profile.EvidenceMinRerankScore,
		"evidence_min_density":           profile.EvidenceMinDensity,
		"evidence_min_citation_coverage": profile.EvidenceMinCitationCoverage,
		"citation_check_threshold":       profile.CitationCheckThreshold,
		"model_rewrite_shadow_ratio":     profile.ModelRewriteShadowRatio,
	} {
		if err := validateOptionalRatio(profile, field, value); err != nil {
			return err
		}
	}

	return nil
}

func hasRRFOptions(profile StrategyProfile) bool {
	return profile.RRFK != 0 || profile.RRFDenseWeight != 0 || profile.RRFSparseWeight != 0
}

func hasRewriteOptions(profile StrategyProfile) bool {
	return profile.RewriteMaxExpansions != 0 || profile.EnableDomainTerms || profile.EnableRouteSpecificRewrite ||
		profile.EnableModelAssistedRewrite || profile.DomainTermTimeoutMS != 0 ||
		profile.ModelRewriteTimeoutMS != 0 || profile.ModelRewriteShadowRatio != 0
}

func hasDynamicTopKOptions(profile StrategyProfile) bool {
	return profile.MinTopK != 0 || profile.MaxTopK != 0 || profile.TokenBudget != 0 ||
		profile.MinAnswerChunks != 0 || profile.EnableStrategicTopK || hasStrategicTopKOptions(profile)
}

func hasStrategicTopKOptions(profile StrategyProfile) bool {
	return profile.StrategicTopKMinK != 0 || profile.StrategicTopKMaxK != 0 || profile.StrategicTopKBudgetRatio != 0
}

func hasParentChildOptions(profile StrategyProfile) bool {
	return strings.TrimSpace(profile.ParentChildFillStrategy) != "" || profile.ParentChildWindowSize != 0 || profile.ParentChildMaxTokens != 0
}

func hasEvidenceOptions(profile StrategyProfile) bool {
	return profile.EvidenceMinRerankScore != 0 || profile.EvidenceMinDensity != 0 || profile.EvidenceMinCitationCoverage != 0
}

func hasCitationOptions(profile StrategyProfile) bool {
	return profile.CitationCheckThreshold != 0 || strings.TrimSpace(profile.CitationCheckVersion) != ""
}

func validateOptionalNonNegative(profile StrategyProfile, field string, value int) error {
	if value < 0 {
		return profileFieldError(profile, field, "不能小于 0")
	}
	return nil
}

func validateOptionalRatio(profile StrategyProfile, field string, value float64) error {
	if value < 0 || value > 1 {
		return profileFieldError(profile, field, "必须在 0 到 1 之间")
	}
	return nil
}

func profileFieldError(profile StrategyProfile, field, message string) error {
	name := strings.TrimSpace(profile.Name)
	if name == "" {
		name = "<unnamed>"
	}
	return fmt.Errorf("profile %q field %q: %s", name, field, message)
}
