package tools

import (
	"reflect"
	"testing"
)

func TestRetrieveProfileEnum(t *testing.T) {
	properties := RetrieveKnowledge().InputSchema.(map[string]any)["properties"].(map[string]any)
	if got := properties["strategy_profile"].(map[string]any)["enum"]; !reflect.DeepEqual(got, []string{"standard", "strict_policy", "deep_study"}) {
		t.Fatal(got)
	}
}
