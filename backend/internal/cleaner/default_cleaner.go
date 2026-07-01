package cleaner

import (
	"context"
)

// DefaultCleaner 通用清洗器，处理未知文件类型或作为 fallback。
// 执行编码标准化、连续空行压缩、行尾空白清理。
type DefaultCleaner struct{}

// NewDefaultCleaner 创建通用清洗器。
func NewDefaultCleaner() *DefaultCleaner {
	return &DefaultCleaner{}
}

// FileType 返回清洗器处理的文件类型。
func (c *DefaultCleaner) FileType() string {
	return "default"
}

// Clean 执行通用清洗。
func (c *DefaultCleaner) Clean(ctx context.Context, raw string, opts CleanOptions) (string, *CleanReport, error) {
	_ = ctx

	if raw == "" {
		report := &CleanReport{
			OriginalLength: 0,
			CleanedLength:  0,
			RemovedChars:   0,
			QualityScore:   0,
			Warnings:       []string{"input text is empty"},
		}
		return "", report, nil
	}

	cleaned, report := universalClean(raw, opts)
	return cleaned, report, nil
}

// TXTCleaner TXT 专用清洗器。
// Phase 2 实现。
type TXTCleaner struct {
	DefaultCleaner
}

// NewTXTCleaner 创建 TXT 清洗器。
func NewTXTCleaner() *TXTCleaner {
	return &TXTCleaner{}
}

// FileType 返回 "txt"。
func (c *TXTCleaner) FileType() string {
	return "txt"
}

// Clean 执行 TXT 清洗（Phase 2 将扩展）。
// Phase 1 使用通用清洗。
func (c *TXTCleaner) Clean(ctx context.Context, raw string, opts CleanOptions) (string, *CleanReport, error) {
	if raw == "" {
		report := &CleanReport{
			OriginalLength: 0,
			CleanedLength:  0,
			QualityScore:   0,
			Warnings:       []string{"TXT text is empty"},
		}
		return "", report, nil
	}
	cleaned, report := universalClean(raw, opts)
	return cleaned, report, nil
}
