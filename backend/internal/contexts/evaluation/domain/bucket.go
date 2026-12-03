package domain

import (
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
)

func Buckets() []string {
	return []string{"exact_term", "semantic_paraphrase", "cross_section_detail", "multi_doc_filter", "out_of_domain_refusal"}
}

// PublicBuckets 返回公开基准的五组题型，旧版基准保留自己的分桶。
func PublicBuckets() []string {
	return []string{"exact_term", "semantic_paraphrase", "cross_section_exception", "multi_doc_compare", "out_of_domain_refusal"}
}

func CaseBucket(c DatasetCase) string {
	if c.Bucket != "" {
		return c.Bucket
	}
	if expectsRefusal(c) {
		return "out_of_domain_refusal"
	}
	if slices.Contains(Buckets(), c.QueryType) {
		return c.QueryType
	}
	switch c.QueryType {
	case "entity", "abbreviation", "domain_term":
		return "exact_term"
	case "paraphrase", "typo":
		return "semantic_paraphrase"
	case "long_document":
		return "cross_section_detail"
	case "multi_hop":
		return "multi_doc_filter"
	default:
		return "uncategorized"
	}
}

func ratio(n, d int) float64 {
	if d == 0 {
		return 0
	}
	return float64(n) / float64(d)
}

func checkFilter(filter map[string]any, items []RetrievedItem) (int, int) {
	if len(filter) == 0 {
		return 0, 0
	}
	violations := 0
	for _, item := range items {
		for field, condition := range filter {
			actual, ok := item.RawFields[field]
			if !ok || !matchesCondition(actual, condition) {
				violations++
				break
			}
		}
	}
	return len(items), violations
}

func scalarEqual(a, b any) bool {
	if s, ok := b.(string); ok {
		v, ok := a.(string)
		return ok && s == v
	}
	if _, ok := a.(string); ok || a == nil || b == nil {
		return false
	}
	x, ok := numericID(a)
	y, valid := numericID(b)
	return ok && valid && x == y
}

// numericID 比较 Milvus 数值与 JSON 标注。无法无损表示的大浮点编号按越界处理。
func numericID(v any) (uint64, bool) {
	switch n := v.(type) {
	case uint64:
		return n, n > 0
	case int:
		return uint64(n), n > 0
	case int64:
		return uint64(n), n > 0
	case float64:
		return uint64(n), n > 0 && n < 1<<53 && n == math.Trunc(n)
	case json.Number:
		id, err := strconv.ParseUint(n.String(), 10, 64)
		if err == nil {
			return id, id > 0
		}
		approximate, err := n.Float64()
		if err != nil || approximate < 1 || approximate > 1<<64 || len(n) > 256 {
			return 0, false
		}
		exact, ok := new(big.Rat).SetString(n.String())
		if !ok || !exact.IsInt() || !exact.Num().IsUint64() {
			return 0, false
		}
		return exact.Num().Uint64(), true
	default:
		return 0, false
	}
}
func matchesCondition(actual, condition any) bool {
	switch value := condition.(type) {
	case map[string]any:
		for op, want := range value {
			switch op {
			case "eq":
				if !scalarEqual(actual, want) {
					return false
				}
			case "in":
				if !inValues(actual, want) {
					return false
				}
			case "gte", "lte":
				a, ok := actual.(string)
				b, valid := want.(string)
				if !ok || !valid || op == "gte" && a < b || op == "lte" && a > b {
					return false
				}
			default:
				return false
			}
		}
		return len(value) > 0
	default:
		if reflect.ValueOf(value).Kind() == reflect.Slice {
			return inValues(actual, value)
		}
		return scalarEqual(actual, value)
	}
}
func inValues(actual, values any) bool {
	list := reflect.ValueOf(values)
	if list.Kind() != reflect.Slice {
		return false
	}
	for i := 0; i < list.Len(); i++ {
		if scalarEqual(actual, list.Index(i).Interface()) {
			return true
		}
	}
	return false
}

type BucketSummary struct {
	Bucket  string           `json:"bucket"`
	Cases   int              `json:"case_count"`
	Metrics AggregateMetrics `json:"metrics"`
}

func bucketSummary(queries []QueryMetrics) []BucketSummary {
	var out []BucketSummary
	groups := map[string][]QueryMetrics{}
	for _, q := range queries {
		bucket := q.Bucket
		if bucket == "" {
			bucket = CaseBucket(DatasetCase{QueryType: q.QueryType})
		}
		groups[bucket] = append(groups[bucket], q)
	}
	keys := Buckets()
	if len(groups["cross_section_exception"])+len(groups["multi_doc_compare"]) > 0 {
		keys = PublicBuckets()
		for _, old := range []string{"cross_section_detail", "multi_doc_filter"} {
			if len(groups[old]) > 0 {
				keys = append(keys, old)
			}
		}
	}
	if len(groups["uncategorized"]) > 0 {
		keys = append(keys, "uncategorized")
	}
	for _, key := range keys {
		qs := groups[key]
		var lat []time.Duration
		var total time.Duration
		for _, q := range qs {
			lat = append(lat, q.Latency)
			total += q.Latency
		}
		m := AggregateQueryMetrics(qs, lat, total)
		out = append(out, BucketSummary{key, len(qs), m})
	}
	return out
}

func displayRate(value float64, samples int) string {
	if samples == 0 {
		return "—"
	}
	return fmt.Sprintf("%.4f", value)
}
func renderBuckets(results []StrategyResult) string {
	var b strings.Builder
	b.WriteString("\n## Bucket Breakdown（五桶消融明细）\n\n| Bucket | Strategy | Case Count | Recall@K | MRR | nDCG | Refusal Acc | False Refusal | Metadata Violation | P95(ms) |\n|---|---|---:|---:|---:|---:|---:|---:|---:|---:|\n")
	for _, r := range results {
		summary := r.Buckets
		if summary == nil {
			summary = bucketSummary(r.Queries)
		}
		for _, row := range summary {
			m := row.Metrics
			ranking := m.Applicability["recall_at_k"].ApplicableCount
			b.WriteString(fmt.Sprintf("| %s | %s | %d | %s | %s | %s | %s | %s | %s | %.2f |\n", row.Bucket, r.Strategy.Name, row.Cases, displayRate(m.RecallAtK, ranking), displayRate(m.MRR, ranking), displayRate(m.NDCG, ranking), displayRate(m.RefusalAccuracy, m.Applicability["refusal_accuracy"].ApplicableCount), displayRate(m.FalseRefusalRate, m.Applicability["false_refusal_rate"].ApplicableCount), displayRate(m.MetadataFilterViolationRate, m.Applicability["metadata_filter_violation_rate"].ApplicableCount), m.P95LatencyMS))
		}
	}
	b.WriteString("\n## Cross-Chunk Window Expansion（跨切片窗口扩读对照）\n\n| Strategy | Case Count | 单切片 TopK | 前后各一片 | 平均新增字符 |\n|---|---:|---:|---:|---:|\n")
	for _, r := range results {
		var single, expanded float64
		var n, chars int
		for _, q := range r.Queries {
			if w := q.Window; w != nil {
				n++
				single += w.Single
				expanded += w.Expanded
				chars += w.AddedChars
			}
		}
		d := float64(max(n, 1))
		b.WriteString(fmt.Sprintf("| %s | %d | %.4f | %.4f | %.1f |\n", r.Strategy.Name, n, single/d, expanded/d, float64(chars)/d))
	}
	return b.String()
}
