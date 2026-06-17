package cleaner

import "context"

// Cleaner 数据清洗器接口，每种文件类型实现一个 Cleaner。
type Cleaner interface {
	// Clean 对原始文本执行清洗，返回清洗后的文本和清洗报告。
	Clean(ctx context.Context, raw string, opts CleanOptions) (string, *CleanReport, error)
	// FileType 返回该清洗器处理的文件类型。
	FileType() string
}

// CleanOptions 清洗选项，可在全局配置或知识库级别配置。
type CleanOptions struct {
	// 是否移除页眉页脚（PDF 专用）
	RemoveHeaderFooter bool `json:"remove_header_footer"`
	// 是否合并断行
	MergeBrokenLines bool `json:"merge_broken_lines"`
	// 是否移除 HTML 标签（Markdown 专用）
	StripHTML bool `json:"strip_html"`
	// 是否移除 YAML front matter（Markdown 专用）
	StripFrontMatter bool `json:"strip_front_matter"`
	// 连续空行合并阈值（超过 N 个空行合并为 2 个）
	MaxConsecutiveBlankLines int `json:"max_consecutive_blank_lines"`
	// 最小有效字符比例（低于此比例标记为低质量）
	MinValidCharRatio float64 `json:"min_valid_char_ratio"`
	// 自定义正则黑名单（匹配到的内容直接移除）
	RemovePatterns []string `json:"remove_patterns"`
	// 是否启用清洗日志（调试用）
	Verbose bool `json:"verbose"`
	// 影子模式：清洗但不实际入库，仅输出报告
	ShadowMode bool `json:"shadow_mode"`
}

// DefaultCleanOptions 返回默认清洗选项。
func DefaultCleanOptions() CleanOptions {
	return CleanOptions{
		RemoveHeaderFooter:       false,
		MergeBrokenLines:         false,
		StripHTML:                false,
		StripFrontMatter:         false,
		MaxConsecutiveBlankLines: 3,
		MinValidCharRatio:        0.3,
		RemovePatterns:           nil,
		Verbose:                  false,
		ShadowMode:               false,
	}
}

// CleanReport 清洗报告，记录每一步的变更情况。
type CleanReport struct {
	OriginalLength int          `json:"original_length"`
	CleanedLength  int          `json:"cleaned_length"`
	RemovedChars   int          `json:"removed_chars"`
	Steps          []StepReport `json:"steps"`
	Warnings       []string     `json:"warnings"`
	QualityScore   float64      `json:"quality_score"`
}

// StepReport 单个清洗步骤的报告。
type StepReport struct {
	StepName    string `json:"step_name"`
	CharsBefore int    `json:"chars_before"`
	CharsAfter  int    `json:"chars_after"`
	Removed     int    `json:"removed"`
	Details     string `json:"details"`
}

// AddStep 向报告中添加一个步骤记录。
func (r *CleanReport) AddStep(name string, before, after int, details string) {
	removed := before - after
	if removed < 0 {
		removed = 0
	}
	r.Steps = append(r.Steps, StepReport{
		StepName:    name,
		CharsBefore: before,
		CharsAfter:  after,
		Removed:     removed,
		Details:     details,
	})
}

// AddWarning 向报告中添加一条警告。
func (r *CleanReport) AddWarning(warning string) {
	r.Warnings = append(r.Warnings, warning)
}

// Finalize 计算最终的统计数据和质量评分。
func (r *CleanReport) Finalize() {
	r.RemovedChars = r.OriginalLength - r.CleanedLength
	if r.RemovedChars < 0 {
		r.RemovedChars = 0
	}
	// 质量评分：有效字符比例（简单评估，1.0 表示无变化）
	if r.OriginalLength > 0 {
		r.QualityScore = float64(r.CleanedLength) / float64(r.OriginalLength)
	} else {
		r.QualityScore = 0
	}
}
