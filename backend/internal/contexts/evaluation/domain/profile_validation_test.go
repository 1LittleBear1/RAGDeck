package domain

import (
	"strings"
	"testing"
)

// TestValidateStrategyProfilesAcceptsExistingProfiles 验证内置 Profile 可通过兼容性校验。
func TestValidateStrategyProfilesAcceptsExistingProfiles(t *testing.T) {
	if err := ValidateStrategyProfiles(DefaultProfiles()); err != nil {
		t.Fatalf("ValidateStrategyProfiles() error = %v", err)
	}
}

// TestValidateStrategyProfileRejectsInvalidDependencies 验证非法字段依赖会被明确拒绝。
func TestValidateStrategyProfileRejectsInvalidDependencies(t *testing.T) {
	tests := []struct {
		name      string
		profile   StrategyProfile
		wantField string
	}{
		{
			name:      "未知检索模式",
			profile:   StrategyProfile{Name: "bad-mode", Mode: "keyword"},
			wantField: "mode",
		},
		{
			name:      "未知融合策略",
			profile:   StrategyProfile{Name: "bad-fusion", Mode: ProfileModeHybrid, FusionStrategy: "magic"},
			wantField: "fusion_strategy",
		},
		{
			name:      "MinMax 携带 RRF 参数",
			profile:   StrategyProfile{Name: "bad-rrf", Mode: ProfileModeHybrid, FusionStrategy: FusionStrategyMinMaxV1, RRFK: 60},
			wantField: "rrf_k/rrf_*_weight",
		},
		{
			name:      "未启用 Rewrite 却配置子能力",
			profile:   StrategyProfile{Name: "bad-rewrite", Mode: ProfileModeHybrid, EnableDomainTerms: true},
			wantField: "enable_query_rewrite",
		},
		{
			name:      "TopK 上下界反转",
			profile:   StrategyProfile{Name: "bad-topk", Mode: ProfileModeHybrid, EnableDynamicTopK: true, MinTopK: 10, MaxTopK: 5},
			wantField: "min_top_k/max_top_k",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateStrategyProfile(tt.profile)
			if err == nil {
				t.Fatal("ValidateStrategyProfile() error = nil")
			}
			if !strings.Contains(err.Error(), tt.profile.Name) || !strings.Contains(err.Error(), tt.wantField) {
				t.Fatalf("error = %q, want profile and field %q", err, tt.wantField)
			}
		})
	}
}

// TestValidateStrategyProfilesRejectsDuplicateNames 验证 Profile 名称不区分大小写去重。
func TestValidateStrategyProfilesRejectsDuplicateNames(t *testing.T) {
	err := ValidateStrategyProfiles([]StrategyProfile{
		{Name: "baseline", Mode: ProfileModeDense},
		{Name: "BASELINE", Mode: ProfileModeHybrid},
	})
	if err == nil || !strings.Contains(err.Error(), "name") {
		t.Fatalf("ValidateStrategyProfiles() error = %v, want duplicate name error", err)
	}
}
