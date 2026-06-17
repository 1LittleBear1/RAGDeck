package cleaner

import (
	"context"
	"fmt"
	"log"
	"strings"
)

// Pipeline 清洗管道编排器，负责注册清洗器并协调清洗流程。
type Pipeline struct {
	cleaners    map[string]Cleaner
	defaultOpts CleanOptions
	enabled     bool
}

// NewPipeline 创建清洗管道。
func NewPipeline(opts CleanOptions, enabled bool) *Pipeline {
	p := &Pipeline{
		cleaners:    make(map[string]Cleaner),
		defaultOpts: opts,
		enabled:     enabled,
	}
	// 注册所有清洗器
	p.register(NewDefaultCleaner())
	p.register(NewPDFCleaner())
	p.register(NewMarkdownCleaner())
	p.register(NewTXTCleaner())
	return p
}

// register 注册一个清洗器。
func (p *Pipeline) register(c Cleaner) {
	p.cleaners[c.FileType()] = c
}

// Run 执行完整清洗流程。
// 自动查找对应的文件类型清洗器，未找到则 fallback 到 DefaultCleaner。
func (p *Pipeline) Run(ctx context.Context, raw string, fileType string, opts *CleanOptions) (string, *CleanReport, error) {
	// 如果清洗未启用，直接返回原文
	if !p.enabled {
		report := &CleanReport{
			OriginalLength: len(raw),
			CleanedLength:  len(raw),
			RemovedChars:   0,
			QualityScore:   1.0,
			Warnings:       []string{"cleaning is disabled"},
		}
		return raw, report, nil
	}

	// 空文本直接返回
	if strings.TrimSpace(raw) == "" {
		report := &CleanReport{
			OriginalLength: len(raw),
			CleanedLength:  0,
			RemovedChars:   len(raw),
			QualityScore:   0,
			Warnings:       []string{"input text is empty or whitespace only"},
		}
		return "", report, nil
	}

	// 合并选项
	mergedOpts := p.mergeOptions(opts)

	// ★ Stage 0: 文档质量评估
	qualityScore, qualityGrade := ScoreDocumentQuality(raw)
	report := &CleanReport{
		OriginalLength: len(raw),
		QualityScore:   qualityScore,
		QualityGrade:   qualityGrade,
	}

	// 根据质量分级路由
	if mergedOpts.EnableQualityCheck {
		switch qualityGrade {
		case "low":
			// 垃圾文档：设置 cleaned 为空，由 consumer 侧拦截入库
			report.CleanedLength = 0
			report.Warnings = append(report.Warnings,
				"document quality is too low (score="+formatFloat(qualityScore)+"), skip ingest")
			return "", report, fmt.Errorf("document quality too low: %.2f", qualityScore)
		case "medium":
			report.AddWarning("document quality is medium (score=" + formatFloat(qualityScore) + "), basic cleaning only")
		}
	}

	// 查找对应文件类型的清洗器
	normalizedType := strings.ToLower(strings.TrimSpace(fileType))
	cleaner, ok := p.cleaners[normalizedType]
	if !ok {
		// 特殊处理：md 别名
		if normalizedType == "md" {
			cleaner = p.cleaners["markdown"]
		} else {
			cleaner = p.cleaners["default"]
		}
	}

	// 执行 Stage 1 清洗
	cleaned, stage1Report, err := p.runWithRecover(ctx, cleaner, raw, mergedOpts)
	if err != nil {
		log.Printf("[Cleaner] error in %s cleaner: %v", cleaner.FileType(), err)
		return cleaned, stage1Report, err
	}

	// 合并 Stage 0 和 Stage 1 的报告
	if stage1Report != nil {
		report.Steps = append(report.Steps, stage1Report.Steps...)
		report.Warnings = append(report.Warnings, stage1Report.Warnings...)
	}
	report.CleanedLength = len(cleaned)

	// Stage 2: PII 脱敏（在去重指纹计算之前）
	if mergedOpts.EnablePIIRedaction && len(cleaned) > 0 {
		redactor := newPIIRedactor()
		redacted, piiReport := redactor.Redact(cleaned)
		if piiReport.Total() > 0 {
			report.AddStep("pii_redaction", len(cleaned), len(redacted),
				"脱敏: 手机号/身份证/银行卡/邮箱")
			report.Warnings = append(report.Warnings,
				fmt.Sprintf("PII redacted: %d phone, %d idcard, %d bankcard, %d email",
					piiReport.PhoneCount, piiReport.IDCardCount,
					piiReport.BankCardCount, piiReport.EmailCount))
			cleaned = redacted
		}
	}

	// Stage 2 (bis): 去重指纹计算
	if mergedOpts.EnableDedup && len(cleaned) > 0 {
		report.SimHash = uint64(ComputeSimHash(cleaned))
		report.ExactHash = ExactHashHex(cleaned)
		report.AddStep("dedup_fingerprint", len(cleaned), len(cleaned),
			"计算 SimHash 指纹和 SHA-256 精确哈希")
	}

	report.Finalize()

	return cleaned, report, nil
}

// formatFloat 格式化浮点数为两位小数的字符串。
func formatFloat(f float64) string {
	return fmt.Sprintf("%.2f", f)
}

// mergeOptions 合并默认选项和用户选项（用户选项优先）。
func (p *Pipeline) mergeOptions(opts *CleanOptions) CleanOptions {
	if opts == nil {
		return p.defaultOpts
	}
	// 使用传入的选项，未设置的字段由调用方负责使用 DefaultCleanOptions
	return *opts
}

// runWithRecover 带 panic 恢复的清洗执行。
func (p *Pipeline) runWithRecover(ctx context.Context, cleaner Cleaner, raw string, opts CleanOptions) (cleaned string, report *CleanReport, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("cleaner panic recovered: %v", r)
			cleaned = raw
			report = &CleanReport{
				OriginalLength: len(raw),
				CleanedLength:  len(raw),
				Steps:          []StepReport{},
				Warnings:       []string{fmt.Sprintf("cleaner panic: %v, fallback to raw text", r)},
				QualityScore:   1.0,
			}
			log.Printf("[Cleaner] panic in %s cleaner: %v, fallback to raw text", cleaner.FileType(), r)
		}
	}()

	cleaned, report, err = cleaner.Clean(ctx, raw, opts)
	if err != nil {
		log.Printf("[Cleaner] error in %s cleaner: %v", cleaner.FileType(), err)
		return cleaned, report, err
	}
	return cleaned, report, nil
}
