package indexprofile

import (
	"strings"

	"interview-agents/internal/milvus/benchmark"
)

func ByName(name string) (benchmark.IndexProfile, bool) {
	for _, profile := range benchmark.DefaultProfiles() {
		if strings.EqualFold(strings.TrimSpace(profile.Name), name) {
			return profile, true
		}
	}
	return benchmark.IndexProfile{}, false
}

type Profile = benchmark.IndexProfile
