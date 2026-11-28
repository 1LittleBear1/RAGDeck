// chunk-inspect 使用本地文件检查切片及其检索元数据。
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"interview-agents/internal/cleaner"
	"interview-agents/internal/documentparser"
	"interview-agents/internal/documentparser/canonical"
	"interview-agents/internal/milvus/chunking"
)

func main() {
	file := flag.String("file", "", "本地 Markdown 或 TXT 文件")
	profile := flag.String("profile", "general", "切分配置 general、strict_policy 或 tech_doc")
	clean := flag.Bool("clean", true, "在归一化前清洗正文")
	preview := flag.Int("preview", 0, "单行预览的字符数，大于零时显示")
	flag.Parse()
	log.SetFlags(0)
	if err := inspect(context.Background(), *file, *profile, *clean, *preview); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}

func inspect(ctx context.Context, path, profile string, clean bool, preview int) error {
	if path == "" {
		return fmt.Errorf("请使用 -file 指定本地文件")
	}
	switch profile {
	case "general", "strict_policy", "tech_doc":
	default:
		return fmt.Errorf("未知 profile %q", profile)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	name := filepath.Base(path)
	doc, err := documentparser.NormalizeLocal(ctx, documentparser.LocalRequest{FileName: name, FileType: filepath.Ext(path), SourcePath: path, Content: raw})
	if err != nil {
		return err
	}
	if clean {
		opts := cleaner.DefaultCleanOptions()
		opts.StripFrontMatter, opts.StripHTML = true, true
		opts.RemoveHeaderFooter, opts.MergeBrokenLines = true, true
		opts.EnableDedup = true
		if err := cleaner.CleanParsedDocument(ctx, doc, cleaner.NewPipeline(opts, true)); err != nil {
			return err
		}
	}
	doc, err = canonical.Normalize(doc)
	if err != nil {
		return err
	}
	md := chunking.NewLocalMarkdownStrategy()
	router := chunking.NewStrategyRouter(md, []chunking.RoutedStrategy{{Name: chunking.StrategyTableAware, Match: chunking.MatchHasTables, Strategy: chunking.NewTableAwareStrategy(md)}})
	chunks, err := router.Split(ctx, chunking.Request{Document: doc, BaseMeta: map[string]interface{}{"file_name": name}, Profile: profile})
	if err != nil {
		return err
	}
	empty, short, open, missing := 0, 0, 0, 0
	orphan := 0
	var report strings.Builder
	for _, chunk := range chunks {
		meta := chunk.MetaData
		size := utf8.RuneCountInString(chunk.Content)
		unclosed, missingHeader := checkMarkup(chunk.Content)
		var issues []string
		switch n := utf8.RuneCountInString(strings.TrimSpace(chunk.Content)); {
		case n == 0:
			empty++
			issues = append(issues, "空切片")
		case n < 12:
			short++
			issues = append(issues, "不足12字符")
		}
		if unclosed {
			open++
			issues = append(issues, "围栏未闭合")
		}
		if missingHeader {
			missing++
			issues = append(issues, "缺表头")
		}
		if chunking.IsOrphanMarkdownHeading(chunk.Content) {
			orphan++
			issues = append(issues, "孤儿标题")
		}
		report.WriteString(fmt.Sprintf("chunk=%v runes=%d tokens≈%v content_type=%v section_path=%q chunking_route=%v", meta["chunk_index"], size, meta["estimated_tokens"], meta["content_type"], meta["section_path"], meta["chunking_route"]))
		if len(issues) > 0 {
			report.WriteString("  " + strings.Join(issues, "、"))
		}
		report.WriteByte('\n')
		if preview > 0 {
			runes := []rune(chunk.Content)
			line := strings.Join(strings.Fields(string(runes[:min(preview, len(runes))])), " ")
			report.WriteString("  预览 " + line + "\n")
		}
	}
	report.WriteString(fmt.Sprintf("体检汇总 chunks=%d 未闭合围栏=%d 缺表头=%d 空切片=%d 过短切片=%d 孤儿标题=%d\n", len(chunks), open, missing, empty, short, orphan))
	if _, err := os.Stdout.WriteString(report.String()); err != nil {
		return err
	}
	if len(chunks) == 0 || open+missing+empty+orphan > 0 {
		return fmt.Errorf("切片结构检查失败")
	}
	return nil
}

func checkMarkup(content string) (bool, bool) {
	lines := strings.Split(content, "\n")
	var fence documentparser.MarkdownFence
	inTable, missing := false, false
	for i, line := range lines {
		if fence.Consume(line) || !documentparser.IsPipeRow(line) {
			inTable = false
			continue
		}
		if !inTable {
			if documentparser.IsPipeSeparator(line) || i+1 >= len(lines) || !documentparser.IsPipeSeparator(lines[i+1]) {
				missing = true
			}
			inTable = true
		}
	}
	return fence != "", missing
}
