package domain

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestPriceAndRedaction(t *testing.T) {
	if cost := (PricingCalculator{}).Cost(Endpoint{Parameters: map[string]any{"input_price_per_1m": 1.005}}, Tokens{PromptTokens: 100}); cost != 101 {
		t.Fatal(cost)
	}
	p := PricingCalculator{}
	e := Endpoint{ModelID: "gpt-4o-mini-v1", APIKey: "sensitive-fixture"}
	u := Tokens{PromptTokens: 100, CachedTokens: 20, CompletionTokens: 10}
	if n := p.Cost(e, u); n != 20 {
		t.Fatal(n)
	}
	e.Parameters = map[string]any{"input_price_per_1m": 1.5, "cached_input_price_per_1m": "0.5", "output_price_per_1m": 2}
	if n := p.Cost(e, u); n != 150 {
		t.Fatal(n)
	}
	delete(e.Parameters, "cached_input_price_per_1m")
	if n := p.Cost(e, u); n != 170 {
		t.Fatal(n)
	}
	if n := p.Cost(Endpoint{ModelID: "unknown"}, u); n != 0 {
		t.Fatal(n)
	}
	j, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(fmt.Sprintf("%v %+v %#v %s", e, e, e, j), e.APIKey) {
		t.Fatal("凭据泄漏")
	}
}
func TestEmbeddingCompatibility(t *testing.T) {
	e := Endpoint{ModelID: " bge-m3", BaseURL: "https://a", Dimension: 1024}
	for _, v := range []struct {
		model, url string
		dim        int
		ok         bool
	}{{"BGE-M3", "https://b", 1024, true}, {"bge-m3", "https://a/", 1024, false}, {"bge-m3", "https://b", 768, false}, {"other", "https://b", 1024, false}} {
		ok, reason := CanFallbackEmbedding(e, Endpoint{ModelID: v.model, BaseURL: v.url, Dimension: v.dim})
		if ok != v.ok || (!ok && reason != "embedding_model_mismatch") {
			t.Fatal(v, reason)
		}
	}
}
