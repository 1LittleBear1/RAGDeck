package cleaner

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// CompareAndPrint 清洗一段文本并打印前后对比。
// 命令行运行: go run ./internal/cleaner/tools/demo.go <filepath> [filetype]
func CompareAndPrint(raw string, fileType string, opts CleanOptions) {
	ctx := context.Background()
	p := NewPipeline(opts, true)

	cleaned, report, err := p.Run(ctx, raw, fileType, &opts)
	if err != nil {
		fmt.Printf("❌ 清洗失败: %v\n", err)
		return
	}

	fmt.Println(strings.Repeat("=", 60))
	fmt.Printf("📄 文件类型: %s\n", fileType)
	fmt.Printf("📊 原始长度: %d 字符  →  清洗后: %d 字符  (移除 %d 字符, %.1f%%)\n",
		len(raw), len(cleaned),
		len(raw)-len(cleaned),
		float64(len(raw)-len(cleaned))/float64(max(len(raw), 1))*100,
	)

	fmt.Println(strings.Repeat("=", 60))
	fmt.Println("\n📋 清洗步骤详情:")
	fmt.Println(strings.Repeat("-", 45))
	for _, step := range report.Steps {
		fmt.Printf("  [%s]\n", step.StepName)
		fmt.Printf("    前: %d 字符 → 后: %d 字符 → 移除: %d 字符\n",
			step.CharsBefore, step.CharsAfter, step.Removed)
		fmt.Printf("    说明: %s\n", step.Details)
	}

	if len(report.Warnings) > 0 {
		fmt.Println(strings.Repeat("-", 45))
		fmt.Println("\n⚠️  警告:")
		for _, w := range report.Warnings {
			fmt.Printf("  - %s\n", w)
		}
	}

	fmt.Println(strings.Repeat("-", 45))
	fmt.Printf("\n⭐ 质量评分: %.2f\n", report.QualityScore)

	// 前后对比
	fmt.Println(strings.Repeat("\n", 1))
	fmt.Println(strings.Repeat("=", 60))
	fmt.Println("🔍 清洗前 (前 500 字符):")
	fmt.Println(strings.Repeat("-", 45))
	fmt.Println(truncate(raw, 500))

	fmt.Println()
	fmt.Println(strings.Repeat("=", 60))
	fmt.Println("✅ 清洗后 (前 500 字符):")
	fmt.Println(strings.Repeat("-", 45))
	fmt.Println(truncate(cleaned, 500))

	// JSON 报告
	fmt.Println()
	fmt.Println(strings.Repeat("=", 60))
	fmt.Println("📋 JSON 报告:")
	fmt.Println(strings.Repeat("-", 45))
	reportJSON, _ := json.MarshalIndent(report, "", "  ")
	fmt.Println(string(reportJSON))
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "\n... [截断，" + fmt.Sprintf("剩余 %d 字符]", len(s)-maxLen)
}
