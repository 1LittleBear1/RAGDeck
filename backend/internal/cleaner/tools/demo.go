// 清洗效果对比演示工具
// 用法:
//   go run demo.go <filepath> <filetype>
//   例: go run demo.go ../testdata/dirty_markdown.md markdown
//   例: go run demo.go ../testdata/dirty_txt.txt txt
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"interview-agents/internal/cleaner"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("用法: go run demo.go <filepath> [filetype]")
		fmt.Println("示例:")
		fmt.Println("  go run demo.go ../testdata/dirty_markdown.md markdown")
		fmt.Println("  go run demo.go ../testdata/dirty_txt.txt txt")
		os.Exit(1)
	}

	filePath := os.Args[1]
	fileType := "txt"
	if len(os.Args) >= 3 {
		fileType = os.Args[2]
	} else {
		// 从扩展名推断
		ext := filepath.Ext(filePath)
		switch ext {
		case ".md", ".markdown":
			fileType = "markdown"
		case ".txt":
			fileType = "txt"
		case ".pdf":
			fileType = "pdf"
		}
	}

	data, err := os.ReadFile(filePath)
	if err != nil {
		fmt.Printf("❌ 无法读取文件: %v\n", err)
		os.Exit(1)
	}
	rawText := string(data)

	opts := cleaner.DefaultCleanOptions()
	opts.Verbose = true

	// Markdown 文件启用全部 Phase 2 规则
	if fileType == "markdown" || fileType == "md" {
		opts.StripFrontMatter = true
		opts.StripHTML = true
	}

	cleaner.CompareAndPrint(rawText, fileType, opts)
}
