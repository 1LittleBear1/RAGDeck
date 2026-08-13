package kb

import (
	"reflect"
	"testing"

	kbdto "interview-agents/internal/contexts/kb/interfaces"
)

// TestClampPageSize 覆盖 FUNC-02 分页上限截断逻辑的边界值。
// 验证 clampPageSize 将 page_size 规范化到 [defaultKBPageSize, maxKBPageSize] 区间。
func TestClampPageSize(t *testing.T) {
	tests := []struct {
		name     string
		input    int
		expected int
	}{
		{"负数回退默认值", -1, defaultKBPageSize},
		{"零回退默认值", 0, defaultKBPageSize},
		{"1 保持原值", 1, 1},
		{"默认值保持原值", defaultKBPageSize, defaultKBPageSize},
		{"中间值保持原值", 50, 50},
		{"上限边界保持原值", maxKBPageSize, maxKBPageSize},
		{"超过上限截断为100", maxKBPageSize + 1, maxKBPageSize},
		{"远超上限截断为100", 10000, maxKBPageSize},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := clampPageSize(tt.input)
			if got != tt.expected {
				t.Fatalf("clampPageSize(%d) = %d, 期望 %d", tt.input, got, tt.expected)
			}
		})
	}
}

// TestClampPageSizeUpperBoundEnforced 确保任何超过 maxKBPageSize 的输入都不会突破上限。
// 这是 FUNC-02 的核心安全约束：防止恶意传入超大 page_size 拖垮 DB/内存。
func TestClampPageSizeUpperBoundEnforced(t *testing.T) {
	for _, input := range []int{maxKBPageSize + 1, 500, 1000, 1_000_000} {
		got := clampPageSize(input)
		if got > maxKBPageSize {
			t.Fatalf("clampPageSize(%d) = %d 超过上限 %d", input, got, maxKBPageSize)
		}
		if got != maxKBPageSize {
			t.Fatalf("clampPageSize(%d) = %d, 期望截断为 %d", input, got, maxKBPageSize)
		}
	}
}

// TestClampPageSizeNeverReturnsNonPositive 确保任何输入都不会返回非正值（避免 Limit(0)/负数）。
func TestClampPageSizeNeverReturnsNonPositive(t *testing.T) {
	for _, input := range []int{-100, -1, 0, 1, 50, 100, 9999} {
		got := clampPageSize(input)
		if got <= 0 {
			t.Fatalf("clampPageSize(%d) = %d, 不应为非正值", input, got)
		}
	}
}

// TestKnowledgeBaseDTOHasNoPerKBStatsFields PERF-01 契约测试。
// 验证知识库列表项 DTO（kbdto.KnowledgeBaseDTO）不含逐 KB 的文档数/任务数等统计字段，
// 从响应结构上保证 ListKnowledgeBases 无需对每个 KB 单独查询统计，从而不存在 N+1 查询。
//
// 若未来列表项需要补充文档数/任务数，应改为在 service/repository 层使用
// GROUP BY kb_id 聚合查询一次获取所有 KB 的统计，禁止在 handler 层循环调用 repository。
//
// 说明：当前 ListKnowledgeBases 已转调 factory.KBService().List 一次性分页获取，
// handler 层不直接循环查询统计，本测试作为该设计契约的回归保护。
func TestKnowledgeBaseDTOHasNoPerKBStatsFields(t *testing.T) {
	rt := reflect.TypeOf(kbdto.KnowledgeBaseDTO{})
	// 这些字段若出现在列表项 DTO 中，意味着列表接口需要逐 KB 查询统计，会引入 N+1。
	forbidden := []string{"DocumentCount", "TaskCount", "DocCount", "JobCount", "ProcessingJobCount", "FailedJobCount"}
	for _, name := range forbidden {
		if _, ok := rt.FieldByName(name); ok {
			t.Fatalf("KnowledgeBaseDTO 不应包含逐 KB 统计字段 %s，否则 ListKnowledgeBases 会引入 N+1 查询", name)
		}
	}
}

// TestListKnowledgeBasesBatchRetrievalContract PERF-01 骨架测试。
// 验证 ListKnowledgeBases 使用的响应类型为 kbdto.KnowledgeBaseListResponse（DTO 隔离），
// 而非直接暴露 GORM 模型的旧版 knowledgeBaseListResponse，确保列表数据由 service 批量返回。
//
// 完整的端到端 N+1 验证需要 mock KBService().List 与 repository，本测试仅做类型契约校验。
// 集成层面的 N+1 回归应在 service/repository 层测试中通过 SQL 计数断言完成。
func TestListKnowledgeBasesBatchRetrievalContract(t *testing.T) {
	// 列表响应必须使用 DTO 类型，items 元素为 *KnowledgeBaseDTO（不含逐 KB 统计）。
	listRespType := reflect.TypeOf(kbdto.KnowledgeBaseListResponse{})
	itemsField, ok := listRespType.FieldByName("Items")
	if !ok {
		t.Fatal("KnowledgeBaseListResponse 缺少 Items 字段")
	}
	// Items 应为 []*KnowledgeBaseDTO 切片
	if itemsField.Type.Kind() != reflect.Slice {
		t.Fatalf("Items 应为切片，实际 %s", itemsField.Type.Kind())
	}
	elemType := itemsField.Type.Elem()
	if elemType.Kind() != reflect.Ptr {
		t.Fatalf("Items 元素应为指针类型，实际 %s", elemType.Kind())
	}
	if elemType.Elem() != reflect.TypeOf(kbdto.KnowledgeBaseDTO{}) {
		t.Fatalf("Items 元素应为 *KnowledgeBaseDTO，实际 %s", elemType.Elem())
	}
}
