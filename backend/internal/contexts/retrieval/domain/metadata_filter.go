package domain

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"math/big"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var (
	ErrInvalidMetadataFilter  = errors.New("invalid metadata_filter")
	ErrForbiddenFilterField   = errors.New("forbidden metadata_filter field")
	ErrUnsupportedFilterField = errors.New("unsupported metadata_filter field")
)

const (
	MaxMetadataFilterConditions   = 10
	MaxMetadataFilterInValues     = 100
	MaxMetadataFilterStringRunes  = 256
	MaxMetadataFilterNestingDepth = 2
)

// MetadataFilterInput 保留 JSON 整数精度，大文档 ID 不经过浮点转换。
type MetadataFilterInput map[string]any

func (f *MetadataFilterInput) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	return dec.Decode((*map[string]any)(f))
}

type CompiledMetadataFilter struct {
	Applied                     bool
	Expr, CanonicalJSON, Digest string
	FieldNames                  []string
}

func CompileMetadataFilter(raw map[string]any) (CompiledMetadataFilter, error) {
	if len(raw) == 0 {
		return CompiledMetadataFilter{}, nil
	}
	if len(raw) > MaxMetadataFilterConditions {
		return CompiledMetadataFilter{}, fmt.Errorf("%w: too many conditions", ErrInvalidMetadataFilter)
	}
	if id, ok := raw["doc_id"]; ok {
		if _, duplicate := raw["document_id"]; duplicate {
			return CompiledMetadataFilter{}, fmt.Errorf("%w: duplicate document_id", ErrInvalidMetadataFilter)
		}
		raw = maps.Clone(raw)
		delete(raw, "doc_id")
		raw["document_id"] = id
	}
	fields := slices.Sorted(maps.Keys(raw))
	canonical := make(map[string]map[string]any, len(fields))
	var atoms []string
	for _, field := range fields {
		switch field {
		case "tenant_id", "kb_id", "kb_ids", "kb_scope", "operator_admin_id":
			return CompiledMetadataFilter{}, fmt.Errorf("%w: %q", ErrForbiddenFilterField, field)
		case "file_name", "category", "language", "title", "split_stage", "source_file_type", "created_at", "document_id":
		default:
			if strings.HasPrefix(field, "$") || slices.Contains([]string{"or", "not", "and"}, strings.ToLower(field)) {
				return CompiledMetadataFilter{}, fmt.Errorf("%w: logical operator %q", ErrInvalidMetadataFilter, field)
			}
			return CompiledMetadataFilter{}, fmt.Errorf("%w: %q", ErrUnsupportedFilterField, field)
		}
		ops, ok := raw[field].(map[string]any)
		if !ok {
			op := "eq"
			if kind := reflect.ValueOf(raw[field]).Kind(); kind == reflect.Slice || kind == reflect.Array {
				op = "in"
			}
			ops = map[string]any{op: raw[field]}
		}
		if len(ops) == 0 || len(atoms)+len(ops) > MaxMetadataFilterConditions {
			return CompiledMetadataFilter{}, fmt.Errorf("%w: invalid condition count", ErrInvalidMetadataFilter)
		}
		canonical[field] = make(map[string]any, len(ops))
		for _, op := range slices.Sorted(maps.Keys(ops)) {
			value, expr, err := compileFilterAtom(field, op, ops[op])
			if err != nil {
				return CompiledMetadataFilter{}, fmt.Errorf("%w: %s.%s: %v", ErrInvalidMetadataFilter, field, op, err)
			}
			canonical[field][op] = value
			atoms = append(atoms, expr)
		}
	}
	data, err := json.Marshal(canonical)
	if err != nil {
		return CompiledMetadataFilter{}, fmt.Errorf("%w: %v", ErrInvalidMetadataFilter, err)
	}
	sum := sha256.Sum256(data)
	return CompiledMetadataFilter{Applied: true, Expr: strings.Join(atoms, " && "), CanonicalJSON: string(data), Digest: hex.EncodeToString(sum[:]), FieldNames: fields}, nil
}

func compileFilterAtom(field, op string, raw any) (any, string, error) {
	path := "metadata[" + strconv.Quote(field) + "] "
	switch op {
	case "eq", "gte", "lte":
		if op != "eq" && field != "created_at" {
			return nil, "", errors.New("unsupported comparison")
		}
		value, literal, err := filterScalar(field, raw)
		symbol := map[string]string{"eq": "==", "gte": ">=", "lte": "<="}[op]
		return value, path + symbol + " " + literal, err
	case "in":
		values := reflect.ValueOf(raw)
		if (values.Kind() != reflect.Slice && values.Kind() != reflect.Array) || field == "created_at" || values.Len() == 0 || values.Len() > MaxMetadataFilterInValues {
			return nil, "", errors.New("invalid in list")
		}
		// 先按原始类型排序，再生成表达式，确保整数使用数值顺序。
		var ids []uint64
		var texts []string
		for i := 0; i < values.Len(); i++ {
			value, _, err := filterScalar(field, values.Index(i).Interface())
			if err != nil {
				return nil, "", err
			}
			if id, ok := value.(uint64); ok {
				ids = append(ids, id)
			} else {
				texts = append(texts, value.(string))
			}
		}
		var normalized any
		var literals []string
		if field == "document_id" {
			slices.Sort(ids)
			ids = slices.Compact(ids)
			normalized = ids
			for _, id := range ids {
				literals = append(literals, strconv.FormatUint(id, 10))
			}
		} else {
			slices.Sort(texts)
			texts = slices.Compact(texts)
			normalized = texts
			for _, s := range texts {
				literals = append(literals, strconv.Quote(s))
			}
		}
		return normalized, path + "in [" + strings.Join(literals, ", ") + "]", nil
	default:
		return nil, "", errors.New("unsupported operator")
	}
}

func filterScalar(field string, raw any) (any, string, error) {
	if field == "document_id" {
		id := positiveDocumentID(raw)
		if id == 0 {
			return nil, "", errors.New("expected positive uint64 document_id")
		}
		return id, strconv.FormatUint(id, 10), nil
	}
	s, ok := raw.(string)
	if !ok || !utf8.ValidString(s) || utf8.RuneCountInString(s) > MaxMetadataFilterStringRunes ||
		strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) && r != '\t' && r != '\n' && r != '\r' }) {
		return nil, "", errors.New("invalid string")
	}
	if field == "created_at" {
		if _, err := time.Parse(time.DateOnly, s); err != nil {
			if _, err := time.Parse(time.RFC3339, s); err != nil {
				return nil, "", errors.New("expected date or RFC3339 timestamp")
			}
		}
	}
	return s, strconv.Quote(s), nil
}

func positiveDocumentID(raw any) uint64 {
	switch n := raw.(type) {
	case uint64:
		return n
	case int:
		if n > 0 {
			return uint64(n)
		}
	case int64:
		if n > 0 {
			return uint64(n)
		}
	case float64:
		if n > 0 && n < 1<<64 && math.Trunc(n) == n {
			return uint64(n)
		}
	case json.Number:
		id, err := strconv.ParseUint(n.String(), 10, 64)
		if err == nil {
			return id
		}
		// 对带小数点或指数的整数做精确校验，避免舍入小数或超大指数分配内存。
		s := n.String()
		if len(s) > MaxMetadataFilterStringRunes || !json.Valid([]byte(s)) {
			return 0
		}
		approx, err := n.Float64()
		if err != nil || approx <= 0 || approx > 1<<64 {
			return 0
		}
		exact, ok := new(big.Rat).SetString(s)
		if ok && exact.IsInt() && exact.Num().IsUint64() {
			return exact.Num().Uint64()
		}
	}
	return 0
}

func CombineAuthAndBusinessFilterExpr(authExpr, businessExpr string) string {
	authExpr, businessExpr = strings.TrimSpace(authExpr), strings.TrimSpace(businessExpr)
	if authExpr == "" {
		return businessExpr
	}
	if businessExpr == "" {
		return authExpr
	}
	return fmt.Sprintf("(%s) && (%s)", authExpr, businessExpr)
}
