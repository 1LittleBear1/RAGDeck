package native

import (
	"encoding/json"
	"github.com/milvus-io/milvus/client/v2/entity"
	"interview-agents/internal/config"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSchemaAndAnalyzer(t *testing.T) {
	for kind, want := range map[string]map[string]any{"jieba_lowercase": {"tokenizer": "jieba", "filter": []any{"lowercase"}}, "chinese": {"type": "chinese"}, "standard": {"type": "standard"}} {
		cfg := config.DefaultBM25Config()
		cfg.AnalyzerType = kind
		s, err := buildSchema("docs", 8, cfg)
		if err != nil {
			t.Fatal(err)
		}
		var params map[string]any
		field := s.Fields[2]
		if err := json.Unmarshal([]byte(field.TypeParams["analyzer_params"]), &params); err != nil {
			t.Fatal(err)
		}
		fn := s.Functions[0]
		if !reflect.DeepEqual(params, want) || field.TypeParams["enable_analyzer"] != "true" || field.TypeParams["enable_match"] != "true" || fn.Name != "content_bm25" || fn.Type != entity.FunctionTypeBM25 || !reflect.DeepEqual(fn.InputFieldNames, []string{"content"}) || !reflect.DeepEqual(fn.OutputFieldNames, []string{"sparse"}) {
			t.Fatal(params, field, fn)
		}
	}
	for _, change := range []func(*config.BM25Config){
		func(c *config.BM25Config) { c.AnalyzerType = "unknown" }, func(c *config.BM25Config) { c.K1 = 0 }, func(c *config.BM25Config) { c.K1 = 3.01 }, func(c *config.BM25Config) { c.B = -0.1 }, func(c *config.BM25Config) { c.B = 1.1 }, func(c *config.BM25Config) { c.DropRatioBuild = 1 }, func(c *config.BM25Config) { c.DropRatioBuild = -1 }, func(c *config.BM25Config) { c.DropRatioSearch = 1 }, func(c *config.BM25Config) { c.DropRatioSearch = math.NaN() },
	} {
		cfg := config.DefaultBM25Config()
		change(&cfg)
		if _, err := buildSchema("docs", 8, cfg); err == nil {
			t.Fatal(cfg)
		}
	}
}

func TestBM25ConfigMissingAndExplicitZero(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	for _, tc := range []struct {
		yaml    string
		enabled bool
		b       float64
	}{{"Milvus: {}\n", true, 0.75}, {"Milvus:\n  bm25:\n    enabled: false\n    fallback_to_legacy_like: false\n    b: 0\n", false, 0}} {
		if err := os.WriteFile(p, []byte(tc.yaml), 0600); err != nil {
			t.Fatal(err)
		}
		cfg, err := config.LoadConfig(p)
		if err != nil {
			t.Fatal(err)
		}
		bm := cfg.Milvus.BM25
		if bm.Enabled != tc.enabled || bm.FallbackToLegacyLike != tc.enabled || bm.B != tc.b || bm.ContentMaxLength != 65535 || bm.CapabilityCacheTTLSec != 300 {
			t.Fatal(bm)
		}
	}
}
