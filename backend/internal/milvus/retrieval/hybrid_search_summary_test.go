package retrieval

import (
	"testing"

	"github.com/cloudwego/eino/schema"
)

// summarizeMetadataValues 与 anyMetadataBool 是 SearchWithRequestAndMetrics 日志与指标输出的核心聚合工具，
// 用于把多条检索结果的 split_strategy / embedding_build_strategy / semantic_split_enabled 等元数据汇总成可观测信号。
// 它们处理 nil 文档、nil MetaData、空值、重复值等多种边界，回归会导致排障日志失真或治理指标误报。
// 以下用例固化关键边界行为。

func TestSummarizeMetadataValues_EmptyInputs(t *testing.T) {
	if got := summarizeMetadataValues(nil, "split_strategy"); got != "" {
		t.Fatalf("nil docs should return empty, got %q", got)
	}
	if got := summarizeMetadataValues([]*schema.Document{}, "split_strategy"); got != "" {
		t.Fatalf("empty docs should return empty, got %q", got)
	}
}

func TestSummarizeMetadataValues_SkipsNilAndMissing(t *testing.T) {
	docs := []*schema.Document{
		nil,                                                                              // 跳过 nil 文档
		{MetaData: nil},                                                                  // 跳过 nil MetaData
		{MetaData: map[string]interface{}{"split_strategy": ""}},                        // 空值跳过
		{MetaData: map[string]interface{}{"other_key": "x"}},                            // 缺键跳过
		{MetaData: map[string]interface{}{"split_strategy": "recursive_v1"}},
	}
	got := summarizeMetadataValues(docs, "split_strategy")
	if got != "recursive_v1" {
		t.Fatalf("summarizeMetadataValues = %q, want recursive_v1", got)
	}
}

func TestSummarizeMetadataValues_DedupesAndSorts(t *testing.T) {
	// 故意打乱顺序并加入重复值，验证输出为去重后按字典序排序的逗号拼接
	docs := []*schema.Document{
		{MetaData: map[string]interface{}{"split_strategy": "recursive_v1"}},
		{MetaData: map[string]interface{}{"split_strategy": "markdown_structure_v1"}},
		{MetaData: map[string]interface{}{"split_strategy": "recursive_v1"}}, // 重复
		{MetaData: map[string]interface{}{"split_strategy": "agentic_v1"}},
		{MetaData: map[string]interface{}{"split_strategy": "markdown_structure_v1"}}, // 重复
	}
	got := summarizeMetadataValues(docs, "split_strategy")
	// 排序后：agentic_v1, markdown_structure_v1, recursive_v1
	want := "agentic_v1,markdown_structure_v1,recursive_v1"
	if got != want {
		t.Fatalf("summarizeMetadataValues = %q, want %q", got, want)
	}
}

func TestAnyMetadataBool(t *testing.T) {
	cases := []struct {
		name string
		docs []*schema.Document
		key  string
		want bool
	}{
		{
			name: "nil docs returns false",
			docs: nil,
			key:  "semantic_split_enabled",
			want: false,
		},
		{
			name: "all false returns false",
			docs: []*schema.Document{
				{MetaData: map[string]interface{}{"semantic_split_enabled": false}},
				{MetaData: map[string]interface{}{"semantic_split_enabled": false}},
			},
			key:  "semantic_split_enabled",
			want: false,
		},
		{
			name: "one true returns true",
			docs: []*schema.Document{
				{MetaData: map[string]interface{}{"semantic_split_enabled": false}},
				{MetaData: map[string]interface{}{"semantic_split_enabled": true}},
			},
			key:  "semantic_split_enabled",
			want: true,
		},
		{
			name: "nil docs and metadata skipped until true found",
			docs: []*schema.Document{
				nil,
				{MetaData: nil},
				{MetaData: map[string]interface{}{"semantic_split_enabled": true}},
			},
			key:  "semantic_split_enabled",
			want: true,
		},
		{
			name: "missing key returns false",
			docs: []*schema.Document{
				{MetaData: map[string]interface{}{"other": "x"}},
			},
			key:  "semantic_split_enabled",
			want: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := anyMetadataBool(tc.docs, tc.key); got != tc.want {
				t.Fatalf("anyMetadataBool(%q) = %v, want %v", tc.key, got, tc.want)
			}
		})
	}
}
