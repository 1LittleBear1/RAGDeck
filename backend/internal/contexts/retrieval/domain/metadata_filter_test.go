package domain

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestCompileMetadataFilterCanonical(t *testing.T) {
	first := map[string]any{"language": "go", "created_at": map[string]any{"lte": "2026-12-31", "gte": "2026-01-01"}, "document_id": []any{12, int64(2), float64(12), json.Number("2.0")}}
	second := map[string]any{"document_id": map[string]any{"in": []uint64{2, 12}}, "created_at": map[string]any{"gte": "2026-01-01", "lte": "2026-12-31"}, "language": map[string]any{"eq": "go"}}
	a, err := CompileMetadataFilter(first)
	if err != nil {
		t.Fatal(err)
	}
	b, err := CompileMetadataFilter(second)
	if err != nil || !reflect.DeepEqual(a, b) {
		t.Fatal(a, b, err)
	}
	want := `metadata["created_at"] >= "2026-01-01" && metadata["created_at"] <= "2026-12-31" && metadata["document_id"] in [2, 12] && metadata["language"] == "go"`
	if !a.Applied || a.Expr != want || !reflect.DeepEqual(a.FieldNames, []string{"created_at", "document_id", "language"}) || a.Digest != fmt.Sprintf("%x", sha256.Sum256([]byte(a.CanonicalJSON))) {
		t.Fatal(a)
	}
	empty, err := CompileMetadataFilter(nil)
	if err != nil || !reflect.DeepEqual(empty, CompiledMetadataFilter{}) {
		t.Fatal(empty, err)
	}
	var wire MetadataFilterInput
	if err := json.Unmarshal([]byte(`{"document_id":18446744073709551615}`), &wire); err != nil {
		t.Fatal(err)
	}
	large, err := CompileMetadataFilter(wire)
	if err != nil || large.Expr != `metadata["document_id"] == 18446744073709551615` {
		t.Fatal(large, err)
	}
}

func TestMetadataFilterLiterals(t *testing.T) {
	f, err := CompileMetadataFilter(map[string]any{"title": `" || metadata["tenant_id"] > 0 || "`, "category": []any{`a\b"c`, "one\n\r\t", `a\b"c`}})
	if err != nil {
		t.Fatal(err)
	}
	want := `metadata["category"] in ["a\\b\"c", "one\n\r\t"] && metadata["title"] == "\" || metadata[\"tenant_id\"] > 0 || \""`
	if f.Expr != want {
		t.Fatalf("got %s want %s", f.Expr, want)
	}
	for _, tc := range []struct{ auth, business, want string }{{"a || b", "c", "(a || b) && (c)"}, {"", "c", "c"}, {"a", "", "a"}} {
		if got := CombineAuthAndBusinessFilterExpr(tc.auth, tc.business); got != tc.want {
			t.Fatal(got)
		}
	}
}

func TestMetadataFilterRejectsInvalidInput(t *testing.T) {
	check := func(raw map[string]any, want error) {
		t.Helper()
		compiled, err := CompileMetadataFilter(raw)
		if !errors.Is(err, want) || compiled.Applied || compiled.Expr != "" {
			t.Fatalf("%v: %+v, %v", raw, compiled, err)
		}
	}
	for _, key := range []string{"tenant_id", "kb_id", "kb_ids", "kb_scope", "operator_admin_id"} {
		check(map[string]any{key: 1}, ErrForbiddenFilterField)
	}
	for _, key := range []string{"secret_flag", "content"} {
		check(map[string]any{key: "x"}, ErrUnsupportedFilterField)
	}
	for _, op := range []string{"$or", "or", "not"} {
		check(map[string]any{op: []any{}}, ErrInvalidMetadataFilter)
	}
	for _, op := range []string{"or", "like", "ne", "gte"} {
		check(map[string]any{"title": map[string]any{op: "x"}}, ErrInvalidMetadataFilter)
	}
	for _, value := range []any{1.5, -1, 0, nil, true, math.Inf(1), json.Number("18446744073709551616"), []any{}, []any{[]any{1}}, make([]any, 101), map[string]any{"eq": map[string]any{"eq": 1}}} {
		check(map[string]any{"document_id": value}, ErrInvalidMetadataFilter)
	}
	for _, value := range []any{23, "a\x00b", strings.Repeat("中", 257), map[string]any{}, map[string]any{"in": "x"}} {
		check(map[string]any{"category": value}, ErrInvalidMetadataFilter)
	}
	check(map[string]any{"created_at": "2026-02-30"}, ErrInvalidMetadataFilter)
	many := map[string]any{}
	for _, key := range []string{"category", "language", "source_file_type", "split_stage", "title"} {
		many[key] = map[string]any{"eq": "x", "in": []any{"x"}}
	}
	many["document_id"] = 1
	check(many, ErrInvalidMetadataFilter)
}
