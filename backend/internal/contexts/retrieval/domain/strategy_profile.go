package domain

import (
	"errors"
	"fmt"
	"strings"
)

const (
	StrategyProfileStandard     = "standard"
	StrategyProfileStrictPolicy = "strict_policy"
	StrategyProfileDeepStudy    = "deep_study"
)

var ErrInvalidStrategyProfile = errors.New("unsupported strategy_profile")

func ValidStrategyProfiles() []string {
	return []string{StrategyProfileStandard, StrategyProfileStrictPolicy, StrategyProfileDeepStudy}
}

var ErrInvalidRetrievalMode = errors.New("不支持的 retrieval_mode")

func ResolveRetrievalMode(profile StrategyProfileSpec, requested string) (string, int, error) {
	mode := requested
	if mode == "" {
		mode = profile.DefaultRetrievalMode
		if mode == "" {
			mode = RetrievalModeFast
		}
	}
	switch mode {
	case RetrievalModeFast:
		return mode, 0, nil
	case RetrievalModeAuto:
		return mode, profile.MaxAgenticHops, nil
	case RetrievalModeAgentic:
		return mode, max(1, profile.MaxAgenticHops), nil
	default:
		return "", 0, fmt.Errorf("%w: %q", ErrInvalidRetrievalMode, requested)
	}
}

type StrategyProfileSpec struct {
	DefaultRetrievalMode        string
	MaxAgenticHops              int
	Name, RequestedName, Source string
	// TreeWeight 为零时使用部署配置中的树通道权重。
	TreeWeight                                                              float64
	DenseWeight, SparseWeight                                               float64
	CandidateTopK, DefaultTopK, MinTopK, MaxTopK, TokenBudget               int
	EvidenceGateEnabled                                                     bool
	EvidenceMinRerankScore, EvidenceMinDensity, EvidenceMinCitationCoverage float64
	AllowTreeNavigation, AllowMultiHop                                      bool
}

var presets = map[string]StrategyProfileSpec{
	StrategyProfileStandard: {
		DefaultRetrievalMode: RetrievalModeFast, MaxAgenticHops: 0,
		Name:        StrategyProfileStandard,
		DenseWeight: 0.55, SparseWeight: 0.45,
		CandidateTopK: 24, DefaultTopK: 8, MinTopK: 1, MaxTopK: 10,
		TokenBudget: 3600, EvidenceGateEnabled: true,
		EvidenceMinRerankScore: 0.35, EvidenceMinDensity: 0.3, EvidenceMinCitationCoverage: 0.35,
	},
	StrategyProfileStrictPolicy: {
		DefaultRetrievalMode: RetrievalModeAuto, MaxAgenticHops: 1,
		Name:                StrategyProfileStrictPolicy,
		AllowTreeNavigation: true,
		DenseWeight:         0.35, SparseWeight: 0.65,
		CandidateTopK: 30, DefaultTopK: 6, MinTopK: 1, MaxTopK: 8,
		TokenBudget: 2600, EvidenceGateEnabled: true,
		EvidenceMinRerankScore: 0.45, EvidenceMinDensity: 0.35, EvidenceMinCitationCoverage: 0.45,
	},
	StrategyProfileDeepStudy: {
		DefaultRetrievalMode: RetrievalModeAgentic, MaxAgenticHops: 2,
		Name:        StrategyProfileDeepStudy,
		DenseWeight: 0.6, SparseWeight: 0.4,
		CandidateTopK: 48, DefaultTopK: 10, MinTopK: 2, MaxTopK: 16,
		TokenBudget: 4800, EvidenceGateEnabled: true,
		EvidenceMinRerankScore: 0.15, EvidenceMinDensity: 0.1, EvidenceMinCitationCoverage: 0.15,
		AllowTreeNavigation: true, AllowMultiHop: true,
	},
}

type DefaultProfileProvider interface {
	ResolveDefaultProfile(kbIDs []uint64) string
}

type ProfileResolver struct{ DefaultProfileProvider DefaultProfileProvider }

func (r ProfileResolver) Resolve(requested string, kbIDs []uint64) (StrategyProfileSpec, error) {
	name := strings.ToLower(strings.TrimSpace(requested))
	source := "request"
	if name == "" {
		if r.DefaultProfileProvider != nil {
			name = strings.ToLower(strings.TrimSpace(r.DefaultProfileProvider.ResolveDefaultProfile(kbIDs)))
		}
		source = "kb_default"
		if _, ok := presets[name]; !ok {
			name, source = StrategyProfileStandard, "system_default"
		}
	}
	spec, ok := presets[name]
	if !ok {
		return StrategyProfileSpec{}, fmt.Errorf("%w %q, allowed: %s", ErrInvalidStrategyProfile, requested, strings.Join(ValidStrategyProfiles(), ", "))
	}
	spec.Source, spec.RequestedName = source, requested
	return spec, nil
}

func ResolveStrategyProfile(requested string) (StrategyProfileSpec, error) {
	return (ProfileResolver{}).Resolve(requested, nil)
}

func ResolveEffectiveTopK(spec StrategyProfileSpec, requestedTopK int) int {
	if requestedTopK <= 0 {
		return spec.DefaultTopK
	}
	return min(20, spec.MaxTopK, max(requestedTopK, spec.MinTopK))
}

// ResolveSearchPolicy 在进入缓存或检索前一次性校验两个请求参数。
func ResolveSearchPolicy(requested string, raw map[string]any) (StrategyProfileSpec, CompiledMetadataFilter, error) {
	profile, err := ResolveStrategyProfile(requested)
	if err != nil {
		return StrategyProfileSpec{}, CompiledMetadataFilter{}, err
	}
	filter, err := CompileMetadataFilter(raw)
	return profile, filter, err
}

func (p StrategyProfileSpec) TreeEnabled(override *bool) bool {
	if override != nil {
		return *override
	}
	return p.AllowTreeNavigation
}
